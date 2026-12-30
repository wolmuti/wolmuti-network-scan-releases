// Wolmuti Network Scan: network scanner with integrated remote tools.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"unscan/internal/listen"
	"unscan/internal/scan"
	"unscan/internal/selfupdate"
	"unscan/internal/server"
	"unscan/internal/store"
	"unscan/internal/tools"
	"unscan/internal/wolmuti"
)

//go:embed web
var webFiles embed.FS

//go:embed docs/pdf
var manuals embed.FS

//go:embed legal/??.txt
var legal embed.FS

//go:embed licenses
var licenses embed.FS

// termsTexts returns the licence in every language.
func termsTexts() map[string]string {
	m := map[string]string{}
	for _, l := range server.Languages {
		b, _ := legal.ReadFile("legal/" + l + ".txt")
		m[l] = string(b)
	}
	return m
}

// version is set at build time with -ldflags "-X main.version=...".
var version = "0.0.0-dev"

const usage = `Wolmuti Network Scan %s BETA - support@wolmuti.com

  wolmuti-network-scan                    open the application
  wolmuti-network-scan scan RANGE         scan from the command line
        -profile fast|standard|deep  -format table|csv|json  -lang it|en|fr|pt|es
  wolmuti-network-scan listen             list the devices heard on the network,
                                            also those with another IP class
        -interface NAME  -time SECONDS  -full  -ranges RANGE  -format table|json
  wolmuti-network-scan wake MAC           send a Wake-on-LAN packet
  wolmuti-network-scan version

Options of the application:
  -no-window     do not open a window, only print the address
  -port N        listen on a fixed port
`

func main() {
	log.SetFlags(log.Ltime)
	args := os.Args[1:]
	cmd := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "":
		err = runApp(args)
	case "scan":
		err = runScan(args)
	case "listen":
		err = runListen(args)
	case listen.HelperCommand:
		err = listen.Helper(args)
	case "wake":
		if len(args) != 1 {
			err = errors.New("usage: wake MAC")
			break
		}
		var sent []string
		if sent, err = tools.Wake(tools.WakeOptions{MAC: args[0]}); err == nil {
			fmt.Println("sent to", strings.Join(sent, ", "))
		}
	case "version":
		fmt.Println(version)
	default:
		fmt.Printf(usage, version)
	}
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		log.Fatal(err)
	}
}

// webRoot merges the interface with the manuals and the licences of the
// components.
type webRoot struct{ web, docs, notices fs.FS }

func (r webRoot) Open(name string) (fs.File, error) {
	if strings.HasPrefix(name, "manuals/") {
		return r.docs.Open(strings.TrimPrefix(name, "manuals/"))
	}
	if strings.HasPrefix(name, "licenses/") {
		return r.notices.Open(strings.TrimPrefix(name, "licenses/"))
	}
	return r.web.Open(name)
}

func newFlags(name string) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.Usage = func() { fmt.Fprintf(os.Stderr, usage, version) }
	return f
}

func runApp(args []string) error {
	f := newFlags("app")
	noWindow := f.Bool("no-window", false, "")
	port := f.Int("port", 0, "")
	if err := f.Parse(args); err != nil {
		return err
	}
	if selfupdate.Rename(args) {
		return nil
	}
	dir := store.Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// The data files belong to one process: a second start only shows the
	// window of the first. After an update, instead, the old version is about
	// to end and this one takes over its window.
	runFile := filepath.Join(dir, "running")
	resume, updated := server.TakeResume(dir)
	if updated {
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			if b, err := os.ReadFile(runFile); err != nil || !responds(string(b)) {
				break
			}
		}
		if *port == 0 {
			*port = resume.Port
		}
	}
	if b, err := os.ReadFile(runFile); err == nil && responds(string(b)) {
		if !*noWindow {
			return openWindow(string(b), dir)
		}
		return errors.New("already running")
	}
	if err := wolmuti.OpenLog(dir); err != nil {
		return err
	}
	log.Printf("start %s %s/%s", version, runtime.GOOS, runtime.GOARCH)
	selfupdate.Clean(dir)
	web, _ := fs.Sub(webFiles, "web")
	docs, _ := fs.Sub(manuals, "docs/pdf")
	notices, _ := fs.Sub(licenses, "licenses")
	s, err := server.New(server.Config{Version: version, Dir: dir, Web: webRoot{web, docs, notices},
		Token:    resume.Token,
		Defaults: server.Settings{Profile: "standard", SNMPCommunity: "public", InstallStats: true},
		Terms:    termsTexts()})
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	for i := 0; err != nil && updated && i < 20; i++ { // the old version is releasing it
		time.Sleep(200 * time.Millisecond)
		l, err = net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	}
	if err != nil && updated { // the port has been taken: open a new window
		l, err = net.Listen("tcp4", "127.0.0.1:0")
	}
	if err != nil {
		return err
	}
	link := s.URL(l.Addr())
	if err := store.WriteAtomic(runFile, []byte(link)); err != nil {
		return err
	}
	defer os.Remove(runFile)
	defer s.Close()
	go http.Serve(l, s.Handler(l.Addr()))

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	if *noWindow {
		fmt.Println(link)
		select {
		case <-stop:
		case <-s.Quit():
		}
		return nil
	}
	if !updated || !returns(s) {
		if err := openWindow(link, dir); err != nil {
			return err
		}
	}
	// Leave when the last window has been closed for a while. Reloading the
	// page or resuming from sleep reconnects well within that time.
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	left := 180
	for {
		select {
		case <-stop:
			return nil
		case <-s.Quit():
			return nil
		case <-tick.C:
			if s.Clients() > 0 {
				left = 15
			} else if left--; left <= 0 {
				return nil
			}
		}
	}
}

