package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/gorilla/websocket"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestHandleRefresh(t *testing.T) {
	h, s := fakeStream(t, "youtube")
	owner := "UC1234567890123456789012"
	s.target = "@MyCamp"
	s.ytOwner = owner
	s.ytID = "abcdefghijk"
	s.online("A")
	s.publish("id1", "test", "old")
	original := httpGuest
	t.Cleanup(func() { httpGuest = original })
	n := 0
	nextID := "bcdefghijkl"
	httpGuest = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "www.youtube.com" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected target or credentials")
		}
		n++
		var content string
		if r.URL.Path == "/results" {
			content = fmt.Sprintf(`var ytInitialData = {"contents":[{"videoRenderer":{"videoId":"%s","ownerText":{"runs":[{"navigationEndpoint":{"browseEndpoint":{"browseId":"%s"}}}]},"badges":[{"metadataBadgeRenderer":{"style":"BADGE_STYLE_TYPE_LIVE_NOW"}}]}}]}`, nextID, owner)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(content)), Header: make(http.Header)}, nil
	})}
	due := time.Time{}
	if err := s.checkCurrentVideo(&due); err == nil || n != 2 {
		t.Fatal("undetected channel transition", err, n)
	}
	if err := s.checkCurrentVideo(&due); err != nil || n != 2 {
		t.Fatal("recheck repeated immediately")
	}
	id, e := s.resolveYouTube()
	if e != nil || id != nextID {
		t.Fatal("bad channel refresh", id, e)
	}
	s.ytID = id
	s.online("B")
	s.publish("id2", "test", "new")
	snap := h.snapshotFor(0, 0, true, true, "youtube")
	if len(snap.Lines) != 1 || snap.Lines[0].Text != "new" {
		t.Fatal("stale previous broadcast on air")
	}
	n = 0
	s.target = "abcdefghijk"
	due = time.Time{}
	if e := s.checkCurrentVideo(&due); e != nil || n != 0 {
		t.Fatal("pinned video must not be changed")
	}
}

func TestPlatformBoundaries(t *testing.T) {
	old := httpGuest
	defer func() { httpGuest = old }()
	calls := 0
	httpGuest = &http.Client{CheckRedirect: old.CheckRedirect, Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("credentials")
		}
		switch r.URL.Path {
		case "/rate":
			return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": []string{"245"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		case "/redirect":
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://remote.invalid/path"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("way too much data"))}, nil
	})}
	for _, url := range []string{"http://www.youtube.com/a", "https://api.live.vkvideo.ru.invalid/a", "https://127.0.0.1/x"} {
		if _, err := fetch(context.Background(), url, nil, "", 888); err == nil {
			t.Fatal("external target allowed")
		}
	}
	if calls != 0 {
		t.Fatal("request sent")
	}
	_, err := fetch(context.Background(), ytBase+"/rate", nil, "", 100)
	if _, d := describeError(err); d != 245*time.Second {
		t.Fatal("retry-after")
	}
	_, err = fetch(context.Background(), "https://api.live.vkvideo.ru/redirect", nil, "", 100)
	if !errors.Is(err, errDirect) || calls != 2 {
		t.Fatal("unexpected redirect", calls, err)
	}
	if _, err := fetch(context.Background(), ytBase+"/long", nil, "", 3); err == nil {
		t.Fatal("limit")
	}
}

func TestVKSubscription(t *testing.T) {
	for _, mode := range []string{"reject", "timeout", "fallback", "unsubscribe", "disconnect"} {
		t.Run(mode, func(t *testing.T) {
			h, s := fakeStream(t, "vk")
			partner := make(chan error, 1)
			serve := func(c *websocket.Conn) error {
				defer c.Close()
				c.SetReadDeadline(time.Now().Add(4 * time.Second))
				send := func(data string) error { return c.WriteMessage(websocket.TextMessage, []byte(data)) }
				if e := send(`{"id":1,"connect":{"client":"test"}}`); e != nil {
					return e
				}
				_, b, err := c.ReadMessage()
				if err != nil || !strings.Contains(string(b), `"channel":"public-chat:234"`) {
					return fmt.Errorf("no first subscription: %s %v", b, err)
				}
				if h.snapshot(0, 0, false, false).Channels[2].Phase == "online" {
					return errors.New("online before ack")
				}
				topic := "public-chat:234"
				id := 2
				if mode == "fallback" || mode == "reject" {
					if e := send(`{"id":2,"error":{"code":103}}`); e != nil {
						return e
					}
					if mode == "reject" {
						return nil
					}
					_, b, err = c.ReadMessage()
					if err != nil || !strings.Contains(string(b), `"channel":"channel-chat:234"`) {
						return errors.New("bad fallback")
					}
					topic = "channel-chat:234"
					id = 3
				}
				if e := send(fmt.Sprintf(`{"id":%d,"subscribe":{}}`+"\n{}", id)); e != nil {
					return e
				}
				_, b, err = c.ReadMessage()
				if err != nil || string(b) != "{}" {
					return errors.New("missing VK pong")
				}
				msg := fmt.Sprintf(`{"push":{"channel":"%s","pub":{"data":{"type":"message","data":{"id":7313,"createdAt":%d,"author":{"nick":"Fox"},"data":[{"type":"text","content":"[\"Привет!\", \"unstyled\", []]"}]}}}}}`, topic, time.Now().Unix())
				if e := send(msg + "\n" + msg); e != nil {
					return e
				}
				if mode == "timeout" {
					_, _, _ = c.ReadMessage()
					return nil
				}
				if mode == "disconnect" {
					return send(`{"push":{"disconnect":{"code":3000}}}`)
				}
				return send(fmt.Sprintf(`{"push":{"channel":"%s","unsubscribe":{"code":2500}}}`, topic))
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				up := websocket.Upgrader{}
				c, e := up.Upgrade(w, r, nil)
				if e != nil {
					partner <- e
					return
				}
				partner <- serve(c)
			}))
			defer srv.Close()
			c, done, e := openSocket(s.ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), "")
			if e != nil {
				t.Fatal(e)
			}
			live := vkLive{ID: "stream"}
			if mode == "fallback" {
				live.WSChatChannel = "channel-chat:234"
			}
			e = receiveVK(s, c, "", "234", live, 480*time.Millisecond)
			done()
			if err := <-partner; err != nil {
				t.Fatal(err)
			}
			if e == nil {
				t.Fatal("ended without reason")
			}
			summary := h.snapshot(0, 0, false, true)
			if mode == "reject" {
				if summary.Channels[2].Phase == "online" || len(summary.Lines) > 0 {
					t.Fatal("unconfirmed subscription activated")
				}
				return
			}
			if mode == "timeout" {
				var ne net.Error
				if !errors.As(e, &ne) || !ne.Timeout() {
					t.Fatal("missing timeout", e)
				}
			}
			if len(summary.Lines) != 1 || summary.Lines[0].Text != "Привет!" || summary.Channels[2].Skipped != 1 {
				t.Fatal("wrong delivery", len(summary.Lines), e)
			}
			if mode == "unsubscribe" && !strings.Contains(e.Error(), "подписку") {
				t.Fatal(e)
			}
			if mode == "disconnect" && !strings.Contains(e.Error(), "сессию") {
				t.Fatal(e)
			}
		})
	}
}
