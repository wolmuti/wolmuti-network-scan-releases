package listen

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"net"
	"strings"
	"testing"
	"time"

	"unscan/internal/scan"
)

func hx(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		panic(err)
	}
	return b
}

const (
	all = "ffffffffffff"
	mac = "a4cf12010220"
	arp = all + mac + "0806 0001 0800 06 04 0001" + mac + "c0a80114 000000000000 c0a80101"
)

func ip4(src, dst string, ttl byte, sport, dport int, data []byte) []byte {
	b := hx("4500 0000 0000 0000")
	b = append(b, ttl, 17, 0, 0)
	b = append(b, net.ParseIP(src).To4()...)
	b = append(b, net.ParseIP(dst).To4()...)
	b = binary.BigEndian.AppendUint16(b, uint16(sport))
	b = binary.BigEndian.AppendUint16(b, uint16(dport))
	b = binary.BigEndian.AppendUint16(b, uint16(8+len(data)))
	b = append(append(b, 0, 0), data...)
	binary.BigEndian.PutUint16(b[2:], uint16(len(b)))
	return b
}

func frame(dst string, ip []byte) []byte { return append(hx(dst+mac+"0800"), ip...) }

func dhcpRequest() []byte {
	b := make([]byte, 240)
	b[0], b[1], b[2] = 1, 1, 6
	copy(b[28:], hx("b4fbe4000001"))
	copy(b[236:], hx("63825363"))
	return append(b, "\x35\x01\x01\x0c\x06tablet\x3c\x07android\xff"...)
}

func TestParseFrame(t *testing.T) {
	vlan := hx(all + mac + "8100 0014" + arp[28:])
	copy(vlan[12:], hx("8100 0014 0806"))
	for name, c := range map[string]struct {
		frame                      []byte
		ok                         bool
		proto, mac, ip, name, info string
	}{
		"arp":         {hx(arp), true, "ARP", "A4:CF:12:01:02:20", "192.168.1.20", "", ""},
		"arp probe":   {hx(strings.Replace(arp, "c0a80114", "00000000", 1)), false, "", "", "", "", ""},
		"public":      {frame(all, ip4("8.8.8.8", "255.255.255.255", 64, 1, 2, nil)), false, "", "", "", "", ""},
		"forwarded":   {frame("001122334455", ip4("10.1.1.1", "10.2.2.2", 63, 1, 2, nil)), false, "", "", "", "", ""},
		"unicast":     {frame("001122334455", ip4("10.1.1.1", "10.2.2.2", 128, 1, 2, nil)), true, "IP", "A4:CF:12:01:02:20", "10.1.1.1", "", ""},
		"netbios":     {frame(all, ip4("10.1.1.1", "10.1.1.255", 128, 138, 138, nil)), true, "NetBIOS", "A4:CF:12:01:02:20", "10.1.1.1", "", ""},
		"upnp":        {frame("01005e7ffffa", ip4("10.1.1.1", "239.255.255.250", 4, 9, 1900, []byte("NOTIFY * HTTP/1.1\r\nSERVER: Linux UPnP/1.0 Sonos/70\r\n\r\n"))), true, "UPnP", "A4:CF:12:01:02:20", "10.1.1.1", "", "Linux UPnP/1.0 Sonos/70"},
		"dhcp":        {frame(all, ip4("0.0.0.0", "255.255.255.255", 64, 68, 67, dhcpRequest())), true, "DHCP", "B4:FB:E4:00:00:01", "", "tablet", "android"},
		"mikrotik":    {frame(all, ip4("172.16.9.1", "255.255.255.255", 64, 5678, 5678, []byte("\x00\x00\x00\x00\x00\x05\x00\x03cap\x00\x0c\x00\x05hAPac"))), true, "MikroTik", "A4:CF:12:01:02:20", "172.16.9.1", "cap", "MikroTik hAPac"},
		"ubiquiti":    {frame(all, ip4("192.168.7.5", "255.255.255.255", 64, 10001, 10001, []byte("\x01\x00\x00\x0a\x0b\x00\x02AP\x0c\x00\x02U6"))), true, "Ubiquiti", "A4:CF:12:01:02:20", "192.168.7.5", "AP", "Ubiquiti U6"},
		"lldp":        {append(hx("0180c200000e"+mac+"88cc 0207 04"+mac), "\x04\x02\x05a\x06\x02\x00\x78\x0a\x02sw\x0c\x03Mod\x10\x0c\x05\x01\xac\x14\x05\x02\x02\x00\x00\x00\x01\x00\x00\x00"...), true, "LLDP", "A4:CF:12:01:02:20", "172.20.5.2", "sw", "Mod"},
		"cdp":         {append(hx("01000ccccccc"+mac+"0030 aaaa03 00000c 2000 02b40000"), "\x00\x01\x00\x06sw\x00\x02\x00\x11\x00\x00\x00\x01\x01\x01\xcc\x00\x04\x0a\x63\x00\x07\x00\x06\x00\x08C296"...), true, "CDP", "A4:CF:12:01:02:20", "10.99.0.7", "sw", "C296"},
		"cut":         {hx(arp)[:30], false, "", "", "", "", ""},
		"multicast s": {append(hx("ffffffffffff01005e000001"), hx(arp)[12:]...), false, "", "", "", "", ""},
	} {
		s, ok := parseFrame(c.frame)
		if ok != c.ok {
			t.Errorf("%s: ok %v, %+v", name, ok, s)
		}
		if !ok || !c.ok {
			continue
		}
		ip := ""
		if s.ip.IsValid() {
			ip = s.ip.String()
		}
		if s.proto != c.proto || s.mac != c.mac || ip != c.ip || s.name != c.name || s.info != c.info {
			t.Errorf("%s: %+v", name, s)
		}
	}
	tagged := append(append(hx(all+mac), hx("8100 0014")...), hx(arp)[12:]...)
	if s, ok := parseFrame(tagged); !ok || s.vlan != 20 || s.proto != "ARP" {
		t.Errorf("vlan: %+v", s)
	}
}

