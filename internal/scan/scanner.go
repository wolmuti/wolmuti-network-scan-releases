package scan

import (
	"context"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Host is a device found on the network.
type Host struct {
	IP        string   `json:"ip"`
	MAC       string   `json:"mac"`
	Vendor    string   `json:"vendor"`
	RandomMAC bool     `json:"randomMac,omitempty"`
	Name      string   `json:"name"`
	Names     []Name   `json:"names,omitempty"`
	Group     string   `json:"group,omitempty"`
	Model     string   `json:"model,omitempty"`
	OS        string   `json:"os,omitempty"`
	Type      string   `json:"type"`
	RTT       float64  `json:"rtt"` // milliseconds, -1 when ICMP is blocked
	TTL       int      `json:"ttl,omitempty"`
	Ports     []Port   `json:"ports"`
	Services  []string `json:"services,omitempty"`
	SNMP      string   `json:"snmp,omitempty"`
	Methods   []string `json:"methods"`
	Self      bool     `json:"self,omitempty"`
	Gateway   bool     `json:"gateway,omitempty"`
	Icon      string   `json:"icon,omitempty"` // as returned by Options.SaveIcon
	Done      bool     `json:"done"`

	iconRank int
}

// Name is a host name together with the protocol that supplied it.
type Name struct {
	Source string `json:"source"`
	Value  string `json:"value"`
}

// Options controls one scan.
type Options struct {
	Targets   []netip.Addr
	Ports     []int
	Timeout   time.Duration // per probe
	Workers   int
	Community string              // SNMP v2c community, "" disables SNMP
	Names     bool                // resolve names and query discovery protocols
	Banners   bool                // identify services on open ports
	SaveIcon  func([]byte) string // stores the icon of a device, nil to skip icons
}

// Profile returns the options of a named preset: fast, standard or deep.
func Profile(name string) Options {
	o := Options{Ports: DefaultPorts, Timeout: 700 * time.Millisecond, Workers: 128, Community: "public", Names: true, Banners: true}
	switch name {
	case "fast":
		o.Ports, o.Timeout, o.Banners, o.Community = []int{22, 80, 443, 445, 3389}, 400*time.Millisecond, false, ""
	case "deep":
		o.Timeout = 1500 * time.Millisecond
		o.Ports = nil
		for p := range PortNames {
			o.Ports = append(o.Ports, p)
		}
		slices.Sort(o.Ports)
	}
	return o
}

// Progress is reported while a scan runs.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
	Alive int `json:"alive"`
}

type scanner struct {
	Options
	pinger   Pinger
	ifs      []Interface
	onHost   func(Host)
	portSem  chan struct{}
	targets  map[netip.Addr]bool
	mu       sync.Mutex
	hosts    map[netip.Addr]*Host
	enriched sync.WaitGroup
	gateway  netip.Addr
	before   map[netip.Addr]neighbor
	upnpIcon map[netip.Addr]bool // already asked
}

// Run scans the targets. onHost is called, one call at a time, whenever a host
// is found or updated; it must not block for long.
func Run(ctx context.Context, o Options, onHost func(Host), onProgress func(Progress)) []Host {
	s := &scanner{Options: o, pinger: NewPinger(), ifs: Interfaces(), onHost: onHost,
		portSem: make(chan struct{}, 400), targets: map[netip.Addr]bool{}, hosts: map[netip.Addr]*Host{},
		gateway: defaultGateway(), before: neighbors(), upnpIcon: map[netip.Addr]bool{}}
	defer s.pinger.Close()
	for _, t := range o.Targets {
		s.targets[t] = true
	}

	var background sync.WaitGroup
	if o.Names && s.anyLocal() {
		background.Add(1)
		go func() {
			defer background.Done()
			discoverMulticast(ctx, s.ifs, 3*time.Second, s.announce)
		}()
	}

	var done atomic.Int64
	report := func() {
		s.mu.Lock()
		alive := len(s.hosts)
		s.mu.Unlock()
		onProgress(Progress{int(done.Load()), len(o.Targets), alive})
	}
	jobs := make(chan netip.Addr)
	var workers sync.WaitGroup
	for i := 0; i < min(max(o.Workers, 1), len(o.Targets)); i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for ip := range jobs {
				s.probe(ctx, ip)
				done.Add(1)
				report()
			}
		}()
	}
