package main

import (
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

func withWindowsVoices(t *testing.T, code string, pool ...string) *[]string {
	t.Helper()
	withNames(t, code)
	said := &[]string{}
	oldSpeak, oldPool := winSpeak, winPool
	winSpeak = func(text, spec string) (*PCM, error) { *said = append(*said, spec); return speechClip(), nil }
	winPool = func(bool) []string { return pool }
	noVoiceTold.Clear()
	t.Cleanup(func() { winSpeak, winPool = oldSpeak, oldPool; noVoiceTold.Clear() })
	return said
}

func withPocket(t *testing.T) *int {
	t.Helper()
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		_, _ = w.Write(makeWAV(speechClip()))
	}))
	t.Cleanup(srv.Close)
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	updateConfig(func(c *Config) { c.PocketTTSPort = port })
	return &asked
}

var pocketAndQwen = []struct{ engine, voice string }{
	{"qwen3tts", "qref:npc:nobody|pvoice:alba"}, {"qwen3tts", "qref:npc:nobody"}, {"qwen3tts", "qpocket:pvoice:alba"}, {"pockettts", "pvoice:alba"},
}

const (
	manVoice   = "Microsoft David Desktop"
	womanVoice = "Microsoft Zira Desktop"
)

func Test_SPCH_4_RussianFallbackVoice(t *testing.T) {
	said := withWindowsVoices(t, "ru", manVoice, womanVoice, womanVoice+"@pitch=low")
	asked := withPocket(t)
	for _, c := range pocketAndQwen {
		updateConfig(func(x *Config) { x.TTSEngine, x.ToneVoices, x.KeepFirstVoice = c.engine, false, true })
		for male, want := range map[bool]string{true: manVoice, false: womanVoice} {
			*said = nil
			if _, err := synthesizeToneSG("Привет", c.voice, "", false, male); err != nil || !slices.Equal(*said, []string{want}) || *asked != 0 {
				t.Errorf("%s %s, a man %v: %v, Windows voices %q, Pocket-TTS asked %d times", c.engine, c.voice, male, err, *said, *asked)
			}
			*said = nil
			n := NPC{Key: "spch-4", Male: male, FirstVoice: c.engine + "|" + c.voice}
			if _, err := synthesizeNPC("Привет", n, "", ""); err != nil || !slices.Equal(*said, []string{want}) {
				t.Errorf("%s %s, saved for a man %v: %v, spoken by %q", c.engine, c.voice, male, err, *said)
			}
		}
	}
	updateConfig(func(x *Config) { x.Language, x.TTSEngine = "en", "pockettts" })
	if _, err := synthesize("Hello", "pvoice:alba"); err != nil || *asked != 1 {
		t.Errorf("English: %v, Pocket-TTS asked %d times", err, *asked)
	}
}

func Test_SPCH_18_OnlyAWomansRussianVoice(t *testing.T) {
	said := withWindowsVoices(t, "ru", womanVoice, womanVoice+"@pitch=low")
	withPocket(t)
	for _, c := range append([]struct{ engine, voice string }{{"windows", manVoice}, {"windows", womanVoice}, {"pockettts", "pvoice:charles"}}, pocketAndQwen...) {
		updateConfig(func(x *Config) {
			x.TTSEngine, x.KeepFirstVoice, x.ToneVoices = c.engine, true, false
		})
		for _, male := range []bool{true, false} {
			class := voiceClass(c.engine, c.voice)
			if class != "" && class != "own" && (class == "male") != male {
				continue
			}
			*said = nil
			saved := c.engine + "|" + c.voice
			keepNPC(t, NPC{Key: "spch-18", Male: male, FirstVoice: saved})
			_, err := synthesizeNPC("Привет", npcSnapshot("spch-18"), "", "")
			if male && (err == nil || len(*said) != 0) || !male && (err != nil || !slices.Equal(*said, []string{womanVoice})) {
				t.Errorf("%s %s, a man %v: %v, spoken by %q", c.engine, c.voice, male, err, *said)
			}
			if v := npcSnapshot("spch-18").FirstVoice; v != saved {
				t.Errorf("%s, a man %v: the saved voice %q became %q", c.engine, male, saved, v)
			}
		}
	}
}

