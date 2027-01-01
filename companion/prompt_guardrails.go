package main

// (2.5.5) Vocabulary rules from the System Prefixes: words and phrases the AI must not use. Telling the model is
// not enough, so the rules are also enforced on what it actually wrote, after every other change to a line and
// before it's said, shown, texted or remembered:
//   prompt_only  only told to the model
//   replace      the term is swapped for its replacement ("Florida" -> "Leonida")
//   regenerate   the line is asked for again within the same turn (where one exists); else the sentence goes
//   block        the sentence with it is left out (nothing left: nothing is said)
// Only natural-language text is touched (a line, a text, narration), never JSON keys, action names, ids or
// world records. Player-written text and the game's own lines are never changed.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"unicode"
)

type vocabHit struct {
	Term  BannedTerm
	Start int
	End   int
	Found string
}

type VocabResult struct {
	Hits      []vocabHit
	Replaced  int
	NeedRegen bool
	Blocked   bool
	Dropped   int // sentences left out
}

var (
	vocabReMu    sync.Mutex
	vocabReCache = map[string]*regexp.Regexp{}
)

// normalizeVocabularyText: curly quotes and dashes made plain, runs of spaces one space.
func normalizeVocabularyText(s string) string {
	r := strings.NewReplacer("’", "'", "‘", "'", "‐", "-", "‑", "-", "–", "-", "—", "-", "\u00a0", " ")
	return strings.Join(strings.Fields(r.Replace(s)), " ")
}

