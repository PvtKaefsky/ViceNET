package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	notesLong = "The mutter should be short and tired. Ray is alone on the pier, so he should not address anyone. It could mention the rain or the cold coffee. Keep it under twelve words and in Russian."
	notesAsk  = "(Say something about rain.)"
	notesLine = "Опять этот дождь, и кофе остыл."
	notesName = "Ray is muttering alone at the motel, sweating, staring at the Taco Bomb direction and the Митчел thing again. " +
		"He should say something new: maybe about the heat, the dead AC, or the sweaty guy by the wall. " +
		"Keep it under 15 words, Russian, Southern-flavored."
	notesQuotes = "Ray is alone, muttering, so this is a mutter, not a reply. Mood: hot, hungry, tacos still not out, " +
		"worried about Mitchel and Hector. Avoid repeating \"Митчел\", \"мужик\", \"тако бы щас\". Something new: the heat, " +
		"the hat, or the Sandking's brake job. Keep it short, Russian, crude-ish."
	notesFormat = "Wait, the format requires the ACTION line after dialogue, then TONE and VIBE. Let me restate correctly."
)

// notesSay has Mia Torres speak while the model gives answers in turn, the last one again and again. Only requests with
// notesAsk get one and are counted.
func notesSay(t *testing.T, target string, turn *SpeechTurn, answers ...string) (id string, asked func() int) {
	t.Helper()
	id = numPeople(t, "Mia Torres")[0]
	calls := make(chan string, 16)
	talkAI(t, func(body string) string {
		if !strings.Contains(body, notesAsk) {
			return "OK."
		}
		calls <- body
		return answers[min(len(calls), len(answers))-1]
	})
	updateConfig(func(c *Config) { c.Thoughts = true })
	npcRespondT(id, target, notesAsk, 0, turn)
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
		"a Russian name":      notesName + "\n\n" + notesLine + "\n\nTONE: annoyed",
		"quoted Russian":      notesQuotes + "\n\n" + notesLine + "\n\nTONE: annoyed\n\nEMOTE: sweat",
		"a thought that goes on": "THOUGHT: I need a line that fits the mood.\nIt has to sound tired, and it must not repeat the last one.\n" +
			notesLine,
	} {
		t.Run(name, func(t *testing.T) {
			id, _ := notesSay(t, "self", &SpeechTurn{}, answer)
			if got := notesSaid(id); got != notesLine+"|"+notesLine {
				t.Errorf("recorded %q", got)
			}
		})
	}
}

func Test_TALK_23_NotesAfterTheLine(t *testing.T) {
	const first, second = "Ладно, стою здесь.", "Ладно, постою, только недолго."
	answer := first + "\n\nWaitHere\n\n" + notesFormat + "\n\n" + second + "\nTONE: amused\nACTION: Flee\nVIBE: 1"
	id, _ := notesSay(t, "player", &SpeechTurn{}, answer)
	if got := notesSaid(id); got != first+"|"+first {
		t.Errorf("recorded %q", got)
	}
	withLanguage(t, "ru", nil)
	kept, _ := withoutNotes(answer, "Mia Torres")
	kept, vibe, ok := splitVibe(kept)
	kept, _ = splitTone(kept)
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
		for _, answer := range []string{notesLong + "\n\n" + notesLine + "\n" + action, notesLine + "\n" + notesName + "\n" + notesLine + "\n" + action, notesLine + "\n" + notesLong + "\n" + action, notesLong + "\n" + notesLine + " " + action} {
			kept, _ := withoutNotes(answer, "Mia Torres")
			if speech, name, params := splitAction(kept); speech != notesLine || name != "GiveItemToPlayer" || params["item"] != "old leather jacket" {
				t.Errorf("%q: %q, action %q %v", answer, speech, name, params)
			}
		}
	}
}

