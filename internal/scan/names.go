package scan

import (
	"context"
	"encoding/binary"
	"math/rand/v2"
	"net"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func trimName(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), ".") }

func reverseDNS(ctx context.Context, ip netip.Addr) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(ctx, ip.String())
	if err != nil || len(names) == 0 {
		return ""
	}
	return trimName(names[0])
}

func reverseArpa(ip netip.Addr) string {
	b := ip.As4()
	return netip.AddrFrom4([4]byte{b[3], b[2], b[1], b[0]}).String() + ".in-addr.arpa."
}

// queryUDP sends one datagram and returns the first answer.
func queryUDP(ctx context.Context, addr string, req []byte, timeout time.Duration) []byte {
	d := net.Dialer{Timeout: timeout}
	c, err := d.DialContext(ctx, "udp4", addr)
	if err != nil {
		return nil
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(timeout))
	if _, err := c.Write(req); err != nil {
		return nil
	}
	buf := make([]byte, 4096)
	n, err := c.Read(buf)
	if err != nil {
		return nil
	}
	return buf[:n]
}

func dnsQuery(name string, types ...dnsmessage.Type) []byte {
	m := dnsmessage.Message{Header: dnsmessage.Header{ID: uint16(rand.Uint32())}}
	n, err := dnsmessage.NewName(name)
	if err != nil {
		return nil
	}
	for _, t := range types {
		m.Questions = append(m.Questions, dnsmessage.Question{Name: n, Type: t, Class: dnsmessage.ClassINET})
	}
	b, _ := m.Pack()
	return b
}

// directPTR asks the host itself for its name over mDNS (5353) or LLMNR (5355).
func directPTR(ctx context.Context, ip netip.Addr, port string, timeout time.Duration) string {
	b := queryUDP(ctx, net.JoinHostPort(ip.String(), port), dnsQuery(reverseArpa(ip), dnsmessage.TypePTR), timeout)
	var m dnsmessage.Message
	if b == nil || m.Unpack(b) != nil {
		return ""
	}
	for _, r := range m.Answers {
		if p, ok := r.Body.(*dnsmessage.PTRResource); ok {
			return trimName(p.PTR.String())
		}
	}
	return ""
}

type netbiosInfo struct{ Name, Group, MAC string }

// netbiosQuery is a node status request (RFC 1002, 4.2.17) for the name "*".
var netbiosQuery = append(append([]byte{0x55, 0x4e, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 32},
	[]byte("CK"+strings.Repeat("A", 30))...), 0, 0, 0x21, 0, 1)

func netbios(ctx context.Context, ip netip.Addr, timeout time.Duration) *netbiosInfo {
	return parseNetBIOS(queryUDP(ctx, net.JoinHostPort(ip.String(), "137"), netbiosQuery, timeout))
}

func parseNetBIOS(b []byte) *netbiosInfo {
	// 12 header + 34 name + type, class, ttl, length (10) + name count (1)
	if len(b) < 57 || b[2]&0x80 == 0 {
		return nil
	}
	count := int(b[56])
	p := b[57:]
	if len(p) < count*18 {
		return nil
	}
	info := &netbiosInfo{}
	for i := 0; i < count; i++ {
		e := p[i*18:]
		name, suffix := strings.TrimRight(string(e[:15]), " \x00"), e[15]
		group := binary.BigEndian.Uint16(e[16:])&0x8000 != 0
		if suffix != 0 {
			continue
		}
		if group && info.Group == "" {
			info.Group = name
		} else if !group && info.Name == "" {
			info.Name = name
		}
	}
	if rest := p[count*18:]; len(rest) >= 6 {
		info.MAC = FormatMAC(net.HardwareAddr(rest[:6])) // Samba reports zeros
	}
	if info.Name == "" && info.Group == "" {
		return nil
	}
	return info
}
