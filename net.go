package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const browserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"

var (
	errDirect = pauseError("Нужна прямая ссылка на открытый эфир")
	ytCode    = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	ytHandle  = regexp.MustCompile(`^@[\pL\pN._-]{1,60}$`)
	twSlug    = regexp.MustCompile(`^[a-zA-Z0-9_]{1,25}$`)
	vkSlug    = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,75}$`)
)

func normalize(key, raw string) (string, string, error) {
	invalid := func(msg string) (string, string, error) { return "", "", errors.New(msg) }
	if key != "youtube" && key != "twitch" && key != "vk" {
		return invalid("Неизвестный источник")
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return key, "", nil
	}
	if len(s) > 2048 || strings.ContainsAny(s, "\r\n\t\\") {
		return invalid("Некорректная ссылка")
	}
	host := ""
	path := ""
	var params url.Values
	if strings.Contains(s, "/") || strings.Contains(s, ":") {
		if !strings.Contains(s, "://") {
			s = "https://" + s
		}
		u, err := url.Parse(s)
		if err != nil || u.User != nil || u.Port() != "" || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return invalid("Проверьте ссылку. Нужен адрес публичного эфира")
		}
		host = strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
		path = strings.Trim(u.Path, "/")
		params = u.Query()
	}
	switch key {
	case "youtube":
		switch host {
		case "youtu.be":
			s = path
		case "youtube.com", "m.youtube.com", "music.youtube.com":
			switch {
			case path == "watch" || path == "live_chat":
				s = params.Get("v")
			case strings.HasPrefix(path, "live/") || strings.HasPrefix(path, "shorts/") || strings.HasPrefix(path, "embed/"):
				s = strings.SplitN(path, "/", 2)[1]
			case strings.HasPrefix(path, "@"):
				s = strings.TrimSuffix(path, "/live")
			default:
				s = ""
			}
		case "":
		default:
			s = ""
		}
		if !ytCode.MatchString(s) && !ytHandle.MatchString(s) {
			return invalid("YouTube · вставьте ссылку на эфир, его ID или @имя канала")
		}
	case "twitch":
		if host == "twitch.tv" || host == "m.twitch.tv" {
			s = path
		} else if host != "" {
			s = ""
		}
		s = strings.TrimPrefix(strings.ToLower(s), "@")
		if !twSlug.MatchString(s) || s == "directory" || s == "videos" || s == "settings" || s == "downloads" || s == "subscriptions" {
			return invalid("Twitch · укажите имя или ссылку на канал twitch.tv")
		}
	case "vk":
		// Old channel descriptions still contain VK Play links. Parse the
		// public slug locally. Only vkAPI and the current WSS host are dialled.
		if host == "live.vkvideo.ru" || host == "live.vkplay.ru" {
			s = path
		} else if host != "" {
			s = ""
		}
		s = strings.TrimPrefix(strings.ToLower(s), "@")
		if !vkSlug.MatchString(s) || s == "applications" || s == "categories" {
			return invalid("VK Видео Live · нужен канал вида live.vkvideo.ru/имя")
		}
	}
	return key, s, nil
}

// Outbound requests never use per-user credentials, a cookie jar or user URLs.
// The channel becomes a validated path component on the appropriate fixed host.
var httpGuest = &http.Client{
	Timeout:       14 * time.Second,
	Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 7 * time.Second, KeepAlive: 25 * time.Second}).DialContext, ForceAttemptHTTP2: true, MaxIdleConnsPerHost: 2, IdleConnTimeout: 45 * time.Second, TLSHandshakeTimeout: 7 * time.Second, ResponseHeaderTimeout: 11 * time.Second},
	CheckRedirect: func(req *http.Request, prev []*http.Request) error { return http.ErrUseLastResponse },
}

func fetch(ctx context.Context, address string, body []byte, ref string, limit int64) ([]byte, error) {
	method := "GET"
	var reader io.Reader
	if body != nil {
		method = "POST"
		reader = bytes.NewReader(body)
	}
	r, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return nil, err
	}
	if r.URL.Scheme != "https" || (r.URL.Host != "www.youtube.com" && r.URL.Host != "api.live.vkvideo.ru") {
		return nil, errors.New("host")
	}
	r.Header.Set("User-Agent", browserAgent)
	r.Header.Set("Accept-Language", "en-US,en;q=0.8")
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://www.youtube.com")
	}
	if ref != "" {
		r.Header.Set("Referer", ref)
	}
	if r.URL.Host == "api.live.vkvideo.ru" {
		r.Header.Set("Origin", "https://live.vkvideo.ru")
	}
	res, err := httpGuest.Do(r)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 200:
	case 429, 503:
		delay := time.Duration(0)
		if res.StatusCode == 429 {
			delay = 120 * time.Second
		}
		if header := res.Header.Get("Retry-After"); header != "" {
			if n, e := strconv.ParseInt(header, 10, 32); e == nil {
				delay = max(delay, time.Duration(n)*time.Second)
			} else if dt, e := http.ParseTime(header); e == nil {
				delay = max(delay, time.Until(dt))
			}
		}
		return nil, userError{"Площадка временно ограничила доступ", delay}
	case 404:
		return nil, pauseError("Канал или эфир не найден")
	case 401, 403:
		return nil, pauseError("Площадка не разрешила гостевой доступ")
	default:
		if res.StatusCode >= 300 && res.StatusCode < 400 {
			return nil, errDirect
		}
		return nil, userError{fmt.Sprintf("Ответ площадки %d", res.StatusCode), 0}
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(b)) > limit {
		return nil, pauseError("Слишком большой ответ площадки")
	}
	return b, err
}

func openSocket(ctx context.Context, addr, origin string) (*websocket.Conn, func(), error) {
	d := websocket.Dialer{Proxy: http.ProxyFromEnvironment, HandshakeTimeout: 10 * time.Second, ReadBufferSize: 4096, WriteBufferSize: 2048}
	headers := http.Header{}
	if origin != "" {
		headers.Set("Origin", origin)
	}
	c, res, err := d.DialContext(ctx, addr, headers)
	if err != nil {
		if res != nil && res.Body != nil {
			res.Body.Close()
		}
		return nil, nil, err
	}
	c.SetReadLimit(1 << 20)
	ended := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
		case <-ended:
			return
		}
		_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1000, ""), time.Now().Add(400*time.Millisecond))
		c.Close()
	}()
	return c, func() { close(ended); c.Close() }, nil
}
func sendFrame(c *websocket.Conn, b []byte) error {
	c.SetWriteDeadline(time.Now().Add(6 * time.Second))
	return c.WriteMessage(websocket.TextMessage, b)
}
func sendProtocol(c *websocket.Conn, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return sendFrame(c, b)
}
