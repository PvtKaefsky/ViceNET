package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"
)

// (2.1.29) Who knows whose name, between NPCs. Event lines, triggers and overheard dialogue carry full names
// ("Jen Vargas started a fight"), so a stranger who saw it would say "Jen" as if they knew her. Now the text a
// person's line is written from names only the people they know; everyone else is their look ("a young woman").
// They know someone when they're together, both your companions, acquainted (or more, enemies too), or heard the
// name said near them this session.

var (
	heardNameMu sync.Mutex
	heardName   = map[string]map[string]time.Time{} // listener key -> person key -> when they heard it
)

// knowsNameOf: speaker a knows person b's name.
func knowsNameOf(a, b string) bool {
	if a == "" || b == "" || a == b || a == "player" || b == "player" {
		return true
	}
	if isTogether(a, b) || familiarity(a, b) >= 0.5 || getRelation(a, b).Familiarity >= 1 {
		return true
	}
	if isCompanionID(a) && isCompanionID(b) {
		return true
	}
	if bondBetween(a, b) != "" { // (2.2.2) family, partners, roommates
		return true
	}
	ka, kb := relKey(a), relKey(b)
	heardNameMu.Lock()
	defer heardNameMu.Unlock()
	_, ok := heardName[ka][kb]
	return ok
}

// noteNPCNamesHeard: someone said a line; the people in earshot learn the names (full or first) said in it of
// the people around. Whoever said the name knew it already.
func noteNPCNamesHeard(speaker, text string) {
	text = latinNames(text)
	s := currentWorld()
	if s == nil || strings.TrimSpace(text) == "" {
		return
	}
	var said []string // relation keys of the people named
	for _, p := range s.Peds {
		if !p.Human || p.ID == speaker {
			continue
		}
		full, first := nameParts(p.ID)
		if full == "" {
			continue
		}
		if nameIn(text, full) || (first != "" && nameIn(text, first)) {
			said = append(said, relKey(p.ID))
		}
	}
	if len(said) == 0 {
		return
	}
	heardNameMu.Lock()
	defer heardNameMu.Unlock()
	for _, l := range earshot(s, 8, speaker) {
		lk := relKey(l.ID)
		if heardName[lk] == nil {
			heardName[lk] = map[string]time.Time{}
		}
		for _, k := range said {
			if k != lk {
				heardName[lk][k] = time.Now()
			}
		}
	}
}

// nameParts: a person's name and first name from their record ("" when they have none, or a placeholder one).
// Doesn't create a record.
func nameParts(id string) (string, string) {
	npcMu.Lock()
	n := lookup(id)
	name := ""
	if n != nil {
		name = strings.TrimSpace(n.Name)
	}
	npcMu.Unlock()
	if name == "" || name == "someone" || !strings.Contains(name, " ") {
		return name, ""
	}
	first := strings.Fields(name)[0]
	if len(first) < 3 {
		first = ""
	}
	return name, first
}

func nameIn(text, name string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(text)
}

// npcNameMasker: a function that rewrites text for speaker: the names of the people around (and of the given
// actors) that speaker doesn't know become how they look. Built once per prompt.
func npcNameMasker(s *Snapshot, speaker string, actors ...string) func(string) string {
	return npcNameMaskerX(s, speaker, nil, actors...)
}

