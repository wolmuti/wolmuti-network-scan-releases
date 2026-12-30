package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"unscan/internal/store"
)

const (
	tempPrefix = ".uns-update-"
	oldSuffix  = ".uns-old"
	maxFile    = 1 << 30
)

// extract writes the files of a .zip or .tar.gz below top into dir. The top
// *.app stands for the only app in the package, whatever its name is.
func extract(file, top, dir string) error {
	write := func(name string, mode fs.FileMode, r io.Reader) error {
		first, rel, ok := strings.Cut(name, "/")
		if first != top && (top != "*.app" || !strings.HasSuffix(first, ".app")) {
			return nil
		}
		if !ok || rel == "" || strings.HasSuffix(rel, "/") {
			return nil
		}
		if rel = filepath.FromSlash(rel); !filepath.IsLocal(rel) {
			return fmt.Errorf("invalid name in the package: %q", name)
		}
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm()|0o600)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(r, maxFile))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err == nil && n == maxFile {
			err = errors.New("file too large in the package")
		}
		return err
	}
	if strings.HasSuffix(file, ".zip") {
		z, err := zip.OpenReader(file)
		if err != nil {
			return err
		}
		defer z.Close()
		for _, f := range z.File {
			if !f.Mode().IsRegular() {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return err
			}
			err = write(f.Name, f.Mode(), r)
			r.Close()
			if err != nil {
				return err
			}
		}
		return nil
	}
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()
	g, err := gzip.NewReader(in)
	if err != nil {
		return err
	}
	for t := tar.NewReader(g); ; {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg {
			if err := write(h.Name, h.FileInfo().Mode(), t); err != nil {
				return err
			}
		}
	}
}

// replace moves the files of from over those of the program folder to. A
// running program can be renamed but not overwritten on Windows, so the old
// files are set aside. Any error puts everything back.
func replace(from, to string) (err error) {
	type change struct{ path, old string }
	var done []change
	defer func() {
		for i := len(done) - 1; i >= 0; i-- {
			c := done[i]
			if err != nil {
				os.Remove(c.path)
				if c.old != "" {
					err = errors.Join(err, os.Rename(c.old, c.path))
				}
			} else if c.old != "" {
				os.Remove(c.old) // fails while it is running: Clean does it later
			}
		}
	}()
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel == store.PortableDir { // data of the user
				return fs.SkipDir
			}
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		target := filepath.Join(to, rel)
		if same(path, target) {
			return nil
		}
		c := change{path: target}
		if _, err := os.Lstat(target); err == nil {
			c.old = target + oldSuffix
			for n := 1; os.Remove(c.old) != nil && exists(c.old); n++ { // still in use since an earlier update
				if n == 20 {
					return fmt.Errorf("%s is in use", c.old)
				}
				c.old = fmt.Sprintf("%s-%d%s", target, n, oldSuffix)
			}
			if err := os.Rename(target, c.old); err != nil {
				return err
			}
		}
		done = append(done, c)
		return os.Rename(path, target)
	})
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func same(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	if err != nil || x.Size() != y.Size() {
		return false
	}
	p, err := os.ReadFile(a)
	if err != nil {
		return false
	}
	q, err := os.ReadFile(b)
	return err == nil && bytes.Equal(p, q)
}

// unpackOver updates a portable folder.
func unpackOver(file, top, dir string) error {
	tmp, err := os.MkdirTemp(dir, tempPrefix) // same disk, so files can be moved
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := extract(file, top, tmp); err != nil {
		return err
	}
	return replace(tmp, dir)
}

// writable tells whether the program can be replaced in dir.
func writable(dir string) error {
	tmp, err := os.MkdirTemp(dir, tempPrefix)
	if err != nil {
		return fmt.Errorf("the program folder is read-only: %s", dir)
	}
	return os.Remove(tmp)
}

// Clean removes what earlier updates left behind: old files that were still
// running and downloads used by the setup program.
func Clean(dataDir string) {
	clean := func(dir string) {
		l, _ := os.ReadDir(dir)
		for _, e := range l {
			if strings.HasPrefix(e.Name(), tempPrefix) {
				os.RemoveAll(filepath.Join(dir, e.Name()))
			}
		}
	}
	clean(dataDir)
	i, err := locate()
	if err != nil || i.dir == "" {
		return
	}
	clean(i.dir)
	// Not the whole folder, which may hold other files of the user.
	old, _ := filepath.Glob(filepath.Join(i.dir, "*"+oldSuffix))
	tools, _ := filepath.Glob(filepath.Join(i.dir, "strumenti-tools", "*", "*"+oldSuffix))
	// The manuals up to 0.1.0-beta.5, under the previous name of the program.
	manuals := []string{filepath.Join(i.dir, "Manuale-Universal-Network-Scan-BETA-ITA.pdf"), filepath.Join(i.dir, "User-Guide-Universal-Network-Scan-BETA-ENG.pdf")}
	for _, f := range slices.Concat(old, tools, manuals) {
		os.Remove(f)
	}
}

// installation is how this copy was installed.
type installation struct {
	kind     string // package in the manifest
	dir      string // folder replaced by a portable update
	external bool   // the package replaces the program after it has ended
	check    func() error
	install  func(file string) error
	start    func() error
}
