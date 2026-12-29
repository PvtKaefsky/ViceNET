package main

import (
	"strings"
	"testing"
	"time"
)

// (2.2.59) situational awareness, scheduled hangouts, food places, gifts, standing near.

func sitReset() {
	sitMu.Lock()
	sits, sitSeq = nil, 0
	sitMu.Unlock()
}

func sitWorld(t *testing.T) (*Snapshot, Ped, Ped, Ped, NPC) {
	t.Helper()
	sitReset()
	br := Ped{ID: pid('S'), Human: true, HP: 200, X: 2, Y: 0, Follower: true, Mv: "still", MK: "0000000000005001"}
	g1 := Ped{ID: pid('T'), Human: true, HP: 200, X: 20, Y: 5, Male: true, Combat: true, Shoot: true, Tgt: "player", Armed: true, MK: "0000000000005002"}
	g2 := Ped{ID: pid('U'), Human: true, HP: 200, X: 22, Y: -4, Male: true, Combat: true, Shoot: true, Tgt: "player", Armed: true, MK: "0000000000005003"}
	s := snap(br, g1, g2)
	setWorld(s)
	observeNPCs(s)
	if _, err := persistNPC(br.ID, "test"); err != nil {
		t.Fatal(err)
	}
	withNPC(br.ID, func(n *NPC) { n.Name, n.Following = "Brittany Sullivan", true })
	if _, err := persistNPC(g1.ID, "test"); err != nil {
		t.Fatal(err)
	}
	withNPC(g1.ID, func(n *NPC) { n.Name = "Glen Harper" })
	time.Sleep(300 * time.Millisecond) // persistNPC's background enrichment finishes first
	bn, gn := npcSnapshot(br.ID), npcSnapshot(g1.ID)
	heardNameMu.Lock()
	if heardName[bn.Key] == nil {
		heardName[bn.Key] = map[string]time.Time{}
	}
	heardName[bn.Key][gn.Key] = time.Now() // she knows his name: he's still hostile
	heardNameMu.Unlock()
	return s, br, g1, g2, bn
}

