// Package scan discovers hosts on IPv4 networks and enriches them with
// MAC addresses, names, open ports and service information.
package scan

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"
)

// MaxTargets is the largest number of addresses accepted in one scan.
const MaxTargets = 65536

// ParseTargets expands a user expression such as
// "192.168.1.1-254, 10.0.0.0/24, 10.1.0.5-10.1.0.20, nas.local".
func ParseTargets(expr string) ([]netip.Addr, error) {
	fields := strings.FieldsFunc(normalizeDashes(expr), func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t' || r == '\r'
	})
	if len(fields) == 0 {
		return nil, fmt.Errorf("empty range")
	}
	seen := map[netip.Addr]bool{}
	var out []netip.Addr
	add := func(from, to uint32) error {
		if to < from {
			return fmt.Errorf("range end precedes start")
		}
		if uint64(to)-uint64(from)+1+uint64(len(out)) > MaxTargets {
			return fmt.Errorf("range too large (max %d addresses)", MaxTargets)
		}
		for v := uint64(from); v <= uint64(to); v++ {
			a := u32ToAddr(uint32(v))
			if !seen[a] {
				seen[a] = true
				out = append(out, a)
			}
		}
		return nil
	}
	for _, f := range fields {
		from, to, err := parseOne(f)
		if err != nil {
			return nil, err
		}
		if err := add(from, to); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Less(out[j]) })
	return out, nil
}

// normalizeDashes removes blanks around "-" so "10.0.0.1 - 10.0.0.9" works.
func normalizeDashes(s string) string {
	s = strings.NewReplacer("–", "-", "—", "-").Replace(s)
	for strings.Contains(s, " -") || strings.Contains(s, "- ") {
		s = strings.ReplaceAll(strings.ReplaceAll(s, " -", "-"), "- ", "-")
	}
	return s
}

func parseOne(f string) (uint32, uint32, error) {
	if strings.Contains(f, "/") {
		p, err := netip.ParsePrefix(f)
		if err != nil || !p.Addr().Is4() {
			return 0, 0, fmt.Errorf("invalid network %q", f)
		}
		base := addrToU32(p.Masked().Addr())
		size := uint64(1) << (32 - p.Bits())
		from, to := base, uint32(uint64(base)+size-1)
		if p.Bits() <= 30 { // skip network and broadcast addresses
			from, to = from+1, to-1
		}
		return from, to, nil
	}
	if a, err := netip.ParseAddr(f); err == nil {
		if !a.Is4() {
			return 0, 0, fmt.Errorf("%q: only IPv4 ranges can be scanned", f)
		}
		return addrToU32(a), addrToU32(a), nil
	}
	if left, right, ok := strings.Cut(f, "-"); ok {
		if a, err := netip.ParseAddr(left); err == nil && a.Is4() {
			if b, err := netip.ParseAddr(right); err == nil && b.Is4() {
				return addrToU32(a), addrToU32(b), nil
			}
			n, err := strconv.Atoi(right)
			if err != nil || n < 0 || n > 255 {
				return 0, 0, fmt.Errorf("invalid range %q", f)
			}
			return addrToU32(a), addrToU32(a)&^0xff | uint32(n), nil
		}
	}
	if strings.Trim(f, "0123456789./-") == "" || !ValidHost(f) {
		return 0, 0, fmt.Errorf("invalid address %q", f)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", f)
	if err != nil || len(ips) == 0 {
		return 0, 0, fmt.Errorf("cannot resolve %q", f)
	}
	v := addrToU32(ips[0].Unmap())
	return v, v, nil
}

// ValidHost reports whether s is an IP address or a plain host name. It is
// the gatekeeper for every value handed to external programs, so it must
// never accept something that could be read as an option or a shell token.
func ValidHost(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	if a, err := netip.ParseAddr(s); err == nil {
		return a.Zone() == ""
	}
	if s[0] == '-' || s[0] == '.' {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.' || r == '_') {
			return false
		}
	}
	return true
}

func addrToU32(a netip.Addr) uint32 { b := a.As4(); return binary.BigEndian.Uint32(b[:]) }

func u32ToAddr(v uint32) netip.Addr {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], v)
	return netip.AddrFrom4(b)
}

// Interface describes a local IPv4 network the user can scan.
type Interface struct {
	Name    string `json:"name"`
	IP      string `json:"ip"`
	MAC     string `json:"mac"`
	Network string `json:"network"`
	Range   string `json:"range"`
	Default bool   `json:"default"`

	index  int
	prefix netip.Prefix
}

// Interfaces lists the active IPv4 interfaces, the default one first.
func Interfaces() []Interface {
	out := []Interface{} // not nil: the page needs a list also when offline
	def := outboundIP()
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil {
				continue
			}
			ones, _ := n.Mask.Size()
			ip, _ := netip.AddrFromSlice(n.IP.To4())
			if ip.IsLinkLocalUnicast() || ones == 32 {
				continue
			}
			p := netip.PrefixFrom(ip, ones)
			r := p
			if ones < 22 { // very large networks: propose only the nearby /24
				r = netip.PrefixFrom(ip, 24)
			}
			out = append(out, Interface{
				Name: i.Name, IP: ip.String(), MAC: FormatMAC(i.HardwareAddr),
				Network: p.Masked().String(), Range: RangeOf(r), Default: ip.String() == def,
				index: i.Index, prefix: p.Masked(),
			})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Default && !out[b].Default })
	return out
}

// RangeOf renders the usable addresses of p in the compact form of the UI.
func RangeOf(p netip.Prefix) string {
	from, to, err := parseOne(p.Masked().String())
	if err != nil {
		return p.String()
	}
	a, b := u32ToAddr(from), u32ToAddr(to)
	if from&^0xff == to&^0xff {
		return fmt.Sprintf("%s-%d", a, to&0xff)
	}
	return fmt.Sprintf("%s-%s", a, b)
}

// outboundIP asks the routing table which local address reaches the Internet.
// Connecting a UDP socket sends no packet.
func outboundIP() string {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return ""
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

// CheckTargets validates a range without looking up the names in it, which may
// exist only on another network.
func CheckTargets(expr string) error {
	var numeric []string
	for _, f := range strings.FieldsFunc(normalizeDashes(expr), func(r rune) bool { return strings.ContainsRune(",; \n\t\r", r) }) {
		if strings.Trim(f, "0123456789./-") == "" || !ValidHost(f) {
			numeric = append(numeric, f)
		}
	}
	if len(numeric) == 0 {
		return nil
	}
	_, err := ParseTargets(strings.Join(numeric, ","))
	return err
}
