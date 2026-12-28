package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestGiftOwner(t *testing.T) {
	_, s := fakeStream(t, "youtube")
	s.target = "@xo1ostyak"
	original := httpGuest
	defer func() { httpGuest = original }()
	const active = "abc0011D222"
	const foreign = "bad9999abc2"
	const other = "UCGGFF4wXz9xBasvpDI0r_m2g"
	owner := giftOwner
	queries := 0
	httpGuest = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "www.youtube.com" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected target or credentials")
		}
		video := active
		if owner != giftOwner {
			video = foreign
		}
		content := fmt.Sprintf(`<link rel="canonical" href="https://www.youtube.com/watch?v=%s"> var ytInitialPlayerResponse = {"videoDetails":{"videoId":"%s","channelId":"%s"},"microformat":{"playerMicroformatRenderer":{"liveBroadcastDetails":{"isLiveNow":true}}}};`, video, video, owner)
		if r.URL.Path == "/results" {
			queries++
			content = fmt.Sprintf(`var ytInitialData = {"contents":[{"videoRenderer":{"videoId":"%s","ownerText":{"runs":[{"navigationEndpoint":{"browseEndpoint":{"browseId":"%s"}}}]},"badges":[{"metadataBadgeRenderer":{"style":"BADGE_STYLE_TYPE_LIVE_NOW"}}]}}]};`, active, giftOwner)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(content)), Header: make(http.Header)}, nil
	})}
	id, err := s.resolveYouTube()
	if err != nil || id != active || queries != 0 {
		t.Fatal("valid owner", id, err, queries)
	}
	owner = other
	id, err = s.resolveYouTube()
	if err != nil || id != active || queries != 1 {
		t.Fatal("wrong video from canonical", id, err, queries)
	}
	s.target = foreign
	if id, err = s.resolveYouTube(); err != nil || id != foreign || queries != 1 {
		t.Fatal("explicit video is not a preset")
	}
}
func TestGiftDefaults(t *testing.T) {
	b, e := os.ReadFile("web/gift.js")
	if e != nil {
		t.Fatal(e)
	}
	for _, value := range []string{giftHandle, "twitch:'xo1ostyak'", "vk:'xo1ostyak'"} {
		if !strings.Contains(string(b), value) {
			t.Fatal("wrong default", value)
		}
	}
	h := newHub(t.Context())
	s := h.snapshot(0, 0, false, true)
	if s.Demo || len(s.Lines) != 0 {
		t.Fatal("first launch is private")
	}
	for _, ch := range s.Channels {
		if ch.Target != "" || ch.Phase != "off" {
			t.Fatal("autoconnect")
		}
	}
	html, err := assets.ReadFile("web/obs.html")
	if err != nil || strings.Contains(string(html), "gift") {
		t.Fatal("the card must not be in the overlay")
	}
}
func TestVersionIsolation(t *testing.T) {
	for _, v := range []string{version, "1.0.0", "0.1.1", ""} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"session":"test","channels":[{},{},{}],"version":"%s"}`, v)
		}))
		got := localVersion(strings.TrimPrefix(srv.URL, "http://"))
		srv.Close()
		if got != v {
			t.Fatal("detected", got, "expected", v)
		}
	}
}
