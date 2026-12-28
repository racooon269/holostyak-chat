package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gorilla/websocket"
)

func fakeStream(t *testing.T, k string) (*Hub, *stream) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h := newHub(ctx)
	s := &stream{ctx: ctx, key: k, h: h, target: "fixture"}
	return h, s
}
func TestTargets(t *testing.T) {
	for _, c := range [][3]string{
		{"youtube", "https://www.youtube.com/watch?v=rFZHOHl-L8A&t=2", "rFZHOHl-L8A"},
		{"youtube", "https://youtu.be/rFZHOHl-L8A?si=abcdef", "rFZHOHl-L8A"},
		{"youtube", "www.youtube.com/live/0123456789A", "0123456789A"},
		{"youtube", "https://youtube.com/@Forest/live", "@Forest"},
		{"youtube", "@МойКанал", "@МойКанал"},
		{"twitch", "https://twitch.tv/Some_One?ref=123", "some_one"},
		{"vk", "https://live.vkvideo.ru/Jove/", "jove"},
		{"vk", "https://live.vkplay.ru/Xo1ostyak/?ref=ignored", "xo1ostyak"},
		{"youtube", "https://www.youtube.com/@Xo1ostyak", giftHandle},
		{"twitch", "https://www.twitch.tv/xo1ostyak", "xo1ostyak"},
	} {
		_, v, e := normalize(c[0], c[1])
		if e != nil || v != c[2] {
			t.Errorf("%v => %s %v", c, v, e)
		}
	}
	for _, raw := range []string{"https://localhost/a", "https://evil.twitch.tv/a", "https://guest@twitch.tv/channel", "https://twitch.tv:7777/name", "https://live.vkvideo.ru@x.invalid/u", "https://youtube.com.evil/watch?v=0123456789A", "a/b", "abc\r\nJOIN #other", "javascript:alert(1)", "https://localhost/", "/path"} {
		for _, k := range sources {
			if _, _, err := normalize(k, raw); err == nil {
				t.Errorf("%s unexpectedly accepted %s", k, raw)
			}
		}
	}
}
func TestWindowAndOverlay(t *testing.T) {
	h, s := fakeStream(t, "twitch")
	s.online("online")
	observer := h.subscribe()
	defer h.unsubscribe(observer)
	h.setStyle(Style{22, 6, 0, 66})
	for i := 0; i < 1000; i++ {
		s.publish(fmt.Sprint(i), "user", "<script>alert(1)</script>")
	}
	if len(observer) != 1 {
		t.Fatal("unbounded subscriber queue")
	}
	if s.publish("800", "user", "not new") {
		t.Fatal("duplicate id")
	}
	full := h.snapshot(0, 0, false, true)
	if len(full.Lines) != 300 || full.Lines[0].Seq != 701 || full.Channels[1].Count != 1000 || full.Channels[1].Skipped != 1 {
		t.Fatalf("queue or counters incorrect")
	}
	ss := h.snapshotFor(0, 0, true, true, "twitch")
	if len(ss.Lines) != 10 || len(ss.Channels) != 0 || ss.Demo {
		t.Fatal("overlay contains extra fields")
	}
	if len(h.snapshotFor(0, 0, true, true, "vk").Lines) != 0 {
		t.Fatal("filter leak")
	}
	if h.snapshot(h.epoch, 650, false, true).Reset == false {
		t.Fatal("missed slow receiver reset")
	}
	blob, _ := json.Marshal(ss)
	if strings.Contains(string(blob), "<script>") || strings.Contains(string(blob), "retryAt") {
		t.Fatal("unsafe output")
	}
	if len(h.snapshotFor(h.epoch, 970, true, true, "all").Lines) != 30 {
		t.Fatal("overlay burst truncated during normal delivery")
	}
	h.clear()
	if !h.snapshot(full.Epoch, full.Head, false, true).Reset {
		t.Fatal("old data")
	}
	if s.publish("800", "user", "not new") {
		t.Fatal("clearing must retain dedup")
	}
	if s.publish("", "a", "b") || s.publish("id", "a", " \n ") {
		t.Fatal("invalid")
	}
	if s.publish("8020", "a", "ok") == false || s.publish("8021", "a", "ok") == false {
		t.Fatal("same text is not the same message")
	}
	if safeText("abc\u202e123\nabc", 100) != "abc123 abc" || safeText("абв", 2) != "аб…" {
		t.Fatal("unicode handling")
	}
	var c cache
	for i := 0; i < 30000; i++ {
		c.add(fmt.Sprint(i))
	}
	if len(c.set) != seenLimit || len(c.order) != seenLimit || c.add("29990") {
		t.Fatal("cache size")
	}
}
func TestYTSwitchAndHistory(t *testing.T) {
	h, s := fakeStream(t, "youtube")
	sample := func(id string, ts int64) *ytFeed {
		data := fmt.Sprintf(`<script>window["ytInitialData"] = {"contents":{"liveChatRenderer":{"actions":[{"addChatItemAction":{"item":{"liveChatTextMessageRenderer":{"id":"%s","timestampUsec":"%d","authorName":{"simpleText":"Гость"},"message":{"runs":[{"text":"Маяк!"},{"emoji":{"emojiId":"🔥"}}]}}}}}],"continuations":[{"timedContinuationData":{"continuation":"page2","timeoutMs":8000}}]}}};</script>`, id, ts)
		feed, _, err := parseYTPage([]byte(data))
		if err != nil {
			t.Fatal(err)
		}
		if tok, timeout := feed.next(); tok != "page2" || timeout != 8*time.Second {
			t.Fatal("continuation")
		}
		return feed
	}
	s.acceptYT(sample("old", 100), true)
	if len(h.lines) != 0 {
		t.Fatal("history at startup")
	}
	s.acceptYT(sample("new", 101), false)
	s.acceptYT(sample("new", 101), true)
	s.acceptYT(sample("other", 102), true)
	if len(h.lines) != 2 || h.lines[0].Text != "Маяк!🔥" || h.slots["youtube"].Recovered != 1 {
		t.Error("wrong history")
	}
	if _, _, err := parseYTPage([]byte(`var ytInitialData = {"contents":{"liveChatRenderer":{"isReplay":true}}}`)); err == nil {
		t.Fatal("replay")
	}
	s.target = "abcdefghijk"
	if id, e := s.resolveYouTube(); e != nil || id != s.target {
		t.Fatal("explicit video switched")
	}
	owner := "UC1234567890123456789012"
	info := []byte(`var ytInitialData = {"contents":[{"channelRenderer":{"subscriberCountText":{"simpleText":"@Camp"},"channelId":"` + owner + `"}}]};`)
	if exactChannel(info, "@camp") != owner || exactChannel(info, "@cam") != "" {
		t.Fatal("false owner match")
	}
	entry := func(author, id string) string {
		return `{"videoRenderer":{"videoId":"` + id + `","ownerText":{"runs":[{"navigationEndpoint":{"browseEndpoint":{"browseId":"` + author + `"}}}]},"badges":[{"metadataBadgeRenderer":{"style":"BADGE_STYLE_TYPE_LIVE_NOW"}}]}}`
	}
	search := func(entries ...string) []byte {
		return []byte(`var ytInitialData = {"contents":[` + strings.Join(entries, ",") + `]}`)
	}
	recent := entry(owner, "bcdefghijkl")
	old := entry(owner, "abcdefghijk")
	foreign := entry("other", "xyzxyzxyzxy")
	if got, e := currentChoice(search(foreign, recent), owner, "abcdefghijk"); e != nil || got != "bcdefghijkl" {
		t.Fatal("could not move to next stream")
	}
	if got, e := currentChoice(search(foreign, old, recent), owner, "abcdefghijk"); e != nil || got != "abcdefghijk" {
		t.Fatal("ambiguous channel switched")
	}
	if _, e := currentChoice(search(old, foreign, recent), owner, ""); e == nil {
		t.Fatal("picked arbitrary stream")
	}
	if _, e := currentChoice(search(foreign), owner, ""); e == nil {
		t.Fatal("picked unrelated streamer")
	}
}
func TestVKData(t *testing.T) {
	for _, x := range []string{`{}`, `{"error":1}`, `{"id":123,"isPrivate":true,"data":[{"type":"smile"}]}`, `{"id":1,"isDeleted":true,"data":[{"type":"smile"}]}`, `{"id":"4","data":[{"type":"text","content":"notjson"}]}`} {
		if _, _, m := parseVK([]byte(x)); m != "" {
			t.Fatal("private/deleted/malformed")
		}
	}
	id, n, m := parseVK([]byte(`{"id":77777777,"author":{"nick":"fox"},"data":[{"type":"text","content":"[\"Привет!\",\"unstyled\",[]]"},{"type":"mention","displayName":"Alex"},{"type":"smile","name":"wave"}]}`))
	if id != "77777777" || n != "fox" || m != "Привет! @Alex :wave:" {
		t.Fatalf("parser: %s %s %s", id, n, m)
	}
	if vkAck(nil) || vkAck([]byte("null")) || !vkAck([]byte("{}")) {
		t.Fatal("ack")
	}
}
func TestLocalOnly(t *testing.T) {
	h, _ := fakeStream(t, "youtube")
	host := "127.0.0.1:17846"
	a := &api{h, host, func() {}}
	for _, check := range []struct {
		host, origin, hdr string
		want              int
	}{
		{"elsewhere.invalid", "http://" + host, "local", 403}, {host, "https://outside.invalid", "local", 403},
		{host, "", "local", 403}, {host, "http://" + host, "", 403}, {host, "http://" + host, "local", 200},
	} {
		rec := httptest.NewRecorder()
		rq := httptest.NewRequest("POST", "/api/command", strings.NewReader(`{"action":"stop"}`))
		rq.Host = check.host
		rq.Header.Set("Origin", check.origin)
		rq.Header.Set("Content-Type", "application/json")
		rq.Header.Set("X-Holostyak", check.hdr)
		a.ServeHTTP(rec, rq)
		if rec.Code != check.want {
			t.Errorf("want %d got %d", check.want, rec.Code)
		}
	}
}
func TestIRCDecode(t *testing.T) {
	f := parseIRC(`@display-name=Good\sUser;id=unique;room-id=11 :user!user@user.tmi.twitch.tv PRIVMSG #room :<a> :hello`)
	if f.name != "Good User" || f.id != "unique" || f.cmd != "PRIVMSG" || f.body != "<a> :hello" || f.channel != "#room" {
		t.Fatal(f)
	}
	if parseIRC(":tmi.twitch.tv RECONNECT").cmd != "RECONNECT" || parseIRC("PING :server").body != "server" {
		t.Fatal("control frames")
	}
}
func TestTwentyReconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(context.Background())
		defer stop()
		h := newHub(ctx)
		var calls, open, peak int
		h.run["twitch"] = func(s *stream) error {
			open++
			defer func() { open-- }()
			peak = max(peak, open)
			calls++
			s.online("ack")
			if calls > 1 {
				s.publish(fmt.Sprint(calls-1), "n", "same")
			}
			s.publish(fmt.Sprint(calls), "n", "same")
			if calls == 21 {
				<-s.ctx.Done()
				return s.ctx.Err()
			}
			return userError{"loopback reconnect", 0}
		}
		if err := h.configure(map[string]string{"twitch": "campfire"}, false); err != nil {
			t.Fatal(err)
		}
		time.Sleep(11 * time.Minute)
		synctest.Wait()
		st := h.snapshot(0, 0, false, false).Channels[1]
		if calls != 21 || peak != 1 || st.Count != 21 || st.Skipped != 20 || st.Retries != 20 {
			t.Fatalf("calls=%d peak=%d status=%+v", calls, peak, st)
		}
		if err := h.configure(map[string]string{"twitch": "campfire"}, true); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if peak != 1 {
			t.Error("parallel subscriptions")
		}
		stop()
		synctest.Wait()
	})
}
func TestFiveMinutesOffline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		h := newHub(ctx)
		start := time.Now()
		runner := func(s *stream) error {
			s.online("ready")
			for wait(s.ctx, time.Second) {
				s.publish(fmt.Sprint(time.Since(start)), "viewer", "message")
			}
			return s.ctx.Err()
		}
		h.run["vk"] = blackoutAdapter(runner, start.Add(3*time.Second), 5*time.Minute)
		h.run["youtube"] = runner
		h.run["twitch"] = runner
		if e := h.configure(map[string]string{"vk": "live", "youtube": "abcdefghijk", "twitch": "stream"}, false); e != nil {
			t.Fatal(e)
		}
		time.Sleep(302 * time.Second)
		synctest.Wait()
		s := h.snapshot(0, 0, false, false).Channels
		if s[0].Count < 300 || s[1].Count < 300 || s[2].Phase != "retry" || s[2].Count > 3 {
			t.Fatal("not isolated", s)
		}
		time.Sleep(35 * time.Second)
		synctest.Wait()
		s = h.snapshot(0, 0, false, false).Channels
		if s[2].Phase != "online" || s[2].Count < 4 {
			t.Fatal("no recovery", s)
		}
		cancel()
		synctest.Wait()
	})
}
func TestManualReconnectAndRetire(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		h := newHub(ctx)
		var seen []int64
		h.run["vk"] = func(s *stream) error {
			seen = append(seen, s.vkSince)
			s.online("ok")
			s.vkSince = 117
			s.publish(fmt.Sprint(len(seen)), "test", "message")
			<-s.ctx.Done()
			return s.ctx.Err()
		}
		change := func(value string, force bool) {
			if err := h.configure(map[string]string{"vk": value}, force); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		change("my_channel", false)
		change("my_channel", true)
		if len(seen) != 2 || seen[0] != 0 || seen[1] != 117 {
			t.Fatal("manual refresh discarded cursor")
		}
		change("", false)
		if len(h.snapshotFor(0, 0, true, true, "all").Lines) != 0 || len(h.snapshot(0, 0, false, true).Lines) != 2 {
			t.Fatal("manual disconnect did not retire on-air lines")
		}
		change("my_channel", false)
		if seen[2] != 0 || len(h.snapshotFor(0, 0, true, true, "vk").Lines) != 1 {
			t.Fatal("user-disabled gap was backfilled")
		}
		change("other", false)
		if seen[3] != 0 || len(h.snapshot(0, 0, false, true).Lines) != 1 {
			t.Fatal("wrong channel history")
		}
		cancel()
		synctest.Wait()
	})
}
func TestTwitchHalfOpen(t *testing.T) {
	limit, probe := 900*time.Millisecond, 200*time.Millisecond
	if os.Getenv("HC_REAL_DEADLINE") == "yes" {
		limit = 42 * time.Second
		probe = 15 * time.Second
	}
	var connections, joins, pong, probes atomic.Int64
	complete := make(chan struct{}, 1)
	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, e := upgrader.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer c.Close()
		n := connections.Add(1)
		for {
			_, b, e := c.ReadMessage()
			if e != nil {
				return
			}
			line := strings.TrimSpace(string(b))
			switch {
			case strings.HasPrefix(line, "NICK "):
				_ = c.WriteMessage(websocket.TextMessage, []byte(":tmi.twitch.tv 001 guest :hello\r\n"))
			case line == "JOIN #fixture":
				joins.Add(1)
				_ = c.WriteMessage(websocket.TextMessage, []byte("@room-id=123 :tmi.twitch.tv ROOMSTATE #fixture\r\nPING :test\r\n@id=1 :reader!u@x PRIVMSG #fixture :hello\r\n"))
				if n == 2 {
					_ = c.WriteMessage(websocket.TextMessage, []byte(":tmi.twitch.tv RECONNECT\r\n"))
				}
				if n >= 3 {
					_ = c.WriteMessage(websocket.TextMessage, []byte("@id=2 :reader!u@x PRIVMSG #fixture :new\r\n"))
					select {
					case complete <- struct{}{}:
					default:
					}
				}
			case line == "PONG :test":
				pong.Add(1)
			case strings.HasPrefix(line, "PING "):
				probes.Add(1)
				// The first connection deliberately stays open but never replies.
				if n > 1 {
					_ = c.WriteMessage(websocket.TextMessage, []byte(":tmi.twitch.tv PONG server :ok\r\n"))
				}
			}
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), limit+14*time.Second)
	defer cancel()
	h := newHub(ctx)
	h.run["twitch"] = func(s *stream) error { return twitchSession(s, "ws"+strings.TrimPrefix(srv.URL, "http"), probe, limit) }
	start := time.Now()
	_ = h.configure(map[string]string{"twitch": "fixture"}, false)
	select {
	case <-ctx.Done():
		t.Fatal("failed to notice silent stream")
	case <-complete:
	}
	for i := 0; i < 80 && h.snapshot(0, 0, false, false).Channels[1].Count != 2; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	st := h.snapshot(0, 0, false, false).Channels[1]
	t.Logf("elapsed=%s subscriptions=%d retries=%d delivered=%d duplicates suppressed=%d PING=%d PONG=%d", time.Since(start), joins.Load(), st.Retries, st.Count, st.Skipped, probes.Load(), pong.Load())
	if st.Count != 2 || st.Skipped != 2 || joins.Load() != 3 || probes.Load() < 1 || pong.Load() < 1 || st.Retries != 2 {
		t.Fatal("unexpected session state", st)
	}
}
