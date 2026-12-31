package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

//go:embed fork_i18n_ru.json
var forkRuJSON []byte

var forkRu = func() map[string]string {
	d := map[string]string{}
	if err := json.Unmarshal(forkRuJSON, &d); err != nil {
		panic("fork_i18n_ru.json: " + err.Error())
	}
	return d
}()

// i18nGet returns the translation of key k into code. For Russian it is a notice questTextNotice marked, then the reviewed
// dictionary's value, then what questTextPublic keeps, then a reviewed template's, then the cache d's, the last two with
// the name forms d holds in place of the names. Otherwise it is the cache d's. In Russian, a text questTextPublic keeps as
// empty gets no template.
func i18nGet(code string, d map[string]string, k string) (string, bool) {
	if code == "ru" {
		if v, ok := questTextFind(k, true); ok {
			return v, true
		}
		if v, ok := forkRu[k]; ok {
			return v, true
		}
		step, found := questTextFind(k, false)
		if step != "" {
			return step, true
		}
		if v, ok := tmplLookup(k); ok && !found {
			return nameFormsIn(d, v), true
		}
		if v, ok := d[k]; ok {
			return nameFormsIn(d, v), true
		}
	}
	v, ok := d[k]
	return v, ok
}

type i18nTmpl struct {
	key  string
	re   *regexp.Regexp
	nums []string
	lit  int
	sep  bool
}

var (
	tmplPH    = regexp.MustCompile(`\{\d+\}`)
	tmplMu    sync.Mutex
	tmplList  = buildTmpls(forkRu)
	tmplCache = map[string]string{}
	tmplMiss  = map[string]bool{}
)

// buildTmpls compiles the entries of d whose keys hold {1}, {2}...: each placeholder takes the fewest characters that
// let the rest match. A template whose literals hold no letter is a separator. The list is ordered by literal
// characters, most first.
func buildTmpls(d map[string]string) []i18nTmpl {
	var out []i18nTmpl
	for k := range d {
		locs := tmplPH.FindAllStringIndex(k, -1)
		if locs == nil {
			continue
		}
		var re strings.Builder
		t := i18nTmpl{key: k}
		at := 0
		re.WriteString("(?s)^")
		for _, l := range locs {
			re.WriteString(regexp.QuoteMeta(k[at:l[0]]))
			re.WriteString("(.+?)")
			t.nums = append(t.nums, k[l[0]:l[1]])
			t.lit += l[0] - at
			at = l[1]
		}
		re.WriteString(regexp.QuoteMeta(k[at:]) + "$")
		t.lit += len(k) - at
		t.sep = !strings.ContainsFunc(tmplPH.ReplaceAllString(k, ""), unicode.IsLetter)
		t.re = regexp.MustCompile(re.String())
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].lit != out[j].lit {
			return out[i].lit > out[j].lit
		}
		return out[i].key < out[j].key
	})
	return out
}

// tmplLookup translates s through the reviewed template that matches it with the most literal characters. Each
// captured part is looked up again, and a part with no entry, such as a name, stays as it is. A separator template
// counts only where a captured part translates. Results are cached.
func tmplLookup(s string) (string, bool) {
	tmplMu.Lock()
	defer tmplMu.Unlock()
	return tmplLookupLocked(s, 0)
}

func tmplLookupLocked(s string, depth int) (string, bool) {
	if v, ok := tmplCache[s]; ok {
		return v, true
	}
	if tmplMiss[s] || depth > 4 {
		return "", false
	}
	for _, t := range tmplList {
		m := t.re.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		hit := false
		pairs := make([]string, 0, 2*len(t.nums))
		for i, ph := range t.nums {
			part := m[i+1]
			if p, ok := forkRu[part]; ok {
				part, hit = p, true
			} else if p, ok := tmplLookupLocked(part, depth+1); ok {
				part, hit = p, true
			}
			pairs = append(pairs, ph, part)
		}
		if t.sep && !hit {
			continue
		}
		v := strings.NewReplacer(pairs...).Replace(forkRu[t.key])
		if len(tmplCache) > 4096 {
			tmplCache = map[string]string{}
		}
		tmplCache[s] = v
		return v, true
	}
	if len(tmplMiss) > 4096 {
		tmplMiss = map[string]bool{}
	}
	tmplMiss[s] = true
	return "", false
}

