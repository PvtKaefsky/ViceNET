package main

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

type markerTalk struct {
	n     NPC
	game  *pipeGame
	reply string
}

const (
	markerAsk  = "Дай метку на карте"
	markerOwn  = "Скинь мне метку"
	madeUp     = "Клуб «Выдумка»"
	markerFrom = 900.0
)

// newMarkerTalk gives the player one contact who is far away, the places as main loads them and a stand-in game.
func newMarkerTalk(t *testing.T) *markerTalk {
	t.Helper()
	id := talkPeople(t, nil, "Mia Torres")[0]
	s := placesAsMain(t)
	s.Peds = []Ped{{ID: id, Human: true, HP: 200, X: markerFrom, Y: markerFrom}}
	m := &markerTalk{n: npcSnapshot(id), game: withFakeGame(t, s)}
	talkAI(t, func(string) string { return m.reply })
	t.Cleanup(func() {
		endPin()
		m.plan(nil)
		phoneMu.Lock()
		delete(phoneData.Threads, m.n.Key)
		phoneMu.Unlock()
	})
	return m
}

func (m *markerTalk) plan(meeting *Meeting) {
	phoneMu.Lock()
	defer phoneMu.Unlock()
	var kept []*Meeting
	for _, old := range phoneData.Meetings {
		if old.Key != m.n.Key {
			kept = append(kept, old)
		}
	}
	if meeting != nil {
		meeting.Key = m.n.Key
		kept = append(kept, meeting)
	}
	phoneData.Meetings = kept
}

func (m *markerTalk) follow(key string) {
	pinMu.Lock()
	pinCur = &livePin{Key: key, Name: "Someone", X: 5, Y: 5, Until: time.Now().Add(time.Hour)}
	pinMu.Unlock()
}

func (m *markerTalk) pinned() string {
	pinMu.Lock()
	defer pinMu.Unlock()
	if pinCur == nil {
		return ""
	}
	return pinCur.Key
}

func (m *markerTalk) clear() {
	m.game.mu.Lock()
	m.game.marker = `{"active":false}`
	m.game.mu.Unlock()
}

func (m *markerTalk) at(p Place) bool {
	m.game.mu.Lock()
	defer m.game.mu.Unlock()
	var x, y float64
	n, _ := fmt.Sscanf(m.game.marker, `{"active":true,"x":%f,"y":%f}`, &x, &y)
	return n == 2 && math.Hypot(x-p.X, y-p.Y) < 1
}

func (m *markerTalk) marked() bool {
	m.game.mu.Lock()
	defer m.game.mu.Unlock()
	return strings.Contains(m.game.marker, `"active":true`)
}

// answers sends the player's text and the contact's answer to it through the phone, and returns the green line.
func (m *markerTalk) answers(t *testing.T, player, reply string) string {
	t.Helper()
	m.clear()
	m.follow("someone else")
	appendMsg(m.n.Key, PhoneMsg{From: "player", Text: player, Time: time.Now(), Read: true})
	m.reply = reply
	npcAnswersText(m.n.Key)
	th := thread(m.n.Key)
	if last := th[len(th)-1]; last.From == "npc" {
		return last.Action
	}
	t.Fatalf("PHONE-37: no answer to %q", player)
	return ""
}

func knownPlace(t *testing.T, name string) Place {
	t.Helper()
	p, ok := placeByName(name)
	if !ok {
		t.Fatalf("no place %q", name)
	}
	return p
}