func TestSituationAmbushEscape259(t *testing.T) {
	s, br, g1, _, bn := sitWorld(t)
	// a romantic moment first
	sitObserve(Event{ID: 1, Type: "hand_hold", Originator: "player", Target: br.ID, Text: playerName() + " took Brittany Sullivan's hand"})
	sitTick(s)
	sitMu.Lock()
	d := activeDangerLocked()
	if d == nil || d.Type != "ambush" {
		sitMu.Unlock()
		t.Fatalf("two people shooting at the player without cause: an ambush: %+v", d)
	}
	if d.Parts[g1.ID].Side != "B" || d.Parts[br.ID].Side != "A" || d.Parts["player"].Side != "A" {
		sitMu.Unlock()
		t.Fatalf("sides: %+v", d.Parts)
	}
	suspendOthersLocked(d)
	rom := sitByTypeLocked("romantic moment", false)
	if rom == nil || rom.Status != "suspended" || rom.SuspendedBy != d.ID {
		sitMu.Unlock()
		t.Fatalf("the romantic moment waits: %+v", rom)
	}
	sitMu.Unlock()
	// Glen's name is known, and he's still hostile; supportive lines don't go to him
	note := strings.Join(sitNote(bn), "\n")
	sitMu.Lock()
	gname := activeDangerLocked().Parts[g1.ID].Name
	sitMu.Unlock()
	if !strings.Contains(note, "HOSTILE") || !strings.Contains(note, gname) || !strings.Contains(note, "On your side") {
		t.Fatalf("Brittany's view: %s", note)
	}
	gf := firstWord(gname)
	to, line, ch := sitFixRecipient(br.ID, g1.ID, "Watch out, "+gf+"!")
	if !ch || to != "player" || strings.Contains(line, gf) {
		t.Fatalf("supportive line to an attacker: %s %q", to, line)
	}
	if to2, _, ch2 := sitFixRecipient(br.ID, g1.ID, "What the hell is wrong with you?"); ch2 || to2 != g1.ID {
		t.Fatal("a hostile line to the attacker stays his")
	}
	if _, l3, ch3 := sitFixRecipient(br.ID, "player", "Careful, "+gf+"!"); !ch3 || strings.Contains(l3, gf) {
		t.Fatalf("calling an attacker by name in a warning: %q", l3)
	}
	// in the car, driving off fast: an escape, and the danger isn't over
	s2 := snap(Ped{ID: br.ID, Human: true, HP: 200, Follower: true, Inpv: true, Veh: true}, Ped{ID: g1.ID, Human: true, HP: 200, X: 80})
	s2.Player.Veh, s2.Player.Speed = true, 25
	setWorld(s2)
	sitTick(s2)
	sitMu.Lock()
	if d.Phase != "escaping" || d.Status != "active" || !d.escaping {
		sitMu.Unlock()
		t.Fatalf("escaping: %s %s", d.Phase, d.Status)
	}
	sitMu.Unlock()
	note = strings.Join(sitNote(bn), "\n")
	if !strings.Contains(note, "trying to get away") || !strings.Contains(note, "don't tell him to stop or pull over") {
		t.Fatalf("the escape is understood: %s", note)
	}
	if !strings.Contains(note, "Police may come") || strings.Contains(note, "Police are after") {
		t.Fatalf("police likely, not confirmed: %s", note)
	}
	// a car of attackers shooting: the same situation, a chase
	s3 := snap(Ped{ID: br.ID, Human: true, HP: 200, Follower: true, Inpv: true, Veh: true},
		Ped{ID: pid('V'), Human: true, HP: 200, X: 30, Veh: true, Combat: true, Shoot: true, Tgt: "player", Armed: true})
	s3.Player.Veh, s3.Player.Speed = true, 30
	setWorld(s3)
	sitTick(s3)
	sitMu.Lock()
	if activeDangerLocked() != d || d.Phase != "hostile pursuit" {
		sitMu.Unlock()
		t.Fatalf("one situation, now a chase: %s", d.Phase)
	}
	n := len(sits)
	sitMu.Unlock()
	// hit someone unknown while getting away: never assumed an attacker
	s3b := *s3 // a new snapshot (the one in the world isn't changed under readers)
	s3b.Player.Chits = []CarHit{{N: 5, K: "p", ID: pid('W'), Hurt: true}}
	setWorld(&s3b)
	sitTick(&s3b)
	note = strings.Join(sitNote(bn), "\n")
	if !strings.Contains(note, "isn't known") {
		t.Fatalf("an unknown person hit: %s", note)
	}
	// someone far away who wasn't there knows nothing
	if len(sitNote(NPC{Key: "vn:nobody", Name: "Far Away"})) != 0 {
		t.Fatal("a person who wasn't there knows nothing")
	}
	// over: aftermath, then resolved, one memory, the romance back
	sitMu.Lock()
	d.ThreatAt = time.Now().Add(-40 * time.Second)
	sitMu.Unlock()
	s4 := snap(Ped{ID: br.ID, Human: true, HP: 200, Follower: true})
	setWorld(s4)
	sitTick(s4)
	sitMu.Lock()
	if d.Status != "aftermath" || rom.Status != "active" {
		sitMu.Unlock()
		t.Fatalf("aftermath: %s; romance %s", d.Status, rom.Status)
	}
	d.ThreatAt = time.Now().Add(-10 * time.Minute)
	sitMu.Unlock()
	before := len(npcSnapshot(br.ID).Memories)
	sitTick(s4)
	time.Sleep(200 * time.Millisecond)
	sitTick(s4)
	time.Sleep(200 * time.Millisecond)
	sitMu.Lock()
	if d.Status != "resolved" || len(sits) != n {
		sitMu.Unlock()
		t.Fatalf("resolved, no new situations: %s", d.Status)
	}
	sitMu.Unlock()
	after := npcSnapshot(br.ID).Memories
	if len(after) != before+1 || !strings.Contains(after[len(after)-1], d.ID) {
		t.Fatalf("one memory for the whole thing: %d -> %d %v", before, len(after), after)
	}
}

