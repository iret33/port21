package engine

import (
	"archive/zip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func TestStorage(t *testing.T) {
	root := t.TempDir()
	call := func(q request) any { v, e := run(root, q); check(t, e); return v }
	call(request{Op: "mkdir", Path: "d"})
	call(request{Op: "write", Path: "d/a", Text: "hi"})
	for _, p := range []string{"../outside", "d/a", "d/../overwrite", "/abs"} {
		if _, e := run(root, request{Op: "write", Path: p}); e == nil {
			t.Fatal(p)
		}
	}
	if call(request{Op: "text", Path: "d/a"}) != "hi" {
		t.Fatal("overwrite")
	}
	call(request{Op: "zip", Path: "d", To: "d.zip"})
	call(request{Op: "unzip", Path: "d.zip", To: "copy"})
	if call(request{Op: "text", Path: "copy/a"}) != "hi" {
		t.Fatal("zip")
	}
	f, e := os.Create(root + "/big")
	check(t, e)
	check(t, f.Truncate(128<<20))
	f.Close()
	call(request{Op: "copy", Path: "big", To: "dup", Size: 128 << 20})
	if _, e := run(root, request{Op: "copy", Path: "big", To: "partial", Size: 42}); e == nil {
		t.Fatal("short")
	}
	if _, e := os.Stat(root + "/partial"); !os.IsNotExist(e) {
		t.Fatal("partial")
	}
}
func TestZipTraversal(t *testing.T) {
	root := t.TempDir()
	f, e := os.Create(root + "/x")
	check(t, e)
	w := zip.NewWriter(f)
	_, e = w.Create("../escape")
	check(t, e)
	check(t, w.Close())
	f.Close()
	if _, e = run(root, request{Op: "unzip", Path: "x", To: "out"}); e != badZip {
		t.Fatal(e)
	}
}
func TestIntegrity(t *testing.T) {
	p := &provider{read: func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("a")), nil }}
	d := &provider{put: func(_ string, r io.Reader, _ int64) error { _, e := io.Copy(io.Discard, r); return e }, read: func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("b")), nil }}
	if transfer(t.Context(), &task{}, p, d, request{Size: 1}) != damaged {
		t.Fatal("corruption")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if !errors.Is(transfer(ctx, &task{}, p, d, request{Size: 1}), context.Canceled) {
		t.Fatal("cancel")
	}
}
func TestDAV(t *testing.T) {
	var data string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, pw, _ := r.BasicAuth()
		if pw != "sample" {
			w.WriteHeader(401)
			return
		}
		switch r.Method {
		case "PROPFIND":
			io.WriteString(w, `<multistatus xmlns="DAV:"><response><href>/files/a%20b</href><propstat><prop><getcontentlength>2</getcontentlength></prop><status>HTTP/1.1 200 OK</status></propstat></response></multistatus>`)
		case "PUT":
			if r.Header.Get("If-None-Match") != "*" || data != "" {
				w.WriteHeader(412)
				return
			}
			v, _ := io.ReadAll(r.Body)
			data = string(v)
		case "GET":
			io.WriteString(w, data)
		}
	}))
	defer srv.Close()
	prev := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = prev }()
	s := endpoint{Kind: "WebDAV", Host: srv.URL + "/files", Password: "sample"}
	p, e := dav(t.Context(), s)
	check(t, e)
	a, e := p.list(".")
	check(t, e)
	if len(a) != 1 || a[0].Name != "a b" {
		t.Fatal(a)
	}
	check(t, p.put("a b", strings.NewReader("ok"), 2))
	if p.put("a b", nil, 0) != collision {
		t.Fatal("collision")
	}
	v, e := run("", request{Op: "text", Path: "a b", From: s})
	check(t, e)
	if v != "ok" {
		t.Fatal(v)
	}
	s.Password = "wrong"
	_, e = run("", request{Op: "list", From: s})
	if e != denied {
		t.Fatal(e)
	}
	s.Host = "http://localhost"
	if _, e = dav(t.Context(), s); e == nil {
		t.Fatal("downgrade")
	}
}
func TestSFTP(t *testing.T) {
	root := t.TempDir()
	_, priv, e := ed25519.GenerateKey(rand.Reader)
	check(t, e)
	key, e := ssh.NewSignerFromKey(priv)
	check(t, e)
	cfg := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, b []byte) (*ssh.Permissions, error) {
		if string(b) == "sample" {
			return nil, nil
		}
		return nil, denied
	}}
	cfg.AddHostKey(key)
	l, e := net.Listen("tcp", "127.0.0.1:0")
	check(t, e)
	defer l.Close()
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			go func() {
				defer c.Close()
				_, ch, req, e := ssh.NewServerConn(c, cfg)
				if e != nil {
					return
				}
				go ssh.DiscardRequests(req)
				for v := range ch {
					channel, r, e := v.Accept()
					if e != nil {
						return
					}
					go func() {
						for req := range r {
							req.Reply(req.Type == "subsystem", nil)
						}
					}()
					server, e := sftp.NewServer(channel)
					if e != nil {
						return
					}
					server.Serve()
					server.Close()
				}
			}()
		}
	}()
	s := endpoint{Kind: "SFTP", Base: root, Host: l.Addr().String(), User: "tester", Password: "sample"}
	_, e = network(t.Context(), s)
	if e != fingerprint(ssh.FingerprintSHA256(key.PublicKey())) {
		t.Fatal(e)
	}
	s.Pin = "different"
	_, e = network(t.Context(), s)
	if e != changed {
		t.Fatal(e)
	}
	s.Pin = ssh.FingerprintSHA256(key.PublicKey())
	p, e := network(t.Context(), s)
	check(t, e)
	defer p.close()
	check(t, writeVerified(t.Context(), &task{}, p, "a", rand.Text(), strings.NewReader("ok"), 2))
	if writeVerified(t.Context(), &task{}, p, "a", rand.Text(), strings.NewReader("no"), 2) == nil {
		t.Fatal("SFTP overwrite")
	}
	if p.put("a", nil, 0) == nil {
		t.Fatal("collision")
	}
	v, e := run(root, request{Op: "text", Path: "a", From: s})
	check(t, e)
	if v != "ok" {
		t.Fatal(v)
	}
}

