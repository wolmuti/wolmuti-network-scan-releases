package tools

import (
	"encoding/json"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/crypto/ssh"
)

// wsWriter serialises writes to a WebSocket: binary frames carry terminal
// output, text frames carry JSON control messages.
type wsWriter struct {
	mu sync.Mutex
	c  *websocket.Conn
}

func (w *wsWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.c.SetWriteDeadline(time.Now().Add(30 * time.Second))
	return len(b), w.c.WriteMessage(websocket.BinaryMessage, b)
}

func (w *wsWriter) control(v any) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.c.SetWriteDeadline(time.Now().Add(30 * time.Second))
	w.c.WriteJSON(v)
}

type resize struct{ Cols, Rows int }

func (r *resize) clamp() {
	r.Cols, r.Rows = min(max(r.Cols, 2), 1000), min(max(r.Rows, 1), 1000)
}

// SSHTerminal runs an interactive shell. The first message holds the target.
func SSHTerminal(c *websocket.Conn, keys *HostKeys, valid func(string) bool) {
	defer c.Close()
	w := &wsWriter{c: c}
	var t struct {
		SSHTarget
		resize
	}
	if c.ReadJSON(&t) != nil {
		return
	}
	if !valid(t.Host) {
		w.control(map[string]any{"type": "error", "error": "invalid host"})
		return
	}
	client, err := keys.Dial(t.SSHTarget)
	if err != nil {
		if hk, ok := err.(*HostKeyError); ok {
			w.control(map[string]any{"type": "hostkey", "key": hk})
		} else {
			w.control(map[string]any{"type": "error", "error": err.Error()})
		}
		return
	}
	defer client.Close()
	s, err := client.NewSession()
	if err == nil {
		defer s.Close()
		t.clamp()
		err = s.RequestPty("xterm-256color", t.Rows, t.Cols, ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 38400, ssh.TTY_OP_OSPEED: 38400})
	}
	var in io.WriteCloser
	if err == nil {
		s.Stdout, s.Stderr = w, w
		if in, err = s.StdinPipe(); err == nil {
			w.control(map[string]any{"type": "ready"}) // before any output
			err = s.Shell()
		}
	}
	if err != nil {
		w.control(map[string]any{"type": "error", "error": err.Error()})
		return
	}
	go func() {
		s.Wait()
		w.control(map[string]any{"type": "closed"})
		c.Close()
	}()
	go func() { // keeps NAT entries alive and detects dead peers
		for {
			time.Sleep(30 * time.Second)
			if _, _, err := client.SendRequest("keepalive@openssh.com", true, nil); err != nil {
				client.Close()
				return
			}
		}
	}()
	readTerminal(c, in.Write, func(r resize) { s.WindowChange(r.Rows, r.Cols) })
}

func readTerminal(c *websocket.Conn, write func([]byte) (int, error), onResize func(resize)) {
	for {
		kind, b, err := c.ReadMessage()
		if err != nil {
			return
		}
		if kind == websocket.TextMessage {
			var r resize
			if json.Unmarshal(b, &r) == nil && r.Cols > 0 {
				r.clamp()
				onResize(r)
			}
			continue
		}
		if _, err := write(b); err != nil {
			return
		}
	}
}

// Telnet protocol bytes (RFC 854, 857, 858, 1073, 1091).
const (
	iac, dont, do, wont, will, sb, se = 255, 254, 253, 252, 251, 250, 240
	optEcho, optSGA, optTType, optWin = 1, 3, 24, 31
)

type telnet struct {
	conn  net.Conn
	mu    sync.Mutex
	size  resize
	naws  bool
	state int
	cmd   byte
	sub   []byte
}

