package listen

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"unscan/internal/scan"
)

// Options controls one session.
type Options struct {
	Interface string // name, "" for the default one
	Full      bool   // read every packet; asks for administrator rights
	Ranges    string // with Full, addresses to look for with ARP
}

// Run listens until ctx ends, calling emit with the devices heard so far. When
// a complete capture is not possible it goes on with the announcements.
func Run(ctx context.Context, o Options, emit func(Update)) error {
	ifs := scan.Interfaces()
	if o.Interface == "" && len(ifs) > 0 {
		o.Interface = ifs[0].Name
	}
	ifi, err := net.InterfaceByName(o.Interface)
	if err != nil {
		return errors.New("no active network interface")
	}
	if o.Ranges != "" {
		if _, err := scan.ParseTargets(o.Ranges); err != nil {
			return err
		}
	}
	t := newTable(ifs)
	var mu sync.Mutex
	ready, warning, news := false, "", true
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Add(1)
	go func() { defer wg.Done(); passive(ctx, ifi, func(s sighting) { t.add(s) }) }()
	if o.Full {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := full(ctx, o.Interface, o.Ranges, func() { mu.Lock(); ready, news = true, true; mu.Unlock() }, func(b []byte) {
				if s, ok := parseFrame(b); ok {
					t.add(s)
				}
			})
			if err != nil && ctx.Err() == nil {
				mu.Lock()
				ready, warning, news = false, err.Error(), true
				mu.Unlock()
			}
		}()
	}
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			wg.Wait()
			if u, changed := t.update(); changed {
				u.Full, u.Warning = ready, warning
				emit(u)
			}
			return nil
		case <-tick.C:
		}
		u, changed := t.update()
		mu.Lock()
		u.Full, u.Warning = ready, warning
		changed, news = changed || news, false
		mu.Unlock()
		if changed {
			emit(u)
		}
	}
}

// Foreign listens to the announcements while ctx lasts and returns the devices
// on an interface whose address is outside our networks.
func Foreign(ctx context.Context, name string) []Entry {
	var last Update
	Run(ctx, Options{Interface: name}, func(u Update) { last = u })
	out := []Entry{}
	for _, e := range last.Hosts {
		if e.Foreign {
			out = append(out, e)
		}
	}
	return out
}
