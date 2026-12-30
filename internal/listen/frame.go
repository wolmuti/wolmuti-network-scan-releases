package listen

import (
	"encoding/binary"
	"net/netip"
	"strings"

	"unscan/internal/scan"
)

// sighting is what one packet says about the device that sent it.
type sighting struct {
	proto string
	mac   string
	ip    netip.Addr // invalid when the packet does not tell
	name  string
	info  string // model or description
	vlan  int
}

// parseFrame reads an Ethernet frame. It returns false for packets that say
// nothing about their sender, such as those forwarded by a router.
func parseFrame(b []byte) (sighting, bool) {
	if len(b) < 14 {
		return sighting{}, false
	}
	dst, src := b[:6], b[6:12]
	s := sighting{mac: scan.FormatMAC(src)}
	typ, p := binary.BigEndian.Uint16(b[12:]), b[14:]
	for (typ == 0x8100 || typ == 0x88a8) && len(p) >= 4 {
		if s.vlan == 0 {
			s.vlan = int(binary.BigEndian.Uint16(p) & 0xfff)
		}
		typ, p = binary.BigEndian.Uint16(p[2:]), p[4:]
	}
	if s.mac == "" || src[0]&1 == 1 {
		return s, false
	}
	switch {
	case typ == 0x0806:
		return s, s.arp(p)
	case typ == 0x0800:
		return s, s.ipv4(p, dst[0]&1 == 1)
	case typ == 0x88cc:
		return s, s.lldp(p)
	case typ <= 1500 && len(p) > 8 && string(p[:8]) == "\xaa\xaa\x03\x00\x00\x0c\x20\x00":
		return s, s.cdp(p[8:])
	}
	return s, false
}

func (s *sighting) arp(p []byte) bool {
	if len(p) < 28 || binary.BigEndian.Uint16(p[2:]) != 0x0800 || p[4] != 6 || p[5] != 4 {
		return false
	}
	s.proto = "ARP"
	s.mac = scan.FormatMAC(p[8:14])
	s.ip = usable(p[14:18])
	return s.mac != "" && s.ip.IsValid()
}

// usable returns the address, or the zero one when it cannot be of a device.
func usable(b []byte) netip.Addr {
	a := netip.AddrFrom4([4]byte(b))
	if a.IsUnspecified() || a.IsLoopback() || a.IsMulticast() || b[0] == 0 || b[0] >= 240 {
		return netip.Addr{}
	}
	return a
}

