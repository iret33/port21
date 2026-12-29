package engine

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func TestHostileArchives(t *testing.T) {
	root := t.TempDir()
	build := func(name string, fill func(w *zip.Writer)) {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		fill(w)
		check(t, w.Close())
		check(t, os.WriteFile(root+"/"+name, b.Bytes(), 0600))
	}
	add := func(w *zip.Writer, h *zip.FileHeader, body string) {
		out, e := w.CreateHeader(h)
		check(t, e)
		_, e = io.WriteString(out, body)
		check(t, e)
	}
	refused := func(name string) {
		t.Helper()
		for _, op := range []string{"contents", "unzip"} {
			if _, e := run(root, request{Op: op, Path: name, To: "out-" + name}); e != badZip {
				t.Fatal(name, op, e)
			}
		}
		if _, e := os.Stat(root + "/out-" + name); !os.IsNotExist(e) {
			t.Fatal("refused archive created output", name)
		}
	}
	// A symbolic link entry could redirect later writes.
	build("link.zip", func(w *zip.Writer) {
		h := &zip.FileHeader{Name: "link"}
		h.SetMode(os.ModeSymlink | 0777)
		add(w, h, "/etc")
	})
	refused("link.zip")
	// Names that differ only by Unicode normalization collide on Apple file systems.
	build("norm.zip", func(w *zip.Writer) {
		add(w, &zip.FileHeader{Name: "caf\u00e9.txt"}, "a")
		add(w, &zip.FileHeader{Name: "cafe\u0301.txt"}, "b")
	})
	refused("norm.zip")
	// A central directory that claims far more output than the archive can hold.
	build("bomb.zip", func(w *zip.Writer) { add(w, &zip.FileHeader{Name: "zeros", Method: zip.Store}, "0000") })
	forged, e := os.ReadFile(root + "/bomb.zip")
	check(t, e)
	dir := bytes.Index(forged, []byte("PK\x01\x02"))
	copy(forged[dir+24:], []byte{0, 0, 0, 0xf0}) // uncompressed size, little endian
	check(t, os.WriteFile(root+"/bomb.zip", forged, 0600))
	refused("bomb.zip")
	for _, name := range []string{"/abs", "a\\b", "a/../b", "dir/./x", "nul\x00", "stream:ads"} {
		build("name.zip", func(w *zip.Writer) { add(w, &zip.FileHeader{Name: name}, "x") })
		refused("name.zip")
	}
	// Truncated and non-archive input.
	check(t, os.WriteFile(root+"/junk.zip", []byte("PK\x03\x04 not an archive"), 0600))
	refused("junk.zip")

	// A stored member whose bytes were altered fails its CRC during extraction.
	build("crc.zip", func(w *zip.Writer) {
		add(w, &zip.FileHeader{Name: "good.txt", Method: zip.Store}, "fine")
		add(w, &zip.FileHeader{Name: "data.txt", Method: zip.Store}, "original-content")
	})
	raw, e2 := os.ReadFile(root + "/crc.zip")
	check(t, e2)
	i := bytes.Index(raw, []byte("original-content"))
	raw[i] ^= 0xff
	check(t, os.WriteFile(root+"/crc.zip", raw, 0600))
	if _, e = run(root, request{Op: "unzip", Path: "crc.zip", To: "crc-out"}); e == nil {
		t.Fatal("corrupt member extracted without error")
	}
	// Extraction never writes outside its new folder or over existing names.
	check(t, os.Mkdir(root+"/taken", 0700))
	build("ok.zip", func(w *zip.Writer) { add(w, &zip.FileHeader{Name: "a.txt"}, "a") })
	if _, e = run(root, request{Op: "unzip", Path: "ok.zip", To: "taken"}); e == nil {
		t.Fatal("extracted into an existing folder")
	}
	if left, _ := os.ReadDir(root + "/taken"); len(left) != 0 {
		t.Fatal("existing folder modified")
	}
}

// dropFixture is an SFTP server whose connections can be severed on demand.
func dropFixture(t *testing.T, root string) (endpoint, func()) {
	t.Helper()
	_, priv, e := ed25519.GenerateKey(rand.Reader)
	check(t, e)
	key, e := ssh.NewSignerFromKey(priv)
	check(t, e)
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(key)
	l, e := net.Listen("tcp", "127.0.0.1:0")
	check(t, e)
	t.Cleanup(func() { l.Close() })
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, e := l.Accept()
			if e != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
			go func() {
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
	drop := func() {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			c.Close()
		}
		conns = nil
	}
	return endpoint{Kind: "SFTP", Base: root, Host: l.Addr().String(), User: "tester", Pin: ssh.FingerprintSHA256(key.PublicKey())}, drop
}

