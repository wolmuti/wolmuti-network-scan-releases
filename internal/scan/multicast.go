package scan

import (
	"context"
	"encoding/xml"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
)

// announcement is what a device says about itself over multicast protocols.
type announcement struct {
	Protocol string // mdns, ssdp, wsd
	Name     string
	Model    string
	Vendor   string
	Services []string
	Icons    []string // addresses on the device
}

var mdnsServices = []string{
	"_services._dns-sd._udp", "_workstation._tcp", "_device-info._tcp", "_http._tcp", "_https._tcp",
	"_ssh._tcp", "_sftp-ssh._tcp", "_smb._tcp", "_afpovertcp._tcp", "_rfb._tcp",
	"_ipp._tcp", "_ipps._tcp", "_printer._tcp", "_pdl-datastream._tcp", "_scanner._tcp", "_uscan._tcp",
	"_airplay._tcp", "_raop._tcp", "_googlecast._tcp", "_spotify-connect._tcp", "_hap._tcp",
	"_companion-link._tcp", "_apple-mobdev2._tcp", "_homekit._tcp", "_matter._tcp", "_mqtt._tcp", "_axis-video._tcp",
}

const ssdpSearch = "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: ssdp:all\r\n\r\n"

const wsdProbe = `<?xml version="1.0" encoding="utf-8"?><soap:Envelope xmlns:soap="http://www.w3.org/2003/05/soap-envelope" xmlns:wsa="http://schemas.xmlsoap.org/ws/2004/08/addressing" xmlns:wsd="http://schemas.xmlsoap.org/ws/2005/04/discovery"><soap:Header><wsa:To>urn:schemas-xmlsoap-org:ws:2005:04:discovery</wsa:To><wsa:Action>http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</wsa:Action><wsa:MessageID>urn:uuid:5d3c0f0e-6a52-4a0b-9d8e-0c1b7a2f4e11</wsa:MessageID></soap:Header><soap:Body><wsd:Probe/></soap:Body></soap:Envelope>`

// MDNSQuestions returns the packets that ask for every common service.
func MDNSQuestions() (out [][]byte) {
	for _, s := range mdnsServices {
		out = append(out, dnsQuery(s+".local.", dnsmessage.TypePTR))
	}
	return out
}

// discoverMulticast queries mDNS, SSDP and WS-Discovery on every interface.
// Questions leave from ephemeral ports, so answers come back unicast and no
// well-known port has to be bound.
func discoverMulticast(ctx context.Context, ifs []Interface, wait time.Duration, emit func(netip.Addr, announcement)) {
	var wg sync.WaitGroup
	for _, i := range ifs {
		run := func(group string, packets [][]byte, parse func(context.Context, netip.Addr, []byte) (announcement, bool)) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				multicastQuery(ctx, i, group, packets, wait, func(ip netip.Addr, b []byte) {
					if a, ok := parse(ctx, ip, b); ok {
						emit(ip, a)
					}
				})
			}()
		}
		run("224.0.0.251:5353", MDNSQuestions(), parseMDNS)
		run("239.255.255.250:1900", [][]byte{[]byte(ssdpSearch)}, parseSSDP)
		run("239.255.255.250:3702", [][]byte{[]byte(wsdProbe)}, parseWSD)
	}
	wg.Wait()
}

