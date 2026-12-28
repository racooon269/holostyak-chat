package main

import (
	"errors"
	"time"
)

// Local examples are kept separate from real broadcasts and clearly labelled.
var exampleLines = [][3]string{
	{"youtube", "Илья М.", "Добрый вечер! Откуда сегодня стартуем?"},
	{"twitch", "Kedr_73", "Похоже на берег у Черно 👀"},
	{"vk", "Рыжий", "Звук отличный, игру хорошо слышно"},
	{"twitch", "lowlight", "Левее маяка двое в лес ушли"},
	{"youtube", "Север", "А карта сегодня какая?"},
	{"vk", "Андрей", "Серёга, у колодца осталась фляга!"},
	{"youtube", "ira_sky", "Как красиво тут на закате 🔥"},
	{"twitch", "taiga", "Чекни крышу больницы"},
	{"vk", "Михаил", "Привет из Екатеринбурга 👋"},
	{"youtube", "Артём", "Когда в следующий раз собираем отряд?"},
	{"vk", "Горизонт", "Смотрю с телефона, всё ровно"},
	{"twitch", "nord_96", "Ещё один за забором!"},
	{"youtube", "Katya", "Ничего себе, с первого выстрела!"},
	{"vk", "Юрий", "Машину лучше в лесу оставить"},
	{"twitch", "Alexx", "Вот это вылазка 😄"},
	{"youtube", "Лесник", "В том сарае вчера находил компас"},
	{"vk", "Евгений", "За мостом есть тропа наверх"},
	{"twitch", "CoffeeBird", "По звуку где-то рядом вертолёт"},
}

func (h *Hub) demoLine(when time.Time) {
	m := exampleLines[h.demoIndex%len(exampleLines)]
	h.demoIndex++
	h.appendLine(m[0], m[1], m[2], true, when.UnixMilli())
}
func (h *Hub) setDemo(on bool) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.demo == on {
		return nil
	}
	if on {
		for _, ch := range h.slots {
			if ch.Phase != "off" {
				return errors.New("Сначала отключите эфиры")
			}
		}
	}
	h.demo = on
	h.resetLocked()
	h.demoIndex = 0
	if on {
		for i := 7; i >= 0; i-- {
			h.demoLine(time.Now().Add(-time.Duration(i) * 4 * time.Second))
		}
	}
	h.changed()
	return nil
}
func (h *Hub) runDemo() {
	tick := time.NewTicker(4 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case t := <-tick.C:
			h.mu.Lock()
			if h.demo {
				h.demoLine(t)
				h.changed()
			}
			h.mu.Unlock()
		}
	}
}
