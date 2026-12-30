package selfupdate

import (
	"archive/zip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.1.0-beta.5", "0.1.0-beta.4", true}, {"0.1.0-beta.10", "0.1.0-beta.9", true}, {"0.1.0", "0.1.0-beta.9", true},
		{"0.2.0-beta.1", "0.1.0", true}, {"0.10.0", "0.9.0", true}, {"0.1.0-beta.4", "0.1.0-beta.4", false},
		{"0.1.0-beta.4", "0.1.0", false}, {"0.1.0-beta.3", "0.1.0-beta.4", false}, {"", "0.1.0", false}, {"../9.9.9", "0.1.0", false},
	} {
		if Newer(c.a, c.b) != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, !c.want)
		}
	}
}

func TestFetch(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	old := publicKey
	publicKey = base64.StdEncoding.EncodeToString(pub)
	defer func() { publicKey = old }()
	pack := []byte("new version")
	sum := sha256.Sum256(pack)
	sign := func(k ed25519.PrivateKey, version string, f File) []byte {
		p, _ := json.Marshal(manifest{version, map[string]File{"test": f}})
		b, _ := json.Marshal(map[string]any{"payload": string(p), "signature": ed25519.Sign(k, p)})
		return b
	}
	good := File{"pack.zip", int64(len(pack)), hex.EncodeToString(sum[:])}
	_, other, _ := ed25519.GenerateKey(nil)
	for name, c := range map[string]struct {
		manifest, pack []byte
		want           string
	}{
		"good":          {sign(key, "2.0.0", good), pack, ""},
		"wrong key":     {sign(other, "2.0.0", good), pack, "not signed"},
		"old manifest":  {sign(key, "1.5.0", good), pack, "not signed"},
		"changed file":  {sign(key, "2.0.0", good), []byte("bad version"), "not signed"},
		"longer file":   {sign(key, "2.0.0", good), append([]byte("x"), pack...), "not signed"},
		"short file":    {sign(key, "2.0.0", good), pack[:3], "incomplete"},
		"path in name":  {sign(key, "2.0.0", File{"../pack.zip", good.Size, good.SHA256}), pack, "no automatic"},
		"not a package": {[]byte("<html>"), pack, "not signed"},
	} {
		t.Run(name, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/WolmutiNetworkScan_2.0.0_update.json" {
					w.Write(c.manifest)
				} else {
					w.Write(c.pack)
				}
			}))
			defer s.Close()
			t.Setenv("WOLMUTI_FILES", s.URL)
			dir := t.TempDir()
			path, err := fetch(context.Background(), dir, "1.0.0", "2.0.0", "test", func(int64, int64) {})
			if c.want == "" {
				if b, _ := os.ReadFile(path); err != nil || string(b) != string(pack) {
					t.Fatal(err, string(b))
				}
			} else if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
}

func put(t *testing.T, dir string, files map[string]string) {
	for n, v := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func content(t *testing.T, dir string) map[string]string {
	m := map[string]string{}
	filepath.Walk(dir, func(p string, i os.FileInfo, err error) error {
		if err == nil && i.Mode().IsRegular() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(dir, p)
			m[filepath.ToSlash(rel)] = string(b)
		}
		return nil
	})
	return m
}

func equal(a, b map[string]string) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func TestReplace(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	put(t, to, map[string]string{"app": "1", "same": "s", "mine.txt": "mine", "dati-data/clients.json": "data", "tools/a": "1"})
	put(t, from, map[string]string{"app": "2", "same": "s", "dati-data/clients.json": "empty", "tools/a": "2", "tools/new": "n"})
	if err := replace(from, to); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"app": "2", "same": "s", "mine.txt": "mine", "dati-data/clients.json": "data", "tools/a": "2", "tools/new": "n"}
	if got := content(t, to); !equal(got, want) {
		t.Fatal(got)
	}
}

func TestReplaceUndo(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	before := map[string]string{"app": "1", "zlast": "a file"}
	put(t, to, before)
	put(t, from, map[string]string{"app": "2", "added": "x", "zlast/new": "in a folder"})
	if replace(from, to) == nil {
		t.Fatal("no error")
	}
	if got := content(t, to); !equal(got, before) {
		t.Fatal(got)
	}
}

func TestExtract(t *testing.T) {
	pack := func(names ...string) string {
		p := filepath.Join(t.TempDir(), "a.zip")
		f, _ := os.Create(p)
		z := zip.NewWriter(f)
		for _, n := range names {
			w, _ := z.Create(n)
			w.Write([]byte(n))
		}
		err := errors.Join(z.Close(), f.Close())
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	dir := t.TempDir()
	if err := extract(pack("Top/a", "Top/b/c", "other"), "", dir); err != nil {
		t.Fatal(err)
	}
	if got := content(t, dir); len(got) != 2 || got["b/c"] == "" {
		t.Fatal(got)
	}
	if err := extract(pack("Top/../../evil"), "", filepath.Join(dir, "x")); err == nil {
		t.Fatal("path outside the folder accepted")
	}
}

func TestRename(t *testing.T) {
	names := [2]string{"old", "new"}
	for name, c := range map[string]struct {
		files  map[string]string
		run    string
		fails  bool
		moved  bool
		starts int
	}{
		"after an update":   {map[string]string{"old": "2"}, "old", false, true, 1},
		"present name":      {map[string]string{"new": "2"}, "new", false, false, 0},
		"both are there":    {map[string]string{"old": "1", "new": "2"}, "old", false, false, 0},
		"does not start":    {map[string]string{"old": "2"}, "old", true, false, 1},
		"named by the user": {map[string]string{"scan": "2"}, "scan", false, false, 0},
	} {
		dir, starts := t.TempDir(), 0
		put(t, dir, c.files)
		got := rename(filepath.Join(dir, c.run), names, func(to string) error {
			starts++
			if c.fails {
				return errors.New("no")
			}
			return nil
		})
		want := c.files
		if c.moved {
			want = map[string]string{"new": c.files["old"]}
		}
		if got != c.moved || starts != c.starts || !equal(content(t, dir), want) {
			t.Errorf("%s: %v, %d starts, %v", name, got, starts, content(t, dir))
		}
	}
}
