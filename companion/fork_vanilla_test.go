package main

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func Test_VANILLA_1_EveryPlaceholderHasEntry(t *testing.T) {
	n := 0
	for _, desc := range speechContexts {
		n++
		if _, ok := forkRu[i18nNum.ReplaceAllString(desc, "#")]; !ok {
			t.Errorf("no dictionary entry for %q", desc)
		}
	}
	if n != 485 {
		t.Errorf("%d placeholder keys", n)
	}
}

func Test_VANILLA_2_PlaceholderInRussian(t *testing.T) {
	withNames(t, "ru")
	updateConfig(func(c *Config) {
		c.LogVanillaSpeech, c.OverheadVanilla, c.SubtitleMode, c.Subtitles, c.TranscribeVanilla = true, true, "bottom", true, false
	})
	uiMu.Lock()
	subs = nil
	uiMu.Unlock()
	onVanillaSpeech("vn-test-1", joaat("GENERIC_HI"), false)
	want := "(" + forkRu["says hi"] + ")"
	uiMu.Lock()
	text := ""
	if len(subs) > 0 {
		text = subs[0].text
	}
	uiMu.Unlock()
	closeMenu()
	if text != want || !strings.Contains(render(), want) {
		t.Errorf("placeholder %q, want %q", text, want)
	}
}

func Test_VANILLA_3_RealWordsAsTheyAre(t *testing.T) {
	withNames(t, "ru")
	updateConfig(func(c *Config) { c.SubtitleMode, c.Subtitles = "bottom", true })
	vanMu.Lock()
	delete(recentVan, "hey, how's it going")
	vanMu.Unlock()
	words, why := vanillaWords("vn-test-3", "Hey, how's it going?", nil)
	if why != "" || words != "Hey, how's it going?" {
		t.Fatalf("%q %q", words, why)
	}
	showSubtitleFor("vn-test-3", "Dustin", "("+forkRu["says hi"]+")", 0xBFBFBFFF)
	showSubtitleFor("vn-test-3", "Dustin", words, 0)
	closeMenu()
	if out := render(); !strings.Contains(out, words) || strings.Contains(out, forkRu["says hi"]) {
		t.Errorf("%s", out)
	}
}

func lastLog() string {
	logMu.Lock()
	defer logMu.Unlock()
	return logTail[len(logTail)-1]
}

