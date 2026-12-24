package main

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	phoneNoteNear = regexp.MustCompile(`^ · near `)
	phoneNoteTime = regexp.MustCompile(` · (Mon|Tue|Wed|Thu|Fri|Sat|Sun) (\d{1,2}:\d\d)$`)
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
	{regexp.MustCompile(`^Ran into each other( · .+)?$`), func(m []string) string { return "Случайная встреча" + phoneNoteWhere(m[1]) }},
	{regexp.MustCompile(`^Met up( · .+)?$`), func(m []string) string {
		return "Встреча, как договаривались" + phoneNoteWhere(m[1])
	}},
	{regexp.MustCompile(`^(.+?) came over to see (.+?)( · .+)?$`), func(m []string) string {
		return "Визит: приходит " + phoneNoteName(m[1]) + ", принимает " + phoneNoteName(m[2]) + phoneNoteWhere(m[3])
	}},
	{regexp.MustCompile(`^(.+?) picked (.+?) up( · .+)?$`), func(m []string) string {
		return "Поездка: везёт " + phoneNoteName(m[1]) + ", едет " + phoneNoteName(m[2]) + phoneNoteWhere(m[3])
	}},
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
		return m.From == "event" && m.Time.Equal(c.LastTime) && (m.Text == c.Last || inPersonNote(m) && shortInPerson(m.Text) == c.Last)
	})
}

// phoneNoteText returns the note s, in the short form that shortInPerson gives, in Russian where the language is ru, and
// any other text as it is. Place names, group names and what a meeting's summary says stay as they are, and people have
// their display names. s must be a note: a message someone wrote can have the same form.
func phoneNoteText(s string) string {
	if curLang().Code != "ru" {
		return s
	}
	for _, f := range phoneNoteForms {
		if m := f.re.FindStringSubmatch(s); m != nil {
			return f.ru(m)
		}
	}
	return s
}

// phoneNoteWhere returns the place and the time that end the note of a meeting, either of which can be missing, with the
// word for near and the day in Russian.
func phoneNoteWhere(s string) string {
	s = phoneNoteNear.ReplaceAllString(s, " · рядом с ")
	if m := phoneNoteTime.FindStringSubmatch(s); m != nil {
		s = strings.TrimSuffix(s, m[0]) + " · " + phoneNoteDays[m[1]] + m[2]
	}
	return s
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
