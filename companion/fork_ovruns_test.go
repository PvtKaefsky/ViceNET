package main

import (
	"strings"
	"testing"
)

func withBottom(t *testing.T) {
	t.Helper()
	withLanguage(t, "en", map[string]string{})
	updateConfig(func(c *Config) { c.SubtitleMode = "bottom"; c.Subtitles = true })
	t.Cleanup(func() { uiMu.Lock(); subs = nil; uiMu.Unlock() })
}

func bottomSub(t *testing.T, who, text, vol string) string {
	t.Helper()
	uiMu.Lock()
	subs = nil
	uiMu.Unlock()
	showSubtitleV("", who, text, 0, vol)
	return render()
}

func Test_SUBNAME_1_OneItemWithNameRun(t *testing.T) {
	withBottom(t)
	out := bottomSub(t, "Dustin", "Hey there", "")
	run := "\x035DE0C9FFDustin:\x04 Hey there\n"
	if !strings.Contains(out, "\t000000A8\t1\t"+run) || !strings.Contains(out, "T\t0.5000\t") || strings.Count(out, run) != 2 {
		t.Fatalf("no centred item with its shadow: %q", out)
	}
}

func Test_SUBNAME_2_NameColour(t *testing.T) {
	withBottom(t)
	for _, c := range []struct{ who, text, vol, col string }{
		{"You", "Hi", "", "F2C14EFF"},
		{"Dustin", "Get back!", "shout", "FF8A1EFF"},
		{"Dustin", "*shrugs*", "", "F7B2D2FF"},
	} {
		if out := bottomSub(t, c.who, c.text, c.vol); !strings.Contains(out, "\x03"+c.col+c.who+":\x04") {
			t.Errorf("%s %q: want %s in %q", c.who, c.text, c.col, out)
		}
	}
	p := ovSplit("\x035DE0C9FFA*b*:\x04 *rp* x", func(rune) bool { return false })
	if len(p) != 4 || string(p[0].rs) != "A*b*:" || !p[0].name || p[1].rp || !p[2].rp || string(p[2].rs) != "rp" {
		t.Errorf("runs %+v", p)
	}
}

func layoutOf(item string) ([]ovPiece, []int, []int32) {
	p := ovSplit(item, isEmojiTest)
	w := make([]int32, len(p))
	for i := range p {
		w[i] = int32(len(p[i].rs) * 7)
	}
	xs := ovPlace(640, 1, w)
	return p, xs, w
}

func isEmojiTest(r rune) bool { return r >= 0x1F000 }

func Test_SUBNAME_3_OverlayLayout(t *testing.T) {
	for _, item := range []string{"\x035DE0C9FFDustin:\x04 Hey there", "\x035DE0C9FFРэй Рейес (про себя):\x04 Привет, *машет* друг"} {
		p, xs, w := layoutOf(item)
		if !p[0].name || p[0].col != 0x5DE0C9FF || xs[1] != xs[0]+int(w[0]) {
			t.Errorf("%q: runs %+v at %v widths %v", item, p, xs, w)
		}
		var tw int32
		for _, x := range w {
			tw += x
		}
		if xs[0] != 640-int(tw)/2 {
			t.Errorf("%q: not centred, starts at %d", item, xs[0])
		}
	}
}

func Test_SUBNAME_5_DarkPass(t *testing.T) {
	name := ovPiece{name: true, col: 0x5DE0C9FF}
	if r, g, b := ovPieceRGB(name, 0x000000A8); r|g|b != 0 {
		t.Errorf("shadow pass: %02X%02X%02X", r, g, b)
	}
	if r, g, b := ovPieceRGB(name, 0xF2F2F2FF); r != 0x5D || g != 0xE0 || b != 0xC9 {
		t.Errorf("text pass: %02X%02X%02X", r, g, b)
	}
}
