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
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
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
	for _, day := range dayNames {
		for _, half := range []string{"AM", "PM"} {
			add(fmt.Sprintf("%s 9:05 %s  -  ViceNet %s", day, half, version))
		}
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
	"\x03%08X%s:\x04": "the wire format of a subtitle's name run",
	"Your texts with ViceNet contacts are in the ViceNet app on this phone.": "a game notice, through tr",
	"ViceNet app: %d unread message(s) from your contacts.":                  "a game notice, through tr",
	"AM": "a part of the text box's game day and time", "PM": "a part of the text box's game day and time",
	"%s %d:%02d %s  -  ViceNet %s": "the text box's game day and time, checked for every day in hudFixedKeys",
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
		if out := render(); !strings.Contains(out, "Yes\n") || strings.Contains(out, forkRu["Yes"]+"\n") {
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
	whisperEmptyFolder(t)
	whisperPut(t, 1, "models", "ggml-base.en.bin")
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
	updateConfig(func(c *Config) { c.ElevenLabsModel, c.WhisperModel = "eleven_flash_v2_5", "ggml-small.bin" })
	c = C()
	if n := ruVoiceNotes(c); len(n) != 0 {
		t.Errorf("multilingual models noted: %v", n)
	}
}

func Test_I18N_4_FormsAndPhoneRowsCovered(t *testing.T) {
	var keys strings.Builder
	for k := range forkRu {
		keys.WriteString(k + "\n")
	}
	all := keys.String()
	verb := regexp.MustCompile(`%[-+ #0-9.]*[sdvqf]`)
	shownField := map[string]bool{"Title": true, "Label": true, "Help": true, "Options": true}
	shownCall := map[string]bool{"text": true, "textB": true, "uiNote": true, "uiToast": true, "notify": true, "setStatus": true,
		"noticeAction": true, "uiTip": true, "gameUI": true, "gameUIx": true, "uiChoice": true, "uiAsk": true}
	for _, file := range []string{"form.go", "ask.go", "employees.go", "staffmoney.go", "phonegroupsui.go"} {
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		shown, skip := map[ast.Node]bool{}, map[ast.Node]bool{}
		mark := func(set map[ast.Node]bool, x ast.Node) {
			ast.Inspect(x, func(m ast.Node) bool { set[m] = true; return true })
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.KeyValueExpr:
				if id, ok := x.Key.(*ast.Ident); ok && shownField[id.Name] {
					mark(shown, x.Value)
				}
			case *ast.CallExpr:
				name := ""
				switch fn := x.Fun.(type) {
				case *ast.Ident:
					name = fn.Name
				case *ast.SelectorExpr:
					name = fn.Sel.Name
				}
				if shownCall[name] {
					for _, a := range x.Args {
						mark(shown, a)
					}
				}
			case *ast.BinaryExpr:
				if x.Op == token.EQL || x.Op == token.NEQ {
					mark(skip, x)
				}
			case *ast.CaseClause:
				for _, e := range x.List {
					mark(skip, e)
				}
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			b, ok := n.(*ast.BasicLit)
			if !ok || b.Kind != token.STRING || !shown[n] || skip[n] {
				return true
			}
			s, _ := strconv.Unquote(b.Value)
			if !translatable(s) || len(i18nLetters.FindAllString(s, -1)) < 2 {
				return true
			}
			for _, frag := range verb.Split(i18nNum.ReplaceAllString(s, "#"), -1) {
				if frag = strings.Trim(frag, " \"'.,:;-()<>"); len(i18nLetters.FindAllString(frag, -1)) >= 2 && !strings.Contains(all, frag) {
					t.Errorf("%s:%d: %q has no dictionary entry holding %q", file, fs.Position(b.Pos()).Line, s, frag)
				}
			}
			return true
		})
	}
}

