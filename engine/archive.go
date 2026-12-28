package engine

import (
	"archive/zip"
	"crypto/rand"
	"errors"
	"golang.org/x/text/unicode/norm"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

var badZip = errors.New("Invalid ZIP, unsafe paths or expansion budget exceeded")

func archive(r *os.Root, q request) (any, error) {
	if q.Op == "scan" {
		a := []item{}
		e := fs.WalkDir(r.FS(), q.Path, func(p string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.Type().IsRegular() {
				f, e := d.Info()
				if e != nil {
					return e
				}
				i := entry(f)
				i.Name = p
				a = append(a, i)
			}
			return nil
		})
		return a, e
	}
	if (q.To == "" || q.To == ".") && q.Op != "contents" {
		return nil, unsafePath
	}
	f, e := r.Open(q.Path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if q.Op == "zip" {
		tmp := ".archive-" + rand.Text()
		w, e := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return nil, e
		}
		defer r.Remove(tmp)
		z := zip.NewWriter(w)
		if st.IsDir() {
			sub, x := r.OpenRoot(q.Path)
			if x != nil {
				w.Close()
				return nil, x
			}
			defer sub.Close()
			e = z.AddFS(sub.FS())
		} else {
			var dst io.Writer
			dst, e = z.Create(path.Base(q.Path))
			if e == nil {
				_, e = io.Copy(dst, f)
			}
		}
		end := z.Close()
		c := w.Close()
		if e != nil {
			return nil, e
		}
		if end != nil {
			return nil, end
		}
		if c != nil {
			return nil, c
		}
		return nil, r.Link(tmp, q.To)
	}
	z, e := zip.NewReader(f, st.Size())
	if e != nil || len(z.File) > 10000 {
		return nil, badZip
	}
	remaining := uint64(4 << 30)
	seen := map[string]bool{}
	files := map[string]bool{}
	entries := []item{}
	for _, v := range z.File {
		name := strings.TrimSuffix(v.Name, "/")
		if !valid(name) || name == "." || (!v.Mode().IsRegular() && !v.Mode().IsDir()) || v.UncompressedSize64 > remaining || v.UncompressedSize64 > 1000*(v.CompressedSize64+1024) {
			return nil, badZip
		}
		key := strings.ToLower(norm.NFC.String(name))
		if seen[key] || v.Flags&1 != 0 || v.CompressedSize64 > uint64(st.Size()) || strings.ContainsRune(name, ':') {
			return nil, badZip
		}
		seen[key] = true
		if !v.FileInfo().IsDir() {
			files[name] = true
			row := entry(v.FileInfo())
			row.Name = name
			entries = append(entries, row)
		}
		remaining -= v.UncompressedSize64
	}
	if q.Op == "contents" {
		return entries, nil
	}
	selected := map[string]bool{}
	for _, s := range q.Selected {
		if !files[s] {
			return nil, badZip
		}
		selected[s] = true
	}
	if q.Selected != nil && len(selected) == 0 {
		return nil, badZip
	}
	if e = r.Mkdir(q.To, 0700); e != nil {
		return nil, e
	}
	out, e := r.OpenRoot(q.To)
	if e != nil {
		return nil, e
	}
	defer out.Close()
	for _, v := range z.File {
		if len(selected) > 0 && !selected[v.Name] {
			continue
		}
		if v.FileInfo().IsDir() {
			e = out.MkdirAll(strings.TrimSuffix(v.Name, "/"), 0700)
		} else {
			if e = out.MkdirAll(path.Dir(v.Name), 0700); e != nil {
				return nil, e
			}
			src, x := v.Open()
			if x != nil {
				return nil, x
			}
			dst, x := out.OpenFile(v.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if x != nil {
				src.Close()
				return nil, x
			}
			_, e = io.Copy(dst, io.LimitReader(src, int64(v.UncompressedSize64)+1))
			src.Close()
			c := dst.Close()
			if e == nil {
				e = c
			}
		}
		if e != nil {
			return nil, e
		}
	}
	return nil, nil
}
