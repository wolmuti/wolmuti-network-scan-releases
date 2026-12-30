//go:build !windows

package tools

import (
	"bufio"
	"context"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
)

var (
	hopRe  = regexp.MustCompile(`^\s*(\d+)[:?]?\s+(.*)`)
	hopIP  = regexp.MustCompile(`\b\d+\.\d+\.\d+\.\d+\b`)
	hopRTT = regexp.MustCompile(`([\d.]+)\s*ms`)
)

// Trace lists the routers on the way to host. Reading ICMP errors requires
// privileges on Unix, so it relies on the traceroute shipped with macOS, or on
// traceroute or tracepath on Linux.
func Trace(ctx context.Context, host string, emit Emit) error {
	ip, err := Resolve(ctx, host)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	for _, c := range [][]string{{"traceroute", "-n", "-w", "2", "-m", "30"}, {"/usr/sbin/traceroute", "-n", "-w", "2", "-m", "30"}, {"tracepath", "-n", "-m", "30"}} {
		if p, err := exec.LookPath(c[0]); err == nil {
			cmd = exec.CommandContext(ctx, p, append(c[1:], ip.String())...)
			break
		}
	}
	if cmd == nil {
		return errors.New("traceroute is not installed (sudo apt install traceroute)")
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	last := 0
	for sc := bufio.NewScanner(out); sc.Scan(); {
		if hop := parseHop(sc.Text()); hop != nil && hop["hop"] != last {
			last = hop["hop"].(int)
			emit(hop)
		}
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func parseHop(line string) map[string]any {
	m := hopRe.FindStringSubmatch(line)
	if m == nil {
		return nil
	}
	n, _ := strconv.Atoi(m[1])
	rtts := []float64{}
	for _, r := range hopRTT.FindAllStringSubmatch(m[2], 3) {
		v, _ := strconv.ParseFloat(r[1], 64)
		rtts = append(rtts, v)
	}
	return map[string]any{"hop": n, "ip": hopIP.FindString(m[2]), "rtt": rtts}
}
