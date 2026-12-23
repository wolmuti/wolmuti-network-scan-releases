// Package tools implements the network utilities offered next to the scanner.
package tools

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"unscan/internal/store"
)

// HostKeys remembers the SSH keys the user accepted.
type HostKeys struct {
	f *store.File[map[string]string]
}

// OpenHostKeys loads the accepted keys from path.
func OpenHostKeys(path string, key *store.Key) (*HostKeys, error) {
	f, err := store.Open(path, key, map[string]string{})
	return &HostKeys{f}, err
}

// HostKeyError asks the user to confirm the identity of a server.
type HostKeyError struct {
	Fingerprint string `json:"fingerprint"`
	KeyType     string `json:"keyType"`
	Changed     bool   `json:"changed"` // a different key was accepted before
}

func (e *HostKeyError) Error() string { return "unverified host key " + e.Fingerprint }

// SSHTarget is what the user fills in to open an SSH or SFTP session.
// Credentials stay in memory only for the duration of the login.
type SSHTarget struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	User       string `json:"user"`
	Password   string `json:"password"`
	Key        string `json:"key"`
	Passphrase string `json:"passphrase"`
	Accept     string `json:"accept"` // fingerprint confirmed by the user
}

// Dial opens an authenticated SSH connection. It returns *HostKeyError when
// the server key is unknown, or differs from the accepted one.
func (k *HostKeys) Dial(t SSHTarget) (*ssh.Client, error) {
	if t.Port == 0 {
		t.Port = 22
	}
	addr := net.JoinHostPort(t.Host, strconv.Itoa(t.Port))
	var auth []ssh.AuthMethod
	if t.Key != "" {
		var signer ssh.Signer
		var err error
		if t.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(t.Key), []byte(t.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(t.Key))
		}
		if err != nil {
			return nil, fmt.Errorf("private key: %w", err)
		}
		auth = append(auth, ssh.PublicKeys(signer))
	}
	if t.Password != "" {
		auth = append(auth, ssh.Password(t.Password), ssh.KeyboardInteractive(
			func(_, _ string, questions []string, echos []bool) ([]string, error) {
				a := make([]string, len(questions))
				for i := range a {
					if !echos[i] { // only hidden prompts ask for the password
						a[i] = t.Password
					}
				}
				return a, nil
			}))
	}
	var unverified *HostKeyError
	cfg := &ssh.ClientConfig{User: t.User, Auth: auth, Timeout: 10 * time.Second, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		fp, enc := ssh.FingerprintSHA256(key), key.Type()+" "+base64.StdEncoding.EncodeToString(key.Marshal())
		var known string
		k.f.View(func(m map[string]string) { known = m[addr] })
		if known == enc {
			return nil
		}
		if t.Accept == "" || t.Accept != fp {
			unverified = &HostKeyError{fp, key.Type(), known != ""}
			return unverified
		}
		return k.f.Update(func(m *map[string]string) error { (*m)[addr] = enc; return nil })
	}}
	// Ask for the key type already accepted, otherwise a server that owns
	// several keys would look as if it had changed identity.
	k.f.View(func(m map[string]string) {
		var kt string
		if fmt.Sscan(m[addr], &kt); kt != "" && t.Accept == "" {
			cfg.HostKeyAlgorithms = []string{kt}
			if kt == ssh.KeyAlgoRSA {
				cfg.HostKeyAlgorithms = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA}
			}
		}
	})
	c, err := ssh.Dial("tcp", addr, cfg)
	var neg *ssh.AlgorithmNegotiationError
	if errors.As(err, &neg) && cfg.HostKeyAlgorithms != nil {
		cfg.HostKeyAlgorithms = nil // the server dropped that key type
		c, err = ssh.Dial("tcp", addr, cfg)
	}
	if unverified != nil {
		return nil, unverified
	}
	// Servers that refuse keyboard-interactive make the library report a
	// protocol error instead of a failed login.
	if err != nil && strings.Contains(err.Error(), "unexpected message type 51") {
		err = errors.New("ssh: unable to authenticate")
	}
	return c, err
}
