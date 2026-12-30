package scan

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestParseTargets(t *testing.T) {
	for in, want := range map[string][3]any{ // count, first, last
		"192.168.1.1-254":              {254, "192.168.1.1", "192.168.1.254"},
		"192.168.1.0/24":               {254, "192.168.1.1", "192.168.1.254"},
		"10.0.0.0/31":                  {2, "10.0.0.0", "10.0.0.1"},
		"10.0.0.7/32":                  {1, "10.0.0.7", "10.0.0.7"},
		"10.0.0.250 - 10.0.1.5":        {12, "10.0.0.250", "10.0.1.5"},
		"10.0.0.9, 10.0.0.3-9;1.1.1.1": {8, "1.1.1.1", "10.0.0.9"},
		"255.255.255.254-255":          {2, "255.255.255.254", "255.255.255.255"},
		"localhost":                    {1, "127.0.0.1", "127.0.0.1"},
	} {
		l, err := ParseTargets(in)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if len(l) != want[0] || l[0].String() != want[1] || l[len(l)-1].String() != want[2] {
			t.Errorf("%q: got %d %s..%s", in, len(l), l[0], l[len(l)-1])
		}
	}
	for _, in := range []string{"", " , ", "10.0.0.0/8", "10.0.0.9-3", "300.1.1.1", "10.0.0.1-300", "::1", "fe80::/64", "-oProxy=x", "a b;rm -rf", "10.0.0.1/99"} {
		if l, err := ParseTargets(in); err == nil {
			t.Errorf("%q accepted as %d addresses", in, len(l))
		}
	}
}

