package main

import (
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
		"Ana Ruiz died.": "Ana Ruiz died.",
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

func TestPhoneNotesTranslatesOtherEvents(t *testing.T) {
	withLanguage(t, "ru", nil)
	got := phoneNotes([]PhoneMsg{{From: "event", Text: "people who died"}, {From: "npc", Text: "people who died"}})
	if got[0].Text != "погибшие" || got[1].Text != "people who died" {
		t.Fatalf("the event shows as %q and the message as %q", got[0].Text, got[1].Text)
	}
}
