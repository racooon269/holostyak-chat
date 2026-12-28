package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Opt-in local fixture for Chromium. No requests to any real platform.
func TestBrowserLab(t *testing.T) {
	if os.Getenv("HC_UI_LAB") != "yes" {
		t.Skip("UI fixture requires explicit opt-in")
	}
	lifetime := 12 * time.Minute
	batch := 1000
	if os.Getenv("HC_UI_LOAD") == "yes" {
		lifetime = 22 * time.Minute
		batch = 20000
	}
	ctx, stop := context.WithTimeout(context.Background(), lifetime)
	defer stop()
	h := newHub(ctx)
	var mu sync.Mutex
	var start time.Time
	for i, k := range sources {
		h.run[k] = func(s *stream) error {
			mu.Lock()
			if start.IsZero() {
				start = time.Now().Add(400 * time.Millisecond)
			}
			base := start
			mu.Unlock()
			s.online("Локальная проверка")
			for j := i + 1; j <= batch; j += 3 {
				when := base.Add(time.Duration(j) * 60 * time.Millisecond)
				if !wait(s.ctx, time.Until(when)) {
					return s.ctx.Err()
				}
				txt := fmt.Sprintf("Сообщение %04d · Привет! 👋", j)
				if j%35 == 4 || j == 998 {
					txt = fmt.Sprintf("%04d <img src=x onerror=alert(1)> <b>Только текст</b>", j)
				}
				if j%49 == 0 {
					txt = fmt.Sprintf("%04d ", j) + strings.Repeat("ёж", 430)
				}
				name := []string{"Лесник", "Рыжий", "Alisa_7"}[i]
				id := fmt.Sprint(j)
				s.publish(id, name, txt)
				if j%20 == 0 {
					s.publish(id, name, txt)
				}
			}
			for wait(s.ctx, 4*time.Second) {
				s.exchange()
			}
			return s.ctx.Err()
		}
	}
	go h.runDemo()
	ln, e := net.Listen("tcp4", "127.0.0.1:17844")
	if e != nil {
		t.Fatal(e)
	}
	a := &api{hub: h, host: ln.Addr().String(), quit: stop}
	type fixtureStream struct {
		cancel context.CancelFunc
		silent bool
	}
	var socketsMu sync.Mutex
	open := map[*fixtureStream]bool{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/test" && r.Method == "POST" && r.Header.Get("X-Lab") == "fixture" && r.Host == a.host {
			mode := r.URL.Query().Get("mode")
			socketsMu.Lock()
			for sub := range open {
				sub.silent = mode == "silent"
				sub.cancel()
			}
			total := len(open)
			socketsMu.Unlock()
			w.WriteHeader(200)
			fmt.Fprint(w, total)
			return
		}
		if r.URL.Path != "/events" && r.URL.Path != "/obs-events" {
			a.ServeHTTP(w, r)
			return
		}
		c, cancel := context.WithCancel(r.Context())
		defer cancel()
		sub := &fixtureStream{cancel: cancel}
		socketsMu.Lock()
		open[sub] = true
		socketsMu.Unlock()
		a.ServeHTTP(w, r.WithContext(c))
		socketsMu.Lock()
		delete(open, sub)
		silent := sub.silent
		socketsMu.Unlock()
		if silent {
			select {
			case <-r.Context().Done():
			case <-ctx.Done():
			case <-time.After(48 * time.Second):
			}
		}
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 4 * time.Second}
	defer server.Close()
	t.Log("local UI lab at", a.host)
	go func() { _ = server.Serve(ln); stop() }()
	<-ctx.Done()
	snap := h.snapshot(0, 0, false, true)
	t.Logf("head=%d queue=%d", snap.Head, len(snap.Lines))
}
