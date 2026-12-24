package main

// (2.2.21) Who the player is talking to, and what people may gossip about.
//
// Two problems from the log (session 2026-12-23_100919):
//   - "so you both want to hang with me?" went to Precious, a stranger the player happened to face, while Amanda
//     and Julie (the two he was talking with, right next to him) were left out. The last people the player talked
//     with now come first (recentPartners), unless the line names someone else.
//   - Amanda and Julie, still standing in the conversation, were pulled into a Game Master scene about "some guy
//     ... trying to put together a crew for a Capri job" while he stood there, and Nick and Kristy called it
//     "Julie's robbery proposal". Now: people still in a conversation with the player aren't taken for side
//     scenes; while the player can hear, the player's conversation is left out of what a side scene is made from,
//     and a topic built on it is dropped; when the player has walked off, it's labelled with who really said what.

import (
	"regexp"
	"strings"
	"time"
)

// recentPartners: the last n people the player talked with (the player spoke to them, or they spoke to the
// player), newest first, within `within`.
func recentPartners(n int, within time.Duration) []string {
	lines := lastDLines(80)
	seen := map[string]bool{}
	var out []string
	for i := len(lines) - 1; i >= 0 && len(out) < n; i-- {
		d := lines[i]
		if time.Since(d.Time) > within {
			break
		}
		if d.Vanilla {
			continue
		}
		id := ""
		if d.SpeakerID == "player" {
			id = d.TargetID
		} else if d.TargetID == "player" {
			id = d.SpeakerID
		}
		if id == "" || id == "player" || id == noID || id == "self" || id == "phone" || id == groupTarget || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// inPlayerConvo: id is one of the last 3 people the player talked with in the last 3 minutes and is still
// within the player's hearing range: they're in a conversation with the player.
func inPlayerConvo(s *Snapshot, id string) bool {
	if s == nil {
		return false
	}
	p, ok := s.ped(id)
	if !ok || p.Dead || s.distToPlayer(p) > speechRadius() {
		return false
	}
	for _, x := range recentPartners(3, 3*time.Minute) {
		if x == id {
			return true
		}
	}
	return false
}

func playerConvoLine(d DLine) bool {
	return !d.Vanilla && (d.SpeakerID == "player" || d.TargetID == "player")
}

func withoutPlayerTalk(lines []DLine) []DLine {
	out := lines[:0:0]
	for _, d := range lines {
		if !playerConvoLine(d) {
			out = append(out, d)
		}
	}
	return out
}

// eventsWithoutPlayerTalk: the dialogue events of the player's conversation left out.
func eventsWithoutPlayerTalk(evs []Event) []Event {
	out := evs[:0:0]
	for _, e := range evs {
		if strings.HasPrefix(e.Type, "dialogue") && (e.Originator == "player" || e.Target == "player") {
			continue
		}
		out = append(out, e)
	}
	return out
}

// labelledPlayerTalk: heard lines with the player's part marked, so whoever gossips about it later keeps
// straight who said what (the player proposed the job, not the woman he said it to).
func labelledPlayerTalk(lines []DLine) string {
	if len(lines) == 0 {
		return dialogueText(nil)
	}
	var b strings.Builder
	for _, d := range lines {
		sp, to := d.Speaker, ""
		if d.Target != "" {
			to = " (to " + d.Target + ")"
		}
		if d.SpeakerID == "player" {
			sp = d.Speaker + " [THE PLAYER, who said this]"
		}
		b.WriteString("[" + ago(d.Time) + "] " + sp + to + ": " + d.Text + "\n")
	}
	return strings.TrimSpace(b.String())
}

var rumorWordRe = regexp.MustCompile(`[a-z][a-z']+`)

var rumorStop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`about after again also always another anyone anything around because been before being
	better between both bring came come comes could didn doesn doing done down each even ever every from going gonna good
	got gotta have having here just keep know like little look looking made make maybe mean more most much need never next
	nothing only other over people really right said same say says should since some someone something still stuff sure
	take talk talking tell than that thats their them then there these they thing things think this those though through
	time today told too tried trying very wanna want wants well went were what whats when where which while whole will
	with without would yeah your youre yours guys girl girls okay alright gonna lately latest night day morning work shift
	story stories plan plans`) {
		rumorStop[w] = true
	}
}

func rumorWords(t string) []string {
	out := checkStems(t, 4, rumorStop)
	for _, w := range rumorWordRe.FindAllString(strings.ToLower(t), -1) {
		w = strings.Trim(w, "'")
		w = strings.TrimSuffix(w, "'s")
		if len(w) >= 5 && !rumorStop[w] {
			out = append(out, w)
		}
	}
	return out
}

