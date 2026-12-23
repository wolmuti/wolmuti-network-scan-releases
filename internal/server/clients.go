package server

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"unscan/internal/scan"
	"unscan/internal/store"
	"unscan/internal/tools"
)

// A technician looks after many networks that often use the same addresses, so
// every site of a client has its own devices, last scan and accepted SSH keys.
// The application starts with a free scan, which belongs to nobody and is kept
// only in memory.

// Network is an address range of a site.
type Network struct {
	Name  string `json:"name"`
	Range string `json:"range"`
}

// Site is a place of a client, with its networks.
type Site struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Networks []Network `json:"networks"`
	Address  string    `json:"address"` // reminder: what to set on this computer
	SNMP     string    `json:"snmp"`    // community, "" uses the general one
	Ports    string    `json:"ports"`   // extra ports
	Notes    string    `json:"notes"`

	// Kept by the application.
	Gateways []string  `json:"gateways"` // MAC of the routers seen, to recognise the network
	Devices  int       `json:"devices"`
	LastScan time.Time `json:"lastScan"`
}

// Client is a customer whose networks are managed.
type Client struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Contact string `json:"contact"`
	Notes   string `json:"notes"`
	Sites   []Site `json:"sites"`
}

// workspace holds what was found at a site, or in the free scan.
type workspace struct {
	id      string // of the site, "" for the free scan
	devices *store.File[map[string]*Device]
	last    *store.File[ScanRecord]
	keys    *tools.HostKeys
}

var siteFiles = []string{"devices.json", "last-scan.json", "known-hosts.json"}

func (s *Server) work() *workspace { s.mu.Lock(); defer s.mu.Unlock(); return s.active }

func (s *Server) archive() *store.File[map[string]*Client] {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list
}

func (s *Server) siteDir(id string) string { return filepath.Join(s.cfg.Dir, "sites", id) }

// openWorkspace opens the files in dir; without one nothing is written.
func openWorkspace(dir, id string, key *store.Key) (*workspace, error) {
	ws := &workspace{id: id}
	path := func(i int) string {
		if dir == "" {
			return ""
		}
		return filepath.Join(dir, siteFiles[i])
	}
	var err error
	if ws.devices, err = store.Open(path(0), key, map[string]*Device{}); err != nil {
		return nil, err
	}
	if ws.last, err = store.Open(path(1), key, ScanRecord{}); err != nil {
		return nil, err
	}
	ws.keys, err = tools.OpenHostKeys(path(2), key)
	return ws, err
}

func (s *Server) openArchive(key *store.Key) error {
	list, err := store.Open(filepath.Join(s.cfg.Dir, "clients.json"), key, map[string]*Client{})
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.key, s.list = key, list
	s.mu.Unlock()
	return s.importOld()
}

