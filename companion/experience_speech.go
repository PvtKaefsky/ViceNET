package main

// (2.5.5) Words as experiences. A line that was really said (its voice started: not one queued, cut or dropped)
// is a social experience for the one it was said to: an insult happened, an apology happened, a promise was
// made. What the words *claimed* is a different thing: "remember when we went to the club last week?" is a
// claim, never evidence that the club visit happened (validateHistoricalClaims). And a line isn't a story of its
// own: a conversation's meaningful acts are consolidated into one conversational experience per pair (closed
// after 3 quiet minutes).

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type SpeechAct struct {
	Act     string    `json:"act"` // insult, compliment, apology, reassurance, confession, disclosure, promise, refusal, invitation, concern, agreement, disagreement
	Speaker string    `json:"speaker"`
	Target  string    `json:"target"`
	Text    string    `json:"text"`
	At      time.Time `json:"at"`
}

// SpeechExperience: a delivered line, what it did, and what it claimed (claims aren't facts).
type SpeechExperience struct {
	Acts   []string
	Claims []string
}

var speechActRes = []struct {
	act string
	re  *regexp.Regexp
}{
	{"apology", regexp.MustCompile(`(?i)\b(i'?m (so |really )?sorry|i apologi[sz]e|my bad|forgive me|i was wrong)\b`)},
	{"insult", regexp.MustCompile(`(?i)\b(you(?:'re| are) (an? )?(idiot|moron|stupid|useless|pathetic|worthless|loser|joke|clown|bitch|asshole|piece of shit)|fuck you|screw you|shut (the fuck )?up|dumbass|dipshit)\b`)},
	{"compliment", regexp.MustCompile(`(?i)\b(you look (good|great|amazing|beautiful|nice)|nice (work|job|one)|good (job|work)|you'?re (the best|amazing|awesome|a legend|smart|funny)|proud of you|i like your)\b`)},
	{"reassurance", regexp.MustCompile(`(?i)\b(it'?s (gonna be|going to be) (ok|okay|fine|alright)|don'?t worry|you'?re safe|i got you|i'?m here|we'?re good)\b`)},
	{"confession", regexp.MustCompile(`(?i)\b(i have to (tell|confess)|truth is|i never told (anyone|you)|i lied|i did it)\b`)},
	{"disclosure", regexp.MustCompile(`(?i)\b(my (mom|dad|mother|father|sister|brother|kid|ex|wife|husband) (is|was|died|left)|i grew up|when i was (a kid|little|young)|i'?ve (been|got) (depressed|sick|struggling))\b`)},
	{"promise", regexp.MustCompile(`(?i)\b(i promise|i swear|you have my word|i'?ll (be there|make it up|pay you back|call you|take care of it)|count on me)\b`)},
	{"refusal", regexp.MustCompile(`(?i)^\W*(no\b|nah\b|nope\b|not happening|i (won'?t|can'?t|refuse)|forget it|hell no)`)},
	{"invitation", regexp.MustCompile(`(?i)\b(wanna (come|grab|get|hang)|want to (come|grab|get|hang)|come with (me|us)|let'?s (go|grab|get|hang)|join (me|us))\b`)},
	{"concern", regexp.MustCompile(`(?i)\b(are you (ok|okay|alright|good)|you (ok|okay|alright)\?|i'?m worried|be careful|take care of yourself|you look (tired|hurt|pale|upset))\b`)},
	{"agreement", regexp.MustCompile(`(?i)^\W*(yeah,? (you'?re right|exactly|totally)|exactly|agreed|true that|fair point|you'?re right)\b`)},
	{"disagreement", regexp.MustCompile(`(?i)\b(that'?s (bullshit|not true|wrong)|you'?re wrong|i don'?t (agree|think so)|no way that'?s)\b`)},
}

// classifySpeechAct: what a line does (several can apply; none: small talk).
func classifySpeechAct(line string) []string {
	var out []string
	for _, r := range speechActRes {
		if r.re.MatchString(line) {
			out = append(out, r.act)
		}
	}
	return out
}

var pastClaimRe = regexp.MustCompile(`(?i)\b(remember (when|that|the time)|last (time|week|night|month) (we|you|i)|that time (we|you)|back when (we|you)|we (went|did|had|saw) .{0,40}\b(yesterday|last|ago))`)

// validateHistoricalClaims: the claims about a shared past in a line (never facts: only what the episodes say
// happened is evidence).
func validateHistoricalClaims(line string) []string {
	var out []string
	for _, sent := range vocabSentRe.FindAllString(line, -1) {
		if pastClaimRe.MatchString(sent) {
			out = append(out, strings.TrimSpace(sent))
		}
	}
	return out
}

// extractConversationExperience: a line as a speech experience.
func extractConversationExperience(line string) SpeechExperience {
	return SpeechExperience{Acts: classifySpeechAct(line), Claims: validateHistoricalClaims(line)}
}

var speechActMeta = map[string]struct {
	themes []string
	val    float64
	imp    float64
}{
	"insult": {[]string{"humiliation", "rejection"}, -0.7, 0.55}, "compliment": {[]string{"kindness", "affection"}, 0.5, 0.35},
	"apology": {[]string{"reconciliation"}, 0.4, 0.5}, "reassurance": {[]string{"safety", "kindness"}, 0.4, 0.35},
	"confession": {[]string{"trust"}, 0.2, 0.55}, "disclosure": {[]string{"trust", "affection"}, 0.3, 0.45},
	"promise": {[]string{"reliability"}, 0.3, 0.4}, "refusal": {[]string{"rejection"}, -0.3, 0.35},
	"invitation": {[]string{"belonging"}, 0.4, 0.35}, "concern": {[]string{"kindness", "affection"}, 0.4, 0.35},
	"agreement": {[]string{"belonging"}, 0.2, 0.15}, "disagreement": {[]string{"unfairness"}, -0.2, 0.25},
}

