package listen

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

func canCapture() bool { return os.Geteuid() == 0 }

// capture reads the packets through tcpdump, which is part of macOS.
func capture(ctx context.Context, ifi *net.Interface, emit func([]byte), send <-chan []byte) error {
	done := make(chan struct{})
	defer close(done)
	if f, err := openBPF(ifi.Name); err == nil {
		defer f.Close()
		go func() {
			for {
				select {
				case b := <-send:
					f.Write(b)
				case <-done:
					return
				}
			}
		}()
	}
	var msg strings.Builder
	c := exec.CommandContext(ctx, "/usr/sbin/tcpdump", "-i", ifi.Name, "-n", "-U", "-s", "1600", "-w", "-")
	c.Stderr = &msg
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	if err := c.Start(); err != nil {
		return err
	}
	err = readPcap(out, emit)
	c.Process.Kill()
	c.Wait()
	if ctx.Err() != nil {
		return nil
	}
	return errors.Join(err, fmt.Errorf("capture stopped: %s", strings.TrimSpace(msg.String())))
}

// openBPF opens a device that sends raw frames on an interface.
func openBPF(name string) (*os.File, error) {
	for i := 0; i < 256; i++ {
		f, err := os.OpenFile(fmt.Sprintf("/dev/bpf%d", i), os.O_WRONLY, 0)
		if errors.Is(err, syscall.EBUSY) {
			continue
		}
		if err != nil {
			return nil, err
		}
		var req [32]byte // struct ifreq
		copy(req[:15], name)
		if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.BIOCSETIF, uintptr(unsafe.Pointer(&req[0]))); e != 0 {
			f.Close()
			return nil, e
		}
		return f, nil
	}
	return nil, syscall.EBUSY
}
