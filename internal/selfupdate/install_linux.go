package selfupdate

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"unscan/internal/admin"
)

func locate() (installation, error) {
	exe, err := os.Executable()
	if err != nil {
		return installation{}, err
	}
	exe = strings.TrimSuffix(exe, " (deleted)")
	start := func() error {
		c := exec.Command(exe)
		return c.Start()
	}
	for _, p := range []struct{ kind, query, option, tool, install string }{
		{"linux-deb-", "dpkg-query", "-S", "dpkg", "-i"},
		{"linux-rpm-", "rpm", "-qf", "rpm", "-U"},
	} {
		if exec.Command(p.query, p.option, exe).Run() != nil {
			continue
		}
		tool, err := exec.LookPath(p.tool)
		if err != nil {
			return installation{}, err
		}
		return installation{kind: p.kind + runtime.GOARCH, start: start, check: func() error { return nil },
			install: func(file string) error { return asRoot(tool, p.install, file) }}, nil
	}
	dir := filepath.Dir(exe)
	return installation{kind: "linux-portable-" + runtime.GOARCH, dir: dir, start: start, check: func() error { return writable(dir) },
		install: func(file string) error { return unpackOver(file, "UniversalNetworkScan", dir) }}, nil
}

func asRoot(command ...string) error {
	if os.Geteuid() != 0 {
		p, err := exec.LookPath("pkexec")
		if err != nil {
			return errors.New("pkexec is missing: start the program with sudo")
		}
		command = append([]string{p}, command...)
	}
	out, err := exec.Command(command[0], command[1:]...).CombinedOutput()
	var e *exec.ExitError
	if errors.As(err, &e) && len(command) > 0 && filepath.Base(command[0]) == "pkexec" && (e.ExitCode() == 126 || e.ExitCode() == 127) {
		return admin.ErrDenied
	}
	if err != nil {
		return errors.New("installation failed: " + strings.TrimSpace(string(out)))
	}
	return nil
}
