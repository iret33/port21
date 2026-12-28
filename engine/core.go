// Package engine exposes a narrow synchronous bridge for Swift worker queues.
package engine

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

type endpoint struct{ Kind, Host, User, Password, Key, Pin, Base, Domain string }
type request struct {
	Selected                       []string
	Op, Path, To, Text, ID, Ticket string
	From, Dest                     endpoint
	Size                           int64
}
type item struct {
	Name       string
	Dir        bool
	Size, Time int64
	Mode       string
}
type provider struct {
	list    func(string) ([]item, error)
	read    func(string) (io.ReadCloser, error)
	put     func(string, io.Reader, int64) error
	mkdir   func(string) error
	close   func()
	local   *os.Root
	publish func(stage, to string) error
}
type task struct {
	bytes  atomic.Int64
	cancel context.CancelFunc
	paused atomic.Bool
}

var tasks sync.Map

func Progress(id string) int64 {
	if t, ok := tasks.Load(id); ok {
		return t.(*task).bytes.Load()
	}
	return 0
}

// Pause gates source reads while the existing connection stays alive.
func Pause(id string, paused bool) bool {
	if v, ok := tasks.Load(id); ok {
		v.(*task).paused.Store(paused)
		return true
	}
	return false
}
func Cancel(id string) {
	if t, ok := tasks.Load(id); ok {
		t.(*task).cancel()
	}
}

var unsafePath = errors.New("Invalid path")
var collision = errors.New("Name already in use")
var damaged = errors.New("Verification failed. Check destination before retrying.")

func valid(p string) bool {
	return fs.ValidPath(p) && !strings.ContainsAny(p, "\\\x00\r\n") && utf8.ValidString(p)
}
func entry(f fs.FileInfo) item {
	return item{f.Name(), f.IsDir(), f.Size(), f.ModTime().UnixMilli(), f.Mode().String()}
}
func local(root string) (*provider, error) {
	r, e := os.OpenRoot(root)
	if e != nil {
		return nil, e
	}
	return &provider{local: r, close: func() { r.Close() }, list: func(p string) ([]item, error) {
		a, e := fs.ReadDir(r.FS(), p)
		out := []item{}
		for _, d := range a {
			if f, x := d.Info(); x == nil && (f.IsDir() || f.Mode().IsRegular()) && valid(f.Name()) {
				out = append(out, entry(f))
			}
		}
		return out, e
	},
		read:  func(p string) (io.ReadCloser, error) { return r.Open(p) },
		mkdir: func(p string) error { return r.Mkdir(p, 0700) },
		put: func(p string, src io.Reader, n int64) error {
			temp := path.Join(path.Dir(p), fmt.Sprintf(".port21-%x", rand.Text()))
			f, e := r.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if e != nil {
				return e
			}
			defer r.Remove(temp)
			m, e := io.Copy(f, src)
			if e == nil {
				e = f.Sync()
			}
			c := f.Close()
			if e != nil {
				return e
			}
			if c != nil {
				return c
			}
			if m != n {
				return damaged
			}
			return r.Link(temp, p)
		}}, nil
}
func connect(ctx context.Context, root string, s endpoint) (*provider, error) {
	switch s.Kind {
	case "Folder":
		p, e := local(s.Base)
		if e != nil {
			return nil, e
		}
		p.local = nil
		p.put = func(string, io.Reader, int64) error { return denied }
		p.mkdir = func(string) error { return denied }
		return p, nil
	case "", "Local":
		return local(root)
	case "WebDAV":
		return dav(ctx, s)
	case "SFTP", "SMB":
		return network(ctx, s)
	}
	return nil, unsafePath
}

type counter struct {
	ctx context.Context
	r   io.Reader
	t   *task
}

func (c counter) Read(b []byte) (int, error) {
	if e := c.ctx.Err(); e != nil {
		return 0, e
	}
	for c.t != nil && c.t.paused.Load() {
		select {
		case <-c.ctx.Done():
			return 0, c.ctx.Err()
		case <-time.After(120 * time.Millisecond):
		}
	}
	n, e := c.r.Read(b)
	if c.t != nil {
		c.t.bytes.Add(int64(n))
	}
	return n, e
}
func digest(ctx context.Context, p *provider, name string) (string, error) {
	f, e := p.read(name)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, counter{ctx, f, nil})
	return fmt.Sprintf("%x", h.Sum(nil)), e
}
func transfer(ctx context.Context, t *task, p, d *provider, q request) error {
	if q.Size < 0 {
		return damaged
	}
	f, e := p.read(q.Path)
	if e != nil {
		return e
	}
	defer f.Close()
	return writeVerified(ctx, t, d, q.To, q.Ticket, f, q.Size)
}
func run(root string, q request) (any, error) {
	if q.Path == "" {
		q.Path = "."
	}
	if !valid(q.Path) || (q.To != "" && !valid(q.To)) {
		return nil, unsafePath
	}
	ctx, cancel := context.WithCancel(context.Background())
	if q.Op == "list" || q.Op == "mkdir" || q.Op == "text" {
		timed, stop := context.WithTimeout(ctx, 45*time.Second)
		defer stop()
		ctx = timed
	}
	defer cancel()
	t := &task{cancel: cancel}
	if q.ID != "" {
		if _, busy := tasks.LoadOrStore(q.ID, t); busy {
			return nil, collision
		}
		defer tasks.Delete(q.ID)
	}
	p, e := connect(ctx, root, q.From)
	if e != nil {
		return nil, e
	}
	defer p.close()
	switch q.Op {
	case "list":
		return p.list(q.Path)
	case "mkdir":
		return nil, p.mkdir(q.Path)
	case "write":
		return nil, writeVerified(ctx, t, p, q.Path, q.Ticket, strings.NewReader(q.Text), int64(len(q.Text)))
	case "hash":
		return digest(ctx, p, q.Path)
	case "text":
		f, e := p.read(q.Path)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, 1048577))
		if e != nil {
			return nil, e
		}
		if len(b) > 1048576 || !utf8.Valid(b) || strings.ContainsRune(string(b), 0) {
			return nil, badText
		}
		return string(b), nil
	case "copy", "recover":
		if q.To == "" {
			return nil, unsafePath
		}
		d, e := connect(ctx, root, q.Dest)
		if e != nil {
			return nil, e
		}
		defer d.close()
		if q.Op == "recover" {
			return nil, recoverUpload(ctx, p, d, q)
		}
		return nil, transfer(ctx, t, p, d, q)
	case "zip", "unzip", "scan", "contents":
		if p.local != nil {
			return archive(p.local, q)
		}
	}
	return nil, unsafePath
}

var badText = errors.New("Editor requires UTF-8 text up to 1 MiB")

func Run(root, input string) (result string) {
	defer func() {
		if recover() != nil {
			result = `{"error":"Engine failure"}`
		}
	}()
	var q request
	if json.Unmarshal([]byte(input), &q) != nil {
		return `{"error":"Invalid request"}`
	}
	value, e := run(root, q)
	out := map[string]any{"value": value}
	if e != nil {
		msg := "Operation failed. Check access, credentials, free space and connectivity."
		var pin fingerprint
		switch {
		case errors.As(e, &pin):
			msg = string(pin)
		case errors.Is(e, os.ErrExist), errors.Is(e, collision):
			msg = collision.Error()
		case errors.Is(e, context.Canceled):
			msg = "Cancelled"
		case e == incomplete || e == unsafePath || e == damaged || e == badText || e == badZip || e == changed || e == denied:
			msg = e.Error()
		}
		out = map[string]any{"error": msg}
	}
	b, _ := json.Marshal(out)
	return string(b)
}
