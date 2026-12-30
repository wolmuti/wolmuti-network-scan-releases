package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"unscan/internal/scan"
	"unscan/internal/wolmuti"
)

type app struct {
	*Server
	base string
}

func newApp(t *testing.T, version string) app {
	s, err := New(Config{Version: version, Dir: t.TempDir(), Web: fstest.MapFS{"index.html": {Data: []byte("ui")}}, Defaults: Settings{InstallStats: true}})
	if err != nil {
		t.Fatal(err)
	}
	return serve(t, s)
}

func serve(t *testing.T, s *Server) app {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go http.Serve(l, s.Handler(l.Addr()))
	t.Cleanup(func() { l.Close(); s.Close() })
	return app{s, "http://" + l.Addr().String()}
}

func (a app) call(t *testing.T, method, path, body string, change func(*http.Request)) (int, string) {
	r, _ := http.NewRequest(method, a.base+path, strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: cookieName, Value: a.token})
	r.Header.Set("X-UNS", "1")
	if change != nil {
		change(r)
	}
	res, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestGuard(t *testing.T) {
	a := newApp(t, "1.0.0-dev")
	for name, c := range map[string]struct {
		method string
		change func(*http.Request)
		want   int
	}{
		"ok":             {"GET", nil, 200},
		"no cookie":      {"GET", func(r *http.Request) { r.Header.Del("Cookie") }, 401},
		"wrong cookie":   {"GET", func(r *http.Request) { r.Header.Set("Cookie", cookieName+"=x") }, 401},
		"dns rebinding":  {"GET", func(r *http.Request) { r.Host = "evil.example" }, 403},
		"foreign origin": {"GET", func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, 403},
		"no header":      {"POST", func(r *http.Request) { r.Header.Del("X-UNS") }, 403},
	} {
		path := "/api/state"
		if c.method == "POST" {
			path = "/api/scan"
		}
		if got, _ := a.call(t, c.method, path, "{}", c.change); got != c.want {
			t.Errorf("%s: %d", name, got)
		}
	}
	if got, _ := a.call(t, "GET", "/?t=wrong", "", nil); got != 403 {
		t.Errorf("wrong link: %d", got)
	}
}

func TestIcons(t *testing.T) {
	a := newApp(t, "1.0.0-dev")
	a.call(t, "POST", "/api/devices", `{"ip":"10.0.0.7","mac":"74:AC:B9:00:00:01"}`, nil)
	const path = "/api/devices/74:AC:B9:00:00:01/icon"
	if c, _ := a.call(t, "PUT", path, `{"data":"PGh0bWw+"}`, nil); c != 400 { // <html>
		t.Error("a page was accepted as an icon:", c)
	}
	const svg = `PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciLz4=`
	var r struct {
		Device   Device
		Settings Settings
	}
	put := func(body string) {
		r.Settings = Settings{}
		_, b := a.call(t, "PUT", path, body, nil)
		if err := json.Unmarshal([]byte(b), &r); err != nil {
			t.Fatal(b, err)
		}
	}
	put(`{"data":"` + svg + `"}`)
	id := r.Device.CustomIcon
	if !iconID.MatchString(id) || len(r.Settings.VendorIcons) != 0 {
		t.Fatalf("%+v", r)
	}
	r.Device = Device{}
	put(`{"data":"` + svg + `","vendor":true}`)
	if v := r.Device.Vendor; v == "" || r.Settings.VendorIcons[v] != id || r.Device.CustomIcon != "" {
		t.Errorf("%+v", r)
	}
	a.call(t, "PUT", "/api/settings", `{"theme":"dark"}`, nil) // the form does not lose them
	a.settings.View(func(v Settings) {
		if len(v.VendorIcons) != 1 {
			t.Error("vendor icons lost")
		}
	})
	if c, b := a.call(t, "GET", "/api/icon/"+id, "", nil); c != 200 || !strings.HasPrefix(b, "<svg") {
		t.Error(c, b)
	}
	if c, _ := a.call(t, "GET", "/api/icon/..%2f..%2fsettings.json", "", nil); c != 404 {
		t.Error("path traversal", c)
	}
}

