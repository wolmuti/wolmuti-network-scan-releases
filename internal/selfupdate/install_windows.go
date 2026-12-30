package selfupdate

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"unscan/internal/admin"
)

// The packages for ARM have their own names; the others keep those that the
// first versions look for.
func suffix() string {
	if runtime.GOARCH == "arm64" {
		return "-arm64"
	}
	return ""
}

func locate() (installation, error) {
	exe, err := os.Executable()
	if err != nil {
		return installation{}, err
	}
	dir := filepath.Dir(exe)
	if exists(filepath.Join(dir, "uninstall.exe")) {
		return installation{kind: "windows-setup" + suffix(), external: true, check: func() error { return nil },
			// The setup waits for this program to end, then starts the new one.
			install: func(file string) error { _, err := admin.Elevate(file, []string{"/S", "/UPDATE"}); return err }}, nil
	}
	return installation{kind: "windows-portable" + suffix(), dir: dir, check: func() error { return writable(dir) },
		install: func(file string) error { return unpackOver(file, "UniversalNetworkScan", dir) },
		start:   func() error { return exec.Command(exe).Start() }}, nil
}
