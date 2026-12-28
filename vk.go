package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const vkAPI = "https://api.live.vkvideo.ru/v1"
const vkHome = "https://live.vkvideo.ru/"

var vkChan = regexp.MustCompile(`^[0-9]{1,25}$`)

type vkFrame struct {
	ID    int `json:"id"`
	Error *struct {
		Code int `json:"code"`
	} `json:"error"`
	Connect   json.RawMessage `json:"connect"`
	Subscribe json.RawMessage `json:"subscribe"`
	Push      *struct {
		Channel     string          `json:"channel"`
		Disconnect  json.RawMessage `json:"disconnect"`
		Unsubscribe json.RawMessage `json:"unsubscribe"`
		Pub         *struct {
			Data struct {
				Kind string          `json:"type"`
				Data json.RawMessage `json:"data"`
			} `json:"data"`
		} `json:"pub"`
	} `json:"push"`
}
type vkUser struct {
	DisplayName string `json:"displayName"`
	Nick        string `json:"nick"`
	Name        string `json:"name"`
}
type vkBlock struct {
	Kind        string `json:"type"`
	Content     string `json:"content"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Nick        string `json:"nick"`
}
type vkRow struct {
	ID      json.Number `json:"id"`
	Private bool        `json:"isPrivate"`
	Deleted bool        `json:"isDeleted"`
	Created int64       `json:"createdAt"`
	Author  vkUser      `json:"author"`
	Data    []vkBlock   `json:"data"`
}
type vkLive struct {
	IsOnline, HasAccess, HasChat, IsPublic bool
	WSChatChannel                          string
	ID                                     string
}

func pick(values ...string) string {
	for _, s := range values {
		if s != "" {
			return s
		}
	}
	return ""
}
func parseVK(raw json.RawMessage) (id, name, msg string) {
	var m vkRow
	if json.Unmarshal(raw, &m) != nil || m.Private || m.Deleted || m.ID == "" || len(m.Data) > 1000 {
		return
	}
	out := []string{}
	for _, b := range m.Data {
		switch b.Kind {
		case "text", "link":
			if b.Content == "" {
				continue
			}
			var parts []json.RawMessage
			if json.Unmarshal([]byte(b.Content), &parts) == nil && len(parts) > 0 {
				var txt string
				if json.Unmarshal(parts[0], &txt) == nil && strings.TrimSpace(txt) != "" {
					out = append(out, strings.TrimSpace(txt))
				}
			}
		case "smile":
			out = append(out, ":"+pick(b.Name, "эмоция")+":")
		case "mention":
			if u := pick(b.DisplayName, b.Nick, b.Name); u != "" {
				out = append(out, "@"+u)
			}
		}
	}
	return m.ID.String(), pick(m.Author.DisplayName, m.Author.Nick, m.Author.Name), strings.Join(out, " ")
}
func (s *stream) acceptVK(raw json.RawMessage, since int64) bool {
	var t struct {
		Created int64 `json:"createdAt"`
	}
	if json.Unmarshal(raw, &t) != nil || t.Created < since || t.Created > time.Now().Unix()+300 {
		return false
	}
	id, user, text := parseVK(raw)
	if !s.publish(id, user, text) {
		return false
	}
	if t.Created > s.vkSince {
		s.vkSince = t.Created
	}
	return true
}
func (s *stream) vkBackfill(slug string) {
	// After the subscription ACK, ongoing events remain buffered on this socket.
	// The guest history endpoint is best effort, never needed for normal delivery.
	b, err := fetch(s.ctx, slug+"/public_video_stream/chat?limit=30", nil, vkHome, 2<<20)
	if err != nil {
		return
	}
	var page struct{ Data []json.RawMessage }
	if json.Unmarshal(b, &page) != nil || len(page.Data) > 100 {
		return
	}
	type row struct {
		when int64
		raw  json.RawMessage
	}
	rows := []row{}
	for _, r := range page.Data {
		var m struct {
			Created int64 `json:"createdAt"`
		}
		if json.Unmarshal(r, &m) == nil && m.Created >= s.vkSince {
			rows = append(rows, row{m.Created, r})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].when < rows[j].when })
	since, n := s.vkSince, 0
	for _, r := range rows {
		if s.acceptVK(r.raw, since) {
			n++
		}
	}
	s.recovered(n)
}
func vk(s *stream) error {
	slug := vkAPI + "/blog/" + s.target
	b, err := fetch(s.ctx, slug+"/public_video_stream", nil, vkHome, 3<<20)
	if err != nil {
		return err
	}
	var live vkLive
	if json.Unmarshal(b, &live) != nil {
		return pauseError("Изменился формат данных VK")
	}
	if !live.IsOnline {
		return pauseError("Канал пока не в эфире")
	}
	if !live.HasChat || !live.HasAccess || !live.IsPublic {
		return pauseError("Нет открытого чата у этого эфира")
	}
	b, err = fetch(s.ctx, slug, nil, vkHome, 2<<20)
	if err != nil {
		return err
	}
	var channel struct{ PublicWebSocketChannel string }
	if json.Unmarshal(b, &channel) != nil {
		return pauseError("VK не вернул данные канала")
	}
	_, number, ok := strings.Cut(channel.PublicWebSocketChannel, ":")
	if !ok || !vkChan.MatchString(number) {
		return pauseError("VK не указал номер чата")
	}
	guest, err := fetch(s.ctx, vkAPI+"/ws/connect", nil, vkHome, 64<<10)
	if err != nil {
		return err
	}
	var cred struct{ Token string }
	if json.Unmarshal(guest, &cred) != nil || len(cred.Token) > 32768 {
		return pauseError("VK не открыл гостевую сессию")
	}
	c, done, err := openSocket(s.ctx, "wss://pubsub.live.vkvideo.ru/connection/websocket?cf_protocol_version=v2", "https://live.vkvideo.ru")
	if err != nil {
		return err
	}
	defer done()
	if err = sendProtocol(c, map[string]any{"id": 1, "connect": map[string]string{"name": "js", "token": cred.Token}}); err != nil {
		return err
	}
	cred.Token = ""
	guest = nil
	return receiveVK(s, c, slug, number, live, 50*time.Second)
}
func receiveVK(s *stream, c *websocket.Conn, slug, number string, live vkLive, timeout time.Duration) error {
	// public-chat delivers standard text blocks. Only use the advertised channel-chat
	// stream as a fallback if the server explicitly rejects the first subscription.
	topic := "public-chat:" + number
	subID := 2
	subscribe := func() error {
		return sendProtocol(c, map[string]any{"id": subID, "subscribe": map[string]string{"channel": topic}})
	}
	ready, logged := false, false
	expires := time.Now().Add(14 * time.Second)
	for {
		c.SetReadDeadline(expires)
		typ, b, err := c.ReadMessage()
		if err != nil {
			return err
		}
		if typ != websocket.TextMessage {
			continue
		}
		for _, ln := range bytes.Split(b, []byte{'\n'}) {
			ln = bytes.TrimSpace(ln)
			if len(ln) == 0 {
				continue
			}
			if bytes.Equal(ln, []byte("{}")) {
				if ready {
					expires = time.Now().Add(timeout)
					s.exchange()
				}
				if err = sendFrame(c, []byte("{}")); err != nil {
					return err
				}
				continue
			}
			var p vkFrame
			if json.Unmarshal(ln, &p) != nil {
				continue
			}
			if p.Error != nil {
				if logged && !ready && p.ID == 2 && live.WSChatChannel == "channel-chat:"+number {
					topic = live.WSChatChannel
					subID = 3
					if err = subscribe(); err != nil {
						return err
					}
					continue
				}
				return userError{"VK отклонил подписку на публичный чат", 15 * time.Second}
			}
			if p.ID == 1 && !logged {
				if !vkAck(p.Connect) {
					return errors.New("no VK connection acknowledgement")
				}
				logged = true
				if err = subscribe(); err != nil {
					return err
				}
				continue
			}
			if logged && p.ID == subID && !ready {
				if !vkAck(p.Subscribe) {
					return errors.New("no VK subscription acknowledgement")
				}
				ready = true
				expires = time.Now().Add(timeout)
				s.online("Гостевой чат")
				if s.vkSince > 0 && s.vkStream == live.ID {
					s.vkBackfill(slug)
				} else {
					s.vkSince = time.Now().Unix() - 2
				}
				s.vkStream = live.ID
				continue
			}
			if p.Push == nil {
				continue
			}
			if len(p.Push.Disconnect) > 0 {
				return userError{"VK завершил сессию", 0}
			}
			if p.Push.Channel == topic && len(p.Push.Unsubscribe) > 0 {
				return userError{"VK остановил подписку на чат", 0}
			}
			if !ready || p.Push.Channel != topic || p.Push.Pub == nil {
				continue
			}
			z := p.Push.Pub.Data
			expires = time.Now().Add(timeout)
			s.exchange()
			if z.Kind != "message" {
				continue
			}
			s.acceptVK(z.Data, 0)
		}
	}
}
func vkAck(data json.RawMessage) bool {
	b := bytes.TrimSpace(data)
	return len(b) >= 2 && b[0] == '{'
}
