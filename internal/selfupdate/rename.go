package selfupdate

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Names of the program file. Up to 0.1.0-beta.6 it had the first name of the
// product, and the update button of those versions starts the new version by
// that name.
var programNames = map[string][2]string{ // old, new
	"windows": {"UniversalNetworkScan.exe", "WolmutiNetworkScan.exe"},
	"linux":   {"universal-network-scan", "wolmuti-network-scan"},
	"darwin":  {"Universal Network Scan.app", "Wolmuti Network Scan.app"},
}

// Rename gives the program its present name after an update from an old
// version and starts it again. It reports whether the caller must end.
func Rename(args []string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	target := exe // the file, or the whole app on macOS
	if runtime.GOOS == "darwin" {
		target = filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	}
	return rename(target, programNames[runtime.GOOS], func(to string) error {
		if runtime.GOOS == "darwin" {
			if len(args) == 0 {
				return exec.Command("/usr/bin/open", "-n", to).Run()
			}
			to = filepath.Join(to, "Contents", "MacOS", filepath.Base(exe))
		}
		c := exec.Command(to, args...)
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		return c.Start()
	})
}

func rename(path string, names [2]string, start func(string) error) bool {
	if names[0] == "" || filepath.Base(path) != names[0] || strings.Contains(path, "/AppTranslocation/") {
		return false
	}
	to := filepath.Join(filepath.Dir(path), names[1])
	if exists(to) || os.Rename(path, to) != nil { // a running program can be renamed on every system
		return false
	}
	if start(to) != nil {
		os.Rename(to, path)
		return false
	}
	return true
}