feed:
	for _, ip := range o.Targets {
		select {
		case jobs <- ip:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	workers.Wait()
	background.Wait()
	s.sweepNeighbors(ctx)
	s.enriched.Wait()
	report()

	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Host, 0, len(s.hosts))
	for _, h := range s.hosts {
		out = append(out, snapshot(h))
	}
	slices.SortFunc(out, func(a, b Host) int {
		return netip.MustParseAddr(a.IP).Compare(netip.MustParseAddr(b.IP))
	})
	return out
}

func (s *scanner) localTo(ip netip.Addr) *Interface {
	for i := range s.ifs {
		if s.ifs[i].prefix.Contains(ip) {
			return &s.ifs[i]
		}
	}
	return nil
}

func (s *scanner) anyLocal() bool {
	for ip := range s.targets {
		if s.localTo(ip) != nil {
			return true
		}
	}
	return false
}

// probe decides whether ip is alive: ICMP, ARP and TCP run together and the
// first positive answer wins.
func (s *scanner) probe(ctx context.Context, ip netip.Addr) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type hit struct {
		method, mac string
		ping        PingResult
	}
	var probes []func() *hit
	probes = append(probes, func() *hit {
		for try := 0; try < 2; try++ {
			if r, err := s.pinger.Ping(ctx, ip, s.Timeout); err == nil && r.OK {
				return &hit{method: "icmp", ping: r}
			}
			if ctx.Err() != nil {
				break
			}
		}
		return nil
	}, func() *hit {
		for _, p := range []int{443, 80, 445, 22} {
			if _, alive := DialPort(ctx, ip.String(), p, s.Timeout/2); alive {
				return &hit{method: "tcp"}
			}
		}
		return nil
	})
	if s.localTo(ip) != nil {
		probes = append(probes, func() *hit {
			if m := resolveMAC(ip); m != "" {
				return &hit{method: "arp", mac: m}
			}
			return nil
		})
	}
	results := make(chan *hit, len(probes))
	for _, p := range probes {
		go func() { results <- p() }()
	}
	// ICMP carries RTT and TTL, so once the host is known to be alive the
	// remaining probes still get to finish.
	for range probes {
		select {
		case h := <-results:
			if h != nil {
				s.found(ctx, ip, func(host *Host) {
					addUnique(&host.Methods, h.method)
					if h.mac != "" {
						setMAC(host, h.mac)
					}
					if h.method == "icmp" {
						host.RTT, host.TTL = float64(h.ping.RTT.Microseconds())/1000, h.ping.TTL
					}
				})
			}
		case <-ctx.Done():
			return
		}
	}
}

// found records a live host, applies update and starts its enrichment once.
func (s *scanner) found(_ context.Context, ip netip.Addr, update func(*Host)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.hosts[ip]
	isNew := h == nil
	if isNew {
		h = &Host{IP: ip.String(), RTT: -1, Ports: []Port{}, Gateway: ip == s.gateway}
		if i := s.localTo(ip); i != nil && i.IP == h.IP {
			h.Self = true
			if n, err := os.Hostname(); err == nil {
				h.addName("dns", n)
			}
			setMAC(h, i.MAC)
		}
		s.hosts[ip] = h
		s.enriched.Add(1)
	}
	update(h)
	s.publish(h)
	if isNew {
		go func() {
			defer s.enriched.Done()
			s.enrich(ip)
		}()
	}
}

func (s *scanner) publish(h *Host) {
	h.classify()
	s.onHost(snapshot(h))
}

func snapshot(h *Host) Host {
	c := *h
	c.Ports, c.Names = slices.Clone(h.Ports), slices.Clone(h.Names)
	c.Services, c.Methods = slices.Clone(h.Services), slices.Clone(h.Methods)
	return c
}

func (s *scanner) update(ip netip.Addr, f func(*Host)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h := s.hosts[ip]; h != nil {
		f(h)
		s.publish(h)
	}
}