// returns waits for the window left open by the previous version.
func returns(s *server.Server) bool {
	for range 40 {
		if s.Clients() > 0 {
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

func responds(link string) bool {
	if !strings.HasPrefix(link, "http://127.0.0.1:") {
		return false
	}
	c := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil}}
	r, err := c.Get(link)
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == http.StatusOK
}

// openWindow shows the interface in a window of its own through a Chromium
// based browser (Edge is part of Windows), or in the default browser.
func openWindow(link, dir string) error {
	var c []string
	env := os.Getenv
	switch runtime.GOOS {
	case "windows":
		for _, base := range []string{env("ProgramFiles(x86)"), env("ProgramFiles"), env("LOCALAPPDATA")} {
			c = append(c, filepath.Join(base, `Microsoft\Edge\Application\msedge.exe`), filepath.Join(base, `Google\Chrome\Application\chrome.exe`))
		}
	case "darwin":
		for _, a := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium"} {
			c = append(c, "/Applications/"+a+".app/Contents/MacOS/"+a)
		}
	default:
		c = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"}
	}
	for _, b := range c {
		p, err := exec.LookPath(b)
		if err != nil {
			continue
		}
		cmd := exec.Command(p, "--app="+link, "--user-data-dir="+filepath.Join(dir, "window"), "--no-first-run", "--no-default-browser-check", "--window-size=1360,860")
		if cmd.Start() == nil {
			go cmd.Wait()
			return nil
		}
	}
	return tools.OpenURL(link)
}

func runScan(args []string) error {
	f := newFlags("scan")
	profile := f.String("profile", "standard", "")
	format := f.String("format", "table", "")
	lang := f.String("lang", "en", "")
	var ranges []string
	for len(args) > 0 { // options may come before or after the range
		if err := f.Parse(args); err != nil {
			return err
		}
		args = f.Args()
		if len(args) > 0 {
			ranges, args = append(ranges, args[0]), args[1:]
		}
	}
	if len(ranges) == 0 {
		for _, i := range scan.Interfaces() {
			if i.Default {
				ranges = []string{i.Range}
			}
		}
	}
	targets, err := scan.ParseTargets(strings.Join(ranges, ","))
	if err != nil {
		return err
	}
	o := scan.Profile(*profile)
	o.Targets = targets
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	var mu sync.Mutex
	st, _ := os.Stderr.Stat()
	terminal := st != nil && st.Mode()&os.ModeCharDevice != 0
	hosts := scan.Run(ctx, o, func(scan.Host) {}, func(p scan.Progress) {
		if !terminal {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprintf(os.Stderr, "\r%d/%d  %d online ", p.Done, p.Total, p.Alive)
	})
	if terminal {
		fmt.Fprintln(os.Stderr)
	}
	switch *format {
	case "json":
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", "  ")
		return e.Encode(hosts)
	case "csv":
		web, _ := fs.Sub(webFiles, "web")
		return server.WriteCSV(os.Stdout, server.ReadTexts(web, *lang), hosts, nil)
	}
	fmt.Printf("%-16s %-18s %-24s %-28s %s\n", "IP", "MAC", "NAME", "VENDOR", "PORTS")
	for _, h := range hosts {
		var ports []string
		for _, p := range h.Ports {
			ports = append(ports, fmt.Sprint(p.Port))
		}
		fmt.Printf("%-16s %-18s %-24.24s %-28.28s %s\n", h.IP, h.MAC, h.Name, h.Vendor, strings.Join(ports, ","))
	}
	return nil
}

func runListen(args []string) error {
	f := newFlags("listen")
	o := listen.Options{}
	f.StringVar(&o.Interface, "interface", "", "")
	f.BoolVar(&o.Full, "full", false, "")
	f.StringVar(&o.Ranges, "ranges", "", "")
	seconds := f.Int("time", 30, "")
	format := f.String("format", "table", "")
	if err := f.Parse(args); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	ctx, stop := context.WithTimeout(ctx, time.Duration(max(*seconds, 1))*time.Second)
	defer stop()
	last := listen.Update{Hosts: []listen.Entry{}}
	if err := listen.Run(ctx, o, func(u listen.Update) { last = u }); err != nil {
		return err
	}
	if last.Warning != "" {
		fmt.Fprintln(os.Stderr, last.Warning)
	}
	if *format == "json" {
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", "  ")
		return e.Encode(last)
	}
	fmt.Printf("%-16s %-18s %-14s %-24s %-24s %s\n", "IP", "MAC", "NETWORK", "NAME", "VENDOR", "PROTOCOLS")
	for _, h := range last.Hosts {
		network := "this"
		if h.Foreign {
			network = "OTHER"
		}
		if h.IP == "" {
			h.IP, network = "-", "-"
		}
		fmt.Printf("%-16s %-18s %-14s %-24.24s %-24.24s %s\n", h.IP, h.MAC, network, h.Name, h.Vendor, strings.Join(h.Protocols, ","))
	}
	return nil
}