func Test_VANILLA_4_EachDropLogsItsReason(t *testing.T) {
	withNames(t, "en")
	p := vanillaPending{speaker: "Dustin", ctx: "GENERIC_HI", at: time.Now()}
	check := func(why string) {
		t.Helper()
		if l := lastLog(); !strings.HasSuffix(l, "game line not written down: "+npcName(p.speaker)+" [GENERIC_HI]: "+why) {
			t.Errorf("log line %q, want reason %q", l, why)
		}
	}
	updateConfig(func(c *Config) {
		c.LogVanillaSpeech, c.OverheadVanilla, c.TranscribeVanilla, c.STTProvider = true, false, false, "groq"
		c.GameSpeechRecognitionMode = "legacy_stt"
	})
	onVanillaSpeech("vn-test-4", joaat("GENERIC_HI"), false)
	if l := lastLog(); !strings.Contains(l, "[GENERIC_HI]: speech-to-text off") {
		t.Errorf("log line %q", l)
	}
	vanillaPend("vn-test-4", p)
	vanillaPend("vn-test-4", p)
	check("replaced by a newer line")
	vanillaUnheard("vn-test-4", "")
	old := p
	old.at = time.Now().Add(-21 * time.Second)
	harvMu.Lock()
	harvActive["vn-test-4"] = &harvestTrack{start: old.at}
	harvMu.Unlock()
	vanillaPend("vn-test-4", old)
	flushVanillaPending()
	check("no end within 20 s")
	harvMu.Lock()
	delete(harvActive, "vn-test-4")
	harvMu.Unlock()
	vanillaPend("vn-test-4", old)
	flushVanillaPending()
	check("not written within 20 s")
	yes := func() bool { return true }
	no := func() bool { return false }
	_, sttErr := vanillaWords("vn-test-4", "", errors.New("timeout"))
	_, noise := vanillaWords("vn-test-4", "Thanks for watching!", nil)
	for _, c := range []struct{ got, want string }{
		{vanillaCheckWhy(300*time.Millisecond, time.Minute, yes, yes), "too short (0.3 s)"},
		{vanillaCheckWhy(16*time.Second, time.Minute, yes, yes), "too long (16.0 s)"},
		{vanillaCheckWhy(2*time.Second, 2*time.Second, yes, yes), "an AI voice was playing"},
		{vanillaCheckWhy(2*time.Second, time.Minute, no, yes), "too far"},
		{vanillaCheckWhy(2*time.Second, time.Minute, yes, no), "three lines already being written down"},
		{vanillaCheckWhy(2*time.Second, time.Minute, yes, yes), ""},
		{vanillaClipWhy(nil), "no audio captured"},
		{vanillaClipWhy(&PCM{Data: []int16{100, -100}}), "too quiet (level 100)"},
		{vanillaClipWhy(&PCM{Data: []int16{3000, -3000}}), ""},
		{sttErr, "speech-to-text error: timeout"},
		{noise, "taken as noise"},
	} {
		if c.got != c.want {
			t.Errorf("reason %q, want %q", c.got, c.want)
			continue
		}
		if c.want == "" {
			continue
		}
		vanillaPend("vn-test-4", p)
		vanillaUnheard("vn-test-4", c.got)
		check(c.want)
	}
	mode := func(m string) { updateConfig(func(c *Config) { c.GameSpeechRecognitionMode = m }) }
	mode("off")
	onVanillaSpeech("vn-test-4", joaat("GENERIC_HI"), false)
	if l := lastLog(); !strings.Contains(l, "[GENERIC_HI]: speech-to-text off") {
		t.Errorf("mode off: log line %q", l)
	}
	harvMu.Lock()
	harvActive["vn-test-4"] = &harvestTrack{start: time.Now().Add(-2 * time.Second)}
	harvMu.Unlock()
	vanillaPend("vn-test-4", p)
	harvestEnd("vn-test-4")
	check("speech-to-text off")
	for _, m := range []string{"native", "hybrid"} {
		mode(m)
		logf("marker %s", m)
		vanillaPend("vn-test-4", p)
		vanillaUnheard("vn-test-4", "too far")
		if l := lastLog(); !strings.HasSuffix(l, "marker "+m) {
			t.Errorf("mode %s: log line %q", m, l)
		}
	}
}

func Test_VANILLA_4_TheClipIsAskedAfterTheChecks(t *testing.T) {
	withNames(t, "en")
	yes := func() bool { return true }
	for _, c := range []struct {
		mode          string
		wanted, clip  bool
		d             time.Duration
		want          string
		asked, slotUp bool
	}{
		{"legacy_stt", true, true, 5 * time.Second, "", true, true},
		{"legacy_stt", true, true, 300 * time.Millisecond, "too short (0.3 s)", false, false},
		{"legacy_stt", false, true, 5 * time.Second, "speech-to-text off", false, false},
		{"off", true, false, 5 * time.Second, "speech-to-text off", true, false},
		{"hybrid", true, false, 5 * time.Second, "the game's own words are read", true, false},
		{"native", false, true, 5 * time.Second, "the game's own words are read", false, false},
	} {
		updateConfig(func(x *Config) { x.LogVanillaSpeech, x.GameSpeechRecognitionMode = true, c.mode })
		asked, slotUp := false, false
		got := vanillaTextWhy(c.wanted, c.d, time.Minute, yes, func() bool { asked = true; return c.clip }, func() bool { slotUp = true; return true })
		if got != c.want || asked != c.asked || slotUp != c.slotUp {
			t.Errorf("%s wanted %v clip %v %v: %q, asked %v, slot %v", c.mode, c.wanted, c.clip, c.d, got, asked, slotUp)
		}
	}
}

func Test_VANILLA_5_FirstFailingCheck(t *testing.T) {
	slotTaken := false
	slot := func() bool { slotTaken = true; return true }
	if got := vanillaCheckWhy(300*time.Millisecond, 0, func() bool { return false }, slot); got != "too short (0.3 s)" || slotTaken {
		t.Errorf("%q, slot taken %v", got, slotTaken)
	}
	if got := vanillaCheckWhy(5*time.Second, time.Minute, func() bool { return false }, slot); got != "too far" || slotTaken {
		t.Errorf("%q, slot taken %v", got, slotTaken)
	}
}