func Test_PHONE_37_MarkerEachTime(t *testing.T) {
	m := newMarkerTalk(t)
	if got := tr(placeAskMarker); got != markerAsk {
		t.Fatalf("PHONE-37: the suggestion reads %q", got)
	}
	bowling, contact := knownPlace(t, "Kingpin Bowling"), Place{X: markerFrom, Y: markerFrom}
	const directions = "Лови.\nACTION: GiveDirections PARAMS: {\"place\": \"Kingpin Bowling\"}"
	const location = "Я тут.\nACTION: ShareLocation"
	for _, c := range []struct {
		what, player, reply, line, pin string
		at                             Place
	}{
		{"directions", markerAsk, directions, "GiveDirections: Kingpin Bowling (on your map)", "", bowling},
		{"directions again", markerAsk, directions, "GiveDirections: Kingpin Bowling (on your map)", "", bowling},
		{"a location", markerAsk, location, placeSent, m.n.Key, contact},
		{"a location again", markerAsk, location, placeSent, m.n.Key, contact},
		{"no action", markerAsk, "Это Боулинг-клуб «Воротила».", "GiveDirections: Kingpin Bowling (on your map)", "", bowling},
		{"a made-up place", markerAsk, "Ну ладно.\nACTION: GiveDirections PARAMS: {\"place\": \"" + madeUp + "\"}", "GiveDirections: Kingpin Bowling (on your map)", "", bowling},
	} {
		if line := m.answers(t, c.player, c.reply); !strings.HasPrefix(line, c.line) || !m.at(c.at) || m.pinned() != c.pin {
			t.Errorf("PHONE-37: %s: the line %q, the marker %s, the pin on %q", c.what, line, m.game.marker, m.pinned())
		}
	}
	if line := m.answers(t, markerAsk, "Не скажу, сам ищи."); line != "" || m.marked() || m.pinned() != "someone else" {
		t.Errorf("PHONE-37: a refusal: the line %q, the marker %s, the pin on %q", line, m.game.marker, m.pinned())
	}
	if line := m.answers(t, markerOwn, directions); line != "" || m.marked() {
		t.Errorf("PHONE-37: the player's own words within 10 minutes: the line %q, the marker %s", line, m.game.marker)
	}
}

func Test_PHONE_37_WhereTheMarkerGoes(t *testing.T) {
	m := newMarkerTalk(t)
	bowling, gallery, port := knownPlace(t, "Kingpin Bowling"), knownPlace(t, "State Gallery"), knownPlace(t, "Port Gellhorn")
	names, plain := "Мы в Государственной галерее", "Как дела?"
	meeting := func(place, kind string, x float64) *Meeting {
		return &Meeting{Place: place, Kind: kind, State: "scheduled", X: x, Y: x}
	}
	contact := Place{X: markerFrom, Y: markerFrom}
	for _, act := range []string{"", unknownPlace(madeUp)} {
		for _, c := range []struct {
			what, last, reply string
			plan              *Meeting
			at                Place
			line              string
		}{
			{"the answer's place", names, "Боулинг-клуб «Воротила»", meeting("Port Gellhorn", "meet", 0), bowling, "GiveDirections: Kingpin Bowling (on your map)"},
			{"the last text's place", names, "Ладно", meeting("Port Gellhorn", "meet", 0), gallery, "GiveDirections: State Gallery (on your map)"},
			{"a street in the answer", names, "Живу на Бэйпойнт-роуд", nil, gallery, "GiveDirections: State Gallery (on your map)"},
			{"the planned meeting", plain, "Ладно", meeting("Port Gellhorn", "meet", 0), port, "GiveDirections: Port Gellhorn (on your map)"},
			{"the meeting's own point", plain, "Ладно", meeting("the beach", "", 40), Place{X: 40, Y: 40}, "GiveDirections: the beach (on your map)"},
			{"a meeting where the player was", plain, "Ладно", &Meeting{Place: "where " + playerName() + " is", State: "pending", X: bowling.X, Y: bowling.Y}, bowling, "GiveDirections: " + bowling.District + " (on your map)"},
			{"a meeting where the player will be", plain, "Ладно", meeting("here", "meet", 0), contact, placeSent},
			{"a visit is no meeting", plain, "Ладно", meeting("Port Gellhorn", "visit", 0), contact, placeSent},
			{"the contact", plain, "Ладно", nil, contact, placeSent},
		} {
			appendMsg(m.n.Key, PhoneMsg{From: "npc", Text: c.last, Time: time.Now(), Read: true})
			appendMsg(m.n.Key, PhoneMsg{From: "player", Text: markerAsk, Time: time.Now(), Read: true})
			m.plan(c.plan)
			m.clear()
			m.follow("someone else")
			line, pin := markerAfterAsk(m.n, c.reply, markerAsk, act), ""
			if c.line == placeSent {
				pin = m.n.Key
			}
			if !strings.HasPrefix(line, c.line) || !m.at(c.at) || m.pinned() != pin {
				t.Errorf("PHONE-37: %s after %q: the line %q, the marker %s, the pin on %q", c.what, act, line, m.game.marker, m.pinned())
			}
		}
	}
	m.clear()
	if line := markerAfterAsk(m.n, "Боулинг-клуб «Воротила»", markerAsk, "BuckPlayer: $50"); line != "BuckPlayer: $50" || !m.at(bowling) {
		t.Errorf("PHONE-37: another action: the line %q, the marker %s", line, m.game.marker)
	}
}

