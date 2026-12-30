package selfupdate

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const appName = "Universal Network Scan.app"

func locate() (installation, error) {
	exe, err := os.Executable()
	if err != nil {
		return installation{}, err
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(app, ".app") {
		return installation{}, errors.New("no automatic update for this system")
	}
	parent := filepath.Dir(app)
	return installation{kind: "macos", check: func() error {
		// macOS runs an app that was never moved from a read-only copy.
		if strings.Contains(app, "/AppTranslocation/") {
			return errors.New("move the app to Applications first")
		}
		return writable(parent)
	}, install: func(file string) error {
		tmp, err := os.MkdirTemp(parent, tempPrefix)
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		next, old := filepath.Join(tmp, "new.app"), filepath.Join(tmp, "old.app")
		if err := extract(file, appName, next); err != nil {
			return err
		}
		if out, err := exec.Command("/usr/bin/codesign", "--verify", "--strict", next).CombinedOutput(); err != nil {
			return errors.New("damaged app: " + strings.TrimSpace(string(out)))
		}
		if err := os.Rename(app, old); err != nil {
			return err
		}
		if err := os.Rename(next, app); err != nil {
			return errors.Join(err, os.Rename(old, app))
		}
		return nil
	}, start: func() error { return exec.Command("/usr/bin/open", "-n", app).Run() }}, nil
}
