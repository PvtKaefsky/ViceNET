package main

import (
	"regexp"
	"strings"
	"time"
)

// (2.1.53) No more lines that only back up what someone else just said ("She's right. Rockridge is a bad place",
// "Exactly", "Facts", "What he said"). A line that opens by agreeing with another person's line from the last
// 30 s (one that wasn't said to them) isn't said at all: it adds nothing. Answering a question someone put to
// you ("Yeah, I'm in") and agreeing with the player are left alone.

var affirmThirdRe = regexp.MustCompile(`(?i)^(?:\*[^*]*\*\s*)?(?:(?:she|he|they|[a-z]+)\s*(?:'s|'re|’s|’re| is| are)\s+(?:so |dead |damn |absolutely |totally |100% )?(?:right|not wrong|not lyin'?|not lying|got a point|on point|spittin'?)|what (?:she|he|they|[a-z]+) said)\b`)
var affirmWordRe = regexp.MustCompile(`(?i)^(?:\*[^*]*\*\s*)?(?:exactly|facts|true|truth|agreed|for real|fr|real talk|preach|yeah|yep|yup|mm-?hmm|word|same|amen|right|couldn'?t agree more|ain'?t that the truth|tell me about it)\s*[,.!?—–-]`)

// echoesOther: the line the speech only agrees with ("" when it isn't one of those).
func echoesOther(speaker, speech string) string {
	sp := strings.TrimSpace(spokenPart(speech))
	if sp == "" {
		return ""
	}
	third := affirmThirdRe.FindStringSubmatch(sp)
	word := affirmWordRe.MatchString(sp)
	if third == nil && !word {
		return ""
	}
	if third != nil { // "you're right" / "I'm right" aren't about someone else
		low := strings.ToLower(third[0])
		if strings.HasPrefix(low, "you") || strings.HasPrefix(low, "i'") || strings.HasPrefix(low, "i’") || strings.HasPrefix(low, "it") || strings.HasPrefix(low, "that") {
			if !strings.Contains(low, "said") {
				return ""
			}
		}
	}
	lines := lastDLines(10)
	for i := len(lines) - 1; i >= 0; i-- {
		d := lines[i]
		if time.Since(d.Time) > 30*time.Second {
			break
		}
		if d.SpeakerID == speaker {
			return "" // their own line came after: whatever this agrees with is part of their talk
		}
		if d.SpeakerID == "player" || d.SpeakerID == "" || d.Vanilla {
			return "" // the last thing said was the player's (or the game's): agreeing with them is an answer
		}
		if d.TargetID == speaker {
			return "" // said to them: "yeah" is their answer
		}
		return d.Text
	}
	return ""
}
