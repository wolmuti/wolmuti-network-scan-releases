//go:build !windows

package scan

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"net"
	"net/netip"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"sync"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

type socketPinger struct {
	conn  *icmp.PacketConn
	raw   bool
	nonce [8]byte
	mu    sync.Mutex
	seq   uint32
	wait  map[uint32]chan PingResult
}

// NewPinger prefers an unprivileged ICMP socket, then a raw one, and finally
// falls back to the system ping command.
func NewPinger() Pinger {
	for _, network := range []string{"udp4", "ip4:icmp"} {
		c, err := icmp.ListenPacket(network, "0.0.0.0")
		if err != nil {
			continue
		}
		p := &socketPinger{conn: c, raw: network != "udp4", wait: map[uint32]chan PingResult{}}
		rand.Read(p.nonce[:])
		if pc := c.IPv4PacketConn(); pc != nil {
			pc.SetControlMessage(ipv4.FlagTTL, true)
		}
		go p.loop()
		return p
	}
	return commandPinger{}
}

func (p *socketPinger) Close() { p.conn.Close() }

func (p *socketPinger) Ping(ctx context.Context, ip netip.Addr, timeout time.Duration) (PingResult, error) {
	p.mu.Lock()
	p.seq++
	seq := p.seq
	ch := make(chan PingResult, 1)
	p.wait[seq] = ch
	p.mu.Unlock()
	defer func() { p.mu.Lock(); delete(p.wait, seq); p.mu.Unlock() }()

	// nonce identifies our packets, the full sequence number and target follow
	// because the ICMP sequence field is only 16 bits wide.
	data := make([]byte, 32)
	copy(data, p.nonce[:])
	binary.BigEndian.PutUint32(data[8:], seq)
	b, err := (&icmp.Message{Type: ipv4.ICMPTypeEcho, Body: &icmp.Echo{
		ID: int(binary.BigEndian.Uint16(p.nonce[:2])), Seq: int(seq & 0xffff), Data: data}}).Marshal(nil)
	if err != nil {
		return PingResult{}, err
	}
	var dst net.Addr = &net.UDPAddr{IP: ip.AsSlice()}
	if p.raw {
		dst = &net.IPAddr{IP: ip.AsSlice()}
	}
	start := time.Now()
	if _, err := p.conn.WriteTo(b, dst); err != nil {
		return PingResult{}, err
	}
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case r := <-ch:
			if r.From != ip {
				continue
			}
			r.RTT = time.Since(start)
			return r, nil
		case <-t.C:
			return PingResult{}, nil
		case <-ctx.Done():
			return PingResult{}, ctx.Err()
		}
	}
}

func (p *socketPinger) loop() {
	buf := make([]byte, 1500)
	pc := p.conn.IPv4PacketConn()
	for {
		n, cm, src, err := pc.ReadFrom(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return
		}
		b := buf[:n]
		// macOS hands over the IP header on unprivileged sockets.
		if runtime.GOOS == "darwin" && len(b) > 20 && b[0]>>4 == 4 {
			b = b[int(b[0]&0xf)*4:]
		}
		m, err := icmp.ParseMessage(1, b)
		if err != nil || m.Type != ipv4.ICMPTypeEchoReply {
			continue
		}
		e, ok := m.Body.(*icmp.Echo)
		if !ok || len(e.Data) < 12 || string(e.Data[:8]) != string(p.nonce[:]) {
			continue
		}
		var from netip.Addr
		switch a := src.(type) {
		case *net.UDPAddr:
			from, _ = netip.AddrFromSlice(a.IP.To4())
		case *net.IPAddr:
			from, _ = netip.AddrFromSlice(a.IP.To4())
		}
		r := PingResult{OK: true, From: from}
		if cm != nil {
			r.TTL = cm.TTL
		}
		p.mu.Lock()
		ch := p.wait[binary.BigEndian.Uint32(e.Data[8:])]
		p.mu.Unlock()
		if ch != nil {
			select {
			case ch <- r:
			default:
			}
		}
	}
}

// commandPinger runs the system ping, which is setuid or has the capability.
type commandPinger struct{}

var pingRe = regexp.MustCompile(`ttl=(\d+).*?time[=<]([\d.]+)`)

func (commandPinger) Close() {}

func (commandPinger) Ping(ctx context.Context, ip netip.Addr, timeout time.Duration) (PingResult, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout+500*time.Millisecond)
	defer cancel()
	wait := strconv.Itoa(max(1, int(timeout.Seconds()+0.5)))
	if runtime.GOOS == "darwin" {
		wait = strconv.Itoa(int(timeout.Milliseconds()))
	}
	out, err := exec.CommandContext(ctx, "ping", "-n", "-c", "1", "-W", wait, ip.String()).Output()
	m := pingRe.FindSubmatch(out)
	if m == nil {
		if _, exited := err.(*exec.ExitError); err != nil && !exited {
			return PingResult{}, err
		}
		return PingResult{}, nil
	}
	ttl, _ := strconv.Atoi(string(m[1]))
	ms, _ := strconv.ParseFloat(string(m[2]), 64)
	return PingResult{OK: true, TTL: ttl, RTT: time.Duration(ms * float64(time.Millisecond)), From: ip}, nil
}
