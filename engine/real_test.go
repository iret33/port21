package engine

import (
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"
)

// The tests in this file run only against servers started by the scripts in
// scripts/. They certify behaviour of real server software on loopback.

// exerciseCreateOnly checks staged publication and collision handling.
func exerciseCreateOnly(t *testing.T, s endpoint) {
	t.Helper()
	p, e := connect(t.Context(), "", s)
	check(t, e)
	defer p.close()
	check(t, writeVerified(t.Context(), &task{}, p, "published.txt", rand.Text(), strings.NewReader("first"), 5))
	ticket := rand.Text()
	e = writeVerified(t.Context(), &task{}, p, "published.txt", ticket, strings.NewReader("other"), 5)
	if e == nil {
		t.Fatal("server replaced a published file")
	}
	v, e := run("", request{Op: "text", Path: "published.txt", From: s})
	check(t, e)
	if v != "first" {
		t.Fatal("published content changed", v)
	}
	// The refused upload stays as a partial, and a direct create onto an
	// existing name is refused as well.
	stage, _ := stageName("published.txt", ticket)
	if v, e = run("", request{Op: "text", Path: stage, From: s}); e != nil || v != "other" {
		t.Fatal("partial missing after a refused publish", e)
	}
	if e = p.put("published.txt", strings.NewReader("zzzzz"), 5); e == nil {
		t.Fatal("create replaced an existing file")
	}
	if e = p.rename(stage, "published.txt"); e == nil {
		t.Fatal("rename replaced an existing file")
	}
	if v, _ = run("", request{Op: "text", Path: "published.txt", From: s}); v != "first" {
		t.Fatal("published content changed after refused operations", v)
	}
	check(t, p.mkdir("folder"))
	if p.mkdir("folder") == nil {
		t.Fatal("mkdir accepted an existing folder")
	}
	rows, e := p.list(".")
	check(t, e)
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.Name] = r.Dir
	}
	if !seen["folder"] || seen["published.txt"] {
		t.Fatal("listing", rows)
	}
}

func TestRealSFTP(t *testing.T) {
	host := os.Getenv("PORT21_SFTP_HOST")
	if host == "" {
		t.Skip("run scripts/test-openssh.sh")
	}
	key, e := os.ReadFile(os.Getenv("PORT21_SFTP_KEYFILE"))
	check(t, e)
	s := endpoint{Kind: "SFTP", Host: host, User: os.Getenv("PORT21_SFTP_USER"), Base: os.Getenv("PORT21_SFTP_BASE"), Key: string(key), Password: os.Getenv("PORT21_SFTP_PASSPHRASE")}
	_, e = network(t.Context(), s)
	var pin fingerprint
	if !errors.As(e, &pin) || !strings.HasPrefix(string(pin), "SHA256:") {
		t.Fatal("expected a first-use fingerprint", e)
	}
	s.Pin = "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	if _, e = network(t.Context(), s); e != changed {
		t.Fatal("a different pin must block the connection", e)
	}
	s.Pin = string(pin)
	if os.Getenv("PORT21_SFTP_PASSPHRASE") != "" {
		wrong := s
		wrong.Password = "not the passphrase"
		if _, e = network(t.Context(), wrong); e == nil {
			t.Fatal("encrypted key opened with a wrong passphrase")
		}
	}
	exerciseCreateOnly(t, s)
	exerciseSave(t, "", s)
}

func TestRealDAV(t *testing.T) {
	base := os.Getenv("PORT21_DAV_URL")
	if base == "" {
		t.Skip("run scripts/test-apache-dav.sh")
	}
	pem, e := os.ReadFile(os.Getenv("PORT21_DAV_CA"))
	check(t, e)
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		t.Fatal("bad CA file")
	}
	prev := http.DefaultTransport
	http.DefaultTransport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	defer func() { http.DefaultTransport = prev }()
	s := endpoint{Kind: "WebDAV", Host: base, User: os.Getenv("PORT21_DAV_USER"), Password: os.Getenv("PORT21_DAV_PASSWORD")}
	bad := s
	bad.Password = "wrong"
	if _, e = run("", request{Op: "list", From: bad}); e != denied {
		t.Fatal("bad credentials", e)
	}
	exerciseCreateOnly(t, s)
	exerciseSave(t, "", s)
}
