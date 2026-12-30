package tools

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hirochachacha/go-smb2"

	"unscan/internal/scan"
)

// Emit streams a result line to the window.
type Emit func(any)

// Resolve turns a host into an IPv4 address.
func Resolve(ctx context.Context, host string) (netip.Addr, error) {
	if a, err := netip.ParseAddr(host); err == nil {
		if !a.Is4() {
			return a, errors.New("only IPv4 is supported here")
		}
		return a, nil
	}
	l, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
	if err != nil {
		return netip.Addr{}, err
	}
	return l[0].Unmap(), nil
}

// Ping sends count requests, one per second; 0 continues until cancelled.
func Ping(ctx context.Context, host string, count int, emit Emit) error {
	ip, err := Resolve(ctx, host)
	if err != nil {
		return err
	}
	p := scan.NewPinger()
	defer p.Close()
	for i := 1; count == 0 || i <= count; i++ {
		r, err := p.Ping(ctx, ip, 2*time.Second)
		if ctx.Err() != nil {
			return nil
		}
		m := map[string]any{"seq": i, "ip": ip.String(), "ok": r.OK}
		if err != nil {
			m["error"] = err.Error()
		} else if r.OK {
			m["rtt"], m["ttl"] = float64(r.RTT.Microseconds())/1000, r.TTL
		}
		emit(m)
		if i == count {
			break
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(max(0, time.Second-r.RTT)):
		}
	}
	return nil
}

// Monitor checks a list of hosts every interval until cancelled. A host that
// blocks ICMP counts as up when a common TCP port answers.
func Monitor(ctx context.Context, hosts []string, interval time.Duration, emit Emit) error {
	p := scan.NewPinger()
	defer p.Close()
	for {
		var wg sync.WaitGroup
		var mu sync.Mutex
		for _, h := range hosts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				m := map[string]any{"host": h, "ok": false}
				if ip, err := Resolve(ctx, h); err == nil {
					for try := 0; try < 2 && m["ok"] == false; try++ {
						if r, err := p.Ping(ctx, ip, time.Second); err == nil && r.OK {
							m["ok"], m["rtt"] = true, float64(r.RTT.Microseconds())/1000
						}
					}
					for _, port := range []int{443, 80, 445, 22} {
						if m["ok"] == true {
							break
						}
						if _, alive := scan.DialPort(ctx, ip.String(), port, 500*time.Millisecond); alive {
							m["ok"] = true
						}
					}
				}
				if ctx.Err() == nil {
					mu.Lock()
					emit(m)
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(interval):
		}
	}
}

// PortScan probes TCP ports and emits the open ones as they are found.
func PortScan(ctx context.Context, host string, ports []int, emit Emit) error {
	ip, err := Resolve(ctx, host)
	if err != nil {
		return err
	}
	sem := make(chan struct{}, 256)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done, open := 0, 0
	for _, p := range ports {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return nil
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, _ := scan.DialPort(ctx, ip.String(), p, time.Second)
			<-sem
			var id scan.Port
			if ok {
				id = scan.Identify(ctx, ip, p)
			}
			mu.Lock()
			defer mu.Unlock()
			done++
			if ok {
				open++
				emit(map[string]any{"port": id})
			}
			if done%200 == 0 || done == len(ports) {
				emit(map[string]any{"done": done, "total": len(ports), "open": open})
			}
		}()
	}
	wg.Wait()
	return nil
}

// WakeOptions describes a Wake-on-LAN request.
type WakeOptions struct {
	MAC       string `json:"mac"`
	Broadcast string `json:"broadcast"` // optional explicit destination
	Port      int    `json:"port"`
	Password  string `json:"password"` // optional SecureOn password
}

// MagicPacket builds the Wake-on-LAN payload.
func MagicPacket(mac, password string) ([]byte, error) {
	h, err := scan.ParseMAC(mac)
	if err != nil {
		return nil, err
	}
	b := []byte{255, 255, 255, 255, 255, 255}
	for i := 0; i < 16; i++ {
		b = append(b, h...)
	}
	if password != "" {
		p, err := scan.ParseMAC(password)
		if err != nil {
			return nil, errors.New("SecureOn password must be 6 hexadecimal bytes")
		}
		b = append(b, p...)
	}
	return b, nil
}

