package listen

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"unscan/internal/scan"
)

// Reading every packet needs administrator rights. Only a small helper gets
// them: a second copy of this program that sends the frames to the first one
// over a local connection and does nothing else. It ends with the connection.

// HelperCommand is the command line word that starts the helper.
const HelperCommand = "capture-helper"

var errDenied = errors.New("administrator permission denied")

const maxTime = 2 * time.Hour

// Helper is the main function of the elevated copy.
func Helper(args []string) error {
	f := flag.NewFlagSet(HelperCommand, flag.ContinueOnError)
	port, token := f.Int("port", 0, ""), f.String("token", "", "")
	name, ranges := f.String("interface", "", ""), f.String("ranges", "", "")
	if err := f.Parse(args); err != nil {
		return err
	}
	c, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", *port), 5*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	fmt.Fprintln(c, *token)
	var mu sync.Mutex
	send := func(kind byte, b []byte) {
		h := append([]byte{kind}, binary.BigEndian.AppendUint32(nil, uint32(len(b)))...)
		mu.Lock()
		defer mu.Unlock()
		c.Write(append(h, b...))
	}
	ctx, cancel := context.WithTimeout(context.Background(), maxTime)
	defer cancel()
	go func() { // the program closed the connection, or ended
		io.Copy(io.Discard, c)
		cancel()
	}()
	send('R', nil)
	if err := captureFiltered(ctx, *name, *ranges, func(b []byte) { send('F', b) }); err != nil {
		send('E', []byte(err.Error()))
		return err
	}
	return nil
}

// captureFiltered captures the frames worth reading and asks with ARP who uses
// the addresses in ranges.
func captureFiltered(ctx context.Context, name, ranges string, emit func([]byte)) error {
	ifi, err := net.InterfaceByName(name)
	if err != nil {
		return err
	}
	var targets []netip.Addr
	if ranges != "" {
		if targets, err = scan.ParseTargets(ranges); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	out := make(chan []byte)
	if len(targets) > 0 && len(ifi.HardwareAddr) == 6 {
		go askARP(ctx, ifi.HardwareAddr, targets, out)
	}
	seen := map[string]time.Time{}
	return capture(ctx, ifi, func(b []byte) {
		if b = interesting(b, seen, time.Now()); b != nil {
			emit(b)
		}
	}, out)
}

// interesting drops what is not needed: of the traffic between two devices
// only the headers are kept, once every few seconds for each sender.
func interesting(b []byte, seen map[string]time.Time, now time.Time) []byte {
	s, ok := parseFrame(b)
	if !ok {
		return nil
	}
	if b[0]&1 == 1 || s.proto == "ARP" || s.proto == "DHCP" {
		return b
	}
	k := s.mac + s.ip.String()
	if now.Sub(seen[k]) < 5*time.Second {
		return nil
	}
	if len(seen) > 20000 {
		clear(seen)
	}
	seen[k] = now
	return b[:min(len(b), 60)]
}

// askARP sends the question that a computer uses to check that an address is
// free. It has no sender address, so the devices do not learn anything wrong.
func askARP(ctx context.Context, mac net.HardwareAddr, targets []netip.Addr, out chan<- []byte) {
	for range 2 {
		for _, t := range targets {
			b := make([]byte, 60)
			copy(b, "\xff\xff\xff\xff\xff\xff")
			copy(b[6:], mac)
			copy(b[12:], "\x08\x06\x00\x01\x08\x00\x06\x04\x00\x01")
			copy(b[22:], mac)
			copy(b[38:], t.AsSlice())
			select {
			case out <- b:
			case <-ctx.Done():
				return
			}
			time.Sleep(600 * time.Microsecond)
		}
		select {
		case <-time.After(3 * time.Second):
		case <-ctx.Done():
			return
		}
	}
}

// full captures here when allowed, otherwise through the elevated helper.
// ready is called when packets start to arrive.
func full(ctx context.Context, name, ranges string, ready func(), emit func([]byte)) error {
	if canCapture() {
		ready()
		return captureFiltered(ctx, name, ranges, emit)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer l.Close()
	b := make([]byte, 24)
	rand.Read(b)
	token := hex.EncodeToString(b)
	wait, err := elevate(exe, []string{HelperCommand, "-port", fmt.Sprint(l.Addr().(*net.TCPAddr).Port), "-token", token, "-interface", name, "-ranges", ranges})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	connected := make(chan struct{})
	if wait != nil {
		go func() {
			err := wait()
			select {
			case <-connected:
			default:
				if err != nil {
					cancel(errDenied)
				}
			}
		}()
	}
	timer := time.AfterFunc(2*time.Minute, func() { cancel(errDenied) })
	defer timer.Stop()
	defer context.AfterFunc(ctx, func() { l.Close() })()
	c, r, err := accept(l, token)
	if err != nil {
		if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
			return cause
		}
		return nil
	}
	close(connected)
	timer.Stop()
	defer c.Close()
	defer context.AfterFunc(ctx, func() { c.Close() })()
	h := make([]byte, 5)
	for {
		if _, err := io.ReadFull(r, h); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return errors.New("capture stopped")
		}
		n := binary.BigEndian.Uint32(h[1:])
		if n > maxFrame*4 {
			return errPcap
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(r, b); err != nil {
			return errors.New("capture stopped")
		}
		switch h[0] {
		case 'R':
			ready()
		case 'F':
			emit(b)
		case 'E':
			return errors.New(string(b))
		}
	}
}

// accept waits for the helper, refusing whoever does not know the token.
func accept(l net.Listener, token string) (net.Conn, *bufio.Reader, error) {
	for {
		c, err := l.Accept()
		if err != nil {
			return nil, nil, err
		}
		c.SetDeadline(time.Now().Add(5 * time.Second))
		r := bufio.NewReaderSize(c, 1<<16)
		s, err := r.ReadSlice('\n')
		if err == nil && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(string(s))), []byte(token)) == 1 {
			c.SetDeadline(time.Time{})
			return c, r, nil
		}
		c.Close()
	}
}
