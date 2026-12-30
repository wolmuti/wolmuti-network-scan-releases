package listen

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func canCapture() bool { return windows.GetCurrentProcessToken().IsElevated() }

func pktmon(args ...string) error {
	c := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "pktmon.exe"), args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := c.CombinedOutput()
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("pktmon is missing: a complete capture needs Windows 10 version 2004 or later")
	}
	if err != nil {
		return fmt.Errorf("pktmon %s: %v %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}

// capture reads the packets through pktmon, which is part of Windows, in turns
// of a few seconds. It cannot send frames.
func capture(ctx context.Context, _ *net.Interface, emit func([]byte), _ <-chan []byte) error {
	dir, err := os.MkdirTemp("", "uns-capture-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	etl, pcap := filepath.Join(dir, "c.etl"), filepath.Join(dir, "c.pcapng")
	for ctx.Err() == nil {
		if err := pktmon("start", "--capture", "--comp", "nics", "--pkt-size", "1600", "--file-name", etl, "--file-size", "64"); err != nil {
			// Windows 10 version 2004 has other names for the same options.
			if pktmon("start", "--etw", "-c", "nics", "-p", "1600", "-f", etl, "-s", "64") != nil {
				return err
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(6 * time.Second):
		}
		if err := pktmon("stop"); err != nil {
			return err
		}
		if err := pktmon("etl2pcap", etl, "--out", pcap); err != nil {
			if pktmon("pcapng", etl, "-o", pcap) != nil { // name used by the first versions
				return err
			}
		}
		f, err := os.Open(pcap)
		if err != nil {
			return err
		}
		err = readPcap(f, emit)
		f.Close()
		os.Remove(pcap)
		os.Remove(etl)
		if err != nil && end(err) != nil {
			return err
		}
	}
	return nil
}
