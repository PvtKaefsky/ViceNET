package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const meetingNote = "Ran into each other in person, Country: United States, state of Leonida; Area: Towns, Port Gellhorn; Street: Lewis Street; Landmark: at Dunk's Trailer; outdoors (Mon 01:54)."

func Test_PHONE_23_MeetingNoteInRussian(t *testing.T) {
	withLanguage(t, "ru", map[string]string{nameFormKey + "Ana Ruiz": "Ана Руис", nameFormKey + "Lucia Caminos": "Лусия Каминос"})
	const place, ru = "Country: United States, state of Leonida; ", "Страна: United States, штат Leonida; "
	for s, want := range map[string]string{
		meetingNote: "Случайная встреча. " + ru + "Район: Towns, Port Gellhorn; Улица: Lewis Street; Ориентир: Dunk's Trailer; на улице (Пн 01:54).",
		"Met up in person as agreed, " + place + "Street: 5th Street (near Ocean Drive); Landmark: about 300 m from Ocean Beach; Right here: Deli; indoors (Sun 23:05).": "Встреча, как договаривались. " + ru + "Улица: 5th Street (рядом с Ocean Drive); Ориентир: Ocean Beach, примерно 300 м; Прямо здесь: Deli; в помещении (Вс 23:05).",
		"Ana Ruiz came over to see Lucia Caminos in person, " + place + "indoors (07:00).":                                                                               "Визит: приходит Ана Руис, принимает Лусия Каминос. " + ru + "в помещении (07:00).",
		"Ana Ruiz picked Lucia Caminos up, " + place + "outdoors ().":                                                                                                    "Поездка: везёт Ана Руис, едет Лусия Каминос. " + ru + "на улице ().",
		"Ana Ruiz picked the player up, " + place + "outdoors ().":                                                                                                       "Поездка: везёт Ана Руис, едет игрок. " + ru + "на улице ().",
		"Ana Ruiz waved.": "Ana Ruiz waved.",
	} {
		if got := phoneNoteText(s); got != want {
			t.Errorf("%q\n got %q\nwant %q", s, got, want)
		}
	}
}

func Test_PHONE_23_PhoneShowsTheNote(t *testing.T) {
	withLanguage(t, "ru", nil)
	near := strings.Replace(meetingNote, "Lewis Street; Landmark: at", "Lewis Boulevard North (near Ocean Drive); Landmark: about 300 m from", 1)
	if p := phoneParts([]PhoneMsg{{Text: near}}); len(p) < 2 || !strings.HasSuffix(p[0].Text, "Landmark:") {
		t.Fatalf("the English note is not cut inside a label: %q", p[0].Text)
	}
	harbor := strings.Replace(meetingNote, "Lewis Street; Landmark: at Dunk's Trailer", "Lewis Boulevard North; Landmark: at Old Lewis Pawn & Gun - Port Gellhorn", 1)
	if p := phoneParts([]PhoneMsg{{Text: phoneNoteText(harbor)}}); len(p) < 2 || !strings.HasSuffix(p[0].Text, "- Port") {
		t.Fatalf("the Russian note is not cut inside a place name: %q", p[0].Text)
	}
	keys := phoneContacts(t, 3)
	for i, note := range []string{meetingNote, near, harbor} {
		key := keys[i]
		phoneNote(key, note)
		appendMsg(key, PhoneMsg{From: "npc", Text: "Ran into each other in person, he said", Time: time.Now(), Read: true})
		for _, version := range []string{"tile", "native", "standalone"} {
			t.Run(version, func(t *testing.T) {
				withPhone(t, version != "standalone")
				openThread(key)
				uiMu.Lock()
				phoneFromTile = version == "tile"
				uiMu.Unlock()
				t.Cleanup(func() { uiMu.Lock(); phoneFromTile = false; uiMu.Unlock() })
				screen := phoneScreen(version != "standalone")
				if version == "standalone" {
					for _, w := range []string{"Случайная встреча", "Port", "Gellhorn", "Ориентир", "(Пн"} {
						if !strings.Contains(screen, w) {
							t.Errorf("no %q", w)
						}
					}
				} else {
					var shown []string
					for _, it := range strings.Split(screen, "\x1D") {
						if f := strings.Split(it, "\x1F"); f[0] == "e" {
							shown = append(shown, f[1])
						}
					}
					if got := strings.Join(shown, " "); got != phoneNoteText(note) {
						t.Errorf("the note is shown as %q", got)
					}
				}
				for _, w := range []string{"Country", "Area:", "Landmark", "outdoors", "300 m from", "(Mon"} {
					if strings.Contains(screen, w) {
						t.Errorf("%q is left in English", w)
					}
				}
				if !strings.Contains(screen, "Ran into each other") {
					t.Error("a contact's own message was changed")
				}
				if th := thread(key); th[len(th)-2].Text != note {
					t.Errorf("the stored note became %q", th[len(th)-2].Text)
				}
			})
		}
	}
}

func Test_PHONE_24_ListShowsTheNote(t *testing.T) {
	keys := phoneContacts(t, 1)
	phoneNote(keys[0], meetingNote)
	for lang, want := range map[string]string{"ru": "Случайная встреча. Страна", "en": "Ran into each other"} {
		withLanguage(t, lang, nil)
		eachVersion(t, func(t *testing.T, native bool) {
			rows := phoneList()
			uiMu.Lock()
			phoneRows = rows
			uiMu.Unlock()
			if screen := phoneScreen(native); !strings.Contains(screen, want) {
				t.Errorf("%s: the list does not show %q", lang, want)
			}
		})
	}
	if th := thread(keys[0]); th[len(th)-1].Text != meetingNote {
		t.Errorf("the stored note became %q", th[len(th)-1].Text)
	}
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
		appendMsg(keys[0], PhoneMsg{From: "event", Text: s, Time: time.Now(), Read: true})
		th := thread(keys[0])
		if got := phoneNotes(th)[len(th)-1].Text; got != want {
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
