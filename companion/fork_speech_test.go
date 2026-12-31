package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type sttStub struct {
	mu             sync.Mutex
	langs, prompts []string
	reply          string
	gate, arrived  chan struct{}
}

func (s *sttStub) say(text string) {
	s.mu.Lock()
	s.reply = text
	s.mu.Unlock()
}

func (s *sttStub) calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.langs)
}

func withProvider(t *testing.T, id string, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	base := C()
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = base }) })
	updateConfig(func(c *Config) {
		c.Providers = slices.Clone(c.Providers)
		c.Providers = slices.DeleteFunc(c.Providers, func(p Provider) bool { return p.ID == id })
		c.Providers = append(c.Providers, Provider{ID: id, Name: id, BaseURL: srv.URL, APIKey: "k"})
	})
}

func withSTT(t *testing.T, provider, lang string) *sttStub {
	t.Helper()
	withNames(t, lang)
	s := &sttStub{reply: "ok then"}
	withProvider(t, provider, func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.langs = append(s.langs, r.FormValue("language"))
		s.prompts = append(s.prompts, r.FormValue("prompt"))
		reply, gate, arrived := s.reply, s.gate, s.arrived
		s.mu.Unlock()
		if gate != nil {
			arrived <- struct{}{}
			<-gate
		}
		writeJSON(w, map[string]string{"text": reply})
	})
	updateConfig(func(c *Config) { c.STTProvider, c.STTLanguage = provider, lang })
	return s
}

func speechClip() *PCM { return &PCM{Rate: 16000, Data: make([]int16, 16000)} }

func forgetLine(text string) {
	vanMu.Lock()
	delete(recentVan, strings.ToLower(strings.Trim(text, ".!?, ")))
	vanMu.Unlock()
}

func Test_SPCH_1_LanguageOfEachClip(t *testing.T) {
	s := withSTT(t, "stt_stub", "ru")
	forgetLine("ok then")
	gameLineWords("spch-1", speechClip())
	_, _ = transcribe(speechClip())
	_, _ = playerSpeech(speechClip())
	if want := []string{"en", "en", "ru"}; !slices.Equal(s.langs, want) {
		t.Errorf("languages %q, want %q", s.langs, want)
	}
}

func Test_SPCH_1_LanguageOfAVoiceReference(t *testing.T) {
	for provider, own := range map[string]string{"stt_stub": "", "whisper_local": "auto"} {
		s := withSTT(t, provider, "ru")
		for _, sk := range []string{"npc:lucia", "game:lucia", "bank:0a1b2c3d"} {
			if _, err := referenceText(sk, speechClip()); err != nil {
				t.Error(err)
			}
		}
		if want := []string{own, "en", "en"}; !slices.Equal(s.langs, want) {
			t.Errorf("%s: languages %q, want %q", provider, s.langs, want)
		}
	}
}

func Test_SPCH_2_JunkDropped(t *testing.T) {
	s := withSTT(t, "stt_stub", "ru")
	key := phoneContacts(t, 1)[0]
	for _, junk := range []string{"Продолжение следует...", "Субтитры сделал DimaTorzok", "КОНЕЦ", "ПОЕТ", "Поёт!",
		"Редактор субтитров А.Семкин Корректор А.Егорова", "Продолжение следует... Продолжение следует…"} {
		s.say(junk)
		if text, err := playerSpeech(speechClip()); text != "" || err != nil {
			t.Errorf("%q: the player says %q, %v", junk, text, err)
		}
		forgetLine(junk)
		if text, why := gameLineWords("spch-2", speechClip()); text != "" || why != "taken as noise" {
			t.Errorf("%q: game line %q, %q", junk, text, why)
		}
		dictated(t, key, "")
	}
}

func dictated(t *testing.T, key, want string) {
	t.Helper()
	withPhone(t, false)
	openThread(key)
	dictateText(speechClip(), key)
	if got := typedNow(); got != want {
		t.Errorf("message field %q, want %q", got, want)
	}
	closeMenu()
}

