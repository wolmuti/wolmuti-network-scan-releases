package scan

import (
	"os/exec"
	"syscall"
)

// hiddenCommand runs a console program without flashing a window.
func hiddenCommand(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}
