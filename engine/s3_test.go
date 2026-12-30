package engine

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"net/http/httptest"
	"os"
	"port21/internal/s3fake"
	"sort"
	"strings"
	"testing"
)

func s3Fixture(t *testing.T) (*s3fake.Server, endpoint) {
	t.Helper()
	fake := s3fake.New("")
	srv := httptest.NewTLSServer(fake)
	t.Cleanup(srv.Close)
	s3Transport = srv.Client().Transport
	t.Cleanup(func() { s3Transport = nil })
	return fake, endpoint{Kind: "S3", Host: strings.TrimPrefix(srv.URL, "https://"), Base: "bucket/home", User: s3fake.AccessKey, Password: "sample", Domain: "us-east-1"}
}

func TestS3(t *testing.T) {
	fake, s := s3Fixture(t)
	fake.Objects["outside.txt"] = []byte("not ours")
	fake.Objects["home/existing/inner.txt"] = []byte("x")
	root := t.TempDir()
	do := func(q request) (any, error) { q.From = s; return run(root, q) }

	_, e := do(request{Op: "write", Path: "note.txt", Text: "hello"})
	check(t, e)
	if string(fake.Objects["home/note.txt"]) != "hello" {
		t.Fatalf("stored %q", fake.Objects["home/note.txt"])
	}
	// Create-only: a second write must not replace the object.
	if _, e = do(request{Op: "write", Path: "note.txt", Text: "other"}); e != collision {
		t.Fatal(e)
	}
	if string(fake.Objects["home/note.txt"]) != "hello" {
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
	if _, ok := fake.Objects["home/docs/"]; !ok {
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
	if fake.Multipart != 1 || !bytes.Equal(fake.Objects["home/up/big.bin"], data) {
		t.Fatal("multipart content mismatch", fake.Multipart, len(fake.Objects["home/up/big.bin"]))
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
