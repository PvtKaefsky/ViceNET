package main

import (
	"regexp"
	"strings"
)

// (2.2.1) Weaker models write what someone does as plain words in the line, without the asterisks: "doesn't look
// up from his screen That's 'cause it IS nothing", "It's a masterclass. beat And you'll get your forty",
// "Whole clip. shifts the Klose to his other hand". Those get their asterisks back before anything else
// reads the line (the speech, the subtitle, the beat filter).

var rpActVerbs = map[string]bool{}

func init() {
	for _, v := range strings.Fields(`looks shrugs sighs laughs smiles grins nods shakes leans rubs taps glances crosses folds raises
	points waves steps turns pulls puts takes sets flexes winces scoffs snorts chuckles smirks rolls scratches adjusts lights
	exhales inhales sips drinks puffs spits stares frowns blinks squints hums whistles mutters grumbles yawns stretches cracks
	wipes checks pockets holsters shifts keeps eyes gestures motions slaps claps snaps tilts cocks jerks throws tosses kicks
	paces sits stands walks backs moves reaches grabs holds slides drops lifts pats clenches bites licks wraps flips peers
	nudges jabs cups scans studies counts fiddles fidgets thumbs drums twirls straightens brushes dusts sniffs coughs clears
	swallows groans grunts gasps flinches stiffens relaxes slumps hunches perks squares spreads opens closes covers presses
	pushes tugs yanks lowers lifts tucks hooks waggles wags jabs bumps elbows pinches strokes pockets unlocks locks starts
	kills revs honks glares scowls beams pouts purses bares narrows widens arches furrows doesn't don't`) {
		rpActVerbs[v] = true
	}
}

var (
	// a lone stage direction between sentences: "beat", "pause", "a beat", "long pause"
	rpLoneBeatRe = regexp.MustCompile(`(?i)(^|[.!?…,]\s+|\s)((?:a |long |short |brief )?(?:beat|pause))(\s+[A-Z]|[.!?…]|$)`)
	// a sentence or line that starts, lower-case, with something done: up to the next sentence that starts upper-case
	rpLeadRe = regexp.MustCompile(`(^|[.!?…]["”]?\s+)([a-z][a-z’']+)(\b[^*.!?…"“”]{0,120})`)
)

// where the spoken words start again after a direction: a capitalised word that opens speech ("That's", "I",
// "Somebody's"), or one whose next few words sound spoken; a name inside the direction ("the Klose") isn't it
var rpSpeechStart = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`i i'm i'll i'd i've you you're you'll that that's this it it's what what's why how
	somebody somebody's nobody nobody's everybody everybody's man bro yeah yea nah no yes okay ok look listen hey and but so we
	we're they they're he he's she she's don't ain't who where when damn shit fuck well oh come let let's get go just not my
	your our there there's here here's whatever sure right alright all if mira oye mami papi girl boy dude homie hold wait
	see told mm hmm uh um ha haha jesus god please thanks thank sorry`) {
		rpSpeechStart[w] = true
	}
}

// rpCut: in "shifts the Klose to his other hand Somebody's got...", where the direction ends (index into rest).
func rpCut(rest string) int {
	ws := strings.Fields(rest)
	pos := 0
	for i, w := range ws {
		at := strings.Index(rest[pos:], w) + pos
		pos = at + len(w)
		if i == 0 || w[0] < 'A' || w[0] > 'Z' {
			continue
		}
		lw := strings.ToLower(strings.Trim(w, ".,!?…;:"))
		if rpSpeechStart[lw] {
			return at
		}
		if end := i + 6; end <= len(ws) && rpSpokenRe.MatchString(strings.Join(ws[i:end], " ")) {
			return at
		}
	}
	return -1
}

// addMissingRP: stage directions written as plain words get their asterisks.
func addMissingRP(s string) string {
	if strings.TrimSpace(s) == "" {
		return s
	}
	s = rpLoneBeatRe.ReplaceAllStringFunc(s, func(m string) string {
		sm := rpLoneBeatRe.FindStringSubmatch(m)
		if strings.HasPrefix(strings.TrimSpace(sm[3]), "*") {
			return m
		}
		return sm[1] + "*" + strings.ToLower(sm[2]) + "*" + sm[3]
	})
	// only outside what's already starred
	parts := splitStars(s)
	for i, p := range parts {
		if p.star {
			continue
		}
		parts[i].text = rpLeadRe.ReplaceAllStringFunc(p.text, func(m string) string {
			sm := rpLeadRe.FindStringSubmatch(m)
			verb := strings.ToLower(sm[2])
			if !rpActVerbs[verb] {
				return m
			}
			rest := sm[2] + sm[3]
			tail := ""
			if c := rpCut(rest); c > 0 {
				rest, tail = rest[:c], " "+rest[c:]
			}
			act := strings.TrimSpace(rest)
			if rpSpokenRe.MatchString(act) || strings.HasPrefix(strings.ToLower(act), "looks like") { // spoken words
				return m
			}
			return sm[1] + "*" + act + "*" + tail
		})
	}
	var b strings.Builder
	for _, p := range parts {
		if p.star {
			b.WriteString("*" + p.text + "*")
		} else {
			b.WriteString(p.text)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

type starPart struct {
	text string
	star bool
}

func splitStars(s string) []starPart {
	var out []starPart
	for {
		i := strings.Index(s, "*")
		if i < 0 {
			out = append(out, starPart{text: s})
			return out
		}
		j := strings.Index(s[i+1:], "*")
		if j < 0 {
			out = append(out, starPart{text: s})
			return out
		}
		out = append(out, starPart{text: s[:i]}, starPart{text: s[i+1 : i+1+j], star: true})
		s = s[i+2+j:]
	}
}