// termPattern: the term as a pattern: spaces match any spacing, apostrophes either kind, hyphens a hyphen,
// space or nothing; whole_word and phrase need a non-letter (or the edge) on both sides (Unicode letters).
func termPattern(t BannedTerm) (*regexp.Regexp, error) {
	key := fmt.Sprintf("%s|%s|%v", t.Text, t.MatchMode, t.CaseSensitive)
	vocabReMu.Lock()
	defer vocabReMu.Unlock()
	if re, ok := vocabReCache[key]; ok {
		return re, nil
	}
	txt := normalizeVocabularyText(t.Text)
	if txt == "" {
		return nil, errors.New("empty term")
	}
	var b strings.Builder
	for _, r := range txt {
		switch {
		case r == ' ':
			b.WriteString(`[\s]+`)
		case r == '\'':
			b.WriteString(`['’‘]`)
		case r == '-':
			b.WriteString(`[-‐‑–—\s]?`)
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	core := b.String()
	pat := "(" + core + ")"
	if t.MatchMode != "substring" {
		pat = `(?:^|[^\p{L}\p{N}_])(` + core + `)(?:$|[^\p{L}\p{N}_])`
	}
	if !t.CaseSensitive {
		pat = "(?i)" + pat
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return nil, err
	}
	vocabReCache[key] = re
	return re, nil
}

// findBannedTerms: every place a rule's term appears (the first rule to claim a span wins).
func findBannedTerms(text string, rules []BannedTerm) []vocabHit {
	var hits []vocabHit
	for _, t := range rules {
		re, err := termPattern(t)
		if err != nil {
			continue
		}
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			if len(m) < 4 || m[2] < 0 {
				continue
			}
			overlap := false
			for _, h := range hits {
				if m[2] < h.End && h.Start < m[3] {
					overlap = true
					break
				}
			}
			if !overlap {
				hits = append(hits, vocabHit{Term: t, Start: m[2], End: m[3], Found: text[m[2]:m[3]]})
			}
		}
	}
	return hits
}

// applyVocabularyReplacements: replace-rules swapped for their replacements (capitalized like the word it
// replaces). Returns the text and how many were replaced.
func applyVocabularyReplacements(text string, rules []BannedTerm) (string, int) {
	n := 0
	for _, t := range rules {
		if t.Enforcement != "replace" || t.Replacement == "" {
			continue
		}
		re, err := termPattern(t)
		if err != nil {
			continue
		}
		var out strings.Builder
		last := 0
		for _, m := range re.FindAllStringSubmatchIndex(text, -1) {
			if len(m) < 4 || m[2] < 0 {
				continue
			}
			out.WriteString(text[last:m[2]])
			out.WriteString(matchCase(text[m[2]:m[3]], t.Replacement))
			last = m[3]
			n++
		}
		out.WriteString(text[last:])
		text = out.String()
	}
	return text, n
}

func matchCase(found, repl string) string {
	if found == "" || repl == "" {
		return repl
	}
	if strings.ToUpper(found) == found && len(found) > 1 && strings.ToLower(found) != found {
		return strings.ToUpper(repl)
	}
	r := []rune(found)
	if unicode.IsUpper(r[0]) {
		rr := []rune(repl)
		rr[0] = unicode.ToUpper(rr[0])
		return string(rr)
	}
	return repl
}

var vocabSentRe = regexp.MustCompile(`[^.!?…]+[.!?…]*\s*`)

// dropSentencesWith: the sentences that contain one of the hits left out.
func dropSentencesWith(text string, rules []BannedTerm) (string, int) {
	var keep []string
	dropped := 0
	for _, s := range vocabSentRe.FindAllString(text, -1) {
		if len(findBannedTerms(s, rules)) > 0 {
			dropped++
			continue
		}
		keep = append(keep, s)
	}
	return strings.TrimSpace(strings.Join(keep, "")), dropped
}

// validateGeneratedText: the rules applied to a piece of generated text. canRegen: the caller can ask again
// (then regenerate-rules only flag it); otherwise a regenerate-rule with a replacement replaces, without one
// the sentence goes.
func validateGeneratedText(text string, rules []BannedTerm, canRegen bool) (string, VocabResult) {
	var res VocabResult
	if len(rules) == 0 || strings.TrimSpace(text) == "" {
		return text, res
	}
	res.Hits = findBannedTerms(text, rules)
	if len(res.Hits) == 0 {
		return text, res
	}
	out, n := applyVocabularyReplacements(text, rules)
	res.Replaced = n
	var blockRules, regenRules []BannedTerm
	for _, t := range rules {
		switch t.Enforcement {
		case "block":
			blockRules = append(blockRules, t)
		case "regenerate":
			if canRegen {
				regenRules = append(regenRules, t)
			} else if t.Replacement != "" {
				r := t
				r.Enforcement = "replace"
				var k int
				out, k = applyVocabularyReplacements(out, []BannedTerm{r})
				res.Replaced += k
			} else {
				blockRules = append(blockRules, t)
			}
		}
	}
	if len(regenRules) > 0 && len(findBannedTerms(out, regenRules)) > 0 {
		res.NeedRegen = true
	}
	if len(blockRules) > 0 && len(findBannedTerms(out, blockRules)) > 0 {
		out, res.Dropped = dropSentencesWith(out, blockRules)
		res.Blocked = strings.TrimSpace(out) == ""
	}
	return out, res
}

// validateGeneratedSpeech: the same for a spoken line (the caller can usually ask again).
func validateGeneratedSpeech(text string, rules []BannedTerm) (string, VocabResult) {
	return validateGeneratedText(text, rules, true)
}

// buildVocabularyRetryInstruction: what the model is told when a line is asked for again.
func buildVocabularyRetryInstruction(res VocabResult) string {
	var terms []string
	seen := map[string]bool{}
	for _, h := range res.Hits {
		k := strings.ToLower(h.Term.Text)
		if seen[k] || (h.Term.Enforcement != "regenerate" && h.Term.Enforcement != "block") {
			continue
		}
		seen[k] = true
		terms = append(terms, `"`+h.Term.Text+`"`)
	}
	return "Say that again without " + strings.Join(terms, ", ") + " (those words aren't used here). Same format, same meaning, in your own words."
}

// vocabularyPromptLines: the rules as one compact line for the system message.
func vocabularyPromptLines(rules []BannedTerm) string {
	var never, swap []string
	for _, t := range rules {
		if t.Replacement != "" {
			swap = append(swap, fmt.Sprintf("%q -> %q", t.Text, t.Replacement))
		} else {
			never = append(never, fmt.Sprintf("%q", t.Text))
		}
	}
	var out []string
	if len(swap) > 0 {
		out = append(out, "Say instead: "+strings.Join(swap, ", ")+".")
	}
	if len(never) > 0 {
		out = append(out, "Never use: "+strings.Join(never, ", ")+".")
	}
	return strings.Join(out, " ")
}

// validateBannedTerms: modes known, no term twice with different handling, no replacement chains that loop.
func validateBannedTerms(l []BannedTerm) error {
	seen := map[string]BannedTerm{}
	for i := range l {
		t := &l[i]
		t.Text = strings.TrimSpace(t.Text)
		if t.Text == "" {
			return errors.New("a banned term is empty")
		}
		if t.MatchMode == "" {
			t.MatchMode = "whole_word"
			if strings.Contains(t.Text, " ") {
				t.MatchMode = "phrase"
			}
		}
		if t.MatchMode != "whole_word" && t.MatchMode != "phrase" && t.MatchMode != "substring" {
			return fmt.Errorf("%q: match mode is whole_word, phrase or substring", t.Text)
		}
		if t.Enforcement == "" {
			t.Enforcement = "replace"
			if t.Replacement == "" {
				t.Enforcement = "regenerate"
			}
		}
		switch t.Enforcement {
		case "prompt_only", "regenerate", "block":
		case "replace":
			if t.Replacement == "" {
				return fmt.Errorf("%q: replace needs a replacement", t.Text)
			}
		default:
			return fmt.Errorf("%q: enforcement is prompt_only, replace, regenerate or block", t.Text)
		}
		if _, err := termPattern(*t); err != nil {
			return fmt.Errorf("%q: %v", t.Text, err)
		}
		k := strings.ToLower(normalizeVocabularyText(t.Text))
		if o, ok := seen[k]; ok && (o.Replacement != t.Replacement || o.Enforcement != t.Enforcement) {
			return fmt.Errorf("%q is listed twice with different rules", t.Text)
		}
		seen[k] = *t
	}
	return vocabularyCycle(l)
}

// vocabularyCycle: A -> B -> A (or a replacement that contains its own term) never settles.
func vocabularyCycle(l []BannedTerm) error {
	next := map[string]string{}
	for _, t := range l {
		if t.Enforcement == "replace" && t.Replacement != "" {
			next[strings.ToLower(normalizeVocabularyText(t.Text))] = strings.ToLower(normalizeVocabularyText(t.Replacement))
		}
	}
	for _, t := range l {
		if t.Enforcement != "replace" || t.Replacement == "" {
			continue
		}
		if len(findBannedTerms(t.Replacement, []BannedTerm{{Text: t.Text, MatchMode: t.MatchMode}})) > 0 {
			return fmt.Errorf("%q's replacement %q contains it again", t.Text, t.Replacement)
		}
		cur, seen := strings.ToLower(normalizeVocabularyText(t.Text)), map[string]bool{}
		for {
			if seen[cur] {
				return fmt.Errorf("replacements loop: %q comes back to itself", t.Text)
			}
			seen[cur] = true
			n, ok := next[cur]
			if !ok {
				break
			}
			cur = n
		}
	}
	return nil
}

// vocabularyRulesFor: the rules that apply to text of this task from this person (a vocabulary rule follows its
// prefix's scope; prompt-only rules aren't enforced). Off: none.
func vocabularyRulesFor(task, npcKey string) []BannedTerm {
	c := C()
	if !c.SystemPrefixesEnabled || !c.StrictVocabularyEnabled {
		return nil
	}
	ctx := withPrefixTask(nil, task, npcKey)
	pc := resolvePrefixContext(ctx, "default", "")
	applied, _ := resolveSystemPrefixes(currentPrefixSnapshot(), pc)
	var out []BannedTerm
	for _, p := range applied {
		for _, t := range p.BannedTerms {
			if t.Enforcement != "prompt_only" {
				out = append(out, t)
			}
		}
	}
	return out
}

// cleanGeneratedLine: a line or text from a path that can't ask again (reactions, texts, group chat, narration,
// any other speech): replaced, or the sentence left out. ok false: nothing is left to say.
func cleanGeneratedLine(task, npcKey, who, text string) (string, bool) {
	rules := vocabularyRulesFor(task, npcKey)
	if len(rules) == 0 {
		return text, true
	}
	out, res := validateGeneratedText(text, rules, false)
	if len(res.Hits) > 0 {
		docWrite("vocabulary", fmt.Sprintf("%s (%s): %d prohibited term(s) found; %d replaced, %d sentence(s) left out%s", firstNonEmpty(who, "someone"), task, len(res.Hits), res.Replaced, res.Dropped, map[bool]string{true: ": nothing left, not said", false: ""}[res.Blocked]))
	}
	return out, strings.TrimSpace(out) != ""
}
