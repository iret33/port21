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
