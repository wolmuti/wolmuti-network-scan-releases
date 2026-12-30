package server

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"unscan/internal/scan"
)

// Languages are those of the interface, of the licence and of the manuals.
var Languages = []string{"it", "en", "fr", "pt", "es"}

// Texts holds the translations of one language, the same files the window uses.
type Texts struct {
	lang string
	m    map[string]string
}

// ReadTexts loads lang, or English when it does not exist.
func ReadTexts(web fs.FS, lang string) Texts {
	if !slices.Contains(Languages, lang) {
		lang = "en"
	}
	x := Texts{lang: lang}
	if b, err := fs.ReadFile(web, "lang/"+lang+".json"); err == nil {
		json.Unmarshal(b, &x.m)
	}
	return x
}

func (x Texts) get(key string) string {
	if s := x.m[key]; s != "" {
		return s
	}
	return key
}

func (x Texts) heads() []string {
	keys := []string{"export.status", "export.ip", "export.name", "export.mac", "export.vendor", "export.type", "export.system", "export.ping", "export.ports", "export.services", "export.group", "export.notes", "export.tags"}
	for i, k := range keys {
		keys[i] = x.get(k)
	}
	return keys
}

func (x Texts) row(h scan.Host, d *Device) []string {
	var ports []string
	for _, p := range h.Ports {
		ports = append(ports, strings.TrimSuffix(fmt.Sprintf("%d/%s", p.Port, p.Service), "/"))
	}
	rtt := ""
	if h.RTT >= 0 {
		rtt = fmt.Sprintf("%.2f", h.RTT)
		if x.lang != "en" {
			rtt = strings.Replace(rtt, ".", ",", 1)
		}
	}
	name, notes, tags := h.Name, "", ""
	if d != nil {
		if d.CustomName != "" {
			name = d.CustomName
		}
		notes, tags = d.Notes, strings.Join(d.Tags, ", ")
	}
	kind := h.Type
	if kind != "" {
		kind = x.get("type." + kind)
	}
	return []string{x.get("export.online"), h.IP, name, h.MAC, h.Vendor, kind, h.OS, rtt, strings.Join(ports, " "), strings.Join(h.Services, " "), h.Group, notes, tags}
}

// safeCell neutralises text that spreadsheets would run as a formula: names
// and banners come from the network and cannot be trusted.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// WriteCSV writes hosts with a byte order mark so that Excel reads UTF-8, and
// with the separator Excel expects in each language.
func WriteCSV(w io.Writer, x Texts, hosts []scan.Host, devs map[string]*Device) error {
	io.WriteString(w, "\ufeff")
	c := csv.NewWriter(w)
	if x.lang != "en" {
		c.Comma = ';'
	}
	c.Write(x.heads())
	for _, h := range hosts {
		row := x.row(h, devs[deviceID(h)])
		for i := range row {
			row[i] = safeCell(row[i])
		}
		c.Write(row)
	}
	c.Flush()
	return c.Error()
}

var report = template.Must(template.New("").Parse(`<!doctype html><html lang="{{.Lang}}"><meta charset="utf-8"><title>Wolmuti Network Scan</title>
<style>body{font:14px/1.45 system-ui,sans-serif;margin:32px;color:#0b1f3a}h1{font-size:22px;margin:0 0 4px}h2{font-size:17px;margin:0 0 4px}p{color:#4f5b70;margin:0 0 20px}
table{border-collapse:collapse;width:100%}th,td{text-align:left;padding:7px 10px;border-bottom:1px solid #dce3ec;vertical-align:top}th{background:#f3f5f8;font-size:12px}</style>
<h1>Wolmuti Network Scan BETA</h1>{{with .Client}}<h2>{{.}}</h2>{{end}}<p>{{.Targets}} · {{.When}} · {{.Count}}</p>
<table><tr>{{range .Heads}}<th>{{.}}</th>{{end}}</tr>{{range .Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</table></html>`))

