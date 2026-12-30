package scan

import (
	"encoding/binary"
	"net"
	"net/netip"
	"syscall"
)

type neighbor struct {
	mac     string
	fresh   bool // confirmed reachable right now
	pending bool // the system is still verifying it
	cached  bool // present, but the system cannot tell how recent it is
}

// resolveMAC is only needed on Windows: elsewhere any packet sent to the host
// makes the kernel resolve the address, and neighbors() reads the result.
func resolveMAC(netip.Addr) string { return "" }

// neighbors reads the kernel neighbour table through netlink. Unlike
// /proc/net/arp it exposes the state, so stale entries of hosts that left the
// network are not mistaken for live ones.
func neighbors() map[netip.Addr]neighbor {
	out := map[netip.Addr]neighbor{}
	rib, err := syscall.NetlinkRIB(syscall.RTM_GETNEIGH, syscall.AF_INET)
	if err != nil {
		return out
	}
	msgs, err := syscall.ParseNetlinkMessage(rib)
	if err != nil {
		return out
	}
	const (
		ndmsgLen                                = 12
		ndaDst, ndaLladdr                       = 1, 2
		reachable, stale, delay, probe, permane = 0x02, 0x04, 0x08, 0x10, 0x80
	)
	for _, m := range msgs {
		if m.Header.Type != syscall.RTM_NEWNEIGH || len(m.Data) < ndmsgLen {
			continue
		}
		state := binary.NativeEndian.Uint16(m.Data[8:])
		var ip netip.Addr
		var mac string
		for b := m.Data[ndmsgLen:]; len(b) >= 4; {
			l := int(binary.NativeEndian.Uint16(b))
			if l < 4 || l > len(b) {
				break
			}
			switch v := b[4:l]; binary.NativeEndian.Uint16(b[2:]) {
			case ndaDst:
				ip, _ = netip.AddrFromSlice(v)
			case ndaLladdr:
				mac = FormatMAC(net.HardwareAddr(v))
			}
			b = b[min((l+3)&^3, len(b)):]
		}
		if ip.Is4() && mac != "" && state&(reachable|stale|delay|probe|permane) != 0 {
			out[ip] = neighbor{mac: mac, fresh: state&reachable != 0, pending: state&(delay|probe) != 0}
		}
	}
	return out
}
