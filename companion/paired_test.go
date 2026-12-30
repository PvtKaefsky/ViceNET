package main

import (
	"strings"
	"testing"
	"time"
)

// two-person animations are for adults only
func TestPairedAgeOK(t *testing.T) {
	npcMu.Lock()
	for id, age := range map[string]int{"pair-17": 17, "pair-18": 18, "pair-30": 30} {
		npcs[id] = &NPC{ID: id, Key: id, Name: id, Age: age}
	}
	npcMu.Unlock()
	defer func() {
		npcMu.Lock()
		defer npcMu.Unlock()
		for _, id := range []string{"pair-17", "pair-18", "pair-30"} {
			delete(npcs, id)
		}
	}()
	for id, want := range map[string]bool{"player": true, "pair-17": false, "pair-18": true, "pair-30": true, "pair-nobody": false} {
		if got := pairedAgeOK(id) == ""; got != want {
			t.Errorf("%s: allowed %v, want %v (%s)", id, got, want, pairedAgeOK(id))
		}
	}
}

// the names reach the list the AI reads, and the words people use find the right one
func TestPairedOffered(t *testing.T) {
	old := C().PairedAnims
	updateConfig(func(c *Config) {
		c.PairedAnims = "hug | d | a | d | b\nkiss on the cheek | d | a | d | b\nkiss | d | a | d | b\npassionate kiss | d | a | d | b\nlong kiss | d | a | d | b | 0.59 | 0.05 | 180 | 0 | 0 | a2 | b2"
	})
	const key = "pairedanimwithplayer"
	paMu.Lock()
	have, known, asked := paHave, paKnown, paAsked
	paHave, paKnown, paAsked = map[uint32]bool{joaat("d"): true}, true, time.Now()
	paMu.Unlock()
	regMu.Lock()
	was, had := registry[key]
	if registry == nil {
		registry = map[string]*ActionDef{}
	}
	registry[key] = &ActionDef{Name: "PairedAnimWithPlayer", Params: `{"anim": "which one (the list in the description)"}`}
	regMu.Unlock()
	defer func() {
		updateConfig(func(c *Config) { c.PairedAnims = old })
		paMu.Lock()
		paHave, paKnown, paAsked = have, known, asked
		paMu.Unlock()
		regMu.Lock()
		if delete(registry, key); had {
			registry[key] = was
		}
		regMu.Unlock()
	}()
	offerPaired(pairedNames())
	if l := actionListText([]*ActionDef{actionByName("PairedAnimWithPlayer")}); !strings.Contains(l, "one of: hug, kiss on the cheek, kiss, passionate kiss, long kiss (") {
		t.Errorf("the AI reads: %s", l)
	}
	if a, _ := findPaired("long kiss"); a.ThenA != "a2" || a.ThenB != "b2" {
		t.Errorf("goes on with %q / %q", a.ThenA, a.ThenB)
	}
	if a, _ := findPaired("kiss"); a.ThenA != "" {
		t.Errorf("a plain kiss goes on with %q", a.ThenA)
	}
	for say, want := range map[string]string{"kiss": "kiss", "Passionate Kiss": "passionate kiss", "a passionate kiss": "passionate kiss",
		"deep kiss": "passionate kiss", "kiss on the cheek": "kiss on the cheek", "cheek": "kiss on the cheek", "long kiss": "long kiss", "a long deep kiss": "long kiss", "make out": "long kiss", "hug": "hug", "a kiss": "kiss"} {
		if a, ok := findPaired(say); !ok || a.Name != want {
			t.Errorf("%q gives %q, want %q", say, a.Name, want)
		}
	}
}

