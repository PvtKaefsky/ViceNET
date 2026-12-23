package main

import (
	"strings"
	"testing"
	"time"
)

const (
	notesLong = "The mutter should be short and tired. Ray is alone on the pier, so he should not address anyone. It could mention the rain or the cold coffee. Keep it under twelve words and in Russian."
	notesLine = "Опять этот дождь, и кофе остыл."
)

func notesSay(t *testing.T, target string, turn *SpeechTurn, answers ...string) (id string, asked func() int) {
	t.Helper()
	id = numPeople(t, "Mia Torres")[0]
	calls := make(chan string, 16)
	talkAI(t, func(body string) string {
		calls <- body
		return answers[min(len(calls), len(answers))-1]
	})
	updateConfig(func(c *Config) { c.Thoughts = true })
	npcRespondT(id, target, "(Say something.)", 0, turn)
	return id, func() int { return len(calls) }
}

func notesSaid(id string) string {
	var said []string
	for _, l := range npcSnapshot(id).History {
		said = append(said, l.Text)
	}
	for _, l := range lastDLines(5) {
		if l.SpeakerID == id {
			said = append(said, l.Text)
		}
	}
	return strings.Join(said, "|")
}

func Test_TALK_22_NotesBeforeTheLine(t *testing.T) {
	for name, answer := range map[string]string{
		"an empty line":       notesLong + "\n\n" + notesLine,
		"a single line break": notesLong + "\n" + notesLine,
		"a thought that goes on": "THOUGHT: I need a line that fits the mood.\nIt has to sound tired, and it must not repeat the last one.\n" +
			notesLine,
	} {
		t.Run(name, func(t *testing.T) {
			id, _ := notesSay(t, "self", nil, answer)
			if got := notesSaid(id); got != notesLine+"|"+notesLine {
				t.Errorf("recorded %q", got)
			}
		})
	}
}

func Test_TALK_23_NotesAfterTheLine(t *testing.T) {
	const first, second = "Ладно, стою здесь.", "Ладно, постою, только недолго."
	answer := first + "\nACTION: WaitHere\n\nWait, the format requires a VIBE line.\n\n" + second + "\nACTION: Flee\nVIBE: 1"
	id, _ := notesSay(t, "player", nil, answer)
	if got := notesSaid(id); got != first+"|"+first {
		t.Errorf("recorded %q", got)
	}
	withLanguage(t, "ru", nil)
	kept, _ := withoutNotes(answer)
	kept, vibe, ok := splitVibe(kept)
	if speech, action, _ := splitAction(kept); speech != first || action != "WaitHere" || vibe != 1 || !ok {
		t.Errorf("%q, action %q, vibe %d", speech, action, vibe)
	}
}

func Test_TALK_23_ActionsBesideNotes(t *testing.T) {
	withLanguage(t, "ru", nil)
	for _, action := range []string{
		`GiveItemToPlayer PARAMS: {"item": "old leather jacket"}`,
		"ACTION: GiveItemToPlayer\nPARAMS: {\"item\": \"old leather jacket\"}",
		"ACTION: GiveItemToPlayer PARAMS: {\n\"item\": \"old leather jacket\"\n}",
	} {
		for _, answer := range []string{notesLong + "\n\n" + notesLine + "\n" + action, notesLine + "\n" + notesLong + "\n" + action, notesLong + "\n" + notesLine + " " + action} {
			kept, _ := withoutNotes(answer)
			if speech, name, params := splitAction(kept); speech != notesLine || name != "GiveItemToPlayer" || params["item"] != "old leather jacket" {
				t.Errorf("%q: %q, action %q %v", answer, speech, name, params)
			}
		}
	}
}

func Test_TALK_23_ActionNamedInTheNotes(t *testing.T) {
	withLanguage(t, "ru", nil)
	kept, _ := withoutNotes("I could use GiveItemToPlayer PARAMS: {\"item\": \"old leather jacket\"} but nobody asked, so no.\nНе дам.\nACTION: NONE")
	if speech, action, _ := splitAction(kept); speech != "Не дам." || action != "NONE" {
		t.Errorf("%q, action %q", speech, action)
	}
}

func Test_TALK_24_NotesInTheSameParagraph(t *testing.T) {
	withLanguage(t, "ru", nil)
	for _, answer := range []string{
		"Keep it short. The mutter should be tired and must not address anyone nearby. " + notesLine,
		"Here is the line: \"" + notesLine + "\"",
		"The player said \"Подожди здесь, я быстро\" and walks off.\n" + notesLine,
		"RESPONSE:\n" + notesLine,
		"I should write something short about the bad weather and the coffee: " + notesLine,
	} {
		kept, onlyNotes := withoutNotes(answer)
		if speech, _, _ := splitAction(kept); speech != notesLine || onlyNotes {
			t.Errorf("%q: %q", answer, speech)
		}
	}
}

func Test_TALK_24_RepairsReadTheLineWithoutNotes(t *testing.T) {
	waitTalk(t, waitCase{ask: "Подожди здесь.", answer: notesLong + "\n\nЛадно, стою.", action: "hold_here"})
	rewriteServer(t, &rewriteReply{text: "Э, ты чё творишь?! Ствол убери, пока копов", finish: "length"}, 512)
	kept, _ := withoutNotes(notesLong + "\n\n" + rewriteLine)
	if got := dialectPass(rewriteA, "", strings.TrimSpace(kept), ""); got != rewriteLine {
		t.Errorf("after a cut rewrite: %q", got)
	}
}