func rumorSame(a, b string) bool {
	if a == b {
		return true
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	return len(a) >= 5 && strings.HasPrefix(b, a) && len(b)-len(a) <= 3 // robbery/robberies, split/splits
}

var aboutPlayerRe = regexp.MustCompile(`(?i)\b(the|that|some|this) (guy|man|dude|stranger|woman|lady|customer)\b|\bstranger'?s?\b|\b(his|her) (offer|pitch|proposal|plan|job|crew)\b`)

// topicFromPlayerTalk: a side-scene topic built on what the player said in the last 10 minutes (shared
// distinctive words with the player's lines, or the player himself: "the stranger", "that guy's offer").
func topicFromPlayerTalk(topic string) bool {
	if strings.TrimSpace(topic) == "" {
		return false
	}
	if aboutPlayerRe.MatchString(topic) {
		return true
	}
	if pn := strings.ToLower(playerFirstName()); len(pn) > 2 && regexp.MustCompile(`\b`+regexp.QuoteMeta(pn)+`\b`).MatchString(strings.ToLower(latinNames(topic))) {
		return true
	}
	var said []string
	for _, d := range lastDLines(80) {
		if time.Since(d.Time) <= 10*time.Minute && d.SpeakerID == "player" {
			said = append(said, rumorWords(d.Text)...)
		}
	}
	for _, w := range rumorWords(topic) {
		for _, x := range said {
			if rumorSame(w, x) {
				return true
			}
		}
	}
	return false
}

var thirdPersonRe = regexp.MustCompile(`(?i)\b(he|him|his|she|her|guy|dude|man|stranger)\b`)

// retellsPlayerTalk: a scene line that talks about what the player just said, in the third person ("Guy's trying
// to recruit a damn dance crew for a robbery").
func retellsPlayerTalk(line string) bool {
	if aboutPlayerRe.MatchString(line) {
		return true
	}
	if !thirdPersonRe.MatchString(line) {
		return false
	}
	var said []string
	for _, d := range lastDLines(80) {
		if time.Since(d.Time) <= 10*time.Minute && d.SpeakerID == "player" {
			said = append(said, rumorWords(d.Text)...)
		}
	}
	for _, w := range rumorWords(line) {
		for _, x := range said {
			if rumorSame(w, x) {
				return true
			}
		}
	}
	return false
}

var openerRe = regexp.MustCompile(`(?i)^\s*(hi|hey|hello|yo|sup|what'?s up|excuse me|pardon|what'?s your name|who are you)\b`)

// partnerTarget (2.2.21): who answers among the last 3 people the player talked with (last 5 minutes) who are
// still in hearing range. Returns the people still here (newest first) and, when it's clear, the one who answers:
//   - the line names one of them: them; names someone else (or a role: "officer"): nobody from here, the usual
//     choice goes on;
//   - a greeting to a new face right in front of the player ("hey", "what's your name?" within 4 m): the usual
//     choice (facing them) goes on;
//   - only one of them here: them;
//   - one of them asked the player something since the player last spoke: them;
//   - the player faces one of them: them;
//   - else the choice below is made between them only (the most recent one if nothing decides).
func partnerTarget(s *Snapshot, open []Ped, look, low string) ([]Ped, string, string) {
	if s == nil {
		return nil, "", ""
	}
	ids := recentPartners(3, 5*time.Minute)
	if len(ids) == 0 {
		return nil, "", ""
	}
	r := speechRadius()
	var here []Ped
	isHere := map[string]bool{}
	for _, id := range ids {
		p, ok := s.ped(id)
		if !ok || p.Dead || !p.Human || unconscious(p) || s.distToPlayer(p) > r || !sameSpace(s, p) || (sealedIn(p) && p.ID != look) {
			continue
		}
		here = append(here, p)
		isHere[p.ID] = true
	}
	if len(here) == 0 {
		return nil, "", ""
	}
	nameIn := func(id string) bool {
		first := strings.ToLower(strings.Fields(npcName(id) + " x")[0])
		return len(first) > 2 && first != "someone" && first != "stranger" && regexp.MustCompile(`\b`+regexp.QuoteMeta(first)+`\b`).MatchString(low)
	}
	for _, p := range here {
		if nameIn(p.ID) {
			return here, "named in the line, in the conversation", p.ID
		}
	}
	for _, p := range s.Peds {
		if isHere[p.ID] || p.Dead || !p.Human || s.distToPlayer(p) > r+5 {
			continue
		}
		if nameIn(p.ID) {
			return nil, "", "" // said to someone else by name
		}
		on := npcSnapshot(p.ID)
		if on.Police && (strings.Contains(low, "officer") || strings.Contains(low, "cop") || strings.Contains(low, "police")) {
			return nil, "", ""
		}
	}
	if look != "" && !isHere[look] && openerRe.MatchString(low) {
		if lp, ok := s.ped(look); ok && s.distToPlayer(lp) <= 4 {
			return nil, "", "" // a greeting to someone new right in front of them
		}
	}
	if len(here) == 1 {
		return here, "in the conversation, still in earshot", here[0].ID
	}
	lines := lastDLines(40)
	for i := len(lines) - 1; i >= 0; i-- {
		d := lines[i]
		if d.SpeakerID == "player" || time.Since(d.Time) > 3*time.Minute {
			break
		}
		if d.TargetID == "player" && isHere[d.SpeakerID] && strings.Contains(d.Text, "?") {
			return here, "asked " + playerName() + " a question", d.SpeakerID
		}
	}
	if look != "" && isHere[look] {
		return here, "in the conversation, facing them", look
	}
	return here, "", ""
}
