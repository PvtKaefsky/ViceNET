package main

import (
	"fmt"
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
	{"Ran into each other in person, " + notePlace + "Area: Towns, Port Gellhorn; Street: Lewis St; Landmark: at Dunk's Trailer; outdoors (Mon 01:54).",
		"Ran into each other · Dunk's Trailer · Mon 01:54", "Случайная встреча · Dunk's Trailer · Пн 01:54"},
	{"Met up in person as agreed, " + notePlace + "Street: 5th Street (near Ocean Drive); Landmark: about 300 m from Ocean Beach; Right here: Deli; indoors (Sun 23:05).",
		"Met up · near Ocean Beach · Sun 23:05", "Встреча, как договаривались · рядом с Оушен-Бич · Вс 23:05"},
	{"Ana Ruiz came over to see Lucia Caminos in person, " + notePlace + "Street: 5th Street (near Ocean Drive); indoors (07:00).",
		"Ana Ruiz came over to see Lucia Caminos · 5th Street", "Визит: приходит Ана Руис, принимает Лусия Каминос · 5th Street"},
	{"Ana Ruiz picked Lucia Caminos up, " + notePlace + "Area: Vice City, Bayside; outdoors ().",
		"Ana Ruiz picked Lucia Caminos up · Vice City, Bayside", "Поездка: везёт Ана Руис, едет Лусия Каминос · Вайс-Сити, Бэйсайд"},
	{"Ana Ruiz picked the player up, " + notePlace + "Area: Vice City, Bayside; outdoors ().",
		"Ana Ruiz picked the player up · Vice City, Bayside", "Поездка: везёт Ана Руис, едет игрок · Вайс-Сити, Бэйсайд"},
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

// openConversation opens the conversation key on the native phone until the test ends.
func openConversation(t *testing.T, key string) {
	t.Helper()
	withPhone(t, true)
	openThread(key)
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
	openConversation(t, keys[0])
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
		`Diana named the group "Ocean Beach"`:                                             "Новое название группы: «Оушен-Бич»",
		"In person: Kyle asked about Ocean Beach. Then he left.":                          "При встрече: Kyle asked about Оушен-Бич.",
		"Planned: meeting you at Ocean Beach at 3:04 PM.":                                 "План: встреча (Оушен-Бич), в 15:04.",
		"The meeting at Ocean Beach didn't happen: Diana and Kyle never met up there.":    "Встреча не состоялась (Оушен-Бич): Диана и Кайл там не увиделись.",
		"Planned: meeting you at Peacock Bay North Rooftop Bar at 3:04 PM.":               "План: встреча (Пикок-Бэй, северный бар), в 15:04.",
		"Planned: meeting you at Capri Police Impound at 3:04 PM.":                        "План: встреча (Штрафстоянка полиции Капри), в 15:04.",

		"In person: You drove to Sugar Mill and talked. Then home.":                                                      "При встрече: You drove to Очистительный завод A. C. and talked.",
		"In person: Kyle told you a long story about boats and the weather, then you both walked home past Ocean Beach.": "При встрече: Kyle told you a long story about boats and the weather, then you both walked home past Оу…",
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

// placeShown stores m as the only message of the conversation key and checks, in both phone versions, that its text and
// its action line show as text and action, and that the stored message keeps its own.
func placeShown(t *testing.T, key string, m PhoneMsg, text, action string) {
	t.Helper()
	phoneMu.Lock()
	delete(phoneData.Threads, key)
	phoneMu.Unlock()
	m.Time, m.Read = time.Now(), true
	appendMsg(key, m)
	eachVersion(t, func(t *testing.T, native bool) {
		openThread(key)
		screen := phoneScreen(native)
		if !native {
			var drawn []string
			for _, l := range strings.Split(screen, "\n") {
				if f := strings.Split(l, "\t"); f[0] == "T" {
					drawn = append(drawn, f[len(f)-1])
				}
			}
			for _, w := range []string{text, action} {
				if !strings.Contains(strings.Join(drawn, " "), w) {
					t.Errorf("PHONE-33: the standalone phone does not show %q", w)
				}
			}
			return
		}
		for _, it := range strings.Split(screen, "\x1D") {
			if f := strings.Split(it, "\x1F"); f[0] == "m<" || f[0] == "m>" || f[0] == "e" {
				if want := strings.NewReplacer("…", "...", "–", "-").Replace(text); f[1] != want || f[3] != action {
					t.Errorf("PHONE-33: the phone shows %q with %q, want %q with %q", f[1], f[3], want, action)
				}
				return
			}
		}
		t.Errorf("PHONE-33: the phone does not show %q", text)
	})
	for _, c := range phoneList() {
		if want := map[string]string{"player": tr("You:") + " "}[m.From] + text; c.Key == key && phoneSub(c) != want {
			t.Errorf("PHONE-33: the list shows %q, want %q", phoneSub(c), want)
		}
	}
	if th := thread(key); th[0].Text != m.Text || th[0].Action != m.Action {
		t.Errorf("PHONE-33: the stored message became %q with %q", th[0].Text, th[0].Action)
	}
}

func Test_PHONE_33_TextsAndActionLines(t *testing.T) {
	placesAsMain(t)
	key := phoneContacts(t, 1)[0]
	for _, c := range []struct{ from, text, action, ru, ruAction, enAction string }{
		{"npc", "Meet me at Ocean Beach.", "MeetPlayer: Ocean Beach", "Meet me at Оушен-Бич.", "Встреча: Оушен-Бич", "Meeting at Ocean Beach"},
		{"player", "Is Ocean Beach far?", "", "Is Оушен-Бич far?", "", ""},
		{"npc", "Not Capri Concert Hall, just Capri.", "", "Not Capri Concert Hall, just Капри.", "", ""},
		{"npc", "Жду, Склад Paper Boys.", "", "Жду, Склад Paper Boys.", "", ""},
		{"npc", "On the map", "GiveDirections: Ocean Beach (on your map)", "", "На карте: Оушен-Бич", ""},
		{"npc", "On the map", "GiveDirections: Ocean Beach (on your map) (place: Оушен-Бич)", "", "На карте: Оушен-Бич", ""},
		{"npc", "On the map", "GiveDirections: West Vice-Dale County (on your map) (place: Vice-Dale (the west))", "", "На карте: Запад округа Вайс-Дейл", ""},
		{"npc", "Never heard of it", "GiveDirections: Capri Concert Hall (not a place the game knows)", "", "Метки нет, игра не знает такого места: Capri Concert Hall", ""},
		{"npc", "I am here", "Sent their location", "", "Точка на карте", ""},
		{"npc", "I am here", "Sent their location (Ocean Beach)", "", "Точка на карте: Оушен-Бич", ""},
		{"npc", "I am here", "Sent their location (about 300 m from Ocean Beach)", "", "Точка на карте: примерно 300 м, ориентир: Оушен-Бич", ""},
		{"npc", "I am here", "Sent their location (about 300 m from Ocean Beach, Port Gellhorn)", "", "Точка на карте: примерно 300 м, ориентир: Оушен-Бич, Порт-Геллхорн", ""},
	} {
		m := PhoneMsg{From: c.from, Text: c.text, Action: c.action}
		withLanguage(t, "ru", nil)
		placeShown(t, key, m, firstNonEmpty(c.ru, c.text), c.ruAction)
		for _, q := range queued() {
			if strings.Contains(c.text+c.action+c.ruAction, q) {
				t.Errorf("PHONE-33: queued for the AI translator: %q", q)
			}
		}
		withLanguage(t, "en", nil)
		placeShown(t, key, m, c.text, firstNonEmpty(c.enAction, c.action))
	}
}

func Test_PHONE_33_Notes(t *testing.T) {
	placesAsMain(t)
	key := phoneContacts(t, 1)[0]
	const met, at, near, end = "Ran into each other in person, " + notePlace, "Landmark: at ", "Landmark: about 300 m from ", "; outdoors (Mon 01:54)."
	for _, c := range []struct{ stored, ru, en string }{
		{"Planned: meeting you at Ocean Beach at 3:04 PM.", "План: встреча (Оушен-Бич), в 15:04.", "Planned: meeting you at Ocean Beach at 3:04 PM."},
		{met + at + "Future Leonida Art Museum Bar" + end, "Случайная встреча · ФУМИЛ, бар · Пн 01:54",
			"Ran into each other · Future Leonida Art Museum Bar · Mon 01:54"},
		{met + at + "Griffin - Loop Range - Advanced Challenge" + end, "Случайная встреча · «Гриффин» – стрельбище «Петля» – испыта… · Пн 01:54",
			"Ran into each other · Griffin - Loop Range - Advanced Challen… · Mon 01:54"},
		{met + near + "Griffin - Villa Range - Intermediate" + end, "Случайная встреча · рядом с «Гриффин» – стрельбище «Вилла» – с… · Пн 01:54",
			"Ran into each other · near Griffin - Villa Range - Intermedia… · Mon 01:54"},
		{met + at + "Arcadia Towers (N)" + end, "Случайная встреча · Аркадия-Тауэрс · Пн 01:54", "Ran into each other · Arcadia Towers · Mon 01:54"},
		{met + near + "Arcadia Towers (N)" + end, "Случайная встреча · рядом с Аркадия-Тауэрс · Пн 01:54", "Ran into each other · near Arcadia Towers · Mon 01:54"},
		{met + at + "Capri Concert Hall" + end, "Случайная встреча · Capri Concert Hall · Пн 01:54", "Ran into each other · Capri Concert Hall · Mon 01:54"},
	} {
		m := PhoneMsg{From: "event", Text: c.stored, Source: "in-person"}
		withLanguage(t, "ru", nil)
		placeShown(t, key, m, c.ru, "")
		withLanguage(t, "en", nil)
		placeShown(t, key, m, c.en, "")
		if got := forPlayer(thread(key))[0].Text; got != c.en {
			t.Errorf("PHONE-33: the API gives %q, want %q", got, c.en)
		}
	}
}

func Test_PHONE_45_OldNamesInAnEarlierSave(t *testing.T) {
	placesAsMain(t)
	key := phoneContacts(t, 1)[0]
	const met, end = "Ran into each other in person, " + notePlace, "; outdoors (Mon 01:54)."
	for _, c := range []struct {
		m                      PhoneMsg
		ru, ruAction, en, enDo string
	}{
		{PhoneMsg{From: "npc", Text: "Жду у Bowling Kingpin.", Action: "GiveDirections: Garage 7th Avenue (on your map)"},
			"Жду у Боулинг-клуб «Воротила».", "На карте: Гараж на 7-й авеню", "Жду у Bowling Kingpin.", "GiveDirections: Garage 7th Avenue (on your map)"},
		{PhoneMsg{From: "npc", Text: "Here", Action: "GiveDirections: District Vice-Dale (West) (on your map) (place: Vice-Dale (the west))"},
			"Here", "На карте: Запад округа Вайс-Дейл", "Here", "GiveDirections: District Vice-Dale (West) (on your map) (place: Vice-Dale (the west))"},
		{PhoneMsg{From: "event", Source: "in-person", Text: "Planned: meeting you at Bar in Terraço Peacock Bay (North) at 3:04 PM."},
			"План: встреча (Пикок-Бэй, северный бар), в 15:04.", "", "Planned: meeting you at Bar in Terraço Peacock Bay (North) at 3:04 PM.", ""},
		{PhoneMsg{From: "event", Source: "in-person", Text: "Planned: meeting you at Police Impound, Capri at 3:04 PM."},
			"План: встреча (Штрафстоянка полиции Капри), в 15:04.", "", "Planned: meeting you at Police Impound", ""},
		{PhoneMsg{From: "event", Source: "in-person", Text: met + "Landmark: at District Vice-Dale (West)" + end},
			"Случайная встреча · Запад округа Вайс-Дейл · Пн 01:54", "", "Ran into each other · District Vice-Dale · Mon 01:54", ""},
		{PhoneMsg{From: "event", Source: "in-person", Text: met + "Landmark: about 300 m from Saguão E of the Airport of Vice City" + end},
			"Случайная встреча · рядом с МАВС, зал E · Пн 01:54", "", "Ran into each other · near Saguão E of the Airport of Vice Ci… · Mon 01:54", ""},
	} {
		withLanguage(t, "ru", nil)
		placeShown(t, key, c.m, c.ru, c.ruAction)
		withLanguage(t, "en", nil)
		placeShown(t, key, c.m, c.en, c.enDo)
	}
}

func Test_PHONE_45_OldNameOnAJobCard(t *testing.T) {
	for lang, want := range map[string]string{"ru": "Место: Боулинг-клуб «Воротила»", "en": "Location: Bowling Kingpin"} {
		t.Run(lang, func(t *testing.T) {
			card := questTextCard(questTextCast(t, lang))
			card.Locations["pickup"].Label = "Bowling Kingpin"
			q := questTextOffered(t, card, "Выручай")
			if lines, _ := questCardLines(q.ID); !strings.Contains(strings.Join(lines, "\n"), want) {
				t.Errorf("PHONE-45: the card shows %q, want %q in it", lines, want)
			}
			if l := questTextState(q.ID).Locations["pickup"].Label; l != "Bowling Kingpin" {
				t.Errorf("PHONE-45: the stored place became %q", l)
			}
		})
	}
}

func Test_PHONE_33_LongConversation(t *testing.T) {
	placesAsMain(t)
	key := phoneContacts(t, 1)[0]
	for i := range 60 {
		appendMsg(key, PhoneMsg{From: "npc", Text: fmt.Sprintf("Ocean Beach %d", i), Time: time.Now(), Read: true})
	}
	withLanguage(t, "ru", nil)
	eachVersion(t, func(t *testing.T, native bool) {
		openThread(key)
		for _, phoneScroll = range []int{0, 5, 30, 70} {
			if screen := phoneScreen(native); strings.Contains(screen, "Ocean") {
				t.Errorf("PHONE-33: scrolled by %d, the phone shows a stored name", phoneScroll)
			} else if phoneScroll < 60 && !strings.Contains(screen, "Оушен-Бич") {
				t.Errorf("PHONE-33: scrolled by %d, the phone does not show the Russian name", phoneScroll)
			}
		}
	})
}

func Test_PHONE_44_MeetingAfterTheLastMessage(t *testing.T) {
	keys := phoneContacts(t, 3)
	withLanguage(t, "ru", nil)
	phoneNote(keys[1], shortNotes[0].stored)
	want := shortNotes[0].ru
	eachVersion(t, func(t *testing.T, native bool) {
		rows := phoneList()
		uiMu.Lock()
		phoneRows = rows
		uiMu.Unlock()
		var order []string
		for _, c := range rows {
			if slices.Contains(keys, c.Key) {
				order = append(order, c.Key)
			}
			if got := phoneSub(c); c.Key == keys[1] && got != want {
				t.Errorf("the row shows %q, want %q", got, want)
			}
		}
		if !slices.Equal(order, keys) {
			t.Errorf("the list's order is %v, want %v", order, keys)
		}
		if start := string([]rune(want)[:15]); !strings.Contains(phoneScreen(native), start) {
			t.Errorf("the list does not show %q", start)
		}
	})
}
