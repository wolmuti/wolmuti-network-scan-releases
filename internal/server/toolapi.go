package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"unscan/internal/listen"
	"unscan/internal/scan"
	"unscan/internal/tools"
)

var errHost = errors.New("invalid host")

func (s *Server) toolRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /ws/tool/{name}", s.toolStream)
	mux.HandleFunc("GET /ws/ssh", func(w http.ResponseWriter, r *http.Request) {
		if c, err := upgrader.Upgrade(w, r, nil); err == nil {
			tools.SSHTerminal(c, s.work().keys, scan.ValidHost)
		}
	})
	mux.HandleFunc("GET /ws/telnet", func(w http.ResponseWriter, r *http.Request) {
		host, port, ok := hostPort(w, r, 23)
		if !ok {
			return
		}
		if c, err := upgrader.Upgrade(w, r, nil); err == nil {
			tools.TelnetTerminal(c, host, port)
		}
	})
	mux.HandleFunc("GET /ws/vnc", func(w http.ResponseWriter, r *http.Request) {
		host, port, ok := hostPort(w, r, 5900)
		if !ok {
			return
		}
		if c, err := upgrader.Upgrade(w, r, nil); err == nil {
			tools.Relay(c, host, port)
		}
	})
	mux.HandleFunc("POST /api/wake", s.wake)
	mux.HandleFunc("POST /api/launch", s.launch)
	mux.HandleFunc("POST /api/open", s.open)
	mux.HandleFunc("GET /api/tool/{name}", s.tool)
	mux.HandleFunc("POST /api/shares", s.shares)
	s.sftpRoutes(mux)
}

func hostPort(w http.ResponseWriter, r *http.Request, def int) (string, int, bool) {
	host, port := r.URL.Query().Get("host"), def
	if p := r.URL.Query().Get("port"); p != "" {
		port, _ = strconv.Atoi(p)
	}
	if !scan.ValidHost(host) || port < 1 || port > 65535 {
		fail(w, http.StatusBadRequest, errHost)
		return "", 0, false
	}
	return host, port, true
}

// toolStream runs a tool and sends each result as a JSON message. Closing the
// socket cancels the tool.
func (s *Server) toolStream(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	host := q.Get("host")
	name := r.PathValue("name")
	if name != "monitor" && name != "listen" && !scan.ValidHost(host) {
		fail(w, http.StatusBadRequest, errHost)
		return
	}
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		defer cancel()
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}()
	var mu sync.Mutex
	emit := func(v any) {
		mu.Lock()
		defer mu.Unlock()
		c.SetWriteDeadline(time.Now().Add(20 * time.Second))
		if c.WriteJSON(v) != nil {
			cancel()
		}
	}
	switch name {
	case "ping":
		n, _ := strconv.Atoi(q.Get("count"))
		err = tools.Ping(ctx, host, max(n, 0), emit)
	case "trace":
		err = tools.Trace(ctx, host, emit)
	case "ports":
		var ports []int
		if ports, err = scan.ParsePorts(q.Get("ports")); err == nil {
			err = tools.PortScan(ctx, host, ports, emit)
		}
	case "monitor":
		var hosts []string
		for _, h := range strings.Split(q.Get("hosts"), ",") {
			if scan.ValidHost(h) && len(hosts) < 200 {
				hosts = append(hosts, h)
			}
		}
		if len(hosts) == 0 {
			err = errHost
			break
		}
		n, _ := strconv.Atoi(q.Get("interval"))
		err = tools.Monitor(ctx, hosts, time.Duration(min(max(n, 2), 3600))*time.Second, emit)
	case "listen":
		if n, _ := strconv.Atoi(q.Get("seconds")); n > 0 {
			var stop context.CancelFunc
			ctx, stop = context.WithTimeout(ctx, time.Duration(min(n, 7200))*time.Second)
			defer stop()
		}
		err = listen.Run(ctx, listen.Options{Interface: q.Get("interface"), Full: q.Get("full") == "1", Ranges: strings.TrimSpace(q.Get("ranges"))}, func(u listen.Update) { emit(u) })
	default:
		err = errors.New("unknown tool")
	}
	end := map[string]any{"end": true}
	if err != nil {
		end["error"] = err.Error()
	}
	emit(end)
}