func resetTmplCache(t *testing.T) {
	t.Helper()
	reset := func() {
		tmplMu.Lock()
		tmplList, tmplCache, tmplMiss = buildTmpls(forkRu), map[string]string{}, map[string]bool{}
		tmplMu.Unlock()
	}
	reset()
	t.Cleanup(reset)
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

func Test_I18N_7_HUDRowWithName(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	resetTmplCache(t)
	k := "To: {1}  -  # in earshot  -  Enter: say it  -  Left/Right: pick who  -  Up: settings  -  Esc: close"
	if forkRu[k] == "" {
		t.Fatal("the To: template is not a dictionary key")
	}
	in := strings.NewReplacer("{1}", "Mike", "#", "3").Replace(k)
	want := strings.NewReplacer("{1}", "Mike", "#", "3").Replace(forkRu[k])
	if got := hudText(in); got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func Test_I18N_8_CapturedPartTranslated(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	resetTmplCache(t)
	if forkRu["{1} - {2}"] == "" || forkRu["man, fighting"] == "" {
		t.Fatal("the separator template or man, fighting is not a dictionary key")
	}
	if got, want := hudText("Mike - man, fighting"), "Mike - "+forkRu["man, fighting"]; got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if got := hudText("Mike - Anna"); got != "Mike - Anna" {
		t.Errorf("a separator line with no translated part changed: %q", got)
	}
	if v, ok := i18nGet("ru", map[string]string{}, "Mike - Anna"); ok {
		t.Errorf("the separator template claimed a line with no translated part: %q", v)
	}
}

func Test_I18N_9_NoticeWithNameNotQueued(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	resetTmplCache(t)
	v := forkRu["{1} is dead"]
	if v == "" {
		t.Fatal("{1} is dead is not a dictionary key")
	}
	for _, name := range []string{"Mike", "Anna"} {
		want := strings.Replace(v, "{1}", name, 1)
		if got, ok := i18nGet("ru", map[string]string{}, name+" is dead"); !ok || got != want {
			t.Errorf("i18nGet %s: %q %v, want %q", name, got, ok, want)
		}
		if got := tr(name + " is dead"); got != want {
			t.Errorf("tr %s: %q, want %q", name, got, want)
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %v", q)
	}
}

func Test_I18N_10_TemplateMatchCached(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	resetTmplCache(t)
	k := "Bigger cut for {1}"
	v := forkRu[k]
	if v == "" {
		t.Fatal("the template is not a dictionary key")
	}
	first := hudText("Bigger cut for Mike")
	if first == "Bigger cut for Mike" {
		t.Fatal("the template did not match")
	}
	delete(forkRu, k)
	t.Cleanup(func() { forkRu[k] = v })
	tmplMu.Lock()
	tmplList = buildTmpls(forkRu)
	tmplMu.Unlock()
	if got := hudText("Bigger cut for Mike"); got != first {
		t.Errorf("second match %q, first %q", got, first)
	}
}

func uiConnected(t *testing.T) {
	t.Helper()
	worldMu.Lock()
	prevConn, prevSnap := connected, lastSnapAt
	connected, lastSnapAt = true, time.Now()
	worldMu.Unlock()
	guiMu.Lock()
	prevBridge := guiBridge
	guiBridge = true
	guiMu.Unlock()
	t.Cleanup(func() {
		worldMu.Lock()
		connected, lastSnapAt = prevConn, prevSnap
		worldMu.Unlock()
		guiMu.Lock()
		guiBridge = prevBridge
		guiMu.Unlock()
	})
	for len(cmdCh) > 0 {
		<-cmdCh
	}
}

func Test_I18N_11_ChoiceAnswersTranslated(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	uiConnected(t)
	answers := []string{"Yes", "No", "Accept", "Decline", "Follow", "Wait Here"}
	for _, a := range answers {
		if forkRu[a] == "" {
			t.Fatalf("%s is not a dictionary key", a)
		}
	}
	picked := make(chan int, 1)
	gameUIx(UIChoice, "Job offer", "Want it?", 15, answers[:4], "", func(a int) { picked <- a }, true)
	f := sentCmd(t, "UI")
	if want := strings.Join([]string{forkRu["Yes"], forkRu["No"], forkRu["Accept"], forkRu["Decline"]}, "|"); f[5] != want {
		t.Errorf("choice answers %q, want %q", f[5], want)
	}
	onUIAnswer([]byte(`{"t":"ui_answer","req":"` + f[7] + `","a":1}`))
	select {
	case a := <-picked:
		if a != 1 {
			t.Errorf("first answer ran callback %d", a)
		}
	case <-time.After(2 * time.Second):
		t.Error("the first answer ran no callback")
	}
	showCtxGroup("Manage", []string{"Follow", "Wait Here"}, func(int) {})
	f = sentCmd(t, "UI")
	if f[2] != forkRu["Manage"] || f[5] != forkRu["Follow"]+"|"+forkRu["Wait Here"] {
		t.Errorf("group heading %q, choices %q", f[2], f[5])
	}
	showCtxGroup("Mike Lowry", []string{"Follow"}, func(int) {})
	if f = sentCmd(t, "UI"); f[2] != "Mike Lowry" {
		t.Errorf("a name heading changed: %q", f[2])
	}
	for _, q := range queued() {
		if q == "Mike Lowry" || slices.Contains(answers, q) {
			t.Errorf("queued for the AI translator: %q", q)
		}
	}
}

func Test_I18N_12_BlipLabelsTranslated(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	resetTmplCache(t)
	updateConfig(func(c *Config) { c.MeetupBlips = false })
	for len(cmdCh) > 0 {
		<-cmdCh
	}
	pinMu.Lock()
	oldPin := pinCur
	pinCur = &livePin{Key: "k", Name: "Mike", X: 1, Y: 2, Z: 3, Until: time.Now().Add(time.Hour)}
	pinMu.Unlock()
	nuiMu.Lock()
	oldSigs := blipSigs
	blipSigs = map[int]string{}
	nuiMu.Unlock()
	t.Cleanup(func() {
		pinMu.Lock()
		pinCur = oldPin
		pinMu.Unlock()
		nuiMu.Lock()
		blipSigs = oldSigs
		nuiMu.Unlock()
	})
	syncBlips(false)
	want := strings.Replace(forkRu["{1}'s location"], "{1}", "Mike", 1)
	if f := sentCmd(t, "BLIP"); len(f) < 4 || f[3] != want {
		t.Errorf("BLIP %q, want label %q", f, want)
	}
	place := "Leaf Links"
	if v, ok := forkRu[place]; ok {
		place = v
	}
	placeMeetBlip(&meetSpot{key: "test-meet", place: "Leaf Links", names: []string{"Mike"}, x: 1, y: 2, z: 3})
	t.Cleanup(func() { mbMu.Lock(); delete(mbShown, "test-meet"); mbMu.Unlock() })
	want = strings.NewReplacer("{1}", "Mike", "{2}", place).Replace(forkRu["Meet {1} - {2}"])
	if f := sentCmd(t, "UI"); f[1] != "blip" || f[2] != want {
		t.Errorf("UI blip %q, want label %q", f, want)
	}
}

func Test_I18N_13_SpeechMarkLastsOneFrame(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	if forkRu["Yes"] == "" {
		t.Fatal("Yes is not a dictionary key")
	}
	t.Cleanup(func() { uiMu.Lock(); subs = nil; uiMu.Unlock(); hudRawFrame() })
	showSubtitle("", "Yes", 0)
	if out := render(); !strings.Contains(out, "\tYes\n") {
		t.Errorf("the speech line Yes changed in its frame: %s", out)
	}
	uiMu.Lock()
	subs = nil
	uiMu.Unlock()
	render()
	if got := hudText("Yes"); got != forkRu["Yes"] {
		t.Errorf("the mark outlived its frame: %q", got)
	}
	var many []string
	for i := 0; i < 600; i++ {
		many = append(many, fmt.Sprintf("line %c%c", 'a'+i%26, 'a'+i/26))
	}
	hudRaw([]string{"Yes"})
	hudRaw(many)
	if got := hudText("Yes"); got != "Yes" {
		t.Errorf("a mark was dropped within its frame after %d more: %q", len(many), got)
	}
}

func Test_I18N_14_BuiltInsInDictionary(t *testing.T) {
	has := func(where, s string) {
		if k := i18nNum.ReplaceAllString(strings.TrimSpace(s), "#"); k != "" && forkRu[k] == "" {
			t.Errorf("%s: %q has no dictionary entry", where, k)
		}
	}
	for _, a := range registeredActions() {
		if a.Source != "file" {
			continue
		}
		has("action category", a.Category)
		has("action", a.Description)
	}
	for _, tr := range triggerList() {
		has("trigger", tr.Description)
	}
	for _, k := range defaultKnowledge() {
		has("knowledge title", k.Title)
		has("knowledge category", k.Category)
	}
	for _, p := range plugins {
		has("plugin name", p.Name)
		has("plugin", p.Description)
		if p.Actions != nil {
			for _, a := range p.Actions() {
				has("plugin action", a.Description)
			}
		}
	}
}

func Test_I18N_15_ExcludedRouteChromeServed(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	mux := http.NewServeMux()
	registerI18n(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/i18n", nil))
	var got struct {
		Dict map[string]string `json:"dict"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if v := got.Dict["Open segments"]; v == "" || !strings.ContainsFunc(v, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) {
		t.Errorf("Open segments: %q", v)
	}
}

func Test_I18N_17_SeparatorTwiceSplitsAtFirst(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	k := "man - fighting"
	if _, ok := forkRu[k]; ok {
		t.Fatal("the test entry is a dictionary key")
	}
	forkRu[k] = "мужчина - дерётся"
	t.Cleanup(func() { delete(forkRu, k) })
	resetTmplCache(t)
	if got, want := hudText("Mike - man - fighting"), "Mike - мужчина - дерётся"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestTemplatePlaceholdersKept(t *testing.T) {
	for k, v := range forkRu {
		ks, vs := tmplPH.FindAllString(k, -1), tmplPH.FindAllString(v, -1)
		if len(ks) == 0 && len(vs) == 0 {
			continue
		}
		sort.Strings(ks)
		sort.Strings(vs)
		if strings.Join(ks, "") != strings.Join(vs, "") {
			t.Errorf("%q -> %q: placeholders %v and %v", k, v, ks, vs)
		}
		for i := 1; i < len(ks); i++ {
			if ks[i] == ks[i-1] {
				t.Errorf("%q repeats %s", k, ks[i])
			}
		}
	}
}

func sentCmd(t *testing.T, cmd string) []string {
	t.Helper()
	for {
		select {
		case s := <-cmdCh:
			if f := strings.Split(s, "\t"); f[0] == cmd {
				return f
			}
		default:
			t.Fatalf("no %s command sent", cmd)
			return nil
		}
	}
}

func TestTemplatePartWithPlaceholderText(t *testing.T) {
	withLanguage(t, "ru", nil)
	resetTmplCache(t)
	want := strings.NewReplacer("{1}", "{2}", "{2}", "Mateo").Replace(forkRu["Meet {1} - {2}"])
	if got, ok := tmplLookup("Meet {2} - Mateo"); !ok || got != want {
		t.Fatalf("%q, %v, want %q", got, ok, want)
	}
}

func Test_I18N_18_KeysMatchTheirLookup(t *testing.T) {
	for k := range forkRu {
		if p := tmplPH.ReplaceAllString(k, ""); i18nNum.ReplaceAllString(p, "#") != p {
			t.Errorf("%q holds a number, so no lookup finds it", k)
		}
	}
	const hint = "D-pad pick · Cross send · Square new replies · L1/R1 scroll · Circle back"
	want := "Крестовина выбор · Крест отправить · Квадрат новые ответы · L1/R1 прокрутка · Круг назад"
	withLanguage(t, "ru", map[string]string{i18nNum.ReplaceAllString(hint, "#"): "D-pad выбор · L#/R# прокрутка"})
	resetTmplCache(t)
	if got := tr(hint); got != want {
		t.Errorf("tr: %q", got)
	}
	if got := hudText(hint); got != want {
		t.Errorf("hudText: %q", got)
	}
	if got := hudText("Group chat - pick 2+ contacts"); !strings.HasSuffix(got, " - выберите 2+ контакта") {
		t.Errorf("the new group's row: %q", got)
	}
}

func forgetNotices() {
	dupMu.Lock()
	dupSeen, recentNotes = map[string]time.Time{}, nil
	dupMu.Unlock()
}

func Test_I18N_30_MissingGunInRussian(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	uiConnected(t)
	companionMenuUnqueue()
	forgetNotices()
	gunToPlayer(currentWorld(), n, "Hawk & Little Morgan")
	f := g.wait(t, "the notice", func(f []string) bool { return f[0] == "UI" && len(f) > 3 })
	if want := "Рэй Рейес: при себе нет Hawk & Little Morgan"; f[3] != want {
		t.Errorf("%q, want %q", f[3], want)
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_I18N_30_RoleOutfitRefusedInRussian(t *testing.T) {
	const refused = `{"ok":false,"why":"the game won't rebuild their hair or face in a new outfit: nothing was changed"}`
	const reason = "игра не может сохранить волосы или лицо в новой одежде, поэтому ничего не изменено"
	questTextCast(t, "ru")
	id, g := jobEmployee(t, 30, Employee{Role: "Bouncer", Outfit: "role"}, nil)
	withNPC(id, func(n *NPC) { n.Name = "Ray Reyes" })
	shirt := youthPiece(t, "T-shirts & shirts", "T-Shirt")
	staffMu.Lock()
	staff.Roles["bouncer"].Pieces = []string{shirt}
	staffMu.Unlock()
	uiConnected(t)
	companionMenuUnqueue()
	forgetNotices()
	g.mu.Lock()
	g.refuse, g.others = refused, nil
	g.mu.Unlock()
	actionByName("FixRoleOutfit").run(currentWorld(), npcSnapshot(id), nil)
	shown := ""
	eventually(t, "the notice", 5*time.Second, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		for _, c := range g.others {
			if f := strings.Split(c, "\t"); f[0] == "UI" && len(f) > 3 {
				shown = f[3]
			}
		}
		return shown != ""
	})
	if want := "Рэй Рейес: одежду роли не удалось надеть: " + reason; shown != want {
		t.Errorf("the action: %q, want %q", shown, want)
	}
	g.mu.Lock()
	g.refuse = refused
	g.mu.Unlock()
	mux := http.NewServeMux()
	staffAPI(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/fw/employees/"+id, strings.NewReader(`{"do":"fix_outfit"}`)))
	var reply struct{ Message string }
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	if got, want := tr(reply.Message), "одежду роли не удалось надеть: "+reason; got != want {
		t.Errorf("the dashboard: %q as %q, want %q", reply.Message, got, want)
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}
