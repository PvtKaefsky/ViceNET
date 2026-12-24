package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const noteWords = 8

var (
	gameScripts = map[string][]*unicode.RangeTable{
		"ru": {unicode.Cyrillic}, "zh": {unicode.Han}, "ja": {unicode.Han, unicode.Hiragana, unicode.Katakana},
		"ko": {unicode.Hangul}, "hi": {unicode.Devanagari}, "ar": {unicode.Arabic},
	}
	inPersonRe   = regexp.MustCompile(`(?i)^\s*IN PERSON:\s*$`)
	machineLines = []*regexp.Regexp{actionLineRe, vibeRe, toneLineRe, emoteLineRe, inPersonRe}
	latinWordRe  = regexp.MustCompile(`\p{Latin}[\p{Latin}'’]*`)
	quotedRe     = regexp.MustCompile(`([^:\s]\s*)["“«][^"“”«»]*["”»]`)
	asideRe      = regexp.MustCompile(`["“«][^"“”«»]*["”»]|\*\pL[^*:]*\*`)
	noteBeatRe   = regexp.MustCompile(`\*\pL[^*:]*\*`)
	notePieceRe  = regexp.MustCompile(`[.!?…:]*[^.!?…:]+[.!?…:]*`)
	quoteMask    = strings.NewReplacer(".", "_", "!", "_", "?", "_", ":", "_", "…", "‥")
)

// scriptText reads text against the letters of a game language.
type scriptText []*unicode.RangeTable

func (st scriptText) letters(s string) (n int) {
	for _, r := range s {
		if unicode.In(r, st...) {
			n++
		}
	}
	return n
}

// notePiece reports whether a sentence is one of the model's notes: noteWords Latin words or more with more than three
// Latin letters for each letter of the script, or a Latin introduction that ends with a colon. Quoted words and beats
// don't count.
func (st scriptText) notePiece(s string) bool {
	s = asideRe.ReplaceAllString(s, "")
	words, script := latinWordRe.FindAllString(s, -1), st.letters(s)
	return len(words) >= noteWords && len([]rune(strings.Join(words, ""))) > 3*script ||
		script == 0 && strings.HasSuffix(s, ":") && slices.ContainsFunc(words, func(w string) bool { return unicode.IsLower([]rune(w)[0]) })
}

// noteLine reports whether a whole line without letters of the script is one of the model's notes: noteWords Latin words
// or more, or fewer that end with a colon. Beats don't count.
func (st scriptText) noteLine(line string) bool {
	plain := quotedRe.ReplaceAllString(noteBeatRe.ReplaceAllString(line, ""), "$1")
	words := latinWordRe.FindAllString(plain, -1)
	if len(words) == 0 || st.letters(plain) > 0 {
		return false
	}
	return len(words) >= noteWords || strings.HasSuffix(strings.TrimSpace(plain), ":")
}

// pieces cuts a line into sentences. A mark inside a quotation or a beat doesn't end one.
func pieces(line string) (out []string) {
	masked := asideRe.ReplaceAllStringFunc(line, quoteMask.Replace)
	for _, at := range notePieceRe.FindAllStringIndex(masked, -1) {
		out = append(out, line[at[0]:at[1]])
	}
	return out
}

// spokenPieces returns a line without the sentences that are notes. What a colon in the person's words introduces stays.
func (st scriptText) spokenPieces(line string) string {
	all := pieces(line)
	if st.letters(line) == 0 || !slices.ContainsFunc(all, st.notePiece) {
		return line
	}
	var kept strings.Builder
	introduced := false
	for _, s := range all {
		script := st.letters(quotedRe.ReplaceAllString(s, "$1")) > 0
		if introduced || !st.notePiece(s) && (script || !latinWordRe.MatchString(s)) {
			kept.WriteString(s)
		}
		introduced = script && strings.HasSuffix(s, ":") || introduced && !script
	}
	return strings.TrimSpace(kept.String())
}

// ownActionLine puts the action splitAction would take from an answer on one ACTION line of its own.
func ownActionLine(reply string) string {
	m := actionLineRe.FindStringSubmatchIndex(reply)
	if m == nil {
		m = inlineAction(reply)
	}
	if m == nil {
		return reply
	}
	line := "\nACTION: " + reply[m[2]:m[3]]
	if m[4] >= 0 {
		line += " PARAMS: " + strings.ReplaceAll(reply[m[4]:m[5]], "\n", " ")
	}
	return reply[:m[0]] + line + "\n" + reply[m[1]:]
}

