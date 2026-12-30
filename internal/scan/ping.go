package scan

import (
	"context"
	"net/netip"
	"time"
)

// PingResult is the outcome of one echo request.
type PingResult struct {
	OK      bool
	RTT     time.Duration
	TTL     int
	From    netip.Addr // the replying node; differs from the target on TTL expiry
	Expired bool       // TTL expired in transit
}

// Pinger sends ICMP echo requests without administrator rights where the
// operating system permits it.
type Pinger interface {
	Ping(ctx context.Context, ip netip.Addr, timeout time.Duration) (PingResult, error)
	Close()
}