type dropAfter struct {
	r     io.Reader
	left  int
	drop  func()
	fired bool
}

func (d *dropAfter) Read(b []byte) (int, error) {
	if d.left <= 0 && !d.fired {
		d.fired = true
		d.drop()
	}
	if len(b) > 4096 {
		b = b[:4096]
	}
	n, e := d.r.Read(b)
	d.left -= n
	return n, e
}

func TestServerDisconnectDuringUpload(t *testing.T) {
	remote := t.TempDir()
	local := t.TempDir()
	s, drop := dropFixture(t, remote)
	data := make([]byte, 8<<20)
	rand.Read(data)
	check(t, os.WriteFile(local+"/movie.bin", data, 0600))
	ticket := rand.Text()

	p, e := network(t.Context(), s)
	check(t, e)
	src := &dropAfter{r: bytes.NewReader(data), left: 1 << 20, drop: drop}
	e = writeVerified(t.Context(), &task{}, p, "movie.bin", ticket, src, int64(len(data)))
	p.close()
	if e == nil {
		t.Fatal("upload reported success after the server dropped")
	}
	// The final name must not exist. Only the staged partial may remain.
	if _, e = os.Stat(remote + "/movie.bin"); !os.IsNotExist(e) {
		t.Fatal("destination published after a dropped connection")
	}
	stage, _ := stageName("movie.bin", ticket)
	st, e := os.Stat(remote + "/" + stage)
	if e != nil || st.Size() >= int64(len(data)) {
		t.Fatal("expected an incomplete staged partial", e)
	}
	// Recovery refuses an incomplete partial and never publishes or deletes it.
	if _, e = run(local, request{Op: "recover", Path: "movie.bin", To: "movie.bin", Ticket: ticket, Dest: s}); e != incomplete {
		t.Fatal(e)
	}
	if _, e = os.Stat(remote + "/movie.bin"); !os.IsNotExist(e) {
		t.Fatal("incomplete partial published")
	}
	if _, e = os.Stat(remote + "/" + stage); e != nil {
		t.Fatal("partial removed without review")
	}
	// A retry as a new copy succeeds beside the abandoned partial.
	_, e = run(local, request{Op: "copy", Path: "movie.bin", To: "movie.bin", Ticket: rand.Text(), Size: int64(len(data)), Dest: s})
	check(t, e)
	got, e := os.ReadFile(remote + "/movie.bin")
	check(t, e)
	if !bytes.Equal(got, data) {
		t.Fatal("retry content mismatch")
	}
	// A complete partial left by a drop after the last byte is recoverable.
	ticket = rand.Text()
	stage, _ = stageName("second.bin", ticket)
	check(t, os.WriteFile(remote+"/"+stage, data, 0600))
	_, e = run(local, request{Op: "recover", Path: "movie.bin", To: "second.bin", Ticket: ticket, Dest: s})
	check(t, e)
	if got, _ = os.ReadFile(remote + "/second.bin"); !bytes.Equal(got, data) {
		t.Fatal("recovered content mismatch")
	}
}