// importOld turns the devices saved by the versions without clients, up to
// 0.1.0-beta.3, into a client, so that their names and notes are not lost.
func (s *Server) importOld() error {
	if _, err := os.Stat(filepath.Join(s.cfg.Dir, siteFiles[0])); err != nil {
		return nil
	}
	ws, err := openWorkspace(s.cfg.Dir, "", nil)
	if err != nil {
		return err
	}
	site := Site{ID: newID(), Name: "Sede principale / Main site", Networks: []Network{}}
	ws.devices.View(func(m map[string]*Device) { site.Devices = len(m) })
	ws.last.View(func(v ScanRecord) {
		site.summary(&v)
		if v.Targets != "" {
			site.Networks = append(site.Networks, Network{Range: v.Targets})
		}
	})
	dir := s.siteDir(site.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	c := Client{ID: newID(), Name: "Archivio precedente / Previous archive", Sites: []Site{site}}
	if err := s.archive().Update(func(m *map[string]*Client) error { (*m)[c.ID] = &c; return nil }); err != nil {
		return err
	}
	for _, f := range []int{1, 2, 0} { // the devices last: they start the import
		if err := os.Rename(filepath.Join(s.cfg.Dir, siteFiles[f]), filepath.Join(dir, siteFiles[f])); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// clients returns copies in alphabetical order, nothing while locked.
func (s *Server) clients() []Client {
	out := []Client{}
	l := s.archive()
	if l == nil {
		return out
	}
	l.View(func(m map[string]*Client) {
		for _, c := range m {
			x := *c
			x.Sites = slices.Clone(c.Sites)
			out = append(out, x)
		}
	})
	slices.SortFunc(out, func(a, b Client) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})
	return out
}

// site returns empty values for the free scan.
func (s *Server) site(id string) (Client, Site) {
	for _, c := range s.clients() {
		for _, x := range c.Sites {
			if x.ID == id {
				return c, x
			}
		}
	}
	return Client{}, Site{}
}

func (s *Server) siteName(id string) string {
	c, x := s.site(id)
	if x.ID == "" {
		return ""
	}
	return c.Name + " - " + x.Name
}

func (x *Site) summary(rec *ScanRecord) {
	x.LastScan = rec.Finished
	for _, h := range rec.Hosts {
		if h.Gateway && scan.IdentifyingMAC(h.MAC) && !slices.Contains(x.Gateways, h.MAC) {
			x.Gateways = append(slices.Clone(x.Gateways), h.MAC)
			x.Gateways = x.Gateways[max(0, len(x.Gateways)-20):]
		}
	}
}

// scanned keeps the summary of a site after a scan.
func (s *Server) scanned(id string, rec *ScanRecord, devices int) error {
	l := s.archive()
	if id == "" || l == nil {
		return nil
	}
	return l.Update(func(m *map[string]*Client) error {
		for _, c := range *m {
			for i := range c.Sites {
				if c.Sites[i].ID == id {
					c.Sites[i].Devices = devices
					c.Sites[i].summary(rec)
				}
			}
		}
		return nil
	})
}

func (c *Client) check() error {
	c.Name, c.Contact = strings.TrimSpace(c.Name), strings.TrimSpace(c.Contact)
	if c.Name == "" || len(c.Name) > 200 {
		return errors.New("client name missing")
	}
	if len(c.Sites) == 0 {
		return errors.New("a client needs at least one site")
	}
	for i := range c.Sites {
		if err := c.Sites[i].check(); err != nil {
			return err
		}
	}
	return nil
}

func (x *Site) check() error {
	x.Name = strings.TrimSpace(x.Name)
	if x.Name == "" || len(x.Name) > 200 {
		return errors.New("site name missing")
	}
	nets := []Network{}
	for _, n := range x.Networks {
		n.Name, n.Range = strings.TrimSpace(n.Name), strings.TrimSpace(n.Range)
		if n.Range == "" {
			continue
		}
		if err := scan.CheckTargets(n.Range); err != nil {
			return err
		}
		nets = append(nets, n)
	}
	x.Networks = nets
	x.SNMP, x.Address, x.Ports = strings.TrimSpace(x.SNMP), strings.TrimSpace(x.Address), strings.TrimSpace(x.Ports)
	_, err := scan.ParsePorts(x.Ports)
	return err
}

func (s *Server) clientRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/clients", s.saveClient)
	mux.HandleFunc("PUT /api/clients/{id}", s.saveClient)
	mux.HandleFunc("DELETE /api/clients/{id}", s.deleteClient)
	mux.HandleFunc("POST /api/site", s.postSite)
	mux.HandleFunc("GET /api/network", s.getNetwork)
	mux.HandleFunc("POST /api/unlock", s.unlock)
	mux.HandleFunc("PUT /api/password", s.putPassword)
}

var errBusy = errors.New("scan already running")

var (
	errLocked  = errors.New("archive locked")
	errUnknown = errors.New("unknown client")
)

// selectSite opens a site, or a new free scan. Every window then reloads.
// With keep, what the free scan found is saved there.
func (s *Server) selectSite(id string, keep bool) error {
	dir := ""
	if id != "" {
		if _, x := s.site(id); x.ID == "" {
			return errUnknown
		}
		dir = s.siteDir(id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return errBusy
	}
	ws, err := openWorkspace(dir, id, s.key)
	if err != nil {
		return err
	}
	if keep && id != "" && s.active.id == "" {
		if err := ws.adopt(s.active); err != nil {
			return err
		}
	}
	s.active = ws
	icons := s.icons
	s.icons = map[string][]byte{}
	if keep {
		ws.devices.View(func(m map[string]*Device) {
			for _, d := range m {
				for _, i := range []string{d.Icon, d.CustomIcon} {
					if b := icons[i]; b != nil {
						s.saveIcon(b, true)
					}
				}
			}
		})
	}
	s.sftp.CloseAll()
	s.hub.send("site", id)
	return nil
}

// adopt copies the devices and the scan of the free archive. The annotations
// already present are not touched.
func (ws *workspace) adopt(free *workspace) error {
	var rec ScanRecord
	free.last.View(func(v ScanRecord) { rec = v })
	found := map[string]Device{}
	free.devices.View(func(m map[string]*Device) {
		for id, d := range m {
			found[id] = *d
		}
	})
	err := ws.devices.Update(func(m *map[string]*Device) error {
		if !rec.Finished.IsZero() {
			missing := rec.Missing
			rec.New, rec.Missing = []string{}, []string{}
			targets, _ := scan.ParseTargets(rec.Targets)
			mergeScan(*m, &rec, targets)
			rec.Missing = append(rec.Missing, slices.DeleteFunc(missing, func(id string) bool { return slices.Contains(rec.Missing, id) })...)
		}
		for id, d := range found {
			old := (*m)[id]
			if old == nil {
				(*m)[id] = &d
				continue
			}
			old.CustomName, old.Notes, old.CustomIcon = cmp.Or(old.CustomName, d.CustomName), cmp.Or(old.Notes, d.Notes), cmp.Or(old.CustomIcon, d.CustomIcon)
			old.Tags, old.Favorite = cleanTags(append(old.Tags, d.Tags...)), old.Favorite || d.Favorite
		}
		return nil
	})
	if err != nil || rec.Finished.IsZero() {
		return err
	}
	return ws.last.Update(func(v *ScanRecord) error { *v = rec; return nil })
}

func (s *Server) postSite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID   string
		Keep bool
	}
	if !read(w, r, &in) {
		return
	}
	if err := s.selectSite(in.ID, in.Keep); err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	if in.Keep {
		ws := s.work()
		var rec ScanRecord
		n := 0
		ws.last.View(func(v ScanRecord) { rec = v })
		ws.devices.View(func(m map[string]*Device) { n = len(m) })
		if err := s.scanned(ws.id, &rec, n); err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
	}
	reply(w, true)
}

