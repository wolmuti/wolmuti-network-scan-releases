package scan

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// VarBind is one SNMP object and its printable value.
type VarBind struct {
	OID   string `json:"oid"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

const (
	oidSysDescr = "1.3.6.1.2.1.1.1.0"
	oidSysName  = "1.3.6.1.2.1.1.5.0"
)

// SNMPGet reads objects over SNMP v2c.
func SNMPGet(ctx context.Context, host, community string, timeout time.Duration, oids ...string) ([]VarBind, error) {
	return snmpRequest(ctx, host, community, 0xa0, timeout, oids)
}

// SNMPWalk lists the subtree under root, up to limit objects.
func SNMPWalk(ctx context.Context, host, community, root string, limit int) ([]VarBind, error) {
	root = strings.Trim(root, ". ")
	var out []VarBind
	for cur := root; len(out) < limit; {
		v, err := snmpRequest(ctx, host, community, 0xa1, 2*time.Second, []string{cur})
		if err != nil {
			if len(out) > 0 {
				return out, nil
			}
			return nil, err
		}
		if len(v) == 0 || v[0].Type == "end" || v[0].OID == cur || !strings.HasPrefix(v[0].OID, root+".") {
			break
		}
		out = append(out, v[0])
		cur = v[0].OID
	}
	return out, nil
}

func snmpRequest(ctx context.Context, host, community string, pdu byte, timeout time.Duration, oids []string) ([]VarBind, error) {
	id := int(rand.Uint32() >> 2)
	var binds []byte
	for _, o := range oids {
		enc, err := encodeOID(o)
		if err != nil {
			return nil, err
		}
		binds = append(binds, tlv(0x30, append(tlv(0x06, enc), 0x05, 0x00))...)
	}
	body := append(tlv(0x02, berInt(id)), 0x02, 1, 0, 0x02, 1, 0)
	body = append(body, tlv(0x30, binds)...)
	msg := append([]byte{0x02, 1, 1}, tlv(0x04, []byte(community))...)
	msg = tlv(0x30, append(msg, tlv(pdu, body)...))
	for try := 0; try < 2; try++ {
		if b := queryUDP(ctx, net.JoinHostPort(host, "161"), msg, timeout); b != nil {
			return parseSNMP(b, id)
		}
	}
	return nil, errors.New("no SNMP answer")
}

func tlv(tag byte, v []byte) []byte {
	n := len(v)
	switch {
	case n < 128:
		return append([]byte{tag, byte(n)}, v...)
	case n < 256:
		return append([]byte{tag, 0x81, byte(n)}, v...)
	}
	return append([]byte{tag, 0x82, byte(n >> 8), byte(n)}, v...)
}

func berInt(v int) []byte {
	b := []byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
	for len(b) > 1 && b[0] == 0 && b[1]&0x80 == 0 {
		b = b[1:]
	}
	return b
}

func encodeOID(s string) ([]byte, error) {
	parts := strings.Split(strings.Trim(s, ". "), ".")
	n := make([]uint64, len(parts))
	for i, p := range parts {
		v, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid OID %q", s)
		}
		n[i] = v
	}
	if len(n) < 2 || n[0] > 2 || n[1] > 39 {
		return nil, fmt.Errorf("invalid OID %q", s)
	}
	out := []byte{byte(n[0]*40 + n[1])}
	for _, v := range n[2:] {
		enc := []byte{byte(v & 0x7f)}
		for v >>= 7; v > 0; v >>= 7 {
			enc = append([]byte{byte(v&0x7f) | 0x80}, enc...)
		}
		out = append(out, enc...)
	}
	return out, nil
}

func decodeOID(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	s := fmt.Sprintf("%d.%d", b[0]/40, b[0]%40)
	v := uint64(0)
	for _, c := range b[1:] {
		v = v<<7 | uint64(c&0x7f)
		if c&0x80 == 0 {
			s += "." + strconv.FormatUint(v, 10)
			v = 0
		}
	}
	return s
}

var errBER = errors.New("malformed SNMP answer")

func readTLV(b []byte) (tag byte, val, rest []byte, err error) {
	if len(b) < 2 {
		return 0, nil, nil, errBER
	}
	n, h := int(b[1]), 2
	if n >= 0x80 {
		k := n & 0x7f
		if k == 0 || k > 3 || len(b) < 2+k {
			return 0, nil, nil, errBER
		}
		n = 0
		for _, c := range b[2 : 2+k] {
			n = n<<8 | int(c)
		}
		h += k
	}
	if len(b) < h+n {
		return 0, nil, nil, errBER
	}
	return b[0], b[h : h+n], b[h+n:], nil
}

func parseSNMP(b []byte, id int) ([]VarBind, error) {
	_, msg, _, err := readTLV(b)
	if err != nil {
		return nil, err
	}
	var pdu []byte
	for i := 0; i < 3; i++ { // version, community, PDU
		if _, pdu, msg, err = readTLV(msg); err != nil {
			return nil, err
		}
	}
	var f [3][]byte // request id, error status, error index
	for i := range f {
		if _, f[i], pdu, err = readTLV(pdu); err != nil {
			return nil, err
		}
	}
	if berUint(f[0]) != uint64(id) {
		return nil, errBER
	}
	if s := berUint(f[1]); s != 0 {
		return nil, fmt.Errorf("SNMP error %d", s)
	}
	_, list, _, err := readTLV(pdu)
	if err != nil {
		return nil, err
	}
	var out []VarBind
	for len(list) > 0 {
		var vb, oid, val []byte
		var tag byte
		if _, vb, list, err = readTLV(list); err != nil {
			return nil, err
		}
		if _, oid, vb, err = readTLV(vb); err != nil {
			return nil, err
		}
		if tag, val, _, err = readTLV(vb); err != nil {
			return nil, err
		}
		v := VarBind{OID: decodeOID(oid)}
		v.Type, v.Value = snmpValue(tag, val)
		out = append(out, v)
	}
	return out, nil
}

func berUint(b []byte) uint64 {
	v := uint64(0)
	for _, c := range b {
		v = v<<8 | uint64(c)
	}
	return v
}

func snmpValue(tag byte, v []byte) (string, string) {
	switch tag {
	case 0x02:
		n := int64(berUint(v))
		if len(v) > 0 && len(v) < 8 && v[0]&0x80 != 0 {
			n -= 1 << (8 * len(v))
		}
		return "integer", strconv.FormatInt(n, 10)
	case 0x04:
		if printable(v) {
			return "string", strings.TrimSpace(string(v))
		}
		if len(v) == 6 {
			return "hex", FormatMAC(v)
		}
		return "hex", hex.EncodeToString(v)
	case 0x06:
		return "oid", decodeOID(v)
	case 0x40:
		return "ip", net.IP(v).String()
	case 0x41, 0x42, 0x46:
		return "counter", strconv.FormatUint(berUint(v), 10)
	case 0x43:
		return "time", (time.Duration(berUint(v)) * 10 * time.Millisecond).Round(time.Second).String()
	case 0x80, 0x81, 0x82:
		return "end", ""
	}
	return "null", ""
}

func printable(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	for _, c := range b {
		if c < 32 && c != '\n' && c != '\r' && c != '\t' {
			return false
		}
	}
	return true
}
