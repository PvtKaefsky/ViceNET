package main

import (
	"regexp"
	"slices"
	"strings"
)

var (
	phoneNoteRe     = regexp.MustCompile(`^(.+?), (Country: .+) \((?:(Mon|Tue|Wed|Thu|Fri|Sat|Sun) )?(\d\d:\d\d)?\)\.$`)
	phoneNoteVisit  = regexp.MustCompile(`^(.+?) came over to see (.+) in person$`)
	phoneNoteRide   = regexp.MustCompile(`^(.+?) picked (.+) up$`)
	phoneNotePlaces = []struct {
		re *regexp.Regexp
		ru string
	}{
		{regexp.MustCompile(`^Country: (.+), state of (.+)$`), "Страна: $1, штат $2"},
		{regexp.MustCompile(`^Area: (.+)$`), "Район: $1"},
		{regexp.MustCompile(`^Street: (.+) \(near (.+)\)$`), "Улица: $1 (рядом с $2)"},
		{regexp.MustCompile(`^Street: (.+)$`), "Улица: $1"},
		{regexp.MustCompile(`^Landmark: at (.+)$`), "Ориентир: $1"},
		{regexp.MustCompile(`^Landmark: about (\d+) m from (.+)$`), "Ориентир: $2, примерно $1 м"},
		{regexp.MustCompile(`^Right here: (.+)$`), "Прямо здесь: $1"},
		{regexp.MustCompile(`^indoors$`), "в помещении"},
		{regexp.MustCompile(`^outdoors$`), "на улице"},
	}
	phoneNoteDays = map[string]string{"Mon": "Пн ", "Tue": "Вт ", "Wed": "Ср ", "Thu": "Чт ", "Fri": "Пт ", "Sat": "Сб ", "Sun": "Вс "}
)

// phoneNotes returns a copy of msgs with the notes in the language, whole, before the phone cuts them into parts: a note of
// a meeting in person through phoneNoteText, any other through hudText.
func phoneNotes(msgs []PhoneMsg) []PhoneMsg {
	msgs = slices.Clone(msgs)
	for i, m := range msgs {
		if m.From == "event" {
			if msgs[i].Text = phoneNoteText(m.Text); msgs[i].Text == m.Text {
				msgs[i].Text = hudText(phoneText(m.Text))
			}
		}
	}
	return msgs
}

// phoneNoteText returns the note runEncounters writes in Russian where the language is ru, with its place names as they
// are and people under their display names, and any other text as it is.
func phoneNoteText(s string) string {
	if curLang().Code != "ru" {
		return s
	}
	m := phoneNoteRe.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	what := ""
	if m[1] == "Ran into each other in person" {
		what = "Случайная встреча"
	} else if m[1] == "Met up in person as agreed" {
		what = "Встреча, как договаривались"
	} else if p := phoneNoteVisit.FindStringSubmatch(m[1]); p != nil {
		what = "Визит: приходит " + phoneNoteName(p[1]) + ", принимает " + phoneNoteName(p[2])
	} else if p := phoneNoteRide.FindStringSubmatch(m[1]); p != nil {
		what = "Поездка: везёт " + phoneNoteName(p[1]) + ", едет " + phoneNoteName(p[2])
	} else {
		return s
	}
	places := strings.Split(m[2], "; ")
	for i, p := range places {
		for _, w := range phoneNotePlaces {
			if w.re.MatchString(p) {
				places[i] = w.re.ReplaceAllString(p, w.ru)
				break
			}
		}
	}
	return what + ". " + strings.Join(places, "; ") + " (" + phoneNoteDays[m[3]] + m[4] + ")."
}

// phoneNoteName returns the display name of n, or the Russian word for the "the player" that playerName gives where the
// player has no name.
func phoneNoteName(n string) string {
	if n == "the player" {
		return "игрок"
	}
	return displayName(n)
}
