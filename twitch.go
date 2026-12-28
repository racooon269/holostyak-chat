package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"
)

var ircEscapes = strings.NewReplacer(`\s`, " ", `\:`, ";", `\r`, " ", `\n`, " ", `\\`, `\`)

type ircFrame struct{ cmd, channel, body, nick, id, name, room string }

func parseIRC(input string) ircFrame {
	var f ircFrame
	var tags, prefix string
	if strings.HasPrefix(input, "@") {
		tags, input, _ = strings.Cut(input[1:], " ")
		for _, kv := range strings.Split(tags, ";") {
			k, v, _ := strings.Cut(kv, "=")
			switch k {
			case "id":
				f.id = v
			case "display-name":
				f.name = ircEscapes.Replace(v)
			case "room-id":
				f.room = v
			}
		}
	}
	if strings.HasPrefix(input, ":") {
		prefix, input, _ = strings.Cut(input[1:], " ")
		f.nick, _, _ = strings.Cut(prefix, "!")
	}
	f.cmd, input, _ = strings.Cut(input, " ")
	if f.cmd == "PING" {
		f.body = strings.TrimPrefix(input, ":")
		return f
	}
	f.channel, input, _ = strings.Cut(input, " ")
	f.body = strings.TrimPrefix(input, ":")
	if f.name == "" {
		f.name = f.nick
	}
	if strings.HasPrefix(f.body, "\x01ACTION ") {
		f.body = strings.TrimSuffix(strings.TrimPrefix(f.body, "\x01ACTION "), "\x01")
	}
	return f
}
func twitch(s *stream) error {
	return twitchSession(s, "wss://irc-ws.chat.twitch.tv:443/", 15*time.Second, 42*time.Second)
}
func twitchSession(s *stream, address string, probe, limit time.Duration) error {
	c, done, err := openSocket(s.ctx, address, "")
	if err != nil {
		return err
	}
	defer done()
	var writer sync.Mutex
	send := func(v string) error {
		writer.Lock()
		defer writer.Unlock()
		return sendFrame(c, []byte(v+"\r\n"))
	}
	room := "#" + s.target
	nick := fmt.Sprintf("justinfan%08d", 10000000+rand.IntN(80000000))
	// Guest IRC. These are the only commands this connection ever sends.
	for _, cmd := range []string{"CAP REQ :twitch.tv/tags twitch.tv/commands", "NICK " + nick} {
		if err = send(cmd); err != nil {
			return err
		}
	}
	joined := false
	ready := false
	expires := time.Now().Add(14 * time.Second)
	keepaliveDone := make(chan struct{})
	defer close(keepaliveDone)
	go func() {
		ticker := time.NewTicker(probe)
		defer ticker.Stop()
		for {
			select {
			case <-keepaliveDone:
				return
			case <-s.ctx.Done():
				return
			case <-ticker.C:
				if send("PING :tmi.twitch.tv") != nil {
					c.Close()
					return
				}
			}
		}
	}()
	for {
		c.SetReadDeadline(expires)
		_, b, err := c.ReadMessage()
		if err != nil {
			if !ready && joined {
				return userError{"Twitch не подтвердил канал", 15 * time.Second}
			}
			return err
		}
		for _, raw := range strings.Split(string(b), "\r\n") {
			if raw == "" {
				continue
			}
			f := parseIRC(raw)
			if ready && (f.cmd == "PONG" || f.cmd == "PING" || f.channel == room && (f.cmd == "PRIVMSG" || f.cmd == "ROOMSTATE")) {
				expires = time.Now().Add(limit)
				s.exchange()
			}
			switch f.cmd {
			case "PING":
				if len(f.body) > 256 || strings.ContainsAny(f.body, "\r\n") {
					continue
				}
				if err = send("PONG :" + f.body); err != nil {
					return err
				}
			case "001":
				if !joined {
					if err = send("JOIN " + room); err != nil {
						return err
					}
					joined = true
				}
			case "RECONNECT":
				return userError{"Twitch запросил новое соединение", 0}
			case "PART":
				if f.channel == room && strings.EqualFold(f.nick, nick) {
					return userError{"Twitch остановил подписку на чат", 0}
				}
			case "NOTICE":
				if !ready {
					return pauseError("Twitch не принял гостевое подключение")
				}
			case "ROOMSTATE", "PRIVMSG":
				if f.channel != room || !joined {
					continue
				}
				if !ready && (f.cmd == "ROOMSTATE" && f.room != "" || f.cmd == "PRIVMSG" && f.id != "") {
					ready = true
					expires = time.Now().Add(limit)
					s.online("Гостевой чат")
				}
				if f.cmd == "PRIVMSG" && f.id != "" {
					s.publish(f.id, f.name, f.body)
				}
			}
		}
	}
}
