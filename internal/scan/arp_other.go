//go:build !windows && !linux

package scan

import (
	"net/netip"
	"os/exec"
	"regexp"
	"strings"
)

type neighbor struct {
	mac     string
	fresh   bool // confirmed reachable right now
	pending bool // the system is still verifying it
	cached  bool // present, but the system cannot tell how recent it is
}

func resolveMAC(netip.Addr) string { return "" }

var arpRe = regexp.MustCompile(`\(([\d.]+)\) at ([0-9a-fA-F:]+)`)

// neighbors parses "arp -an". macOS prints MAC bytes without leading zeros.
func neighbors() map[netip.Addr]neighbor {
	out, _ := exec.Command("/usr/sbin/arp", "-an").Output()
	return parseARP(string(out))
}

func parseARP(s string) map[netip.Addr]neighbor {
	res := map[netip.Addr]neighbor{}
	for _, m := range arpRe.FindAllStringSubmatch(s, -1) {
		ip, err := netip.ParseAddr(m[1])
		if err != nil {
			continue
		}
		parts := strings.Split(m[2], ":")
		for i, p := range parts {
			if len(p) == 1 {
				parts[i] = "0" + p
			}
		}
		h, err := ParseMAC(strings.Join(parts, ""))
		if err == nil && h[0]&1 == 0 && FormatMAC(h) != "" { // skip multicast
			res[ip] = neighbor{mac: FormatMAC(h), cached: true}
		}
	}
	return res
}