func (s *Server) tool(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var out any
	var err error
	host := strings.TrimSpace(q.Get("host"))
	valid := func(h string) bool {
		if !scan.ValidHost(h) {
			err = errHost
		}
		return err == nil
	}
	switch r.PathValue("name") {
	case "subnet":
		out, err = tools.Subnet(host)
	case "vendor":
		if _, err = scan.ParseMAC(host); err == nil {
			out = map[string]any{"vendor": scan.Vendor(host), "random": scan.RandomMAC(host)}
		}
	case "dns":
		srv := strings.TrimSpace(q.Get("server"))
		if valid(host) && (srv == "" || valid(srv)) {
			out, err = tools.DNSLookup(r.Context(), host, q.Get("type"), srv)
		}
	case "tls":
		if h, p, ok := hostPort(w, r, 443); ok {
			out, err = tools.TLSCheck(r.Context(), h, p)
		} else {
			return
		}
	case "snmp":
		if valid(host) {
			community := q.Get("community")
			if community == "" {
				community = "public"
			}
			out, err = scan.SNMPWalk(r.Context(), host, community, q.Get("oid"), 500)
		}
	default:
		err = errors.New("unknown tool")
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	reply(w, out)
}

func (s *Server) wake(w http.ResponseWriter, r *http.Request) {
	var in tools.WakeOptions
	if !read(w, r, &in) {
		return
	}
	sent, err := tools.Wake(in)
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	reply(w, sent)
}

func (s *Server) launch(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Program, Host, User string
		Port                int
	}
	if !read(w, r, &in) {
		return
	}
	err := errHost
	if scan.ValidHost(in.Host) {
		err = tools.Launch(in.Program, in.Host, in.Port, in.User, s.programPaths())
	}
	if err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	reply(w, true)
}

func (s *Server) open(w http.ResponseWriter, r *http.Request) {
	var in struct{ URL string }
	if !read(w, r, &in) {
		return
	}
	if err := tools.OpenURL(in.URL); err != nil {
		fail(w, http.StatusBadRequest, err)
		return
	}
	reply(w, true)
}

func (s *Server) shares(w http.ResponseWriter, r *http.Request) {
	var in struct{ Host, User, Password, Domain string }
	if !read(w, r, &in) {
		return
	}
	if !scan.ValidHost(in.Host) {
		fail(w, http.StatusBadRequest, errHost)
		return
	}
	l, err := tools.Shares(r.Context(), in.Host, in.User, in.Password, in.Domain)
	if err != nil {
		fail(w, http.StatusBadGateway, err)
		return
	}
	reply(w, l)
}

func (s *Server) sftpRoutes(mux *http.ServeMux) {
	result := func(w http.ResponseWriter, v any, err error) {
		var hk *tools.HostKeyError
		switch {
		case errors.As(err, &hk):
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusPreconditionRequired)
			reply(w, map[string]any{"hostkey": hk})
		case errors.Is(err, tools.ErrExists):
			fail(w, http.StatusConflict, err)
		case err != nil:
			fail(w, http.StatusBadGateway, err)
		default:
			reply(w, v)
		}
	}
	mux.HandleFunc("POST /api/sftp", func(w http.ResponseWriter, r *http.Request) {
		var t tools.SSHTarget
		if !read(w, r, &t) {
			return
		}
		if !scan.ValidHost(t.Host) {
			fail(w, http.StatusBadRequest, errHost)
			return
		}
		id, dir, err := s.sftp.Open(s.work().keys, t)
		result(w, map[string]string{"id": id, "dir": dir}, err)
	})
	mux.HandleFunc("DELETE /api/sftp/{id}", func(w http.ResponseWriter, r *http.Request) { s.sftp.Close(r.PathValue("id")); reply(w, true) })
	mux.HandleFunc("GET /api/sftp/{id}/list", func(w http.ResponseWriter, r *http.Request) {
		l, err := s.sftp.List(r.PathValue("id"), path.Clean("/"+r.URL.Query().Get("path")))
		result(w, l, err)
	})
	mux.HandleFunc("GET /api/sftp/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		p, started := path.Clean("/"+r.URL.Query().Get("path")), false
		err := s.sftp.Download(r.PathValue("id"), p, func(size int64) {
			started = true
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", fmt.Sprint(size))
			w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(p)}))
		}, w)
		if err != nil && !started {
			result(w, nil, err)
		} else if err != nil {
			panic(http.ErrAbortHandler) // makes the browser report a failed download
		}
	})
	mux.HandleFunc("PUT /api/sftp/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		err := s.sftp.Upload(r.PathValue("id"), path.Clean("/"+r.URL.Query().Get("path")), r.URL.Query().Get("overwrite") == "1", exactReader{r.Body, r.ContentLength})
		result(w, true, err)
	})
	mux.HandleFunc("POST /api/sftp/{id}/{op}", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Path, To string }
		if !read(w, r, &in) {
			return
		}
		id, p := r.PathValue("id"), path.Clean("/"+in.Path)
		var err error
		switch r.PathValue("op") {
		case "mkdir":
			err = s.sftp.Mkdir(id, p)
		case "rename":
			err = s.sftp.Rename(id, p, path.Clean("/"+in.To))
		case "remove":
			err = s.sftp.Remove(id, p)
		default:
			err = errors.New("unknown operation")
		}
		result(w, true, err)
	})
}

// exactReader hides the body type so that sftp uses its concurrent writer.
type exactReader struct {
	io.Reader
	n int64
}

func (e exactReader) Size() int64 { return e.n }