func Test_SPCH_5_NoRussianVoiceIsSilentAndToldOnce(t *testing.T) {
	said := withWindowsVoices(t, "ru")
	asked := withPocket(t)
	told := 0
	for _, c := range pocketAndQwen {
		updateConfig(func(x *Config) { x.TTSEngine = c.engine })
		pcm, err := synthesize("Привет", c.voice)
		if pcm != nil || !errors.Is(err, errNoWindowsVoice) || !strings.Contains(err.Error(), "Russian") || *asked != 0 || len(*said) != 0 {
			t.Errorf("%s %s: %v %v", c.engine, c.voice, pcm, err)
		}
		if !noVoiceAgain(err) {
			told++
		}
	}
	if told != 1 {
		t.Errorf("told %d times", told)
	}
}

func Test_SPCH_5_KeptVoiceSurvives(t *testing.T) {
	withWindowsVoices(t, "ru")
	updateConfig(func(c *Config) { c.TTSEngine, c.KeepFirstVoice = "pockettts", true })
	keepNPC(t, NPC{Key: "spch-5", FirstVoice: "pockettts|pvoice:alba"})
	if _, err := synthesizeNPC("Привет", npcSnapshot("spch-5"), "", ""); !errors.Is(err, errNoWindowsVoice) {
		t.Fatal(err)
	}
	if v := npcSnapshot("spch-5").FirstVoice; !strings.HasPrefix(v, "pockettts|") {
		t.Errorf("first voice %q", v)
	}
}

func Test_SPCH_6_VoicesOfTheLanguage(t *testing.T) {
	voices := [][2]string{{"David", "Male"}, {"Irina", "Female"}, {"Zira", "Female"}}
	cultures := map[string]string{"David": "en-US", "Irina": "ru-RU", "Zira": "en-GB"}
	if got := sapiOfLang(voices, cultures, "ru"); !slices.Equal(got, voices[1:2]) {
		t.Errorf("ru: %v", got)
	}
	if got := sapiOfLang(voices, cultures, "en"); len(got) != 2 || got[0][0] != "David" || got[1][0] != "Zira" {
		t.Errorf("en: %v", got)
	}
	if sapiLocales["ru"] != "ru-RU" || sapiLocales["en"] != "en-US" {
		t.Errorf("locales %q %q", sapiLocales["ru"], sapiLocales["en"])
	}
	for _, l := range languages {
		if !strings.HasPrefix(sapiLocales[l.Code], l.Code+"-") {
			t.Errorf("%s: locale %q", l.Code, sapiLocales[l.Code])
		}
	}
	src, err := os.ReadFile("sapi_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, use := range []string{"xml:lang='\" + $r.l + \"'", `"l": sapiLocales[curLang().Code]`, "sapiOfLang(sapiVoices, sapiCultures, curLang().Code)", "VoiceInfo.Culture.Name"} {
		if !strings.Contains(string(src), use) {
			t.Errorf("sapi_windows.go lacks %s", use)
		}
	}
}

func Test_SPCH_6_AnyVoiceWhereTheLanguageHasNone(t *testing.T) {
	voices, cultures := [][2]string{{"Hedda", "Female"}}, map[string]string{"Hedda": "de-DE"}
	if got := sapiOfLang(voices, cultures, "en"); !slices.Equal(got, voices) {
		t.Errorf("en: %v", got)
	}
	if got := sapiOfLang(voices, cultures, "ru"); len(got) != 0 {
		t.Errorf("ru: %v", got)
	}
}

func Test_SPCH_6_KeptVoiceOfAnotherLanguage(t *testing.T) {
	said := withWindowsVoices(t, "ru", womanVoice)
	for _, engine := range []string{"windows", "qwen3tts"} {
		*said = nil
		updateConfig(func(c *Config) {
			c.TTSEngine, c.KeepFirstVoice, c.ToneVoices, c.Qwen3TTSPocketFallback = engine, true, false, false
		})
		kept := engine + "|" + manVoice + "@pitch=low"
		keepNPC(t, NPC{Key: "spch-6", FirstVoice: kept})
		if _, err := synthesizeNPC("Привет", npcSnapshot("spch-6"), womanVoice, ""); err != nil || !slices.Equal(*said, []string{womanVoice}) {
			t.Errorf("%s: %v, spoken by %q", engine, err, *said)
		}
		if v := npcSnapshot("spch-6").FirstVoice; v != kept {
			t.Errorf("first voice %q", v)
		}
	}
}