func TestSMBLoopback(t *testing.T) {
	if os.Getenv("PORT21_SMB_FIXTURE") != "1" {
		t.Skip("requires disposable loopback SMB fixture")
	}
	s := endpoint{Kind: "SMB", Host: "127.0.0.1:18445", Base: "test", User: "a", Password: "a"}
	p, e := network(t.Context(), s)
	check(t, e)
	defer p.close()
	check(t, p.put("example.txt", strings.NewReader("ok"), 2))
	rows, e := p.list(".")
	check(t, e)
	if len(rows) != 1 || rows[0].Name != "example.txt" {
		t.Fatal(rows)
	}
	text := func(name string) string {
		f, e := p.read(name)
		check(t, e)
		defer f.Close()
		b, e := io.ReadAll(f)
		check(t, e)
		return string(b)
	}
	if text("example.txt") != "ok" {
		t.Fatal("mismatch")
	}
	if p.publish == nil {
		t.Fatal("SMB must stage")
	}
	// Staged upload publishes under the final name and leaves no partial.
	check(t, writeVerified(t.Context(), &task{}, p, "staged.txt", rand.Text(), strings.NewReader("first"), 5))
	if text("staged.txt") != "first" {
		t.Fatal("staged content")
	}
	// A second upload to the same name must not replace it.
	ticket := rand.Text()
	if e := writeVerified(t.Context(), &task{}, p, "staged.txt", ticket, strings.NewReader("other"), 5); !errors.Is(e, collision) && !errors.Is(e, os.ErrExist) {
		t.Fatal("SMB overwrite", e)
	}
	if text("staged.txt") != "first" {
		t.Fatal("destination replaced")
	}
	// The raw non-replacing rename is refused by the server as well.
	stage, _ := stageName("staged.txt", ticket)
	if text(stage) != "other" {
		t.Fatal("partial must remain for review")
	}
	if e := p.rename(stage, "staged.txt"); e == nil {
		t.Fatal("server replaced on rename")
	}
	if text("staged.txt") != "first" {
		t.Fatal("destination replaced by rename")
	}
	// Recovery publishes a complete partial under a free name.
	root := t.TempDir()
	check(t, os.WriteFile(root+"/src", []byte("other"), 0600))
	if out := Run(root, `{"Op":"recover","Path":"src","To":"recovered.txt","Ticket":"`+ticket+`","Dest":{"Kind":"SMB","Host":"127.0.0.1:18445","Base":"test","User":"a","Password":"a"}}`); out != `{"value":null}` {
		t.Fatal(out)
	}
	if out := Run(root, `{"Op":"recover","Path":"src","To":"staged.txt","Ticket":"`+ticket+`","Dest":{"Kind":"SMB","Host":"127.0.0.1:18445","Base":"test","User":"a","Password":"a"}}`); out == `{"value":null}` {
		t.Fatal("recovered a missing partial")
	}
	if text("recovered.txt") != "other" || text("staged.txt") != "first" {
		t.Fatal("recovery content")
	}
}

