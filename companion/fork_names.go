package main

import (
	"errors"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	nameFormKey   = "\x00name:"
	nameRetry     = 60 * time.Second
	nameMaxTries  = 3
	nameFormBytes = 80
)

type nameAsk struct {
	busy  bool
	tries int
	last  time.Time
}

var (
	nameMu   sync.Mutex
	nameAsks = map[string]*nameAsk{}

	nameSnapPtr uintptr
	nameSnapLen int
	nameSnap    [][2]string
)

// displayName returns the form of the person's name n that ViceNet shows: with the language ru, the name form the cache
// holds, asking the meta role for it in the background where the cache has none yet, and n otherwise. "You", "someone" and
// "stranger" are the dictionary's.
func displayName(n string) string {
	if n == "" || curLang().Code != "ru" {
		return n
	}
	if n == "You" || n == "someone" || n == "stranger" {
		return hudText(n)
	}
	if strings.ContainsFunc(n, isCyrillic) {
		return n
	}
	i18nMu.Lock()
	f, ok := i18nLoadLocked("ru")[nameFormKey+n]
	i18nMu.Unlock()
	if ok {
		return f
	}
	askNameForm(n)
	return n
}

func isCyrillic(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }

// speakerLabel returns a subtitle's speaker label: the display name of who, with the label vol gives, through the
// dictionary's template with the language ru.
func speakerLabel(who, vol string) string {
	if who == "" {
		return ""
	}
	suffix := map[string]string{"whisper": " (whispering)", "self": " (to themselves)", "phone": " (on the phone)"}[vol]
	if curLang().Code != "ru" {
		return who + suffix
	}
	name := displayName(who)
	if t, ok := forkRu["{1}"+suffix]; ok && suffix != "" {
		return strings.Replace(t, "{1}", name, 1)
	}
	return name + suffix
}

// askNameForm starts one meta call for n's name form, unless one runs, the last ended less than nameRetry ago, or
// nameMaxTries were made.
func askNameForm(n string) {
	if !roleUsable("meta") {
		return
	}
	nameMu.Lock()
	a := nameAsks[n]
	if a == nil {
		a = &nameAsk{}
		nameAsks[n] = a
	}
	if a.busy || a.tries >= nameMaxTries || (a.tries > 0 && time.Since(a.last) < nameRetry) {
		nameMu.Unlock()
		return
	}
	a.busy = true
	a.tries++
	nameMu.Unlock()
	go func() {
		out, err := chatMin("meta", []Msg{{Role: "user", Content: namePrompt(n)}}, "name writer", 60)
		f, ok := nameFormAnswer(out, err)
		if ok {
			i18nMu.Lock()
			d := i18nLoadLocked("ru")
			if _, had := d[nameFormKey+n]; !had {
				d[nameFormKey+n] = f
				i18nSaveLocked("ru")
			}
			i18nMu.Unlock()
			uiDirty()
		}
		nameMu.Lock()
		a.busy = false
		a.last = time.Now()
		if errors.Is(err, errAIOff) || errors.Is(err, errGameIdle) {
			a.tries--
		}
		nameMu.Unlock()
	}()
}

func namePrompt(n string) string {
	return "Write this person's name in Cyrillic letters, the way Russian text writes it: " + n + "\n" +
		"Reply with only the name, on one line, with no quotes and no explanation."
}

// nameFormAnswer accepts a meta reply as a name form: one line of valid UTF-8, at most nameFormBytes once trimmed, with
// a Cyrillic letter and no control character.
func nameFormAnswer(out string, err error) (string, bool) {
	out = strings.TrimSpace(out)
	if err != nil || out == "" || len(out) > nameFormBytes || !utf8.ValidString(out) ||
		strings.ContainsFunc(out, unicode.IsControl) || !strings.ContainsFunc(out, isCyrillic) {
		return "", false
	}
	return out, true
}

// nameFormsIn replaces each whole-word original name in s whose name form the cache d holds with that form. The caller
// holds i18nMu.
func nameFormsIn(d map[string]string, s string) string {
	if !strings.ContainsFunc(s, func(r rune) bool { return r < 0x80 && unicode.IsLetter(r) }) {
		return s
	}
	for _, p := range nameFormList(d) {
		for from := 0; ; {
			at := wordIndex(s[from:], p[0])
			if at < 0 {
				break
			}
			at += from
			s = s[:at] + p[1] + s[at+len(p[0]):]
			from = at + len(p[1])
		}
	}
	return s
}