// enrich collects names, ports and service details of a live host.
func (s *scanner) enrich(ip netip.Addr) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	do := func(f func()) { wg.Add(1); go func() { defer wg.Done(); f() }() }
	name := func(source, v string) {
		if v = clean(v, 100); v != "" && v != ip.String() {
			s.update(ip, func(h *Host) { h.addName(source, v) })
		}
	}
	if m, ok := neighbors()[ip]; ok {
		s.update(ip, func(h *Host) { setMAC(h, m.mac) })
	}
	if s.Names {
		do(func() { name("dns", reverseDNS(ctx, ip)) })
		do(func() { name("mdns", directPTR(ctx, ip, "5353", 1500*time.Millisecond)) })
		do(func() { name("llmnr", directPTR(ctx, ip, "5355", 1500*time.Millisecond)) })
		do(func() {
			if n := netbios(ctx, ip, 1500*time.Millisecond); n != nil {
				name("netbios", n.Name)
				s.update(ip, func(h *Host) {
					h.Group = clean(n.Group, 40)
					addUnique(&h.Services, "netbios")
					if h.MAC == "" && n.MAC != "" { // works across routers too
						setMAC(h, n.MAC)
					}
				})
			}
		})
	}
	if s.Community != "" {
		do(func() {
			v, err := SNMPGet(ctx, ip.String(), s.Community, 1200*time.Millisecond, oidSysDescr, oidSysName)
			if err != nil || len(v) < 2 {
				return
			}
			name("snmp", v[1].Value)
			s.update(ip, func(h *Host) {
				h.SNMP = clean(v[0].Value, 200)
				addUnique(&h.Services, "snmp")
			})
		})
	}
	for _, p := range s.Ports {
		do(func() {
			s.portSem <- struct{}{}
			open, _ := DialPort(ctx, ip.String(), p, s.Timeout)
			<-s.portSem
			if !open {
				return
			}
			port := Port{Port: p, Service: PortNames[p]}
			s.update(ip, func(h *Host) { h.setPort(port) })
			if s.Banners {
				port = Identify(ctx, ip, p)
				s.update(ip, func(h *Host) { h.setPort(port) })
				s.icon(ctx, ip, iconRank(p), port.icons)
			}
		})
	}
	wg.Wait()
	s.update(ip, func(h *Host) { h.Done = true })
}

// iconRank prefers the main page of a device to the services it hosts and to
// the icon in its UPnP description.
func iconRank(port int) int {
	switch port {
	case 443, 80:
		return 3
	case 8443, 8006, 8123, 5000, 5001, 8080:
		return 2
	}
	return 1
}

func (s *scanner) icon(ctx context.Context, ip netip.Addr, rank int, links []string) {
	if s.SaveIcon == nil || len(links) == 0 {
		return
	}
	if b := fetchIcon(ctx, links); b != nil {
		if id := s.SaveIcon(b); id != "" {
			s.update(ip, func(h *Host) {
				if rank > h.iconRank {
					h.Icon, h.iconRank = id, rank
				}
			})
		}
	}
}

// announce merges multicast answers. A device that announces itself is alive
// even when it ignores every probe.
func (s *scanner) announce(ip netip.Addr, a announcement) {
	if !s.targets[ip] {
		return
	}
	s.found(context.Background(), ip, func(h *Host) {
		addUnique(&h.Methods, a.Protocol)
		if a.Name != "" {
			h.addName(a.Protocol, a.Name)
		}
		if a.Model != "" && h.Model == "" {
			h.Model = strings.TrimSpace(a.Vendor + " " + a.Model)
		}
		for _, v := range a.Services {
			if len(h.Services) < 30 {
				addUnique(&h.Services, clean(v, 40))
			}
		}
	})
	if len(a.Icons) > 0 {
		s.mu.Lock()
		asked := s.upnpIcon[ip]
		s.upnpIcon[ip] = true
		s.mu.Unlock()
		if !asked { // devices answer several times
			s.icon(context.Background(), ip, 1, a.Icons)
		}
	}
}

// sweepNeighbors adds hosts that dropped every probe but answered ARP, which a
// firewall cannot hide, and fills in missing MAC addresses.
func (s *scanner) sweepNeighbors(ctx context.Context) {
	deadline := time.Now().Add(8 * time.Second)
	for {
		table, waiting := neighbors(), false
		for ip, n := range table {
			if !s.targets[ip] {
				continue
			}
			s.mu.Lock()
			h := s.hosts[ip]
			missing := h != nil && h.MAC == ""
			s.mu.Unlock()
			_, known := s.before[ip]
			switch {
			case missing:
				s.update(ip, func(h *Host) { setMAC(h, n.mac) })
			case h != nil:
			case n.fresh || n.cached && !known:
				s.found(ctx, ip, func(h *Host) { addUnique(&h.Methods, "arp"); setMAC(h, n.mac) })
			case n.cached:
				s.found(ctx, ip, func(h *Host) { addUnique(&h.Methods, "arp-cache"); setMAC(h, n.mac) })
			case n.pending:
				waiting = true
			}
		}
		if !waiting || time.Now().After(deadline) || ctx.Err() != nil {
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(400 * time.Millisecond):
		}
	}
}

