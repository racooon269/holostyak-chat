package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestLocalBlackoutRealClock(t *testing.T) {
	if os.Getenv("HC_REAL_OUTAGE") != "yes" {
		t.Skip("five-minute local wall-clock test requires opt-in")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 385*time.Second)
	defer cancel()
	h := newHub(ctx)
	start := time.Now()
	fn := func(s *stream) error {
		s.online("model ack")
		for wait(s.ctx, 400*time.Millisecond) {
			s.publish(fmt.Sprint(time.Since(start)), "viewer", "message")
		}
		return s.ctx.Err()
	}
	outageAt := start.Add(5 * time.Second)
	back := outageAt.Add(5 * time.Minute)
	h.run["youtube"] = fn
	h.run["twitch"] = fn
	h.run["vk"] = blackoutAdapter(fn, outageAt, 5*time.Minute)
	if err := h.configure(map[string]string{"youtube": "abcdefghijk", "twitch": "campfire", "vk": "forest"}, false); err != nil {
		t.Fatal(err)
	}
	prev := ""
	dropped, ready := false, false
	for wait(ctx, 250*time.Millisecond) {
		snap := h.snapshot(0, 0, false, false)
		now := time.Now()
		c := snap.Channels[2]
		if now.Sub(start) > time.Second && (snap.Channels[0].Phase != "online" || snap.Channels[1].Phase != "online") {
			t.Fatal("unaffected test sources failed")
		}
		if c.Phase != prev {
			t.Logf("t=%.2fs phase=%s tries=%d total=%d,%d,%d", now.Sub(start).Seconds(), c.Phase, c.Retries, snap.Channels[0].Count, snap.Channels[1].Count, c.Count)
			prev = c.Phase
		}
		if now.Before(outageAt) && c.Phase == "online" {
			ready = true
		}
		if now.After(outageAt) && now.Before(back) && c.Phase == "retry" {
			dropped = true
		}
		if now.After(back) && dropped && ready && c.Phase == "online" && c.Last > back.UnixMilli() {
			if now.Sub(back) > time.Minute || snap.Channels[0].Count < 500 || snap.Channels[1].Count < 500 || c.GapAt == 0 || len(h.snapshot(0, 0, false, true).Lines) != 300 {
				t.Fatal("failure isolation or recovery outside target")
			}
			t.Logf("returned in %.2fs after a real 300s simulated outage, head=%d, history=300", now.Sub(back).Seconds(), snap.Head)
			return
		}
	}
	t.Fatal("failed to resume")
}
