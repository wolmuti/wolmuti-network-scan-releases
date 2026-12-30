package scan

import (
	"encoding/binary"
	"net"
	"net/netip"
	"unsafe"
)

type neighbor struct {
	mac     string
	fresh   bool // confirmed reachable right now
	pending bool // the system is still verifying it
	cached  bool // present, but the system cannot tell how recent it is
}

// resolveMAC asks Windows to send an ARP request for ip.
func resolveMAC(ip netip.Addr) string {
	b := ip.As4()
	var mac [8]byte
	n := uint32(6)
	r, _, _ := procSendARP.Call(uintptr(binary.LittleEndian.Uint32(b[:])), 0,
		uintptr(unsafe.Pointer(&mac[0])), uintptr(unsafe.Pointer(&n)))
	if r != 0 || n != 6 {
		return ""
	}
	return FormatMAC(net.HardwareAddr(mac[:6]))
}

type ipNetRow struct {
	Index, PhysLen uint32
	Phys           [8]byte
	Addr, Type     uint32
}

// neighbors reads the ARP cache. SendARP already verified live hosts, so
// cached entries are only used to fill in missing addresses.
func neighbors() map[netip.Addr]neighbor {
	out := map[netip.Addr]neighbor{}
	size := uint32(0)
	procGetIPNetTab.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if size == 0 {
		return out
	}
	size += 4096
	buf := make([]uint32, size/4+1)
	if r, _, _ := procGetIPNetTab.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0); r != 0 {
		return out
	}
	const row = unsafe.Sizeof(ipNetRow{}) / 4
	for i := uintptr(0); i < uintptr(buf[0]) && 1+(i+1)*row <= uintptr(len(buf)); i++ {
		e := (*ipNetRow)(unsafe.Pointer(&buf[1+i*row]))
		if e.PhysLen != 6 || e.Type == 2 { // 2 = invalid
			continue
		}
		var a [4]byte
		binary.LittleEndian.PutUint32(a[:], e.Addr)
		if m := FormatMAC(net.HardwareAddr(e.Phys[:6])); m != "" {
			out[netip.AddrFrom4(a)] = neighbor{mac: m}
		}
	}
	return out
}
