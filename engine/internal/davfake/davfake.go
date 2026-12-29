// Package davfake is a small folder-backed WebDAV server for simulator
// fixtures. It honours If-None-Match on PUT and MKCOL and Overwrite: F on
// MOVE, which is the behaviour the engine relies on. It is never linked into
// the app.
package davfake

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// New serves dir under the URL prefix with basic authentication.
func New(prefix, dir, user, password string) http.Handler {
	prefix = "/" + strings.Trim(prefix, "/")
	local := func(p string) (string, bool) {
		clean := path.Clean("/" + p)
		if clean != prefix && !strings.HasPrefix(clean, prefix+"/") {
			return "", false
		}
		return filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(clean, prefix))), true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != user || p != password {
			w.Header().Set("WWW-Authenticate", `Basic realm="fixture"`)
			w.WriteHeader(401)
			return
		}
		file, ok := local(r.URL.Path)
		if !ok {
			w.WriteHeader(404)
			return
		}
		st, statErr := os.Lstat(file)
		exists := statErr == nil
		switch r.Method {
		case "PROPFIND":
			if !exists || !st.IsDir() {
				w.WriteHeader(404)
				return
			}
			rows, _ := os.ReadDir(file)
			base := strings.TrimSuffix(path.Clean(r.URL.Path), "/")
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(207)
			fmt.Fprint(w, `<?xml version="1.0"?><D:multistatus xmlns:D="DAV:">`)
			entry := func(href string, dir bool, size int64, mod string) {
				kind := ""
				if dir {
					kind = "<D:collection/>"
				}
				var name strings.Builder
				xml.EscapeText(&name, []byte((&url.URL{Path: href}).EscapedPath()))
				fmt.Fprintf(w, `<D:response><D:href>%s</D:href><D:propstat><D:prop><D:resourcetype>%s</D:resourcetype><D:getcontentlength>%d</D:getcontentlength><D:getlastmodified>%s</D:getlastmodified></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, name.String(), kind, size, mod)
			}
			entry(base+"/", true, 0, st.ModTime().UTC().Format(http.TimeFormat))
			for _, row := range rows {
				info, e := row.Info()
				if e != nil {
					continue
				}
				entry(base+"/"+row.Name(), info.IsDir(), info.Size(), info.ModTime().UTC().Format(http.TimeFormat))
			}
			fmt.Fprint(w, `</D:multistatus>`)
		case "GET", "HEAD":
			if !exists || st.IsDir() {
				w.WriteHeader(404)
				return
			}
			http.ServeFile(w, r, file)
		case "PUT":
			if r.Header.Get("If-None-Match") != "*" || exists {
				w.WriteHeader(412)
				return
			}
			out, e := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if e != nil {
				w.WriteHeader(409)
				return
			}
			_, e = io.Copy(out, r.Body)
			if c := out.Close(); e != nil || c != nil {
				w.WriteHeader(500)
				return
			}
			w.WriteHeader(201)
		case "MKCOL":
			if exists {
				w.WriteHeader(405)
				return
			}
			if os.Mkdir(file, 0700) != nil {
				w.WriteHeader(409)
				return
			}
			w.WriteHeader(201)
		case "MOVE":
			dest, e := url.Parse(r.Header.Get("Destination"))
			if e != nil || !exists || r.Header.Get("Overwrite") != "F" {
				w.WriteHeader(400)
				return
			}
			target, ok := local(dest.Path)
			if !ok {
				w.WriteHeader(403)
				return
			}
			if _, e := os.Lstat(target); e == nil {
				w.WriteHeader(412)
				return
			}
			if os.Rename(file, target) != nil {
				w.WriteHeader(409)
				return
			}
			w.WriteHeader(201)
		default:
			w.WriteHeader(405)
		}
	})
}
