package main

import (
	"regexp"
	"strings"
)

// (2.1.75) Made-up shared past: "you remember that clown from the Robinson file?" to someone who never heard of
// it. A line that talks about something as if the two of them shared it ("you remember", "like I told you", "we
// talked about") is checked against what really passed between them: their conversation and the speaker's
// memories. Nothing in there about it: it's made up.

var sharedPastRe = regexp.MustCompile(`(?i)\b(you remember|remember (when|that|the|how|what|who)|(you|ya) recall|like i (told|said to|was telling) (you|ya)|as i (told|said to) (you|ya)|like (we|i) (talked|said|discussed|mentioned)|(we|i) (talked|told you|was telling you) about|we (discussed|spoke about)|last time we (talked|spoke|were)|like (you|ya) said (before|last time)|you told me about|that thing from before|last night,? we|yesterday,? we|the other (night|day),? we|when we (went|were|hit|did)|we (went to|were at|hit up|partied at|got wasted at)|remember last night)\b`)

var sentenceSplitRe = regexp.MustCompile(`[^.!?…]+[.!?…]*`)

// inventedSharedPast: the sentences of speech that bring up a past with the listener that's nowhere in what
// they really said to each other or in the speaker's memories ("" = none).
func inventedSharedPast(speaker, target, speech string) []string {
	if !sharedPastRe.MatchString(speech) {
		return nil
	}
	known := knownPastText(speaker, target)
	names := pointWords(playerName() + " " + npcName(speaker) + " " + npcName(target))
	var bad []string
	for _, sen := range sentenceSplitRe.FindAllString(speech, -1) {
		if !sharedPastRe.MatchString(sen) {
			continue
		}
		words := pointWords(sharedPastRe.ReplaceAllString(sen, " "))
		hits, total := 0, 0
		for w := range words {
			if names[w] {
				continue
			}
			total++
			if strings.Contains(known, w) {
				hits++
			}
		}
		// nothing specific in it ("you remember?") or something they really talked about: fine
		if total == 0 || hits*2 >= total || hits >= 2 {
			continue
		}
		bad = append(bad, strings.TrimSpace(sen))
	}
	return bad
}

// knownPastText: what really passed between them (both their conversation histories, the lines said near them)
// and what the speaker remembers, lowercased.
func knownPastText(speaker, target string) string {
	var b strings.Builder
	for _, id := range []string{speaker, target} {
		if id == "" || id == "player" {
			continue
		}
		n := npcSnapshot(id)
		for _, l := range n.History {
			b.WriteString(l.Text)
			b.WriteByte('\n')
		}
	}
	b.WriteString(togetherText(npcSnapshot(speaker))) // (2.1.90) what really happened with the player around
	for _, m := range memoriesOf(speaker) {
		b.WriteString(m.Content)
		b.WriteByte('\n')
	}
	for _, d := range dialogueLog() {
		b.WriteString(d.Text)
		b.WriteByte('\n')
	}
	return strings.ToLower(b.String())
}

// dropSentences: speech without those sentences.
func dropSentences(speech string, bad []string) string {
	for _, s := range bad {
		speech = strings.Replace(speech, s, "", 1)
	}
	return strings.Join(strings.Fields(speech), " ")
}
