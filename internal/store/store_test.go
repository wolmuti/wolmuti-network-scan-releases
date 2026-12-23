package store

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPassword(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.json")
	write := func(k *Key, v string) {
		f, err := Open(path, k, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Update(func(s *string) error { *s = v; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	read := func(k *Key) (v string, err error) {
		f, err := Open(path, k, "")
		if err == nil {
			f.View(func(s string) { v = s })
		}
		return v, err
	}
	write(nil, "municipio")
	k, err := Protect(dir, nil, "prima password")
	if err != nil || !Protected(dir) {
		t.Fatal(err)
	}
	if v, err := read(k); v != "municipio" { // interrupted before the conversion
		t.Fatal(v, err)
	}
	for range 2 {
		if err := Convert(path, nil, k); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(path); bytes.Contains(b, []byte("municipio")) {
		t.Fatal("still readable")
	}
	if _, err := read(nil); err == nil {
		t.Fatal("opened without key")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("encrypted file set aside as damaged")
	}
	if _, err := Unlock(dir, "sbagliata"); err != ErrPassword {
		t.Fatal(err)
	}
	k, err = Unlock(dir, "prima password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Protect(dir, k, "seconda password"); err != nil {
		t.Fatal(err)
	}
	if _, err := Unlock(dir, "prima password"); err != ErrPassword {
		t.Fatal("old password still valid")
	}
	k, _ = Unlock(dir, "seconda password")
	if v, err := read(k); v != "municipio" {
		t.Fatal(v, err)
	}
	write(k, "scuola")
	b, _ := os.ReadFile(path)
	b[len(b)-1] ^= 1
	os.WriteFile(path, b, 0o600)
	if _, err := read(k); err == nil {
		t.Fatal("altered file accepted")
	}
	b[len(b)-1] ^= 1
	os.WriteFile(path, b, 0o600)
	if err := Convert(path, k, nil); err != nil {
		t.Fatal(err)
	}
	if v, _ := read(nil); v != "scuola" {
		t.Fatal(v)
	}
}

func TestMemory(t *testing.T) {
	f, _ := Open("", nil, 1)
	if err := f.Update(func(v *int) error { *v = 2; return nil }); err != nil {
		t.Fatal(err)
	}
}
