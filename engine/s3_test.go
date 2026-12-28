package engine

import (
	"bytes"
	"crypto/md5"
	"crypto/rand"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeS3 implements the subset of the S3 REST API the provider relies on:
// ListObjectsV2 with a delimiter, HEAD, GET, conditional PUT and multipart
// uploads whose completion honours If-None-Match.
type fakeS3 struct {
	mu        sync.Mutex
	objects   map[string][]byte
	parts     map[string]map[int][]byte
	multipart int
	puts      int
}

func (f *fakeS3) fail(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<?xml version="1.0"?><Error><Code>%s</Code><Message>%s</Message></Error>`, code, code)
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !strings.Contains(r.Header.Get("Authorization"), "Credential=AKIDEXAMPLE/") {
		f.fail(w, 403, "InvalidAccessKeyId")
		return
	}
	bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if bucket != "bucket" {
		f.fail(w, 404, "NoSuchBucket")
		return
	}
	q := r.URL.Query()
	body, _ := io.ReadAll(r.Body)
	if strings.Contains(r.Header.Get("Content-Encoding"), "aws-chunked") || strings.HasPrefix(r.Header.Get("X-Amz-Content-Sha256"), "STREAMING-") {
		body = dechunk(body)
	}
	exists := func() bool { _, ok := f.objects[key]; return ok }
	switch {
	case key == "" && q.Has("location"):
		io.WriteString(w, `<?xml version="1.0"?><LocationConstraint xmlns="http://s3.amazonaws.com/doc/2006-03-01/"></LocationConstraint>`)
	case key == "" && r.Method == "GET":
		prefix, delim := q.Get("prefix"), q.Get("delimiter")
		type content struct {
			Key          string
			Size         int
			LastModified string
			ETag         string
		}
		type common struct{ Prefix string }
		out := struct {
			XMLName        xml.Name `xml:"ListBucketResult"`
			Name           string
			Prefix         string
			Delimiter      string
			IsTruncated    bool
			KeyCount       int
			Contents       []content
			CommonPrefixes []common
		}{Name: bucket, Prefix: prefix, Delimiter: delim}
		keys := []string{}
		for k := range f.objects {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		seen := map[string]bool{}
		limit := 1000
		if q.Get("max-keys") == "1" {
			limit = 1
		}
		for _, k := range keys {
			if !strings.HasPrefix(k, prefix) || out.KeyCount >= limit {
				continue
			}
			rest := strings.TrimPrefix(k, prefix)
			if i := strings.Index(rest, delim); delim != "" && i >= 0 {
				p := prefix + rest[:i+1]
				if !seen[p] {
					seen[p] = true
					out.CommonPrefixes = append(out.CommonPrefixes, common{p})
					out.KeyCount++
				}
				continue
			}
			out.Contents = append(out.Contents, content{k, len(f.objects[k]), "2026-12-01T10:00:00.000Z", `"e"`})
			out.KeyCount++
		}
		w.Header().Set("Content-Type", "application/xml")
		xml.NewEncoder(w).Encode(out)
	case r.Method == "POST" && q.Has("uploads"):
		f.multipart++
		id := fmt.Sprintf("upload-%d", f.multipart)
		f.parts[id] = map[int][]byte{}
		fmt.Fprintf(w, `<?xml version="1.0"?><InitiateMultipartUploadResult><Bucket>bucket</Bucket><Key>%s</Key><UploadId>%s</UploadId></InitiateMultipartUploadResult>`, key, id)
	case r.Method == "PUT" && q.Has("partNumber"):
		var n int
		fmt.Sscan(q.Get("partNumber"), &n)
		f.parts[q.Get("uploadId")][n] = body
		w.Header().Set("ETag", fmt.Sprintf(`"%x"`, md5.Sum(body)))
	case r.Method == "POST" && q.Has("uploadId"):
		if r.Header.Get("If-None-Match") == "*" && exists() {
			f.fail(w, 412, "PreconditionFailed")
			return
		}
		parts := f.parts[q.Get("uploadId")]
		var all []byte
		for i := 1; i <= len(parts); i++ {
			all = append(all, parts[i]...)
		}
		f.objects[key] = all
		delete(f.parts, q.Get("uploadId"))
		fmt.Fprintf(w, `<?xml version="1.0"?><CompleteMultipartUploadResult><Bucket>bucket</Bucket><Key>%s</Key><ETag>"m-1"</ETag></CompleteMultipartUploadResult>`, key)
	case r.Method == "DELETE" && q.Has("uploadId"):
		delete(f.parts, q.Get("uploadId"))
		w.WriteHeader(204)
	case r.Method == "PUT":
		f.puts++
		if r.Header.Get("If-None-Match") != "*" {
			f.fail(w, 400, "MissingPrecondition")
			return
		}
		if exists() {
			f.fail(w, 412, "PreconditionFailed")
			return
		}
		f.objects[key] = body
		w.Header().Set("ETag", fmt.Sprintf(`"%x"`, md5.Sum(body)))
	case r.Method == "HEAD" || r.Method == "GET":
		data, ok := f.objects[key]
		if !ok {
			f.fail(w, 404, "NoSuchKey")
			return
		}
		w.Header().Set("ETag", fmt.Sprintf(`"%x"`, md5.Sum(data)))
		http.ServeContent(w, r, "", time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), bytes.NewReader(data))
	default:
		f.fail(w, 405, "MethodNotAllowed")
	}
}

// dechunk strips aws-chunked framing: "<hex>[;ext]\r\n<data>\r\n" ... "0...".
func dechunk(b []byte) []byte {
	var out []byte
	for len(b) > 0 {
		i := bytes.Index(b, []byte("\r\n"))
		if i < 0 {
			break
		}
		head, _, _ := strings.Cut(string(b[:i]), ";")
		var n int
		if _, e := fmt.Sscanf(head, "%x", &n); e != nil || n == 0 || i+2+n > len(b) {
			break
		}
		out = append(out, b[i+2:i+2+n]...)
		b = b[i+2+n:]
		b = bytes.TrimPrefix(b, []byte("\r\n"))
	}
	return out
}

func s3Fixture(t *testing.T) (*fakeS3, endpoint) {
	t.Helper()
	fake := &fakeS3{objects: map[string][]byte{}, parts: map[string]map[int][]byte{}}
	srv := httptest.NewTLSServer(fake)
	t.Cleanup(srv.Close)
	s3Transport = srv.Client().Transport
	t.Cleanup(func() { s3Transport = nil })
	return fake, endpoint{Kind: "S3", Host: strings.TrimPrefix(srv.URL, "https://"), Base: "bucket/home", User: "AKIDEXAMPLE", Password: "sample", Domain: "us-east-1"}
}

func TestS3(t *testing.T) {
	fake, s := s3Fixture(t)
	fake.objects["outside.txt"] = []byte("not ours")
	fake.objects["home/existing/inner.txt"] = []byte("x")
	root := t.TempDir()
	do := func(q request) (any, error) { q.From = s; return run(root, q) }

	_, e := do(request{Op: "write", Path: "note.txt", Text: "hello"})
	check(t, e)
	if string(fake.objects["home/note.txt"]) != "hello" {
		t.Fatalf("stored %q", fake.objects["home/note.txt"])
	}
	// Create-only: a second write must not replace the object.
	if _, e = do(request{Op: "write", Path: "note.txt", Text: "other"}); e != collision {
		t.Fatal(e)
	}
	if string(fake.objects["home/note.txt"]) != "hello" {
		t.Fatal("object replaced")
	}
	v, e := do(request{Op: "text", Path: "note.txt"})
	check(t, e)
	if v != "hello" {
		t.Fatal(v)
	}
	// Folders: markers are created once and populated prefixes are not merged.
	_, e = do(request{Op: "mkdir", Path: "docs"})
	check(t, e)
	if _, ok := fake.objects["home/docs/"]; !ok {
		t.Fatal("no folder marker")
	}
	for _, name := range []string{"docs", "existing", "note.txt"} {
		if _, e = do(request{Op: "mkdir", Path: name}); e != collision {
			t.Fatal(name, e)
		}
	}
	_, e = do(request{Op: "write", Path: "docs/deep.txt", Text: "d"})
	check(t, e)
	v, e = do(request{Op: "list"})
	check(t, e)
	got := []string{}
	for _, r := range v.([]item) {
		got = append(got, fmt.Sprintf("%s:%v:%d", r.Name, r.Dir, r.Size))
	}
	sort.Strings(got)
	if strings.Join(got, " ") != "docs:true:0 existing:true:0 note.txt:false:5" {
		t.Fatal(got)
	}
	v, e = do(request{Op: "tree"})
	check(t, e)
	if len(v.([]item)) != 5 {
		t.Fatal(v)
	}
	// Objects cannot be renamed, so rename and in-place save are refused.
	if _, e = do(request{Op: "rename", Path: "note.txt", To: "moved.txt"}); e != denied {
		t.Fatal(e)
	}
	if _, e = do(request{Op: "save", Path: "note.txt", To: "b", Text: "x", Expect: "y", Ticket: rand.Text()}); e != denied {
		t.Fatal(e)
	}
	// Missing objects and bad credentials are reported, not created.
	if _, e = do(request{Op: "text", Path: "missing.txt"}); e == nil {
		t.Fatal("read a missing object")
	}
	bad := s
	bad.User = "WRONG"
	if _, e = run(root, request{Op: "list", From: bad}); e != denied {
		t.Fatal(e)
	}
	bad = s
	bad.Host = "http://plain.example"
	if _, e = run(root, request{Op: "list", From: bad}); e != unsafePath {
		t.Fatal(e)
	}
}

func TestS3LargeTransfer(t *testing.T) {
	fake, s := s3Fixture(t)
	root := t.TempDir()
	data := make([]byte, 40<<20+123)
	rand.Read(data[:1<<20])
	copy(data[len(data)-5:], "tail!")
	check(t, os.WriteFile(root+"/big.bin", data, 0600))
	_, e := run(root, request{Op: "copy", Path: "big.bin", To: "up/big.bin", Size: int64(len(data)), Dest: s})
	check(t, e)
	if fake.multipart != 1 || !bytes.Equal(fake.objects["home/up/big.bin"], data) {
		t.Fatal("multipart content mismatch", fake.multipart, len(fake.objects["home/up/big.bin"]))
	}
	// A multipart upload onto an existing key is refused at completion too.
	if _, e = run(root, request{Op: "copy", Path: "big.bin", To: "up/big.bin", Size: int64(len(data)), Dest: s}); e != collision {
		t.Fatal(e)
	}
	// Download with read-back verification.
	_, e = run(root, request{Op: "copy", Path: "up/big.bin", To: "back.bin", Size: int64(len(data)), From: s})
	check(t, e)
	back, e := os.ReadFile(root + "/back.bin")
	check(t, e)
	if !bytes.Equal(back, data) {
		t.Fatal("download mismatch")
	}
	// A wrong size never publishes a truncated or padded object as verified.
	check(t, os.WriteFile(root+"/small", []byte("abcdef"), 0600))
	if _, e = run(root, request{Op: "copy", Path: "small", To: "short", Size: 3, Dest: s}); e == nil {
		t.Fatal("size mismatch accepted")
	}
	if _, e = run(root, request{Op: "copy", Path: "small", To: "long", Size: 9, Dest: s}); e == nil {
		t.Fatal("short source accepted")
	}
}
