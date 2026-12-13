package e2e

import (
	"context"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"net"
	"os"
	"path/filepath"
)

const (
	clientKeyFile  = "../testdata/keys/client"
	clientCertFile = "../testdata/keys/cert.pub"
)

// startAgent starts an agent holding the client key and, like with ssh-add, the
// key combined with each of the given certificates.
func startAgent(sock string, certFiles ...string) (context.CancelFunc, error) {
	// Read and parse the private key
	keyBytes, err := os.ReadFile(clientKeyFile)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.ParseRawPrivateKey(keyBytes)
	if err != nil {
		return nil, err
	}

	// Create agent and add the key
	kr := agent.NewKeyring()
	key := agent.AddedKey{
		PrivateKey: signer,
		Comment:    filepath.Base(clientKeyFile),
	}
	if err := kr.Add(key); err != nil {
		return nil, err
	}
	for _, f := range certFiles {
		cert, err := loadAuthorizedKey(f)
		if err != nil {
			return nil, err
		}
		key.Certificate = cert.(*ssh.Certificate)
		if err := kr.Add(key); err != nil {
			return nil, err
		}
	}

	// Listen on the socket and serve the agent.
	ln, err := listenAgent(sock)
	if err != nil {
		return nil, err
	}

	// Accept loop
	var conns []net.Conn
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns = append(conns, c)
			go func() {
				defer c.Close()
				agent.ServeAgent(kr, c)
			}()
		}
	}()

	// Like a stopped agent, close all client connections
	cancel := func() {
		ln.Close()
		<-done
		for _, c := range conns {
			c.Close()
		}
	}
	return cancel, nil
}