// saveClient creates a client or replaces its form data. Sites that are no
// longer in the list are deleted with their devices.
func (s *Server) saveClient(w http.ResponseWriter, r *http.Request) {
	var c Client
	if !read(w, r, &c) {
		return
	}
	if err := c.check(); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	l := s.archive()
	if l == nil {
		fail(w, http.StatusLocked, errLocked)
		return
	}
	c.ID = r.PathValue("id")
	isNew := c.ID == ""
	if isNew {
		c.ID = newID()
	}
	var gone []string
	active := s.work().id
	err := l.Update(func(m *map[string]*Client) error {
		var old []Site
		if x := (*m)[c.ID]; x != nil {
			old = x.Sites
		} else if !isNew {
			return errUnknown
		}
		kept := map[string]bool{}
		for i := range c.Sites {
			x := &c.Sites[i]
			x.Gateways, x.Devices, x.LastScan = nil, 0, time.Time{}
			j := slices.IndexFunc(old, func(o Site) bool { return o.ID == x.ID && x.ID != "" && !kept[x.ID] })
			if j < 0 {
				x.ID = newID()
			} else {
				x.Gateways, x.Devices, x.LastScan = old[j].Gateways, old[j].Devices, old[j].LastScan
			}
			kept[x.ID] = true
		}
		for _, o := range old {
			if !kept[o.ID] {
				gone = append(gone, o.ID)
			}
		}
		if slices.Contains(gone, active) {
			return errors.New("site in use")
		}
		(*m)[c.ID] = &c
		return nil
	})
	if err != nil {
		fail(w, http.StatusConflict, err)
		return
	}
	if err := s.removeSites(gone); err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, c)
}