func Test_SPCH_3_RealSpeechKept(t *testing.T) {
	s := withSTT(t, "stt_stub", "ru")
	key := phoneContacts(t, 1)[0]
	for _, text := range []string{"Продолжение следует, я так думаю", "Это конец", "Thank you.", "Bye", "Да.", "Спасибо.",
		"Субтитры сделал Дима, представляешь, вчера вечером"} {
		s.say(text)
		if got, err := playerSpeech(speechClip()); got != text || err != nil {
			t.Errorf("%q became %q, %v", text, got, err)
		}
		dictated(t, key, text)
	}
}

func keepNPC(t *testing.T, n NPC) {
	t.Helper()
	n.LastSeen = time.Now()
	npcMu.Lock()
	npcs[n.Key], byEntity[n.ID] = &n, n.Key
	npcMu.Unlock()
	t.Cleanup(func() {
		npcMu.Lock()
		delete(npcs, n.Key)
		delete(byEntity, n.ID)
		npcMu.Unlock()
	})
}

func Test_SPCH_9_HintsInTheClipsLanguage(t *testing.T) {
	s := withSTT(t, "stt_stub", "ru")
	withForm(t, "Lucia", "Лусия")
	id := strings.Repeat("9c", 16)
	old := currentWorld()
	t.Cleanup(func() { setWorld(old) })
	setWorld(&Snapshot{Peds: []Ped{{ID: id, X: 2, Human: true, HP: 200}}})
	keepNPC(t, NPC{Key: "spch-9", ID: id, Name: "Lucia"})
	updateConfig(func(c *Config) { c.STTNameHints, c.PlayerName = true, "" })
	if names := nameHints(); names != "the player, Lucia" {
		t.Fatalf("names nearby: %q", names)
	}
	_, _ = playerSpeech(speechClip())
	updateConfig(func(c *Config) { c.Language, c.STTLanguage = "en", "en" })
	_, _ = transcribeContext(context.Background(), speechClip(), "Lucia", "en")
	if want := []string{"Имена: Лусия.", "Names: Lucia."}; !slices.Equal(s.prompts, want) {
		t.Errorf("prompts %q, want %q", s.prompts, want)
	}
}

func Test_SPCH_12_PlayerBeforeGameLines(t *testing.T) {
	s := withSTT(t, "whisper_local", "ru")
	gate, arrived := make(chan struct{}), make(chan struct{}, 4)
	s.gate, s.arrived = gate, arrived
	yes := func() bool { return true }
	ends := func() string { return vanillaCheckWhy(2*time.Second, time.Minute, yes, sttSlot) }
	if why := ends(); why != "" {
		t.Fatalf("first line: %q", why)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); gameLineWords("spch-12", speechClip()) }()
	<-arrived
	if why := ends(); why != "another line already being written down" {
		t.Errorf("second line: %q", why)
	}
	go func() { defer wg.Done(); _, _ = playerSpeech(speechClip()) }()
	<-arrived
	if why := ends(); why != "another line already being written down" {
		t.Errorf("third line: %q", why)
	}
	freeGameSlot()
	if why := ends(); why != "your own words come first" {
		t.Errorf("third line with the slot free: %q", why)
	}
	if _, why := gameLineWords("spch-12", speechClip()); why != "your own words come first" || s.calls() != 2 {
		t.Errorf("a line whose slot came first: %q, %d requests", why, s.calls())
	}
	close(gate)
	wg.Wait()
	if why := ends(); why != "" {
		t.Errorf("after both ended: %q", why)
	}
	freeGameSlot()
}

func Test_SPCH_13_CloudKeepsThreeSlots(t *testing.T) {
	withSTT(t, "stt_stub", "ru")
	for len(sttBusy) > 0 {
		<-sttBusy
	}
	for len(sttBusy) < 2 {
		sttBusy <- struct{}{}
	}
	defer func() {
		for len(sttBusy) > 0 {
			<-sttBusy
		}
	}()
	yes := func() bool { return true }
	for _, want := range []string{"", "three lines already being written down"} {
		if why := vanillaCheckWhy(2*time.Second, time.Minute, yes, sttSlot); why != want {
			t.Errorf("reason %q, want %q", why, want)
		}
	}
}

