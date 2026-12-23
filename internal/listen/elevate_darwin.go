package listen

import "os/exec"

// elevate runs this program as administrator, after macOS has asked for the
// password. The returned function waits for its end.
func elevate(exe string, args []string) (func() error, error) {
	script := []string{
		"-e", "on run argv",
		"-e", `set c to ""`,
		"-e", "repeat with a in argv",
		"-e", `set c to c & quoted form of (a as text) & " "`,
		"-e", "end repeat",
		"-e", "do shell script c with administrator privileges",
		"-e", "end run", exe,
	}
	c := exec.Command("/usr/bin/osascript", append(script, args...)...)
	return c.Wait, c.Start()
}
