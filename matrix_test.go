package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Simulate one unavailable adapter at a time. Never modify OS networking.
// The offline model stresses the exact same HTTP/SSE handlers and reconnect loop.
func TestMultiSourceOutages(t *testing.T) {
	mode := os.Getenv("HC_MATRIX")
	if mode != "model" && !(mode == "live" && os.Getenv("HC_TEST_LIVE") == "yes") {
		t.Skip("requires explicit opt-in")
	}
	duration := 30 * time.Minute
	offsets := []time.Duration{4 * time.Minute, 12 * time.Minute, 20 * time.Minute}
	targets := map[string]string{}
	if mode == "model" {
		duration = 132 * time.Second
		offsets = []time.Duration{6 * time.Second, 47 * time.Second, 88 * time.Second}
		if setting := os.Getenv("HC_MATRIX_DURATION"); setting != "" {
			span, err := time.ParseDuration(setting)
			if err != nil || span < 10*time.Minute || span > 24*time.Hour {
				t.Fatal("model duration must be between 10m and 24h")
			}
			duration = span
			offsets = []time.Duration{span / 6, span / 2, span * 5 / 6}
		}
		targets = map[string]string{"youtube": "abcdefghijk", "twitch": "campfire", "vk": "stream"}
	} else {
		for _, k := range sources {
			targets[k] = os.Getenv("HC_TEST_" + k)
			if targets[k] == "" {
				t.Fatal("no testing channel", k)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := newHub(ctx)
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	srv := &http.Server{Handler: &api{h, ln.Addr().String(), cancel}, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, IdleTimeout: 60 * time.Second}
	defer srv.Close()
	go srv.Serve(ln)
	window, obs := &testReceiver{}, &testReceiver{}
	site := "http://" + ln.Addr().String()
	go window.read(ctx, site+"/events", false)
	go obs.read(ctx, site+"/obs-events?only=all", true)
	for i := 0; i < 100 && (window.alive.Load() == 0 || obs.alive.Load() == 0); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if window.alive.Load() == 0 || obs.alive.Load() == 0 {
		t.Fatal("SSE not established")
	}
	type phaseTest struct {
		from, to          time.Time
		started, restored bool
		delay             time.Duration
		before            []Status
	}
	start := time.Now()
	phases := map[string]*phaseTest{}
	for i, k := range []string{"vk", "twitch", "youtube"} {
		if mode == "model" {
			// Repeated same-ID delivery and occasional bursts test the local queue.
			counter := 0
			h.run[k] = func(s *stream) error {
				s.online("model")
				for wait(s.ctx, 120*time.Millisecond) {
					s.exchange()
					burst := 4
					if counter%1200 == 0 && counter > 0 {
						burst = 35
					}
					for z := 0; z < burst; z++ {
						counter++
						id := fmt.Sprint(counter)
						s.publish(id, "test", "Локальный тест передачи 👋")
						if counter%13 == 0 {
							s.publish(id, "test", "repeat")
						}
					}
				}
				return s.ctx.Err()
			}
		}
		from := start.Add(offsets[i])
		phases[k] = &phaseTest{from: from, to: from.Add(15 * time.Second)}
		h.run[k] = blackoutAdapter(h.run[k], from, 15*time.Second)
	}
	if e = h.configure(targets, false); e != nil {
		t.Fatal(e)
	}
	t.Logf("PID=%d mode=%s duration=%s start=%s blackout=15s offsets (VK,Twitch,YouTube)=%v", os.Getpid(), mode, duration, start.Format(time.RFC3339), offsets)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	prev := ""
	nextLog := start
	isolated := true
	worstAge := [3]int64{}
	for now := range ticker.C {
		ss := h.snapshot(0, 0, false, false)
		var labels []string
		for i, x := range ss.Channels {
			labels = append(labels, x.Phase)
			if x.Phase == "online" {
				worstAge[i] = max(worstAge[i], now.UnixMilli()-x.Exchange)
			}
			p := phases[x.Key]
			if now.Before(p.from) || p.restored {
				continue
			}
			if x.Phase != "online" && !p.started {
				p.started = true
				p.before = ss.Channels
				t.Logf("down %s at=%.2f before=%d,%d,%d", x.Key, now.Sub(start).Seconds(), ss.Channels[0].Count, ss.Channels[1].Count, ss.Channels[2].Count)
			}
			if p.started {
				for j, other := range ss.Channels {
					if j != i && other.Phase != "online" {
						isolated = false
					}
				}
				if x.Phase == "online" && now.After(p.to) {
					p.restored = true
					p.delay = now.Sub(p.to)
					t.Logf("restored %s delay=%.2fs delta=%d,%d,%d history=%d duplicateIDs=%d reason=%s", x.Key, p.delay.Seconds(), ss.Channels[0].Count-p.before[0].Count, ss.Channels[1].Count-p.before[1].Count, ss.Channels[2].Count-p.before[2].Count, x.Recovered, x.Skipped, x.Reason)
					if p.delay > time.Minute || x.GapAt == 0 || x.RestoredAt < x.GapAt {
						t.Error("late recovery or missing alert", x.Key)
					}
				}
			}
		}
		stages := strings.Join(labels, "/")
		if stages != prev || !now.Before(nextLog) || now.Sub(start) >= duration {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			t.Logf("t=%.1fs %s counts=%d,%d,%d recover=%d,%d,%d duplicates=%d,%d,%d receivers=%d/%d heap=%.2fMiB workers=%d %s", now.Sub(start).Seconds(), stages,
				ss.Channels[0].Count, ss.Channels[1].Count, ss.Channels[2].Count, ss.Channels[0].Recovered, ss.Channels[1].Recovered, ss.Channels[2].Recovered, ss.Channels[0].Skipped, ss.Channels[1].Skipped, ss.Channels[2].Skipped, window.delivered.Load(), obs.delivered.Load(), float64(m.Alloc)/1048576, runtime.NumGoroutine(), processSample())
			prev = stages
			nextLog = now.Add(30 * time.Second)
		}
		if now.UnixMilli()-window.alive.Load() > 25000 || now.UnixMilli()-obs.alive.Load() > 25000 {
			t.Fatal("local SSE stream did not answer")
		}
		if now.Sub(start) >= duration {
			break
		}
	}
	h.mu.Lock()
	for _, key := range sources {
		h.slots[key].stop()
	}
	h.mu.Unlock()
	final := h.snapshot(0, 0, false, true)
	for i := 0; i < 120 && (window.delivered.Load() != int64(final.Head) || obs.delivered.Load() != int64(final.Head)); i++ {
		time.Sleep(25 * time.Millisecond)
	}
	t.Logf("final %d+%d+%d=%d window=%d overlay=%d missing=%d/%d bad=%d/%d maxLagMs=%d/%d queue=%d isolated=%v worstAgeMs=%v", final.Channels[0].Count, final.Channels[1].Count, final.Channels[2].Count, final.Head, window.delivered.Load(), obs.delivered.Load(), window.missing.Load(), obs.missing.Load(), window.bad.Load(), obs.bad.Load(), window.lag.Load(), obs.lag.Load(), len(final.Lines), isolated, worstAge)
	if !isolated || window.delivered.Load() != int64(final.Head) || obs.delivered.Load() != int64(final.Head) || window.bad.Load()+obs.bad.Load()+window.missing.Load()+obs.missing.Load() != 0 || len(final.Lines) > historyLimit {
		t.Error("isolation, SSE or history mismatch")
	}
	for _, x := range final.Channels {
		p := phases[x.Key]
		if !p.started || !p.restored || x.Count == 0 {
			t.Errorf("%s recovery not verified", x.Key)
		}
	}
}
