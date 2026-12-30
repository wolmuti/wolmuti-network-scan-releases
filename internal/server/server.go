// Package server exposes the application to its window over a loopback HTTP
// server. Every request must carry the session cookie obtained with the
// secret start-up link, so other users and web pages cannot reach it.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/netip"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"unscan/internal/listen"
	"unscan/internal/scan"
	"unscan/internal/store"
	"unscan/internal/tools"
)

// Config holds what main knows at start-up.
type Config struct {
	Version  string
	Terms    map[string]string // licence text by language
	Dir      string
	Web      fs.FS
	Defaults Settings
	Token    string // of the window to serve after an update, usually empty
}

// Server is the application backend.
type Server struct {
	cfg      Config
	token    string
	port     int
	hosts    map[string]bool // accepted Host headers
	settings *store.File[Settings]
	sftp     *tools.SFTPPool
	hub      hub

	lock   sync.Mutex // password operations
	mu     sync.Mutex
	key    *store.Key                      // of the encrypted archive, nil without password
	active *workspace                      // never nil
	list   *store.File[map[string]*Client] // nil while the archive is locked
	icons  map[string][]byte               // of the free scan, not written on disk
	cancel context.CancelFunc
	update sync.Mutex // held while an update is being installed
	quit   chan struct{}
	once   sync.Once
}

// New opens the data files in cfg.Dir.
func New(cfg Config) (*Server, error) {
	b := make([]byte, 24)
	rand.Read(b)
	if cfg.Token == "" {
		cfg.Token = hex.EncodeToString(b)
	}
	s := &Server{cfg: cfg, token: cfg.Token, hosts: map[string]bool{}, icons: map[string][]byte{}, quit: make(chan struct{})}
	if cfg.Defaults.Programs == nil {
		cfg.Defaults.Programs = map[string]string{}
	}
	s.hub.init()
	var err error
	path := func(n string) string { return filepath.Join(cfg.Dir, n) }
	if s.settings, err = store.Open(path("settings.json"), nil, cfg.Defaults); err != nil {
		return nil, err
	}
	s.sftp = tools.NewSFTPPool()
	if s.active, err = openWorkspace("", "", nil); err != nil {
		return nil, err
	}
	if !store.Protected(cfg.Dir) {
		if err := s.openArchive(nil); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// URL is the private start-up link for a listener address.
func (s *Server) URL(addr net.Addr) string {
	return fmt.Sprintf("http://%s/?t=%s", addr, s.token)
}

// Quit is closed when the application should exit.
func (s *Server) Quit() <-chan struct{} { return s.quit }

func (s *Server) stop() { s.once.Do(func() { close(s.quit) }) }

// Close releases sessions still open.
func (s *Server) Close() { s.stopScan(); s.sftp.CloseAll() }

// Clients returns how many windows are connected.
func (s *Server) Clients() int { return s.hub.count() }

const cookieName = "uns_session"

// Handler returns the HTTP handler for the listener at addr.
func (s *Server) Handler(addr net.Addr) http.Handler {
	s.port = addr.(*net.TCPAddr).Port
	port := fmt.Sprint(s.port)
	s.hosts["127.0.0.1:"+port], s.hosts["localhost:"+port] = true, true

	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(s.cfg.Web))
	mux.HandleFunc("GET /api/state", s.getState)
	mux.HandleFunc("GET /api/interfaces", func(w http.ResponseWriter, r *http.Request) { reply(w, scan.Interfaces()) })
	mux.HandleFunc("POST /api/scan", s.postScan)
	mux.HandleFunc("POST /api/scan/stop", func(w http.ResponseWriter, r *http.Request) { s.stopScan(); reply(w, true) })
	mux.HandleFunc("GET /api/export", s.getExport)
	mux.HandleFunc("GET /api/export/all", s.exportAll)
	mux.HandleFunc("PUT /api/settings", s.putSettings)
	mux.HandleFunc("POST /api/devices", s.postDevice)
	mux.HandleFunc("PUT /api/devices/{id}", s.putDevice)
	mux.HandleFunc("DELETE /api/devices/{id}", s.deleteDevice)
	mux.HandleFunc("PUT /api/devices/{id}/icon", s.putIcon)
	mux.HandleFunc("GET /api/icon/{id}", s.getIcon)
	mux.HandleFunc("POST /api/quit", func(w http.ResponseWriter, r *http.Request) { reply(w, true); s.stop() })
	mux.HandleFunc("GET /ws/events", s.events)
	s.clientRoutes(mux)
	s.toolRoutes(mux)
	s.supportRoutes(mux)
	return s.guard(mux)
}

func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A foreign Host header means DNS rebinding.
		if !s.hosts[r.Host] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self' ws://"+r.Host+"; frame-ancestors 'none'; form-action 'none'; base-uri 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		if r.URL.Path == "/" && r.URL.Query().Has("t") {
			if !equal(r.URL.Query().Get("t"), s.token) {
				http.Error(w, "invalid link", http.StatusForbidden)
				return
			}
			http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			// A page instead of a redirect: Strict cookies are not sent along
			// a redirect chain that another program started.
			h.Set("Content-Type", "text/html; charset=utf-8")
			h.Set("Refresh", "0; url=/")
			io.WriteString(w, "<!doctype html><title>Wolmuti Network Scan</title>")
			return
		}
		c, err := r.Cookie(cookieName)
		if err != nil || !equal(c.Value, s.token) {
			http.Error(w, "Open Wolmuti Network Scan from its icon. / Apri Wolmuti Network Scan dalla sua icona. / Ouvre Wolmuti Network Scan depuis son icône. / Abre o Wolmuti Network Scan pelo ícone. / Abre Wolmuti Network Scan desde su icono.", http.StatusUnauthorized)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}
		// Browsers never add this header to cross-site requests without asking.
		if r.Method != "GET" && r.Header.Get("X-UNS") == "" {
			http.Error(w, "missing header", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Print(err)
	}
}