func Test_TALK_23_ActionNamedInTheNotes(t *testing.T) {
	withLanguage(t, "ru", nil)
	kept, _ := withoutNotes("Не дам.\n"+notesFormat+"\nWaitHere", "Mia Torres")
	if speech, action, _ := splitAction(kept); speech != "Не дам." || action != "" {
		t.Errorf("a name after the notes: %q, action %q", speech, action)
	}
	for _, notes := range []string{
		"I could use GiveItemToPlayer PARAMS: {\"item\": \"old leather jacket\"} but nobody asked, so no.",
		"He could run off, which would look like this:\nFlee\nNo, he is too tired and would rather stay.",
	} {
		kept, _ := withoutNotes(notes+"\nНе дам.\nACTION: NONE", "Mia Torres")
		if speech, action, _ := splitAction(kept); speech != "Не дам." || action != "NONE" {
			t.Errorf("%q: %q, action %q", notes, speech, action)
		}
	}
}

func Test_TALK_24_NotesInTheSameParagraph(t *testing.T) {
	withLanguage(t, "ru", nil)
	for _, answer := range []string{
		"Keep it short. The mutter should be tired and must not address anyone nearby. " + notesLine,
		"Here is the line: \"" + notesLine + "\"",
		"The player said \"Подожди здесь, я быстро\" and walks off, so Mia answers.\n" + notesLine,
		"RESPONSE:\n" + notesLine,
		"**Note** the mutter must be short, tired and stay in **Russian**.\n" + notesLine,
		"**Note**, the mutter must be short, quiet and tired today (**Russian**).\n" + notesLine,
		"I should write something short about the bad weather and the coffee: " + notesLine,
	} {
		kept, onlyNotes := withoutNotes(answer, "Mia Torres")
		if speech, _, _ := splitAction(kept); speech != notesLine || onlyNotes {
			t.Errorf("%q: %q", answer, speech)
		}
	}
}

func Test_TALK_24_RepairsReadTheLineWithoutNotes(t *testing.T) {
	waitTalk(t, waitCase{ask: "Подожди здесь.", answer: notesLong + "\n\nЛадно, стою.", action: "hold_here"})
	rewriteServer(t, &rewriteReply{text: "Э, ты чё творишь?! Ствол убери, пока копов", finish: "length"}, 512)
	kept, _ := withoutNotes(notesLong+"\n\n"+rewriteLine, "Mia Torres")
	if got := dialectPass(rewriteA, "", strings.TrimSpace(kept), ""); got != rewriteLine {
		t.Errorf("after a cut rewrite: %q", got)
	}
}

func Test_TALK_25_OnlyNotes(t *testing.T) {
	for target, turn := range map[string]*SpeechTurn{"self": {}, "player": {Mode: "reaction"}} {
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
	dupMu.Lock()
	recentNotes = nil
	clear(dupSeen)
	dupMu.Unlock()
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
		"Ты чё, опять припёрся?\nvete pa'l carajo, anda.\nДержись от меня подальше.",
		"THOUGHT: He is late again.\n*wipes sweat off his forehead under the hat brim*\nНу наконец-то.\nTONE: annoyed",
		"*wipes sweat off his forehead under the hat brim* Ну наконец-то.",
		"*wipes sweat off his forehead under the hat brim*",
		"*wipes sweat off his forehead under the hat brim* OK.",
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
		if kept, onlyNotes := withoutNotes(answer, "Mia Torres"); kept != answer || onlyNotes {
			t.Errorf("%q became %q", answer, kept)
		}
	}
}

