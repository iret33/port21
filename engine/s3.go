package engine

import (
	"context"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// s3Transport is replaced by tests. Production uses the library default,
// which verifies certificates against the system trust store.
var s3Transport http.RoundTripper

// s3 serves S3 compatible object stores over HTTPS. Base is "bucket" or
// "bucket/prefix", Domain carries an optional region. Objects cannot be
// renamed, so uploads are not staged: a single PUT or a completed multipart
// upload appears atomically and carries If-None-Match so it never replaces
// an existing key on servers that honour conditional writes.
func s3(ctx context.Context, s endpoint) (*provider, error) {
	bucket, prefix, _ := strings.Cut(strings.Trim(s.Base, "/"), "/")
	if s.Host == "" || strings.ContainsAny(s.Host, "/@?# ") || bucket == "" || s.User == "" || s.Password == "" || (prefix != "" && !valid(prefix)) {
		return nil, unsafePath
	}
	c, e := minio.New(s.Host, &minio.Options{
		Creds:     credentials.NewStaticV4(s.User, s.Password, ""),
		Secure:    true,
		Region:    s.Domain,
		Transport: s3Transport,
	})
	if e != nil {
		return nil, unsafePath
	}
	key := func(p string) string {
		if k := path.Join(prefix, p); k != "." {
			return k
		}
		return ""
	}
	fail := func(e error) error {
		switch r := minio.ToErrorResponse(e); {
		case e == nil:
			return nil
		case r.StatusCode == 401 || r.StatusCode == 403:
			return denied
		case r.StatusCode == 412 || r.StatusCode == 409:
			return collision
		}
		return e
	}
	// absent reports nil only when the key certainly does not exist.
	absent := func(k string) error {
		_, e := c.StatObject(ctx, bucket, k, minio.StatObjectOptions{})
		if e == nil {
			return collision
		}
		if minio.ToErrorResponse(e).StatusCode == 404 {
			return nil
		}
		return fail(e)
	}
	create := func(k string, r io.Reader, n int64) error {
		opts := minio.PutObjectOptions{ContentType: "application/octet-stream", NumThreads: 1}
		opts.SetMatchETagExcept("*")
		info, e := c.PutObject(ctx, bucket, k, r, n, opts)
		if e != nil {
			return fail(e)
		}
		if info.Size != n {
			return damaged
		}
		return nil
	}
	return &provider{close: func() {},
		list: func(p string) ([]item, error) {
			pre := key(p)
			if pre != "" {
				pre += "/"
			}
			out := []item{}
			for o := range c.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: pre}) {
				if o.Err != nil {
					return nil, fail(o.Err)
				}
				name := strings.TrimPrefix(o.Key, pre)
				dir := strings.HasSuffix(name, "/")
				name = strings.TrimSuffix(name, "/")
				if name == "" || name == "." || strings.Contains(name, "/") || !valid(name) {
					continue
				}
				row := item{Name: name, Dir: dir}
				if !dir {
					row.Size, row.Time = o.Size, o.LastModified.UnixMilli()
				}
				out = append(out, row)
			}
			return out, nil
		},
		read: func(p string) (io.ReadCloser, error) {
			o, e := c.GetObject(ctx, bucket, key(p), minio.GetObjectOptions{})
			if e != nil {
				return nil, fail(e)
			}
			if _, e = o.Stat(); e != nil {
				o.Close()
				return nil, fail(e)
			}
			return o, nil
		},
		put: func(p string, r io.Reader, n int64) error {
			k := key(p)
			if k == "" {
				return unsafePath
			}
			if e := absent(k); e != nil {
				return e
			}
			if e := create(k, r, n); e != nil {
				return e
			}
			// A source that grew during the copy must not pass as complete.
			if extra, _ := io.ReadFull(r, make([]byte, 1)); extra > 0 {
				return damaged
			}
			return nil
		},
		// Folders are zero byte "name/" markers. A prefix that already holds
		// objects counts as an existing folder.
		mkdir: func(p string) error {
			k := key(p)
			if k == "" {
				return unsafePath
			}
			if e := absent(k); e != nil {
				return e
			}
			if e := absent(k + "/"); e != nil {
				return e
			}
			for o := range c.ListObjects(ctx, bucket, minio.ListObjectsOptions{Prefix: k + "/", MaxKeys: 1}) {
				if o.Err != nil {
					return fail(o.Err)
				}
				return collision
			}
			return create(k+"/", strings.NewReader(""), 0)
		}}, nil
}
