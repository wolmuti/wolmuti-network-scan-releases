package server

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"unscan/internal/scan"
)

type state struct {
	Site      string
	Locked    bool
	Protected bool
	Devices   []Device
	Clients   []Client
	Last      ScanRecord
}

func (a app) state(t *testing.T) (st state) {
	_, b := a.call(t, "GET", "/api/state", "", nil)
	if err := json.Unmarshal([]byte(b), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func (a app) must(t *testing.T, method, path, body string) string {
	t.Helper()
	c, b := a.call(t, method, path, body, nil)
	if c != 200 {
		t.Fatalf("%s %s: %d %s", method, path, c, b)
	}
	return b
}

func onDisk(t *testing.T, dir, text string) (found bool) {
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(p); strings.Contains(string(b), text) {
			found = true
		}
		return nil
	})
	return found
}

const sample = `{"name":" Cliente di prova ","contact":"Ufficio tecnico","sites":[
	{"name":"Sede principale","networks":[{"name":"Uffici","range":"192.168.1.0/24"},{"range":""}],"snmp":"segreta-snmp"},
	{"name":"Magazzino","networks":[{"range":"192.168.1.1-254, nas.magazzino"}]}]}`

func TestClients(t *testing.T) {
	a := newApp(t, "1.0.0-dev")
	for _, bad := range []string{`{"name":""}`, `{"name":"x"}`, `{"name":"x","sites":[{"name":""}]}`, `{"name":"x","sites":[{"name":"s","networks":[{"range":"300.1.1.1"}]}]}`, `{"name":"x","sites":[{"name":"s","ports":"abc"}]}`} {
		if c, b := a.call(t, "POST", "/api/clients", bad, nil); c != 400 {
			t.Error(bad, c, b)
		}
	}
	var c Client
	json.Unmarshal([]byte(a.must(t, "POST", "/api/clients", sample)), &c)
	if c.Name != "Cliente di prova" || len(c.Sites) != 2 || len(c.Sites[0].Networks) != 1 || c.Sites[0].ID == "" {
		t.Fatalf("%+v", c)
	}

	// The free scan is never written; it can be saved to a site.
	a.must(t, "POST", "/api/devices", `{"ip":"192.168.1.9","customName":"apparato-libero"}`)
	if onDisk(t, a.cfg.Dir, "apparato-libero") {
		t.Error("free scan written on disk")
	}
	a.work().last.Update(func(v *ScanRecord) error {
		*v = ScanRecord{Targets: "192.168.1.0/24", Finished: time.Now(), Hosts: []scan.Host{{IP: "192.168.1.1", MAC: "02:AA:00:00:00:01", Gateway: true}}}
		return nil
	})
	office, store := c.Sites[0].ID, c.Sites[1].ID
	a.must(t, "POST", "/api/site", `{"id":"`+office+`","keep":true}`)
	st := a.state(t)
	if st.Site != office || len(st.Devices) != 2 || st.Clients[0].Sites[0].Devices != 2 || len(st.Clients[0].Sites[0].Gateways) != 1 || len(st.Last.Hosts) != 1 {
		t.Errorf("%+v", st)
	}
	if !onDisk(t, a.cfg.Dir, "apparato-libero") {
		t.Error("not saved")
	}

	// Same address, another site: nothing in common.
	a.must(t, "POST", "/api/site", `{"id":"`+store+`"}`)
	if st = a.state(t); len(st.Devices) != 0 || len(st.Last.Hosts) != 0 {
		t.Errorf("sites are mixed: %+v", st)
	}
	a.must(t, "POST", "/api/devices", `{"ip":"192.168.1.9","customName":"altro"}`)
	if _, b := a.call(t, "GET", "/api/export?format=html&lang=it", "", nil); !strings.Contains(b, "Cliente di prova - Magazzino") {
		t.Error("client missing in the report")
	}

	// Always a new free scan, also after a restart.
	a.must(t, "POST", "/api/site", `{"id":""}`)
	if st = a.state(t); st.Site != "" || len(st.Devices) != 0 {
		t.Errorf("%+v", st)
	}
	if code, _ := a.call(t, "POST", "/api/site", `{"id":"../.."}`, nil); code != 409 {
		t.Error(code)
	}

	// Editing keeps the data; a removed site is deleted, unless open.
	a.must(t, "POST", "/api/site", `{"id":"`+store+`"}`)
	c.Sites = c.Sites[:1]
	c.Name = "Cliente nuovo"
	b, _ := json.Marshal(c)
	if code, _ := a.call(t, "PUT", "/api/clients/"+c.ID, string(b), nil); code != 409 {
		t.Error("open site removed", code)
	}
	a.must(t, "POST", "/api/site", `{"id":"`+office+`"}`)
	a.must(t, "PUT", "/api/clients/"+c.ID, string(b))
	if st = a.state(t); st.Clients[0].Name != "Cliente nuovo" || st.Clients[0].Sites[0].Devices != 2 || onDisk(t, a.cfg.Dir, "altro") {
		t.Errorf("%+v", st.Clients)
	}
	a.must(t, "DELETE", "/api/clients/"+c.ID, "")
	if st = a.state(t); len(st.Clients) != 0 || st.Site != "" || onDisk(t, a.cfg.Dir, "apparato-libero") {
		t.Errorf("%+v", st)
	}
}

