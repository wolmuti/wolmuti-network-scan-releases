package listen

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// shareAddress lets several programs listen on the same port.
func shareAddress(_, _ string, c syscall.RawConn) (err error) {
	c.Control(func(fd uintptr) {
		windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, windows.SO_BROADCAST, 1)
		err = windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, windows.SO_REUSEADDR, 1)
	})
	return err
}
