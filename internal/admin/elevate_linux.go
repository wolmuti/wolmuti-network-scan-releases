package admin

import (
	"errors"
	"os/exec"
)

// Elevate runs exe as administrator, after asking the user. The
// returned function waits for its end.
func Elevate(exe string, args []string) (func() error, error) {
	p, err := exec.LookPath("pkexec")
	if err != nil {
		return nil, errors.New("pkexec is missing: start the program with sudo")
	}
	c := exec.Command(p, append([]string{exe}, args...)...)
	return c.Wait, c.Start()
}