// withoutNotes returns a model's answer without the notes it wrote about its task. The lines the companion parses stay.
// onlyNotes reports that nothing the person says was left. A game language written in Latin letters changes nothing.
func withoutNotes(reply string) (kept string, onlyNotes bool) {
	st := scriptText(gameScripts[curLang().Code])
	if st == nil || strings.Contains(strings.ToUpper(reply), "[QUIET]") {
		return reply, false
	}
	rest, thought := splitThought(reply)
	rest = ownActionLine(rest)
	var out, parsed []string
	if thought != "" {
		parsed = append(parsed, "THOUGHT: "+thought)
	}
	seen := map[*regexp.Regexp]bool{}
	dropped, said, over, latin := false, false, false, 0
	for _, line := range strings.Split(rest, "\n") {
		if a := actionByName(line); a != nil && !over {
			if !said {
				continue
			}
			line = "ACTION: " + a.Name
		}
		if i := slices.IndexFunc(machineLines, func(re *regexp.Regexp) bool { return re.MatchString(line) }); i >= 0 {
			if !seen[machineLines[i]] {
				out, parsed = append(out, line), append(parsed, line)
			}
			seen[machineLines[i]] = true
			continue
		}
		words := len(latinWordRe.FindAllString(noteBeatRe.ReplaceAllString(line, ""), -1))
		piece := st.spokenPieces(line)
		note := st.noteLine(piece) || piece == "" && words > 0
		if note || over || piece != line {
			dropped = true
		}
		if note {
			over = said
			latin += words
			continue
		}
		if over {
			continue
		}
		if st.letters(piece) > 0 {
			said = true
		} else {
			latin += words
		}
		out = append(out, piece)
	}
	switch {
	case !said && latin >= noteWords:
		return strings.Join(parsed, "\n"), true
	case !said || !dropped:
		return reply, false
	}
	if thought != "" {
		out = append(parsed[:1:1], out...)
	}
	return strings.Join(out, "\n"), false
}

func logNotes(who, reply, kept string) {
	if kept != reply {
		docWrite("guardrail", who+": the model's notes were left out: "+reply)
	}
}

// holdsNotes reports whether what has arrived of an answer holds one of the model's notes, or nothing but notes.
func holdsNotes(early string) bool {
	st := scriptText(gameScripts[curLang().Code])
	if st == nil {
		return false
	}
	if _, only := withoutNotes(early); only {
		return true
	}
	rest, _ := splitThought(early)
	return slices.ContainsFunc(strings.Split(rest, "\n"), func(line string) bool {
		if slices.ContainsFunc(machineLines, func(re *regexp.Regexp) bool { return re.MatchString(line) }) {
			return false
		}
		piece := st.spokenPieces(line)
		return piece != line || st.noteLine(piece)
	})
}

// chatEarly is chatStream that gives say the person's line, with its machine lines so far, once, before the answer has
// ended. A line that holds notes isn't given. said reports that say was called.
func chatEarly(role string, msgs []Msg, who string, say func(string)) (reply string, said bool, err error) {
	ready := false
	reply, err = chatStream(role, msgs, who, func(sofar string) {
		if ready {
			return
		}
		var early string
		if early, ready = lineReady(stripThinking(sofar)); ready && !holdsNotes(early) {
			said = true
			say(early)
		}
	})
	return reply, said, err
}

// chatSpoken is chat for what a person says out loud: the answer comes without the model's notes, and holds no speech
// where it was only notes. With waits, the player waits for this answer: the model is asked once more, and a notice
// says who stays silent if that fails too. A say that isn't nil gets the line early, as chatEarly gives it, and then the
// model isn't asked again.
func chatSpoken(waits bool, role string, msgs []Msg, who string, say func(string)) (string, error) {
	for again := false; ; again = true {
		var reply string
		var said bool
		var err error
		if say != nil && !again {
			reply, said, err = chatEarly(role, msgs, who, say)
		} else {
			reply, err = chat(role, msgs, who)
		}
		if err != nil {
			return "", err
		}
		kept, onlyNotes := withoutNotes(reply)
		logNotes(who, reply, kept)
		if !onlyNotes || !waits || said {
			return kept, nil
		}
		if again {
			notify(displayName(who) + " stays silent: the AI sent only its own notes")
			return kept, nil
		}
		msgs = append(slices.Clone(msgs), Msg{Role: "assistant", Content: reply}, Msg{Role: "user", Content: "Those are your notes about the task. Answer again in the same format, with only what " + who + " says and no notes." + langNote()})
	}
}

// chatText is chat for a text message: the answer comes without the model's notes, or whole where it was only notes.
func chatText(role string, msgs []Msg, who string) (string, error) {
	reply, err := chat(role, msgs, who)
	if kept, onlyNotes := withoutNotes(reply); !onlyNotes {
		logNotes(who, reply, kept)
		reply = kept
	}
	return reply, err
}
