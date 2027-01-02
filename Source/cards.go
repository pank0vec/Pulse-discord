package main

import (
	"fmt"
	"time"
)

type IdleCard struct {
	ID, Title, State string
	Type             int
}

func validCardType(t int) bool { return t == 0 || t == 2 || t == 3 || t == 5 }
func idleCard() Track {
	for _, c := range options.Cards {
		if c.ID == options.ActiveCard && c.Title != "" && validCardType(c.Type) {
			return Track{Title: c.Title, Artist: c.State, Card: true, CardType: c.Type, Source: "Карточка активности"}
		}
	}
	return Track{}
}
func saveCard(id string, kind int, title, state string) string {
	mu.Lock()
	defer mu.Unlock()
	title = clean(title)
	state = clean(state)
	if title == "" || !validCardType(kind) {
		return "Укажи название и тип карточки"
	}
	for i, c := range options.Cards {
		if id != "" && c.ID == id {
			options.Cards[i] = IdleCard{id, title, state, kind}
			return savePrefs()
		}
	}
	if id != "" {
		return "Карточка не найдена"
	}
	if len(options.Cards) >= 32 {
		return "Не более 32 карточек"
	}
	id = fmt.Sprint(time.Now().UnixNano())
	options.Cards = append(options.Cards, IdleCard{id, title, state, kind})
	options.ActiveCard = id
	return savePrefs()
}
func deleteCard(id string) string {
	mu.Lock()
	defer mu.Unlock()
	for i, c := range options.Cards {
		if c.ID == id {
			options.Cards = append(options.Cards[:i], options.Cards[i+1:]...)
			if options.ActiveCard == id {
				options.ActiveCard = ""
			}
			return savePrefs()
		}
	}
	return ""
}
func selectCard(id string) string {
	mu.Lock()
	defer mu.Unlock()
	if id != "" {
		found := false
		for _, c := range options.Cards {
			if c.ID == id {
				found = true
			}
		}
		if !found {
			return "Карточка не найдена"
		}
	}
	options.ActiveCard = id
	return savePrefs()
}