func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func read(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, err)
		return false
	}
	return true
}

func (s *Server) getState(w http.ResponseWriter, r *http.Request) {
	st := map[string]any{
		"version": s.cfg.Version, "terms": s.cfg.Terms, "termsVersion": TermsVersion, "os": runtime.GOOS, "arch": runtime.GOARCH, "dataDir": s.cfg.Dir,
		"interfaces": scan.Interfaces(), "running": s.running(), "programs": tools.Programs(s.programPaths()),
	}
	s.settings.View(func(v Settings) { st["settings"] = v })
	devs := []Device{}
	ws := s.work()
	ws.devices.View(func(m map[string]*Device) {
		for _, d := range m {
			devs = append(devs, *d)
		}
	})
	ws.last.View(func(v ScanRecord) { st["last"] = v })
	st["protected"], st["locked"] = store.Protected(s.cfg.Dir), s.archive() == nil
	st["site"], st["clients"] = ws.id, s.clients()
	st["devices"] = devs
	reply(w, st)
}

func (s *Server) running() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.cancel != nil }

func (s *Server) stopScan() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *Server) postScan(w http.ResponseWriter, r *http.Request) {
	var in struct{ Targets, Profile string }
	if !read(w, r, &in) {
		return
	}
	targets, err := scan.ParseTargets(in.Targets)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	o := scan.Profile(in.Profile)
	o.Targets = targets
	ws := s.work()
	_, site := s.site(ws.id)
	var extra string
	s.settings.View(func(v Settings) {
		extra = v.Ports
		if !v.NoIcons {
			o.SaveIcon = func(b []byte) string { return s.saveIcon(b, ws.id != "") }
		}
		if o.Community != "" && v.SNMPCommunity != "" {
			o.Community = v.SNMPCommunity
		}
	})
	if o.Community != "" && site.SNMP != "" {
		o.Community = site.SNMP
	}
	for _, l := range []string{extra, site.Ports} {
		if ports, err := scan.ParsePorts(l); err == nil {
			o.Ports = mergePorts(o.Ports, ports)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.cancel != nil || s.active != ws {
		s.mu.Unlock()
		cancel()
		fail(w, http.StatusConflict, errors.New("scan already running"))
		return
	}
	s.cancel = cancel
	s.mu.Unlock()
	go s.runScan(ctx, ws, in.Targets, in.Profile, o)
	reply(w, map[string]int{"total": len(targets)})
}

func mergePorts(a, b []int) []int {
	seen := map[int]bool{}
	var out []int
	for _, p := range append(append([]int{}, a...), b...) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func (s *Server) runScan(ctx context.Context, ws *workspace, expr, profile string, o scan.Options) {
	rec := ScanRecord{Targets: expr, Profile: profile, Started: time.Now(), New: []string{}, Missing: []string{}}
	s.hub.send("scan.start", map[string]any{"targets": expr, "total": len(o.Targets)})
	if o.Names {
		go s.foreign(ctx, o.Targets)
	}
	var lastSent time.Time
	var mu sync.Mutex
	rec.Hosts = scan.Run(ctx, o,
		func(h scan.Host) { s.hub.send("scan.host", h) },
		func(p scan.Progress) {
			mu.Lock()
			defer mu.Unlock()
			if p.Done == p.Total || time.Since(lastSent) > 80*time.Millisecond {
				lastSent = time.Now()
				s.hub.send("scan.progress", p)
			}
		})
	rec.Finished, rec.Stopped = time.Now(), ctx.Err() != nil
	devs := []Device{}
	err := ws.devices.Update(func(m *map[string]*Device) error {
		mergeScan(*m, &rec, o.Targets)
		for _, d := range *m {
			devs = append(devs, *d)
		}
		return nil
	})
	if e := ws.last.Update(func(v *ScanRecord) error { *v = rec; return nil }); err == nil {
		err = e
	}
	if e := s.scanned(ws.id, &rec, len(devs)); err == nil {
		err = e
	}
	if err != nil {
		s.hub.send("error", err.Error())
	}
	s.mu.Lock()
	s.cancel()
	s.cancel = nil
	s.mu.Unlock()
	s.hub.send("scan.done", map[string]any{"record": rec, "devices": devs, "clients": s.clients()})
}

// foreign tells the page about devices on the scanned networks whose address is
// of another class: the scan cannot see them, but they announce themselves.
func (s *Server) foreign(ctx context.Context, targets []netip.Addr) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	seen := map[string]bool{}
	for _, i := range scan.Interfaces() {
		n, err := netip.ParsePrefix(i.Network)
		if err != nil || seen[i.Name] || !slices.ContainsFunc(targets, n.Contains) {
			continue
		}
		seen[i.Name] = true
		go func() {
			if l := listen.Foreign(ctx, i.Name); len(l) > 0 {
				s.hub.send("scan.foreign", map[string]any{"interface": i.Name, "hosts": l})
			}
		}()
	}
	<-ctx.Done()
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in Settings
	if !read(w, r, &in) {
		return
	}
	if _, err := scan.ParsePorts(in.Ports); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	if in.Programs == nil {
		in.Programs = map[string]string{}
	}
	if err := s.settings.Update(func(v *Settings) error {
		in.Terms, in.InstallStats, in.DailyStats = v.Terms, v.InstallStats, v.DailyStats
		in.InstallID, in.LastVersion, in.LastPing = v.InstallID, v.LastVersion, v.LastPing
		in.VendorIcons = v.VendorIcons
		*v = in
		return nil
	}); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, map[string]any{"settings": in, "programs": tools.Programs(in.Programs)})
}

func (s *Server) programPaths() (m map[string]string) {
	s.settings.View(func(v Settings) { m = v.Programs })
	return m
}

func (s *Server) postDevice(w http.ResponseWriter, r *http.Request) {
	var in Device
	if !read(w, r, &in) {
		return
	}
	if in.MAC != "" {
		h, err := scan.ParseMAC(in.MAC)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		in.MAC, in.Vendor = scan.FormatMAC(h), scan.Vendor(in.MAC)
	}
	if in.IP != "" && !scan.ValidHost(in.IP) || in.IP == "" && in.MAC == "" {
		fail(w, http.StatusBadRequest, errors.New("invalid address"))
		return
	}
	in.ID, in.Tags = makeID(in.MAC, in.IP), cleanTags(in.Tags)
	if in.Type == "" {
		in.Type = "unknown"
	}
	err := s.work().devices.Update(func(m *map[string]*Device) error {
		if (*m)[in.ID] != nil {
			return errors.New("device already saved")
		}
		(*m)[in.ID] = &in
		return nil
	})
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	reply(w, in)
}

func (s *Server) putDevice(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CustomName, Notes string
		Tags              []string
		Favorite          bool
	}
	if !read(w, r, &in) {
		return
	}
	var out Device
	err := s.work().devices.Update(func(m *map[string]*Device) error {
		d := (*m)[r.PathValue("id")]
		if d == nil {
			return errors.New("unknown device")
		}
		d.CustomName, d.Notes, d.Tags, d.Favorite = strings.TrimSpace(in.CustomName), in.Notes, cleanTags(in.Tags), in.Favorite
		out = *d
		return nil
	})
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	reply(w, out)
}