// fileName turns the name of a client into the start of a file name.
func fileName(s string) string {
	s = strings.Trim(notPlain.ReplaceAllString(s, "-"), "-")
	if s != "" {
		s += "-"
	}
	return s
}

var notPlain = regexp.MustCompile(`[^A-Za-z0-9]+`)

func (s *Server) getExport(w http.ResponseWriter, r *http.Request) {
	x, format := ReadTexts(s.cfg.Web, r.URL.Query().Get("lang")), r.URL.Query().Get("format")
	var rec ScanRecord
	ws := s.work()
	ws.last.View(func(v ScanRecord) { rec = v })
	devs := map[string]*Device{}
	ws.devices.View(func(m map[string]*Device) {
		for k, d := range m {
			c := *d
			devs[k] = &c
		}
	})
	client := s.siteName(ws.id)
	types := map[string]string{"csv": "text/csv; charset=utf-8", "json": "application/json", "html": "text/html; charset=utf-8"}
	if types[format] == "" {
		http.Error(w, "unknown format", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", types[format])
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="network-scan-%s%s.%s"`, fileName(client), time.Now().Format("20060102-1504"), format))
	switch format {
	case "csv":
		WriteCSV(w, x, rec.Hosts, devs)
	case "json":
		e := json.NewEncoder(w)
		e.SetIndent("", "  ")
		e.Encode(map[string]any{"client": client, "scan": rec, "devices": devs})
	case "html":
		var rows [][]string
		for _, h := range rec.Hosts {
			rows = append(rows, x.row(h, devs[deviceID(h)]))
		}
		report.Execute(w, map[string]any{"Lang": x.lang, "Client": client, "Heads": x.heads(), "Rows": rows, "Targets": rec.Targets, "When": rec.Finished.Local().Format("02/01/2006 15:04"), "Count": strings.ReplaceAll(x.get("clients.devices"), "{0}", strconv.Itoa(len(rows)))})
	}
}

// exportAll writes everything the user has saved, in one readable file: the
// data always belong to the user, whatever happens to the program.
func (s *Server) exportAll(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	key, locked := s.key, s.list == nil
	s.mu.Unlock()
	if locked {
		fail(w, http.StatusForbidden, errors.New("archive locked"))
		return
	}
	type place struct {
		Site
		Known []Device   `json:"knownDevices"`
		Last  ScanRecord `json:"lastResult"`
	}
	type customer struct {
		Client
		Sites []place `json:"sites"`
	}
	read := func(ws *workspace) (p place) {
		p.Known = []Device{}
		ws.devices.View(func(m map[string]*Device) {
			for _, d := range m {
				p.Known = append(p.Known, *d)
			}
		})
		slices.SortFunc(p.Known, func(a, b Device) int { return strings.Compare(a.ID, b.ID) })
		ws.last.View(func(v ScanRecord) { p.Last = v })
		return p
	}
	customers := []customer{}
	active := s.work()
	for _, c := range s.clients() {
		x := customer{Client: c, Sites: []place{}}
		for _, site := range c.Sites {
			ws := active
			if site.ID != active.id {
				var err error
				if ws, err = openWorkspace(s.siteDir(site.ID), site.ID, key); err != nil {
					fail(w, http.StatusInternalServerError, err)
					return
				}
			}
			p := read(ws)
			p.Site = site
			x.Sites = append(x.Sites, p)
		}
		customers = append(customers, x)
	}
	out := map[string]any{"program": "Wolmuti Network Scan", "version": s.cfg.Version, "date": time.Now().Format(time.RFC3339), "clients": customers}
	if active.id == "" {
		out["freeScan"] = read(active)
	}
	s.settings.View(func(v Settings) { v.InstallID, v.LastPing = "", ""; out["settings"] = v })
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="network-scan-%s.json"`, time.Now().Format("20060102-1504")))
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	e.Encode(out)
}
