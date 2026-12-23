//go:build !windows

package listen

import (
	"runtime"
	"syscall"

	"golang.org/x/sys/unix"
)

// shareAddress lets several programs listen on the same port.
func shareAddress(_, _ string, c syscall.RawConn) (err error) {
	c.Control(func(fd uintptr) {
		unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_BROADCAST, 1)
		err = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEADDR, 1)
		if runtime.GOOS != "linux" {
			unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEPORT, 1)
		}
	})
	return err
}
