// Package s3fake is an in-memory S3 look-alike for tests and simulator
// fixtures. It is never linked into the app.
package s3fake

import (
	"bytes"
	"crypto/md5"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// AccessKey is the only accepted access key ID. Signatures are not verified.
const AccessKey = "AKIDEXAMPLE"

// New returns a server for the bucket named "bucket". With a non-empty dir,
// existing files below it are loaded as objects and every stored object is
// also written there, so a test can inspect results on disk.
func New(dir string) *Server {
	f := &Server{Objects: map[string][]byte{}, parts: map[string]map[int][]byte{}, dir: dir}
	if dir != "" {
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
			if e == nil && d.Type().IsRegular() {
				if b, e := os.ReadFile(p); e == nil {
					rel, _ := filepath.Rel(dir, p)
					f.Objects[filepath.ToSlash(rel)] = b
				}
			}
			return nil
		})
	}
	return f
}

func (f *Server) persist(key string, data []byte) {
	if f.dir == "" || strings.HasSuffix(key, "/") {
		return
	}
	p := filepath.Join(f.dir, filepath.FromSlash(key))
	os.MkdirAll(filepath.Dir(p), 0700)
	os.WriteFile(p, data, 0600)
}

// Server implements the subset of the S3 REST API the provider relies on:
// ListObjectsV2 with a delimiter, HEAD, GET, conditional PUT and Multipart
// uploads whose completion honours If-None-Match.
type Server struct {
	mu        sync.Mutex
	Objects   map[string][]byte // key without the bucket name
	parts     map[string]map[int][]byte
	Multipart int
	puts      int
	dir       string
}

func (f *Server) fail(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<?xml version="1.0"?><Error><Code>%s</Code><Message>%s</Message></Error>`, code, code)
}

func (f *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !strings.Contains(r.Header.Get("Authorization"), "Credential="+AccessKey+"/") {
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
	exists := func() bool { _, ok := f.Objects[key]; return ok }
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
		for k := range f.Objects {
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
			out.Contents = append(out.Contents, content{k, len(f.Objects[k]), "2026-12-01T10:00:00.000Z", `"e"`})
			out.KeyCount++
		}
		w.Header().Set("Content-Type", "application/xml")
		xml.NewEncoder(w).Encode(out)
	case r.Method == "POST" && q.Has("uploads"):
		f.Multipart++
		id := fmt.Sprintf("upload-%d", f.Multipart)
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
		f.Objects[key] = all
		f.persist(key, all)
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
		f.Objects[key] = body
		f.persist(key, body)
		w.Header().Set("ETag", fmt.Sprintf(`"%x"`, md5.Sum(body)))
	case r.Method == "HEAD" || r.Method == "GET":
		data, ok := f.Objects[key]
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
