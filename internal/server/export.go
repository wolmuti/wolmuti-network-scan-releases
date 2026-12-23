package server

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"unscan/internal/scan"
)

var exportHeads = map[string][]string{
	"it": {"Stato", "IP", "Nome", "MAC", "Produttore", "Tipo", "Sistema", "Ping ms", "Porte", "Servizi", "Gruppo", "Note", "Tag"},
	"en": {"Status", "IP", "Name", "MAC", "Vendor", "Type", "System", "Ping ms", "Ports", "Services", "Group", "Notes", "Tags"},
}

func exportRow(h scan.Host, d *Device) []string {
	var ports []string
	for _, p := range h.Ports {
		ports = append(ports, strings.TrimSuffix(fmt.Sprintf("%d/%s", p.Port, p.Service), "/"))
	}
	rtt := ""
	if h.RTT >= 0 {
		rtt = fmt.Sprintf("%.2f", h.RTT)
	}
	name, notes, tags := h.Name, "", ""
	if d != nil {
		if d.CustomName != "" {
			name = d.CustomName
		}
		notes, tags = d.Notes, strings.Join(d.Tags, ", ")
	}
	return []string{"online", h.IP, name, h.MAC, h.Vendor, h.Type, h.OS, rtt, strings.Join(ports, " "), strings.Join(h.Services, " "), h.Group, notes, tags}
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
func WriteCSV(w io.Writer, lang string, hosts []scan.Host, devs map[string]*Device) error {
	io.WriteString(w, "\ufeff")
	c := csv.NewWriter(w)
	if lang == "it" {
		c.Comma = ';'
	}
	c.Write(heads(lang))
	for _, h := range hosts {
		row := exportRow(h, devs[deviceID(h)])
		for i := range row {
			row[i] = safeCell(row[i])
		}
		c.Write(row)
	}
	c.Flush()
	return c.Error()
}

func heads(lang string) []string {
	if h := exportHeads[lang]; h != nil {
		return h
	}
	return exportHeads["en"]
}

var report = template.Must(template.New("").Parse(`<!doctype html><html lang="{{.Lang}}"><meta charset="utf-8"><title>Universal Network Scan</title>
<style>body{font:14px/1.45 system-ui,sans-serif;margin:32px;color:#17242b}h1{font-size:22px;margin:0 0 4px}h2{font-size:17px;margin:0 0 4px}p{color:#52636d;margin:0 0 20px}
table{border-collapse:collapse;width:100%}th,td{text-align:left;padding:7px 10px;border-bottom:1px solid #d9e1e5;vertical-align:top}th{background:#eef3f5;font-size:12px}</style>
<h1>Universal Network Scan BETA</h1>{{with .Client}}<h2>{{.}}</h2>{{end}}<p>{{.Targets}} · {{.When}} · {{len .Rows}} host</p>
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
	lang, format := r.URL.Query().Get("lang"), r.URL.Query().Get("format")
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
		WriteCSV(w, lang, rec.Hosts, devs)
	case "json":
		e := json.NewEncoder(w)
		e.SetIndent("", "  ")
		e.Encode(map[string]any{"client": client, "scan": rec, "devices": devs})
	case "html":
		var rows [][]string
		for _, h := range rec.Hosts {
			rows = append(rows, exportRow(h, devs[deviceID(h)]))
		}
		report.Execute(w, map[string]any{"Lang": lang, "Client": client, "Heads": heads(lang), "Rows": rows, "Targets": rec.Targets, "When": rec.Finished.Format("2006-01-02 15:04")})
	}
}
