package main

import (
	"errors"
	"reflect"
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
