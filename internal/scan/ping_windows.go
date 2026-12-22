package scan

import (
	"context"
	"encoding/binary"
	"net/netip"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi        = windows.NewLazySystemDLL("iphlpapi.dll")
	procIcmpCreate  = iphlpapi.NewProc("IcmpCreateFile")
	procIcmpClose   = iphlpapi.NewProc("IcmpCloseHandle")
	procIcmpEcho    = iphlpapi.NewProc("IcmpSendEcho")
	procSendARP     = iphlpapi.NewProc("SendARP")
	procGetIPNetTab = iphlpapi.NewProc("GetIpNetTable")
)

type ipOptions struct {
	TTL, TOS, Flags, OptionsSize uint8
	OptionsData                  uintptr
}

type echoReply struct {
	Address       uint32
	Status        uint32
	RoundTripTime uint32
	DataSize      uint16
	Reserved      uint16
	Data          uintptr
	Options       ipOptions
}

type winPinger struct{}

// NewPinger uses the IP Helper API, which needs no administrator rights.
func NewPinger() Pinger { return winPinger{} }

func (winPinger) Close() {}

func (winPinger) Ping(ctx context.Context, ip netip.Addr, timeout time.Duration) (PingResult, error) {
	return EchoTTL(ip, 128, timeout)
}

// EchoTTL sends one echo request with the given time to live.
func EchoTTL(ip netip.Addr, ttl uint8, timeout time.Duration) (PingResult, error) {
	h, _, err := procIcmpCreate.Call()
	if windows.Handle(h) == windows.InvalidHandle {
		return PingResult{}, err
	}
	defer procIcmpClose.Call(h)
	data := []byte("universal-network-scan-echo-data")
	opt := ipOptions{TTL: ttl}
	buf := make([]uint64, 256) // uint64 keeps the reply structure aligned
	b := ip.As4()
	start := time.Now()
	n, _, _ := procIcmpEcho.Call(h, uintptr(binary.LittleEndian.Uint32(b[:])),
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), uintptr(unsafe.Pointer(&opt)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)*8), uintptr(timeout.Milliseconds()))
	elapsed := time.Since(start)
	if n == 0 {
		return PingResult{}, nil
	}
	r := (*echoReply)(unsafe.Pointer(&buf[0]))
	var a [4]byte
	binary.LittleEndian.PutUint32(a[:], r.Address)
	res := PingResult{From: netip.AddrFrom4(a), RTT: elapsed, TTL: int(r.Options.TTL)}
	const ttlExpired = 11013
	res.OK, res.Expired = r.Status == 0, r.Status == ttlExpired
	return res, nil
}
