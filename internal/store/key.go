package store

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/crypto/scrypt"
)

// Key encrypts the files of the archive with AES-256-GCM. It is random and
// kept in vaultFile, itself encrypted with a key derived from the password, so
// changing the password does not rewrite the archive. A nil Key means that
// nothing is encrypted.
type Key struct {
	secret []byte
	aead   cipher.AEAD
}

const vaultFile = "vault.json"

var magic = []byte("UNSCRYPT1\n")

// ErrPassword is returned for a wrong password.
var ErrPassword = errors.New("wrong password")

var errEncrypted = errors.New("encrypted file: the password is needed")

type vault struct {
	Salt   []byte `json:"salt"`
	N      int    `json:"n"`
	Secret []byte `json:"secret"`
}

func newKey(secret []byte) *Key {
	b, err := aes.NewCipher(secret)
	if err != nil {
		panic(err) // the length is always right
	}
	a, _ := cipher.NewGCMWithRandomNonce(b)
	return &Key{secret, a}
}

func (k *Key) seal(b []byte) []byte {
	if k == nil {
		return b
	}
	return k.aead.Seal(bytes.Clone(magic), nil, b, nil)
}

// open also accepts files written before the password was set.
func (k *Key) open(b []byte) ([]byte, error) {
	if !bytes.HasPrefix(b, magic) {
		return b, nil
	}
	if k == nil {
		return nil, errEncrypted
	}
	return k.aead.Open(nil, nil, b[len(magic):], nil)
}

func derive(password string, salt []byte, n int) (*Key, error) {
	b, err := scrypt.Key([]byte(password), salt, n, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	return newKey(b), nil
}

// Protected reports whether the archive in dir has a password.
func Protected(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, vaultFile))
	return !errors.Is(err, fs.ErrNotExist)
}

// Unlock returns the key of the archive.
func Unlock(dir, password string) (*Key, error) {
	b, err := os.ReadFile(filepath.Join(dir, vaultFile))
	if err != nil {
		return nil, err
	}
	var v vault
	if err := json.Unmarshal(b, &v); err != nil {
		return nil, err
	}
	if v.N > 1<<20 {
		return nil, errors.New("damaged password file")
	}
	k, err := derive(password, v.Salt, v.N)
	if err != nil {
		return nil, err
	}
	secret, err := k.open(v.Secret)
	if err != nil || len(secret) != 32 {
		return nil, ErrPassword
	}
	return newKey(secret), nil
}

// Protect sets or changes the password of the archive. k is the current key,
// nil when there is none. The files are encrypted by a following Convert.
func Protect(dir string, k *Key, password string) (*Key, error) {
	if k == nil {
		b := make([]byte, 32)
		rand.Read(b)
		k = newKey(b)
	}
	v := vault{Salt: make([]byte, 16), N: 1 << 17}
	rand.Read(v.Salt)
	p, err := derive(password, v.Salt, v.N)
	if err != nil {
		return nil, err
	}
	v.Secret = p.seal(k.secret)
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return k, WriteAtomic(filepath.Join(dir, vaultFile), b)
}

// Unprotect forgets the password. The files must already be plain.
func Unprotect(dir string) error { return os.Remove(filepath.Join(dir, vaultFile)) }

// Convert rewrites a file from one key to another. It may be repeated: after
// an interruption both forms are readable while the password file exists.
func Convert(path string, from, to *Key) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if to != nil && bytes.HasPrefix(b, magic) {
		return nil
	}
	if b, err = from.open(b); err != nil {
		return err
	}
	return WriteAtomic(path, to.seal(b))
}
