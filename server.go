package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed web/* LICENSE-Go.txt LICENSE-WebSocket.txt
var assets embed.FS

type api struct {
	hub  *Hub
	host string
	quit context.CancelFunc
}
type command struct {
	Action   string            `json:"action"`
	Channels map[string]string `json:"channels,omitempty"`
	Enabled  bool              `json:"enabled,omitempty"`
	Style    Style             `json:"style,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *api) handleCommand(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.Header.Get("Origin") != "http://"+a.host || r.Header.Get("X-Holostyak") != "local" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "Local requests only", 403)
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 12288))
	dec.DisallowUnknownFields()
	var input command
	if dec.Decode(&input) != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeJSON(w, 400, map[string]string{"error": "Неверный формат команды"})
		return
	}
	var err error
	switch input.Action {
	case "connect":
		err = a.hub.configure(input.Channels, false)
	case "retry":
		err = a.hub.configure(input.Channels, true)
	case "stop":
		err = a.hub.configure(map[string]string{"youtube": "", "vk": "", "twitch": ""}, false)
	case "demo":
		err = a.hub.setDemo(input.Enabled)
	case "clear":
		a.hub.clear()
	case "style":
		err = a.hub.setStyle(input.Style)
	case "quit":
		writeJSON(w, 200, map[string]bool{"ok": true})
		time.AfterFunc(180*time.Millisecond, a.quit)
		return
	default:
		http.Error(w, "Unknown command", 400)
		return
	}
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, a.hub.snapshot(0, 0, false, false))
}

func (a *api) events(w http.ResponseWriter, r *http.Request, obs bool) {
	only := r.URL.Query().Get("only")
	if only == "" {
		only = "twitch"
	}
	if only != "all" && only != "twitch" && only != "vk" && only != "youtube" {
		http.Error(w, "Invalid filter", 400)
		return
	}
	events := a.hub.subscribe()
	if events == nil {
		http.Error(w, "Too many clients", http.StatusTooManyRequests)
		return
	}
	defer a.hub.unsubscribe(events)
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no")
	ctl := http.NewResponseController(w)
	heartbeat := time.NewTicker(12 * time.Second)
	defer heartbeat.Stop()
	var epoch, head uint64
	for {
		select {
		case <-r.Context().Done():
			return
		case <-a.hub.ctx.Done():
			return
		case <-heartbeat.C:
			_ = ctl.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := io.WriteString(w, "event: heartbeat\ndata: 1\n\n"); err != nil {
				return
			}
		case <-events:
			snap := a.hub.snapshotFor(epoch, head, obs, true, only)
			epoch = snap.Epoch
			head = snap.Head
			data, e := json.Marshal(snap)
			if e != nil {
				return
			}
			_ = ctl.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
				return
			}
		}
		if ctl.Flush() != nil {
			return
		}
		_ = ctl.SetWriteDeadline(time.Time{})
		// Coalesce bursts for at most 180ms after a flush. The first message
		// after any longer quiet interval still goes out immediately.
		if !wait(r.Context(), 180*time.Millisecond) {
			return
		}
	}
}

func (a *api) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	headers := w.Header()
	headers.Set("Cache-Control", "no-store")
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("Referrer-Policy", "no-referrer")
	headers.Set("X-Frame-Options", "DENY")
	headers.Set("Cross-Origin-Resource-Policy", "same-origin")
	headers.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
	headers.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; object-src 'none'")
	if r.Host != a.host || r.URL.IsAbs() {
		http.Error(w, "Only local host", 403)
		return
	}
	if orig := r.Header.Get("Origin"); orig != "" && orig != "http://"+a.host {
		http.Error(w, "Only local origin", 403)
		return
	}
	if r.URL.Path == "/api/command" {
		a.handleCommand(w, r)
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "Read-only", 405)
		return
	}
	file := ""
	switch r.URL.Path {
	case "/":
		file = "web/index.html"
	case "/obs", "/obs/":
		file = "web/obs.html"
	case "/api/status":
		writeJSON(w, 200, a.hub.snapshot(0, 0, false, false))
		return
	case "/events", "/obs-events":
		if r.Method != "GET" {
			http.Error(w, "GET only", 405)
			return
		}
		a.events(w, r, r.URL.Path == "/obs-events")
		return
	case "/licenses":
		headers.Set("Content-Type", "text/plain; charset=utf-8")
		for _, n := range []string{"LICENSE-Go.txt", "LICENSE-WebSocket.txt"} {
			b, _ := assets.ReadFile(n)
			fmt.Fprintf(w, "%s\n%s\n\n", n, b)
		}
		return
	default:
		switch r.URL.Path {
		case "/app.js", "/base.js", "/obs.js", "/app.css", "/shared.css", "/landscape.svg", "/badge.svg", "/obs.css",
			"/gift.svg", "/gift.js", "/gift.css":
			file = "web" + r.URL.Path
		case "/favicon.ico":
			file = "web/badge.svg"
		default:
			http.NotFound(w, r)
			return
		}
	}
	data, err := assets.ReadFile(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	mt := mime.TypeByExtension(path.Ext(file))
	switch path.Ext(file) {
	case ".js":
		mt = "text/javascript; charset=utf-8"
	case ".svg":
		mt = "image/svg+xml"
	case ".html":
		mt = "text/html; charset=utf-8"
	case ".css":
		mt = "text/css; charset=utf-8"
	}
	headers.Set("Content-Type", mt)
	w.Write(data)
}
