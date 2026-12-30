package tools

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func TestMagicPacket(t *testing.T) {
	b, err := MagicPacket("b4-2e-99-12-34-20", "")
	mac := []byte{0xb4, 0x2e, 0x99, 0x12, 0x34, 0x20}
	if err != nil || len(b) != 102 || !bytes.Equal(b[:6], bytes.Repeat([]byte{255}, 6)) || !bytes.Equal(b[6:], bytes.Repeat(mac, 16)) {
		t.Fatalf("%x %v", b, err)
	}
	if b, _ := MagicPacket("b4:2e:99:12:34:20", "01:02:03:04:05:06"); len(b) != 108 {
		t.Error("SecureOn password missing")
	}
	if _, err := MagicPacket("nope", ""); err == nil {
		t.Error("invalid MAC accepted")
	}
}

func TestSubnet(t *testing.T) {
	for in, want := range map[string]string{"192.168.1.20/26": "192.168.1.63", "10.0.0.1/255.255.0.0": "10.0.255.255", "10.0.0.1 255.255.255.0": "10.0.0.255", "172.16.5.4": "172.16.5.255", "1.2.3.4/32": "1.2.3.4", "0.0.0.0/0": "255.255.255.255"} {
		m, err := Subnet(in)
		if err != nil || m["broadcast"] != want {
			t.Errorf("%s: %v %v", in, m, err)
		}
	}
	for _, in := range []string{"", "x/24", "1.1.1.1/33", "1.1.1.1/255.0.255.0", "::1/64", "1.1.1.1/-1"} {
		if _, err := Subnet(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestLaunchRefusesInjection(t *testing.T) {
	for _, u := range []string{"-oProxyCommand=x", "a b", "a;b", "a\"b"} {
		if err := Launch("putty", "10.0.0.1", 22, u, nil); err == nil || err.Error() != "invalid user name" {
			t.Errorf("%q: %v", u, err)
		}
	}
	for _, u := range []string{"javascript:alert(1)", "file:///etc/passwd", "ms-msdt:/x", "C:\\x.exe"} {
		if OpenURL(u) == nil {
			t.Errorf("%q opened", u)
		}
	}
}

type pipeConn struct {
	net.Conn
	out bytes.Buffer
}

func (p *pipeConn) Write(b []byte) (int, error) { return p.out.Write(b) }

func TestTelnetFilter(t *testing.T) {
	in := []byte{'a', iac, do, optTType, iac, do, 99, iac, will, optEcho, iac, sb, optTType, 1, iac, se, iac, iac, 'b', 0}
	for split := 0; split <= len(in); split++ { // any fragmentation gives the same result
		p := &pipeConn{}
		tn := &telnet{conn: p, size: resize{80, 24}}
		got := append(tn.filter(in[:split]), tn.filter(in[split:])...)
		if !bytes.Equal(got, []byte{'a', 255, 'b'}) {
			t.Fatalf("split %d: %v", split, got)
		}
		want := append([]byte{iac, will, optTType, iac, wont, 99, iac, do, optEcho, iac, sb, optTType, 0}, "XTERM-256COLOR\xff\xf0"...)
		if !bytes.Equal(p.out.Bytes(), want) {
			t.Fatalf("split %d: answers %v", split, p.out.Bytes())
		}
	}
}

// sshServer runs an in-memory SFTP server with the given host key.
func sshServer(t *testing.T, addr string, key ssh.Signer) net.Listener {
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		if c.User() == "u" && string(p) == "p" {
			return nil, nil
		}
		return nil, errors.New("denied")
	}}
	cfg.AddHostKey(key)
	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	files := sftp.InMemHandler()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				_, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for nc := range chans {
					ch, rq, _ := nc.Accept()
					go func() {
						for r := range rq {
							r.Reply(r.Type == "subsystem", nil)
						}
					}()
					go func() { s := sftp.NewRequestServer(ch, files); s.Serve(); s.Close() }()
				}
			}()
		}
	}()
	return l
}

func newKey(t *testing.T) ssh.Signer {
	_, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := ssh.NewSignerFromKey(k)
	return s
}

func TestHostKeysAndSFTP(t *testing.T) {
	keys, err := OpenHostKeys(filepath.Join(t.TempDir(), "k.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	l := sshServer(t, "127.0.0.1:0", newKey(t))
	addr := l.Addr().(*net.TCPAddr)
	pool := NewSFTPPool()
	defer pool.CloseAll()
	target := SSHTarget{Host: "127.0.0.1", Port: addr.Port, User: "u", Password: "p"}
	var hk *HostKeyError
	if _, _, err := pool.Open(keys, target); !errors.As(err, &hk) || hk.Changed {
		t.Fatalf("unknown key: %v", err)
	}
	target.Accept = "SHA256:wrong"
	if _, _, err := pool.Open(keys, target); !errors.As(err, &hk) {
		t.Fatalf("wrong fingerprint: %v", err)
	}
	target.Accept = hk.Fingerprint
	id, _, err := pool.Open(keys, target)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 700_000)
	rand.Read(data)
	if err := pool.Upload(id, "/x.bin", false, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	if err := pool.Upload(id, "/x.bin", false, bytes.NewReader(nil)); !errors.Is(err, ErrExists) {
		t.Errorf("silent overwrite: %v", err)
	}
	// An upload cut half way must leave the original alone.
	if err := pool.Upload(id, "/x.bin", true, io.MultiReader(bytes.NewReader(data[:1000]), badReader{})); err == nil {
		t.Error("broken upload reported as good")
	}
	var got bytes.Buffer
	size := int64(0)
	if err := pool.Download(id, "/x.bin", func(n int64) { size = n }, &got); err != nil || !bytes.Equal(got.Bytes(), data) || size != int64(len(data)) {
		t.Errorf("download: %d bytes, %v", got.Len(), err)
	}
	if err := pool.Upload(id, "/y", false, bytes.NewReader([]byte("y"))); err != nil {
		t.Error(err)
	}
	if err := pool.Rename(id, "/y", "/x.bin"); !errors.Is(err, ErrExists) {
		t.Errorf("rename over a file: %v", err)
	}
	if fl, err := pool.List(id, "/"); err != nil || len(fl) != 2 {
		t.Errorf("leftovers: %v %v", fl, err)
	}
	target.Accept = ""
	if _, _, err := pool.Open(keys, target); err != nil {
		t.Errorf("accepted key asked again: %v", err)
	}
	target.Password = "no"
	if _, _, err := pool.Open(keys, target); err == nil || errors.As(err, new(*HostKeyError)) {
		t.Errorf("wrong password: %v", err)
	}
	l.Close()
	time.Sleep(50 * time.Millisecond)
	l2 := sshServer(t, addr.String(), newKey(t))
	defer l2.Close()
	target.Password = "p"
	if _, _, err := pool.Open(keys, target); !errors.As(err, &hk) || !hk.Changed {
		t.Errorf("changed key not reported: %v", err)
	}
}

type badReader struct{}

func (badReader) Read([]byte) (int, error) { return 0, errors.New("cut") }

func TestPortScanFindsOpenPort(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	n := 0
	err = PortScan(context.Background(), "127.0.0.1", []int{port}, func(v any) {
		if m := v.(map[string]any); m["port"] != nil {
			n++
		}
	})
	if err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
}
