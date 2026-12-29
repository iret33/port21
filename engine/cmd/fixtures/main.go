// Command fixtures runs disposable loopback servers for simulator integration
// runs: SFTP with a fixed password, WebDAV over HTTPS and an S3 look-alike
// over HTTPS. The HTTPS servers use a certificate authority generated at
// start and written to -ca so a simulator can be told to trust it. Nothing
// here is linked into the app.
package main

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"port21/internal/davfake"
	"port21/internal/s3fake"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:2222", "SFTP loopback address")
	password := flag.String("password", "sample", "accepted password")
	dir := flag.String("dir", "", "folder holding dav/ and s3/ for the HTTPS fixtures")
	ca := flag.String("ca", "", "file that receives the generated CA certificate")
	rate := flag.Int("rate", 0, "SFTP bytes per second in each direction, 0 for unlimited")
	flag.Parse()
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || (host != "127.0.0.1" && host != "localhost") {
		log.Fatal("the fixture only listens on loopback")
	}
	if *dir != "" {
		if *ca == "" {
			log.Fatal("-ca is required with -dir")
		}
		cert := authority(*ca)
		secure("127.0.0.1:8443", cert, davfake.New("/files", filepath.Join(*dir, "dav"), "tester", *password))
		secure("127.0.0.1:9443", cert, s3fake.New(filepath.Join(*dir, "s3")))
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	key, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		log.Fatal(err)
	}
	cfg := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, b []byte) (*ssh.Permissions, error) {
		if string(b) == *password {
			return nil, nil
		}
		return nil, errors.New("denied")
	}}
	cfg.AddHostKey(key)
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("listening", l.Addr(), ssh.FingerprintSHA256(key.PublicKey()))
	for {
		c, err := l.Accept()
		if err != nil {
			log.Fatal(err)
		}
		if *rate > 0 {
			c = &slow{Conn: c, rate: *rate}
		}
		go serve(c, cfg)
	}
}

// slow paces a connection so a test can interrupt a transfer part way.
type slow struct {
	net.Conn
	rate int
}

func (s *slow) pace(n int) { time.Sleep(time.Duration(n) * time.Second / time.Duration(s.rate)) }
func (s *slow) Read(b []byte) (int, error) {
	if len(b) > s.rate/10+1 {
		b = b[:s.rate/10+1]
	}
	n, e := s.Conn.Read(b)
	s.pace(n)
	return n, e
}
func (s *slow) Write(b []byte) (int, error) {
	done := 0
	for done < len(b) {
		end := min(done+s.rate/10+1, len(b))
		n, e := s.Conn.Write(b[done:end])
		done += n
		if e != nil {
			return done, e
		}
		s.pace(n)
	}
	return done, nil
}

// authority creates a throwaway CA, writes its certificate to file and
// returns a leaf certificate for localhost and 127.0.0.1.
func authority(file string) tls.Certificate {
	must := func(e error) {
		if e != nil {
			log.Fatal(e)
		}
	}
	caKey, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(e)
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "port21 fixture CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(48 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	rootDER, e := x509.CreateCertificate(rand.Reader, root, root, &caKey.PublicKey, caKey)
	must(e)
	must(os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: rootDER}), 0644))
	leafKey, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(e)
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "localhost"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(47 * time.Hour),
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	leafDER, e := x509.CreateCertificate(rand.Reader, leaf, root, &leafKey.PublicKey, caKey)
	must(e)
	return tls.Certificate{Certificate: [][]byte{leafDER, rootDER}, PrivateKey: leafKey}
}

func secure(addr string, cert tls.Certificate, h http.Handler) {
	l, e := tls.Listen("tcp", addr, &tls.Config{Certificates: []tls.Certificate{cert}})
	if e != nil {
		log.Fatal(e)
	}
	fmt.Println("https", addr)
	go func() { log.Fatal(http.Serve(l, h)) }()
}

func serve(c net.Conn, cfg *ssh.ServerConfig) {
	defer c.Close()
	_, channels, requests, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	for candidate := range channels {
		channel, in, err := candidate.Accept()
		if err != nil {
			return
		}
		go func() {
			for req := range in {
				req.Reply(req.Type == "subsystem", nil)
			}
		}()
		server, err := sftp.NewServer(channel)
		if err != nil {
			return
		}
		server.Serve()
		server.Close()
	}
}
