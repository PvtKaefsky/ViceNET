package main

import (
	"fmt"
	"strings"
	"testing"
)

const (
	vkCross    = 0xC3
	vkR1       = 0xC7
	vkL1       = 0xC8
	vkTriangle = 0xC6
	l1Triangle = 131270
	r1Triangle = vkTriangle | 1<<(12+vkR1-0xC3)
)

func withKeys(t *testing.T, f func(c *Config)) {
	t.Helper()
	old := C()
	updateConfig(f)
	t.Cleanup(func() {
		updateConfig(func(c *Config) {
			c.KeyMenu, c.KeyTalk, c.KeyPTT, c.KeyPhone, c.KeyContinue, c.KeyGameMenu, c.KeyNPCTalk =
				old.KeyMenu, old.KeyTalk, old.KeyPTT, old.KeyPhone, old.KeyContinue, old.KeyGameMenu, old.KeyNPCTalk
		})
		closeMenu()
		pttHeld = false
		padHeld = 0
	})
}

func pad(vk int, down bool) {
	handleGameLine([]byte(fmt.Sprintf(`{"t":"key","vk":%d,"down":%v}`, vk, down)))
}

func phoneShown() bool {
	uiMu.Lock()
	defer uiMu.Unlock()
	return menuOpen && isPhonePage(cur())
}

func drainCmds() {
	for {
		select {
		case <-cmdCh:
		default:
			return
		}
	}
}

func sentField(t *testing.T, cmd string, i int) string {
	t.Helper()
	for {
		select {
		case s := <-cmdCh:
			f := strings.Split(s, "\t")
			if f[0] == cmd {
				return strings.Split(f[1], ",")[i]
			}
		default:
			t.Fatalf("no %s command sent", cmd)
			return ""
		}
	}
}

func Test_PAD_1_ButtonNames(t *testing.T) {
	want := []string{"Cross / A", "Circle / B", "Square / X", "Triangle / Y", "R1 / RB", "L1 / LB", "L2 / LT", "R2 / RT",
		"D-pad Up", "D-pad Down", "D-pad Left", "D-pad Right", "Options / Menu", "Create / View", "L3 / LS", "R3 / RS"}
	for i, w := range want {
		if got := keyName(0xC3 + i); got != w {
			t.Errorf("keyName(0x%02X) = %q, want %q", 0xC3+i, got, w)
		}
	}
}

func Test_PAD_2_TrianglePushToTalk(t *testing.T) {
	withKeys(t, func(c *Config) { c.KeyPTT = vkTriangle })
	pad(vkTriangle, true)
	if !pttHeld {
		t.Fatal("recording did not start on the Triangle press")
	}
	pad(vkTriangle, false)
	if pttHeld {
		t.Fatal("recording did not stop on the Triangle release")
	}
}

func Test_PAD_3_CycleReachesTriangle(t *testing.T) {
	v := 0x22
	for i := 0; i <= len(bindKeys); i++ {
		if v == vkTriangle {
			return
		}
		v = cycleKey(v, 1, false)
	}
	t.Fatal("cycleKey never reached 0xC6")
}

func Test_PAD_4_KeysCarryTriangle(t *testing.T) {
	withKeys(t, func(c *Config) { c.KeyPTT = vkTriangle })
	drainCmds()
	sendGameSettings()
	if got := sentField(t, "KEYS", 2); got != "198" {
		t.Fatalf("KEYS push-to-talk field = %q, want 198", got)
	}
}

func Test_PAD_5_CombinationSaved(t *testing.T) {
	withKeys(t, func(c *Config) { c.KeyPhone = l1Triangle })
	loadConfig(baseDir)
	if got := C().KeyPhone; got != 131270 {
		t.Fatalf("key_phone after reload = %d, want 131270", got)
	}
	if got := keyName(C().KeyPhone); got != "L1 + Triangle / LB + Y" {
		t.Fatalf("keyName = %q", got)
	}
}

func Test_PAD_6_CombinationBeatsItsLastButton(t *testing.T) {
	withKeys(t, func(c *Config) { c.KeyPhone, c.KeyPTT = l1Triangle, vkTriangle })
	pad(vkL1, true)
	pad(vkTriangle, true)
	if !phoneShown() {
		t.Fatal("L1 + Triangle did not open the phone")
	}
	if pttHeld {
		t.Fatal("L1 + Triangle also started push-to-talk")
	}
}