func TestInterruptedLocal(t *testing.T) {
	root := t.TempDir()
	dst, e := local(root)
	check(t, e)
	defer dst.close()
	r, w := io.Pipe()
	go func() { w.Write([]byte("prefix")); w.CloseWithError(io.ErrUnexpectedEOF) }()
	if dst.put("wanted", r, 1024) == nil {
		t.Fatal("missing error")
	}
	r.Close()
	contents, e := os.ReadDir(root)
	check(t, e)
	if len(contents) > 0 {
		t.Fatal("partial left behind")
	}
}
func TestBridge(t *testing.T) {
	root := t.TempDir()
	if out := Run(root, `{"Op":"write","Path":"hello","Text":"world"}`); out != `{"value":null}` {
		t.Fatal(out)
	}
	if out := Run(root, `{"Op":"text","Path":"hello"}`); out != `{"value":"world"}` {
		t.Fatal(out)
	}
	if out := Run(root, `{"Op":"list","From":{"Kind":"WebDAV","Host":"http://unused","Password":"sensitive_marker"}}`); strings.Contains(out, "sensitive_marker") || !strings.Contains(out, "error") {
		t.Fatal("redaction or downgrade")
	}
}

func TestDAVPublishAndRecovery(t *testing.T) {
	var mu sync.Mutex
	objects := map[string]string{}
	failMove := true
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key := r.URL.Path
		data, found := objects[key]
		switch r.Method {
		case "PUT":
			if !strings.Contains(key, ".partial") || r.Header.Get("If-None-Match") != "*" || found {
				w.WriteHeader(412)
				return
			}
			b, e := io.ReadAll(r.Body)
			if e != nil {
				w.WriteHeader(400)
				return
			}
			objects[key] = string(b)
			w.WriteHeader(201)
		case "GET":
			if !found {
				w.WriteHeader(404)
				return
			}
			io.WriteString(w, data)
		case "MOVE":
			dest, e := url.Parse(r.Header.Get("Destination"))
			if e != nil || !found || dest.Host != r.Host || r.Header.Get("Overwrite") != "F" {
				w.WriteHeader(400)
				return
			}
			if failMove {
				failMove = false
				w.WriteHeader(503)
				return
			}
			if _, exists := objects[dest.Path]; exists {
				w.WriteHeader(412)
				return
			}
			objects[dest.Path] = data
			delete(objects, key)
			w.WriteHeader(201)
		default:
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	prev := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = prev }()
	root := t.TempDir()
	check(t, os.WriteFile(root+"/source", []byte("hello"), 0600))
	q := request{Op: "copy", Path: "source", To: "out #100%.txt", Size: 5, Ticket: rand.Text(), Dest: endpoint{Kind: "WebDAV", Host: srv.URL + "/folder"}}
	if _, e := run(root, q); e == nil {
		t.Fatal("expected MOVE failure")
	}
	q.Op = "recover"
	check(t, os.WriteFile(root+"/source", []byte("other"), 0600))
	if _, e := run(root, q); e != incomplete {
		t.Fatal("changed source")
	}
	check(t, os.WriteFile(root+"/source", []byte("hello"), 0600))
	_, e := run(root, q)
	check(t, e)
	q.Op = "copy"
	q.Ticket = rand.Text()
	check(t, os.WriteFile(root+"/source", []byte("other"), 0600))
	if _, e = run(root, q); e != collision {
		t.Fatal("collision", e)
	}
	mu.Lock()
	defer mu.Unlock()
	if objects["/folder/out #100%.txt"] != "hello" {
		t.Fatal("overwrite")
	}
}
func TestPause(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	job := &task{cancel: cancel}
	tasks.Store("pause", job)
	defer tasks.Delete("pause")
	if !Pause("pause", true) {
		t.Fatal("not registered")
	}
	done := make(chan error, 1)
	go func() { _, e := io.ReadAll(counter{ctx, strings.NewReader("ok"), job}); done <- e }()
	select {
	case <-done:
		t.Fatal("read while paused")
	case <-time.After(160 * time.Millisecond):
	}
	Pause("pause", false)
	check(t, <-done)
	if Progress("pause") != 2 {
		t.Fatal("missing bytes")
	}
	Pause("pause", true)
	Cancel("pause")
	if _, e := io.ReadAll(counter{ctx, strings.NewReader("ok"), job}); e != context.Canceled {
		t.Fatal("paused cancellation")
	}
}