func Test_PHONE_45_MarkerForAnOldName(t *testing.T) {
	m := newMarkerTalk(t)
	const last = "Жду у Bowling Kingpin."
	bowling, contact := knownPlace(t, "Kingpin Bowling"), Place{X: markerFrom, Y: markerFrom}
	marks := func(what, line, pin string, at Place) {
		t.Helper()
		appendMsg(m.n.Key, PhoneMsg{From: "npc", Text: last, Time: time.Now(), Read: true})
		if got := m.answers(t, markerAsk, "Ладно"); !strings.HasPrefix(got, line) || !m.at(at) || m.pinned() != pin {
			t.Errorf("PHONE-45: %s: the line %q, the marker %s, the pin on %q", what, got, m.game.marker, m.pinned())
		}
		if th := thread(m.n.Key); th[len(th)-3].Text != last {
			t.Errorf("PHONE-45: the stored text became %q", th[len(th)-3].Text)
		}
	}
	marks("a place with the same Russian name", "GiveDirections: Kingpin Bowling (on your map)", "", bowling)
	places = slices.DeleteFunc(slices.Clone(places), func(p Place) bool { return p.Name == bowling.Name })
	marks("no place with it", placeSent, m.n.Key, contact)
}

func Test_PHONE_37_OtherTextsChangeNothing(t *testing.T) {
	m := newMarkerTalk(t)
	unchanged := func(what, player string) {
		t.Helper()
		m.clear()
		m.follow("someone else")
		if line := markerAfterAsk(m.n, "Боулинг-клуб «Воротила»", player, ""); line != "" || m.marked() || m.pinned() != "someone else" {
			t.Errorf("PHONE-37: %s: the line %q, the marker %s, the pin on %q", what, line, m.game.marker, m.pinned())
		}
	}
	unchanged("the player's own words", markerOwn)
	for _, action := range []string{"GiveDirections", "sharelocation"} {
		if !markerAgain(action, map[string]string{"_player": markerAsk}) || markerAgain(action, map[string]string{"_player": markerOwn}) ||
			markerAgain(action, map[string]string{"_player": markerAsk, "_group": "g"}) {
			t.Errorf("PHONE-37: the 10-minute rule for %s", action)
		}
	}
	if markerAgain("BuckPlayer", map[string]string{"_player": markerAsk}) {
		t.Error("PHONE-37: money is sent twice")
	}
	withLanguage(t, "en", nil)
	unchanged("another language", placeAskMarker)
}

func Test_PHONE_37_GameTakesNoMarker(t *testing.T) {
	n := npcSnapshot(talkPeople(t, nil, "Mia Torres")[0])
	placesAsMain(t)
	uiConnected(t)
	m := &markerTalk{n: n}
	m.follow("someone else")
	t.Cleanup(endPin)
	act := unknownPlace(madeUp)
	if line := markerAfterAsk(n, "Боулинг-клуб «Воротила»", markerAsk, act); line != act || m.pinned() != "someone else" {
		t.Errorf("PHONE-37: the game takes no marker: the line %q, the pin on %q", line, m.pinned())
	}
}