func Test_SPCH_15_LastSpeechTimeUnderOneLock(t *testing.T) {
	old := lastAISpeech.Get()
	t.Cleanup(func() { lastAISpeech.Set(old) })
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 200 {
			lastAISpeech.Set(time.Now())
		}
	}()
	go func() {
		defer wg.Done()
		for i := range 200 {
			id := fmt.Sprintf("spch-15-%d", i%2)
			sampMu.Lock()
			sampReq[id] = time.Now()
			sampMu.Unlock()
			harvestStart(id, false)
			harvestEnd(id)
		}
	}()
	wg.Wait()
}

func Test_ENG_11_SpeechProviderAddress(t *testing.T) {
	base := C()
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = base }) })
	updateConfig(func(c *Config) {
		c.Providers = nil
		for _, id := range []string{"spoiled", "inworld", "elevenlabs"} {
			c.Providers = append(c.Providers, Provider{ID: id, Name: id, BaseURL: "http://localhost :1234/v1", APIKey: "k"})
		}
		c.STTProvider, c.TTSProvider = "spoiled", "spoiled"
	})
	sample := filepath.Join(t.TempDir(), "a.wav")
	if err := os.WriteFile(sample, makeWAV(speechClip()), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"speech-to-text":     func() error { _, err := transcribe(speechClip()); return err },
		"OpenAI speech":      func() error { _, err := openAISpeech(C(), "Hey", "v", nil); return err },
		"ElevenLabs":         func() error { _, err := elevenLabsSpeech(C(), "Hey", "v", nil); return err },
		"ElevenLabs timed":   func() error { _, err := elevenLabsTimed("k", "v", nil); return err },
		"ElevenLabs request": func() error { _, err := elevenPost("/x", nil); return err },
		"ElevenLabs clone":   func() error { _, err := elevenClone("Lucia", []string{sample}); return err },
		"Inworld request":    func() error { _, err := inworldPost("/x", nil); return err },
		"Inworld list":       func() error { _, err := inworldGet("/x"); return err },
	} {
		if err := call(); err == nil || !strings.Contains(err.Error(), "invalid character") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func Test_SPCH_19_AutomaticSpeechIsHeardInRussian(t *testing.T) {
	s := withSTT(t, "stt_stub", "ru")
	worldMu.Lock()
	prev, wasConnected, stamp, move := world, connected, lastSnapAt, lastGTMove
	focus := true
	world, connected, lastSnapAt, lastGTMove = &Snapshot{FG: &focus}, true, time.Now(), time.Now()
	worldMu.Unlock()
	uiMu.Lock()
	wasOpen := menuOpen
	menuOpen = false
	uiMu.Unlock()
	mute := autoMuteUntil.Swap(0)
	t.Cleanup(func() {
		autoMuteUntil.Store(mute)
		worldMu.Lock()
		world, connected, lastSnapAt, lastGTMove = prev, wasConnected, stamp, move
		worldMu.Unlock()
		uiMu.Lock()
		menuOpen = wasOpen
		uiMu.Unlock()
	})
	updateConfig(func(c *Config) {
		c.AutoSpeech, c.AIOn = true, true
		for i := range c.Providers {
			c.Providers[i].STT = c.Providers[i].STT || c.Providers[i].ID == "stt_stub"
		}
	})
	s.reply = ""
	m := autoMic{ctx: context.Background()}
	for range 25 {
		m.frame(micFrame(4000))
	}
	for range endSilence {
		m.frame(micFrame(0))
	}
	for deadline := time.Now().Add(3 * time.Second); m.busy.Load() && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if want := []string{"ru"}; !slices.Equal(s.langs, want) {
		t.Errorf("languages %q, want %q", s.langs, want)
	}
}