func Test_TALK_25_OnlyNotes(t *testing.T) {
	for target, turn := range map[string]*SpeechTurn{"self": nil, "player": {Mode: "reaction"}} {
		id, asked := notesSay(t, target, turn, notesLong+"\nACTION: NONE")
		if got := notesSaid(id); got != "" || asked() != 1 {
			t.Errorf("to %s: recorded %q after %d requests", target, got, asked())
		}
	}
}

func Test_TALK_26_ThePlayerWaits(t *testing.T) {
	id, asked := notesSay(t, "player", &SpeechTurn{Mode: "player"}, notesLong, notesLong+"\n\n"+notesLine)
	if got := notesSaid(id); got != notesLine+"|"+notesLine || asked() != 2 {
		t.Errorf("recorded %q after %d requests", got, asked())
	}
	id = numPeople(t, "Mia Torres")[0]
	s := *currentWorld()
	g := withFakeGame(t, &s)
	talkAI(t, func(string) string { return notesLong })
	npcRespondT(id, "player", "(Say something.)", 0, &SpeechTurn{Mode: "player"})
	if got := notesSaid(id); got != "" {
		t.Errorf("recorded %q", got)
	}
	const notice = "Mia Torres молчит: ИИ прислал только свои заметки"
	eventually(t, "the notice", 5*time.Second, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return strings.Contains(strings.Join(g.cmds, "\n"), notice)
	})
}

func Test_TALK_27_WhatStays(t *testing.T) {
	withLanguage(t, "ru", nil)
	for _, answer := range []string{
		"Coño, ты где был? Встретимся у Traders Union.",
		"Жду тут:\nOcean View Motel",
		"Ну ты даёшь.\n*shrugs and looks away*",
		"OK.",
		"¡Hola, asere!",
		"THOUGHT: He is late again and I am tired of waiting for him.\nTONE: annoyed\n*вздыхает* Ну наконец-то.\nEMOTE: shrug\nVIBE: -1\nACTION: GiveItemToPlayer PARAMS: {\"item\": \"a very old and rather heavy leather jacket\"}",
		"Держи. AcceptBuck PARAMS: {\"amount\": 5000}",
		"Держи.\nGiveItemToPlayer PARAMS: {\"item\": \"old leather jacket\"}",
		"Привет.\n*nods* *smiles at the player*\nКак дела?",
		"Привет.\n*shrugs and looks away*.\nКак дела?",
		"Поставь «Video Killed the Radio Star and Other Great Hits» ещё раз.",
		"Она написала: see you at the Ocean View tonight, and don't be late.",
		"Она написала: see you at nine. Please do not be late and bring all the money tonight.",
		"Поставь «Hit me. Baby one more time is the song I really love» сегодня.",
		"«Hit me. Baby one more time is the song I really love so much» да.",
		"IN PERSON:\nЯ же рядом стою.",
		"[QUIET]\nThere is nothing for this person to say here right now.",
	} {
		if kept, onlyNotes := withoutNotes(answer); kept != answer || onlyNotes {
			t.Errorf("%q became %q", answer, kept)
		}
	}
}

func Test_TALK_28_LatinGameLanguages(t *testing.T) {
	for _, lang := range []string{"en", "es", "tr"} {
		withLanguage(t, lang, nil)
		if kept, onlyNotes := withoutNotes(notesLong); kept != notesLong || onlyNotes {
			t.Errorf("%s: %q", lang, kept)
		}
	}
}

func Test_TALK_29_ReactionsAndLinesMadeAhead(t *testing.T) {
	for answer, want := range map[string]string{notesLong + "\n\n" + notesLine: notesLine, notesLong: ""} {
		id := numPeople(t, "Mia Torres")[0]
		talkAI(t, func(string) string { return answer })
		reactAs(currentWorld(), currentWorld().Peds[0], "A car crashed nearby.", false)
		if got := notesSaid(id); got != strings.Trim(want+"|"+want, "|") {
			t.Errorf("the reaction to %q: recorded %q", answer, got)
		}
		prepArrival(id, "(You came to see the player.)", false)
		prepMu.Lock()
		got := prepLines[id].line
		delete(prepLines, id)
		prepMu.Unlock()
		if got != want {
			t.Errorf("made ahead from %q: %q", answer, got)
		}
	}
}

func Test_TALK_30_TextMessages(t *testing.T) {
	const english = "I had to leave the bar early tonight, but call me tomorrow around noon."
	id := talkPeople(t, nil, "Mia Torres")[0]
	key := npcSnapshot(id).Key
	s := *currentWorld()
	s.Peds = nil
	setWorld(&s)
	group := &PhoneGroup{ID: "notes", Name: "Notes", Members: []string{key}}
	for answer, want := range map[string]string{notesLong + "\n\n" + notesLine: notesLine, english: english} {
		talkAI(t, func(string) string { return answer })
		for where, send := range map[string]func(){
			key:                    func() { npcAnswersText(key) },
			groupPrefix + group.ID: func() { groupReplyU(group, key, false, false) },
		} {
			send()
			if th := thread(where); len(th) == 0 || th[len(th)-1].Text != want {
				t.Errorf("%s, the answer %q: %+v", where, answer, th)
			}
		}
	}
}