func Test_PHONE_37_Refusals(t *testing.T) {
	placesAsMain(t)
	for reply, want := range map[string]bool{
		"Не скажу": true, "Нет.": true, "Нет": true, "Ну нет": true, "Не дам.": true, "Обойдёшься": true, "Сам ищи": true, "Ищи сама": true, "Не буду скидывать": true, "Не могу отправить": true, "Отстань": true,
		"Метку не скину": true, "Не скажу. Кто тебя прислал?": true, "Кто тебя кинул? Отвали": true, "Не-а": true, "Нет уж.": true, "Ещё чего!": true, "Я не буду тебе метку ставить": true, "Не буду ничего скидывать": true, "Не скажу, где «Воротила»": true, "Извини, я занят": true, "Не могу сейчас говорить": true, "Не буду": true, "Не буду говорить, где «Воротила»": true, "Нет, сам ищи, не потеряешься": true,
		"I won't tell you where the Kingpin Bowling is": true, "Держи карман шире, не дам": true, "No way, find it yourself": true, "Nah, not telling": true, "Can't, sorry": true,
		"Лови": false, "Ладно": false, "Нет проблем": false, "Не дам тебе заблудиться, лови метку": false, "Метку скинул, встретить не смогу": false, "Держи, хотя я занят": false,
		"Не знаю, как объяснить, это у пирса": false, "Нет, это не там. Это Государственная галерея.": false, "Я сейчас занят, это Государственная галерея": false, "Не стану томить, это Государственная галерея": false,
		"Нет, не заблудишься, это рядом с пирсом": false, "Не могу говорить, я в Государственной галерее": false, "Врать не буду, это Государственная галерея": false, "Не дам тебе заблудиться, это у пирса": false, "Нет, не потеряешься, сейчас скину": false, "Can't wait to see you": false, "Sure": false, "There you go, you can't miss it": false,
	} {
		if got := markerRefused(reply); got != want {
			t.Errorf("PHONE-37: %q refuses: %v", reply, got)
		}
	}
}

func Test_PHONE_38_UnknownPlaceOnTheGreenLine(t *testing.T) {
	m := newMarkerTalk(t)
	line := m.answers(t, markerOwn, "Это тут.\nACTION: GiveDirections PARAMS: {\"place\": \""+madeUp+"\"}")
	if want := "Метки нет, игра не знает такого места: " + madeUp; tr(line) != want || m.marked() || m.pinned() != "someone else" {
		t.Errorf("PHONE-38: the line %q, want %q, the marker %s, the pin on %q", tr(line), want, m.game.marker, m.pinned())
	}
	if got := giveDirections(m.n, map[string]string{"place": " "}); got != "" {
		t.Errorf("PHONE-38: no name: %q", got)
	}
}

func Test_PHONE_34_GameMasterRequest(t *testing.T) {
	talkPeople(t, nil, "Mia Torres")
	placesAsMain(t).Player.X = 90000
	bob := questWordPerson(t, "vn-9037", "Bob Stone")
	setContact(bob.Key)
	t.Cleanup(func() { removeContact(bob.Key); npcMu.Lock(); delete(npcs, bob.Key); npcMu.Unlock() })
	appendMsg(bob.Key, PhoneMsg{From: "npc", Text: "Kingpin Bowling, State Gallery, Capri Concert Hall", Time: time.Now(), Read: true})
	var asked []string
	talkAI(t, func(body string) string {
		var request struct{ Messages []Msg }
		json.Unmarshal([]byte(body), &request)
		asked = append(asked, fmt.Sprint(request.Messages[len(request.Messages)-1].Content))
		return `{"contact":"none"}`
	})
	if _, err := gmText(true); err != nil || len(asked) != 1 {
		t.Fatalf("PHONE-34: %d requests, %v", len(asked), err)
	}
	before, pairs, ok := strings.Cut(asked[0], placesNote+"\n")
	for _, want := range []string{"Kingpin Bowling = Боулинг-клуб «Воротила»", "State Gallery = Государственная галерея"} {
		ok = ok && strings.Contains(pairs+"\n", want+"\n")
	}
	for _, pair := range strings.Split(pairs, "\n") {
		stored, ru, two := strings.Cut(pair, " = ")
		ok = ok && two && forkPlaces[stored] == ru && strings.Contains(before, stored)
	}
	if !ok || strings.Contains(pairs, "Capri") {
		t.Errorf("PHONE-34: the request ends with the pairs %q", pairs)
	}
}