// npcNameMaskerX: npcNameMasker, leaving the names in skip as they are.
func npcNameMaskerX(s *Snapshot, speaker string, skip map[string]bool, actors ...string) func(string) string {
	if s == nil || speaker == "" || speaker == "player" {
		return func(t string) string { return t }
	}
	type rep struct {
		re  *regexp.Regexp
		out string
	}
	var reps []rep
	keep := map[string]bool{} // first names someone they know also has: those stay
	_, own := nameParts(speaker)
	keep[own] = true
	ids := map[string]bool{}
	sx, sy := s.Player.X, s.Player.Y
	if p, ok := s.ped(speaker); ok {
		sx, sy = p.X, p.Y
	}
	for _, p := range s.Peds {
		if p.Human && p.ID != speaker && math.Hypot(p.X-sx, p.Y-sy) < 150 {
			ids[p.ID] = true
		}
	}
	for _, a := range actors {
		if a != "" && a != "player" && a != speaker {
			ids[a] = true
		}
	}
	type who struct{ id, full, first string }
	var unknown []who
	for id := range ids {
		if skip[id] {
			continue
		}
		full, first := nameParts(id)
		if full == "" {
			continue
		}
		if knowsNameOf(speaker, id) {
			keep[first] = true
			continue
		}
		unknown = append(unknown, who{id, full, first})
	}
	if len(unknown) == 0 {
		return func(t string) string { return t }
	}
	used := map[string]int{}
	for _, u := range unknown {
		look := "someone"
		if p, ok := s.ped(u.id); ok {
			look = lookOf(p)
		}
		used[look]++
		if used[look] > 1 {
			look += " (another one)"
		}
		pat := `\b` + regexp.QuoteMeta(u.full) + `\b`
		if u.first != "" && !keep[u.first] {
			pat += `|\b` + regexp.QuoteMeta(u.first) + `\b`
		}
		reps = append(reps, rep{regexp.MustCompile(pat), look})
	}
	return func(t string) string {
		for _, r := range reps {
			t = r.re.ReplaceAllString(t, r.out)
		}
		return t
	}
}

// maskOutsideQuotes: mask, leaving what's inside double quotes (words someone said, and so heard) as it is.
func maskOutsideQuotes(t string, mask func(string) string) string {
	parts := strings.Split(t, "\"")
	for i := 0; i < len(parts); i += 2 {
		parts[i] = mask(parts[i])
	}
	return strings.Join(parts, "\"")
}

// maskSpeakerLabels: in "[ago] Name (to Name): words" lines, only the labels: the words were heard.
func maskSpeakerLabels(t string, mask func(string) string) string {
	lines := strings.Split(t, "\n")
	for i, l := range lines {
		if j := strings.Index(l, ": "); j > 0 {
			lines[i] = mask(l[:j]) + l[j:]
		}
	}
	return strings.Join(lines, "\n")
}

// maskNPCNamesIn: the masker applied to the prompt fields that carry what happened and what was said.
func maskNPCNamesIn(data map[string]any, mask func(string) string, keys ...string) {
	for _, k := range keys {
		switch v := data[k].(type) {
		case string:
			data[k] = mask(v)
		case []string:
			cp := make([]string, len(v))
			for i := range v {
				cp[i] = mask(v[i])
			}
			data[k] = cp
		}
	}
}

// eventPresenceNote (2.1.29): who the recent events were about, and where they are now from the speaker: next to
// them (they hear every word: talk TO them), in earshot, or far enough to talk about them.
func eventPresenceNote(s *Snapshot, speaker string, evs []Event, mask func(string) string) string {
	if s == nil {
		return ""
	}
	self, ok := s.ped(speaker)
	if !ok {
		return ""
	}
	seen := map[string]bool{}
	var lines []string
	for _, e := range evs {
		if time.Since(e.Time) > 3*time.Minute {
			continue
		}
		for _, a := range append(append([]string{}, e.Actors...), e.Originator, e.Target) {
			if a == "" || a == speaker || seen[a] {
				continue
			}
			seen[a] = true
			var x, y float64
			name := ""
			if a == "player" {
				x, y, name = s.Player.X, s.Player.Y, playerName()
			} else if p, ok := s.ped(a); ok && !p.Dead {
				x, y = p.X, p.Y
				name = npcName(a)
				if !knowsNameOf(speaker, a) {
					name = lookOf(p)
				}
			} else {
				continue
			}
			d := math.Hypot(x-self.X, y-self.Y)
			switch {
			case d <= 8:
				lines = append(lines, name+" is right here, a few steps from you, and hears every word: if you speak about what they did, speak TO them (\"hey, stop that!\", \"what's your problem?\"), never about them as if they weren't there")
			case d <= 20:
				lines = append(lines, name+" is close enough to hear you if you raise your voice: talk to them, or keep it low and careful")
			default:
				lines = append(lines, name+" is far off now and can't hear you: you can talk about them")
			}
			if len(lines) >= 4 {
				break
			}
		}
	}
	if len(lines) == 0 {
		return ""
	}
	out := "Where the people in what just happened are now: " + strings.Join(lines, "; ") + "."
	if mask != nil {
		out = mask(out)
	}
	return out
}

