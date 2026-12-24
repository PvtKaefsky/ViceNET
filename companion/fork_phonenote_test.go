package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	notePlace = "Country: United States, state of Leonida; "
	noteLong  = "The Very Long Named Shopping Center of Port Gellhorn"
)

var shortNotes = []struct{ stored, en, ru string }{
	{"Ran into each other in person, " + notePlace + "Area: Towns, Port Gellhorn; Street: Lewis Street; Landmark: at Dunk's Trailer; outdoors (Mon 01:54).",
		"Ran into each other · Dunk's Trailer · Mon 01:54", "Случайная встреча · Dunk's Trailer · Пн 01:54"},
	{"Met up in person as agreed, " + notePlace + "Street: 5th Street (near Ocean Drive); Landmark: about 300 m from Ocean Beach; Right here: Deli; indoors (Sun 23:05).",
		"Met up · near Ocean Beach · Sun 23:05", "Встреча, как договаривались · рядом с Ocean Beach · Вс 23:05"},
	{"Ana Ruiz came over to see Lucia Caminos in person, " + notePlace + "Street: 5th Street (near Ocean Drive); indoors (07:00).",
		"Ana Ruiz came over to see Lucia Caminos · 5th Street", "Визит: приходит Ана Руис, принимает Лусия Каминос · 5th Street"},
	{"Ana Ruiz picked Lucia Caminos up, " + notePlace + "Area: Vice City, Bayside; outdoors ().",
		"Ana Ruiz picked Lucia Caminos up · Vice City, Bayside", "Поездка: везёт Ана Руис, едет Лусия Каминос · Vice City, Bayside"},
	{"Ana Ruiz picked the player up, " + notePlace + "Area: Vice City, Bayside; outdoors ().",
		"Ana Ruiz picked the player up · Vice City, Bayside", "Поездка: везёт Ана Руис, едет игрок · Vice City, Bayside"},
	{"Ran into each other in person, " + notePlace + "outdoors (Mon 01:54).",
		"Ran into each other · Mon 01:54", "Случайная встреча · Пн 01:54"},
	{"Ran into each other in person, " + notePlace + "Landmark: about 300 m from " + noteLong + "; outdoors (Mon 01:54).",
		"Ran into each other · near The Very Long Named Shopping Cente… · Mon 01:54", "Случайная встреча · рядом с The Very Long Named Shopping Cente… · Пн 01:54"},
}

// eachShortNote runs f in ru and in en for each note of the spec's table "Short notes", stored as the newest entry of the
// contact key.
func eachShortNote(t *testing.T, key string, f func(t *testing.T, stored, want string)) {
	t.Helper()
	for lang, names := range map[string]map[string]string{"ru": {nameFormKey + "Ana Ruiz": "Ана Руис", nameFormKey + "Lucia Caminos": "Лусия Каминос"}, "en": nil} {
		withLanguage(t, lang, names)
		for _, n := range shortNotes {
			want := map[string]string{"ru": n.ru, "en": n.en}[lang]
			phoneNote(key, n.stored)
			t.Run(want, func(t *testing.T) { f(t, n.stored, want) })
			if th := thread(key); th[len(th)-1].Text != n.stored {
				t.Errorf("the stored note became %q", th[len(th)-1].Text)
			}
		}
	}
}

func phoneNoteShown(screen string) string {
	var shown []string
	for _, it := range strings.Split(screen, "\x1D") {
		if f := strings.Split(it, "\x1F"); f[0] == "e" {
			shown = append(shown, f[1])
		}
	}
	return strings.Join(shown, " ")
}

func Test_PHONE_23_PhoneShowsTheNote(t *testing.T) {
	key := phoneContacts(t, 1)[0]
	phoneNote(key, strings.Replace(shortNotes[0].stored, "Dunk's Trailer", "Old Diner", 1))
	t.Cleanup(func() { uiMu.Lock(); phoneFromTile = false; uiMu.Unlock() })
	eachShortNote(t, key, func(t *testing.T, _, want string) {
		for _, version := range []string{"tile", "native", "standalone"} {
			withPhone(t, version != "standalone")
			openThread(key)
			uiMu.Lock()
			phoneFromTile = version == "tile"
			uiMu.Unlock()
			screen := phoneScreen(version != "standalone")
			if version != "standalone" {
				if got := phoneNoteShown(screen); got != strings.ReplaceAll(want, "…", "...") {
					t.Errorf("%s: the notes show as %q, want %q", version, got, want)
				}
				continue
			}
			for _, w := range strings.Fields(want) {
				if !strings.Contains(screen, w) {
					t.Errorf("%s: no %q", version, w)
				}
			}
			if strings.Contains(screen, "Old Diner") || strings.Contains(screen, "Country") {
				t.Errorf("%s: an older note or the long form shows", version)
			}
		}
	})
}

func Test_PHONE_24_ListShowsTheNote(t *testing.T) {
	key := phoneContacts(t, 1)[0]
	eachShortNote(t, key, func(t *testing.T, _, want string) {
		eachVersion(t, func(t *testing.T, native bool) {
			rows := phoneList()
			uiMu.Lock()
			phoneRows = rows
			uiMu.Unlock()
			start := string([]rune(want)[:15])
			if screen := phoneScreen(native); !strings.Contains(screen, start) {
				t.Errorf("the list does not show %q", start)
			}
		})
		for _, c := range phoneList() {
			if got := phoneSub(c); c.Key == key && got != want {
				t.Errorf("the row shows %q, want %q", got, want)
			}
		}
	})
}