func TestAuthorizedFolder(t *testing.T) {
	root := t.TempDir()
	external := t.TempDir()
	check(t, os.WriteFile(external+"/photo.jpg", []byte("test"), 0600))
	folder := endpoint{Kind: "Folder", Base: external}
	_, e := run(root, request{Op: "copy", From: folder, Path: "photo.jpg", To: "imported.jpg", Size: 4})
	check(t, e)
	if _, e = run(root, request{Op: "write", Path: "out", From: folder, Text: "x"}); e != denied {
		t.Fatal("unexpected write")
	}
	if _, e = run(root, request{Op: "copy", Path: "imported.jpg", To: "copy", Dest: folder, Size: 4}); e != denied {
		t.Fatal("unexpected export")
	}
}

func TestSelectedZip(t *testing.T) {
	root := t.TempDir()
	makeZip := func(name string, names ...string) {
		f, e := os.Create(root + "/" + name)
		check(t, e)
		w := zip.NewWriter(f)
		for _, p := range names {
			out, e := w.Create(p)
			check(t, e)
			_, e = io.WriteString(out, p)
			check(t, e)
		}
		check(t, w.Close())
		check(t, f.Close())
	}
	makeZip("ok.zip", "x/a", "x/b")
	a, e := run(root, request{Op: "contents", Path: "ok.zip"})
	check(t, e)
	if len(a.([]item)) != 2 {
		t.Fatal("bad index")
	}
	_, e = run(root, request{Op: "unzip", Path: "ok.zip", To: "dest", Selected: []string{"x/b"}})
	check(t, e)
	if _, e = os.Stat(root + "/dest/x/a"); !os.IsNotExist(e) {
		t.Fatal("unselected")
	}
	v, e := os.ReadFile(root + "/dest/x/b")
	check(t, e)
	if string(v) != "x/b" {
		t.Fatal("content")
	}
	makeZip("bad.zip", "A.txt", "a.txt")
	if _, e = run(root, request{Op: "contents", Path: "bad.zip"}); e != badZip {
		t.Fatal("duplicate")
	}
}