// Wake sends the magic packet from every interface and returns the
// destinations used.
func Wake(o WakeOptions) ([]string, error) {
	pkt, err := MagicPacket(o.MAC, o.Password)
	if err != nil {
		return nil, err
	}
	if o.Port == 0 {
		o.Port = 9
	}
	if o.Port < 1 || o.Port > 65535 {
		return nil, errors.New("invalid port")
	}
	type dest struct{ from, to string }
	var ds []dest
	if o.Broadcast != "" {
		if _, err := netip.ParseAddr(o.Broadcast); err != nil {
			return nil, err
		}
		ds = append(ds, dest{"", o.Broadcast})
	} else {
		for _, i := range scan.Interfaces() {
			ds = append(ds, dest{i.IP, "255.255.255.255"})
			if p, err := netip.ParsePrefix(i.Network); err == nil {
				ds = append(ds, dest{i.IP, broadcastOf(p).String()})
			}
		}
	}
	var sent []string
	for _, d := range ds {
		c, e := net.ListenPacket("udp4", d.from+":0")
		if e != nil {
			err = e
			continue
		}
		to := net.UDPAddrFromAddrPort(netip.AddrPortFrom(netip.MustParseAddr(d.to), uint16(o.Port)))
		for i := 0; i < 3; i++ {
			if _, e = c.WriteTo(pkt, to); e != nil {
				err = e
				break
			}
		}
		c.Close()
		if e == nil {
			sent = append(sent, to.String())
		}
	}
	if len(sent) == 0 {
		if err == nil {
			err = errors.New("no active network interface")
		}
		return nil, err
	}
	return sent, nil
}

func broadcastOf(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().As4()
	for i := p.Bits(); i < 32; i++ {
		b[i/8] |= 1 << (7 - i%8)
	}
	return netip.AddrFrom4(b)
}

// Subnet summarises a network such as 192.168.1.20/26.
func Subnet(s string) (map[string]any, error) {
	addr, mask, ok := strings.Cut(strings.TrimSpace(s), "/")
	if !ok {
		addr, mask, ok = strings.Cut(strings.TrimSpace(s), " ")
	}
	if !ok {
		mask = "24"
	}
	mask = strings.TrimSpace(mask)
	ip, err := netip.ParseAddr(addr)
	if err != nil || !ip.Is4() {
		return nil, errors.New("invalid IPv4 address")
	}
	bits, err := strconv.Atoi(mask)
	if err != nil { // dotted mask
		m := net.ParseIP(mask).To4()
		if m == nil {
			return nil, errors.New("invalid mask")
		}
		var size int
		if bits, size = net.IPMask(m).Size(); size == 0 {
			return nil, errors.New("invalid mask")
		}
	}
	if bits < 0 || bits > 32 {
		return nil, errors.New("invalid mask")
	}
	p := netip.PrefixFrom(ip, bits)
	n, b := p.Masked().Addr(), broadcastOf(p)
	total := uint64(1) << (32 - bits)
	first, last, usable := n, b, total
	if bits <= 30 {
		first, last, usable = n.Next(), b.Prev(), total-2
	}
	m := net.CIDRMask(bits, 32)
	w := net.IP{^m[0], ^m[1], ^m[2], ^m[3]}
	return map[string]any{"network": p.Masked().String(), "mask": net.IP(m).String(), "wildcard": w.String(), "broadcast": b.String(),
		"first": first.String(), "last": last.String(), "total": total, "usable": usable, "private": ip.IsPrivate()}, nil
}

// Record is one DNS answer.
type Record struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

