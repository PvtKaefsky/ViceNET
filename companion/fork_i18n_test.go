package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func withLanguage(t *testing.T, code string, cache map[string]string) {
	t.Helper()
	base := C()
	i18nMu.Lock()
	oldDict, oldLoaded := i18nDict[code], i18nLoaded[code]
	i18nDict[code], i18nLoaded[code] = cache, cache != nil
	i18nMu.Unlock()
	updateConfig(func(c *Config) { c.Language = code })
	t.Cleanup(func() {
		updateConfig(func(c *Config) { *c = base })
		i18nMu.Lock()
		i18nDict[code], i18nLoaded[code] = oldDict, oldLoaded
		for k := range i18nQueue {
			delete(i18nQueue, k)
		}
		i18nMu.Unlock()
	})
}

func queued() []string {
	i18nMu.Lock()
	defer i18nMu.Unlock()
	var out []string
	for k := range i18nQueue {
		out = append(out, k)
	}
	return out
}

func Test_TEXT_7_TranslatableNeedsLatin(t *testing.T) {
	if translatable("Мария прислала сообщение") {
		t.Error("Cyrillic-only text counted as translatable")
	}
	if !translatable("Mike sent a message") {
		t.Error("English text not translatable")
	}
}

func Test_I18N_1_DictionaryServedWithoutProvider(t *testing.T) {
	withLanguage(t, "en", nil)
	i18nMu.Lock()
	oldRu, oldLoaded := i18nDict["ru"], i18nLoaded["ru"]
	i18nDict["ru"], i18nLoaded["ru"] = map[string]string{}, true
	i18nMu.Unlock()
	t.Cleanup(func() { i18nMu.Lock(); i18nDict["ru"], i18nLoaded["ru"] = oldRu, oldLoaded; i18nMu.Unlock() })
	updateConfig(func(c *Config) { c.Roles = map[string]Role{}; c.Providers = nil })
	mux := http.NewServeMux()
	registerI18n(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/language", strings.NewReader(`{"code":"ru"}`)))
	if rec.Code != 200 {
		t.Fatalf("POST /api/language: %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/i18n", nil))
	var got struct {
		Lang string            `json:"lang"`
		Dict map[string]string `json:"dict"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Lang != "ru" || got.Dict["Subtitles"] != "Субтитры" {
		t.Errorf("GET /api/i18n: lang %q, Subtitles %q", got.Lang, got.Dict["Subtitles"])
	}
}

func Test_I18N_2_DictionaryWinsOverCache(t *testing.T) {
	withLanguage(t, "ru", map[string]string{"Subtitles": "ИИ-субтитры", "Zebra crossing ahead": "Впереди переход"})
	if got := tr("Subtitles"); got != "Субтитры" {
		t.Errorf("dictionary key: %q", got)
	}
	if got := tr("Zebra crossing ahead"); got != "Впереди переход" {
		t.Errorf("cache key: %q", got)
	}
	if got := tr("Radio: station 7"); got != "Радио: станция 7" {
		t.Errorf("numbered key: %q", got)
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %v", q)
	}
	i18nMu.Lock()
	i18nSaveLocked("ru")
	i18nMu.Unlock()
	b, err := os.ReadFile(i18nFile("ru"))
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]string
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || saved["Subtitles"] != "ИИ-субтитры" || saved["Zebra crossing ahead"] != "Впереди переход" {
		t.Errorf("saved cache: %v", saved)
	}
}

func Test_I18N_3_DictionaryFileValid(t *testing.T) {
	b, err := os.ReadFile("fork_i18n_ru.json")
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]string
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	if len(d) == 0 {
		t.Fatal("empty dictionary")
	}
	for k, v := range d {
		switch {
		case strings.TrimSpace(v) == "":
			t.Errorf("%q: empty value", k)
		case strings.Count(k, "#") != strings.Count(v, "#"):
			t.Errorf("%q: # count differs in %q", k, v)
		case strings.Count(k, hudKeyMark) != strings.Count(v, hudKeyMark):
			t.Errorf("%q: %s count differs in %q", k, hudKeyMark, v)
		case strings.Contains(k, "ViceNet") && !strings.Contains(v, "ViceNet"):
			t.Errorf("%q: ViceNet missing in %q", k, v)
		}
	}
}

func hudFixedKeys() map[string]bool {
	keys := map[string]bool{}
	notText := map[string]bool{"°C": true, "°F": true}
	for _, k := range append(append([]int{}, bindKeys...), npcTalkKeys...) {
		notText[keyName(k)] = true
	}
	add := func(s string) {
		w := strings.TrimSpace(s)
		if len(w) > 4 && strings.HasPrefix(w, "< ") && strings.HasSuffix(w, " >") {
			w = w[2 : len(w)-2]
		}
		if translatable(w) && !notText[w] {
			tm, _ := hudKeyTemplate(w)
			keys[i18nNum.ReplaceAllString(tm, "#")] = true
		}
	}
	texts := func(out string) []string {
		var ts []string
		for _, l := range strings.Split(out, "\n") {
			if p := strings.Split(l, "\t"); len(p) >= 7 && p[0] == "T" && !strings.HasSuffix(p[6], "…") {
				ts = append(ts, strings.Join(p[6:], "\t"))
			}
		}
		return ts
	}
	closeMenu()
	background := map[string]bool{}
	for _, s := range texts(render()) {
		background[s] = true
	}
	var names []string
	if w := currentWorld(); w != nil {
		for _, p := range w.Peds {
			names = append(names, npcName(p.ID))
		}
	}
	frameTexts := func(out string) {
	next:
		for _, s := range texts(out) {
			for _, n := range names {
				if s == n || strings.HasPrefix(s, n+" (") {
					continue next
				}
			}
			if !background[s] {
				add(s)
			}
		}
	}
	add("My Group")
	open := func(st []page, target string, pick, opts bool) {
		uiMu.Lock()
		menuOpen, stack, typeTarget, pickOn, optsOn, npcRows = true, st, target, pick, opts, nil
		uiMu.Unlock()
		frameTexts(render())
	}
	open([]page{pgType}, "", false, false)
	open([]page{pgType}, groupTarget, false, false)
	open([]page{pgType}, "", true, false)
	open([]page{pgType}, groupTarget, false, true)
	open([]page{pgType, pgSettings}, "", false, false)
	open([]page{pgType, pgNPCs}, "", false, false)
	closeMenu()
	for _, sr := range settingRows {
		add(sr.label)
		if strings.HasPrefix(sr.label, "Key: ") || sr.label == "Temperature" {
			continue
		}
		c := C()
		seen := map[string]bool{}
		for v := sr.get(&c); !seen[v]; v = sr.get(&c) {
			seen[v] = true
			add(v)
			sr.step(&c, 1)
		}
	}
	for _, a := range menuActions {
		add(a)
	}
	for _, l := range helpLines(C()) {
		add(l.s)
	}
	stts := []string{"none"}
	for _, p := range C().Providers {
		stts = append(stts, p.ID)
	}
	for _, tts := range []string{"windows", "piper", "openai", "elevenlabs", "inworld", "gemini", "pockettts", "off"} {
		for _, stt := range stts {
			for _, gm := range []bool{true, false} {
				for _, vm := range []string{"persistent", "talked", "all", "none"} {
					c := C()
					c.TTSEngine, c.STTProvider, c.GameMaster, c.VanillaMute = tts, stt, gm, vm
					for _, l := range mainInfo(c) {
						if !strings.HasPrefix(l.s, "AI: ") || strings.HasPrefix(l.s, "AI: no ") {
							add(l.s)
						}
					}
				}
			}
		}
	}
	for _, r := range gsRows {
		add(r.Tab)
		add(r.Label)
		add(r.Desc)
		for _, o := range r.OptLabels {
			add(o)
		}
	}
	return keys
}

var hudNotUI = map[string]string{
	"phone": "a command name", "status": "a command name", "/name ": "a typed command", "/rename ": "a typed command",
	"typed": "a source tag", "info": "an icon name", "man": "joined with an NPC's name",
	"woman": "joined with an NPC's name", "fighting": "joined with an NPC's name", "fleeing": "joined with an NPC's name",
	"in a vehicle": "joined with an NPC's name", "armed": "joined with an NPC's name", "nearby": "joined with an NPC's name",
	"remove ": "joined with a contact's name", " from contacts": "joined with a contact's name",
	"delete the group \"": "joined with a group's name", "Press Delete again to ": "joined with a contact's name",
	" (whispering)": "joined with NPC speech", " (to themselves)": "joined with NPC speech", " (on the phone)": "joined with NPC speech",
	" (%.0f m)": "joined with an NPC's name", " (far)": "joined with an NPC's name", "default": "a role id",
	"decisions": "a role id", "off": "a config value", "on": "a config value", "windows": "a config value",
	"piper": "a config value", "openai": "a config value", "elevenlabs": "a config value", "inworld": "a config value",
	"gemini": "a config value", "persistent": "a config value", "talked": "a config value", "all": "a config value",
	"none": "a config value", "Ctrl": "a key name", "Shift": "a key name", "Alt": "a key name", "Caps Lock": "a key name",
	"Home": "a key name", "Insert": "a key name", "Delete": "a key name", "Page Up": "a key name", "Page Down": "a key name",
	"key 0x%02X": "a key name", "F%d": "a key name", "ViceNet": "a name", "ViceNet ": "a name",
	"AI: ": "joined with provider and model names", " · decisions ": "joined with provider and model names",
	"ViceNet Messages: %s - %d unread.": "a game notice, through tr", "ViceNet Messages: ": "a game notice, through tr",
	" for texts with your contacts.": "a game notice, through tr",
	"The settings page in the game needs VISE's UI kit (VISE 0.4 or later). Everything is on the dashboard too.": "a game notice, through tr",
}

func Test_I18N_4_HUDAndSettingsCovered(t *testing.T) {
	withLanguage(t, "en", nil)
	updateConfig(func(c *Config) { c.NativeMenu = false; c.GamePhone = false })
	keys := hudFixedKeys()
	var all strings.Builder
	for k := range keys {
		if _, ok := forkRu[k]; !ok {
			t.Errorf("no dictionary entry for %q", k)
		}
		all.WriteString(k + "\n")
	}
	shown := all.String()
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "ui.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	skip := map[ast.Node]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		mark := func(x ast.Node) { ast.Inspect(x, func(m ast.Node) bool { skip[m] = true; return true }) }
		switch x := n.(type) {
		case *ast.ImportSpec:
			mark(x)
		case *ast.CallExpr:
			if id, ok := x.Fun.(*ast.Ident); ok && (id.Name == "logf" || id.Name == "sendCmd") {
				mark(x)
			}
			if s, ok := x.Fun.(*ast.SelectorExpr); ok && (s.Sel.Name == "MustCompile" || s.Sel.Name == "Fprintf") {
				mark(x)
			}
		case *ast.CaseClause:
			for _, e := range x.List {
				mark(e)
			}
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				mark(x)
			}
		case *ast.KeyValueExpr:
			mark(x.Key)
		}
		return true
	})
	ast.Inspect(f, func(n ast.Node) bool {
		b, ok := n.(*ast.BasicLit)
		if !ok || b.Kind != token.STRING || skip[n] {
			return true
		}
		s, _ := strconv.Unquote(b.Value)
		if !translatable(s) || len(i18nLetters.FindAllString(s, -1)) < 2 {
			return true
		}
		if _, ok := hudNotUI[s]; ok {
			return true
		}
		for _, frag := range strings.Split(i18nNum.ReplaceAllString(strings.NewReplacer("%d", "0", "%.0f", "0").Replace(s), "#"), "%s") {
			if frag = strings.TrimSpace(frag); frag != "" && !strings.Contains(shown, frag) {
				t.Errorf("ui.go:%d: %q is in no checked HUD string", fs.Position(b.Pos()).Line, s)
			}
		}
		return true
	})
}

func Test_I18N_5_SpeechAndNamesUntranslated(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	who, line := "Mike Lowry", "Nice car, is it yours?"
	if _, ok := forkRu[who]; ok {
		t.Fatal("test name is a dictionary key")
	}
	showSubtitle(who, line, 0)
	t.Cleanup(func() { uiMu.Lock(); subs = nil; uiMu.Unlock() })
	out := render()
	if !strings.Contains(out, who+":") || !strings.Contains(out, line) {
		t.Errorf("subtitle changed: %s", out)
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %v", q)
	}
	if forkRu["Yes"] == "" {
		t.Fatal("Yes is not a dictionary key")
	}
	for _, who := range []string{"", who} {
		uiMu.Lock()
		subs = nil
		uiMu.Unlock()
		showSubtitle(who, "Yes", 0)
		if out := render(); !strings.Contains(out, "\tYes\n") || strings.Contains(out, "\t"+forkRu["Yes"]+"\n") {
			t.Errorf("a one-word line that is a dictionary key changed (speaker %q): %s", who, out)
		}
	}
	for _, k := range []string{"Accept", "Fight"} {
		if forkRu[k] == "" {
			t.Fatalf("%s is not a dictionary key", k)
		}
	}
	hudRaw([]string{"Accept"})
	phoneText("typing...")
	wrap("Fight", 30)
	wrap("Meeting at the docks", 30)
	if got := hudText("Accept"); got != "Accept" {
		t.Errorf("a phone message that is a dictionary key changed: %q", got)
	}
	if got, want := hudText("typing..."), forkRu["typing..."]; got != want {
		t.Errorf("a fixed phone string passed through phoneText stays English: %q, want %q", got, want)
	}
	if got := hudText("Fight"); got != "Fight" {
		t.Errorf("a wrapped line lost its mark after the next wrap: %q", got)
	}
}

func Test_I18N_5_ContactPreviewUntranslated(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	if forkRu["Yes"] == "" || forkRu["typing..."] == "" {
		t.Fatal("Yes or typing... is not a dictionary key")
	}
	uiMu.Lock()
	oldStack, oldRows := stack, phoneRows
	stack, phoneRows = []page{pgPhone}, []Contact{{Key: "a", Name: "Mike Lowry", Last: "Yes"}, {Key: "b", Name: "Ana Diaz", Typing: true}}
	uiMu.Unlock()
	clearMarks := func() { hudRawMu.Lock(); hudRawSet = nil; hudRawMu.Unlock() }
	t.Cleanup(func() { uiMu.Lock(); stack, phoneRows = oldStack, oldRows; uiMu.Unlock(); clearMarks() })
	clearMarks()
	var f frame
	uiMu.Lock()
	drawPhone(&f, time.Now())
	uiMu.Unlock()
	out := f.b.String()
	if !strings.Contains(out, "\tYes\n") || strings.Contains(out, "\t"+forkRu["Yes"]+"\n") {
		t.Errorf("a contact's last message that is a dictionary key changed: %s", out)
	}
	if !strings.Contains(out, "\t"+forkRu["typing..."]+"\n") {
		t.Errorf("the typing row is not in Russian: %s", out)
	}
}

func Test_I18N_6_OtherLanguageUsesCache(t *testing.T) {
	withLanguage(t, "de", map[string]string{"Subtitles": "Untertitel"})
	if got := tr("Subtitles"); got != "Untertitel" {
		t.Errorf("de: %q", got)
	}
	if got := hudText("Subtitles"); got != "Subtitles" {
		t.Errorf("de HUD: %q", got)
	}
}

func Test_I18N_HUDShowsRussian(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	updateConfig(func(c *Config) { c.KeyPTT = 0x4E })
	if got := hudText("Hold N: talk with your microphone, release to send."); got != "Держите N: говорите в микрофон, отпустите, чтобы отправить." {
		t.Errorf("key template: %q", got)
	}
	if got := hudText("< ~30 s >"); got != "< ~30 с >" {
		t.Errorf("value: %q", got)
	}
	if got := gsLocal(gsRows[0]); got.Label != "ИИ вкл." || gsRows[0].Label != "AI On" {
		t.Errorf("settings row: %q, source %q", got.Label, gsRows[0].Label)
	}
	updateConfig(func(c *Config) { c.NativeMenu = false })
	uiMu.Lock()
	menuOpen, stack = true, []page{pgType, pgSettings}
	uiMu.Unlock()
	defer closeMenu()
	if out := render(); !strings.Contains(out, "\tСубтитры\n") || strings.Contains(out, "\tSubtitles\n") {
		t.Error("the HUD settings menu does not show Субтитры")
	}
}

func Test_VOICE_1_LanguageKeepsVoices(t *testing.T) {
	withLanguage(t, "en", nil)
	updateConfig(func(c *Config) {
		c.TTSEngine, c.ElevenLabsModel, c.STTProvider, c.WhisperModel = "elevenlabs", "eleven_flash_v2", "whisper_local", "ggml-base.en.bin"
	})
	if !setLanguage("ru") {
		t.Fatal("setLanguage")
	}
	c := C()
	if c.TTSEngine != "elevenlabs" || c.ElevenLabsModel != "eleven_flash_v2" || c.STTProvider != "whisper_local" {
		t.Errorf("voices changed: %q %q %q", c.TTSEngine, c.ElevenLabsModel, c.STTProvider)
	}
	notes := ruVoiceNotes(c)
	if len(notes) != 2 || notes[0][1] != "eleven_flash_v2" || notes[1][1] != "ggml-base.en.bin" {
		t.Errorf("notes: %v", notes)
	}
	for _, n := range notes {
		if _, ok := forkRu[n[0]]; !ok {
			t.Errorf("note %q has no dictionary entry", n[0])
		}
	}
	c.ElevenLabsModel, c.WhisperModel = "eleven_flash_v2_5", "ggml-small.bin"
	if n := ruVoiceNotes(c); len(n) != 0 {
		t.Errorf("multilingual models noted: %v", n)
	}
}

func Test_TEXT_8_PromptLabelKeepsCyrillic(t *testing.T) {
	long := strings.Repeat("Мариана", 6)
	names := []string{"Михаил", "Mateo", "José", long}
	var peds []Ped
	for i := range names {
		peds = append(peds, Ped{ID: fmt.Sprintf("%032x", 0x9100+i), Human: true, HP: 200, X: float64(2 + i)})
	}
	s := snap(peds...)
	setWorld(s)
	observeNPCs(s)
	for i, p := range peds {
		n := getNPC(p.ID)
		if n == nil {
			t.Fatalf("no NPC for %s", names[i])
		}
		npcMu.Lock()
		n.Name = names[i]
		npcMu.Unlock()
	}
	cut := []byte("TALK - " + strings.ToUpper(long))[:60]
	for !utf8.Valid(cut) {
		cut = cut[:len(cut)-1]
	}
	want := []string{"TALK - МИХАИЛ", "TALK - MATEO", "TALK - JOSE", string(cut)}
	for i, p := range peds {
		if got := promptLabel(p.ID); got != want[i] {
			t.Errorf("%s: %q, want %q", names[i], got, want[i])
		}
	}
}