func (s *sighting) ipv4(p []byte, group bool) bool {
	if len(p) < 20 || p[0]>>4 != 4 {
		return false
	}
	h := int(p[0]&15) * 4
	ttl, ip := p[8], usable(p[12:16])
	if h < 20 || len(p) < h {
		return false
	}
	s.ip, s.proto = ip, "IP"
	if n := int(binary.BigEndian.Uint16(p[2:])); n >= h && n < len(p) {
		p = p[:n] // Ethernet padding
	}
	fragment := binary.BigEndian.Uint16(p[6:])&0x1fff != 0
	if u := p[h:]; p[9] == 17 && len(u) >= 8 && !fragment {
		from, to := binary.BigEndian.Uint16(u), binary.BigEndian.Uint16(u[2:])
		if from == 68 && to == 67 {
			return s.dhcp(u[8:])
		}
		if group {
			s.datagram(int(to), u[8:])
		}
	}
	// Traffic from elsewhere carries the MAC of the router: it is recognised by
	// a public address or by a time to live already reduced.
	direct := group || ttl == 64 || ttl == 128 || ttl == 255
	return ip.IsValid() && direct && (ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

// datagram reads the discovery protocols that devices send to everybody.
func (s *sighting) datagram(port int, b []byte) {
	switch port {
	case 137, 138:
		s.proto = "NetBIOS"
	case 5678:
		s.mndp(b)
	case 10001:
		s.ubiquiti(b)
	case 6666, 6667:
		s.proto, s.info = "Tuya", "Tuya / Smart Life"
	case 5353, 1900, 3702, 5355:
		s.proto = map[int]string{5353: "mDNS", 1900: "UPnP", 3702: "WS-Discovery", 5355: "LLMNR"}[port]
		s.name, s.info = scan.ParseAnnouncement(port, s.ip, b)
	}
}

func text(b []byte) string { return scan.Clean(string(b), 80) }

// dhcp reads the request of a device that is looking for an address.
func (s *sighting) dhcp(b []byte) bool {
	if len(b) < 240 || b[0] != 1 || binary.BigEndian.Uint32(b[236:]) != 0x63825363 {
		return false
	}
	s.proto = "DHCP"
	if m := scan.FormatMAC(b[28:34]); m != "" {
		s.mac = m
	}
	for o := b[240:]; len(o) >= 2 && o[0] != 255; {
		if o[0] == 0 {
			o = o[1:]
			continue
		}
		n := int(o[1])
		if len(o) < 2+n {
			break
		}
		switch v := o[2 : 2+n]; o[0] {
		case 12:
			s.name = text(v)
		case 60:
			s.info = text(v)
		}
		o = o[2+n:]
	}
	return true
}

// tlvs calls f for each element of a list with 2-byte types and lengths. With
// whole, the length also counts the 4 bytes of the header.
func tlvs(b []byte, whole bool, f func(t uint16, v []byte)) {
	for len(b) >= 4 {
		t, n := binary.BigEndian.Uint16(b), int(binary.BigEndian.Uint16(b[2:]))
		if whole {
			n -= 4
		}
		if n < 0 || len(b) < 4+n {
			return
		}
		f(t, b[4:4+n])
		b = b[4+n:]
	}
}

func (s *sighting) lldp(b []byte) bool {
	s.proto = "LLDP"
	for len(b) >= 2 {
		h := binary.BigEndian.Uint16(b)
		t, n := h>>9, int(h&0x1ff)
		if t == 0 || len(b) < 2+n {
			break
		}
		switch v := b[2 : 2+n]; t {
		case 5:
			s.name = text(v)
		case 6:
			s.info = text(v)
		case 8: // management address: length, family 1 = IPv4
			if n >= 6 && v[0] == 5 && v[1] == 1 {
				s.ip = usable(v[2:6])
			}
		}
		b = b[2+n:]
	}
	return true
}

func (s *sighting) cdp(b []byte) bool {
	if len(b) < 4 {
		return false
	}
	s.proto = "CDP"
	tlvs(b[4:], true, func(t uint16, v []byte) {
		switch t {
		case 1:
			s.name = text(v)
		case 6:
			s.info = text(v)
		case 2, 0x16: // count, then type, length, protocol, address length, address
			if len(v) >= 13 && v[4] == 1 && v[5] == 1 && v[6] == 0xcc && binary.BigEndian.Uint16(v[7:]) == 4 && !s.ip.IsValid() {
				s.ip = usable(v[9:13])
			}
		}
	})
	return true
}

func (s *sighting) mndp(b []byte) {
	s.proto = "MikroTik"
	if len(b) < 8 {
		return
	}
	board := ""
	tlvs(b[4:], false, func(t uint16, v []byte) {
		switch t {
		case 1:
			if m := scan.FormatMAC(v); len(v) == 6 && s.mac == "" {
				s.mac = m
			}
		case 5:
			s.name = text(v)
		case 12:
			board = text(v)
		}
	})
	s.info = strings.TrimSpace("MikroTik " + board)
}

// ubiquiti reads the discovery packets of UniFi, airMAX and EdgeMAX devices.
func (s *sighting) ubiquiti(b []byte) {
	s.proto = "Ubiquiti"
	if len(b) < 4 || b[0] != 1 && b[0] != 2 {
		return
	}
	for b = b[4:]; len(b) >= 3; {
		t, n := b[0], int(binary.BigEndian.Uint16(b[1:]))
		if len(b) < 3+n {
			return
		}
		switch v := b[3 : 3+n]; t {
		case 0x02: // MAC and address
			if n == 10 {
				if m := scan.FormatMAC(v[:6]); s.mac == "" {
					s.mac = m
				}
				if a := usable(v[6:]); a.IsValid() && !s.ip.IsValid() {
					s.ip = a
				}
			}
		case 0x0b:
			s.name = text(v)
		case 0x0c, 0x15:
			if s.info == "" {
				s.info = "Ubiquiti " + text(v)
			}
		}
		b = b[3+n:]
	}
}