// DNSLookup queries the system resolver, or server when it is not empty.
func DNSLookup(ctx context.Context, name, kind, server string) ([]Record, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	r := net.DefaultResolver
	if server != "" {
		r = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 3 * time.Second}
			return d.DialContext(ctx, network, net.JoinHostPort(server, "53"))
		}}
	}
	out := []Record{}
	add := func(t, v string) { out = append(out, Record{t, v}) }
	var firstErr error
	want := func(k string) bool { return kind == k || kind == "ALL" }
	note := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if _, err := netip.ParseAddr(name); err == nil {
		l, err := r.LookupAddr(ctx, name)
		for _, v := range l {
			add("PTR", v)
		}
		if len(out) > 0 {
			err = nil
		}
		return out, err
	}
	for _, f := range [][2]string{{"A", "ip4"}, {"AAAA", "ip6"}} {
		if want(f[0]) {
			l, err := r.LookupNetIP(ctx, f[1], name)
			note(err)
			for _, v := range l {
				add(f[0], v.Unmap().String())
			}
		}
	}
	if want("CNAME") {
		v, err := r.LookupCNAME(ctx, name)
		note(err)
		if err == nil && !strings.EqualFold(strings.TrimSuffix(v, "."), strings.TrimSuffix(name, ".")) {
			add("CNAME", v)
		}
	}
	if want("MX") {
		l, err := r.LookupMX(ctx, name)
		note(err)
		for _, v := range l {
			add("MX", fmt.Sprintf("%d %s", v.Pref, v.Host))
		}
	}
	if want("NS") {
		l, err := r.LookupNS(ctx, name)
		note(err)
		for _, v := range l {
			add("NS", v.Host)
		}
	}
	if want("TXT") {
		l, err := r.LookupTXT(ctx, name)
		note(err)
		for _, v := range l {
			add("TXT", v)
		}
	}
	if len(out) > 0 {
		firstErr = nil
	}
	return out, firstErr
}

// Cert describes the certificate of a TLS service.
type Cert struct {
	Subject     string    `json:"subject"`
	Issuer      string    `json:"issuer"`
	Names       []string  `json:"names"`
	NotBefore   time.Time `json:"notBefore"`
	NotAfter    time.Time `json:"notAfter"`
	Days        int       `json:"days"`
	Version     string    `json:"version"`
	Cipher      string    `json:"cipher"`
	Fingerprint string    `json:"fingerprint"`
	Trusted     bool      `json:"trusted"`
	Problem     string    `json:"problem,omitempty"`
}

// TLSCheck reads and verifies the certificate of host:port. It connects even
// when verification fails, in order to report why.
func TLSCheck(ctx context.Context, host string, port int) (*Cert, error) {
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 6 * time.Second}, Config: &tls.Config{InsecureSkipVerify: true, ServerName: host, MinVersion: tls.VersionTLS10}}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	st := conn.(*tls.Conn).ConnectionState()
	c := st.PeerCertificates[0]
	pool := x509.NewCertPool()
	for _, i := range st.PeerCertificates[1:] {
		pool.AddCert(i)
	}
	sum := sha256.Sum256(c.Raw)
	out := &Cert{Subject: c.Subject.String(), Issuer: c.Issuer.String(), Names: append([]string{}, c.DNSNames...), NotBefore: c.NotBefore, NotAfter: c.NotAfter,
		Days: int(time.Until(c.NotAfter).Hours() / 24), Version: tls.VersionName(st.Version), Cipher: tls.CipherSuiteName(st.CipherSuite), Fingerprint: hex.EncodeToString(sum[:]), Trusted: true}
	for _, ip := range c.IPAddresses {
		out.Names = append(out.Names, ip.String())
	}
	if _, err := c.Verify(x509.VerifyOptions{DNSName: host, Intermediates: pool}); err != nil {
		out.Trusted, out.Problem = false, err.Error()
	}
	return out, nil
}

// Shares lists the SMB shares of a host.
func Shares(ctx context.Context, host, user, password, domain string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	d := net.Dialer{Timeout: 5 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, "445"))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(12 * time.Second))
	if user == "" {
		user = "guest"
	}
	s, err := (&smb2.Dialer{Initiator: &smb2.NTLMInitiator{User: user, Password: password, Domain: domain}}).DialContext(ctx, conn)
	if err != nil {
		return nil, err
	}
	defer s.Logoff()
	l, err := s.WithContext(ctx).ListSharenames()
	sort.Strings(l)
	return l, err
}
