package main

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// In-person encounters on the phone thread (1.22). A visit, a meeting, a ride or bumping into a contact used to
// leave no trace in the text conversation: the next text was written from the last message only ("so are we
// still on?") as if nothing had happened. Now, for everyone you text with:
//   - when you meet in person, a note goes into the thread ("Met up in person at Ocean Beach, 9:12 PM");
//   - while you're together and after, the texting prompt sees everything said in person since the last text;
//   - when you part, what happened is summed up in one or two lines and added to the thread (and memories).
// The phone shows these notes as grey lines between the bubbles.

type encounter struct {
	start    time.Time
	lastNear time.Time
	place    string
	how      string // "meeting", "visit", "ride" or ""
	noted    bool
}

var (
	encMu sync.Mutex
	encs  = map[string]*encounter{} // NPC key -> an in-person encounter going on now
)

// phoneNote: a note in the thread about something that happened outside the texts.
func phoneNote(key, text string) {
	phoneObservedNote(key, text, time.Time{})
}

func phoneObservedNote(key, text string, observed time.Time) {
	text = strings.TrimSpace(text)
	if key == "" || text == "" {
		return
	}
	appendMsg(key, PhoneMsg{From: "event", Text: text, Time: time.Now(), GameTime: gameClock(), Read: true, Source: "in-person", ObservedAt: observed})
}

// encounterHow: what brought them together (set by the meeting, visit and ride code).
func encounterHow(key, how string) {
	encMu.Lock()
	if e := encs[key]; e != nil {
		e.how = how
	} else {
		encs[key] = &encounter{how: how}
	}
	encMu.Unlock()
}

// runEncounters: every 3 s, who of your contacts is with you in person.
func runEncounters() {
	for {
		time.Sleep(3 * time.Second)
		if !gameActive() {
			continue
		}
		s := currentWorld()
		if s == nil {
			continue
		}
		for _, c := range contacts() {
			n, ok := personaByKey(c.Key)
			if !ok {
				continue
			}
			near := observedTextPresence(s, n).near && !playerHidden()
			encMu.Lock()
			e := encs[c.Key]
			switch {
			case near && (e == nil || e.start.IsZero()):
				if e == nil {
					e = &encounter{}
					encs[c.Key] = e
				}
				e.start, e.lastNear = time.Now(), time.Now()
				e.place = locationAt(s.Player.X, s.Player.Y, s.Player.Interior, s.Player.Street, s.Player.Cross).Text()
				how, place, seen := e.how, e.place, e.lastNear
				encMu.Unlock()
				what := "Ran into each other in person"
				switch how {
				case "meeting":
					what = "Met up in person as agreed"
				case "visit":
					what = n.Name + " came over to see " + playerName() + " in person"
				case "ride":
					what = n.Name + " picked " + playerName() + " up"
				}
				phoneObservedNote(c.Key, fmt.Sprintf("%s, %s (%s).", what, place, gameClock()), seen)
				continue
			case near:
				e.lastNear = time.Now()
			case e != nil && !e.start.IsZero() && time.Since(e.lastNear) > 45*time.Second:
				ended := *e
				delete(encs, c.Key)
				encMu.Unlock()
				go endEncounter(n, ended)
				continue
			}
			encMu.Unlock()
		}
	}
}

// inPersonSince: what was said between this contact and the player in person since t (oldest first).
func inPersonSince(n NPC, t time.Time, max int) []string {
	var out []string
	for _, d := range lastDLines(400) {
		if d.Time.Before(t) || d.Vanilla {
			continue
		}
		withPlayer := (d.SpeakerID == n.ID && d.TargetID == "player") || (d.SpeakerID == "player" && d.TargetID == n.ID)
		if !withPlayer || n.ID == "" {
			continue
		}
		who := n.Name
		if d.SpeakerID == "player" {
			who = playerName()
		}
		out = append(out, who+": "+d.Text)
	}
	if len(out) > max {
		out = out[len(out)-max:]
	}
	return out
}

// lastTextTime: when the last text (either way) was sent.
func lastTextTime(key string) time.Time {
	th := thread(key)
	for i := len(th) - 1; i >= 0; i-- {
		if th[i].From == "player" || th[i].From == "npc" {
			return th[i].Time
		}
	}
	return time.Time{}
}

// endEncounter: they parted: one or two lines on what happened, into the thread and their memories.
func endEncounter(n NPC, e encounter) {
	recordPlayerSeen(n.Key, e.lastNear)
	go saveNPCStore()
	lines := inPersonSince(n, e.start, 40)
	mins := int(e.lastNear.Sub(e.start).Minutes() + 0.5)
	summary := ""
	if len(lines) > 0 && roleUsable("meta") {
		prompt := fmt.Sprintf("Sum up in one or two short plain sentences (third person, past tense, max 45 words) what happened when %s and %s were together in person%s. Facts only: what they talked about, agreed, did or fell out over.\n\n%s",
			n.Name, playerName(), map[bool]string{true: " at " + e.place, false: ""}[e.place != ""], strings.Join(lines, "\n"))
		if out, err := chatMin("meta", []Msg{{Role: "user", Content: prompt}}, n.Name+" (in person)", 500); err == nil {
			summary = strings.TrimSpace(strings.Trim(cleanSpeech(out), "\""))
		}
	}
	if summary == "" {
		if len(lines) > 0 {
			summary = fmt.Sprintf("Spent about %d min together in person; last said: %s", max(1, mins), truncate(lines[len(lines)-1], 120))
		} else {
			summary = fmt.Sprintf("Spent about %d min together in person.", max(1, mins))
		}
	}
	phoneNote(n.Key, "In person: "+summary)
	addMemory(n.Key, "With "+playerName()+" in person: "+summary)
}

