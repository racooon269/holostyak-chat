package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const ytBase = "https://www.youtube.com"

var (
	ytInitial   = regexp.MustCompile(`(?:window\["ytInitialData"\]|(?:var\s+)?ytInitialData)\s*=\s*`)
	ytVersion   = regexp.MustCompile(`"INNERTUBE_CLIENT_VERSION"\s*:\s*"([\w.]{3,70})"`)
	ytCanonical = regexp.MustCompile(`<link\s+rel="canonical"\s+href="https://www\.youtube\.com/watch\?v=([a-zA-Z0-9_-]{11})"`)
)

type ytChunk struct {
	Text  string
	Emoji *struct {
		Shortcuts     []string
		EmojiID       string
		IsCustomEmoji bool
		Accessibility struct{ AccessibilityData struct{ Label string } }
	}
}
type ytText struct {
	SimpleText string
	Runs       []ytChunk
}

func (v ytText) plain() string {
	if v.SimpleText != "" {
		return v.SimpleText
	}
	var b strings.Builder
	for _, part := range v.Runs {
		if b.Len() > 4200 {
			break
		}
		if part.Text != "" {
			b.WriteString(part.Text)
		} else if e := part.Emoji; e != nil {
			switch {
			case !e.IsCustomEmoji && e.EmojiID != "":
				b.WriteString(e.EmojiID)
			case len(e.Shortcuts) > 0:
				b.WriteString(e.Shortcuts[0])
			case e.Accessibility.AccessibilityData.Label != "":
				b.WriteString(":" + e.Accessibility.AccessibilityData.Label + ":")
			default:
				b.WriteString("•")
			}
		}
	}
	return b.String()
}

type ytRow struct {
	ID            string
	TimestampUsec json.Number
	AuthorName    ytText
	Message       ytText
}
type ytData struct {
	Continuation string
	TimeoutMs    int
}
type ytCont struct{ InvalidationContinuationData, TimedContinuationData, ReloadContinuationData ytData }
type ytMenuItem struct {
	Title        string
	Selected     bool
	Continuation ytCont
}
type ytFeed struct {
	IsReplay bool
	Header   struct {
		LiveChatHeaderRenderer struct {
			ViewSelector struct {
				SortFilterSubMenuRenderer struct{ SubMenuItems []ytMenuItem }
			}
		}
	}
	Continuations []ytCont
	Actions       []struct {
		AddChatItemAction *struct {
			Item struct{ LiveChatTextMessageRenderer *ytRow }
		}
	}
}

func (y *ytFeed) liveMenu() string {
	for _, item := range y.Header.LiveChatHeaderRenderer.ViewSelector.SortFilterSubMenuRenderer.SubMenuItems {
		if !item.Selected && strings.EqualFold(item.Title, "Live chat") {
			return item.Continuation.ReloadContinuationData.Continuation
		}
	}
	return ""
}
func (y *ytFeed) next() (string, time.Duration) {
	for _, c := range y.Continuations {
		for _, n := range []ytData{c.InvalidationContinuationData, c.TimedContinuationData, c.ReloadContinuationData} {
			if n.Continuation != "" {
				ms := n.TimeoutMs
				if ms <= 0 {
					ms = 5500
				}
				return n.Continuation, time.Duration(max(2400, min(ms, 120000))) * time.Millisecond
			}
		}
	}
	return "", 0
}

func parseYTPage(b []byte) (*ytFeed, string, error) {
	ver := ""
	if m := ytVersion.FindSubmatch(b); len(m) > 1 {
		ver = string(m[1])
	}
	for _, loc := range ytInitial.FindAllIndex(b, 6) {
		var y struct {
			Contents struct {
				LiveChatRenderer *ytFeed
				MessageRenderer  *struct{ Text ytText }
			}
		}
		if json.NewDecoder(bytes.NewReader(b[loc[1]:])).Decode(&y) != nil {
			continue
		}
		feed := y.Contents.LiveChatRenderer
		if feed != nil {
			if feed.IsReplay {
				return nil, "", pauseError("Это запись. Нужна текущая трансляция")
			}
			return feed, ver, nil
		}
		if y.Contents.MessageRenderer != nil {
			return nil, "", pauseError("Чат отключён или эфир завершён")
		}
	}
	return nil, "", pauseError("YouTube не открыл чат. Проверьте ссылку на эфир")
}
func (s *stream) resolveYouTube() (string, error) {
	if ytCode.MatchString(s.target) {
		return s.target, nil
	}
	if strings.EqualFold(s.target, giftHandle) {
		s.ytOwner = giftOwner
	}
	b, err := fetch(s.ctx, ytBase+"/"+url.PathEscape(s.target)+"/live", nil, "", 6<<20)
	if err != nil && !errors.Is(err, errDirect) {
		return "", err
	}
	if id := ytCanonical.FindSubmatch(b); len(id) > 1 && bytes.Contains(b, []byte(`"isLiveNow":true`)) {
		if s.ytOwner != giftOwner || ownedBroadcast(b, string(id[1]), giftOwner) {
			return string(id[1]), nil
		}
	}
	return s.findLiveByHandle()
}

