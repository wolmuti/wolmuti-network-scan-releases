package scan

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"sync"
)

//go:embed oui.tsv.gz
var ouiData []byte

var ouiTable = sync.OnceValue(func() map[string]string {
	m := make(map[string]string, 60000)
	z, err := gzip.NewReader(bytes.NewReader(ouiData))
	if err != nil {
		return m
	}
	sc := bufio.NewScanner(z)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "\t"); ok {
			m[k] = v
		}
	}
	return m
})

// Vendor returns the manufacturer registered for a MAC address. IEEE assigns
// 36, 28 and 24 bit blocks, so the longest match wins.
func Vendor(mac string) string {
	h, err := ParseMAC(mac)
	if err != nil {
		return ""
	}
	s := strings.ToUpper(hex.EncodeToString(h))
	t := ouiTable()
	for _, n := range []int{9, 7, 6} {
		if v := t[s[:n]]; v != "" {
			return v
		}
	}
	return ""
}

// RandomMAC reports a locally administered address: phones and virtual
// machines use them, and they carry no vendor information.
func RandomMAC(mac string) bool {
	h, err := ParseMAC(mac)
	return err == nil && h[0]&2 != 0
}

// ParseMAC accepts colon, dash, dot and bare notations.
func ParseMAC(s string) (net.HardwareAddr, error) {
	c := strings.NewReplacer(":", "", "-", "", ".", "", " ", "").Replace(s)
	b, err := hex.DecodeString(c)
	if err != nil || len(b) != 6 {
		return nil, fmt.Errorf("invalid MAC address %q", s)
	}
	return b, nil
}

// FormatMAC renders AA:BB:CC:DD:EE:FF, or "" for missing addresses.
func FormatMAC(h net.HardwareAddr) string {
	if len(h) != 6 || bytes.Equal(h, make([]byte, 6)) {
		return ""
	}
	return strings.ToUpper(h.String())
}