// reactEventText (2.1.29): the event a witness reacts to, with the names they don't know as looks, and where the
// people in it are now (right here: say it to them).
func reactEventText(s *Snapshot, speaker, text string) string {
	var evs []Event
	var actors []string
	for _, e := range recentEvents(speaker, 6) {
		if e.Text == text {
			evs = append(evs, e)
			actors = append(actors, e.Actors...)
		}
	}
	mask := npcNameMasker(s, speaker, actors...)
	out := mask(text)
	if note := eventPresenceNote(s, speaker, evs, mask); note != "" {
		out += "\n" + note
	}
	return out
}

// pronounNote (2.1.32): he or she for the player and the people in this prompt (around, in recent events, in
// the talk), so nobody gets the other one. Names the speaker doesn't know are given by look instead.
func pronounNote(s *Snapshot, speaker string, actors []string, mask func(string) string) string {
	if s == nil {
		return ""
	}
	pr := func(male bool) string {
		if male {
			return "he/him"
		}
		return "she/her"
	}
	seen := map[string]bool{speaker: true}
	var l []string
	l = append(l, playerName()+" (the player): "+pr(s.Player.Male))
	add := func(id string) {
		if id == "" || id == "player" || seen[id] || len(l) >= 10 {
			return
		}
		seen[id] = true
		name := ""
		male := false
		if p, ok := s.ped(id); ok {
			if !p.Human {
				return
			}
			male = p.Male
			name = npcName(id)
			if !knowsNameOf(speaker, id) || name == "" || name == "someone" {
				name = lookOf(p)
			}
		} else {
			n := npcSnapshot(id)
			if n.Key == "" || n.Name == "" {
				return
			}
			name, male = n.Name, n.Male
		}
		l = append(l, name+": "+pr(male))
	}
	if self, ok := s.ped(speaker); ok {
		for _, p := range s.Peds {
			if p.Human && !p.Dead && math.Hypot(p.X-self.X, p.Y-self.Y) < 25 {
				add(p.ID)
			}
		}
	}
	for _, a := range actors {
		add(a)
	}
	out := "Pronouns (use exactly these, never the other one): " + strings.Join(l, "; ") + "."
	if mask != nil {
		out = mask(out)
	}
	return out
}

// maskUnknownNames (2.1.94): the last check on a line someone is about to say: the full name of anyone they don't
// know (never met, never with them, never heard it said near them) becomes "that woman" / "that guy". Lorenzo,
// 21:14: "Renee Pierce layin' on that horn": a companion you'd dismissed, someone he'd never met. Masking the
// prompts left gaps (the scene's topic, people who'd driven off): the line itself is checked now.
func maskUnknownNames(speaker, text string) string {
	if speaker == "" || speaker == "player" || strings.TrimSpace(text) == "" {
		return text
	}
	sk := relKey(speaker)
	for _, n := range allNPCs() {
		name := strings.TrimSpace(n.Name)
		if !strings.Contains(name, " ") || n.Key == sk || (n.ID != "" && n.ID == speaker) || !nameIn(text, name) {
			continue
		}
		id := firstNonEmpty(n.ID, n.Key)
		if knowsNameOf(speaker, id) || knowsNameOf(speaker, n.Key) {
			continue
		}
		who := "that guy"
		if !n.Male {
			who = "that woman"
		}
		text = regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`\b`).ReplaceAllString(text, who)
		docWrite("guardrail", fmt.Sprintf("%s doesn't know %s: their name in the line became %q", npcName(speaker), name, who))
	}
	return text
}