// A channel URL may move to another public video while the old chat page
// still answers. A fixed video ID never enters this check. A failed search
// or an ambiguous result must not stop a working subscription.
func (s *stream) checkCurrentVideo(due *time.Time) error {
	if !ytHandle.MatchString(s.target) || time.Now().Before(*due) {
		return nil
	}
	*due = time.Now().Add(4 * time.Minute)
	ctx, cancel := context.WithTimeout(s.ctx, 9*time.Second)
	defer cancel()
	check := &stream{ctx: ctx, target: s.target, ytID: s.ytID, ytOwner: s.ytOwner}
	id, err := check.resolveYouTube()
	if err != nil {
		_, delay := describeError(err)
		if delay > 4*time.Minute {
			*due = time.Now().Add(delay)
		}
		return nil
	}
	if id != "" && id != s.ytID {
		return userError{"На канале найден другой эфир. Проверяем ссылку", 0}
	}
	return nil
}
func (s *stream) ytPage(page string) (*ytFeed, string, error) {
	b, err := fetch(s.ctx, page, nil, "", 5<<20)
	if err != nil {
		return nil, "", err
	}
	return parseYTPage(b)
}
func (s *stream) ytPart(page, ver, next string) (*ytFeed, error) {
	data, _ := json.Marshal(map[string]any{
		"context":      map[string]any{"client": map[string]string{"clientName": "WEB", "clientVersion": ver, "hl": "en"}},
		"continuation": next,
	})
	b, err := fetch(s.ctx, ytBase+"/youtubei/v1/live_chat/get_live_chat?prettyPrint=false", data, page, 4<<20)
	if err != nil {
		return nil, err
	}
	var obj struct {
		ContinuationContents struct{ LiveChatContinuation *ytFeed }
	}
	if json.Unmarshal(b, &obj) != nil || obj.ContinuationContents.LiveChatContinuation == nil {
		return nil, userError{"Не удалось обновить чат YouTube", 8 * time.Second}
	}
	return obj.ContinuationContents.LiveChatContinuation, nil
}

// Skip the first page of history. On reconnect let the public page backfill
// only newer rows. IDs are still checked by the hub.
func (s *stream) acceptYT(feed *ytFeed, reloaded bool) {
	prev := s.ytNewest
	recovered := 0
	for _, a := range feed.Actions {
		if a.AddChatItemAction == nil {
			continue
		}
		row := a.AddChatItemAction.Item.LiveChatTextMessageRenderer
		if row == nil || row.ID == "" {
			continue
		}
		ts, _ := row.TimestampUsec.Int64()
		if ts <= 0 || ts > time.Now().Add(5*time.Minute).UnixMicro() {
			continue
		}
		if ts > s.ytNewest {
			s.ytNewest = ts
		}
		if !s.ytReady || reloaded && ts < prev {
			continue
		}
		if s.publish(row.ID, row.AuthorName.plain(), row.Message.plain()) && reloaded {
			recovered++
		}
	}
	if s.ytNewest == 0 {
		s.ytNewest = time.Now().Add(-3 * time.Second).UnixMicro()
	}
	s.ytReady = true
	if recovered > 0 {
		s.recovered(recovered)
	}
}

func youtube(s *stream) error {
	id, err := s.resolveYouTube()
	if err != nil {
		return err
	}
	if id != s.ytID {
		s.ytReady = false
		s.ytNewest = 0
		s.ytID = id
	}
	page := ytBase + "/live_chat?is_popout=1&v=" + id
	recheck := time.Now().Add(4 * time.Minute)
	feed, ver, err := s.ytPage(page)
	if err != nil {
		return err
	}
	mode := "Чат YouTube · возможен фильтр"
	if tok := feed.liveMenu(); ver != "" && tok != "" {
		full, err := s.ytPart(page, ver, tok)
		if err != nil {
			detail, delay := describeError(err)
			if delay > 0 {
				return userError{detail, delay}
			}
		} else if full != nil && !full.IsReplay && len(full.Continuations) > 0 {
			feed = full
			mode = "Чат без фильтра «Лучшие»"
		}
	}
	s.acceptYT(feed, true)
	next, period := feed.next()
	if ver == "" || next == "" {
		// Limited guest fallback if the page no longer provides continuation data.
		if next == "" && len(feed.Actions) == 0 {
			return pauseError("Эфир завершён или чат закрыт")
		}
		s.online("Обновление страницы каждые 12 с")
		for wait(s.ctx, 12*time.Second) {
			if err = s.checkCurrentVideo(&recheck); err != nil {
				return err
			}
			feed, _, err = s.ytPage(page)
			if err != nil {
				return err
			}
			s.acceptYT(feed, true)
			s.exchange()
		}
		return s.ctx.Err()
	}
	s.online(mode + " · около " + strconv.Itoa(int(period.Round(time.Second).Seconds())) + " с")
	for wait(s.ctx, period) {
		if err = s.checkCurrentVideo(&recheck); err != nil {
			return err
		}
		feed, err = s.ytPart(page, ver, next)
		if err != nil {
			return err
		}
		if feed.IsReplay {
			return pauseError("Трансляция завершилась")
		}
		s.acceptYT(feed, false)
		s.exchange()
		next, period = feed.next()
		if next == "" {
			return userError{"Обновляем источник YouTube", 8 * time.Second}
		}
	}
	return s.ctx.Err()
}