// i18nOverlay writes the reviewed dictionary over d, the copy of the cache that GET /api/i18n sends.
func i18nOverlay(code string, d map[string]string) {
	if code == "ru" {
		for k, v := range forkRu {
			d[k] = v
		}
	}
}

const hudKeyMark = "%k"

var (
	hudRawMu  sync.Mutex
	hudRawSet map[string]bool
)

// hudRaw returns lines, the lines of a speech, message or notice about to be drawn, and marks them, and the part of
// each after its first ": ", as text hudText leaves as it is, until the next HUD frame starts.
func hudRaw(lines []string) []string {
	hudRawMu.Lock()
	defer hudRawMu.Unlock()
	if hudRawSet == nil {
		hudRawSet = map[string]bool{}
	}
	for _, l := range lines {
		hudRawSet[strings.TrimSpace(l)] = true
		if _, after, ok := strings.Cut(l, ": "); ok {
			hudRawSet[strings.TrimSpace(after)] = true
		}
	}
	return lines
}

// hudRawFrame starts a HUD frame: the speech marks of the last frame are cleared.
func hudRawFrame() {
	hudRawMu.Lock()
	hudRawSet = nil
	hudRawMu.Unlock()
}

// hudText returns s in Russian where the language is ru and the reviewed dictionary has it, and s otherwise.
// It never queues text for the AI translator. Numbers match # and the names of bound keys match %k.
func hudText(s string) string {
	if curLang().Code != "ru" {
		return s
	}
	whole := strings.TrimSpace(s)
	if !translatable(whole) {
		return s
	}
	hudRawMu.Lock()
	raw := hudRawSet[whole]
	hudRawMu.Unlock()
	if raw {
		return s
	}
	if len(whole) > 4 && strings.HasPrefix(whole, "< ") && strings.HasSuffix(whole, " >") {
		return strings.Replace(s, whole, "< "+hudText(whole[2:len(whole)-2])+" >", 1)
	}
	if label, why, ok := strings.Cut(whole, "  (can't: "); ok && forkRu[whole] == "" {
		end := ")"
		if head, cut := strings.CutSuffix(why, "…"); cut {
			why, _, ok = strings.Cut(head, " (")
			end = "…)"
		} else {
			why, ok = strings.CutSuffix(why, ")")
		}
		if ok {
			return strings.Replace(s, whole, hudText(label)+"  (нельзя: "+hudText(why)+end, 1)
		}
	}
	tmpl, keys := hudKeyTemplate(whole)
	nums := i18nNum.FindAllString(tmpl, -1)
	key := i18nNum.ReplaceAllString(tmpl, "#")
	v, ok := forkRu[key]
	if !ok {
		v, ok = tmplLookup(key)
	}
	if !ok {
		return s
	}
	for _, n := range nums {
		v = strings.Replace(v, "#", n, 1)
	}
	for _, k := range keys {
		v = strings.Replace(v, hudKeyMark, k, 1)
	}
	return strings.Replace(s, whole, v, 1)
}

// hudKeyTemplate replaces each whole-word name of a bound key in s with %k, and returns the names in order.
func hudKeyTemplate(s string) (string, []string) {
	c := C()
	var names []string
	for _, b := range []int{c.KeyMenu, c.KeyTalk, c.KeyPTT, c.KeyPhone, c.KeyContinue, c.KeyGameMenu} {
		if b != 0 {
			names = append(names, keyName(b))
		}
	}
	var keys []string
	for {
		at, name := -1, ""
		for _, n := range names {
			if i := wordIndex(s, n); i >= 0 && (at < 0 || i < at || (i == at && len(n) > len(name))) {
				at, name = i, n
			}
		}
		if at < 0 {
			return s, keys
		}
		keys = append(keys, name)
		s = s[:at] + hudKeyMark + s[at+len(name):]
	}
}

