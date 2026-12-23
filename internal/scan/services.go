package scan

import (
	"context"
	"crypto/tls"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// PortNames maps well-known TCP ports to service labels.
var PortNames = map[int]string{
	20: "FTP data", 21: "FTP", 22: "SSH", 23: "Telnet", 25: "SMTP", 53: "DNS", 80: "HTTP", 81: "HTTP", 88: "Kerberos",
	110: "POP3", 111: "RPC", 135: "MS-RPC", 139: "NetBIOS", 143: "IMAP", 389: "LDAP", 443: "HTTPS", 445: "SMB",
	465: "SMTPS", 502: "Modbus", 515: "LPD", 548: "AFP", 554: "RTSP", 587: "SMTP", 631: "IPP", 636: "LDAPS",
	853: "DNS TLS", 873: "rsync", 902: "VMware", 993: "IMAPS", 995: "POP3S", 1080: "SOCKS", 1433: "MSSQL", 1521: "Oracle",
	1723: "PPTP", 1883: "MQTT", 2049: "NFS", 2375: "Docker", 3000: "HTTP", 3128: "Proxy", 3306: "MySQL", 3389: "RDP",
	5000: "HTTP", 5001: "HTTPS", 5060: "SIP", 5432: "PostgreSQL", 5555: "ADB", 5900: "VNC", 5901: "VNC", 5985: "WinRM",
	6379: "Redis", 7680: "WUDO", 8000: "HTTP", 8006: "Proxmox", 8008: "HTTP", 8009: "Cast", 8080: "HTTP", 8081: "HTTP",
	8123: "Home Assistant", 8291: "Winbox", 8443: "HTTPS", 8554: "RTSP", 8883: "MQTTS", 8888: "HTTP", 9000: "HTTP",
	9090: "HTTP", 9100: "RAW print", 9200: "Elasticsearch", 10000: "Webmin", 27017: "MongoDB", 32400: "Plex", 62078: "iOS sync",
}

// DefaultPorts is probed on every live host.
var DefaultPorts = []int{21, 22, 23, 25, 53, 80, 135, 139, 443, 445, 515, 548, 554, 631, 1883, 3306, 3389,
	5000, 5001, 5060, 5432, 5900, 5985, 8000, 8006, 8008, 8080, 8123, 8443, 9100, 62078}

// Port is an open TCP port and what it says about itself.
type Port struct {
	Port    int    `json:"port"`
	Service string `json:"service"`
	Banner  string `json:"banner,omitempty"`
	URL     string `json:"url,omitempty"`

	icons []string
}

// ParsePorts expands "22,80,8000-8100".
func ParsePorts(s string) ([]int, error) {
	var out []int
	seen := map[int]bool{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		a, b, isRange := strings.Cut(f, "-")
		from, err := strconv.Atoi(a)
		to := from
		if err == nil && isRange {
			to, err = strconv.Atoi(b)
		}
		if err != nil || from < 1 || to > 65535 || to < from {
			return nil, errors.New("invalid port range " + strconv.Quote(f))
		}
		for p := from; p <= to; p++ {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out, nil
}

// DialPort reports whether a TCP port is open, and whether the host answered
// at all: a refused connection still proves that the host is alive.
func DialPort(ctx context.Context, host string, port int, timeout time.Duration) (open, alive bool) {
	d := net.Dialer{Timeout: timeout}
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err == nil {
		c.Close()
		return true, true
	}
	return false, isRefused(err)
}

func isRefused(err error) bool {
	const wsaECONNREFUSED = syscall.Errno(10061)
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, wsaECONNREFUSED)
}

// probeClient fetches front pages. Certificates are not verified because LAN
// devices use self-signed ones and nothing confidential is sent.
var probeClient = &http.Client{
	Timeout: 4 * time.Second,
	Transport: &http.Transport{
		Proxy: nil, DisableKeepAlives: true, ResponseHeaderTimeout: 3 * time.Second,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS10},
	},
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.Hostname() != via[0].URL.Hostname() {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// Identify connects to an open port and reads its banner or page title.
func Identify(ctx context.Context, ip netip.Addr, port int) Port {
	p := Port{Port: port, Service: PortNames[port]}
	switch p.Service {
	case "HTTP", "HTTPS", "Proxmox", "Home Assistant", "IPP", "Webmin", "Plex", "":
		schemes := []string{"http", "https"}
		if p.Service == "HTTPS" || p.Service == "Proxmox" || p.Service == "Webmin" {
			schemes = []string{"https", "http"}
		}
		for _, s := range schemes {
			u := s + "://" + net.JoinHostPort(ip.String(), strconv.Itoa(port)) + "/"
			if port == 80 && s == "http" || port == 443 && s == "https" {
				u = s + "://" + ip.String() + "/"
			}
			if b, icons, ok := httpBanner(ctx, u); ok {
				p.Banner, p.URL, p.icons = b, u, icons
				if p.Service == "" {
					p.Service = strings.ToUpper(s)
				}
				return p
			}
		}
	case "SSH", "FTP", "SMTP", "POP3", "IMAP":
		p.Banner = readBanner(ctx, ip, port)
	case "VNC":
		p.Banner = readBanner(ctx, ip, port)
	}
	return p
}

// httpBanner returns the title and server of a page and the links of its icon.
func httpBanner(ctx context.Context, u string) (string, []string, bool) {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return "", nil, false
	}
	req.Header.Set("User-Agent", "UniversalNetworkScan")
	res, err := probeClient.Do(req)
	if err != nil {
		return "", nil, false
	}
	defer res.Body.Close()
	// Go answers "400 ... HTTPS server" pages too: a TLS port spoken to in clear.
	if res.StatusCode == 400 && req.URL.Scheme == "http" {
		return "", nil, false
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	parts := []string{}
	if m := titleRe.FindSubmatch(body); m != nil {
		if t := clean(html.UnescapeString(string(m[1])), 80); t != "" {
			parts = append(parts, t)
		}
	}
	if s := clean(res.Header.Get("Server"), 60); s != "" {
		parts = append(parts, s)
	}
	return strings.Join(parts, " · "), iconLinks(res.Request.URL, body), true
}

func readBanner(ctx context.Context, ip netip.Addr, port int) string {
	d := net.Dialer{Timeout: 2 * time.Second}
	c, err := d.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err != nil {
		return ""
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	b := make([]byte, 256)
	n, _ := c.Read(b)
	line, _, _ := strings.Cut(string(b[:n]), "\n")
	return clean(line, 100)
}

// clean strips control characters from text received from the network.
func clean(s string, limit int) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, ""))), " ")
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit]) + "…"
	}
	return s
}

// Clean makes text received from the network safe to show, up to limit.
func Clean(s string, limit int) string { return clean(s, limit) }

// ResolveMAC asks the local network who has ip.
func ResolveMAC(ip netip.Addr) string {
	if m := resolveMAC(ip); m != "" {
		return m
	}
	// Any packet makes the system look for the address.
	if c, err := net.Dial("udp4", netip.AddrPortFrom(ip, 9).String()); err == nil {
		c.Write([]byte{0})
		c.Close()
	}
	time.Sleep(700 * time.Millisecond)
	return neighbors()[ip].mac
}
