package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"unscan/internal/wolmuti"
)

// TermsVersion grows whenever the licence text changes: every user is then
// asked to accept it again.
const TermsVersion = 1

func (s *Server) supportRoutes(mux *http.ServeMux) {
	// The window calls session at start, with the language it is using.
	mux.HandleFunc("POST /api/session", func(w http.ResponseWriter, r *http.Request) {
		var l wolmuti.Locale
		if !read(w, r, &l) {
			return
		}
		go s.statistics(l)
		reply(w, true)
	})
	mux.HandleFunc("POST /api/terms", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			wolmuti.Locale
			Accept, Approve, Daily bool
		}
		if !read(w, r, &in) {
			return
		}
		if !in.Accept || !in.Approve {
			fail(w, http.StatusBadRequest, errors.New("both approvals are required"))
			return
		}
		if err := s.settings.Update(func(v *Settings) error { v.Terms = TermsVersion; setDaily(v, in.Daily); return nil }); err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
		log.Printf("terms version %d accepted", TermsVersion)
		go s.statistics(in.Locale)
		reply(w, true)
	})
	mux.HandleFunc("PUT /api/statistics", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Install, Daily bool }
		if !read(w, r, &in) {
			return
		}
		var forget string
		var out Settings
		err := s.settings.Update(func(v *Settings) error {
			if v.DailyStats && !in.Daily {
				forget = v.InstallID
				v.InstallID, v.LastPing = "", ""
			}
			v.InstallStats = in.Install
			setDaily(v, in.Daily)
			out = *v
			return nil
		})
		if err != nil {
			fail(w, http.StatusInternalServerError, err)
			return
		}
		if forget != "" && s.online() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				if err := wolmuti.Forget(ctx, s.cfg.Version, forget); err != nil {
					log.Printf("statistics deletion: %v", err)
				}
			}()
		}
		reply(w, out)
	})
	mux.HandleFunc("GET /api/update", func(w http.ResponseWriter, r *http.Request) {
		var terms int
		s.settings.View(func(v Settings) { terms = v.Terms })
		if terms < TermsVersion || !s.online() { // nothing is sent before the terms are accepted
			reply(w, wolmuti.Update{})
			return
		}
		u, err := wolmuti.Latest(r.Context(), s.cfg.Version)
		if err != nil {
			fail(w, http.StatusBadGateway, err)
			return
		}
		reply(w, u)
	})
	mux.HandleFunc("POST /api/feedback/{op}", func(w http.ResponseWriter, r *http.Request) {
		var f wolmuti.Feedback
		if !read(w, r, &f) {
			return
		}
		rep, err := wolmuti.BuildReport(f, s.cfg.Version)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		if r.PathValue("op") == "report" {
			reply(w, rep)
			return
		}
		if err := wolmuti.SendFeedback(r.Context(), f, s.cfg.Version); err != nil {
			log.Printf("feedback: %v", err)
			fail(w, http.StatusBadGateway, errors.New("cannot reach wolmuti: "+err.Error()))
			return
		}
		log.Printf("feedback sent (%s)", f.Kind)
		reply(w, true)
	})
	mux.HandleFunc("GET /api/log", func(w http.ResponseWriter, r *http.Request) { reply(w, wolmuti.ReadLog()) })
	mux.HandleFunc("POST /api/log", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Message string }
		if read(w, r, &in) {
			log.Printf("window: %.2000s", strings.ReplaceAll(in.Message, "\n", " | "))
			reply(w, true)
		}
	})
}

// online is false for development builds, which never contact the website on
// their own.
func (s *Server) online() bool { return !strings.HasSuffix(s.cfg.Version, "-dev") }

func setDaily(v *Settings, on bool) {
	v.DailyStats = on
	if on && v.InstallID == "" {
		b := make([]byte, 16)
		rand.Read(b)
		v.InstallID = hex.EncodeToString(b)
	}
}

// statistics sends what is due: the anonymous installation event once per
// version, and the daily one only to those who asked for it. A failed attempt
// is repeated at the next start.
func (s *Server) statistics(l wolmuti.Locale) {
	var v Settings
	s.settings.View(func(x Settings) { v = x })
	if v.Terms < TermsVersion || !s.online() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	if v.InstallStats && v.LastVersion != s.cfg.Version {
		if err := wolmuti.InstallEvent(ctx, s.cfg.Version, v.LastVersion, l); err != nil {
			log.Printf("installation event: %v", err)
		} else {
			s.settings.Update(func(x *Settings) error { x.LastVersion = s.cfg.Version; return nil })
		}
	}
	today := time.Now().UTC().Format(time.DateOnly)
	if v.DailyStats && v.LastPing != today {
		if err := wolmuti.Ping(ctx, s.cfg.Version, v.InstallID, l); err != nil {
			log.Printf("daily statistics: %v", err)
		} else {
			s.settings.Update(func(x *Settings) error { x.LastPing = today; return nil })
		}
	}
}
