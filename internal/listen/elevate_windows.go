package listen

import (
	"errors"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// elevate runs this program as administrator, after the Windows prompt.
func elevate(exe string, args []string) (func() error, error) {
	for i, a := range args {
		args[i] = syscall.EscapeArg(a)
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return nil, err
	}
	line, err := windows.UTF16PtrFromString(strings.Join(args, " "))
	if err != nil {
		return nil, err
	}
	if err := windows.ShellExecute(0, verb, file, line, nil, windows.SW_HIDE); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return nil, errDenied
		}
		return nil, err
	}
	return nil, nil
}