func Test_PHONE_25_OtherNotesInRussian(t *testing.T) {
	withLanguage(t, "ru", map[string]string{nameFormKey + "Ana Ruiz": "Ана Руис", nameFormKey + "Kyle": "Кайл", nameFormKey + "Diana": "Диана"})
	keys := phoneContacts(t, 1)
	for s, want := range map[string]string{
		"Ana Ruiz died.": "Смерть: Ана Руис.",
		"In person: Kyle asked about\nPort - Gellhorn.":                                   "При встрече: Kyle asked about Port - Gellhorn.",
		"In person: Spent about 3 min together in person.":                                "При встрече: вместе около 3 мин.",
		"In person: Spent about 3 min together in person; last said: Kyle: See you":       "При встрече: вместе около 3 мин; напоследок: Кайл: See you",
		"In person: Spent about 3 min together in person; last said: the player: Bye":     "При встрече: вместе около 3 мин; напоследок: игрок: Bye",
		"In person: Kyle asked about Port. Then he left.":                                 "При встрече: Kyle asked about Port.",
		"Planned: meeting you at where Diana is at 3:04 PM.":                              "План: встреча (рядом с вами), в 15:04.",
		"Planned: meeting you at here at 3:04 PM.":                                        "План: встреча (рядом с вами), в 15:04.",
		"The meeting at where Diana is didn't happen: Diana and Kyle never met up there.": "Встреча не состоялась (рядом с вами): Диана и Кайл там не увиделись.",
		"Planned: meeting you at Port at Night tomorrow at 3:04 PM.":                      "План: встреча (Port at Night), завтра в 15:04.",
		"Planned: coming over to you Saturday at 12:30 AM.":                               "План: визит к вам, Сб в 00:30.",
		"Planned: picking you up at 9:05 AM.":                                             "План: за вами заедут, в 09:05.",
		"The plan for 3:04 PM didn't happen.":                                             "План на 15:04 не состоялся.",
		"Ana Ruiz called off the plan.":                                                   "Ана Руис отменяет план.",
		"The meeting at Port didn't happen: the player and Ana Ruiz never met up there.":  "Встреча не состоялась (Port): игрок и Ана Руис там не увиделись.",
		"Ana Ruiz is running late and driving over.":                                      "Ана Руис опаздывает и едет на машине.",
		`Diana made the group "Kyle died." with Ana Ruiz, Kyle`:                           "Создана группа «Kyle died.», в ней Ана Руис, Кайл",
		"Diana removed Kyle from the group":                                               "Больше не в группе: Кайл",
		"Diana added Kyle":                                                                "Теперь в группе: Кайл",
		`Diana named the group "Port"`:                                                    "Новое название группы: «Port»",
	} {
		if strings.HasPrefix(s, "Diana ") {
			appendMsg(keys[0], PhoneMsg{From: "event", Text: s, Time: time.Now(), Read: true})
		} else {
			phoneNote(keys[0], s)
		}
		th := thread(keys[0])
		notes := phoneNotes(forPlayer(th))
		if got := notes[len(notes)-1].Text; got != want {
			t.Errorf("%q in the conversation\n got %q\nwant %q", s, got, want)
		}
		for _, c := range phoneList() {
			if got := phoneSub(c); c.Key == keys[0] && got != want {
				t.Errorf("%q in the list\n got %q\nwant %q", s, got, want)
			}
		}
		if th[len(th)-1].Text != s {
			t.Errorf("the stored note became %q", th[len(th)-1].Text)
		}
	}
}

func Test_PHONE_25_MessagesWithTheFormOfANote(t *testing.T) {
	withLanguage(t, "ru", nil)
	keys := phoneContacts(t, 1)
	const s = "My dog died."
	appendMsg(keys[0], PhoneMsg{From: "npc", Text: s, Time: time.Now(), Read: true})
	if got := phoneNotes(thread(keys[0])); got[len(got)-1].Text != s {
		t.Errorf("the message shows as %q", got[len(got)-1].Text)
	}
	for _, c := range phoneList() {
		if got := phoneSub(c); c.Key == keys[0] && got != s {
			t.Errorf("the list shows %q", got)
		}
	}
}

func Test_PHONE_25_RowOlderThanTheConversation(t *testing.T) {
	withLanguage(t, "ru", nil)
	keys := phoneContacts(t, 1)
	at := time.Now()
	for i, c := range []struct {
		from, text, want, newer string
	}{
		{"npc", "My dog died.", "My dog died.", "event"},
		{"event", "The plan for 3:04 PM didn't happen.", "План на 15:04 не состоялся.", "npc"},
	} {
		appendMsg(keys[0], PhoneMsg{From: c.from, Text: c.text, Time: at.Add(time.Duration(2*i) * time.Minute), Read: true})
		rows := phoneList()
		appendMsg(keys[0], PhoneMsg{From: c.newer, Text: c.text, Time: at.Add(time.Duration(2*i+1) * time.Minute), Read: true})
		n := slices.IndexFunc(rows, func(r Contact) bool { return r.Key == keys[0] })
		if got := phoneSub(rows[n]); got != c.want {
			t.Errorf("the row of %q shows %q, want %q", c.text, got, c.want)
		}
	}
}
