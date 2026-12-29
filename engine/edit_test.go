package engine

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// exerciseSave drives edit, save, conflict and rename through run for one endpoint.
func exerciseSave(t *testing.T, root string, s endpoint) {
	t.Helper()
	do := func(q request) (any, error) { q.From = s; return run(root, q) }
	text := func(name string) string {
		v, e := do(request{Op: "text", Path: name})
		check(t, e)
		return v.(string)
	}
	_, e := do(request{Op: "write", Path: "note.txt", Text: "one", Ticket: rand.Text()})
	check(t, e)
	v, e := do(request{Op: "edit", Path: "note.txt"})
	check(t, e)
	opened := v.(map[string]string)
	if opened["Text"] != "one" || len(opened["Sum"]) != 64 {
		t.Fatal(opened)
	}
	// Saving keeps the previous version under the backup name.
	v, e = do(request{Op: "save", Path: "note.txt", To: "note.backup-1.txt", Text: "two", Expect: opened["Sum"], Ticket: rand.Text()})
	check(t, e)
	second := v.(string)
	if text("note.txt") != "two" || text("note.backup-1.txt") != "one" {
		t.Fatal("save content")
	}
	// A stale editor must not replace newer content.
	if _, e = do(request{Op: "save", Path: "note.txt", To: "note.backup-2.txt", Text: "stale", Expect: opened["Sum"], Ticket: rand.Text()}); e != conflict {
		t.Fatal("stale save", e)
	}
	// An occupied backup name refuses the save and keeps the original.
	if _, e = do(request{Op: "save", Path: "note.txt", To: "note.backup-1.txt", Text: "three", Expect: second, Ticket: rand.Text()}); e == nil {
		t.Fatal("backup replaced")
	}
	if text("note.txt") != "two" || text("note.backup-1.txt") != "one" {
		t.Fatal("content changed by refused save")
	}
	// The returned digest allows a further save from the same editor.
	if _, e = do(request{Op: "save", Path: "note.txt", To: "note.backup-3.txt", Text: "three", Expect: second, Ticket: rand.Text()}); e != nil {
		t.Fatal(e)
	}
	if text("note.txt") != "three" || text("note.backup-3.txt") != "two" {
		t.Fatal("second save")
	}
	// Missing guards are rejected.
	for _, q := range []request{
		{Op: "save", Path: "note.txt", To: "x", Text: "x", Ticket: rand.Text()},
		{Op: "save", Path: "note.txt", To: "x", Text: "x", Expect: second},
		{Op: "save", Path: "note.txt", To: "note.txt", Text: "x", Expect: second, Ticket: rand.Text()},
	} {
		if _, e = do(q); e != unsafePath {
			t.Fatal("unguarded save", e)
		}
	}
	// Rename never replaces an existing name.
	if _, e = do(request{Op: "rename", Path: "note.backup-1.txt", To: "note.txt"}); e == nil {
		t.Fatal("rename replaced a file")
	}
	if text("note.txt") != "three" || text("note.backup-1.txt") != "one" {
		t.Fatal("rename damaged files")
	}
	_, e = do(request{Op: "rename", Path: "note.backup-1.txt", To: "first.txt"})
	check(t, e)
	if text("first.txt") != "one" {
		t.Fatal("rename content")
	}
	if _, e = do(request{Op: "text", Path: "note.backup-1.txt"}); e == nil {
		t.Fatal("rename left the source")
	}
}

func TestSaveLocal(t *testing.T) {
	exerciseSave(t, t.TempDir(), endpoint{})
}