func TestValidHost(t *testing.T) {
	for _, s := range []string{"10.0.0.1", "nas.local", "my_host-1", "fe80::1"} {
		if !ValidHost(s) {
			t.Errorf("%q refused", s)
		}
	}
	for _, s := range []string{"", "-v", "a b", "a;b", "a&b", "$(x)", "a/b", "a\"b", "fe80::1%eth0", "x\n", strings.Repeat("a", 300)} {
		if ValidHost(s) {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestRangeOf(t *testing.T) {
	for in, want := range map[string]string{"192.168.1.33/24": "192.168.1.1-254", "10.0.4.1/22": "10.0.4.1-10.0.7.254"} {
		if got := RangeOf(netip.MustParsePrefix(in)); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestVendor(t *testing.T) {
	for mac, want := range map[string]string{"dc:a6:32:00:00:01": "Raspberry", "0011.3200.0001": "Synology", "00-50-56-AA-BB-CC": "VMware", "zz": "", "02:00:00:00:00:01": ""} {
		if got := Vendor(mac); !strings.HasPrefix(got, want) || want == "" && got != "" {
			t.Errorf("%s: %q", mac, got)
		}
	}
	if !RandomMAC("da:a1:19:01:02:50") || RandomMAC("dc:a6:32:00:00:01") {
		t.Error("RandomMAC")
	}
	if FormatMAC(make(net.HardwareAddr, 6)) != "" {
		t.Error("all-zero MAC must be empty")
	}
}

func TestParsePorts(t *testing.T) {
	if l, err := ParsePorts("22, 80-82,80"); err != nil || len(l) != 4 {
		t.Errorf("%v %v", l, err)
	}
	for _, s := range []string{"0", "70000", "9-1", "x", "1-2-3"} {
		if _, err := ParsePorts(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestSNMPRoundTrip(t *testing.T) {
	for _, o := range []string{"1.3.6.1.2.1.1.5.0", "1.3.6.1.4.1.8072.3.2.10", "2.16.840"} {
		b, err := encodeOID(o)
		if err != nil || decodeOID(b) != o {
			t.Errorf("%s -> %s %v", o, decodeOID(b), err)
		}
	}
	bind := tlv(0x30, append(tlv(0x06, []byte{0x2b, 6, 1, 2, 1, 1, 5, 0}), tlv(0x04, []byte("router"))...))
	body := append(append(tlv(0x02, berInt(1234)), 2, 1, 0, 2, 1, 0), tlv(0x30, bind)...)
	msg := tlv(0x30, append(append([]byte{2, 1, 1}, tlv(4, []byte("public"))...), tlv(0xa2, body)...))
	v, err := parseSNMP(msg, 1234)
	if err != nil || len(v) != 1 || v[0].Value != "router" || v[0].OID != oidSysName {
		t.Fatalf("%v %v", v, err)
	}
	if _, err := parseSNMP(msg, 1); err == nil {
		t.Error("answer to another request accepted")
	}
	for i := range msg { // truncated packets must not panic
		parseSNMP(msg[:i], 1234)
	}
	if _, s := snmpValue(2, []byte{0xff}); s != "-1" {
		t.Error("negative integer", s)
	}
}

func FuzzParsers(f *testing.F) {
	f.Add([]byte("HTTP/1.1 200 OK\r\nLOCATION: http://x/\r\n"))
	f.Add(netbiosQuery)
	f.Fuzz(func(t *testing.T, b []byte) {
		ip := netip.MustParseAddr("10.0.0.1")
		parseNetBIOS(b)
		parseSNMP(b, 1)
		parseMDNS(context.Background(), ip, b)
		parseWSD(context.Background(), ip, b)
		clean(string(b), 20)
	})
}

func TestParseNetBIOS(t *testing.T) {
	b := make([]byte, 56)
	b[2] = 0x84
	b = append(b, 2)
	add := func(name string, suffix byte, flags uint16) {
		b = append(b, []byte(name+strings.Repeat(" ", 15-len(name)))...)
		b = append(b, suffix)
		b = binary.BigEndian.AppendUint16(b, flags)
	}
	add("PC-UFFICIO", 0, 0x0400)
	add("STUDIO", 0, 0x8400)
	b = append(b, 0xb4, 0x2e, 0x99, 1, 2, 3)
	n := parseNetBIOS(b)
	if n == nil || n.Name != "PC-UFFICIO" || n.Group != "STUDIO" || n.MAC != "B4:2E:99:01:02:03" {
		t.Fatalf("%+v", n)
	}
}

func TestParseMDNS(t *testing.T) {
	name := dnsmessage.MustNewName
	h := func(n string, typ dnsmessage.Type) dnsmessage.ResourceHeader {
		return dnsmessage.ResourceHeader{Name: name(n), Type: typ, Class: dnsmessage.ClassINET}
	}
	m := dnsmessage.Message{Header: dnsmessage.Header{Response: true},
		Answers:     []dnsmessage.Resource{{Header: h("_ipp._tcp.local.", dnsmessage.TypePTR), Body: &dnsmessage.PTRResource{PTR: name("Sala._ipp._tcp.local.")}}},
		Additionals: []dnsmessage.Resource{{Header: h("sala.local.", dnsmessage.TypeA), Body: &dnsmessage.AResource{A: [4]byte{10, 0, 0, 1}}}, {Header: h("Sala._ipp._tcp.local.", dnsmessage.TypeTXT), Body: &dnsmessage.TXTResource{TXT: []string{"ty=LaserJet"}}}}}
	b, err := m.Pack()
	if err != nil {
		t.Fatal(err)
	}
	a, ok := parseMDNS(context.Background(), netip.MustParseAddr("10.0.0.1"), b)
	if !ok || a.Name != "sala.local" || a.Model != "LaserJet" || a.Services[0] != "ipp" {
		t.Fatalf("%+v", a)
	}
}

func TestSSDPIgnoresForeignLocation(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	hit := make(chan bool, 1)
	go func() {
		if c, err := l.Accept(); err == nil {
			hit <- true
			c.Close()
		}
	}()
	parseSSDP(context.Background(), netip.MustParseAddr("10.0.0.1"), []byte("HTTP/1.1 200 OK\r\nLOCATION: http://"+l.Addr().String()+"/\r\n"))
	select {
	case <-hit:
		t.Fatal("description fetched from an address other than the sender")
	case <-time.After(150 * time.Millisecond):
	}
}

func TestCleanRemovesControls(t *testing.T) {
	if s := clean("a\x1b[31m\r\n b\x00", 50); s != "a [31m b" {
		t.Errorf("%q", s)
	}
}

// TestLoopback scans this computer: it exercises the real sockets of each
// operating system.
func TestLoopback(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	port := l.Addr().(*net.TCPAddr).Port
	o := Options{Targets: []netip.Addr{netip.MustParseAddr("127.0.0.1")}, Ports: []int{port}, Timeout: time.Second, Workers: 2}
	hosts := Run(context.Background(), o, func(Host) {}, func(Progress) {})
	if len(hosts) != 1 || !hosts[0].has(port) || !hosts[0].Done {
		t.Fatalf("%+v", hosts)
	}
	if Interfaces() == nil {
		t.Error("nil interfaces would reach the page as null")
	}
	if len(Interfaces()) > 0 && Interfaces()[0].Range == "" {
		t.Error("interface without range")
	}
	neighbors()
	defaultGateway()
}