func Test_SPCH_7_NoteForWindowsVoices(t *testing.T) {
	withWindowsVoices(t, "ru")
	c := C()
	c.TTSEngine, c.STTProvider = "windows", ""
	if n := ruVoiceNotes(c); len(n) != 1 || n[0][0] != noRuWindowsVoice || forkRu[noRuWindowsVoice] == "" {
		t.Errorf("notes %q", n)
	}
	winPool = func(bool) []string { return []string{"Irina"} }
	if n := ruVoiceNotes(c); len(n) != 0 {
		t.Errorf("notes %q with a Russian voice", n)
	}
}

func Test_SPCH_8_LowPassBeforeLowerRate(t *testing.T) {
	level := func(hz float64) float64 {
		in := &PCM{Rate: 48000, Data: make([]int16, 48000)}
		for i := range in.Data {
			in.Data[i] = int16(20000 * math.Sin(2*math.Pi*hz*float64(i)/48000))
		}
		out := resample(in, 16000)
		if out.Rate != 16000 || len(out.Data) != 16000 {
			t.Fatalf("%d samples at %d", len(out.Data), out.Rate)
		}
		return 20 * math.Log10(rms(out)/rms(in))
	}
	if db := level(10000); db > -40 {
		t.Errorf("10 kHz comes out at %.1f dB", db)
	}
	if db := level(1000); math.Abs(db) > 1 {
		t.Errorf("1 kHz comes out at %.1f dB", db)
	}
}

func withInworld(t *testing.T) func() map[string]any {
	t.Helper()
	var mu sync.Mutex
	var first map[string]any
	withProvider(t, "inworld", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ":design") || strings.HasSuffix(r.URL.Path, ":clone") {
			mu.Lock()
			first = nil
			_ = json.NewDecoder(r.Body).Decode(&first)
			mu.Unlock()
		}
		writeJSON(w, map[string]any{"voiceId": "v", "previewVoices": []map[string]string{{"voiceId": "d"}}})
	})
	return func() map[string]any { mu.Lock(); defer mu.Unlock(); return first }
}

func Test_SPCH_10_DesignedVoiceLanguage(t *testing.T) {
	withNames(t, "ru")
	sent := withInworld(t)
	n := NPC{Name: "Ray", Male: true}
	if _, err := inworldDesign(n, "a man"); err != nil {
		t.Fatal(err)
	}
	text, _ := sent()["previewText"].(string)
	if l := utf8.RuneCountInString(text); sent()["languageCode"] != "ru-RU" || l < 50 || l > 400 || !strings.ContainsFunc(text, isCyrillic) {
		t.Errorf("%v", sent())
	}
	updateConfig(func(c *Config) { c.Language = "en" })
	if _, err := inworldDesign(n, "a man"); err != nil {
		t.Fatal(err)
	}
	text, _ = sent()["previewText"].(string)
	if sent()["languageCode"] != "en-US" || !strings.HasPrefix(text, "Man, you don't even know.") {
		t.Errorf("%v", sent())
	}
}

func Test_SPCH_11_ClonedVoiceLanguage(t *testing.T) {
	withNames(t, "ru")
	sent := withInworld(t)
	f := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(f, makeWAV(&PCM{Rate: 24000, Data: make([]int16, 24000*6)}), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := inworldClone("Ray", []string{f}); err != nil || sent()["langCode"] != "AUTO" {
		t.Errorf("%v, langCode %v", err, sent()["langCode"])
	}
}

func Test_SPCH_14_NoWindowsVoices(t *testing.T) {
	withWindowsVoices(t, "en")
	updateConfig(func(c *Config) { c.PocketTTSPort = 1 })
	for _, c := range []struct{ engine, voice string }{{"qwen3tts", "qpocket:pvoice:alba"}, {"pockettts", "pvoice:alba"}, {"windows", ""}} {
		updateConfig(func(x *Config) { x.TTSEngine = c.engine })
		if pcm, err := synthesize("Hello", c.voice); err == nil || pcm != nil {
			t.Errorf("%s: %v %v", c.engine, pcm, err)
		}
	}
}
