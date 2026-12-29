// Command sftpfixture is a disposable SFTP server for simulator integration
// runs. It binds to loopback only, accepts one fixed password and is never
// linked into the app.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:2222", "loopback address")
	password := flag.String("password", "sample", "accepted password")
	flag.Parse()
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || (host != "127.0.0.1" && host != "localhost") {
		log.Fatal("the fixture only listens on loopback")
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
		go serve(c, cfg)
	}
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
