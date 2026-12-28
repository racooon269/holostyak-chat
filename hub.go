package main

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	version      = "1.0.1"
	historyLimit = 300
	seenLimit    = 4096
)

var sources = []string{"youtube", "twitch", "vk"}

type Line struct {
	Seq    uint64 `json:"n"`
	Source string `json:"source"`
	Name   string `json:"author"`
	Text   string `json:"text"`
	At     int64  `json:"at"`
	Demo   bool   `json:"demo,omitempty"`
}

type Style struct {
	Size  int `json:"size"`
	Lines int `json:"lines"`
	Fade  int `json:"fade"`
	Shade int `json:"shade"`
}

var defaultStyle = Style{22, 6, 0, 66}

func (s Style) valid() bool {
	return s.Size >= 14 && s.Size <= 42 && s.Lines >= 1 && s.Lines <= 10 && s.Fade >= 0 && s.Fade <= 300 && s.Shade >= 0 && s.Shade <= 95
}

type Status struct {
	Key        string `json:"key"`
	Target     string `json:"target"`
	Phase      string `json:"phase"`
	Detail     string `json:"detail"`
	Count      uint64 `json:"count"`
	Last       int64  `json:"last"`
	Exchange   int64  `json:"exchange"`
	GapAt      int64  `json:"gapAt"`
	RestoredAt int64  `json:"restoredAt"`
	Reason     string `json:"reason"`
	Video      string `json:"video,omitempty"`
	Recovered  int    `json:"recovered"`
	RetryAt    int64  `json:"retryAt"`
	Retries    uint64 `json:"retries"`
	Skipped    uint64 `json:"skipped"`
}
type Snapshot struct {
	Session  string   `json:"session"`
	Version  string   `json:"version"`
	Channels []Status `json:"channels,omitempty"`
	Demo     bool     `json:"demo"`
	Config   Style    `json:"style"`
	Head     uint64   `json:"head"`
	Epoch    uint64   `json:"epoch"`
	Reset    bool     `json:"reset,omitempty"`
	Lines    []Line   `json:"lines,omitempty"`
}
type cache struct {
	set   map[string]bool
	order []string
	pos   int
}

func (c *cache) add(id string) bool {
	if id == "" || len(id) > 512 || c.set[id] {
		return false
	}
	if c.set == nil {
		c.set = make(map[string]bool)
	}
	if len(c.order) == seenLimit {
		delete(c.set, c.order[c.pos])
		c.order[c.pos] = id
		c.pos = (c.pos + 1) % seenLimit
	} else {
		c.order = append(c.order, id)
	}
	c.set[id] = true
	return true
}

type slot struct {
	Status
	gen           uint64
	stop          context.CancelFunc
	done          chan struct{}
	previous      string
	current       *stream
	hiddenThrough uint64 // a manual disconnect retires that source's on-air messages
	recent        cache
}

type Hub struct {
	mu        sync.Mutex
	ctx       context.Context
	slots     map[string]*slot
	lines     []Line
	head      uint64
	epoch     uint64
	demo      bool
	demoIndex int
	watchers  map[chan struct{}]struct{}
	style     Style
	session   string
	run       map[string]runner
}
type stream struct {
	h         *Hub
	ctx       context.Context
	key       string
	gen       uint64
	target    string
	lastReady time.Time
	// Only the source goroutine accesses these fields.
	ytReady  bool
	ytNewest int64
	ytID     string
	ytOwner  string
	vkSince  int64
	vkStream string
}
type runner func(*stream) error

func newHub(ctx context.Context) *Hub {
	h := &Hub{ctx: ctx, slots: map[string]*slot{}, watchers: map[chan struct{}]struct{}{}, style: defaultStyle, epoch: 1, session: fmt.Sprint(time.Now().UnixNano()), run: map[string]runner{"youtube": youtube, "twitch": twitch, "vk": vk}}
	for _, n := range sources {
		h.slots[n] = &slot{Status: Status{Key: n, Phase: "off"}}
	}
	return h
}

