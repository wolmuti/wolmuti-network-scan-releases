// Package listen finds the devices that share the local network whatever their
// IP address is, by listening to what they send to everybody.
package listen

import (
	"cmp"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"unscan/internal/scan"
)

// Entry is a device heard on the network.
type Entry struct {
	IP        string    `json:"ip"` // "" while it has none
	MAC       string    `json:"mac"`
	Vendor    string    `json:"vendor"`
	Name      string    `json:"name"`
	Info      string    `json:"info,omitempty"`
	Protocols []string  `json:"protocols"`
	VLAN      int       `json:"vlan,omitempty"`
	Foreign   bool      `json:"foreign"` // its address is outside our networks
	Range     string    `json:"range,omitempty"`
	Packets   int       `json:"packets"`
	Last      time.Time `json:"last"`
}

// maxPerMAC limits routers that answer ARP for whole networks.
const maxPerMAC = 32

type table struct {
	mu      sync.Mutex
	entries map[string]*Entry // by address and MAC
	protos  map[string]int
	packets int
	changed bool
	nets    []netip.Prefix
	own     map[string]bool // addresses and MACs of this computer
}

func newTable(ifs []scan.Interface) *table {
	t := &table{entries: map[string]*Entry{}, protos: map[string]int{}, own: map[string]bool{}}
	for _, i := range ifs {
		if p, err := netip.ParsePrefix(i.Network); err == nil {
			t.nets = append(t.nets, p)
		}
		t.own[i.IP] = true
		if i.MAC != "" {
			t.own[i.MAC] = true
		}
	}
	return t
}

func (t *table) add(s sighting) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s.mac != "" && t.own[s.mac] {
		return
	}
	t.packets++
	t.protos[s.proto]++
	ip := ""
	if s.ip.IsValid() {
		ip = s.ip.String()
	}
	if ip == "" && s.mac == "" || t.own[ip] {
		return
	}
	e := t.find(ip, s.mac)
	if e == nil {
		return
	}
	t.changed = true
	e.Packets++
	e.Last = time.Now()
	if s.mac != "" && e.MAC == "" {
		e.MAC, e.Vendor = s.mac, scan.Vendor(s.mac)
	}
	if !slices.Contains(e.Protocols, s.proto) {
		e.Protocols = append(e.Protocols, s.proto)
	}
	if s.name != "" {
		e.Name = strings.TrimSuffix(s.name, ".local")
	}
	if len(s.info) > len(e.Info) {
		e.Info = s.info
	}
	if s.vlan != 0 {
		e.VLAN = s.vlan
	}
}

// find returns the entry of a device, creating it or completing the one that
// was missing its MAC or its address.
func (t *table) find(ip, mac string) *Entry {
	key := ip + "|" + mac
	if e := t.entries[key]; e != nil {
		return e
	}
	same := 0
	for k, e := range t.entries {
		if ip != "" && e.IP == ip && (mac == "" || e.MAC == "") || mac != "" && e.MAC == mac && ip == "" {
			if mac != "" && e.MAC == "" { // heard without capture before
				delete(t.entries, k)
				t.entries[key] = e
				if o := t.entries["|"+mac]; o != nil { // and without address
					delete(t.entries, "|"+mac)
					e.Name, e.Info = cmp.Or(e.Name, o.Name), cmp.Or(e.Info, o.Info)
					e.Protocols, e.Packets = append(o.Protocols, e.Protocols...), e.Packets+o.Packets
				}
			}
			return e
		}
		if mac != "" && e.MAC == mac {
			same++
		}
	}
	if e := t.entries["|"+mac]; mac != "" && e != nil { // it had no address
		delete(t.entries, "|"+mac)
		t.entries[key] = e
		t.place(e, ip)
		return e
	}
	if same >= maxPerMAC || len(t.entries) >= 5000 {
		return nil
	}
	if a, err := netip.ParseAddr(ip); mac == "" && err == nil && t.ours(a) {
		go func() { // the announcements do not carry it
			if m := scan.ResolveMAC(a); m != "" {
				t.setMAC(ip, m)
			}
		}()
	}
	e := &Entry{MAC: mac, Vendor: scan.Vendor(mac), Protocols: []string{}}
	t.place(e, ip)
	t.entries[key] = e
	return e
}

func (t *table) place(e *Entry, ip string) {
	e.IP = ip
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return
	}
	if !t.ours(a) {
		e.Foreign, e.Range = true, scan.RangeOf(netip.PrefixFrom(a, 24))
	}
}

func (t *table) ours(a netip.Addr) bool {
	return slices.ContainsFunc(t.nets, func(n netip.Prefix) bool { return n.Contains(a) })
}

func (t *table) setMAC(ip, mac string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if e := t.entries[ip+"|"]; e != nil {
		delete(t.entries, ip+"|")
		e.MAC, e.Vendor = mac, scan.Vendor(mac)
		t.entries[ip+"|"+mac] = e
		t.changed = true
	}
}

// Update is the current result.
type Update struct {
	Hosts     []Entry        `json:"hosts"`
	Protocols map[string]int `json:"protocols"`
	Packets   int            `json:"packets"`
	Full      bool           `json:"full"`              // complete capture, not only announcements
	Warning   string         `json:"warning,omitempty"` // why the capture is not complete
}

func (t *table) update() (Update, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	changed := t.changed
	t.changed = false
	u := Update{Hosts: []Entry{}, Protocols: map[string]int{}, Packets: t.packets}
	for _, e := range t.entries {
		c := *e
		c.Protocols = slices.Clone(e.Protocols)
		u.Hosts = append(u.Hosts, c)
	}
	for k, v := range t.protos {
		u.Protocols[k] = v
	}
	slices.SortFunc(u.Hosts, func(a, b Entry) int {
		x, _ := netip.ParseAddr(a.IP)
		y, _ := netip.ParseAddr(b.IP)
		if c := x.Compare(y); c != 0 {
			return c
		}
		return strings.Compare(a.MAC, b.MAC)
	})
	return u, changed
}