func Test_TALK_28_LatinGameLanguages(t *testing.T) {
	for _, lang := range []string{"en", "es", "tr"} {
		withLanguage(t, lang, nil)
		if kept, onlyNotes := withoutNotes(notesLong, "Mia Torres"); kept != notesLong || onlyNotes {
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

const (
	piecesPause = "pause"
	piecesLine  = "TONE: annoyed\n" + notesLine + "\n"
)

// piecesAnswer is one answer of the model. At piecesPause in pieces the answer stops until the line is spoken, or, where
// quiet is set, for long enough to see that nothing is. Without pieces, whole is the answer.
type piecesAnswer struct {
	pieces        []string
	quiet         bool
	finish, fails string
	whole         string
}

type piecesTalk struct {
	id      string
	game    *pipeGame
	early   atomic.Int32
	mu      sync.Mutex
	streams []bool
	limits  []any
}

// piecesSay has a companion of the player answer notesAsk in lang, while the model gives answers in turn.
func piecesSay(t *testing.T, lang, target string, turn *SpeechTurn, answers ...piecesAnswer) *piecesTalk {
	t.Helper()
	return piecesSayAs(t, "Mia Torres", "", lang, target, turn, answers...)
}

func piecesSayAs(t *testing.T, who, form, lang, target string, turn *SpeechTurn, answers ...piecesAnswer) *piecesTalk {
	t.Helper()
	p := &piecesTalk{id: numPeople(t, who)[0]}
	var names map[string]string
	if form != "" {
		names = map[string]string{nameFormKey + who: form}
	}
	withLanguage(t, lang, names)
	s := *currentWorld()
	p.game = withFakeGame(t, &s)
	worldMu.Lock()
	lastSnapAt, lastGTMove = time.Now(), time.Now()
	worldMu.Unlock()
	speechQ = make(chan *utterance, 8)
	withNPC(p.id, func(n *NPC) { n.Following, n.Waiting = true, false })
	t.Cleanup(func() {
		withNPC(p.id, func(n *NPC) { n.Following, n.Waiting, n.PCHash = false, false, "" })
		companionPackages(p.id, false, false)
	})
	talkAI(t, func(string) string { return "OK." })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var in map[string]any
		_ = json.Unmarshal(b, &in)
		a := piecesAnswer{whole: "OK."}
		if strings.Contains(string(b), notesAsk) {
			p.mu.Lock()
			a = answers[min(len(p.streams), len(answers)-1)]
			p.streams, p.limits = append(p.streams, in["stream"] == true), append(p.limits, in["max_tokens"])
			p.mu.Unlock()
		}
		if in["stream"] != true {
			_, _ = io.WriteString(w, `{"choices":[{"message":{"content":`+jsonQuote(a.whole)+`}}]}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		send := func(data string) {
			_, _ = io.WriteString(w, "data: "+data+"\n\n")
			w.(http.Flusher).Flush()
		}
		for _, piece := range a.pieces {
			if piece != piecesPause {
				send(`{"choices":[{"delta":{"content":` + jsonQuote(piece) + `}}]}`)
				continue
			}
			wait := 5 * time.Second
			if a.quiet {
				wait = 300 * time.Millisecond
			}
			for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
				if notesSaid(p.id) != "" {
					p.early.Add(1)
					break
				}
			}
		}
		if a.fails != "" {
			send(`{"error":{"message":` + jsonQuote(a.fails) + `}}`)
			return
		}
		send(`{"choices":[{"delta":{},"finish_reason":` + jsonQuote(a.finish) + `}]}`)
		send("[DONE]")
	}))
	t.Cleanup(srv.Close)
	updateConfig(func(c *Config) {
		c.Thoughts, c.Emotes, c.EmoteMetaPick, c.ActionsEnabled, c.EmbeddedActions = true, true, false, true, true
		role := c.Roles["default"]
		role.MaxTokens = 200
		c.Roles["default"] = role
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				c.Providers[i].BaseURL = srv.URL + "/v1"
			}
		}
	})
	npcRespondT(p.id, target, notesAsk, 0, turn)
	return p
}

// check fails the test unless line, or nothing where it is empty, was said once, early or not, after asked requests.
func (p *piecesTalk) check(t *testing.T, line string, early bool, asked int) {
	t.Helper()
	want, voiced := "", []string(nil)
	if line != "" {
		want = line + "|" + line
	}
	for len(speechQ) > 0 {
		u := <-speechQ
		close(u.started)
		voiced = append(voiced, u.text)
	}
	if got := notesSaid(p.id); got != want || strings.Join(voiced, "|") != line {
		t.Errorf("recorded %q, voiced %q, want %q", got, voiced, line)
	}
	if got := p.early.Load() > 0; got != early {
		t.Errorf("spoken before the end: %v, want %v", got, early)
	}
	if len(p.streams) != asked {
		t.Errorf("%d requests, want %d", len(p.streams), asked)
	}
}

func Test_TALK_37_CleanAnswerInPieces(t *testing.T) {
	for lang, line := range map[string]string{"ru": notesLine, "en": "Rain again, and the coffee's cold."} {
		t.Run(lang, func(t *testing.T) {
			p := piecesSay(t, lang, "player", &SpeechTurn{Mode: "player"}, piecesAnswer{pieces: []string{
				"TONE: ann", "oyed\n" + line[:10], line[10:] + "\nTHOU", "GHT: Again", piecesPause, " this rain.\nEMOTE: shrug\nACTION: WaitHere\nVIBE: 1"}})
			p.check(t, line, true, 1)
			n := npcSnapshot(p.id)
			if len(n.Thoughts) != 0 {
				t.Errorf("thoughts %+v", n.Thoughts)
			}
			eventually(t, "the vibe", 5*time.Second, func() bool {
				rpMu.Lock()
				defer rpMu.Unlock()
				return rpExchanges[n.Key] == 1 && rpLastVibe[n.Key] == 1
			})
			eventually(t, "the emote", 5*time.Second, func() bool {
				emoteMu.Lock()
				defer emoteMu.Unlock()
				return slices.ContainsFunc(emoteLog, func(e EmoteSearch) bool { return e.Line == line && e.Query == "shrug" })
			})
			eventually(t, "the action", 5*time.Second, func() bool {
				p.game.mu.Lock()
				defer p.game.mu.Unlock()
				return strings.Contains(strings.Join(p.game.cmds, "\n"), "hold_here")
			})
		})
	}
}

func Test_TALK_37_CopiedHeadingInPieces(t *testing.T) {
	for heading, line := range map[string]string{"FIRST line, how you say it:": "Get lost.", "First line:": notesLine} {
		p := piecesSay(t, "en", "player", &SpeechTurn{Mode: "player"}, piecesAnswer{pieces: []string{
			heading + "\nTONE: annoyed\n" + line, "\nTHOUGHT: Again.\n", piecesPause, "ACTION: WaitHere\nVIBE: 1"}})
		p.check(t, line, true, 1)
	}
}

func Test_TALK_38_NotesAfterTheLineInPieces(t *testing.T) {
	const second = "\nЛадно, пусть льёт."
	p := piecesSay(t, "ru", "player", &SpeechTurn{}, piecesAnswer{quiet: true, pieces: []string{piecesLine, notesFormat + second + "\n", "THOUGHT: Again", piecesPause, " this rain.\n"}})
	p.check(t, notesLine, false, 1)
	p = piecesSay(t, "ru", "player", &SpeechTurn{}, piecesAnswer{pieces: []string{piecesLine, "THOUGHT: Again this", piecesPause, " rain.\nVIBE: 1\n", notesFormat + second}})
	p.check(t, notesLine, true, 1)
}

func Test_TALK_39_NotesBeforeTheLineInPieces(t *testing.T) {
	for name, pieces := range map[string][]string{
		"before the tone":          {notesLong + "\n", piecesLine, "THOUGHT: Again", piecesPause, " this rain."},
		"after the tone":           {"TONE: annoyed\n", notesLong + "\n", notesLine + "\n", "THOUGHT: Again", piecesPause, " this rain."},
		"on the line":              {"TONE: annoyed\n", notesLong + " " + notesLine + "\n", "THOUGHT: Again", piecesPause, " this rain."},
		"short, ending in a colon": {"TONE: annoyed\nMy answer:\n", notesLine + "\n", "THOUGHT: Again", piecesPause, " this rain."},
	} {
		t.Run(name, func(t *testing.T) {
			p := piecesSay(t, "ru", "player", &SpeechTurn{}, piecesAnswer{quiet: true, pieces: pieces})
			p.check(t, notesLine, false, 1)
		})
	}
}

func Test_TALK_39_ThinkingInPieces(t *testing.T) {
	p := piecesSay(t, "ru", "player", &SpeechTurn{}, piecesAnswer{quiet: true, pieces: []string{
		"<think>\nTONE: calm\nНет, не так.\nTHOUGHT: no\n", piecesPause, "</think>\n", piecesLine + "THOUGHT: Again this rain."}})
	p.check(t, notesLine, false, 1)
}

func Test_TALK_40_OnlyNotesInPieces(t *testing.T) {
	for name, only := range map[string]string{
		"one long line":   notesLong,
		"two short lines": "The user greets me.\nI should answer in character.",
	} {
		t.Run(name, func(t *testing.T) {
			notes := piecesAnswer{quiet: true, pieces: []string{"TONE: annoyed\n", only + "\n", "THOUGHT: Again", piecesPause, " this rain."}}
			p := piecesSay(t, "ru", "player", &SpeechTurn{Mode: "player"}, notes, piecesAnswer{quiet: true, pieces: []string{notesLong + "\n", piecesLine}})
			p.check(t, notesLine, false, 2)
			p = piecesSay(t, "ru", "self", &SpeechTurn{}, notes)
			p.check(t, "", false, 1)
		})
	}
}

func Test_TALK_41_EmptyAnswerInPieces(t *testing.T) {
	for _, finish := range []string{"stop", "length"} {
		t.Run(finish, func(t *testing.T) {
			p := piecesSay(t, "ru", "player", &SpeechTurn{Mode: "player"}, piecesAnswer{finish: finish}, piecesAnswer{whole: notesLine})
			p.check(t, notesLine, false, 2)
			if !slices.Equal(p.streams, []bool{true, false}) || !slices.Equal(p.limits, []any{200.0, 200.0}) {
				t.Errorf("in pieces %v, token limits %v", p.streams, p.limits)
			}
		})
	}
}

func Test_TALK_42_AnswerInPiecesBreaksOff(t *testing.T) {
	for name, a := range map[string]piecesAnswer{
		"after the early line": {pieces: []string{piecesLine + "THOUGHT: Again", piecesPause}, fails: "overloaded"},
		"at the token limit":   {pieces: []string{piecesLine + "THOUGHT: Again", piecesPause}, finish: "length"},
	} {
		t.Run(name, func(t *testing.T) {
			p := piecesSay(t, "ru", "player", &SpeechTurn{Mode: "player"}, a)
			p.check(t, notesLine, true, 1)
		})
	}
	errMuteMu.Lock()
	clear(errMuted)
	errMuteMu.Unlock()
	dupMu.Lock()
	recentNotes = nil
	clear(dupSeen)
	dupMu.Unlock()
	p := piecesSay(t, "ru", "player", &SpeechTurn{Mode: "player"}, piecesAnswer{fails: "overloaded"})
	p.check(t, "", false, 2)
	eventually(t, "the notice", 5*time.Second, func() bool {
		p.game.mu.Lock()
		defer p.game.mu.Unlock()
		return strings.Contains(strings.Join(p.game.cmds, "\n"), "overloaded")
	})
}

const (
	kyleName  = "Kyle Wilson"
	kyleForm  = "Кайл Уилсон"
	kyleLine  = "Садись уже, поехали отсюда."
	kyleTells = "Кайл замечает, что игрок не торопится, и злится всё сильнее.\n\nПоэтому Кайл отвечает коротко и грубо, без лишних объяснений."
	kyleLabel = "Нужна одна короткая фраза, раздражённая, потому что игрок опоздал.\n\nОтвет:"
	kyleBeats = "*Кайл вздыхает* Ну сколько можно.\n*Кайл смотрит на часы* Мы опаздываем.\nСадись уже."
)

func kyleNamed(t *testing.T) {
	t.Helper()
	withLanguage(t, "ru", map[string]string{nameFormKey + kyleName: kyleForm})
}

func Test_TALK_31_WholeReply(t *testing.T) {
	for _, notes := range []string{kyleTells, kyleLabel} {
		id := talkPeople(t, map[string]string{kyleName: kyleForm}, kyleName)[0]
		speechQ = make(chan *utterance, 8)
		talkAI(t, func(string) string { return notes + "\n\n" + kyleLine + "\nTONE: annoyed\nACTION: NONE" })
		npcRespondT(id, "player", notesAsk, 0, &SpeechTurn{})
		if got := notesSaid(id); got != kyleLine+"|"+kyleLine {
			t.Errorf("after %q: recorded %q", notes, got)
		}
		if u := <-speechQ; u.text != kyleLine {
			t.Errorf("after %q: voiced %q", notes, u.text)
		}
	}
}

func Test_TALK_31_FightLine(t *testing.T) {
	for _, notes := range []string{kyleTells, kyleLabel} {
		id := talkPeople(t, map[string]string{kyleName: kyleForm}, kyleName)[0]
		var fights atomic.Int32
		talkAI(t, func(body string) string {
			if strings.Contains(body, "fight-model") {
				fights.Add(1)
			}
			return notes + "\n\n" + kyleLine
		})
		updateConfig(func(c *Config) {
			c.Roles["combat"] = Role{Provider: "lmstudio", Models: []ModelParam{{"fight-model", 0}}}
		})
		s := *currentWorld()
		s.Player.Shooting = true
		setWorld(&s)
		reactAs(&s, s.Peds[0], "Shots were fired nearby.", true)
		if got := notesSaid(id); got != kyleLine+"|"+kyleLine || fights.Load() != 1 {
			t.Errorf("after %q: recorded %q, %d fight requests", notes, got, fights.Load())
		}
	}
}

func Test_TALK_31_TextMessages(t *testing.T) {
	id := talkPeople(t, map[string]string{kyleName: kyleForm}, kyleName)[0]
	key := npcSnapshot(id).Key
	s := *currentWorld()
	s.Peds = nil
	setWorld(&s)
	group := &PhoneGroup{ID: "kyle", Name: "Kyle", Members: []string{key}}
	for notes, line := range map[string]string{kyleTells: kyleLine, kyleLabel: "Позвони мне завтра."} {
		talkAI(t, func(string) string { return notes + "\n\n" + line })
		for where, send := range map[string]func(){
			key:                    func() { npcAnswersText(key) },
			groupPrefix + group.ID: func() { groupReplyU(group, key, false, false) },
		} {
			send()
			if th := thread(where); len(th) == 0 || th[len(th)-1].Text != line {
				t.Errorf("%s, after %q: %+v", where, notes, th)
			}
		}
	}
}

func Test_TALK_31_ReplyInPieces(t *testing.T) {
	const tone, line, rest = "TONE: annoyed\n", kyleLine + "\n", "THOUGHT: Again"
	para, label, _ := strings.Cut(kyleLabel, "\n\n")
	for name, pieces := range map[string][]string{
		"named, the tone first":              {tone, kyleTells + "\n", line, rest, piecesPause},
		"named, a thought before the line":   {tone, kyleTells + "\n", rest, piecesPause, " he is late.\n", line, "VIBE: 1"},
		"named once, a thought between them": {tone, "Кайл злится и отвечает коротко.\n", rest, piecesPause, " he is late.\nКайл всё ещё злится.\n", line, "VIBE: 1"},
		"named, the tone between":            {kyleTells + "\n", tone, piecesPause, line, rest},
		"a label, the tone first":            {tone, kyleLabel + "\n", line, rest, piecesPause},
		"a label after the tone":             {para + "\n", tone, "THOUGHT: Late", piecesPause, " again.\n", label + "\n", line, "VIBE: 1"},
	} {
		t.Run(name, func(t *testing.T) {
			p := piecesSayAs(t, kyleName, kyleForm, "ru", "player", nil, piecesAnswer{quiet: true, pieces: pieces})
			p.check(t, kyleLine, false, 1)
		})
	}
}

func Test_TALK_31_WhatEndsTheNotes(t *testing.T) {
	kyleNamed(t)
	for answer, want := range map[string]string{
		"Kyle злится. Кайл молчит.\n" + kyleLine:                                           kyleLine,
		"Нужна злость.\n**Ответ:**\nКайл своих не бросает.\n" + kyleLine:                   "Кайл своих не бросает.\n" + kyleLine,
		"Речь:\nКайл думает.\nРеплика:\n" + kyleLine:                                       kyleLine,
		"THOUGHT: Кайл устал.\nTONE: annoyed\n" + kyleTells + "\nEMOTE: sigh\n" + kyleLine: "THOUGHT: Кайл устал.\nTONE: annoyed\nEMOTE: sigh\n" + kyleLine,
	} {
		if kept, onlyNotes := withoutNotes(answer, kyleName+" (group text)"); kept != want || onlyNotes {
			t.Errorf("%q became %q", answer, kept)
		}
	}
	withLanguage(t, "ru", map[string]string{nameFormKey + "Alena Reed": "Алёна Рид"})
	if kept, _ := withoutNotes("Алена злится, и Алёна молчит.\n"+kyleLine, "Alena Reed"); kept != kyleLine {
		t.Errorf("a name with ё: %q", kept)
	}
}

func Test_TALK_32_SpeechThatNamesTheSpeaker(t *testing.T) {
	kyleNamed(t)
	for _, answer := range []string{
		"Меня зовут Кайл. Кайл Уилсон.\nЗапомни это имя.",
		"Кайл своих не бросает.\nТак что садись.",
		"Долго же ты шёл.\n\nЯ уже думал, что ты не придёшь.\n\nЛадно, садись, поехали.",
		"Знаешь мой ответ? Ответ: нет.",
		kyleBeats,
		"Мне так и сказали: «Кайл опоздал».\nА потом ещё: \"Кайл пропал\".\nВрут они всё.",
		"Кайл злится и Кайл молчит.",
		kyleTells + "\nTONE: annoyed",
		"THOUGHT: Кайл устал.\nКайл своих не бросает.\nСадись.",
	} {
		if kept, onlyNotes := withoutNotes(answer, kyleName); kept != answer || onlyNotes {
			t.Errorf("%q became %q", answer, kept)
		}
	}
	withLanguage(t, "zh", map[string]string{})
	if kept, _ := withoutNotes("Ответ:\n你好", kyleName); kept != "Ответ:\n你好" {
		t.Errorf("in Chinese: %q", kept)
	}
}

func Test_TALK_32_BeatsInPieces(t *testing.T) {
	p := piecesSayAs(t, kyleName, kyleForm, "ru", "player", nil, piecesAnswer{pieces: []string{"TONE: annoyed\n", kyleBeats + "\n", "THOUGHT: Late", piecesPause, " again."}})
	p.check(t, strings.ReplaceAll(kyleBeats, "\n", " "), true, 1)
}

func Test_TALK_34_NotesThatQuoteTheLine(t *testing.T) {
	kyleNamed(t)
	for _, notes := range []string{
		"I had: \"Садись, поехали.\" but that is too close to the last one, so make it ruder.",
		"First version: «Садись, поехали.» Too soft. He is angry. Make it short and rude.",
		"The last one was: “Садись, поехали.” Too close. I should write something shorter and a lot ruder this time.",
	} {
		kept, onlyNotes := withoutNotes("TONE: annoyed\n"+notes+"\n"+kyleLine, kyleName)
		if kept != "TONE: annoyed\n"+kyleLine || onlyNotes {
			t.Errorf("after %q: %q", notes, kept)
		}
		if !holdsNotes("TONE: annoyed\n"+notes+"\n"+kyleLine, kyleName) {
			t.Errorf("%q is spoken early", notes)
		}
	}
}

const (
	placesPairs   = "\nKingpin Bowling = Боулинг-клуб «Воротила»\nPort Gellhorn = Порт-Геллхорн"
	placesSetting = "\nVice City = Вайс-Сити\nLeonida = Леонида"
)

// placesAsk has a contact of the player, the manager of Rusty Anchor, whose bio names two places, and returns the
// contact and a function that gives the last request with mark that ask makes. The model answers with answer.
func placesAsk(t *testing.T, answer string) (n NPC, request func(mark string, ask func()) string) {
	t.Helper()
	placesAsMain(t)
	n = questTextCast(t, "ru")
	away := snap()
	away.Player.X, away.Player.Y = 1e6, 1e6
	withFakeGame(t, away)
	withNPC(n.Key, func(n *NPC) {
		n.Name = "Marla Quint"
		n.Bio = &Bio{Source: "ai", FullName: n.Name, Summary: "Works at Kingpin Bowling, sleeps in Port Gellhorn."}
	})
	n = npcSnapshot(n.Key)
	loadStaff()
	staffMu.Lock()
	old := staff.Employees
	staff.Employees = map[string]*Employee{n.Key: {Key: n.Key, Name: n.Name, Status: "active", WorkName: "Rusty Anchor", Manager: true}}
	staffMu.Unlock()
	t.Cleanup(func() { staffMu.Lock(); staff.Employees = old; staffMu.Unlock() })
	appendMsg(n.Key, PhoneMsg{From: "npc", Text: "Kingpin Bowling или Port Gellhorn, выбирай.", Time: time.Now(), Read: true})
	var mu sync.Mutex
	var asked []string
	talkAI(t, func(body string) string {
		var in struct{ Messages []struct{ Content string } }
		if err := json.Unmarshal([]byte(body), &in); err != nil {
			t.Errorf("PHONE-34: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, in.Messages[len(in.Messages)-1].Content)
		return answer
	})
	return n, func(mark string, ask func()) string {
		mu.Lock()
		asked = nil
		mu.Unlock()
		ask()
		mu.Lock()
		defer mu.Unlock()
		for _, text := range slices.Backward(asked) {
			if strings.Contains(text, mark) && strings.Contains(text, n.Name) {
				return text
			}
		}
		t.Fatalf("PHONE-34: no request with %q in %d", mark, len(asked))
		return ""
	}
}

func Test_PHONE_34_RequestsEndWithThePairs(t *testing.T) {
	n, request := placesAsk(t, "Давай там.\nACTION: GiveDirections PARAMS: {\"place\": \"Kingpin Bowling\"}")
	const both = "Kingpin Bowling, Port Gellhorn"
	group := &PhoneGroup{ID: "places", Name: "Places", Members: []string{n.Key}}
	t.Cleanup(func() { phoneMu.Lock(); delete(phoneData.Threads, groupPrefix+group.ID); phoneMu.Unlock() })
	for _, c := range []struct {
		name, setting string
		ask           func()
	}{
		{"a one-person text", placesSetting, func() { npcAnswersText(n.Key) }},
		{"a group text", placesSetting, func() { groupReplyU(group, n.Key, false, false) }},
		{"a quest text", "", func() {
			for range 60 {
				quietFollowUp(Quest{GiverKey: n.Key, Title: "Доставка", Summary: both})
			}
		}},
		{"a workplace text", "\nDowntown = Деловой район", func() { placeStaffText("Rusty Anchor", "Text the boss: "+both+".", "Come over.") }},
		{"the suggestions", "", func() { suggestAsk(n.Key, 0) }},
	} {
		phoneActMu.Lock()
		clear(phoneActLast)
		phoneActMu.Unlock()
		if got := request(langNote(), c.ask); !strings.HasSuffix(got, langNote()+placesNote+c.setting+placesPairs) {
			t.Errorf("PHONE-34: %s ends with %q", c.name, got[strings.LastIndex(got, langNote())+len(langNote()):])
		}
	}
	for _, key := range []string{n.Key, groupPrefix + group.ID} {
		if !slices.ContainsFunc(thread(key), func(m PhoneMsg) bool { return strings.Contains(m.Action, "GiveDirections: Kingpin Bowling") }) {
			t.Errorf("PHONE-34: no action with the stored name in %+v", thread(key))
		}
	}
	updateConfig(func(c *Config) { c.Language = "en" })
	if got := request("Rusty Anchor", func() { placeStaffText("Rusty Anchor", "Text the boss: "+both+".", "Come over.") }); strings.Contains(got, "(PLACES:") {
		t.Error("PHONE-34: a request in English has the pairs")
	}
}

func Test_PHONE_34_JobHasNoPairs(t *testing.T) {
	n, request := placesAsk(t, "{}")
	got := request("You write ONE job", func() { _, _ = intelQuest(n.Key) })
	if !strings.Contains(got, "Kingpin Bowling") || strings.Contains(got, "(PLACES:") {
		t.Errorf("PHONE-34: the request for the job names the place: %v, has the pairs: %v", strings.Contains(got, "Kingpin Bowling"), strings.Contains(got, "(PLACES:"))
	}
}