func Test_PAD_7_TriangleAlone(t *testing.T) {
	withKeys(t, func(c *Config) { c.KeyPhone, c.KeyPTT = l1Triangle, vkTriangle })
	pad(vkTriangle, true)
	if !pttHeld {
		t.Fatal("Triangle alone did not start push-to-talk")
	}
	if phoneShown() {
		t.Fatal("Triangle alone opened the phone")
	}
	if keyIs(vkTriangle, l1Triangle) {
		t.Fatal("Triangle alone matched L1 + Triangle")
	}
}

func Test_PAD_8_ExtraHeldButton(t *testing.T) {
	withKeys(t, func(c *Config) { c.KeyPhone = l1Triangle })
	pad(vkL1, true)
	pad(vkR1, true)
	pad(vkTriangle, true)
	if !phoneShown() {
		t.Fatal("L1 + R1 + Triangle did not fire L1 + Triangle")
	}
}

func Test_PAD_9_HeldButtonReleasedFirst(t *testing.T) {
	withKeys(t, func(c *Config) { c.KeyPTT = l1Triangle })
	pad(vkL1, true)
	pad(vkTriangle, true)
	pad(vkL1, false)
	if !pttHeld {
		t.Fatal("recording stopped when L1 was released")
	}
	padTrack(vkTriangle, false)
	if !keyIs(vkTriangle, l1Triangle) {
		t.Fatal("the release of Triangle does not end L1 + Triangle")
	}
	pad(vkTriangle, false)
	if pttHeld {
		t.Fatal("recording did not stop when Triangle was released")
	}
}

func Test_PAD_10_NoControllerReported(t *testing.T) {
	handleGameLine([]byte(`{"t":"app_bridge","kit":true,"phone":true,"hud":true,"aud":false,"pad":true}`))
	handleGameLine([]byte(`{"t":"app_bridge","kit":true,"phone":true,"hud":true,"aud":false,"pad":false}`))
	if reported, on := padState(); !reported || on {
		t.Fatalf("pad state = reported %v, on %v; want reported and off", reported, on)
	}
	logMu.Lock()
	last := strings.Join(logTail, "\n")
	logMu.Unlock()
	if !strings.Contains(last, "VISE reads no controller") {
		t.Fatal("no log line says that VISE reads no controller")
	}
}

func Test_PAD_11_HintNamesButton(t *testing.T) {
	withKeys(t, func(c *Config) { c.KeyPTT = vkTriangle })
	for _, l := range helpLines(C()) {
		if strings.HasPrefix(l.s, "Hold ") {
			if !strings.Contains(l.s, "Triangle / Y") {
				t.Fatalf("hint %q does not name Triangle / Y", l.s)
			}
			return
		}
	}
	t.Fatal("no push-to-talk hint")
}

func Test_PAD_12_TalkKeyCombination(t *testing.T) {
	withKeys(t, func(c *Config) { c.KeyNPCTalk = l1Triangle })
	drainCmds()
	sendGameSettings()
	if got := sentField(t, "NPCKEY", 0); got != "198" {
		t.Fatalf("NPCKEY = %q, want 198", got)
	}
}

func Test_PAD_13_TiedCombinationsBothMatch(t *testing.T) {
	withKeys(t, func(c *Config) { c.KeyPhone, c.KeyPTT = l1Triangle, r1Triangle })
	padTrack(vkL1, true)
	padTrack(vkR1, true)
	padTrack(vkTriangle, true)
	if !keyIs(vkTriangle, l1Triangle) || !keyIs(vkTriangle, r1Triangle) {
		t.Fatal("two combinations with the same count did not both match")
	}
}

func Test_PAD_14_KeyboardModifiersUnchanged(t *testing.T) {
	const bind = 0x34E
	padTrack('N', true)
	defer func() { keyMods = 0 }()
	keyMods = modCtrl | modShift
	if !keyIs('N', bind) {
		t.Fatal("N with Ctrl and Shift did not match Ctrl+Shift+N")
	}
	keyMods = 0
	if keyIs('N', bind) {
		t.Fatal("N alone matched Ctrl+Shift+N")
	}
	if got := keyName(bind); got != "Ctrl+Shift+N" {
		t.Fatalf("keyName = %q", got)
	}
}

func TestIsPad(t *testing.T) {
	if isPad(0x4E) || isPad(0x34E) || !isPad(vkCross) || !isPad(l1Triangle) {
		t.Fatal("isPad")
	}
}
