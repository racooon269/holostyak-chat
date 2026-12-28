package main

import (
	"bytes"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

var ytChannelCode = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)

// The gift profile follows the public channel, never a particular recording.
// Verify the immutable owner even when a handle is renamed or re-assigned.
const giftHandle = "@Xo1ostyak"
const giftOwner = "UCPBF4wXz9xBasvpDI0r_m2g"

var ytInitialPlayer = regexp.MustCompile(`(?:window\["ytInitialPlayerResponse"\]|(?:var\s+)?ytInitialPlayerResponse)\s*=\s*`)

func ownedBroadcast(b []byte, video, owner string) bool {
	loc := ytInitialPlayer.FindIndex(b)
	if loc == nil {
		return false
	}
	var response struct {
		VideoDetails struct{ ChannelID, VideoID string }
		Microformat  struct {
			PlayerMicroformatRenderer struct{ LiveBroadcastDetails struct{ IsLiveNow bool } }
		}
	}
	if json.NewDecoder(bytes.NewReader(b[loc[1]:])).Decode(&response) != nil {
		return false
	}
	return response.VideoDetails.ChannelID == owner && response.VideoDetails.VideoID == video &&
		response.Microformat.PlayerMicroformatRenderer.LiveBroadcastDetails.IsLiveNow
}

// When /@name/live has no canonical video, match the exact public handle,
// then the owner ID. A search result by title alone is never sufficient.
func visitYT(b []byte, fn func(map[string]any)) {
	m := ytInitial.FindIndex(b)
	if m == nil {
		return
	}
	var init struct{ Contents any }
	if json.NewDecoder(bytes.NewReader(b[m[1]:])).Decode(&init) != nil {
		return
	}
	var walk func(any, int)
	walk = func(x any, depth int) {
		if depth > 40 {
			return
		}
		switch v := x.(type) {
		case map[string]any:
			fn(v)
			for _, item := range v {
				walk(item, depth+1)
			}
		case []any:
			for _, item := range v {
				walk(item, depth+1)
			}
		}
	}
	walk(init.Contents, 0)
}
func nested(x any, parts ...string) string {
	for _, part := range parts {
		obj, _ := x.(map[string]any)
		x = obj[part]
	}
	val, _ := x.(string)
	return val
}
func exactChannel(b []byte, handle string) string {
	var id string
	visitYT(b, func(i map[string]any) {
		ch, ok := i["channelRenderer"]
		if !ok {
			return
		}
		text := nested(ch, "subscriberCountText", "simpleText")
		if strings.EqualFold(text, handle) && ytChannelCode.MatchString(nested(ch, "channelId")) {
			id = nested(ch, "channelId")
		}
	})
	return id
}
func currentChoice(b []byte, owner, previous string) (string, error) {
	ids := map[string]bool{}
	visitYT(b, func(i map[string]any) {
		video, ok := i["videoRenderer"].(map[string]any)
		if !ok {
			return
		}
		id := nested(video, "videoId")
		if !ytCode.MatchString(id) {
			return
		}
		badges, _ := video["badges"].([]any)
		live := false
		for _, badge := range badges {
			if nested(badge, "metadataBadgeRenderer", "style") == "BADGE_STYLE_TYPE_LIVE_NOW" {
				live = true
			}
		}
		if !live {
			return
		}
		ownerText, _ := video["ownerText"].(map[string]any)
		runs, _ := ownerText["runs"].([]any)
		for _, r := range runs {
			if owner != "" && nested(r, "navigationEndpoint", "browseEndpoint", "browseId") == owner {
				ids[id] = true
			}
		}
	})
	if ids[previous] {
		return previous, nil
	}
	if len(ids) > 1 {
		return "", pauseError("Несколько эфиров. Вставьте ссылку на нужный")
	}
	for id := range ids {
		return id, nil
	}
	return "", pauseError("Открытый эфир не найден. Проверьте ссылку")
}
func (s *stream) findLiveByHandle() (string, error) {
	q := ytBase + "/results?search_query=" + url.QueryEscape(s.target)
	if s.ytOwner == "" {
		b, err := fetch(s.ctx, q+"&sp=EgIQAg%253D%253D", nil, "", 6<<20)
		if err != nil {
			return "", err
		}
		s.ytOwner = exactChannel(b, s.target)
		if s.ytOwner == "" {
			return "", pauseError("Не удалось определить канал. Вставьте ссылку на эфир")
		}
	}
	b, err := fetch(s.ctx, q+"+live", nil, "", 6<<20)
	if err != nil {
		return "", err
	}
	return currentChoice(b, s.ytOwner, s.ytID)
}
