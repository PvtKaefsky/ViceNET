package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// (2.1.53) More than one person answering the same line. Before, everyone answering was asked at once, so none
// of them knew what the others said ("I'm good, blah" twice). Now they answer one after another: each waits for
// the ones before to have answered, hears exactly what they said, and either adds something of their own
// (reacting to it, building on it, disagreeing) or stays quiet. A line too close to one just said is dropped.

var (
	answerMu    sync.Mutex
	followPrior = map[string][]string{} // speaker id -> what the others just answered to the same line
)

// replyAfter: the line who said after since (up to wait), "" if none came.
func replyAfter(who string, since time.Time, wait time.Duration) string {
	for t0 := time.Now(); time.Since(t0) < wait; time.Sleep(300 * time.Millisecond) {
		written := p0Active.Load() == 0 && (!combatSkipsDialogue(who) || time.Since(since) > 10*time.Second)
		for _, d := range lastDLines(12) {
			if d.SpeakerID == who && d.Time.After(since) && !d.Vanilla {
				return d.Text
			}
		}
		if written {
			return ""
		}
	}
	return ""
}

// answerInTurn: the people in ids answer heard (said to all of them) after first, one at a time, each knowing what
// was said before them. lead is how the player's line reads to them ("Jason says to you and Mia").
func answerInTurn(first string, ids []string, lead, heard string, since time.Time) {
	go func() {
		prev := []string{first}
		for _, oid := range ids {
			var said []string
			var raw []string
			for _, p := range prev {
				if l := replyAfter(p, since, 30*time.Second); l != "" {
					said = append(said, fmt.Sprintf("%s: \"%s\"", npcName(p), spokenPart(l)))
					raw = append(raw, l)
				}
			}
			trig := lead + ": \"" + heard + "\"."
			if len(said) > 0 {
				trig += " Already answered, just now: " + strings.Join(said, " / ") + "." +
					" You heard that. Only speak if you add something of your own: react to what they said, build on it, disagree, or answer what was asked of you specifically." +
					" If your answer would be the same as theirs or close to it, say nothing: answer [QUIET]."
			} else {
				trig += " It was said to you too: answer briefly, in your own words."
			}
			answerMu.Lock()
			followPrior[oid] = raw
			answerMu.Unlock()
			o := oid
			done := make(chan struct{})
			requestSpeak(P1Directed, "also-"+o, heard, 0, func(t *SpeechTurn) {
				defer close(done)
				npcRespondT(o, "player", "("+trig+")", 1, t)
			})
			select { // the next one waits for this one (or 40 s)
			case <-done:
			case <-time.After(40 * time.Second):
				// (2.5.15) say so: Nathan, named in "wanna ditch nathan", was to answer after Molly and never did, with nothing in the log
				docWrite("turn", npcName(o)+": their turn to answer too never came (40 s)")
			}
			answerMu.Lock()
			delete(followPrior, o)
			answerMu.Unlock()
			prev = append(prev, o)
		}
	}()
}

// tooLikeOthers: speech is too close to what the others just answered to the same line (said in turn).
func tooLikeOthers(speaker, speech string) string {
	answerMu.Lock()
	prior := followPrior[speaker]
	answerMu.Unlock()
	sp := spokenPart(speech)
	for _, p := range prior {
		ps := spokenPart(p)
		if grSimilar(ps, sp) >= 0.45 || grSharedRun(ps, sp, 4) || sameOpening(ps, sp) || sharedContentWords(ps, sp) >= 3 {
			return p
		}
	}
	return ""
}

// sameOpening: both start with the same three words ("I'm good, man..." / "I'm good, you?").
func sameOpening(a, b string) bool {
	norm := func(s string) []string {
		f := strings.Fields(strings.ToLower(strings.Map(func(r rune) rune {
			if r == ',' || r == '.' || r == '!' || r == '?' || r == '"' {
				return ' '
			}
			return r
		}, s)))
		if len(f) > 3 {
			f = f[:3]
		}
		return f
	}
	x, y := norm(a), norm(b)
	if len(x) < 3 || len(y) < 3 {
		return false
	}
	return strings.Join(x, " ") == strings.Join(y, " ")
}

// sharedContentWords (2.1.74): how many of the words that carry the point (5+ letters, not filler) both lines use
// ("Look at you, followin' through... here's to a Sunday" / "Ayy, look at you, actually followin' through...
// here's to Sundays": followin, through, here's, sunday = 4). Two companions answering the same line made the same
// point in other words, and the old checks let it through.
var contentStop = map[string]bool{"about": true, "there": true, "their": true, "these": true, "those": true, "where": true,
	"which": true, "would": true, "could": true, "should": true, "really": true, "right": true, "think": true, "gonna": true,
	"wanna": true, "gotta": true, "yeah,": true, "something": true, "nothing": true, "everything": true, "anything": true,
	"because": true, "cause": true, "still": true, "just,": true, "maybe": true, "though": true, "thing": true, "things": true,
	"little": true, "being": true, "doing": true, "going": true, "getting": true, "having": true, "you're": true, "they're": true,
	"that's": true, "what's": true, "there's": true, "don't": true, "ain't": true, "can't": true, "won't": true, "didn't": true}

func pointWords(t string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(strings.ToLower(t)) {
		w = strings.Trim(w, ".,!?;:\"()*—–-…“”‘")
		w = strings.TrimSuffix(strings.TrimSuffix(w, "'"), "’")
		if len([]rune(w)) < 5 || contentStop[w] {
			continue
		}
		if strings.HasSuffix(w, "s") && len(w) > 5 {
			w = strings.TrimSuffix(w, "s")
		}
		out[w] = true
	}
	return out
}

func sharedContentWords(a, b string) int {
	wa, wb := pointWords(a), pointWords(b)
	n := 0
	for w := range wa {
		if wb[w] {
			n++
		}
	}
	return n
}
