//go:build !windows

package tools

import "testing"

func TestParseHop(t *testing.T) {
	for in, want := range map[string][3]any{
		" 3  10.0.0.1  1.234 ms  1.5 ms  2 ms": {3, "10.0.0.1", 3}, " 4  * * *": {4, "", 0}, " 1:  192.168.1.1   0.512ms ": {1, "192.168.1.1", 1},
	} {
		h := parseHop(in)
		if h == nil || h["hop"] != want[0] || h["ip"] != want[1] || len(h["rtt"].([]float64)) != want[2] {
			t.Errorf("%q: %v", in, h)
		}
	}
	if parseHop("traceroute to 10.0.0.1, 30 hops max") != nil {
		t.Error("header parsed as hop")
	}
}
