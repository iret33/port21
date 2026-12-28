package engine

import (
	"context"
	"encoding/xml"
	"errors"
	smb "github.com/cloudsoda/go-smb2"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
)

var changed = errors.New("Host key changed. Connection blocked.")
var denied = errors.New("Access denied. Check account and permissions.")

type fingerprint string

func (f fingerprint) Error() string { return string(f) }
func network(ctx context.Context, s endpoint) (*provider, error) {
	addr := s.Host
	if _, _, e := net.SplitHostPort(addr); e != nil {
		port := "22"
		if s.Kind == "SMB" {
			port = "445"
		}
		addr = net.JoinHostPort(addr, port)
	}
	raw, e := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, "tcp", addr)
	if e != nil {
		return nil, e
	}
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	closeConn := func() { stop(); raw.Close() }
	ok := false
	defer func() {
		if !ok {
			closeConn()
		}
	}()
	raw.SetDeadline(time.Now().Add(25 * time.Second))
	var ls func(string) ([]os.FileInfo, error)
	var open func(string, int, os.FileMode) (io.ReadWriteCloser, error)
	var mkdir func(string) error
	var done func()
	var publish, unguarded func(string, string) error
	name := func(p string) string { return path.Join("/", s.Base, p) }
	if s.Kind == "SFTP" {
		auth := ssh.Password(s.Password)
		if s.Key != "" {
			k, e := ssh.ParsePrivateKey([]byte(s.Key))
			if e != nil && s.Password != "" {
				k, e = ssh.ParsePrivateKeyWithPassphrase([]byte(s.Key), []byte(s.Password))
			}
			if e != nil {
				return nil, e
			}
			auth = ssh.PublicKeys(k)
		}
		var trust error
		cfg := &ssh.ClientConfig{User: s.User, Auth: []ssh.AuthMethod{auth}, HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			fp := ssh.FingerprintSHA256(k)
			if s.Pin == "" {
				trust = fingerprint(fp)
			} else if s.Pin != fp {
				trust = changed
			}
			return trust
		}}
		c, ch, req, e := ssh.NewClientConn(raw, addr, cfg)
		if trust != nil {
			return nil, trust
		}
		if e != nil {
			return nil, e
		}
		client := ssh.NewClient(c, ch, req)
		fs, e := sftp.NewClient(client)
		if e != nil {
			return nil, e
		}
		// SSH_FXP_RENAME rejects existing files. Do not use PosixRename.
		publish = func(tmp, to string) error { return fs.Rename(name(tmp), name(to)) }
		ls = fs.ReadDir
		mkdir = fs.Mkdir
		open = func(p string, f int, _ os.FileMode) (io.ReadWriteCloser, error) { return fs.OpenFile(p, f) }
		done = func() { fs.Close(); client.Close() }
	} else {
		if s.Base == "" || strings.ContainsAny(s.Base, "/\\") || s.User == "" {
			return nil, unsafePath
		}
		dial := smb.Dialer{Negotiator: smb.Negotiator{RequireMessageSigning: true}, Initiator: &smb.NTLMInitiator{User: s.User, Password: s.Password, Domain: s.Domain}}
		session, e := dial.DialConn(ctx, raw, addr)
		if e != nil {
			return nil, e
		}
		share, e := session.WithContext(ctx).Mount(s.Base)
		if e != nil {
			return nil, e
		}
		name = func(p string) string { return strings.ReplaceAll(p, "/", "\\") }
		ls = share.ReadDir
		mkdir = func(p string) error { return share.Mkdir(p, 0700) }
		open = func(p string, f int, m os.FileMode) (io.ReadWriteCloser, error) { return share.OpenFile(p, f, m) }
		// Share.Rename replaces an existing target, so only the vendored
		// non-replacing variant is used. The Lstat is a second guard for
		// servers that ignore the ReplaceIfExists flag.
		publish = func(tmp, to string) error {
			var status *smb.ResponseError
			if _, e := share.Lstat(name(to)); e == nil {
				return collision
			} else if !errors.Is(e, os.ErrNotExist) && !(errors.As(e, &status) && status.Code == 0xC000000F) { // STATUS_NO_SUCH_FILE
				return e
			}
			e := share.RenameNoReplace(name(tmp), name(to))
			if e != nil {
				// Some servers answer a refused rename with access denied.
				if _, x := share.Lstat(name(to)); x == nil {
					return collision
				}
			}
			return e
		}
		unguarded = func(a, b string) error { return share.RenameNoReplace(name(a), name(b)) }
		done = func() { share.Umount(); session.Logoff() }
	}
	raw.SetDeadline(time.Time{})
	ok = true
	return &provider{publish: publish, rename: publish, raw: unguarded, close: func() { raw.SetDeadline(time.Now().Add(2 * time.Second)); done(); closeConn() },
		list: func(p string) ([]item, error) {
			a, e := ls(name(p))
			out := []item{}
			for _, f := range a {
				if valid(f.Name()) && f.Name() != "." && !strings.Contains(f.Name(), "/") && (f.IsDir() || f.Mode().IsRegular()) {
					out = append(out, entry(f))
				}
			}
			return out, e
		},
		read:  func(p string) (io.ReadCloser, error) { return open(name(p), os.O_RDONLY, 0) },
		mkdir: func(p string) error { return mkdir(name(p)) },
		put: func(p string, r io.Reader, n int64) error {
			w, e := open(name(p), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if e != nil {
				return e
			}
			m, e := io.Copy(w, r)
			c := w.Close()
			if e != nil {
				return e
			}
			if m != n {
				return damaged
			}
			return c
		}}, nil
}