// TelnetTerminal connects a terminal to a Telnet server.
func TelnetTerminal(c *websocket.Conn, host string, port int) {
	defer c.Close()
	w := &wsWriter{c: c}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 8*time.Second)
	if err != nil {
		w.control(map[string]any{"type": "error", "error": err.Error()})
		return
	}
	defer conn.Close()
	t := &telnet{conn: conn, size: resize{80, 24}}
	w.control(map[string]any{"type": "ready"})
	go func() {
		buf := make([]byte, 16<<10)
		for {
			n, err := conn.Read(buf)
			if out := t.filter(buf[:n]); len(out) > 0 {
				if _, err := w.Write(out); err != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		w.control(map[string]any{"type": "closed"})
		c.Close()
	}()
	readTerminal(c, func(b []byte) (int, error) {
		out := make([]byte, 0, len(b)+4)
		for _, x := range b {
			out = append(out, x)
			if x == iac {
				out = append(out, iac)
			} else if x == '\r' { // RFC 854: a bare CR is sent as CR NUL
				out = append(out, 0)
			}
		}
		return t.send(out)
	}, func(r resize) {
		t.mu.Lock()
		t.size = r
		on := t.naws
		t.mu.Unlock()
		if on {
			t.sendSize()
		}
	})
}

func (t *telnet) send(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.conn.Write(b)
}

func (t *telnet) sendSize() {
	t.mu.Lock()
	r := t.size
	t.mu.Unlock()
	b := []byte{iac, sb, optWin}
	for _, x := range []byte{byte(r.Cols >> 8), byte(r.Cols), byte(r.Rows >> 8), byte(r.Rows)} {
		b = append(b, x)
		if x == iac {
			b = append(b, iac)
		}
	}
	t.send(append(b, iac, se))
}

// filter answers option negotiation and returns the plain terminal data.
// Sequences may be split across reads, hence the state machine.
func (t *telnet) filter(in []byte) []byte {
	const (
		data = iota
		command
		option
		subneg
		subIAC
	)
	out := make([]byte, 0, len(in))
	for _, b := range in {
		switch t.state {
		case data:
			if b == iac {
				t.state = command
			} else if b != 0 {
				out = append(out, b)
			}
		case command:
			switch b {
			case iac:
				out = append(out, iac)
				t.state = data
			case do, dont, will, wont:
				t.cmd, t.state = b, option
			case sb:
				t.sub, t.state = nil, subneg
			default:
				t.state = data
			}
		case option:
			t.negotiate(t.cmd, b)
			t.state = data
		case subneg:
			if b == iac {
				t.state = subIAC
			} else if len(t.sub) < 256 {
				t.sub = append(t.sub, b)
			}
		case subIAC:
			if b == se {
				if len(t.sub) >= 2 && t.sub[0] == optTType && t.sub[1] == 1 {
					t.send(append(append([]byte{iac, sb, optTType, 0}, "XTERM-256COLOR"...), iac, se))
				}
				t.state = data
			} else {
				t.state = subneg
			}
		}
	}
	return out
}

func (t *telnet) negotiate(cmd, opt byte) {
	switch cmd {
	case do:
		switch opt {
		case optTType, optSGA:
			t.send([]byte{iac, will, opt})
		case optWin:
			t.mu.Lock()
			first := !t.naws
			t.naws = true
			t.mu.Unlock()
			if first {
				t.send([]byte{iac, will, opt})
				t.sendSize()
			}
		default:
			t.send([]byte{iac, wont, opt})
		}
	case will:
		if opt == optEcho || opt == optSGA {
			t.send([]byte{iac, do, opt})
		} else {
			t.send([]byte{iac, dont, opt})
		}
	}
}

// Relay copies raw bytes between a WebSocket and a TCP port. The VNC viewer
// speaks RFB through it.
func Relay(c *websocket.Conn, host string, port int) {
	defer c.Close()
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 8*time.Second)
	if err != nil {
		c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4000, "connection failed"), time.Now().Add(time.Second))
		return
	}
	defer conn.Close()
	go func() {
		io.Copy(&wsWriter{c: c}, conn)
		c.Close()
	}()
	for {
		_, b, err := c.ReadMessage()
		if err != nil {
			return
		}
		if _, err := conn.Write(b); err != nil {
			return
		}
	}
}
