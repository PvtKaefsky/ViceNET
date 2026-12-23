package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func Test_SPCH_16_MutedLineIsSilentAndKeepsItsTime(t *testing.T) {
	engConfig(t)
	oldBase, oldAudio, oldQueue := baseDir, visAudio.Load(), speechQ
	baseDir = t.TempDir() + "/plugins/ViceNet"
	visAudio.Store(true)
	p := testPed("91", 3)
	g := withFakeGame(t, snap(p))
	t.Cleanup(func() {
		visAudio.Store(oldAudio)
		baseDir, speechQ = oldBase, oldQueue
	})
	for volume, sent := range map[float64]bool{0: false, 0.5: true} {
		updateConfig(func(c *Config) { c.Volume, c.VISESpatialVoices, c.Subtitles = volume, true, false })
		g.mu.Lock()
		g.cmds = nil
		g.mu.Unlock()
		u := &utterance{id: p.ID, text: "hello there", audio: make(chan *PCM, 1), started: make(chan struct{}), done: make(chan struct{})}
		u.audio <- &PCM{Rate: 1000, Data: make([]int16, 400)}
		speechQ = make(chan *utterance, 1)
		speechQ <- u
		close(speechQ)
		speakingMu.Lock()
		speakingNow++
		speakingMu.Unlock()
		start := time.Now()
		runSpeech()
		if took := time.Since(start); took < 400*time.Millisecond {
			t.Errorf("volume %v: the line took %v", volume, took)
		}
		g.mu.Lock()
		played := slices.ContainsFunc(g.cmds, func(c string) bool { return strings.HasPrefix(c, "VPLAY") })
		g.mu.Unlock()
		if played != sent {
			t.Errorf("volume %v: played in the game %v, want %v", volume, played, sent)
		}
	}
}

func Test_SPCH_16_NoRouteTurnsZeroUp(t *testing.T) {
	c := C()
	c.NarratorVolume = 1
	for _, u := range []*utterance{{id: "x"}, {vol: "shout"}, {narrator: true}} {
		c.Volume = 0
		if v := lineVolume(c, u); v != 0 {
			t.Errorf("%+v: volume %v at a muted setting", u, v)
		}
		c.Volume = 1
		if v := lineVolume(c, u); v <= 0 {
			t.Errorf("%+v: volume %v at 1", u, v)
		}
	}
	for _, id := range []string{"", "nobody"} {
		if l, r, _ := spatialFor(id, 0); l != 0 || r != 0 {
			t.Errorf("%q: gains %v, %v at volume 0", id, l, r)
		}
	}
}

func Test_SPCH_16_NoGameRecordingAtZero(t *testing.T) {
	engConfig(t)
	p := testPed("92", 3)
	g := withFakeGame(t, snap(p))
	oldQueue := speechQ
	t.Cleanup(func() { speechQ = oldQueue })
	eventually(t, "the game runs", 5*time.Second, func() bool { return gameState() == "playing" })
	for volume, sent := range map[float64]bool{0: false, 0.5: true} {
		updateConfig(func(c *Config) { c.Volume, c.GameLines, c.TTSEngine, c.Subtitles = volume, "all", "off", false })
		g.mu.Lock()
		g.cmds = nil
		g.mu.Unlock()
		speechQ = make(chan *utterance, 1)
		sayTone(p.ID, "Marco", "Yo, what's up.", "", NPC{ID: p.ID})
		close(speechQ)
		runSpeech()
		g.mu.Lock()
		played := slices.ContainsFunc(g.cmds, func(c string) bool { return strings.HasPrefix(c, "SAMPLE") })
		g.mu.Unlock()
		if played != sent {
			t.Errorf("volume %v: recording asked for %v, want %v", volume, played, sent)
		}
	}
}