func TestSituationAbsorbsAndActions259(t *testing.T) {
	s, br, _, _, _ := sitWorld(t)
	sitTick(s)
	if !sitAbsorbs(Event{Type: "gunfire"}) {
		t.Fatal("a shot during an ambush isn't its own memory")
	}
	if sitAbsorbs(Event{Type: "dialogue"}) {
		t.Fatal("dialogue is")
	}
	if !sitInDanger(br.ID) {
		t.Fatal("in danger")
	}
	if adj, _ := sitActionAdjust(&ActionDef{Name: "CreateHangoutQuest", Category: "Social"}); adj >= 0 {
		t.Fatal("no hangout plans during an ambush")
	}
	mod := &ActionDef{Name: "SuppressingFire", File: ActionFile{Tags: []string{"combat"}}}
	if adj, _ := sitActionAdjust(mod); adj <= 0 {
		t.Fatal("a mod's combat action comes first")
	}
	// an outside mod's activity
	sitReset()
	sitObserve(Event{ID: 9, Type: "mod_event", Originator: "player", Data: map[string]any{"activity": "restaurant outing", "participantIds": []any{br.ID}}, Text: "ordered two drinks"})
	sitMu.Lock()
	st := sitByTypeLocked("restaurant outing", true)
	sitMu.Unlock()
	if st == nil || st.Parts[br.ID] == nil {
		t.Fatalf("a mod's activity is a situation: %+v", st)
	}
	sitObserve(Event{ID: 10, Type: "mod_event", Data: map[string]any{"activity": "restaurant outing", "phase": "completed", "outcome": "paid"}})
	if st.Status != "resolved" {
		t.Fatal("ended by the mod")
	}
}

func TestHangoutTimeParse259(t *testing.T) {
	cases := []struct {
		w    string
		h, m int
		want int
	}{
		{"9 PM", 20, 0, 60}, {"21:00", 20, 0, 60}, {"in an hour", 10, 0, 60}, {"in 2 hours", 10, 0, 120}, {"in half an hour", 10, 0, 30},
		{"tonight at 9", 18, 30, 150}, {"noon", 11, 0, 60}, {"7:30 am", 8, 0, 1410}, {"now", 3, 0, 0}, {"9", 20, 0, 60},
	}
	for _, c := range cases {
		got, ok := hangoutMinutesUntil(c.w, c.h, c.m)
		if !ok || got != c.want {
			t.Errorf("%q at %02d:%02d: %d (ok %v), want %d", c.w, c.h, c.m, got, ok, c.want)
		}
	}
	if _, ok := hangoutMinutesUntil("whenever", 10, 0); ok {
		t.Error("no time named")
	}
	if hgTimeInText("a few of us are getting drinks at 9 tonight, you coming?") == "" || hgTimeInText("wanna hang out?") != "" {
		t.Error("a time in a text")
	}
}

func TestFoodPlaces259(t *testing.T) {
	for _, c := range []struct {
		p    Place
		want string
	}{
		{Place{Name: "Cluckin' Bell", Category: "Food & Drink"}, "Fast Food"},
		{Place{Name: "Bean Machine", Category: "Food & Drink"}, "Cafes & Takeout"},
		{Place{Name: "Wild Goat Tavern", Category: "Food & Drink"}, "Bars"},
		{Place{Name: "Corked Wine Bank", Category: "Food & Drink"}, "Liquor Stores"},
		{Place{Name: "Chihuahua Hotdogs", Category: "Food & Drink"}, "Fast Food"},
		{Place{Name: "Xero Gas", Category: "Gas Stations"}, "Convenience Stores"},
		{Place{Name: "Capri Brasserie", Category: "Food & Drink"}, ""},
		{Place{Name: "Nail Bar", Category: "Food & Drink"}, ""},
		{Place{Name: "Vice Fine Art", Category: "Food & Drink"}, ""},
	} {
		if got := foodDrinkCatAuto(c.p); got != c.want {
			t.Errorf("%s: %q, want %q", c.p.Name, got, c.want)
		}
	}
}

func TestGiftNote259(t *testing.T) {
	giftMu.Lock()
	giftLog = nil
	giftMu.Unlock()
	noteGift("vn:kim", "Kim Thompson", "Vitamina", "handed")
	noteGift("vn:vy", "Vy Wu", "Vitamina", "handed")
	n := strings.Join(giftNote(NPC{Key: "vn:kim", Name: "Kim Thompson"}), "")
	if !strings.Contains(n, "You: ") || !strings.Contains(n, "you have it") || !strings.Contains(n, "Vy Wu got Vitamina") || !strings.Contains(n, "Never say you didn't get one") {
		t.Fatalf("Kim knows she got hers first: %s", n)
	}
	if notPlayerWords("*Jason just handed you X.* React to it") != true {
		t.Fatal("a trigger cue isn't the player's request")
	}
}