func TestPassword(t *testing.T) {
	a := newApp(t, "1.0.0-dev")
	var c Client
	json.Unmarshal([]byte(a.must(t, "POST", "/api/clients", sample)), &c)
	a.must(t, "POST", "/api/site", `{"id":"`+c.Sites[0].ID+`"}`)
	a.must(t, "POST", "/api/devices", `{"ip":"192.168.1.9","customName":"server-anagrafe"}`)
	if code, _ := a.call(t, "PUT", "/api/password", `{"new":"corta"}`, nil); code != 400 {
		t.Error("short password accepted")
	}
	a.must(t, "PUT", "/api/password", `{"new":"password lunga"}`)
	a.must(t, "POST", "/api/devices", `{"ip":"192.168.1.10","customName":"server-tributi"}`)
	for _, s := range []string{"server-anagrafe", "server-tributi", "Cliente di prova", "segreta-snmp"} {
		if onDisk(t, a.cfg.Dir, s) {
			t.Error("readable on disk:", s)
		}
	}
	start := func() app {
		s, err := New(a.cfg)
		if err != nil {
			t.Fatal(err)
		}
		return serve(t, s)
	}
	a = start()
	if st := a.state(t); !st.Locked || !st.Protected || len(st.Clients) != 0 {
		t.Fatalf("%+v", st)
	}
	if code, _ := a.call(t, "POST", "/api/clients", sample, nil); code != 423 {
		t.Error("client added while locked", code)
	}
	a.must(t, "POST", "/api/devices", `{"ip":"10.0.0.1"}`) // the free scan works
	if code, _ := a.call(t, "POST", "/api/unlock", `{"password":"altra password"}`, nil); code != 403 {
		t.Error("wrong password", code)
	}
	a.must(t, "POST", "/api/unlock", `{"password":"password lunga"}`)
	a.must(t, "POST", "/api/site", `{"id":"`+c.Sites[0].ID+`"}`)
	if st := a.state(t); st.Locked || len(st.Devices) != 2 {
		t.Fatalf("%+v", st)
	}
	if code, _ := a.call(t, "PUT", "/api/password", `{"current":"no no no no","new":""}`, nil); code != 403 {
		t.Error("removed with a wrong password", code)
	}
	a.must(t, "PUT", "/api/password", `{"current":"password lunga","new":""}`)
	if st := a.state(t); st.Protected || len(st.Devices) != 2 || !onDisk(t, a.cfg.Dir, "server-anagrafe") {
		t.Fatalf("%+v", st)
	}
	if st := start().state(t); st.Locked || len(st.Clients) != 1 || st.Site != "" {
		t.Fatalf("%+v", st)
	}
}

func TestImportOld(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "devices.json"), []byte(`{"ip:10.0.0.4":{"id":"ip:10.0.0.4","ip":"10.0.0.4","customName":"Stampante"}}`), 0o600)
	os.WriteFile(filepath.Join(dir, "last-scan.json"), []byte(`{"targets":"10.0.0.1-254","finished":"2026-12-23T08:00:00Z","hosts":[]}`), 0o600)
	for range 2 { // only once
		s, err := New(Config{Version: "1.0.0-dev", Dir: dir, Web: fstest.MapFS{}})
		if err != nil {
			t.Fatal(err)
		}
		l := s.clients()
		if len(l) != 1 || l[0].Sites[0].Devices != 1 || l[0].Sites[0].Networks[0].Range != "10.0.0.1-254" {
			t.Fatalf("%+v", l)
		}
		if err := s.selectSite(l[0].Sites[0].ID, false); err != nil {
			t.Fatal(err)
		}
		s.work().devices.View(func(m map[string]*Device) {
			if m["ip:10.0.0.4"] == nil || m["ip:10.0.0.4"].CustomName != "Stampante" {
				t.Error("annotations lost")
			}
		})
	}
}