func Test_SPCH_16_MenuStepsDownToZero(t *testing.T) {
	i := slices.IndexFunc(settingRows, func(s setting) bool { return s.label == "Voice volume" })
	c := Config{Volume: 0.1}
	for _, want := range []float64{0, 0} {
		if settingRows[i].step(&c, -1); c.Volume != want {
			t.Errorf("volume %v, want %v", c.Volume, want)
		}
	}
	if settingRows[i].step(&c, 1); c.Volume != 0.1 {
		t.Errorf("volume %v after a step up, want 0.1", c.Volume)
	}
}

func Test_SPCH_17_WaitingGameLineIsMuted(t *testing.T) {
	engConfig(t)
	p := testPed("94", 3)
	g := withFakeGame(t, snap(p))
	oldQueue := speechQ
	t.Cleanup(func() { speechQ = oldQueue })
	eventually(t, "the game runs", 5*time.Second, func() bool { return gameState() == "playing" })
	for volume, sent := range map[float64]bool{0: false, 0.5: true} {
		updateConfig(func(c *Config) { c.Volume, c.GameLines, c.TTSEngine, c.Subtitles = 0.5, "all", "off", true })
		g.mu.Lock()
		g.cmds = nil
		g.mu.Unlock()
		speechQ = make(chan *utterance, 1)
		if u := sayTone(p.ID, "Марко", "Yo, what's up.", "", NPC{ID: p.ID}); u.gameCtx == "" {
			t.Fatal("no recorded line was chosen")
		}
		close(speechQ)
		updateConfig(func(c *Config) { c.Volume = volume })
		start := time.Now()
		runSpeech()
		if took := time.Since(start); took < 2500*time.Millisecond {
			t.Errorf("volume %v: the line took %v", volume, took)
		}
		g.mu.Lock()
		played := slices.ContainsFunc(g.cmds, func(c string) bool { return strings.HasPrefix(c, "SAMPLE") })
		g.mu.Unlock()
		uiMu.Lock()
		shown := slices.ContainsFunc(subs, func(s subtitle) bool { return s.id == p.ID })
		subs = nil
		uiMu.Unlock()
		if played != sent || shown == sent {
			t.Errorf("volume %v: recording asked for %v, subtitle %v", volume, played, shown)
		}
	}
}

func Test_SPCH_17_NoSampleAtZero(t *testing.T) {
	engConfig(t)
	p := testPed("95", 3)
	withFakeGame(t, snap(p))
	eventually(t, "the game runs", 5*time.Second, func() bool { return gameState() == "playing" })
	last := lastAISpeech.Get()
	t.Cleanup(func() { lastAISpeech.Set(last) })
	lastAISpeech.Set(time.Now().Add(-time.Hour))
	for volume, want := range map[float64]bool{0: false, 0.5: true} {
		updateConfig(func(c *Config) { c.Volume = volume })
		if got := maySampleNow(p.ID); got != want {
			t.Errorf("volume %v: may ask for a sample %v, want %v", volume, got, want)
		}
	}
}

func Test_SPCH_17_NoBridgeLineAtZero(t *testing.T) {
	engConfig(t)
	p := testPed("96", 3)
	p.Rel = 4
	g := withFakeGame(t, snap(p))
	eventually(t, "the game runs", 5*time.Second, func() bool { return gameState() == "playing" })
	for volume, sent := range map[float64]bool{0: false, 0.5: true} {
		updateConfig(func(c *Config) { c.Volume, c.BridgeLines, c.TTSEngine = volume, true, "off" })
		g.mu.Lock()
		g.cmds = nil
		g.mu.Unlock()
		bridgeLine(NPC{Key: "pc:96"}, p, snap(p))
		barked := func() bool {
			g.mu.Lock()
			defer g.mu.Unlock()
			return slices.ContainsFunc(g.cmds, func(c string) bool { return strings.HasPrefix(c, "BARK") })
		}
		for end := time.Now().Add(time.Second); time.Now().Before(end) && !barked(); {
			time.Sleep(20 * time.Millisecond)
		}
		if barked() != sent {
			t.Errorf("volume %v: a game line asked for %v, want %v", volume, !sent, sent)
		}
	}
}