// §27 (10, 12): what kind of fight it is, from who started it
func TestSituationAttribution259(t *testing.T) {
	sitReset()
	pn := playerName()
	a := Ped{ID: pid('a'), Human: true, HP: 200, Combat: true, Tgt: "player"}
	b := Ped{ID: pid('b'), Human: true, HP: 200, Combat: true, Tgt: "player"}
	s := snap(a, b)
	old := lastPlayerShot
	lastPlayerShot = time.Time{}
	t.Cleanup(func() { lastPlayerShot = old })
	if ty, _ := sitAttackType(s, []Ped{a}, &sitBiz{ID: "biz1"}); ty != "business dispute" {
		t.Fatalf("a business visit turned violent: %s", ty)
	}
	if ty, _ := sitAttackType(s, []Ped{a}, nil); ty != "unprovoked attack" {
		t.Fatalf("one attacker, no cause: %s", ty)
	}
	if ty, _ := sitAttackType(s, []Ped{a, b}, nil); ty != "ambush" {
		t.Fatalf("several attackers, no cause: %s", ty)
	}
	a.Dmg = true // the player hit him first
	if ty, why := sitAttackType(s, []Ped{a, b}, nil); ty != "fight the player started" || !strings.Contains(why, pn) {
		t.Fatalf("the player started it: %s (%s)", ty, why)
	}
}

// §27 (11): a drink bought at a bar and handed over is a round, not a random object
func TestBoughtDrinkLinked259(t *testing.T) {
	giftMu.Lock()
	giftLog = nil
	giftBuyAt, giftBuyAt2 = time.Now(), "Tipsy Palms"
	giftMu.Unlock()
	p := Ped{ID: pid('k'), Human: true, HP: 200, X: 1}
	s := snap(p)
	setWorld(s)
	observeNPCs(s)
	giftFromEvent(Event{Type: "item_handed", Originator: "player", Target: p.ID, Data: map[string]any{"item": "Beer"}})
	giftFromEvent(Event{Type: "item_given", Originator: "player", Target: p.ID, Data: map[string]any{"item": "Beer"}})
	giftMu.Lock()
	n := len(giftLog)
	how := ""
	if n > 0 {
		how = giftLog[0].How
	}
	giftMu.Unlock()
	if n != 1 || !strings.HasPrefix(how, "bought:Tipsy Palms") {
		t.Fatalf("one hand-over, bought there: %d %q", n, how)
	}
}

// §27 (15, 18): small things make no situation; a new attack after the last one ended is a new situation
func TestSituationNewAndSmall259(t *testing.T) {
	s, br, _, _, _ := sitWorld(t)
	sitReset()
	sitObserve(Event{ID: 20, Type: "standing_close", Originator: br.ID, Target: "player", Text: "came up and is standing near"})
	sitObserve(Event{ID: 21, Type: "dialogue", Originator: br.ID, Text: "hi"})
	sitMu.Lock()
	n := len(sits)
	sitMu.Unlock()
	if n != 0 {
		t.Fatal("a greeting or standing near is no situation")
	}
	sitTick(s)
	sitMu.Lock()
	d1 := activeDangerLocked()
	if d1 == nil {
		sitMu.Unlock()
		t.Fatal("the attack is one")
	}
	id1 := d1.ID
	d1.ThreatAt = time.Now().Add(-20 * time.Minute)
	sitMu.Unlock()
	calm := snap(Ped{ID: br.ID, Human: true, HP: 200, Follower: true})
	setWorld(calm)
	sitTick(calm)
	sitTick(calm)
	setWorld(s)
	sitTick(s)
	sitMu.Lock()
	d2 := activeDangerLocked()
	sitMu.Unlock()
	if d2 == nil || d2.ID == id1 {
		t.Fatalf("a new attack later is its own situation: %v", d2)
	}
}