func (s *Server) removeSites(ids []string) error {
	for _, id := range ids { // made by newID, never a path
		if err := os.RemoveAll(s.siteDir(id)); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) deleteClient(w http.ResponseWriter, r *http.Request) {
	l := s.archive()
	if l == nil {
		fail(w, http.StatusLocked, errLocked)
		return
	}
	var ids []string
	l.View(func(m map[string]*Client) {
		if c := m[r.PathValue("id")]; c != nil {
			for _, x := range c.Sites {
				ids = append(ids, x.ID)
			}
		}
	})
	if len(ids) == 0 {
		fail(w, http.StatusNotFound, errUnknown)
		return
	}
	if slices.Contains(ids, s.work().id) {
		if err := s.selectSite("", false); err != nil {
			fail(w, http.StatusConflict, err)
			return
		}
	}
	err := l.Update(func(m *map[string]*Client) error { delete(*m, r.PathValue("id")); return nil })
	if err == nil {
		err = s.removeSites(ids)
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, true)
}

// getNetwork recognises the site from the router this computer is using.
func (s *Server) getNetwork(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"site": "", "local": false}
	if t, err := scan.ParseTargets(r.URL.Query().Get("targets")); err == nil {
		for _, i := range scan.Interfaces() {
			if n, err := netip.ParsePrefix(i.Network); err == nil && slices.ContainsFunc(t, n.Contains) {
				out["local"] = true
			}
		}
	}
	if list := s.clients(); len(list) > 0 {
		if m := scan.GatewayMAC(); m != "" {
			var found []string
			for _, c := range list {
				for _, x := range c.Sites {
					if slices.Contains(x.Gateways, m) {
						found = append(found, x.ID)
					}
				}
			}
			// A router seen at several sites, such as a phone, tells nothing.
			if len(found) == 1 {
				out["site"] = found[0]
			}
		}
	}
	reply(w, out)
}

func (s *Server) unlock(w http.ResponseWriter, r *http.Request) {
	var in struct{ Password string }
	if !read(w, r, &in) {
		return
	}
	s.lock.Lock() // one attempt at a time
	defer s.lock.Unlock()
	if s.archive() != nil {
		reply(w, true)
		return
	}
	k, err := store.Unlock(s.cfg.Dir, in.Password)
	if err != nil {
		fail(w, http.StatusForbidden, err)
		return
	}
	if err = s.convert(k, k); err == nil { // completes an interrupted change
		err = s.openArchive(k)
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, true)
}

// convert rewrites every file of the archive from one key to another.
func (s *Server) convert(from, to *store.Key) error {
	dirs, err := os.ReadDir(filepath.Join(s.cfg.Dir, "sites"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	files := []string{filepath.Join(s.cfg.Dir, "clients.json")}
	for _, d := range dirs {
		for _, f := range siteFiles {
			files = append(files, filepath.Join(s.siteDir(d.Name()), f))
		}
	}
	for _, f := range files {
		if err := store.Convert(f, from, to); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
	}
	return nil
}

// putPassword sets, changes or removes the password of the archive.
func (s *Server) putPassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Current, New string }
	if !read(w, r, &in) {
		return
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.running() {
		fail(w, http.StatusConflict, errBusy)
		return
	}
	if in.New != "" && len([]rune(in.New)) < 8 {
		fail(w, http.StatusBadRequest, errors.New("password too short"))
		return
	}
	if err := s.setPassword(in.Current, in.New); err != nil {
		code := http.StatusInternalServerError
		if errors.Is(err, store.ErrPassword) {
			code = http.StatusForbidden
		}
		log.Printf("password change: %v", err)
		fail(w, code, err)
		return
	}
	reply(w, map[string]bool{"protected": store.Protected(s.cfg.Dir)})
}

func (s *Server) setPassword(current, password string) error {
	dir := s.cfg.Dir
	var key *store.Key
	if store.Protected(dir) {
		k, err := store.Unlock(dir, current)
		if err != nil {
			return err
		}
		key = k
	}
	if key == nil && password == "" {
		return nil
	}
	if password != "" {
		first := key == nil
		k, err := store.Protect(dir, key, password)
		if err != nil {
			return err
		}
		if !first {
			return nil // the key of the files is the same
		}
		// The new key is in use even if some file could not be converted yet.
		return errors.Join(s.convert(nil, k), s.reopen(k))
	}
	if err := s.convert(key, nil); err != nil {
		return err
	}
	if err := store.Unprotect(dir); err != nil {
		return err
	}
	return s.reopen(nil)
}

// reopen switches the open files to a new key.
func (s *Server) reopen(key *store.Key) error {
	if err := s.openArchive(key); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active.id == "" {
		return nil
	}
	ws, err := openWorkspace(s.siteDir(s.active.id), s.active.id, key)
	if err == nil {
		s.active = ws
	}
	return err
}