// wordIndex returns where w first stands in s as a whole word, or -1.
func wordIndex(s, w string) int {
	for from := 0; from+len(w) <= len(s); {
		i := strings.Index(s[from:], w)
		if i < 0 {
			return -1
		}
		i += from
		end := i + len(w)
		if (i == 0 || !hudWordByte(s[i-1])) && (end == len(s) || !hudWordByte(s[end])) {
			return i
		}
		from = i + 1
	}
	return -1
}

func hudWordByte(b byte) bool {
	return b == '_' || b == '%' || b >= 0x80 || (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

// gsLocal returns a copy of an in-game settings row with its tab, label, description and option labels in the language.
func gsLocal(r gsRow) gsRow {
	r.Tab, r.Label, r.Desc = hudText(r.Tab), hudText(r.Label), hudText(r.Desc)
	labels := make([]string, len(r.OptLabels))
	for i, l := range r.OptLabels {
		labels[i] = hudText(l)
	}
	r.OptLabels = labels
	return r
}

// ruVoiceNotes lists the voice engine, voice model or speech recognition set in c that cannot speak or hear Russian.
// Each note is its fixed text and the id it names, if any.
func ruVoiceNotes(c Config) [][2]string {
	var out [][2]string
	switch c.TTSEngine {
	case "elevenlabs":
		switch c.ElevenLabsModel {
		case "eleven_flash_v2", "eleven_turbo_v2", "eleven_monolingual_v1":
			out = append(out, [2]string{"This ElevenLabs model speaks English only:", c.ElevenLabsModel})
		}
	case "windows":
		if len(winPool(true)) == 0 {
			out = append(out, [2]string{noRuWindowsVoice, ""})
		}
	case "piper":
		out = append(out, [2]string{"ViceNet's Piper voices speak English only.", ""})
	case "pockettts":
		out = append(out, [2]string{"Pocket-TTS does not speak Russian.", ""})
	case "openai":
		if c.TTSProvider == "kokoro" || c.TTSModel == "kokoro" {
			out = append(out, [2]string{"Kokoro does not speak Russian.", ""})
		}
	}
	if c.STTProvider == "whisper_local" && strings.HasSuffix(whisperModelPath(), ".en.bin") {
		out = append(out, [2]string{"This local Whisper model hears English only:", filepath.Base(whisperModelPath())})
	}
	return out
}

func registerForkRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/fork/state", func(w http.ResponseWriter, r *http.Request) {
		reported, on := padState()
		notes := [][2]string{}
		if curLang().Code == "ru" {
			notes = append(notes, ruVoiceNotes(C())...)
		}
		writeJSON(w, map[string]any{"pad_reported": reported, "pad": on, "voice_notes": notes})
	})
}

const pauseLabelMax = 255

// sendPauseLabel sends the pause-menu row's label and VISE ui_kit's five words in the language, with the game settings.
func sendPauseLabel() {
	label := hudText("ViceNet Settings")
	if len(label) > pauseLabelMax {
		n := pauseLabelMax
		for !utf8.RuneStart(label[n]) {
			n--
		}
		label = label[:n]
	}
	sendCmd("PAUSELABEL", label)
	words := []string{"Select", "Exit", "Back", "On", "Off"}
	for i, w := range words {
		words[i] = hudText(w)
	}
	sendCmd("KITWORDS", strings.Join(words, "\x1F"))
}

// hudAll returns each of l through hudText, in a new slice.
func hudAll(l []string) []string {
	out := make([]string, len(l))
	for i, s := range l {
		out[i] = hudText(s)
	}
	return out
}

// talkLabel returns the game's TALK prompt for name's display name: Cyrillic letters kept, other text through asciiOnly, upper case,
// cut on a letter to 60 bytes.
func talkLabel(name string) string {
	var b strings.Builder
	for _, r := range displayName(name) {
		if unicode.Is(unicode.Cyrillic, r) {
			b.WriteRune(r)
		} else {
			b.WriteString(asciiOnly(string(r)))
		}
	}
	l := "TALK - " + strings.ToUpper(b.String())
	for len(l) > 60 {
		_, n := utf8.DecodeLastRuneInString(l)
		l = l[:len(l)-n]
	}
	return l
}