// textsNote (2.0.78): what the two of you just texted about, for the conversation in person. Marisol texted
// asking you to her office about a valuation, you went, and in person she said nothing about it: what's said
// in person never saw the texts. Now someone you're with (30 m) who texted with you in the last 3 hours gets
// those texts (the last 8), with what the meeting was for first when you're meeting because of them.
func textsNote(n NPC) []string {
	if n.Key == "" {
		return nil
	}
	if _, d, ok := nearPlayer(n); !ok || d > 30 {
		return nil
	}
	th := thread(n.Key)
	var recent []PhoneMsg
	for i := len(th) - 1; i >= 0 && len(recent) < 8; i-- {
		m := th[i]
		if time.Since(m.Time) > 3*time.Hour {
			break
		}
		recent = append(recent, m)
	}
	if len(recent) == 0 {
		return nil
	}
	pn := playerName()
	var meet *Meeting
	phoneMu.Lock()
	for _, m := range phoneData.Meetings {
		if m.Key == n.Key && time.Since(m.Created) < 6*time.Hour && m.State != "cancelled" && m.State != "expired" {
			c := *m
			meet = &c
		}
	}
	phoneMu.Unlock()
	head := "Your texts with " + pn + " just now (what you say in person follows on from them):"
	if meet != nil {
		where := firstNonEmpty(meet.Place, "where you said")
		head = "You're with " + pn + " now because of your texts: you arranged to meet at " + where
		if meet.Plan != "" {
			head += " (" + meet.Plan + ")"
		}
		head += ". Pick up what the texts were about (why you asked them over, what you wanted to talk about or do): it's the reason you're both here. The texts:"
	}
	out := []string{head}
	for i := len(recent) - 1; i >= 0; i-- {
		m := recent[i]
		who := n.Name
		switch m.From {
		case "player":
			who = pn
		case "event":
			out = append(out, "  ("+truncate(m.Text, 160)+")")
			continue
		}
		t := truncate(strings.TrimSpace(m.Text), 220)
		if m.Action != "" {
			t += " [" + m.Action + "]"
		}
		out = append(out, "  "+who+" ("+agoText(time.Since(m.Time))+"): "+t)
	}
	return []string{strings.Join(out, "\n")}
}

// (2.2.23) What the player sees of the in-person notes: only the newest one, short. Every meeting added two
// long notes to the thread ("Ran into each other in person, Country: United States, state of Leonida; Area: ...
// (Mon 08:29)." and a two-sentence summary), and a thread with someone you see a lot was mostly those. The
// thread itself is unchanged: what the NPC knows (their prompts, memories) still has all of them.
func inPersonNote(m PhoneMsg) bool {
	if m.From != "event" {
		return false
	}
	if m.Source == "in-person" {
		return true
	}
	t := m.Text
	return strings.HasPrefix(t, "In person: ") || strings.HasPrefix(t, "Ran into each other in person") || strings.HasPrefix(t, "Met up in person as agreed") || strings.Contains(t, " in person, ")
}

func forPlayer(l []PhoneMsg) []PhoneMsg {
	last := -1
	for i, m := range l {
		if inPersonNote(m) {
			last = i
		}
	}
	if last < 0 {
		return l
	}
	out := make([]PhoneMsg, 0, len(l))
	for i, m := range l {
		if inPersonNote(m) {
			if i != last {
				continue
			}
			m.Text = shortInPerson(m.Text)
		}
		out = append(out, m)
	}
	return out
}

var (
	inPersonTimeRe = regexp.MustCompile(`\(([A-Z][a-z]{2} \d{1,2}:\d{2})\)\.?\s*$`)
	inPersonPartRe = regexp.MustCompile(`(Landmark|Street|Area|Interior): ([^;()]+)`)
)

// shortInPerson: "Ran into each other · The Shore Club · Mon 08:29"; a summary: its first sentence, cut short.
func shortInPerson(t string) string {
	t = strings.TrimSpace(t)
	if s, ok := strings.CutPrefix(t, "In person: "); ok {
		if i := strings.IndexAny(s, ".!?"); i > 0 && i < len(s)-1 {
			s = s[:i+1]
		}
		return "In person: " + truncate(s, 90)
	}
	what := t
	if i := strings.Index(t, ", "); i > 0 {
		what = t[:i]
	}
	what = strings.TrimSuffix(strings.TrimSuffix(what, " in person"), " in person as agreed")
	what = strings.Replace(what, " in person as agreed", "", 1)
	if what == "Met up" || strings.HasPrefix(t, "Met up in person as agreed") {
		what = "Met up"
	}
	what = strings.TrimSuffix(what, " in person")
	parts := map[string]string{}
	for _, m := range inPersonPartRe.FindAllStringSubmatch(t, -1) {
		v := strings.TrimSpace(m[2])
		v = strings.TrimPrefix(v, "at ")
		if i := strings.Index(v, " from "); i >= 0 && strings.HasPrefix(v, "about ") {
			v = "near " + v[i+6:]
		}
		parts[m[1]] = v
	}
	place := firstNonEmpty(parts["Landmark"], parts["Interior"], parts["Street"], parts["Area"])
	out := what
	if place != "" {
		out += " · " + truncate(place, 40)
	}
	if m := inPersonTimeRe.FindStringSubmatch(t); m != nil {
		out += " · " + m[1]
	}
	return out
}
