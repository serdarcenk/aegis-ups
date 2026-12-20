package main

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"time"
)

//go:embed web
var webFS embed.FS

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func startWeb(e *Engine, ln net.Listener) {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(sub)))

	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, e.Snapshot()) })
	mux.HandleFunc("/api/ring", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, e.Ring()) })
	mux.HandleFunc("/api/history", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, e.History(r.URL.Query().Get("range"))) })
	mux.HandleFunc("/api/energy", func(w http.ResponseWriter, r *http.Request) {
		d, _ := strconv.Atoi(r.URL.Query().Get("days"))
		if d <= 0 || d > 400 {
			d = 30
		}
		writeJSON(w, e.DailyEnergy(d))
	})
	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		writeJSON(w, e.Events(n))
	})
	mux.HandleFunc("/api/tests", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, e.Tests()) })
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var s Settings
			if err := json.NewDecoder(r.Body).Decode(&s); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			old := e.settings.get()
			if err := e.settings.set(s); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			if s.Autostart != old.Autostart {
				_ = setAutostart(s.Autostart)
			}
			e.broadcast()
		}
		writeJSON(w, e.settings.get())
	})
	mux.HandleFunc("/api/cmd", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST", 405)
			return
		}
		err := e.Command(r.URL.Query().Get("c"))
		if err != nil {
			writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/api/stream", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "stream yok", 500)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		ch := e.Subscribe()
		defer e.Unsubscribe(ch)
		b, _ := json.Marshal(e.Snapshot())
		w.Write([]byte("data: "))
		w.Write(b)
		w.Write([]byte("\n\n"))
		fl.Flush()
		ping := time.NewTicker(15 * time.Second)
		defer ping.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case b := <-ch:
				w.Write([]byte("data: "))
				w.Write(b)
				w.Write([]byte("\n\n"))
				fl.Flush()
			case <-ping.C:
				w.Write([]byte(": ping\n\n"))
				fl.Flush()
			}
		}
	})
	mux.HandleFunc("/api/open", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, map[string]bool{"ok": true}) })
	srv := &http.Server{Handler: localOnly(mux)}
	go srv.Serve(ln)
}

// localOnly: yalnızca bu bilgisayardan gelen isteklere izin ver.
func localOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			http.Error(w, "yasak", 403)
			return
		}
		if r.Method == http.MethodPost {
			// başka sitelerin tarayıcı üzerinden komut göndermesini engelle
			if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
				http.Error(w, "yasak", 403)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}
