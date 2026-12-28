package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"testing/synctest"
	"time"
)

// An accelerated, fully offline test of bounded state over a long stream.
// The virtual clock does not predict physical CPU use or network reliability.
func TestLongVirtualPlayback(t *testing.T) {
	if os.Getenv("HC_LONG_MODEL") != "yes" {
		t.Skip("long virtual playback is opt-in")
	}
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(context.Background())
		defer stop()
		h := newHub(ctx)
		start := time.Now()
		notifications := h.subscribe()
		defer h.unsubscribe(notifications)
		var unique, extra, attempts, open, peak [3]int
		for i, key := range sources {
			h.run[key] = func(s *stream) error {
				open[i]++
				peak[i] = max(peak[i], open[i])
				defer func() { open[i]-- }()
				attempts[i]++
				s.online("model")
				if unique[i] != 0 {
					s.publish(fmt.Sprint(unique[i]), "test", "missed acknowledgement")
					extra[i]++
				}
				until := time.Now().Add((time.Duration(i) + 1) * 33 * time.Minute)
				for wait(s.ctx, []time.Duration{120 * time.Millisecond, 180 * time.Millisecond, 300 * time.Millisecond}[i]) {
					unique[i]++
					key := fmt.Sprint(unique[i])
					if !s.publish(key, "test", "Лес и горы 👋") {
						return userError{"publish failed", 0}
					}
					if unique[i]%50 == 0 {
						s.publish(key, "test", "retry")
						extra[i]++
					}
					if time.Now().After(until) {
						return userError{"test disconnect", 0}
					}
				}
				return s.ctx.Err()
			}
		}
		if e := h.configure(map[string]string{"youtube": "abcdefghijk", "twitch": "campfire", "vk": "stream"}, false); e != nil {
			t.Fatal(e)
		}
		var epoch, head uint64
		for step := 1; step <= 12*60*30; step++ {
			time.Sleep(2 * time.Second)
			synctest.Wait()
			if len(notifications) != 1 {
				t.Fatal("unbounded wake queue")
			}
			<-notifications
			x := h.snapshot(epoch, head, false, true)
			onAir := h.snapshotFor(epoch, head, true, true, "all")
			if step > 1 && (len(onAir.Lines) != len(x.Lines) || x.Reset || onAir.Reset) {
				t.Fatal("unexpected lag or missing batch")
			}
			for _, l := range x.Lines {
				head++
				if l.Seq != head || l.Demo {
					t.Fatal("duplicate or gap", l.Seq, head)
				}
			}
			epoch = x.Epoch
			if step%1800 == 0 {
				full := h.snapshot(0, 0, false, true)
				h.mu.Lock()
				for i, k := range sources {
					entry := h.slots[k]
					if entry.Count != uint64(unique[i]) || entry.Skipped != uint64(extra[i]) || len(entry.recent.set) != seenLimit || len(entry.recent.order) != seenLimit || peak[i] != 1 {
						t.Error("bounded state or overlap", k, entry.Count, entry.Skipped)
					}
				}
				h.mu.Unlock()
				if len(full.Lines) != historyLimit || head != full.Head || uint64(unique[0]+unique[1]+unique[2]) != head {
					t.Fatal("invalid history/counts")
				}
				if step%3600 == 0 {
					t.Logf("virtual %s accepted=%d repeats=%d attempts=%v queue=%d independent peak=%v", time.Since(start), head, extra[0]+extra[1]+extra[2], attempts, len(full.Lines), peak)
				}
			}
		}
		stop()
		synctest.Wait()
		if open != [3]int{} || head < 740000 {
			t.Fatal("unexpected totals or active subscriptions", open, head)
		}
	})
}
