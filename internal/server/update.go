package server

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"unscan/internal/selfupdate"
	"unscan/internal/store"
	"unscan/internal/wolmuti"
)

func (s *Server) getUpdate(w http.ResponseWriter, r *http.Request) {
	var out struct {
		wolmuti.Update
		Newer  bool   `json:"newer"`
		Manual string `json:"manual"` // why the button cannot install it
	}
	var terms int
	s.settings.View(func(v Settings) { terms = v.Terms })
	if terms < TermsVersion || !s.online() { // nothing is sent before the terms are accepted
		reply(w, out)
		return
	}
	var err error
	if out.Update, err = wolmuti.Latest(r.Context(), s.cfg.Version); err != nil {
		fail(w, http.StatusBadGateway, errors.New("cannot reach wolmuti: "+err.Error()))
		return
	}
	if out.Newer = selfupdate.Newer(out.Version, s.cfg.Version); out.Newer {
		if err := selfupdate.Available(); err != nil {
			out.Manual = err.Error()
		}
	}
	reply(w, out)
}

// postUpdate starts the update. The page follows it through the events.
func (s *Server) postUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct{ Version string }
	if !read(w, r, &in) {
		return
	}
	if !s.online() {
		fail(w, http.StatusBadRequest, errors.New("no automatic update for this system"))
		return
	}
	if !s.update.TryLock() {
		fail(w, http.StatusConflict, errors.New("update already running"))
		return
	}
	go func() {
		defer s.update.Unlock()
		log.Printf("update to %s", in.Version)
		ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
		defer cancel()
		err := selfupdate.Run(ctx, s.cfg.Dir, s.cfg.Version, in.Version,
			func(done, total int64) { s.hub.send("update.progress", map[string]int64{"done": done, "total": total}) },
			func() { s.hub.send("update.install", nil) },
			func() error {
				b, err := json.Marshal(Resume{Token: s.token, Port: s.port, Time: time.Now()})
				if err != nil {
					return err
				}
				return store.WriteAtomic(filepath.Join(s.cfg.Dir, resumeFile), b)
			})
		if err != nil {
			os.Remove(filepath.Join(s.cfg.Dir, resumeFile))
			log.Printf("update: %v", err)
			s.hub.send("update.error", err.Error())
			return
		}
		s.hub.send("update.restart", nil)
		time.Sleep(300 * time.Millisecond) // lets the page receive the event
		s.stop()
	}()
	reply(w, true)
}

const resumeFile = "resume"

// Resume lets the new version serve the window that the old one had opened.
type Resume struct {
	Token string    `json:"token"`
	Port  int       `json:"port"`
	Time  time.Time `json:"time"`
}

// TakeResume returns what an update left for this start, once.
func TakeResume(dir string) (Resume, bool) {
	path := filepath.Join(dir, resumeFile)
	b, err := os.ReadFile(path)
	if err != nil {
		return Resume{}, false
	}
	os.Remove(path)
	var r Resume
	if json.Unmarshal(b, &r) != nil || len(r.Token) < 32 || time.Since(r.Time).Abs() > 10*time.Minute {
		return Resume{}, false
	}
	return r, true
}