func FuzzParseFrame(f *testing.F) {
	f.Add(hx(arp))
	f.Add(frame(all, ip4("0.0.0.0", "255.255.255.255", 64, 68, 67, dhcpRequest())))
	f.Add(frame(all, ip4("192.168.7.5", "255.255.255.255", 64, 1, 10001, []byte("\x01\x00\x00\x0a\x0b\x00\x02AP"))))
	f.Add(frame(all, ip4("192.168.7.5", "255.255.255.255", 64, 1, 5678, []byte("\x00\x00\x00\x00\x00\x05\x00\x03cap"))))
	f.Add(frame(all, ip4("192.168.7.5", "224.0.0.251", 255, 5353, 5353, make([]byte, 30))))
	f.Add(append(hx("0180c200000e"+mac+"88cc 0207 04"+mac), "\x10\x0c\x05\x01\xac\x14\x05\x02\x02\x00\x00\x00\x01\x00"...))
	f.Add(append(hx("01000ccccccc"+mac+"0030 aaaa03 00000c 2000 02b40000"), "\x00\x02\x00\x11\x00\x00\x00\x01\x01\x01\xcc\x00\x04\x0a\x63\x00\x07"...))
	f.Fuzz(func(t *testing.T, b []byte) {
		parseFrame(b)
		interesting(b, map[string]time.Time{}, time.Now())
		toEthernet(105, b)
	})
}

func FuzzReadPcap(f *testing.F) {
	f.Add(pcapFile(binary.LittleEndian, hx(arp)))
	f.Add(pcapngFile(binary.LittleEndian, 1, hx(arp)))
	f.Fuzz(func(t *testing.T, b []byte) { readPcap(bytes.NewReader(b), func([]byte) {}) })
}

func pcapFile(o binary.AppendByteOrder, frames ...[]byte) []byte {
	b := o.AppendUint32(nil, 0xa1b2c3d4)
	b = append(o.AppendUint16(o.AppendUint16(b, 2), 4), make([]byte, 8)...)
	b = o.AppendUint32(o.AppendUint32(b, 1600), 1)
	for _, f := range frames {
		b = append(b, make([]byte, 8)...)
		b = append(o.AppendUint32(o.AppendUint32(b, uint32(len(f))), uint32(len(f))), f...)
	}
	return b
}

