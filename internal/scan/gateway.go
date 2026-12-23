package scan

import (
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
)

var (
	routeGetRe  = regexp.MustCompile(`gateway:\s*([\d.]+)`)
	routePrintR = regexp.MustCompile(`(?m)^\s*0\.0\.0\.0\s+0\.0\.0\.0\s+([\d.]+)\s`)
)

// GatewayMAC identifies the router of the current network. Addresses shared by
// redundant routers are the same everywhere, so they do not count.
func GatewayMAC() string {
	g := defaultGateway()
	if !g.IsValid() {
		return ""
	}
	m := neighbors()[g].mac
	if m == "" {
		m = ResolveMAC(g)
	}
	if !IdentifyingMAC(m) {
		return ""
	}
	return m
}

// IdentifyingMAC reports whether a router address is unique to its network.
func IdentifyingMAC(m string) bool {
	return m != "" && !strings.HasPrefix(m, "00:00:5E:00:0") && !strings.HasPrefix(m, "00:00:0C:07:AC") && !strings.HasPrefix(m, "00:00:0C:9F:F") && !strings.HasPrefix(m, "00:07:B4:")
}

// defaultGateway returns the IPv4 default router, or the zero Addr.
func defaultGateway() netip.Addr {
	var s string
	switch runtime.GOOS {
	case "linux":
		b, _ := os.ReadFile("/proc/net/route")
		for _, l := range strings.Split(string(b), "\n") {
			f := strings.Fields(l)
			if len(f) > 7 && f[1] == "00000000" && f[7] == "00000000" && len(f[2]) == 8 {
				var a [4]byte
				for i := range a { // little-endian hexadecimal
					a[3-i] = unhex(f[2][2*i])<<4 | unhex(f[2][2*i+1])
				}
				return netip.AddrFrom4(a)
			}
		}
	case "windows":
		b, _ := hiddenCommand("route", "print", "-4", "0.0.0.0").Output()
		if m := routePrintR.FindSubmatch(b); m != nil {
			s = string(m[1])
		}
	default:
		b, _ := exec.Command("/sbin/route", "-n", "get", "default").Output()
		if m := routeGetRe.FindSubmatch(b); m != nil {
			s = string(m[1])
		}
	}
	a, _ := netip.ParseAddr(s)
	return a
}

func unhex(c byte) byte {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}