func TestTermsStatisticsAndFeedback(t *testing.T) {
	type req struct{ path, body string }
	got := make(chan req, 10)
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- req{r.Method + " " + r.URL.String(), string(b)}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer site.Close()
	t.Setenv("WOLMUTI_API", site.URL)
	none := func(when string) {
		select {
		case r := <-got:
			t.Fatalf("%s: unexpected %+v", when, r)
		case <-time.After(150 * time.Millisecond):
		}
	}
	a := newApp(t, "1.0.0-beta.1")
	a.call(t, "POST", "/api/session", `{"lang":"it"}`, nil)
	none("before accepting the terms")
	if c, _ := a.call(t, "POST", "/api/terms", `{"accept":true,"approve":false}`, nil); c != 400 {
		t.Error("terms accepted without the specific approval")
	}
	a.call(t, "POST", "/api/terms", `{"accept":true,"approve":true,"lang":"it","region":"IT"}`, nil)
	r := <-got
	if r.path != "POST /installazione" || !strings.Contains(r.body, `"evento":"installazione"`) || strings.Contains(r.body, `"id"`) {
		t.Errorf("%+v", r)
	}
	time.Sleep(50 * time.Millisecond)
	a.call(t, "POST", "/api/session", `{"lang":"it"}`, nil)
	none("second start of the same version")
	// The settings form cannot touch what the application manages.
	a.call(t, "PUT", "/api/settings", `{"terms":0,"installStats":false,"theme":"dark"}`, nil)
	a.settings.View(func(v Settings) {
		if v.Terms != TermsVersion || !v.InstallStats || v.Theme != "dark" {
			t.Errorf("%+v", v)
		}
	})
	if c, _ := a.call(t, "POST", "/api/feedback/send", `{"kind":"idea","message":"ab"}`, nil); c != 400 {
		t.Error("empty feedback accepted")
	}
	if c, b := a.call(t, "POST", "/api/feedback/send", `{"kind":"idea","message":"Bello, però…","lang":"it"}`, nil); c != 200 {
		t.Error(b)
	}
	r = <-got
	var m map[string]string
	if json.Unmarshal([]byte(r.body), &m); r.path != "POST /feedback" || m["app"] != wolmuti.AppID || m["messaggio"] != "Bello, però…" || !strings.Contains(m["oggetto"], "BETA") {
		t.Errorf("%+v", r)
	}
	dev := newApp(t, "1.0.0-dev")
	dev.call(t, "POST", "/api/terms", `{"accept":true,"approve":true}`, nil)
	none("development build")
}

func TestMergeScan(t *testing.T) {
	targets, _ := scan.ParseTargets("10.0.0.1-10")
	devs := map[string]*Device{}
	merge := func(hosts ...scan.Host) ScanRecord {
		r := ScanRecord{Hosts: hosts, Finished: time.Now()}
		mergeScan(devs, &r, targets)
		return r
	}
	a, b := scan.Host{IP: "10.0.0.1", MAC: "AA"}, scan.Host{IP: "10.0.0.2"}
	if r := merge(a, b); len(r.New) != 0 {
		t.Error("first scan must not flag everything as new")
	}
	devs["ip:10.0.0.2"].Notes = "keep"
	b.MAC = "BB"
	if r := merge(b, scan.Host{IP: "10.0.0.3", MAC: "CC"}); len(r.New) != 1 || r.New[0] != "CC" || len(r.Missing) != 1 || r.Missing[0] != "AA" {
		t.Errorf("%+v", r)
	}
	if devs["BB"].Notes != "keep" || devs["ip:10.0.0.2"] != nil {
		t.Error("notes lost when the MAC became known")
	}
	a.IP = "10.0.0.9" // same device, new address from DHCP
	if r := merge(a); len(r.New) != 0 || devs["AA"].IP != "10.0.0.9" {
		t.Errorf("%+v", r)
	}
}

func TestCSVNeutralisesFormulas(t *testing.T) {
	var b bytes.Buffer
	WriteCSV(&b, Texts{lang: "en"}, []scan.Host{{IP: "10.0.0.1", Name: `=HYPERLINK("http://x")`, RTT: -1}}, nil)
	if !strings.Contains(b.String(), `'=HYPERLINK`) {
		t.Error(b.String())
	}
}

func TestDevices(t *testing.T) {
	a := newApp(t, "1.0.0-dev")
	if c, _ := a.call(t, "POST", "/api/devices", `{"mac":"zz","ip":"10.0.0.1"}`, nil); c != 400 {
		t.Error("bad MAC accepted")
	}
	c, b := a.call(t, "POST", "/api/devices", `{"mac":"dca6320a0b60","customName":"Pi"}`, nil)
	if c != 200 || !strings.Contains(b, "DC:A6:32:0A:0B:60") || !strings.Contains(b, "Raspberry") {
		t.Error(c, b)
	}
	if c, _ := a.call(t, "POST", "/api/devices", `{"mac":"dc:a6:32:0a:0b:60"}`, nil); c != 409 {
		t.Error("duplicate accepted")
	}
}

func TestExportAll(t *testing.T) {
	a := newApp(t, "1.0.0-dev")
	if c, _ := a.call(t, "POST", "/api/clients", `{"name":"Cliente di prova","sites":[{"name":"Sede","networks":[{"range":"10.0.0.0/24"}]}]}`, nil); c != 200 {
		t.Fatal(c)
	}
	var out struct {
		Clients []struct {
			Name  string
			Sites []struct{ Name string }
		}
		Settings Settings
	}
	c, body := a.call(t, "GET", "/api/export/all", "", nil)
	if json.Unmarshal([]byte(body), &out); c != 200 || len(out.Clients) != 1 || out.Clients[0].Name != "Cliente di prova" || out.Clients[0].Sites[0].Name != "Sede" {
		t.Errorf("%d %+v", c, out)
	}
}