func TestSaveFolderDenied(t *testing.T) {
	root := t.TempDir()
	check(t, os.WriteFile(root+"/a", []byte("one"), 0600))
	s := endpoint{Kind: "Folder", Base: root}
	v, e := run("", request{Op: "edit", Path: "a", From: s})
	check(t, e)
	sum := v.(map[string]string)["Sum"]
	if _, e = run("", request{Op: "save", Path: "a", To: "b", Text: "two", Expect: sum, Ticket: rand.Text(), From: s}); e != denied {
		t.Fatal(e)
	}
	if _, e = run("", request{Op: "rename", Path: "a", To: "b", From: s}); e != denied {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(root + "/a"); string(b) != "one" {
		t.Fatal("read-only folder changed")
	}
}

func sftpFixture(t *testing.T, root string) endpoint {
	t.Helper()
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
	t.Cleanup(func() { l.Close() })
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
	return endpoint{Kind: "SFTP", Base: root, Host: l.Addr().String(), User: "tester", Password: "sample", Pin: ssh.FingerprintSHA256(key.PublicKey())}
}

func TestSaveSFTP(t *testing.T) {
	exerciseSave(t, "", sftpFixture(t, t.TempDir()))
}

// davFixture is an in-memory collection honouring If-None-Match and Overwrite: F.
func davFixture(t *testing.T) endpoint {
	t.Helper()
	var mu sync.Mutex
	objects := map[string]string{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		key := r.URL.Path
		data, found := objects[key]
		switch r.Method {
		case "PUT":
			if r.Header.Get("If-None-Match") != "*" || found {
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
			if e != nil || !found || r.Header.Get("Overwrite") != "F" {
				w.WriteHeader(400)
				return
			}
			if _, used := objects[dest.Path]; used {
				w.WriteHeader(412)
				return
			}
			objects[dest.Path] = data
			delete(objects, key)
			w.WriteHeader(201)
		default:
			w.WriteHeader(405)
		}
	}))
	t.Cleanup(srv.Close)
	prev := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = prev })
	return endpoint{Kind: "WebDAV", Host: srv.URL + "/files", User: "u", Password: "sample"}
}

func TestSaveDAV(t *testing.T) {
	exerciseSave(t, "", davFixture(t))
}

func TestSaveRestoresWhenPublishFails(t *testing.T) {
	root := t.TempDir()
	p, e := local(root)
	check(t, e)
	defer p.close()
	check(t, p.put("a", strings.NewReader("one"), 3))
	sum, e := digest(t.Context(), p, "a")
	check(t, e)
	inner := p.rename
	calls := 0
	p.rename = func(a, b string) error {
		calls++
		if calls == 2 {
			return errors.New("link dropped")
		}
		return inner(a, b)
	}
	if _, e = saveEdit(t.Context(), &task{}, p, request{Path: "a", To: "a.bak", Text: "two", Expect: sum, Ticket: rand.Text()}); e == nil || e == stranded {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(root + "/a"); string(b) != "one" {
		t.Fatal("original not restored")
	}
	// When the restore also fails the original stays under the backup name.
	calls = 0
	p.rename = func(a, b string) error {
		calls++
		if calls >= 2 {
			return errors.New("link dropped")
		}
		return inner(a, b)
	}
	if _, e = saveEdit(t.Context(), &task{}, p, request{Path: "a", To: "a.bak", Text: "two", Expect: sum, Ticket: rand.Text()}); e != stranded {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(root + "/a.bak"); string(b) != "one" {
		t.Fatal("original lost")
	}
}

func TestSaveSMB(t *testing.T) {
	if os.Getenv("PORT21_SMB_FIXTURE") != "1" {
		t.Skip("requires disposable loopback SMB fixture")
	}
	exerciseSave(t, "", smbFixture())
}

// smbFixture describes the disposable SMB server. The defaults match
// scripts/test-smb.sh. PORT21_SMB_HOST, PORT21_SMB_USER and PORT21_SMB_PASSWORD
// point the same tests at another loopback server such as Samba.
func smbFixture() endpoint {
	pick := func(name, fallback string) string {
		if v := os.Getenv(name); v != "" {
			return v
		}
		return fallback
	}
	return endpoint{Kind: "SMB", Host: pick("PORT21_SMB_HOST", "127.0.0.1:18445"), Base: pick("PORT21_SMB_SHARE", "test"), User: pick("PORT21_SMB_USER", "a"), Password: pick("PORT21_SMB_PASSWORD", "a")}
}

func smbJSON() string {
	b, _ := json.Marshal(smbFixture())
	return string(b)
}
