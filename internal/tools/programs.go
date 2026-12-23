package tools

import (
	"errors"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
)

// Program is an external application that can be started on a host.
type Program struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
	Path     string `json:"path"`     // "" when it is not installed
	Included bool   `json:"included"` // the copy shipped with this program
	args     func(host, port, user string) []string
	find     []string
	ship     string // path in toolsDir
}

func target(host, user string) string {
	if user != "" {
		return user + "@" + host
	}
	return host
}

func link(scheme string) func(host, port, user string) []string {
	return func(host, port, user string) []string {
		u := url.URL{Scheme: scheme, Host: net.JoinHostPort(host, port), Path: "/"}
		if user != "" {
			u.User = url.User(user)
		}
		return []string{u.String()}
	}
}

func catalog() []Program {
	pf, pf86, local := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")
	win := func(rel ...string) (l []string) {
		for _, r := range rel {
			l = append(l, filepath.Join(pf, r), filepath.Join(pf86, r), filepath.Join(local, "Programs", r))
		}
		return l
	}
	putty := func(host, port, user string) []string { return []string{"-ssh", target(host, user), "-P", port} }
	vnc := func(host, port, _ string) []string { return []string{host + "::" + port} }
	switch runtime.GOOS {
	case "windows":
		return []Program{
			{ID: "putty", Name: "PuTTY", Protocol: "ssh", ship: `PuTTY\putty.exe`, args: putty, find: append([]string{"putty.exe"}, win(`PuTTY\putty.exe`)...)},
			{ID: "winscp", Name: "WinSCP", Protocol: "sftp", ship: `WinSCP\WinSCP.exe`, args: link("sftp"), find: append([]string{"WinSCP.exe"}, win(`WinSCP\WinSCP.exe`)...)},
			{ID: "filezilla", Name: "FileZilla", Protocol: "sftp", args: link("sftp"), find: win(`FileZilla FTP Client\filezilla.exe`)},
			{ID: "vnc", Name: "VNC Viewer", Protocol: "vnc", args: vnc, find: win(`RealVNC\VNC Viewer\vncviewer.exe`, `TigerVNC\vncviewer.exe`, `TightVNC\tvnviewer.exe`, `uvnc bvba\UltraVNC\vncviewer.exe`)},
			{ID: "rdp", Name: "Remote Desktop (mstsc)", Protocol: "rdp", find: []string{filepath.Join(os.Getenv("SystemRoot"), `System32\mstsc.exe`)},
				args: func(host, port, _ string) []string { return []string{"/v:" + host + ":" + port} }},
		}
	case "darwin":
		viaOpen := func(app, scheme string) func(host, port, user string) []string {
			return func(host, port, user string) []string {
				a := link(scheme)(host, port, user)
				if app != "" {
					a = append([]string{"-a", app}, a...)
				}
				return a
			}
		}
		return []Program{
			{ID: "terminal", Name: "Terminal", Protocol: "ssh", find: []string{"/usr/bin/open"}, args: viaOpen("", "ssh")},
			{ID: "vnc", Name: "Screen Sharing", Protocol: "vnc", find: []string{"/usr/bin/open"}, args: viaOpen("", "vnc")},
			{ID: "cyberduck", Name: "Cyberduck", Protocol: "sftp", find: []string{"/Applications/Cyberduck.app"}, args: viaOpen("Cyberduck", "sftp")},
			{ID: "filezilla", Name: "FileZilla", Protocol: "sftp", find: []string{"/Applications/FileZilla.app"}, args: viaOpen("FileZilla", "sftp")},
			{ID: "rdp", Name: "Windows App", Protocol: "rdp", find: []string{"/Applications/Windows App.app", "/Applications/Microsoft Remote Desktop.app"},
				args: func(host, port, _ string) []string { return []string{"rdp://full%20address=s:" + host + ":" + port} }},
		}
	}
	return []Program{
		{ID: "putty", Name: "PuTTY", Protocol: "ssh", find: []string{"putty"}, args: putty},
		{ID: "filezilla", Name: "FileZilla", Protocol: "sftp", find: []string{"filezilla"}, args: link("sftp")},
		{ID: "vnc", Name: "VNC Viewer", Protocol: "vnc", find: []string{"vncviewer", "xtigervncviewer", "xtightvncviewer"}, args: vnc},
		{ID: "remmina", Name: "Remmina", Protocol: "rdp", find: []string{"remmina"}, args: func(host, port, user string) []string {
			return append([]string{"-c"}, link("rdp")(host, port, user)...)
		}},
		{ID: "rdp", Name: "FreeRDP", Protocol: "rdp", find: []string{"xfreerdp3", "xfreerdp"}, args: func(host, port, user string) []string {
			a := []string{"/v:" + net.JoinHostPort(host, port), "/dynamic-resolution"}
			if user != "" {
				a = append(a, "/u:"+user)
			}
			return a
		}},
	}
}

// toolsDir, next to the executable, holds the programs shipped with the Windows
// edition. One already installed is preferred: it has the settings of the user.
const toolsDir = "strumenti-tools"

func included(path string) string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), toolsDir, path)
}

// Programs lists the supported applications with the path found for each;
// custom maps program ids to paths chosen by the user.
func Programs(custom map[string]string) []Program {
	l := catalog()
	for i := range l {
		if c := custom[l[i].ID]; c != "" {
			l[i].find = []string{c}
		}
		if l[i].ship != "" {
			l[i].find = append(l[i].find, included(l[i].ship))
		}
		for _, f := range l[i].find {
			if filepath.IsAbs(f) {
				if _, err := os.Stat(f); err != nil {
					continue
				}
				l[i].Path = f
				l[i].Included = l[i].ship != "" && f == included(l[i].ship)
				break
			}
			if p, err := exec.LookPath(f); err == nil {
				l[i].Path = p
				break
			}
		}
	}
	return l
}

var userRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.\\@+-]{0,63}$`)

// Launch starts an external program on a host. The caller has validated host;
// arguments never pass through a shell.
func Launch(id, host string, port int, user string, custom map[string]string) error {
	if user != "" && !userRe.MatchString(user) {
		return errors.New("invalid user name")
	}
	if port < 1 || port > 65535 {
		return errors.New("invalid port")
	}
	for _, p := range Programs(custom) {
		if p.ID != id {
			continue
		}
		if p.Path == "" {
			return errors.New(p.Name + " is not installed")
		}
		bin := p.Path
		if runtime.GOOS == "darwin" {
			bin = "/usr/bin/open"
		}
		return start(exec.Command(bin, p.args(host, strconv.Itoa(port), user)...))
	}
	return errors.New("unknown program")
}

func start(c *exec.Cmd) error {
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}

// OpenURL opens an address with the default application.
func OpenURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	switch u.Scheme {
	case "http", "https", "ftp", "smb", "mailto":
	default:
		return errors.New("unsupported address")
	}
	switch runtime.GOOS {
	case "windows":
		if u.Scheme == "smb" {
			return start(exec.Command("explorer.exe", `\\`+u.Hostname()))
		}
		return start(exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", u.String()))
	case "darwin":
		return start(exec.Command("/usr/bin/open", u.String()))
	}
	return start(exec.Command("xdg-open", u.String()))
}
