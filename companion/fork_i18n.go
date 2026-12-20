package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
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

// i18nGet returns the translation of key k into code: the reviewed dictionary's value for Russian, otherwise the cache d's.
func i18nGet(code string, d map[string]string, k string) (string, bool) {
	if code == "ru" {
		if v, ok := forkRu[k]; ok {
			return v, true
		}
	}
	v, ok := d[k]
	return v, ok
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
// each after its first ": ", as text hudText leaves as it is. The marks are dropped once more than 512 are kept.
func hudRaw(lines []string) []string {
	hudRawMu.Lock()
	defer hudRawMu.Unlock()
	if hudRawSet == nil || len(hudRawSet) > 512 {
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
	tmpl, keys := hudKeyTemplate(whole)
	nums := i18nNum.FindAllString(tmpl, -1)
	v, ok := forkRu[i18nNum.ReplaceAllString(tmpl, "#")]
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
		if (i == 0 || !isWordByte(s[i-1])) && (end == len(s) || !isWordByte(s[end])) {
			return i
		}
		from = i + 1
	}
	return -1
}

func isWordByte(b byte) bool {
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
	case "piper":
		out = append(out, [2]string{"ViceNet's Piper voices speak English only.", ""})
	case "pockettts":
		out = append(out, [2]string{"Pocket-TTS does not speak Russian.", ""})
	case "openai":
		if c.TTSProvider == "kokoro" || c.TTSModel == "kokoro" {
			out = append(out, [2]string{"Kokoro does not speak Russian.", ""})
		}
	}
	if c.STTProvider == "whisper_local" && strings.HasSuffix(c.WhisperModel, ".en.bin") {
		out = append(out, [2]string{"This local Whisper model hears English only:", c.WhisperModel})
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

// talkLabel returns the game's TALK prompt for name: Cyrillic letters kept, other text through asciiOnly, upper case,
// cut on a letter to 60 bytes.
func talkLabel(name string) string {
	var b strings.Builder
	for _, r := range name {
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