func multicastQuery(ctx context.Context, i Interface, group string, packets [][]byte, wait time.Duration, handle func(netip.Addr, []byte)) {
	c, err := net.ListenPacket("udp4", i.IP+":0")
	if err != nil {
		return
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	pc := ipv4.NewPacketConn(c)
	if ifi, err := net.InterfaceByIndex(i.index); err == nil {
		pc.SetMulticastInterface(ifi)
	}
	pc.SetMulticastTTL(2)
	dst, _ := net.ResolveUDPAddr("udp4", group)
	go func() {
		for round := 0; round < 2; round++ { // multicast is lossy, ask twice
			for _, p := range packets {
				c.WriteTo(p, dst)
				time.Sleep(8 * time.Millisecond)
			}
			time.Sleep(wait / 3)
		}
	}()
	c.SetReadDeadline(time.Now().Add(wait))
	var wg sync.WaitGroup
	defer wg.Wait()
	buf := make([]byte, 65536)
	for {
		n, src, err := c.ReadFrom(buf)
		if err != nil {
			return
		}
		ip, ok := netip.AddrFromSlice(src.(*net.UDPAddr).IP.To4())
		if !ok {
			continue
		}
		b := append([]byte(nil), buf[:n]...)
		wg.Add(1)
		go func() { defer wg.Done(); handle(ip, b) }()
	}
}

func parseMDNS(_ context.Context, ip netip.Addr, b []byte) (announcement, bool) {
	var m dnsmessage.Message
	if m.Unpack(b) != nil || !m.Header.Response {
		return announcement{}, false
	}
	a := announcement{Protocol: "mdns"}
	for _, r := range append(append(m.Answers, m.Additionals...), m.Authorities...) {
		owner := trimName(r.Header.Name.String())
		switch v := r.Body.(type) {
		case *dnsmessage.PTRResource:
			svc := owner
			if strings.HasPrefix(owner, "_services._dns-sd") {
				svc = trimName(v.PTR.String())
			}
			if s := strings.TrimSuffix(svc, ".local"); strings.HasPrefix(s, "_") {
				a.Services = append(a.Services, strings.TrimPrefix(strings.NewReplacer("._tcp", "", "._udp", "").Replace(s), "_"))
			}
		case *dnsmessage.SRVResource:
			if a.Name == "" {
				a.Name = trimName(v.Target.String())
			}
		case *dnsmessage.AResource:
			if netip.AddrFrom4(v.A) == ip {
				a.Name = owner
			}
		case *dnsmessage.TXTResource:
			for _, t := range v.TXT {
				k, val, _ := strings.Cut(t, "=")
				switch strings.ToLower(k) {
				case "model", "md", "ty":
					if a.Model == "" {
						a.Model = clean(val, 80)
					}
				}
			}
		}
	}
	return a, a.Name != "" || a.Model != "" || len(a.Services) > 0
}

func parseSSDP(ctx context.Context, ip netip.Addr, b []byte) (announcement, bool) {
	h := map[string]string{}
	for _, l := range strings.Split(string(b), "\r\n") {
		if k, v, ok := strings.Cut(l, ":"); ok {
			h[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	a := announcement{Protocol: "ssdp"}
	if st := h["st"]; strings.Contains(st, ":device:") {
		a.Services = append(a.Services, strings.Split(st[strings.Index(st, ":device:")+8:], ":")[0])
	}
	// The description is fetched only from the device that answered: anything
	// else would let a host on the network steer our requests elsewhere.
	if u, err := url.Parse(h["location"]); err == nil && u.Scheme == "http" && u.Hostname() == ip.String() {
		ssdpDescription(ctx, u.String(), &a)
	}
	return a, len(h) > 0
}

var ssdpCache = struct {
	sync.Mutex
	m map[string]*ssdpEntry
}{m: map[string]*ssdpEntry{}}

type ssdpEntry struct {
	once sync.Once
	at   time.Time
	a    announcement
}

func ssdpDescription(ctx context.Context, loc string, a *announcement) {
	ssdpCache.Lock()
	e := ssdpCache.m[loc]
	if e == nil || time.Since(e.at) > time.Minute {
		if len(ssdpCache.m) > 2000 {
			clear(ssdpCache.m)
		}
		e = &ssdpEntry{at: time.Now()}
		ssdpCache.m[loc] = e
	}
	ssdpCache.Unlock()
	e.once.Do(func() {
		req, err := http.NewRequestWithContext(ctx, "GET", loc, nil)
		if err != nil {
			return
		}
		res, err := probeClient.Do(req)
		if err != nil {
			return
		}
		defer res.Body.Close()
		var d struct {
			Device struct {
				FriendlyName string `xml:"friendlyName"`
				Manufacturer string `xml:"manufacturer"`
				ModelName    string `xml:"modelName"`
				Icons        []struct {
					URL string `xml:"url"`
				} `xml:"iconList>icon"`
			} `xml:"device"`
		}
		if xml.NewDecoder(io.LimitReader(res.Body, 256<<10)).Decode(&d) == nil {
			e.a.Name, e.a.Vendor, e.a.Model = clean(d.Device.FriendlyName, 80), clean(d.Device.Manufacturer, 80), clean(d.Device.ModelName, 80)
			for _, i := range d.Device.Icons {
				if u, ok := sameHost(req.URL, i.URL); ok && len(e.a.Icons) < 3 {
					e.a.Icons = append(e.a.Icons, u)
				}
			}
		}
	})
	a.Name, a.Vendor, a.Model, a.Icons = e.a.Name, e.a.Vendor, e.a.Model, e.a.Icons
}

var wsdTypes = regexp.MustCompile(`(?s)<(?:\w+:)?Types[^>]*>(.*?)</`)

func parseWSD(_ context.Context, _ netip.Addr, b []byte) (announcement, bool) {
	if !strings.Contains(string(b), "ProbeMatch") {
		return announcement{}, false
	}
	a := announcement{Protocol: "wsd"}
	if m := wsdTypes.FindSubmatch(b); m != nil {
		for _, t := range strings.Fields(string(m[1])) {
			if _, v, ok := strings.Cut(t, ":"); ok {
				t = v
			}
			a.Services = append(a.Services, clean(t, 40))
		}
	}
	return a, true
}

// ParseAnnouncement reads what a device sends to everybody on the mDNS, UPnP
// and WS-Discovery ports: its name and its model. Nothing is asked back.
func ParseAnnouncement(port int, ip netip.Addr, b []byte) (name, info string) {
	switch port {
	case 5353:
		a, _ := parseMDNS(context.Background(), ip, b)
		return clean(a.Name, 80), a.Model
	case 1900:
		for _, l := range strings.Split(string(b), "\r\n") {
			if k, v, ok := strings.Cut(l, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "server") {
				return "", clean(v, 80)
			}
		}
	}
	return "", ""
}