// a conversation being gathered: one per pair
type convEpisode struct {
	a, b  string // keys (player = "player")
	acts  []SpeechAct
	place string
	first time.Time
	last  time.Time
}

var (
	convMu   sync.Mutex
	convOpen = map[string]*convEpisode{}
)

func convKey(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return a + "|" + b
}

// recordDeliveredSpeechExperience: a line whose voice really started (speech lifecycle), from speaker (a key or
// "player") to target. Only meaningful acts are kept; the conversation is written up once it's quiet.
func recordDeliveredSpeechExperience(speaker, target, line, place string) {
	if !expOn() || speaker == "" || target == "" || speaker == target {
		return
	}
	acts := classifySpeechAct(line)
	if len(acts) == 0 {
		return
	}
	k := convKey(speaker, target)
	convMu.Lock()
	c := convOpen[k]
	if c == nil {
		c = &convEpisode{a: speaker, b: target, first: time.Now(), place: place}
		convOpen[k] = c
	}
	for _, a := range acts {
		c.acts = append(c.acts, SpeechAct{Act: a, Speaker: speaker, Target: target, Text: truncate(line, 160), At: time.Now()})
	}
	if len(c.acts) > 12 {
		c.acts = c.acts[len(c.acts)-12:]
	}
	c.last = time.Now()
	convMu.Unlock()
	time.AfterFunc(3*time.Minute+5*time.Second, func() { closeConversations(false) })
}

// closeConversations: conversations quiet for 3 minutes (or all) become experiences.
func closeConversations(all bool) {
	convMu.Lock()
	var done []*convEpisode
	for k, c := range convOpen {
		if all || time.Since(c.last) > 3*time.Minute {
			done = append(done, c)
			delete(convOpen, k)
		}
	}
	convMu.Unlock()
	for _, c := range done {
		conversationExperience(c)
	}
}

// conversationExperience: one episode for a conversation's meaningful acts, experienced by each kept person in
// it from their side (said to them, or said by them).
func conversationExperience(c *convEpisode) {
	if len(c.acts) == 0 {
		return
	}
	themes, val, imp := []string{}, 0.0, 0.0
	var parts []string
	seen := map[string]bool{}
	for _, a := range c.acts {
		m := speechActMeta[a.Act]
		for _, t := range m.themes {
			if !containsStr(themes, t) {
				themes = append(themes, t)
			}
		}
		val += m.val
		imp = max(imp, m.imp)
		k := a.Speaker + a.Act
		if !seen[k] {
			seen[k] = true
			parts = append(parts, fmt.Sprintf("%s %s (%q)", speakerWords(a.Speaker), actVerb(a.Act), truncate(a.Text, 80)))
		}
	}
	sort.Strings(themes)
	ep := &ExperienceEpisode{Category: "conversation", Subcategory: c.acts[0].Act, StartedAt: c.first, EndedAt: c.last, PlaceName: c.place,
		Themes: themes, Speech: c.acts, Importance: imp, Factors: map[string]bool{}, ParticipantRoles: map[string]string{c.a: "speaker", c.b: "speaker"},
		ActorKeys: []string{c.a, c.b}, OutcomeConfidence: 1, Dimensions: ExperienceDimensions{SocialImportance: 0.8, Valence: max(-1, min(1, val/float64(len(c.acts))))},
		Summary: capFirst(strings.Join(parts, "; ")) + "."}
	for i, a := range c.acts {
		ep.Facts = append(ep.Facts, ExperienceFact{ID: fmt.Sprintf("s%d", i+1), Type: "speech_" + a.Act, SubjectKey: a.Speaker, ObjectKey: a.Target, Text: speakerWords(a.Speaker) + " " + actVerb(a.Act), Confidence: 1, Source: "speech"})
	}
	var people []PersonalExperience
	for _, k := range []string{c.a, c.b} {
		if k == "player" {
			continue
		}
		n, ok := personaByKey(k)
		if !ok || n.VNID == "" || n.Deceased {
			continue
		}
		other := c.b
		if k == c.b {
			other = c.a
		}
		ep.Subject = other // for each listener the subject is the other one: set per person below via Role
		people = append(people, PersonalExperience{NPCKey: n.Key, NPCUUID: n.UUID, Role: "listener:" + other, Perception: "participant", Confidence: 1})
	}
	if len(people) == 0 {
		return
	}
	ep.Subject = ""
	commitEpisode(ep, people)
}

func speakerWords(k string) string {
	if k == "player" {
		return playerName()
	}
	return firstNonEmpty(npcName(k), "someone")
}

func actVerb(a string) string {
	return map[string]string{"insult": "insulted the other", "compliment": "complimented the other", "apology": "apologized", "reassurance": "reassured the other",
		"confession": "confessed something", "disclosure": "opened up about something personal", "promise": "made a promise", "refusal": "refused",
		"invitation": "invited the other along", "concern": "showed concern", "agreement": "agreed", "disagreement": "disagreed"}[a]
}

// speechEvidenceFor: the speech acts in an episode the other person did to this listener (for learning).
func speechEvidenceFor(ep ExperienceEpisode, listener string) []SpeechAct {
	var out []SpeechAct
	for _, a := range ep.Speech {
		if a.Target == listener && a.Speaker != listener {
			out = append(out, a)
		}
	}
	return out
}
