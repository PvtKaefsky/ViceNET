package main

import (
	"regexp"
	"slices"
	"strings"
	"time"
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

const phoneNoteWhen = `(?:(tomorrow|(?:Mon|Tues|Wednes|Thurs|Fri|Satur|Sun)day) )?at (\d+:\d\d [AP]M)\.$`

var phoneNoteForms = []struct {
	re *regexp.Regexp
	ru func(m []string) string
}{
	{regexp.MustCompile(`^In person: Spent about (\d+) min together in person\.$`), func(m []string) string { return "При встрече: вместе около " + m[1] + " мин." }},
	{regexp.MustCompile(`^In person: Spent about (\d+) min together in person; last said: (.+?): (.+)$`), func(m []string) string {
		return "При встрече: вместе около " + m[1] + " мин; напоследок: " + phoneNoteName(m[2]) + ": " + m[3]
	}},
	{regexp.MustCompile(`^In person: (.+)$`), func(m []string) string { return "При встрече: " + m[1] }},
	{regexp.MustCompile(`^Planned: meeting you at (.+?) ` + phoneNoteWhen), func(m []string) string {
		return "План: встреча (" + phoneNotePlace(m[1]) + "), " + phoneNoteAt(m[2], m[3]) + "."
	}},
	{regexp.MustCompile(`^Planned: coming over to you ` + phoneNoteWhen), func(m []string) string { return "План: визит к вам, " + phoneNoteAt(m[1], m[2]) + "." }},
	{regexp.MustCompile(`^Planned: picking you up ` + phoneNoteWhen), func(m []string) string {
		return "План: за вами заедут, " + phoneNoteAt(m[1], m[2]) + "."
	}},
	{regexp.MustCompile(`^The plan for (\d+:\d\d [AP]M) didn't happen\.$`), func(m []string) string { return "План на " + phoneNoteClock(m[1]) + " не состоялся." }},
	{regexp.MustCompile(`^The meeting at (.+?) didn't happen: (.+?) and (.+) never met up there\.$`), func(m []string) string {
		return "Встреча не состоялась (" + phoneNotePlace(m[1]) + "): " + phoneNoteName(m[2]) + " и " + phoneNoteName(m[3]) + " там не увиделись."
	}},
	{regexp.MustCompile(`^.+? made the group "(.+)" with (.+)$`), func(m []string) string {
		return "Создана группа «" + m[1] + "», в ней " + phoneNoteNames(m[2])
	}},
	{regexp.MustCompile(`^.+? named the group "(.+)"$`), func(m []string) string { return "Новое название группы: «" + m[1] + "»" }},
	{regexp.MustCompile(`^.+? removed (.+) from the group$`), func(m []string) string { return "Больше не в группе: " + phoneNoteName(m[1]) }},
	{regexp.MustCompile(`^(.+) called off the plan\.$`), func(m []string) string { return phoneNoteName(m[1]) + " отменяет план." }},
	{regexp.MustCompile(`^(.+) is running late and driving over\.$`), func(m []string) string {
		return phoneNoteName(m[1]) + " опаздывает и едет на машине."
	}},
	{regexp.MustCompile(`^(.+) died\.$`), func(m []string) string { return "Смерть: " + phoneNoteName(m[1]) + "." }},
	{regexp.MustCompile(`^.+? added (.+)$`), func(m []string) string { return "Теперь в группе: " + phoneNoteName(m[1]) }},
}

// phoneNotes returns a copy of msgs with the notes in the language, whole, before the phone cuts them into parts.
func phoneNotes(msgs []PhoneMsg) []PhoneMsg {
	msgs = slices.Clone(msgs)
	for i, m := range msgs {
		if m.From == "event" {
			msgs[i].Text = phoneNoteText(phoneText(m.Text))
		}
	}
	return msgs
}

// phoneNoteLast tells whether the entry that c shows as its last is a note. The conversation can hold newer entries than c.
func phoneNoteLast(c Contact) bool {
	phoneMu.Lock()
	defer phoneMu.Unlock()
	return slices.ContainsFunc(phoneData.Threads[c.Key], func(m PhoneMsg) bool {
		return m.From == "event" && m.Text == c.Last && m.Time.Equal(c.LastTime)
	})
}

// phoneNoteText returns the note s in Russian where the language is ru, and any other text as it is. Place names, group
// names and what a meeting's summary says stay as they are, and people have their display names. s must be a note: a
// message someone wrote can have the same form.
func phoneNoteText(s string) string {
	if curLang().Code != "ru" {
		return s
	}
	m := phoneNoteRe.FindStringSubmatch(s)
	if m == nil {
		for _, f := range phoneNoteForms {
			if m := f.re.FindStringSubmatch(s); m != nil {
				return f.ru(m)
			}
		}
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

// phoneNotePlace returns the place p of a meeting, or Russian words for the place where the player is.
func phoneNotePlace(p string) string {
	if hereWords[strings.ToLower(p)] || strings.HasPrefix(p, "where ") && strings.HasSuffix(p, " is") {
		return "рядом с вами"
	}
	return p
}

// phoneNoteNames returns the display names of a comma-separated list of people.
func phoneNoteNames(list string) string {
	l := strings.Split(list, ", ")
	for i, n := range l {
		l[i] = phoneNoteName(n)
	}
	return strings.Join(l, ", ")
}

// phoneNoteAt returns a plan's day, which may be empty, and its 12-hour time in Russian.
func phoneNoteAt(day, clock string) string {
	switch day {
	case "":
	case "tomorrow":
		day = "завтра "
	default:
		day = phoneNoteDays[day[:3]]
	}
	return day + "в " + phoneNoteClock(clock)
}

// phoneNoteClock returns the 12-hour time s in the phone's 24-hour form, or s where it is no such time.
func phoneNoteClock(s string) string {
	t, err := time.Parse("3:04 PM", s)
	if err != nil {
		return s
	}
	return t.Format(stampClock())
}
