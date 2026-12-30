package listen

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/net/ipv4"

	"unscan/internal/scan"
)

// Ports where devices speak to everybody. Listening there needs no special
// rights, and a multicast answer arrives also from a device whose address
// belongs to another network.
var channels = []struct {
	port   int
	groups []string
	ask    [][]byte
	to     string
}{
	{5353, []string{"224.0.0.251"}, scan.MDNSQuestions(), "224.0.0.251"},
	{1900, []string{"239.255.255.250"}, nil, ""},
	{3702, []string{"239.255.255.250"}, nil, ""},
	{5355, []string{"224.0.0.252"}, nil, ""},
	{5678, nil, [][]byte{{0, 0, 0, 0}}, "255.255.255.255"},
	{10001, []string{"233.89.188.1"}, [][]byte{{1, 0, 0, 0}, {2, 8, 0, 0}}, "255.255.255.255"},
	{6666, nil, nil, ""},
	{6667, nil, nil, ""},
}

func passive(ctx context.Context, ifi *net.Interface, add func(sighting)) {
	var wg sync.WaitGroup
	defer wg.Wait()
	lc := net.ListenConfig{Control: shareAddress}
	for _, ch := range channels {
		c, err := lc.ListenPacket(ctx, "udp4", (&net.UDPAddr{Port: ch.port}).String())
		if err != nil {
			continue // in use by a program that does not share it
		}
		pc := ipv4.NewPacketConn(c)
		for _, g := range ch.groups {
			pc.JoinGroup(ifi, &net.UDPAddr{IP: net.ParseIP(g)})
		}
		pc.SetMulticastInterface(ifi)
		pc.SetMulticastTTL(255)
		pc.SetControlMessage(ipv4.FlagInterface, true)
		stop := context.AfterFunc(ctx, func() { c.Close() })
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer stop()
			defer c.Close()
			buf := make([]byte, maxFrame)
			for {
				n, cm, from, err := pc.ReadFrom(buf)
				if err != nil {
					return
				}
				if cm != nil && cm.IfIndex != 0 && cm.IfIndex != ifi.Index {
					continue
				}
				a, ok := netip.AddrFromSlice(from.(*net.UDPAddr).IP.To4())
				if !ok || !usable(a.AsSlice()).IsValid() {
					continue
				}
				s := sighting{ip: a}
				s.datagram(ch.port, buf[:n])
				add(s)
			}
		}()
		if ch.to == "" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			dst := &net.UDPAddr{IP: net.ParseIP(ch.to), Port: ch.port}
			for {
				for _, q := range ch.ask {
					pc.WriteTo(q, nil, dst)
					time.Sleep(10 * time.Millisecond)
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(20 * time.Second):
				}
			}
		}()
	}
}
