package engine

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestTreeAndMkdirs(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"src/b/deep", "src/a", "dst"} {
		check(t, os.MkdirAll(root+"/"+d, 0700))
	}
	for _, f := range []string{"src/top.txt", "src/b/deep/leaf.txt", "src/a/x"} {
		check(t, os.WriteFile(root+"/"+f, []byte(f), 0600))
	}
	check(t, os.Symlink(root, root+"/src/loop"))
	v, e := run(root, request{Op: "tree", Path: "src"})
	check(t, e)
	names := []string{}
	dirs := []string{}
	for _, r := range v.([]item) {
		names = append(names, r.Name)
		if r.Dir {
			dirs = append(dirs, "dst/copy/"+r.Name)
		}
	}
	if strings.Join(names, ",") != "a,b,top.txt,a/x,b/deep,b/deep/leaf.txt" {
		t.Fatal(names)
	}
	_, e = run(root, request{Op: "mkdirs", Selected: append([]string{"dst/copy"}, dirs...)})
	check(t, e)
	if st, e := os.Stat(root + "/dst/copy/b/deep"); e != nil || !st.IsDir() {
		t.Fatal("missing folder")
	}
	// Existing folders are never merged into.
	if _, e = run(root, request{Op: "mkdirs", Selected: []string{"dst/copy"}}); e == nil {
		t.Fatal("merged into an existing folder")
	}
	if _, e = run(root, request{Op: "mkdirs", Selected: []string{"dst/ok", "../escape"}}); e != unsafePath {
		t.Fatal(e)
	}
	if _, e = os.Stat(root + "/dst/ok"); e == nil {
		t.Fatal("partial creation before validation")
	}
}

func TestTreeBudget(t *testing.T) {
	calls := 0
	p := &provider{list: func(string) ([]item, error) {
		calls++
		rows := make([]item, 600)
		for i := range rows {
			rows[i] = item{Name: strings.Repeat("d", 1+i%40) + string(rune('a'+i%26)) + string(rune('a'+i/26)), Dir: true}
		}
		return rows, nil
	}}
	if _, e := tree(t.Context(), p, "."); e != tooMany {
		t.Fatal(e)
	}
	if calls > 20 {
		t.Fatal("unbounded listing", calls)
	}
}

func TestStallWatchdog(t *testing.T) {
	const stallLimit = 160 * time.Millisecond
	start := func() (context.Context, *task, context.CancelCauseFunc) {
		ctx, stop := context.WithCancelCause(t.Context())
		job := &task{}
		go watch(ctx, job, stop, stallLimit)
		return ctx, job, stop
	}
	// Silence trips the watchdog.
	ctx, _, stop := start()
	select {
	case <-ctx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("no stall detection")
	}
	if context.Cause(ctx) != stalled {
		t.Fatal(context.Cause(ctx))
	}
	stop(nil)
	// A paused job is left alone.
	ctx, job, stop := start()
	job.paused.Store(true)
	time.Sleep(4 * stallLimit)
	if ctx.Err() != nil {
		t.Fatal("paused job cancelled")
	}
	stop(nil)
	// Flowing bytes keep it alive.
	ctx, job, stop = start()
	for range 20 {
		job.seen.Add(1)
		time.Sleep(stallLimit / 5)
	}
	if ctx.Err() != nil {
		t.Fatal("active job cancelled")
	}
	stop(nil)
}

func TestStalledDownloadReported(t *testing.T) {
	prev := stallLimit
	stallLimit = 200 * time.Millisecond
	defer func() { stallLimit = prev }()
	release := make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)
	old := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	defer func() { http.DefaultTransport = old }()
	root := t.TempDir()
	s := endpoint{Kind: "WebDAV", Host: srv.URL + "/files", User: "u", Password: "sample"}
	done := make(chan error, 1)
	go func() {
		_, e := run(root, request{Op: "copy", Path: "big.bin", To: "big.bin", Size: 1000, From: s})
		done <- e
	}()
	select {
	case e := <-done:
		if e != stalled {
			t.Fatal(e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("stalled transfer never returned")
	}
	left, e := os.ReadDir(root)
	check(t, e)
	if len(left) != 0 {
		t.Fatal("local partial left behind", left)
	}
	if out := Run(root, `{"Op":"hash","Path":"x","From":{"Kind":"WebDAV","Host":"`+srv.URL+`/files","User":"u","Password":"sample"}}`); !strings.Contains(out, "Connection stalled") {
		t.Fatal(out)
	}
}