// One pending notification per tab. A slow tab catches up from the ring,
// never accumulating its own unbounded message queue.
func (h *Hub) subscribe() chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.watchers) >= 24 {
		return nil
	}
	ch := make(chan struct{}, 1)
	h.watchers[ch] = struct{}{}
	ch <- struct{}{}
	return ch
}
func (h *Hub) unsubscribe(ch chan struct{}) {
	h.mu.Lock()
	delete(h.watchers, ch)
	h.mu.Unlock()
}
func (h *Hub) changed() {
	for ch := range h.watchers {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
func (h *Hub) snapshot(epoch, after uint64, obs, withLines bool) Snapshot {
	return h.snapshotFor(epoch, after, obs, withLines, "all")
}
func (h *Hub) snapshotFor(epoch, after uint64, obs, withLines bool, only string) Snapshot {
	h.mu.Lock()
	defer h.mu.Unlock()
	x := Snapshot{Session: h.session, Version: version, Demo: h.demo, Config: h.style, Epoch: h.epoch, Head: h.head}
	if !obs {
		for _, src := range sources {
			x.Channels = append(x.Channels, h.slots[src].Status)
		}
	}
	if !withLines {
		return x
	}
	x.Reset = epoch != h.epoch || after > h.head || len(h.lines) > 0 && after+1 < h.lines[0].Seq
	a := h.lines
	if obs {
		// Filter before trimming. Never send another site's messages, demo,
		// input addresses or diagnostics to a single-platform overlay.
		tail := make([]Line, 0, 10)
		for i := len(a) - 1; i >= 0; i-- {
			if (x.Reset && len(tail) >= 10) || (!x.Reset && a[i].Seq <= after) {
				break
			}
			if !a[i].Demo && a[i].Seq > h.slots[a[i].Source].hiddenThrough && (only == "all" || only == a[i].Source) {
				tail = append(tail, a[i])
			}
		}
		for l, r := 0, len(tail)-1; l < r; l, r = l+1, r-1 {
			tail[l], tail[r] = tail[r], tail[l]
		}
		a = tail
		x.Demo = false
	}
	if !x.Reset {
		for len(a) > 0 && a[0].Seq <= after {
			a = a[1:]
		}
	}
	x.Lines = append([]Line(nil), a...)
	return x
}
func safeText(s string, limit int) string {
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= limit {
			b.WriteRune('…')
			break
		}
		if r == '\n' || r == '\r' || r == '\t' || r == '\u2028' || r == '\u2029' {
			r = ' '
		}
		if unicode.IsControl(r) || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 || r == 0x200b || r == 0xfeff {
			continue
		}
		b.WriteRune(r)
		count++
	}
	return strings.TrimSpace(b.String())
}
func (h *Hub) appendLine(source, author, text string, demo bool, at int64) {
	h.head++
	m := Line{h.head, source, author, text, at, demo}
	if len(h.lines) == historyLimit {
		copy(h.lines, h.lines[1:])
		h.lines[len(h.lines)-1] = m
	} else {
		h.lines = append(h.lines, m)
	}
}
func (s *stream) publish(id, name, msg string) bool {
	text := safeText(msg, 650)
	if text == "" || id == "" || len(id) > 512 {
		return false
	}
	name = safeText(name, 64)
	if name == "" {
		name = "Зритель"
	}
	h := s.h
	h.mu.Lock()
	defer h.mu.Unlock()
	x := h.slots[s.key]
	if x.gen != s.gen || s.ctx.Err() != nil {
		return false
	}
	if !x.recent.add(id) {
		x.Skipped++
		return false
	}
	x.Count++
	x.Last = time.Now().UnixMilli()
	x.Exchange = x.Last
	h.appendLine(s.key, name, text, false, x.Last)
	h.changed()
	return true
}
func (s *stream) status(phase, detail string, in time.Duration) {
	h := s.h
	h.mu.Lock()
	defer h.mu.Unlock()
	x := h.slots[s.key]
	if x.gen != s.gen || s.ctx.Err() != nil {
		return
	}
	x.Phase = phase
	x.Detail = detail
	x.RetryAt = 0
	if in > 0 {
		x.RetryAt = time.Now().Add(in).UnixMilli()
		x.Retries++
		x.Reason = detail
		if !s.lastReady.IsZero() {
			x.GapAt = time.Now().UnixMilli()
		}
	}
	if phase == "online" {
		s.lastReady = time.Now()
		x.Exchange = s.lastReady.UnixMilli()
		if s.ytID != "" {
			if x.Video != "" && x.Video != s.ytID {
				x.hiddenThrough = h.head
				h.epoch++
				x.GapAt = x.Exchange
				x.Reason = "Открыт новый эфир YouTube"
			}
			x.Video = s.ytID
		}
		if x.GapAt != 0 {
			x.RestoredAt = x.Exchange
		}
	}
	h.changed()
}
func (s *stream) online(detail string) { s.status("online", detail, 0) }
func (s *stream) exchange() {
	h := s.h
	h.mu.Lock()
	defer h.mu.Unlock()
	x := h.slots[s.key]
	if x.gen != s.gen || s.ctx.Err() != nil || x.Phase != "online" {
		return
	}
	now := time.Now().UnixMilli()
	if now-x.Exchange >= 1000 {
		x.Exchange = now
		h.changed()
	}
}
func (s *stream) recovered(n int) {
	h := s.h
	h.mu.Lock()
	defer h.mu.Unlock()
	x := h.slots[s.key]
	if x.gen == s.gen && s.ctx.Err() == nil && n > 0 {
		x.Recovered += n
		h.changed()
	}
}

func (h *Hub) resetLocked() {
	h.epoch++
	h.lines = nil
}
func (h *Hub) configure(request map[string]string, force bool) error {
	// Validate every target before changing any connection.
	normalized := map[string]string{}
	for key, v := range request {
		kind, val, err := normalize(key, v)
		if err != nil {
			return err
		}
		normalized[kind] = val
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx.Err() != nil {
		return errors.New("Приложение закрывается")
	}
	for _, key := range sources {
		target, present := normalized[key]
		if !present {
			continue
		}
		x := h.slots[key]
		if target == x.Target && !force {
			continue
		}
		if x.stop != nil {
			x.stop()
			x.stop = nil
		}
		x.gen++
		if target == "" {
			if x.Target != "" {
				x.hiddenThrough = h.head
				h.epoch++
			}
			x.Phase = "off"
			x.current = nil
			x.Target = ""
			x.Detail = ""
			x.RetryAt = 0
			continue
		}
		if h.demo {
			h.demo = false
			h.resetLocked()
		}
		if x.previous != target {
			// Prevent messages from an old channel appearing under a new name.
			kept := make([]Line, 0, len(h.lines))
			for _, l := range h.lines {
				if l.Source != key {
					kept = append(kept, l)
				}
			}
			if len(kept) != len(h.lines) {
				h.lines = kept
				h.epoch++
			}
			x.Status = Status{Key: key, Target: target}
			x.recent = cache{}
			x.current = nil
			x.previous = target
		} else if x.Exchange != 0 {
			x.GapAt = time.Now().UnixMilli()
			x.Reason = "Возобновление вручную"
		}
		x.Phase = "connecting"
		x.Detail = "Подключаемся"
		x.RetryAt = 0
		ctx, stop := context.WithCancel(h.ctx)
		x.stop = stop
		s := &stream{h: h, ctx: ctx, key: key, gen: x.gen, target: target}
		prior := x.done
		previous := x.current
		x.current = s
		done := make(chan struct{})
		x.done = done
		run := h.run[key]
		go func() {
			defer close(done)
			if prior != nil {
				<-prior
			}
			// A forced reconnect to the same active channel preserves history
			// cursors. A deliberate disconnect leaves no cursor to backfill.
			if previous != nil {
				s.ytReady, s.ytNewest, s.ytID, s.ytOwner = previous.ytReady, previous.ytNewest, previous.ytID, previous.ytOwner
				s.vkSince, s.vkStream = previous.vkSince, previous.vkStream
			}
			s.loop(run)
		}()
	}
	h.changed()
	return nil
}
func (h *Hub) setStyle(st Style) error {
	if !st.valid() {
		return errors.New("Проверьте размер и время показа")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.style != st {
		h.style = st
		h.changed()
	}
	return nil
}
func (h *Hub) clear() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.resetLocked()
	h.changed()
}

type userError struct {
	detail string
	delay  time.Duration
}

func (e userError) Error() string    { return e.detail }
func pauseError(reason string) error { return userError{reason, time.Minute} }
func describeError(err error) (string, time.Duration) {
	var u userError
	if errors.As(err, &u) {
		return u.detail, u.delay
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout() {
		return "Площадка не ответила вовремя", 0
	}
	return "Связь с площадкой прервалась", 0
}
func wait(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
func (s *stream) attempt(fn runner) (err error) {
	defer func() {
		if recover() != nil {
			err = userError{"Неожиданный формат ответа", 10 * time.Second}
		}
	}()
	return fn(s)
}

var retrySteps = []time.Duration{time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 20 * time.Second, 30 * time.Second}

func (s *stream) loop(fn runner) {
	attempt := 0
	for s.ctx.Err() == nil {
		s.lastReady = time.Time{}
		err := s.attempt(fn)
		if s.ctx.Err() != nil {
			return
		}
		if !s.lastReady.IsZero() && time.Since(s.lastReady) > 25*time.Second {
			attempt = 0
		}
		detail, minDelay := describeError(err)
		delay := max(minDelay, retrySteps[attempt]) + time.Duration(rand.IntN(401))*time.Millisecond
		s.status("retry", detail, delay)
		if !wait(s.ctx, delay) {
			return
		}
		attempt = min(attempt+1, len(retrySteps)-1)
		s.status("connecting", "Восстанавливаем связь", 0)
	}
}