// nameFormList returns the cache's original names and name forms, longest original first, rebuilt when d changes.
func nameFormList(d map[string]string) [][2]string {
	if p := reflect.ValueOf(d).Pointer(); p != nameSnapPtr || len(d) != nameSnapLen {
		nameSnapPtr, nameSnapLen, nameSnap = p, len(d), nil
		for k, v := range d {
			if o, ok := strings.CutPrefix(k, nameFormKey); ok && o != "" {
				nameSnap = append(nameSnap, [2]string{o, v})
			}
		}
		sort.Slice(nameSnap, func(i, j int) bool {
			if len(nameSnap[i][0]) != len(nameSnap[j][0]) {
				return len(nameSnap[i][0]) > len(nameSnap[j][0])
			}
			return nameSnap[i][0] < nameSnap[j][0]
		})
	}
	return nameSnap
}

var (
	nameWordRe = regexp.MustCompile(`\p{L}+(?:['’-]\p{L}+)*`)
)

// latinNames returns text with each Cyrillic word that names a person around the player, or the player, replaced by that
// name as it is stored, for matching a line against stored names. It reads the cached name forms and their singular case
// endings. A word that may be an ordinary one, in lower case or at the start of a sentence, counts only as an address
// between punctuation marks, or at the start where its form is long enough. text is not for display.
func latinNames(text string) string {
	if curLang().Code != "ru" || !strings.ContainsFunc(text, isCyrillic) {
		return text
	}
	s := currentWorld()
	if s == nil {
		return text
	}
	stored := []string{playerName()}
	for _, p := range s.Peds {
		if p.Human {
			full, _ := nameParts(p.ID)
			stored = append(stored, full)
		}
	}
	type form struct {
		name string
		base int
	}
	exact, cased := map[string]form{}, map[string]form{}
	i18nMu.Lock()
	d := i18nLoadLocked("ru")
	for _, n := range stored {
		words, forms := strings.Fields(n), strings.Fields(d[nameFormKey+n])
		if len(words) == 0 || len(forms) == 0 {
			continue
		}
		if len(words) != len(forms) {
			words, forms = words[:1], forms[:1]
		}
		for i, f := range forms {
			f = nameFold(f)
			v := form{words[i], utf8.RuneCountInString(f)}
			if _, ok := exact[f]; !ok {
				exact[f] = v
			}
			for _, c := range nameCases(f) {
				if _, ok := cased[c]; !ok {
					cased[c] = v
				}
			}
		}
	}
	i18nMu.Unlock()
	if len(exact) == 0 {
		return text
	}
	var out strings.Builder
	last := 0
	for _, m := range nameWordRe.FindAllStringIndex(text, -1) {
		w := text[m[0]:m[1]]
		key := nameFold(w)
		f, whole := exact[key]
		if !whole {
			var ok bool
			if f, ok = cased[key]; !ok {
				continue
			}
		}
		before := strings.TrimRight(text[:m[0]], " \t\n\"'«“”„—–-(")
		after := strings.TrimLeft(text[m[1]:], " \t\n\"'»“”)")
		starts := before == "" || strings.ContainsAny(before[len(before)-1:], ".!?:;") || strings.HasSuffix(before, "…")
		alone := (starts || strings.HasSuffix(before, ",")) && (after == "" || strings.ContainsAny(after[:1], ",.!?:;") || strings.HasPrefix(after, "…"))
		first, size := utf8.DecodeRuneInString(w)
		second, _ := utf8.DecodeRuneInString(w[size:])
		capital := unicode.IsUpper(first) && !unicode.IsUpper(second)
		if capital && !starts || whole && (alone || starts && f.base >= 4) || capital && f.base >= 5 {
			out.WriteString(text[last:m[0]] + f.name)
			last = m[1]
		}
	}
	return out.String() + text[last:]
}

// ruNamesSelf reports whether a Russian line gives first as the speaker's own name.
func ruNamesSelf(text, first string) bool {
	name := `[\s—–-]+` + regexp.QuoteMeta(first) + `(?:\s+(?-i:\p{Lu})\pL+)?`
	return regexp.MustCompile(`(?i)(?:^|[^\pL])(?:(?:меня зовут|зови(?:те)? меня)` + name + `(?:[^\pL]|$)|(?:я|это)` + name + `(?:\s*(?:[,.!?…;:—–]|$)|\s+(?:и|а|из)\s))`).MatchString(text)
}

func nameFold(s string) string { return strings.ReplaceAll(strings.ToLower(s), "ё", "е") }

// nameCases returns the singular case forms Russian gives a first name or surname whose folded nominative is f, none for
// a name that does not decline.
func nameCases(f string) []string {
	r, n := utf8.DecodeLastRuneInString(f)
	stem, ends := f, "а у ом ем е"
	switch r {
	case 'а':
		stem, ends = f[:len(f)-n], "ы и е у ой ей"
	case 'я':
		stem, ends = f[:len(f)-n], "и е ю ей"
	case 'й', 'ь':
		stem, ends = f[:len(f)-n], "я ю ем е и ью"
	case 'о', 'е', 'и', 'у', 'ы', 'э', 'ю':
		return nil
	}
	var out []string
	for _, e := range strings.Fields(ends) {
		out = append(out, stem+e)
	}
	return out
}
