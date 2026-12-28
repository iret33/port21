package engine

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

var incomplete = errors.New("Partial does not match source. Retry as a new copy.")

// Only providers whose publish operation refuses to replace a destination
// expose this capability. In particular, SMB Share.Rename replaces files.
func stageName(to, ticket string) (string, error) {
	if ticket == "" {
		ticket = rand.Text()
	}
	if len(ticket) < 16 || len(ticket) > 64 || strings.Trim(ticket, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-") != "" {
		return "", unsafePath
	}
	return path.Join(path.Dir(to), ".port21-"+ticket+".partial"), nil
}

func writeVerified(ctx context.Context, t *task, d *provider, to, ticket string, source io.Reader, size int64) error {
	if size < 0 {
		return damaged
	}
	target := to
	if d.publish != nil {
		var err error
		target, err = stageName(to, ticket)
		if err != nil {
			return err
		}
	}
	h := sha256.New()
	if err := d.put(target, counter{ctx, io.TeeReader(source, h), t}, size); err != nil {
		return err
	}
	if t.bytes.Load() != size {
		return damaged
	}
	sum, err := digest(ctx, d, target)
	if err != nil {
		return err
	}
	if sum != fmt.Sprintf("%x", h.Sum(nil)) {
		return damaged
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if d.publish != nil {
		return d.publish(target, to)
	}
	return nil
}

// Recovery never appends to or deletes an unknown file. A dropped connection
// after the last byte can be recovered without uploading the source again.
func recoverUpload(ctx context.Context, p, d *provider, q request) error {
	if d.publish == nil || q.Ticket == "" {
		return unsafePath
	}
	stage, e := stageName(q.To, q.Ticket)
	if e != nil {
		return e
	}
	a, e := digest(ctx, p, q.Path)
	if e != nil {
		return e
	}
	b, e := digest(ctx, d, stage)
	if e != nil {
		return e
	}
	if a != b {
		return incomplete
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	return d.publish(stage, q.To)
}

var conflict = errors.New("File changed since it was opened. Save as a new file instead.")
var stranded = errors.New("Save interrupted. The previous version is under its backup name.")

// saveEdit replaces an edited text file only when its content still matches
// what the editor opened. The previous version is kept under q.To. Every
// step uses create-only writes and non-replacing renames.
func saveEdit(ctx context.Context, t *task, d *provider, q request) (any, error) {
	if d.rename == nil {
		return nil, denied
	}
	if q.Expect == "" || q.To == "" || q.To == "." || q.Path == "." || q.To == q.Path {
		return nil, unsafePath
	}
	stage, e := stageName(q.Path, q.Ticket)
	if e != nil || q.Ticket == "" {
		return nil, unsafePath
	}
	unchanged := func() error {
		sum, e := digest(ctx, d, q.Path)
		if e != nil {
			return e
		}
		if sum != q.Expect {
			return conflict
		}
		return nil
	}
	if e = unchanged(); e != nil {
		return nil, e
	}
	h := sha256.New()
	size := int64(len(q.Text))
	if e = d.put(stage, counter{ctx, io.TeeReader(strings.NewReader(q.Text), h), t}, size); e != nil {
		return nil, e
	}
	want := fmt.Sprintf("%x", h.Sum(nil))
	got, e := digest(ctx, d, stage)
	if e != nil {
		return nil, e
	}
	if got != want {
		return nil, damaged
	}
	if e = unchanged(); e != nil {
		return nil, e
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	if e = d.rename(q.Path, q.To); e != nil {
		return nil, e
	}
	if e = d.rename(stage, q.Path); e != nil {
		if d.rename(q.To, q.Path) != nil {
			return nil, stranded
		}
		return nil, e
	}
	return want, nil
}