// TestFullDisk needs root to mount a small tmpfs and is skipped otherwise.
func TestFullDisk(t *testing.T) {
	if os.Getenv("PORT21_TMPFS") != "1" {
		t.Skip("set PORT21_TMPFS=1 as root to mount a 2 MiB tmpfs")
	}
	root := t.TempDir()
	check(t, os.Mkdir(root+"/small", 0700))
	if out, e := exec.Command("mount", "-t", "tmpfs", "-o", "size=2m", "tmpfs", root+"/small").CombinedOutput(); e != nil {
		t.Skip("cannot mount tmpfs: " + strings.TrimSpace(string(out)))
	}
	defer exec.Command("umount", root+"/small").Run()
	big := make([]byte, 6<<20)
	rand.Read(big)
	check(t, os.WriteFile(root+"/big.bin", big, 0600))
	check(t, os.WriteFile(root+"/small/keep.txt", []byte("keep"), 0600))
	out := Run(root, `{"Op":"copy","Path":"big.bin","To":"small/big.bin","Size":6291456}`)
	if !strings.Contains(out, "error") {
		t.Fatal("copy onto a full volume reported success", out)
	}
	left, e := os.ReadDir(root + "/small")
	check(t, e)
	if len(left) != 1 || left[0].Name() != "keep.txt" {
		t.Fatal("full volume left partial files", left)
	}
	if b, _ := os.ReadFile(root + "/small/keep.txt"); string(b) != "keep" {
		t.Fatal("existing file damaged")
	}
	if b, _ := os.ReadFile(root + "/big.bin"); !bytes.Equal(b, big) {
		t.Fatal("source damaged")
	}
	// ZIP creation on the full volume also cleans up after itself.
	check(t, os.WriteFile(root+"/small/fill.bin", make([]byte, 1<<20), 0600))
	if out = Run(root+"/small", `{"Op":"zip","Path":"fill.bin","To":"fill.zip"}`); strings.Contains(out, "error") {
		// Acceptable either way: the archive of zeros may fit. Only leftovers matter.
		t.Log(out)
	}
	left, _ = os.ReadDir(root + "/small")
	for _, f := range left {
		if strings.HasPrefix(f.Name(), ".archive-") || strings.HasPrefix(f.Name(), ".port21-") {
			t.Fatal("temporary file left behind", f.Name())
		}
	}
}

func TestSweepInterruptedLocalCopies(t *testing.T) {
	root := t.TempDir()
	check(t, os.MkdirAll(root+"/sub/.Trash", 0700))
	check(t, os.MkdirAll(root+"/.Trash", 0700))
	temp := ".port21-" + strings.Repeat("ab", 26)
	zipTemp := ".archive-" + rand.Text()
	keep := []string{"notes.txt", ".port21-TICKET0123456789ABCDEF.partial", ".port21-short", ".env", "sub/" + temp + ".txt", ".Trash/" + temp}
	for _, name := range append([]string{temp, "sub/" + temp, zipTemp}, keep...) {
		check(t, os.WriteFile(root+"/"+name, []byte(name), 0600))
	}
	v, e := run(root, request{Op: "sweep"})
	check(t, e)
	if v != 3 {
		t.Fatal("moved", v)
	}
	for _, name := range keep {
		if b, e := os.ReadFile(root + "/" + name); e != nil || string(b) != name {
			t.Fatal("touched a file that is not an engine temporary", name)
		}
	}
	for _, name := range []string{temp, "sub/" + temp, zipTemp} {
		if _, e := os.Stat(root + "/" + name); !os.IsNotExist(e) {
			t.Fatal("temporary left in place", name)
		}
	}
	trash, e := os.ReadDir(root + "/.Trash")
	check(t, e)
	if len(trash) != 4 {
		t.Fatal("temporaries must be kept in Trash", len(trash))
	}
	// A real interrupted temporary has exactly the generated shape.
	p, e := local(root)
	check(t, e)
	defer p.close()
	if v, _ = run(root, request{Op: "sweep"}); v != 0 {
		t.Fatal("second sweep moved", v)
	}
	if _, e = run(root, request{Op: "sweep", From: endpoint{Kind: "Folder", Base: root}}); e == nil {
		t.Fatal("sweep ran on a read-only folder")
	}
}

// A download cancelled part way reports the cancellation, not the error of
// the connection that was closed under it, and publishes nothing.
func TestCancelDuringDownload(t *testing.T) {
	remote := t.TempDir()
	local := t.TempDir()
	f, e := os.Create(remote + "/long.bin")
	check(t, e)
	check(t, f.Truncate(256<<20))
	check(t, f.Close())
	s := sftpFixture(t, remote)
	done := make(chan error, 1)
	go func() {
		_, e := run(local, request{Op: "copy", From: s, Path: "long.bin", To: "long.bin", ID: "cancel-download", Size: 256 << 20})
		done <- e
	}()
	for Progress("cancel-download") == 0 {
		select {
		case e := <-done:
			t.Fatal("copy ended before any progress", e)
		default:
			time.Sleep(time.Millisecond)
		}
	}
	Cancel("cancel-download")
	if e := <-done; e != context.Canceled {
		t.Fatal("expected cancellation, got", e)
	}
	left, _ := os.ReadDir(local)
	if len(left) != 0 {
		t.Fatal("cancelled download left files", left)
	}
}