type multistatus struct {
	Entries []struct {
		Href  string `xml:"href"`
		Props []struct {
			Status string `xml:"status"`
			Prop   struct {
				Dir      *struct{} `xml:"resourcetype>collection"`
				Size     int64     `xml:"getcontentlength"`
				Modified string    `xml:"getlastmodified"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

func dav(ctx context.Context, s endpoint) (*provider, error) {
	u, e := url.Parse(s.Host)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, unsafePath
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	do := func(method, p string, body io.Reader, n int64, moveTo ...string) (io.ReadCloser, error) {
		dest := *u
		dest.Path = path.Join("/", u.Path, p)
		dest.RawPath = ""
		if method == "PROPFIND" {
			dest.Path = strings.TrimSuffix(dest.Path, "/") + "/"
			dest.RawPath = ""
		}
		if n == 0 {
			if body != nil {
				b, x := io.ReadAll(io.LimitReader(body, 1))
				if x != nil {
					return nil, x
				}
				if len(b) > 0 {
					return nil, damaged
				}
			}
			body = nil
		}
		req, e := http.NewRequestWithContext(ctx, method, dest.String(), body)
		if e != nil {
			return nil, e
		}
		if method == "MOVE" {
			target := *u
			target.Path = path.Join("/", u.Path, moveTo[0])
			target.RawPath = ""
			req.Header.Set("Destination", target.String())
			req.Header.Set("Overwrite", "F")
		}
		req.Header.Set("Accept-Encoding", "identity")
		req.SetBasicAuth(s.User, s.Password)
		req.ContentLength = n
		if method == "PROPFIND" {
			req.Header.Set("Depth", "1")
		}
		if method == "PUT" || method == "MKCOL" {
			req.Header.Set("If-None-Match", "*")
		}
		resp, e := client.Do(req)
		if e != nil {
			return nil, e
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 || (method == "MOVE" && resp.StatusCode != 201) || (method == "GET" && resp.StatusCode != 200) {
			resp.Body.Close()
			switch resp.StatusCode {
			case 401, 403:
				return nil, denied
			case 412, 405:
				return nil, collision
			}
			return nil, errors.New("DAV status")
		}
		return resp.Body, nil
	}
	send := func(method, p string, b io.Reader, n int64) error {
		r, e := do(method, p, b, n)
		if e == nil {
			r.Close()
		}
		return e
	}
	move := func(tmp, to string) error {
		r, e := do("MOVE", tmp, nil, 0, to)
		if e == nil {
			r.Close()
		}
		return e
	}
	return &provider{close: client.CloseIdleConnections, publish: move, rename: move,
		put:   func(p string, b io.Reader, n int64) error { return send("PUT", p, b, n) },
		mkdir: func(p string) error { return send("MKCOL", p, nil, 0) },
		read:  func(p string) (io.ReadCloser, error) { return do("GET", p, nil, 0) },
		list: func(p string) ([]item, error) {
			r, e := do("PROPFIND", p, nil, 0)
			if e != nil {
				return nil, e
			}
			defer r.Close()
			var m multistatus
			if e = xml.NewDecoder(io.LimitReader(r, 32<<20)).Decode(&m); e != nil {
				return nil, e
			}
			a := []item{}
			base := path.Join("/", u.Path, p)
			if base == "." {
				base = "/"
			}
			for _, v := range m.Entries {
				ref, e := url.Parse(v.Href)
				if e != nil {
					continue
				}
				full := path.Clean(ref.Path)
				if !path.IsAbs(full) {
					full = path.Join(base, full)
				}
				if full == base || path.Dir(full) != base || !valid(path.Base(full)) {
					continue
				}
				for _, g := range v.Props {
					if strings.Contains(g.Status, " 200 ") {
						f := g.Prop
						t, e := http.ParseTime(f.Modified)
						var ms int64
						if e == nil {
							ms = t.UnixMilli()
						}
						a = append(a, item{path.Base(full), f.Dir != nil, f.Size, ms, ""})
						break
					}
				}
			}
			return a, nil
		}}, nil
}