func addUnique(l *[]string, v string) {
	if v != "" && !slices.Contains(*l, v) {
		*l = append(*l, v)
	}
}

func setMAC(h *Host, mac string) {
	if mac != "" {
		h.MAC, h.Vendor, h.RandomMAC = mac, Vendor(mac), RandomMAC(mac)
	}
}

func (h *Host) setPort(p Port) {
	i, ok := slices.BinarySearchFunc(h.Ports, p, func(a, b Port) int { return a.Port - b.Port })
	if ok {
		h.Ports[i] = p
	} else {
		h.Ports = slices.Insert(h.Ports, i, p)
	}
}

var nameRank = map[string]int{"dns": 1, "netbios": 2, "mdns": 3, "llmnr": 4, "snmp": 5, "ssdp": 6}

func (h *Host) addName(source, v string) {
	for i := range h.Names {
		if h.Names[i].Source == source {
			h.Names[i].Value = v
			h.pickName()
			return
		}
	}
	h.Names = append(h.Names, Name{source, v})
	h.pickName()
}

func (h *Host) pickName() {
	slices.SortFunc(h.Names, func(a, b Name) int { return nameRank[a.Source] - nameRank[b.Source] })
	h.Name = h.Names[0].Value
}

func (h *Host) has(ports ...int) bool {
	return slices.ContainsFunc(h.Ports, func(p Port) bool { return slices.Contains(ports, p.Port) })
}

func (h *Host) serves(names ...string) bool {
	return slices.ContainsFunc(h.Services, func(s string) bool {
		return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(s, n) })
	})
}

// classify guesses operating system and device type from the evidence so far.
func (h *Host) classify() {
	text := strings.ToLower(h.Vendor + " " + h.Model + " " + h.SNMP + " " + h.Name)
	for _, p := range h.Ports {
		text += " " + strings.ToLower(p.Banner)
	}
	in := func(words ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) })
	}
	h.OS = ""
	switch {
	case h.has(3389, 135, 5985) || in("windows", "microsoft-iis"):
		h.OS = "Windows"
	case h.has(62078):
		h.OS = "iOS"
	case h.has(548) && in("apple") || in("macos", "darwin"):
		h.OS = "macOS"
	case in("ubuntu", "debian", "raspbian", "linux", "centos", "fedora"):
		h.OS = "Linux"
	case h.TTL > 128:
		h.OS = "Network OS"
	case h.TTL > 64:
		h.OS = "Windows"
	case h.TTL > 0:
		h.OS = "Linux/Unix"
	}
	switch {
	case h.Gateway || in("router", "mikrotik", "fritz!box", "openwrt", "gateway") || h.serves("InternetGatewayDevice"):
		h.Type = "router"
	case h.has(9100, 515) || h.serves("printer", "ipp", "pdl-datastream", "PrintDeviceType", "Printer"):
		h.Type = "printer"
	case h.has(554, 8554) || h.serves("NetworkVideoTransmitter", "axis-video") || in("hikvision", "dahua", "axis comm", "ip camera"):
		h.Type = "camera"
	case in("synology", "qnap", "truenas", "openmediavault", "freenas"):
		h.Type = "nas"
	case h.has(5060) || in("yealink", "snom", "grandstream", "voip"):
		h.Type = "voip"
	case h.has(62078) || in("iphone", "ipad", "android"):
		h.Type = "phone"
	case h.serves("googlecast", "MediaRenderer", "airplay") || in("chromecast", "bravia", "roku", "smart tv"):
		h.Type = "media"
	case in("switch", "access point", "ubiquiti", "unifi", "tp-link", "netgear", "cisco", "aruba"):
		h.Type = "network"
	case in("espressif", "tuya", "shelly", "sonoff", "tasmota", "philips hue", "raspberry") || h.has(1883) || h.serves("hap", "matter"):
		h.Type = "iot"
	case h.OS == "Windows" || h.OS == "macOS" || h.has(3389, 5900):
		h.Type = "computer"
	case h.has(22, 25, 53, 3306, 5432, 8006):
		h.Type = "server"
	default:
		h.Type = "unknown"
	}
}

// LocalIPs returns the addresses of this computer.
func LocalIPs() []net.IP {
	var out []net.IP
	for _, i := range Interfaces() {
		out = append(out, net.ParseIP(i.IP))
	}
	return out
}