func pcapngFile(o binary.AppendByteOrder, link uint16, frames ...[]byte) []byte {
	block := func(b []byte, typ uint32, body []byte) []byte {
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
		n := uint32(len(body) + 12)
		return o.AppendUint32(append(o.AppendUint32(o.AppendUint32(b, typ), n), body...), n)
	}
	b := block(nil, 0x0a0d0d0a, append(o.AppendUint32(nil, 0x1a2b3c4d), make([]byte, 12)...))
	b = block(b, 1, append(o.AppendUint16(nil, link), make([]byte, 6)...))
	b = block(b, 5, make([]byte, 12)) // statistics, ignored
	for _, f := range frames {
		h := append(make([]byte, 12), o.AppendUint32(o.AppendUint32(nil, uint32(len(f))), uint32(len(f)))...)
		b = block(b, 6, append(h, f...))
	}
	return b
}

func TestReadPcap(t *testing.T) {
	a, b := hx(arp), hx(arp)[:41]
	wifi := append(hx("8802 0000"+all+"001122334455"+mac+"0000 0000 aaaa03000000"), a[12:]...)
	for name, c := range map[string]struct {
		file []byte
		want [][]byte
	}{
		"pcap":        {pcapFile(binary.LittleEndian, a, b), [][]byte{a, b}},
		"pcap big":    {pcapFile(binary.BigEndian, a, b), [][]byte{a, b}},
		"pcapng":      {pcapngFile(binary.LittleEndian, 1, a, b), [][]byte{a, b}},
		"pcapng big":  {pcapngFile(binary.BigEndian, 1, a, b), [][]byte{a, b}},
		"pcapng wifi": {pcapngFile(binary.LittleEndian, 105, wifi), [][]byte{a}},
		"two parts":   {append(pcapngFile(binary.LittleEndian, 1, a), pcapngFile(binary.BigEndian, 1, b)...), [][]byte{a, b}},
		"cut":         {pcapFile(binary.LittleEndian, a, b)[:120], [][]byte{a}},
	} {
		var got [][]byte
		if err := readPcap(bytes.NewReader(c.file), func(f []byte) { got = append(got, bytes.Clone(f)) }); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: %d frames", name, len(got))
			continue
		}
		for i := range got {
			if !bytes.Equal(got[i], c.want[i]) {
				t.Errorf("%s: frame %d %x", name, i, got[i])
			}
		}
	}
	if readPcap(strings.NewReader("this is not a capture file"), nil) != errPcap {
		t.Error("garbage accepted")
	}
}

func TestTable(t *testing.T) {
	tb := newTable([]scan.Interface{{IP: "10.0.0.2", MAC: "02:00:00:00:00:02", Network: "10.0.0.0/24"}})
	add := func(proto, mac, ip, name string) {
		s := sighting{proto: proto, mac: mac, name: name}
		if ip != "" {
			s.ip = usable(net.ParseIP(ip).To4())
		}
		tb.add(s)
	}
	add("ARP", "02:00:00:00:00:02", "10.0.0.2", "")     // this computer
	add("DHCP", "A4:CF:12:01:02:20", "", "tv")          // no address yet
	add("mDNS", "", "192.168.1.20", "tv.local")         // no capture
	add("ARP", "A4:CF:12:01:02:20", "192.168.1.20", "") // completes both
	add("LLDP", "A4:CF:12:01:02:20", "", "")
	add("ARP", "A4:CF:12:01:02:21", "10.0.0.9", "")
	u, _ := tb.update()
	l := u.Hosts
	if len(l) != 2 || l[0].IP != "10.0.0.9" || l[0].Foreign || !l[1].Foreign || l[1].Range != "192.168.1.1-254" || l[1].Name != "tv" || l[1].MAC == "" || len(l[1].Protocols) != 4 {
		t.Errorf("%+v", l)
	}
	for i := range 100 {
		add("ARP", "A4:CF:12:01:02:99", net.IPv4(172, 16, 0, byte(i+1)).String(), "")
	}
	if u, _ := tb.update(); len(u.Hosts) != 2+maxPerMAC {
		t.Errorf("%d hosts", len(u.Hosts))
	}
}

func TestAcceptNeedsToken(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for _, s := range []string{"wrong\n", "secret\nF"} {
		c, err := net.Dial("tcp4", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.Write([]byte(s))
	}
	c, r, err := accept(l, "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if b, _ := r.ReadByte(); b != 'F' {
		t.Errorf("data after the token lost: %q", b)
	}
}
