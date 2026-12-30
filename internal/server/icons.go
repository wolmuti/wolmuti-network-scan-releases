package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"unscan/internal/scan"
	"unscan/internal/store"
)

// Icons are files named after their content. They come from the devices or
// from the user; none is part of the program.

var iconID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (s *Server) iconPath(id string) string { return filepath.Join(s.cfg.Dir, "icons", id) }

// saveIcon returns the id of an image. Those of a free scan stay in memory.
func (s *Server) saveIcon(b []byte, keep bool) string {
	if scan.ImageType(b) == "" {
		return ""
	}
	sum := sha256.Sum256(b)
	id := hex.EncodeToString(sum[:16])
	if !keep {
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.icons) < 5000 {
			s.icons[id] = b
		}
		return id
	}
	p := s.iconPath(id)
	if _, err := os.Stat(p); err == nil {
		return id
	}
	if os.MkdirAll(filepath.Dir(p), 0o700) != nil || store.WriteAtomic(p, b) != nil {
		return ""
	}
	return id
}

func (s *Server) getIcon(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !iconID.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	s.mu.Lock()
	b := s.icons[id]
	s.mu.Unlock()
	var err error
	if b == nil {
		b, err = os.ReadFile(s.iconPath(id))
	}
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", scan.ImageType(b))
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox") // an SVG must never run as a page
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Write(b)
}

// putIcon sets the icon chosen by the user for a device, or for every device
// of its vendor; without data it returns to the automatic one.
func (s *Server) putIcon(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Data   []byte
		Vendor bool
	}
	if !read(w, r, &in) {
		return
	}
	id := ""
	if len(in.Data) > 0 {
		if id = s.saveIcon(in.Data, in.Vendor || s.work().id != ""); id == "" {
			fail(w, http.StatusBadRequest, errors.New("not an image"))
			return
		}
	}
	var out Device
	err := s.work().devices.Update(func(m *map[string]*Device) error {
		d := (*m)[r.PathValue("id")]
		if d == nil {
			return errors.New("unknown device")
		}
		d.CustomIcon = id
		if in.Vendor {
			d.CustomIcon = ""
		}
		out = *d
		return nil
	})
	if err != nil {
		fail(w, http.StatusNotFound, err)
		return
	}
	var set Settings
	err = s.settings.Update(func(v *Settings) error {
		if in.Vendor && out.Vendor != "" {
			icons := map[string]string{}
			for k, x := range v.VendorIcons {
				icons[k] = x
			}
			if delete(icons, strings.TrimSpace(out.Vendor)); id != "" {
				icons[strings.TrimSpace(out.Vendor)] = id
			}
			v.VendorIcons = icons
		}
		set = *v
		return nil
	})
	if err != nil {
		fail(w, http.StatusInternalServerError, err)
		return
	}
	reply(w, map[string]any{"device": out, "settings": set})
}