func (s *Server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	if err := s.work().devices.Update(func(m *map[string]*Device) error { delete(*m, r.PathValue("id")); return nil }); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, true)
}

// The guard has already validated the origin.
var upgrader = websocket.Upgrader{ReadBufferSize: 32 << 10, WriteBufferSize: 32 << 10, CheckOrigin: func(*http.Request) bool { return true }}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	s.hub.serve(c)
}

// hub broadcasts events to every connected window.
type hub struct {
	mu      sync.Mutex
	clients map[chan []byte]bool
}

func (h *hub) init() { h.clients = map[chan []byte]bool{} }

func (h *hub) count() int { h.mu.Lock(); defer h.mu.Unlock(); return len(h.clients) }

func (h *hub) send(event string, data any) {
	b, err := json.Marshal(map[string]any{"event": event, "data": data})
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.clients {
		select {
		case c <- b:
		default: // the window stopped reading: drop it, it will reload its state
			delete(h.clients, c)
			close(c)
		}
	}
}

func (h *hub) serve(c *websocket.Conn) {
	ch := make(chan []byte, 8192)
	h.mu.Lock()
	h.clients[ch] = true
	h.mu.Unlock()
	go func() {
		for { // reading detects that the window has gone
			if _, _, err := c.ReadMessage(); err != nil {
				h.mu.Lock()
				if h.clients[ch] {
					delete(h.clients, ch)
					close(ch)
				}
				h.mu.Unlock()
				return
			}
		}
	}()
	for b := range ch {
		c.SetWriteDeadline(time.Now().Add(20 * time.Second))
		if c.WriteMessage(websocket.TextMessage, b) != nil {
			break
		}
	}
	c.Close()
}
