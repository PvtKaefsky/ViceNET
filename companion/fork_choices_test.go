package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withStoredChoices(t *testing.T, cache map[string]string, edit func(c *Config)) []string {
	t.Helper()
	base := C()
	ruFile := filepath.Join(baseDir, "i18n", "ru.json")
	i18nMu.Lock()
	oldRu, oldLoaded := i18nDict["ru"], i18nLoaded["ru"]
	i18nLoaded["ru"] = false
	i18nMu.Unlock()
	t.Cleanup(func() {
		_ = os.Remove(ruFile)
		i18nMu.Lock()
		i18nDict["ru"], i18nLoaded["ru"] = oldRu, oldLoaded
		i18nMu.Unlock()
		updateConfig(func(c *Config) { *c = base })
	})
	if err := os.MkdirAll(filepath.Dir(ruFile), 0o755); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(cache)
	if err := os.WriteFile(ruFile, b, 0o644); err != nil {
		t.Fatal(err)
	}
	c := C()
	c.Language = "ru"
	c.Plugins = maps.Clone(c.Plugins)
	if c.Plugins == nil {
		c.Plugins = map[string]PluginState{}
	}
	edit(&c)
	b, _ = json.Marshal(c)
	if err := os.WriteFile(filepath.Join(baseDir, "config.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	logMu.Lock()
	mark := len(logTail)
	logMu.Unlock()
	loadConfig(baseDir)
	logMu.Lock()
	defer logMu.Unlock()
	return append([]string(nil), logTail[mark:]...)
}

func noFallback(t *testing.T, logged []string) {
	t.Helper()
	for _, l := range logged {
		if strings.Contains(l, "matches no option") {
			t.Errorf("a stored translation fell back to its default: %s", l)
		}
	}
}

func intelPicks(c *Config, picks map[string]any) {
	c.Plugins["intel"] = PluginState{Settings: picks}
}

type storedChoices struct {
	DefaultTone       string `json:"default_tone"`
	SpeakerStrictness string `json:"speaker_strictness"`
	Plugins           map[string]struct {
		Settings map[string]any `json:"settings"`
	} `json:"plugins"`
}

func readStored(t *testing.T) storedChoices {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(baseDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s storedChoices
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func choiceServer() http.Handler {
	mux := http.NewServeMux()
	api(mux)
	pluginAPI(mux)
	return forkChoices(mux)
}

func post(t *testing.T, h http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(body)))
	return rec
}

const (
	ruPrefer   = "Предпочитать рядом с домом/работой"
	ruAnywhere = "Где угодно"
)

func Test_CHOICE_3_StoredLabelsPutBackAtStart(t *testing.T) {
	logged := withStoredChoices(t, map[string]string{"Prefer near home/work": ruPrefer, "Anywhere": ruAnywhere}, func(c *Config) {
		c.DefaultTone, c.SpeakerStrictness = "нейтрально", "сбалансированный"
		intelPicks(c, map[string]any{"pick_close": ruPrefer, "pick_friends": ruPrefer, "pick_acq": ruPrefer, "pick_enemies": ruAnywhere, "pick_gang": ruAnywhere})
	})
	noFallback(t, logged)
	h := choiceServer()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/settings", nil))
	var s storedChoices
	if err := json.Unmarshal(rec.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if s.DefaultTone != "neutral" || s.SpeakerStrictness != "balanced" {
		t.Errorf("GET /api/settings: default_tone %q, speaker_strictness %q", s.DefaultTone, s.SpeakerStrictness)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/fw/plugins", nil))
	var ps []struct {
		ID     string         `json:"id"`
		Values map[string]any `json:"values"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &ps); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"pick_close": "Prefer near home/work", "pick_friends": "Prefer near home/work", "pick_acq": "Prefer near home/work", "pick_enemies": "Anywhere", "pick_gang": "Anywhere"}
	for _, p := range ps {
		if p.ID != "intel" {
			continue
		}
		for k, v := range want {
			if p.Values[k] != v {
				t.Errorf("GET /api/fw/plugins: intel %s = %v, want %q", k, p.Values[k], v)
			}
		}
	}
	st := readStored(t)
	if st.DefaultTone != "neutral" || st.SpeakerStrictness != "balanced" {
		t.Errorf("config.json: default_tone %q, speaker_strictness %q", st.DefaultTone, st.SpeakerStrictness)
	}
	for k, v := range want {
		if got := st.Plugins["intel"].Settings[k]; got != v {
			t.Errorf("config.json: intel %s = %v, want %q", k, got, v)
		}
	}
}

func Test_CHOICE_4_CacheTranslationDiffersFromDictionary(t *testing.T) {
	noFallback(t, withStoredChoices(t, map[string]string{"neutral": "нейтральное"}, func(c *Config) { c.DefaultTone = "нейтральное" }))
	if got := C().DefaultTone; got != "neutral" {
		t.Fatalf("default_tone = %q, want neutral", got)
	}
}

func Test_CHOICE_5_SaveCarryingLabelStoresOption(t *testing.T) {
	withStoredChoices(t, map[string]string{"Anywhere": ruAnywhere}, func(c *Config) {})
	if src, err := os.ReadFile("web.go"); err != nil || !strings.Contains(string(src), "forkChoices(dashboardManual(mux))") {
		t.Fatal("the dashboard server does not pass requests through forkChoices")
	}
	h := choiceServer()
	if rec := post(t, h, "/api/settings", `{"speaker_strictness":"строгий"}`); rec.Code != 200 {
		t.Fatalf("POST /api/settings: %d %s", rec.Code, rec.Body)
	}
	if rec := post(t, h, "/api/fw/plugins/intel", `{"settings":{"pick_gang":"`+ruAnywhere+`"}}`); rec.Code != 200 {
		t.Fatalf("POST /api/fw/plugins/intel: %d %s", rec.Code, rec.Body)
	}
	st := readStored(t)
	if st.SpeakerStrictness != "strict" {
		t.Errorf("config.json speaker_strictness = %q, want strict", st.SpeakerStrictness)
	}
	if got := st.Plugins["intel"].Settings["pick_gang"]; got != "Anywhere" {
		t.Errorf("config.json intel pick_gang = %v, want Anywhere", got)
	}
}

func Test_CHOICE_6_ValidValueStays(t *testing.T) {
	withStoredChoices(t, map[string]string{}, func(c *Config) { c.DefaultTone = "sarcastic" })
	if got := C().DefaultTone; got != "sarcastic" {
		t.Fatalf("after start default_tone = %q, want sarcastic", got)
	}
	if rec := post(t, choiceServer(), "/api/settings", `{"default_tone":"sarcastic"}`); rec.Code != 200 {
		t.Fatalf("POST /api/settings: %d %s", rec.Code, rec.Body)
	}
	if got := readStored(t).DefaultTone; got != "sarcastic" {
		t.Fatalf("after save default_tone = %q, want sarcastic", got)
	}
}

func Test_CHOICE_7_UnknownValueFallsBackAtStart(t *testing.T) {
	lines := withStoredChoices(t, map[string]string{"Anywhere": "везде", "Only near home/work": "везде"}, func(c *Config) { c.DefaultTone = "zzz" })
	if got := C().DefaultTone; got != "neutral" {
		t.Errorf("default_tone = %q, want neutral", got)
	}
	logged := false
	for _, l := range lines {
		if strings.Contains(l, "default_tone") && strings.Contains(l, "zzz") {
			logged = true
		}
	}
	if !logged {
		t.Error("no ViceNet.log line names default_tone and zzz")
	}
	for _, ch := range pluginChoices(pluginByID("intel")) {
		if ch.key == "pick_gang" {
			if o, ok := choiceFix(ch, "везде"); ok {
				t.Errorf("a translation of two options matched %q", o)
			}
		}
	}
}

func Test_CHOICE_8_SaveWithUnknownValueRefused(t *testing.T) {
	withStoredChoices(t, map[string]string{}, func(c *Config) { c.SpeakerStrictness = "balanced" })
	before, err := os.ReadFile(filepath.Join(baseDir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	h := choiceServer()
	for _, tc := range []struct{ path, body, key string }{
		{"/api/settings", `{"speaker_strictness":"zzz"}`, "speaker_strictness"},
		{"/api/fw/plugins/intel", `{"settings":{"pick_gang":"zzz"}}`, "pick_gang"},
		{"/api/settings", `{"speaker_strictness":"zzz"}{}`, "speaker_strictness"},
		{"/api/settings", `{"Speaker_Strictness":"zzz"}`, "speaker_strictness"},
		{"/api/fw/plugins/intel", `{"Settings":{"pick_gang":"zzz"}}`, "pick_gang"},
		{"/api/fw/plugins/intel", `{"settings":{"pick_gang":"zzz"}} trailing`, "pick_gang"},
	} {
		rec := post(t, h, tc.path, tc.body)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(), tc.key) {
			t.Errorf("POST %s: %d %s, want 400 naming %s", tc.path, rec.Code, rec.Body, tc.key)
		}
	}
	after, _ := os.ReadFile(filepath.Join(baseDir, "config.json"))
	if string(after) != string(before) {
		t.Error("config.json changed")
	}
	if got := C().SpeakerStrictness; got != "balanced" {
		t.Errorf("speaker_strictness = %q, want balanced", got)
	}
}

func Test_CHOICE_10_StoredStrictLabelKept(t *testing.T) {
	withStoredChoices(t, map[string]string{"strict": "строгий"}, func(c *Config) { c.SpeakerStrictness = "строгий" })
	if got := C().SpeakerStrictness; got != "strict" {
		t.Errorf("speaker_strictness = %q, want strict", got)
	}
	if got := readStored(t).SpeakerStrictness; got != "strict" {
		t.Errorf("config.json speaker_strictness = %q, want strict", got)
	}
}

func Test_CHOICE_11_ToneDifferingInCaseStays(t *testing.T) {
	withStoredChoices(t, map[string]string{}, func(c *Config) { c.DefaultTone = "Sarcastic" })
	if got := C().DefaultTone; got != "Sarcastic" {
		t.Fatalf("after start default_tone = %q, want Sarcastic", got)
	}
	if rec := post(t, choiceServer(), "/api/settings", `{"default_tone":"Sarcastic"}`); rec.Code != 200 {
		t.Fatalf("POST /api/settings: %d %s", rec.Code, rec.Body)
	}
	if got := readStored(t).DefaultTone; got != "Sarcastic" {
		t.Fatalf("after save default_tone = %q, want Sarcastic", got)
	}
}
