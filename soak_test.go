package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// This failure lives exclusively in a test adapter, never touches any OS
// interface, and reuses the real production backoff/connection loop.
func blackoutAdapter(fn runner, from time.Time, duration time.Duration) runner {
	until := from.Add(duration)
	return func(s *stream) error {
		now := time.Now()
		if !now.Before(until) {
			return fn(s)
		}
		if !now.Before(from) {
			return userError{"Тестовый обрыв одного источника", 0}
		}
		inner := *s
		timed, cancel := context.WithDeadline(s.ctx, from)
		defer cancel()
		inner.ctx = timed
		err := fn(&inner)
		parent := s.ctx
		*s = inner
		s.ctx = parent
		if timed.Err() != nil {
			return userError{"Тестовый обрыв одного источника", 0}
		}
		return err
	}
}

type testReceiver struct{ delivered, bad, lag, alive, missing atomic.Int64 }

var processSample = func() string { return "" }

func (r *testReceiver) read(ctx context.Context, url string, obs bool) {
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		r.bad.Add(1)
		return
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 65536), 2<<20)
	last := uint64(0)
	for sc.Scan() {
		s := sc.Text()
		if !strings.HasPrefix(s, "data: ") {
			continue
		}
		r.alive.Store(time.Now().UnixMilli())
		s = strings.TrimPrefix(s, "data: ")
		if s == "1" {
			continue
		}
		var data Snapshot
		if json.Unmarshal([]byte(s), &data) != nil {
			r.bad.Add(1)
			continue
		}
		if obs && len(data.Channels) > 0 {
			r.bad.Add(1)
		}
		for _, l := range data.Lines {
			if l.Demo || l.Seq <= last || l.Text == "" || l.Name == "" {
				r.bad.Add(1)
			}
			if l.Seq > last+1 {
				r.missing.Add(int64(l.Seq - last - 1))
			}
			last = l.Seq
			if !data.Reset {
				if v := time.Now().UnixMilli() - l.At; v > r.lag.Load() {
					r.lag.Store(v)
				}
			}
			r.delivered.Add(1)
		}
	}
	if ctx.Err() == nil {
		r.bad.Add(1)
	}
}
func TestSoakMixed(t *testing.T) {
	dur, e := time.ParseDuration(os.Getenv("HC_SOAK"))
	if e != nil || dur < 2*time.Minute || os.Getenv("HC_TEST_LIVE") != "yes" {
		t.Skip("requires separate explicit opt-in")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := newHub(ctx)
	start := time.Now()
	faultAt := start.Add(dur / 4)
	faultFor := 15 * time.Second
	h.run["vk"] = blackoutAdapter(h.run["vk"], faultAt, faultFor)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	apiServer := &api{hub: h, host: ln.Addr().String(), quit: cancel}
	server := &http.Server{Handler: apiServer, ReadHeaderTimeout: 4 * time.Second}
	defer server.Close()
	go server.Serve(ln)
	window, obs := &testReceiver{}, &testReceiver{}
	site := "http://" + ln.Addr().String()
	go window.read(ctx, site+"/events", false)
	go obs.read(ctx, site+"/obs-events?only=all", true)
	for tries := 0; tries < 100 && (window.alive.Load() == 0 || obs.alive.Load() == 0); tries++ {
		time.Sleep(20 * time.Millisecond)
	}
	if window.alive.Load() == 0 || obs.alive.Load() == 0 {
		t.Fatal("SSE receivers not connected")
	}
	tests := map[string]string{}
	for _, k := range sources {
		tests[k] = os.Getenv("HC_TEST_" + k)
		if tests[k] == "" {
			t.Fatal("missing test target")
		}
	}
	t.Logf("PID=%d start=%s duration=%s input=%v simulated=vk offset=%s blackout=%s", os.Getpid(), start.Format(time.RFC3339), dur, tests, dur/4, faultFor)
	if err = h.configure(tests, false); err != nil {
		t.Fatal(err)
	}
	wasDown := false
	restored := -1.0
	prev := ""
	sequence := ""
	peak := uint64(0)
	worstExchange := [3]int64{}
	nextLog := start.Add(30 * time.Second)
	bad := false
	check := time.NewTicker(500 * time.Millisecond)
	defer check.Stop()
	for now := range check.C {
		snap := h.snapshot(0, 0, false, false)
		sequence = ""
		for i, x := range snap.Channels {
			sequence += x.Key + "-" + x.Phase + " "
			if x.Phase == "online" && x.Exchange > 0 {
				worstExchange[i] = max(worstExchange[i], now.UnixMilli()-x.Exchange)
			}
			if x.Key == "vk" && now.After(faultAt) {
				if x.Phase != "online" {
					wasDown = true
				}
				if wasDown && x.Phase == "online" && restored < 0 {
					restored = now.Sub(faultAt.Add(faultFor)).Seconds()
					t.Logf("VK recovered in %.2fs after network restored", restored)
				}
			}
			if now.After(start.Add(30*time.Second)) && x.Key != "vk" && now.Before(faultAt.Add(faultFor)) && now.After(faultAt) && x.Phase != "online" {
				bad = true
			}
		}
		if now.Sub(start) > 30*time.Second && (now.UnixMilli()-window.alive.Load() > 25000 || now.UnixMilli()-obs.alive.Load() > 25000) {
			bad = true
		}
		if sequence != prev || now.After(nextLog) || now.Sub(start) >= dur {
			var stats runtime.MemStats
			runtime.ReadMemStats(&stats)
			peak = max(peak, stats.Alloc)
			if details := processSample(); details != "" {
				t.Logf("t=%.1fs %s", now.Sub(start).Seconds(), details)
			}
			t.Logf("t=%.1fs %s counters (Y,T,V)=%d,%d,%d dupSeen=%d,%d,%d recovered=%d,%d,%d retries=%d,%d,%d queue/%d recv=%d,%d bad=%d,%d heap=%.2fMiB goroutines=%d",
				now.Sub(start).Seconds(), sequence, snap.Channels[0].Count, snap.Channels[1].Count, snap.Channels[2].Count, snap.Channels[0].Skipped, snap.Channels[1].Skipped, snap.Channels[2].Skipped, snap.Channels[0].Recovered, snap.Channels[1].Recovered, snap.Channels[2].Recovered, snap.Channels[0].Retries, snap.Channels[1].Retries, snap.Channels[2].Retries, len(h.snapshot(0, 0, false, true).Lines), window.delivered.Load(), obs.delivered.Load(), window.bad.Load(), obs.bad.Load(), float64(stats.Alloc)/1048576, runtime.NumGoroutine())
			prev = sequence
			nextLog = now.Add(30 * time.Second)
		}
		if now.Sub(start) >= dur {
			// Stop only network producers, retaining both receivers until they have
			// consumed every line. This distinguishes UI delivery from platform loss.
			h.mu.Lock()
			for _, k := range sources {
				if f := h.slots[k].stop; f != nil {
					f()
				}
			}
			h.mu.Unlock()
			snap = h.snapshot(0, 0, false, false)
			for tries := 0; tries < 100 && (window.delivered.Load() < int64(snap.Head) || obs.delivered.Load() < int64(snap.Head)); tries++ {
				time.Sleep(25 * time.Millisecond)
			}
			t.Logf("final counts %d+%d+%d=%d delivered window=%d overlay=%d missing=%d/%d longest online time since server exchange (ms)=%v", snap.Channels[0].Count, snap.Channels[1].Count, snap.Channels[2].Count, snap.Head, window.delivered.Load(), obs.delivered.Load(), window.missing.Load(), obs.missing.Load(), worstExchange)
			if window.delivered.Load() != int64(snap.Head) || obs.delivered.Load() != int64(snap.Head) || window.missing.Load() != 0 || obs.missing.Load() != 0 {
				t.Error("one or more local deliveries missing")
			}
			t.Logf("Total %.1fs, heapSampleMax=%.2fMiB localMaxLag=%d,%dms; failover=%.2fs, silentProblems=%v", now.Sub(start).Seconds(), float64(peak)/1048576, window.lag.Load(), obs.lag.Load(), restored, bad)
			if bad || !wasDown || restored < 0 || restored > 60 || window.bad.Load()+obs.bad.Load() > 0 {
				t.Error("one or more health checks failed")
			}
			for _, x := range snap.Channels {
				if x.Count < 1 {
					t.Errorf("%s got no messages", x.Key)
				}
			}
			return
		}
	}
}