// a kiss written only in words: both the player's line and their own beat have to do it
func TestPairedFromLine(t *testing.T) {
	for _, c := range []struct{ you, they, want string }{
		{"*I pull her into a deep kiss*", "*goes up on her toes into it, kissin' him back slow an' deep till she finally breaks off* Mm. Okay, damn. *smoothes his collar down*", "passionate kiss"},
		{"One more kiss", "*kisses him quick* There.", "kiss"},
		{"Gimme a real long kiss", "*kisses him, hand at the back of his neck*", "long kiss"},
		{"*I kiss her on the cheek*", "*smiles, kisses him back*", "kiss on the cheek"},
		{"come here, gimme a hug", "*hugs him tight* Missed you.", "hug"},
		{"*I pull her into a deep kiss*", "*turns her face away before he can kiss her* Not here.", ""},
		{"*I kiss her*", "*doesn't kiss him back*", ""},
		{"kiss me", "Kiss you? In front of all these folks?", ""},
		{"nice weather", "*kisses her fingers at the food*", ""},
	} {
		if got := pairedFromLine(c.you, c.they); got != c.want {
			t.Errorf("%q / %q gives %q, want %q", c.you, c.they, got, c.want)
		}
	}
}

// a question that can't be sent doesn't use up the wait, and an empty answer isn't an answer
func TestPairedAskedOnlyWhenSent(t *testing.T) {
	paMu.Lock()
	have, known, asked := paHave, paKnown, paAsked
	paHave, paKnown, paAsked = map[uint32]bool{}, false, time.Time{}
	paMu.Unlock()
	defer func() {
		paMu.Lock()
		paHave, paKnown, paAsked = have, known, asked
		paMu.Unlock()
	}()
	if gameActive() {
		t.Skip("a game is running")
	}
	pairedAvailable()
	onAnimDicts([]byte(`{"t":"animdicts","have":[]}`))
	paMu.Lock()
	defer paMu.Unlock()
	if !paAsked.IsZero() || paKnown {
		t.Errorf("asked %v, known %v", paAsked, paKnown)
	}
}

// an animation that didn't play isn't told to the AI as done
func TestPairedFailedNoted(t *testing.T) {
	prm := map[string]string{"anim": "kiss"}
	if pairedFailed(prm, "too far") != "" || prm["_failed"] != "too far" {
		t.Errorf("params %v", prm)
	}
}

func TestKissFaces(t *testing.T) {
	for n, want := range map[string]int{"kiss": 1, "passionate kiss": 2, "long kiss": 2, "kiss on the cheek": 0, "hug": 0} {
		if got := kissFaces(n); got != want {
			t.Errorf("%s: %d, want %d", n, got, want)
		}
	}
}

// the three wrong lines of the 2.1.16 catalog are put right once; a list of your own stays yours
func TestFixPairedList(t *testing.T) {
	old := "# mine\n" + stalePaired["hug"] + "\n" + stalePaired["kiss"] + "\nslap | x | y | x | z\n" + stalePaired["handshake"]
	got := fixPairedList(old)
	for _, n := range []string{"hug", "kiss", "dap up", "long kiss", "fist bump"} {
		if strings.Count("\n"+got, "\n"+n+" | ") != 1 {
			t.Errorf("%s: %s", n, got)
		}
	}
	if strings.Contains(got, "0x2534f4cb") || !strings.Contains(got, "slap | x | y") || !strings.HasPrefix(got, "# mine") {
		t.Errorf("fixed: %s", got)
	}
	if again := fixPairedList(got); again != got {
		t.Errorf("a second time changes it: %s", again)
	}
	mine := "hug | a | b | a | c | 1 | 0 | 180 | 0 | 0"
	if got := fixPairedList(mine); got != mine {
		t.Errorf("yours: %s", got)
	}
}

// the gang greeting is called a dap: as it came it is renamed once, a line of your own stays, the default has it
func TestDapUpName(t *testing.T) {
	cur := "hug | a | b | a | c | 1 | 0 | 180 | 0 | 0\n" + handshakeDap
	got := dapUpName(cur)
	if !strings.Contains(got, "\ndap up | scripted@non_interactive_events@gang@greet_handshake") || strings.Contains(got, "\nhandshake |") {
		t.Errorf("not renamed: %s", got)
	}
	if again := dapUpName(got); again != got {
		t.Errorf("a second time changes it: %s", again)
	}
	mine := strings.Replace(handshakeDap, "| 0.46 |", "| 0.50 |", 1)
	if dapUpName(mine) != mine {
		t.Error("a changed line is the user's own")
	}
	if !strings.Contains(defaultPairedAnims, "\ndap up | ") || strings.Contains(defaultPairedAnims, "\nhandshake | scripted") {
		t.Error("the default list still calls it a handshake")
	}
}
