package main

// (2.5.5) What counts as said, and what was talked about. A line is an experience (and can mark a past episode as
// talked about) only once its voice has really started: a line queued, cut off or dropped never happened. The
// episodes a turn could be about are the ones that turn actually carried (in its prompt after trimming, or offered
// as its topic): a line is matched against those only, and to one episode at most unless two clearly fit.

import (
	"strings"
	"time"
)

// whenDelivered: run f once the utterance's voice really starts (never for one dropped before it played).
func whenDelivered(u *utterance, f func()) {
	if u == nil {
		return
	}
	select {
	case <-u.started:
	case <-time.After(45 * time.Second):
		return
	}
	if u.dropped.Load() {
		return
	}
	f()
}

// experienceLineDelivered: a line said by speaker (an entity or key) to target ("player", an entity, "" nobody in
// particular), with the episodes its turn carried.
func experienceLineDelivered(speaker, target, line string, refs []string) {
	if !expOn() || line == "" {
		return
	}
	sk := memKey(speaker)
	if sk == "" {
		return
	}
	tk := target
	if target != "player" && target != "" {
		tk = memKey(target)
	}
	place := ""
	if s := currentWorld(); s != nil {
		if p, ok := s.ped(speaker); ok {
			place = describeLocation(p.X, p.Y, intOf(p))
		}
	}
	if tk != "" {
		recordDeliveredSpeechExperience(sk, tk, line, place)
	}
	attributeDiscussion(sk, line, refs)
}

// playerSpeechExperience: the player's line to someone (dialogue_player): said the moment it's sent.
func playerSpeechExperience(e Event) {
	if !expOn() || e.Target == "" || e.Target == "player" {
		return
	}
	line, _ := e.Data["dialogue"].(string)
	if line == "" {
		line = e.Text
		if i := strings.Index(line, ": "); i > 0 {
			line = line[i+2:]
		}
	}
	tk := memKey(e.Target)
	if tk == "" {
		return
	}
	place := ""
	if e.X != 0 || e.Y != 0 {
		place = describeLocation(e.X, e.Y, 0)
	}
	recordDeliveredSpeechExperience("player", tk, line, place)
}

// attributeDiscussion: which of the turn's episodes the line was about (explicit references first; the
// keyword match only picks among them). Several unrelated episodes are never all marked for sharing a word.
func attributeDiscussion(key, line string, refs []string) {
	cand := append([]string(nil), refs...)
	expMu.Lock()
	for id, at := range offeredEps[key] { // a topic offered to them in the last 3 minutes is one of the turn's too
		if time.Since(at) <= 3*time.Minute && !containsStr(cand, id) {
			cand = append(cand, id)
		}
	}
	expMu.Unlock()
	if len(cand) == 0 {
		return
	}
	words := map[string]bool{}
	for _, w := range tokens(strings.ToLower(line)) {
		words[w] = true
	}
	type hit struct {
		id string
		n  int
	}
	var best, second hit
	expMu.Lock()
	loadExperiencesLocked()
	for _, id := range cand {
		ep := expStore.Episodes[id]
		if ep == nil {
			continue
		}
		n := 0
		for _, k := range episodeKeywords(*ep) {
			if words[k] {
				n++
			}
		}
		h := hit{id, n}
		if h.n > best.n {
			best, second = h, best
		} else if h.n > second.n {
			second = h
		}
	}
	expMu.Unlock()
	if best.n >= 2 {
		markExperienceDiscussed(key, best.id)
		if second.n >= 3 && second.n >= best.n-1 {
			markExperienceDiscussed(key, second.id) // both clearly fit
		}
	}
}
