package tools

import (
	"context"
	"time"

	"unscan/internal/scan"
)

// Trace lists the routers on the way to host.
func Trace(ctx context.Context, host string, emit Emit) error {
	ip, err := Resolve(ctx, host)
	if err != nil {
		return err
	}
	for hop := 1; hop <= 30 && ctx.Err() == nil; hop++ {
		m := map[string]any{"hop": hop, "ip": "", "rtt": []float64{}}
		rtts, reached := []float64{}, false
		for i := 0; i < 3; i++ {
			r, err := scan.EchoTTL(ip, uint8(hop), 1500*time.Millisecond)
			if err != nil {
				return err
			}
			if r.OK || r.Expired {
				m["ip"] = r.From.String()
				rtts = append(rtts, float64(r.RTT.Microseconds())/1000)
				reached = reached || r.OK
			}
		}
		m["rtt"] = rtts
		emit(m)
		if reached {
			return nil
		}
	}
	return nil
}
