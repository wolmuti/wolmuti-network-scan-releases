// Package selfupdate downloads a new version from wolmuti.com, checks that
// wolmuti signed it and puts it in place of the running one.
//
// The website, the network and the hosting of the files are not trusted: only
// files listed in a manifest signed with the private key of wolmuti are used.
package selfupdate

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// publicKey verifies the manifests. Test builds replace it with -ldflags -X.
var publicKey = "ul+QqoZfzgggcMRHA/A4+t0LR7afdZaXXsNWfTlUQWo="

var errUntrusted = errors.New("the update is not signed by wolmuti")

// File is a package of the new version.
type File struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type manifest struct {
	Version string          `json:"version"`
	Files   map[string]File `json:"files"` // by package kind, as returned by kind
}

// source is where the packages are published.
func source() string {
	if s := os.Getenv("WOLMUTI_FILES"); s != "" {
		return strings.TrimRight(s, "/")
	}
	return "https://wolmuti.com/scarica"
}

var validVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)

// Newer reports whether version a comes after b. At equal numbers the final
// version wins over the beta.
func Newer(a, b string) bool {
	if !validVersion.MatchString(a) {
		return false
	}
	an, ap, _ := strings.Cut(a, "-")
	bn, bp, _ := strings.Cut(b, "-")
	if c := compare(an, bn); c != 0 {
		return c > 0
	}
	if ap == "" || bp == "" {
		return ap == "" && bp != ""
	}
	return compare(ap, bp) > 0
}

// compare orders dotted parts, numbers by value.
func compare(a, b string) int {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		if i >= len(x) {
			return -1
		}
		if i >= len(y) {
			return 1
		}
		n, e1 := strconv.Atoi(x[i])
		m, e2 := strconv.Atoi(y[i])
		if e1 == nil && e2 == nil {
			if n != m {
				return n - m
			}
		} else if c := strings.Compare(x[i], y[i]); c != 0 {
			return c
		}
	}
	return 0
}

// verify opens a signed manifest and returns the package of the given kind.
func verify(b []byte, version, kind string) (File, error) {
	var signed struct {
		Payload   string `json:"payload"`
		Signature []byte `json:"signature"`
	}
	key, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return File{}, errors.New("invalid update key")
	}
	if json.Unmarshal(b, &signed) != nil || !ed25519.Verify(key, []byte(signed.Payload), signed.Signature) {
		return File{}, errUntrusted
	}
	var m manifest
	if err := json.Unmarshal([]byte(signed.Payload), &m); err != nil {
		return File{}, err
	}
	// Otherwise an old signed version could be offered again as a new one.
	if m.Version != version {
		return File{}, errUntrusted
	}
	f, ok := m.Files[kind]
	if !ok || f.Name != filepath.Base(f.Name) || f.Size <= 0 {
		return File{}, errors.New("no automatic update for this system")
	}
	return f, nil
}

func get(ctx context.Context, name, agent string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", source()+"/"+name, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", agent)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach wolmuti: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("cannot reach wolmuti: HTTP %d", res.StatusCode)
	}
	return res, nil
}

// system names the platform the way browsers do, for the download statistics.
func system() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows NT"
	case "darwin":
		return "Macintosh; Mac OS X"
	}
	return "X11; Linux"
}

// fetch downloads the package of version for this installation into dir.
func fetch(ctx context.Context, dir, current, version, kind string, progress func(done, total int64)) (string, error) {
	agent := fmt.Sprintf("UniversalNetworkScan/%s (%s; %s)", current, system(), runtime.GOARCH)
	short, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	// The website does not count requests of a "bot" as downloads.
	res, err := get(short, "UniversalNetworkScan_"+version+"_update.json", agent+" update-bot")
	if err != nil {
		return "", err
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	res.Body.Close()
	if err != nil {
		return "", err
	}
	f, err := verify(b, version, kind)
	if err != nil {
		return "", err
	}
	if res, err = get(ctx, f.Name, agent); err != nil {
		return "", err
	}
	defer res.Body.Close()
	path := filepath.Join(dir, f.Name)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	c := &counter{total: f.Size, report: progress}
	n, err := io.Copy(io.MultiWriter(out, sum, c), io.LimitReader(res.Body, f.Size+1))
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("download interrupted: %w", err)
	}
	if n < f.Size {
		return "", errors.New("download interrupted: incomplete file")
	}
	if hex.EncodeToString(sum.Sum(nil)) != f.SHA256 {
		return "", errUntrusted
	}
	return path, nil
}

type counter struct {
	done, total int64
	last        time.Time
	report      func(done, total int64)
}

func (c *counter) Write(b []byte) (int, error) {
	c.done += int64(len(b))
	if c.done >= c.total || time.Since(c.last) > 150*time.Millisecond {
		c.last = time.Now()
		c.report(min(c.done, c.total), c.total)
	}
	return len(b), nil
}

// Available explains why this copy cannot update itself, or returns nil.
func Available() error {
	i, err := locate()
	if err != nil {
		return err
	}
	return i.check()
}

// Run downloads version into a temporary folder of dir and installs it.
// installing is called when the download is complete. ready is called just
// before the new version starts: the program must then exit soon.
func Run(ctx context.Context, dir, current, version string, progress func(done, total int64), installing func(), ready func() error) error {
	if !Newer(version, current) {
		return errors.New("already up to date")
	}
	i, err := locate()
	if err == nil {
		err = i.check()
	}
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, tempPrefix)
	if err != nil {
		return err
	}
	file, err := fetch(ctx, tmp, current, version, i.kind, progress)
	if err != nil {
		os.RemoveAll(tmp)
		return err
	}
	installing()
	if i.external { // the setup program needs the file after this one has ended
		if err := ready(); err != nil {
			os.RemoveAll(tmp)
			return err
		}
		if err := i.install(file); err != nil {
			os.RemoveAll(tmp)
			return err
		}
		return nil
	}
	err = i.install(file)
	os.RemoveAll(tmp)
	if err != nil {
		return err
	}
	if err := ready(); err != nil {
		return err
	}
	return i.start()
}
