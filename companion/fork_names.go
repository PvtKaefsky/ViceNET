package main

import (
	"errors"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	nameFormKey   = "\x00name:"
	nameAskedKey  = "\x00named:"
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
// holds, asking the meta role for it in the background where the cache has none yet or one that may be cut and was not asked for
// again, and n where it has none. "You", "someone" and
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
	d := i18nLoadLocked("ru")
	f, ok := d[nameFormKey+n]
	asked := d[nameAskedKey+n] != ""
	i18nMu.Unlock()
	if !ok {
		f = n
	}
	if !ok || !asked && nameFormCut(n, f) {
		askNameForm(n)
	}
	return f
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
// nameMaxTries were made. Where the form the cache then holds may still be cut, an answer marks n as asked, so that a form
// that is only short is not asked for again.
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
		out, err := chatMin("meta", []Msg{{Role: "user", Content: namePrompt(n)}}, "name writer", max(60, rewriteRoom("meta")))
		f, ok := nameFormAnswer(out, err)
		ok = ok && !answerCut("name writer", out)
		if err == nil {
			i18nMu.Lock()
			d := i18nLoadLocked("ru")
			old, had := d[nameFormKey+n]
			if ok && (!had || nameFormCut(n, old) && !nameFormCut(n, f)) {
				d[nameFormKey+n] = f
				nameSnapLen = -1
			}
			if ok || had {
				if nameFormCut(n, d[nameFormKey+n]) {
					d[nameAskedKey+n] = "1"
				}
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

// nameFormCut reports whether the name form f may be a cut one of the name n: it has fewer words, or its last word has
// less than half the letters of n's last word. Some whole forms, such as Ли for Leigh, look the same.
func nameFormCut(n, f string) bool {
	words, forms := strings.Fields(n), strings.Fields(f)
	if len(words) == 0 || len(forms) < len(words) {
		return len(words) > 0
	}
	return 2*utf8.RuneCountInString(forms[len(forms)-1]) < utf8.RuneCountInString(words[len(words)-1])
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

var nameWordRe = regexp.MustCompile(`\p{L}+(?:['’-]\p{L}+)*`)

var nameHeard = map[string]string{"Lucia": "лючия лусия люсия лучия люся луси"}

var nameStop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`беном берри бланк брака браке валяй видим вилла вином вынесу газом героина гранд греха дайте дамой данной делала
		делали делаю делая делом долой домой домом достанем достану дураком дурой душой дюжина дюжину дюжины закон имени
		камерой карма карман кармана кармане карману карманы карри карта карте картель картина картине картину карту кость
		кричу круче крыса крысу курите линию лучшие максимум малой мартини мелодию мелодия мести милое милый минни миром
		молоком мышей мэром надену наедине никому няней одета пение перелом повел полет полета полететь полетим полетит порой
		потер потере потеряем потом пулей путей путем пятом район района районе раком рейса рейсом родня романы рулем салон
		самом сарай святой сидим синей сирена сирены скота слева слива слова слове слову совета совете совету советы станем стану
		стена стене стену степени степень судом сыном сядем теней тоном уйдем фильм франк хорошем часом чудом шанса шансом`) {
		nameStop[w] = true
	}
}

type nearName struct {
	name, form string
	who        int
}

// latinNames returns text with each Cyrillic word that names a person around the player, or the player, replaced by that
// name as it is stored, for matching a line against stored names. It reads the cached name forms and their singular case
// endings. A word that may be an ordinary one, in lower case or at the start of a sentence, counts only as an address
// between punctuation marks, or at the start where its form is long enough. text is not for display.
func latinNames(text string) string { return readNames(text, false) }

// heardNames does what latinNames does for words the player said, which speech recognition may have misheard: it also
// reads the forms of nameHeard, and a text that names nobody near is read once more by nameMisheard.
func heardNames(text string) string { return readNames(text, true) }

func readNames(text string, heard bool) string {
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
		who  int
	}
	var near []nearName
	exact, cased := map[string]form{}, map[string]form{}
	i18nMu.Lock()
	d := i18nLoadLocked("ru")
	for who, n := range stored {
		words, forms := strings.Fields(n), strings.Fields(d[nameFormKey+n])
		if len(words) == 0 || len(forms) == 0 {
			continue
		}
		if len(words) != len(forms) {
			words, forms = words[:1], forms[:1]
		}
		for i, f := range forms {
			f = nameFold(f)
			v := form{words[i], utf8.RuneCountInString(f), who}
			if i == 0 {
				near = append(near, nearName{words[i], f, who})
			}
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
	named := func(w string) bool { return exact[w].name != "" || cased[w].name != "" }
	for who, n := range stored {
		first, _, _ := strings.Cut(n, " ")
		if !heard {
			break
		}
		for _, f := range strings.Fields(nameHeard[first]) {
			near = append(near, nearName{first, f, who})
			for i, c := range append([]string{f}, nameCases(f)...) {
				if named(c) || nameOfAnother(c, first) {
					continue
				}
				if v := (form{first, 5, who}); i == 0 {
					exact[c] = v
				} else {
					cased[c] = v
				}
			}
		}
	}
	if len(exact) == 0 {
		return text
	}
	var out strings.Builder
	last, found := 0, false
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
		starts, alone, capital := namePlace(text, m[0], m[1])
		if capital && !starts || whole && (alone || starts && f.base >= 4) || capital && f.base >= 5 {
			out.WriteString(text[last:m[0]] + f.name)
			last, found = m[1], found || f.who > 0
		}
	}
	text = out.String() + text[last:]
	if found || !heard {
		return text
	}
	return nameMisheard(text, near, named)
}

// namePlace reports how the word text[from:to] stands: at the start of a sentence, alone between punctuation marks, and
// with a capital letter followed by none.
func namePlace(text string, from, to int) (starts, alone, capital bool) {
	w := text[from:to]
	before := strings.TrimRight(text[:from], " \t\n\"'«“”„—–-(")
	after := strings.TrimLeft(text[to:], " \t\n\"'»“”)")
	starts = before == "" || strings.ContainsAny(before[len(before)-1:], ".!?:;") || strings.HasSuffix(before, "…")
	alone = (starts || strings.HasSuffix(before, ",")) && (after == "" || strings.ContainsAny(after[:1], ",.!?:;") || strings.HasPrefix(after, "…"))
	first, size := utf8.DecodeRuneInString(w)
	second, _ := utf8.DecodeRuneInString(w[size:])
	return starts, alone, unicode.IsUpper(first) && !unicode.IsUpper(second)
}

// nameMisheard returns text with each capitalised Cyrillic word that is close to the first name of exactly one person of
// near replaced by that name. At the start of a sentence the word has to stand alone and is compared with the nominative
// only. A word that named knows, that belongs to another known person, that describes a person or that is ordinary stays.
func nameMisheard(text string, near []nearName, named func(string) bool) string {
	var out strings.Builder
	last := 0
	for _, m := range nameWordRe.FindAllStringIndex(text, -1) {
		w := nameFold(text[m[0]:m[1]])
		starts, alone, capital := namePlace(text, m[0], m[1])
		if !capital || starts && !alone || named(w) || nameStop[w] || topicStop[w] || pplRead(w).known {
			continue
		}
		hit, many := -1, false
		for i, n := range near {
			if nameClose(w, n.form) || !starts && slices.ContainsFunc(nameCases(n.form), func(c string) bool { return nameClose(w, c) }) {
				many = many || hit >= 0 && near[hit].who != n.who
				hit = i
			}
		}
		if hit < 0 || many || nameOfAnother(w, near[hit].name) {
			continue
		}
		out.WriteString(text[last:m[0]] + near[hit].name)
		last = m[1]
	}
	return out.String() + text[last:]
}

// nameSound gives the letters speech recognition confuses the same number, 1 for vowels and the letters it drops.
var nameSound = map[rune]int{}

func init() {
	for i, like := range []string{"аеиоуыэюяйьъ", "бп", "вф", "гкх", "дт", "жзсцчшщ", "лр", "мн"} {
		for _, r := range like {
			nameSound[r] = i + 1
		}
	}
}

// nameClose reports whether two folded words start with the same letter and differ in at most one letter, or two where
// both have seven or more. Neither may have fewer than five. Letters differ only within one group of nameSound, and only
// a vowel, й, ь, ъ or a letter that repeats the sound before it may be missing.
func nameClose(a, b string) bool {
	const never = 9
	x, y := []rune(a), []rune(b)
	short := min(len(x), len(y))
	if short < 5 || x[0] != y[0] {
		return false
	}
	gap := func(w []rune, i int) int {
		if s := nameSound[w[i]]; s == 1 || i > 0 && s == nameSound[w[i-1]] {
			return 1
		}
		return never
	}
	row := make([]int, len(y)+1)
	for j := range y {
		row[j+1] = row[j] + gap(y, j)
	}
	for i := range x {
		diag := row[0]
		row[0] += gap(x, i)
		for j := range y {
			cost := diag
			if x[i] != y[j] {
				cost++
				if nameSound[x[i]] != nameSound[y[j]] {
					cost = never
				}
			}
			diag = row[j+1]
			row[j+1] = min(cost, diag+gap(x, i), row[j]+gap(y, j))
		}
	}
	return row[len(y)] <= 1 || short >= 7 && row[len(y)] == 2
}

// nameOfAnother reports whether the folded word w is a form of the cached first name of somebody not called first.
func nameOfAnother(w, first string) bool {
	i18nMu.Lock()
	defer i18nMu.Unlock()
	for _, p := range nameFormList(i18nLoadLocked("ru")) {
		f, _, _ := strings.Cut(nameFold(p[1]), " ")
		if o, _, _ := strings.Cut(p[0], " "); o != first && (f == w || slices.Contains(nameCases(f), w)) {
			return true
		}
	}
	return false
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
