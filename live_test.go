package main

import (
	"context"
	"os"
	"testing"
	"time"
)

// Explicit opt-in only. No chat text, names, credentials or message IDs
// are written to the test output. The normal test suite is fully offline.
func TestGuestInputs(t *testing.T) {
	if os.Getenv("HC_TEST_LIVE") != "yes" {
		t.Skip("requires explicit opt-in")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 65*time.Second)
	defer cancel()
	h := newHub(ctx)
	active := map[string]string{}
	for _, name := range sources {
		if slug := os.Getenv("HC_TEST_" + name); slug != "" {
			active[name] = slug
		}
	}
	if len(active) == 0 {
		t.Fatal("no testing channels")
	}
	if err := h.configure(active, false); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for ctx.Err() == nil {
		wait(ctx, 3*time.Second)
		snap := h.snapshot(0, 0, false, false)
		good := 0
		for _, cs := range snap.Channels {
			if cs.Phase == "off" {
				continue
			}
			t.Logf("t=%.0fs %s %s phase=%s count=%d dup=%d retries=%d %s", time.Since(start).Seconds(), cs.Key, cs.Target, cs.Phase, cs.Count, cs.Skipped, cs.Retries, cs.Detail)
			if cs.Phase == "online" && cs.Count >= 2 {
				good++
			}
		}
		if good == len(active) {
			return
		}
	}
	t.Error("not enough public messages in testing window")
}
