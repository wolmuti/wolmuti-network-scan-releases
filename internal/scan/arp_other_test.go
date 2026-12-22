//go:build !windows && !linux

package scan

import (
	"net/netip"
	"testing"
)

func TestParseARP(t *testing.T) {
	m := parseARP("? (192.168.1.1) at 0:11:32:a:b:c on en0 ifscope [ethernet]\n? (192.168.1.9) at (incomplete) on en0\n? (224.0.0.251) at 1:0:5e:0:0:fb on en0\n")
	if len(m) != 1 || m[netip.MustParseAddr("192.168.1.1")].mac != "00:11:32:0A:0B:0C" {
		t.Fatalf("%+v", m)
	}
}
