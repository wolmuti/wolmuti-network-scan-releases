package server

import (
	"net/netip"
	"slices"
	"strings"
	"time"

	"unscan/internal/scan"
)

// Settings are the user preferences.
type Settings struct {
	Language      string            `json:"language"` // one of Languages, "" follows the system
	Theme         string            `json:"theme"`    // light, dark, "" follows the system
	Profile       string            `json:"profile"`
	Ports         string            `json:"ports"` // extra ports, e.g. "8100,9000-9010"
	SNMPCommunity string            `json:"snmpCommunity"`
	Programs      map[string]string `json:"programs"` // paths of external programs
	NoIcons       bool              `json:"noIcons"`  // do not read the icons of the devices

	// Managed by the application, not by the settings form.
	Terms        int    `json:"terms"`        // version of the licence accepted, 0 = none
	InstallStats bool   `json:"installStats"` // anonymous installation event
	DailyStats   bool   `json:"dailyStats"`   // optional daily ping
	InstallID    string `json:"installId"`    // random, sent only with DailyStats
	LastVersion  string `json:"lastVersion"`
	LastPing     string `json:"lastPing"`

	VendorIcons map[string]string `json:"vendorIcons,omitempty"` // icons chosen by the user, by vendor
}

// Device is a known device: scans keep it up to date, the user annotates it.
type Device struct {
	ID         string    `json:"id"`
	IP         string    `json:"ip"`
	MAC        string    `json:"mac"`
	Name       string    `json:"name"`
	CustomName string    `json:"customName"`
	Vendor     string    `json:"vendor"`
	Type       string    `json:"type"`
	Notes      string    `json:"notes"`
	Tags       []string  `json:"tags"`
	Favorite   bool      `json:"favorite"`
	Icon       string    `json:"icon,omitempty"`       // published by the device
	CustomIcon string    `json:"customIcon,omitempty"` // chosen by the user
	FirstSeen  time.Time `json:"firstSeen"`
	LastSeen   time.Time `json:"lastSeen"`
}

// ScanRecord is the last completed scan.
type ScanRecord struct {
	Targets  string      `json:"targets"`
	Profile  string      `json:"profile"`
	Started  time.Time   `json:"started"`
	Finished time.Time   `json:"finished"`
	Stopped  bool        `json:"stopped"`
	Hosts    []scan.Host `json:"hosts"`
	New      []string    `json:"new"`     // device ids never seen before
	Missing  []string    `json:"missing"` // known devices in range that did not answer
}

func deviceID(h scan.Host) string { return makeID(h.MAC, h.IP) }

func makeID(mac, ip string) string {
	if mac != "" {
		return mac
	}
	return "ip:" + ip
}

// mergeScan updates the known devices with a finished scan and fills in
// rec.New and rec.Missing.
func mergeScan(devs map[string]*Device, rec *ScanRecord, targets []netip.Addr) {
	first := len(devs) == 0
	seen := map[string]bool{}
	for _, h := range rec.Hosts {
		id := deviceID(h)
		seen[id] = true
		d := devs[id]
		if d == nil {
			d = &Device{ID: id, FirstSeen: rec.Finished, Tags: []string{}}
			// A device first seen without MAC keeps its annotations.
			if old := devs["ip:"+h.IP]; h.MAC != "" && old != nil {
				*d = *old
				d.ID = id
				delete(devs, "ip:"+h.IP)
			} else if !first {
				rec.New = append(rec.New, id)
			}
			devs[id] = d
		}
		if d.FirstSeen.IsZero() {
			d.FirstSeen = rec.Finished
		}
		d.IP, d.MAC, d.Vendor, d.Type, d.LastSeen = h.IP, h.MAC, h.Vendor, h.Type, rec.Finished
		if h.Name != "" {
			d.Name = h.Name
		}
		if h.Icon != "" {
			d.Icon = h.Icon
		}
	}
	if rec.Stopped {
		return
	}
	for id, d := range devs {
		ip, err := netip.ParseAddr(d.IP)
		if err != nil || seen[id] {
			continue
		}
		if _, ok := slices.BinarySearchFunc(targets, ip, netip.Addr.Compare); ok {
			rec.Missing = append(rec.Missing, id)
		}
	}
	slices.Sort(rec.Missing)
}

func cleanTags(in []string) []string {
	out := []string{}
	for _, t := range in {
		if t = strings.TrimSpace(t); t != "" && len(t) <= 40 && len(out) < 20 && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}
