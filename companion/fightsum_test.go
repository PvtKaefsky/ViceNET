package main

import (
	"strings"
	"testing"
	"time"
)

func TestFightSummaryAccount(t *testing.T) {
	b := &fsBattle{ID: 1, Start: time.Now().Add(-40 * time.Second), End: time.Now().Add(-5 * time.Second), Where: "Little Havana",
		Parts: map[string]*fsPart{}, Witness: map[string]bool{"w": true}}
	b.Parts["player"] = &fsPart{ID: "player", Name: "Jason", Side: "you", HP0: 200, HPMin: 150, Hurt: 2, HurtBy: map[string]int{"t": 2}, Dealt: map[string]int{}}
	b.Parts["d"] = &fsPart{ID: "d", Name: "Dex Moore", Side: "you", HP0: 200, HPMin: 200, HurtBy: map[string]int{}, Dealt: map[string]int{"t": 3}, Kills: nil}
	b.Parts["t"] = &fsPart{ID: "t", Name: "Todd Price", Side: "them", HP0: 200, HPMin: 110, Hurt: 3, HurtBy: map[string]int{"d": 3}, Dealt: map[string]int{}, Down: true, DownBy: "d"}
	a := fsAccount(b, "d", false)
	for _, want := range []string{"You were in it, on " + playerName() + "'s side", "Todd Price was knocked out by you", "You weren't hurt", strings.ToUpper(playerName()[:1]) + playerName()[1:] + " was hurt (by Todd Price)", "don't deny"} {
		if !strings.Contains(a, want) {
			t.Fatalf("missing %q in %q", want, a)
		}
	}
	w := fsAccount(b, "w", true)
	if !strings.Contains(w, "You saw a fight") || strings.Contains(w, "don't deny") {
		t.Fatalf("witness: %q", w)
	}
	if fsHurtWord(b.Parts["t"]) != "knocked out" {
		t.Fatal("down counts as knocked out")
	}
}

func TestFightSummaryTracksABattle(t *testing.T) {
	p := fsPlugin()
	cfgMu.Lock()
	if cfg.Plugins == nil {
		cfg.Plugins = map[string]PluginState{}
	}
	cfg.Plugins["fightsum"] = PluginState{Enabled: true, Settings: map[string]any{"grace_s": 3.0, "merge_s": 0.0}}
	cfgMu.Unlock()
	fsMu.Lock()
	fsCur, fsDone = nil, nil
	fsMu.Unlock()
	comp := Ped{ID: strings.Repeat("c", 32), X: 2, Human: true, HP: 200, Follower: true, Combat: true, Shoot: true, Tgt: strings.Repeat("e", 32)}
	foe := Ped{ID: strings.Repeat("e", 32), X: 10, Human: true, HP: 200, Combat: true, Shoot: true, Tgt: "player"}
	setWorld(snap(comp, foe))
	fsTick(p)
	foe.HP = 120
	setWorld(snap(comp, foe))
	fsTick(p)
	foe.Dead, foe.HP, foe.Combat, foe.Shoot = true, 0, false, false
	comp.Shoot, comp.Combat = false, true // the game's flag lingers over the dead one
	setWorld(snap(comp, foe))
	fsTick(p)
	time.Sleep(3200 * time.Millisecond)
	fsTick(p)
	fsMu.Lock()
	cur, done := fsCur, append([]*fsBattle(nil), fsDone...)
	fsMu.Unlock()
	if cur != nil || len(done) != 1 {
		t.Fatalf("the fight should be over: cur %v done %d", cur != nil, len(done))
	}
	b := done[0]
	e := b.Parts[foe.ID]
	if e == nil || !e.Dead || e.KilledBy != comp.ID || e.Hurt == 0 || b.Parts[comp.ID] == nil || b.Parts[comp.ID].Side != "you" || e.Side != "them" {
		t.Fatalf("%+v %+v", e, b.Parts[comp.ID])
	}
	if !fsCovers(Event{Type: "gunfire", Time: b.Start.Add(time.Second)}, comp.ID) {
		t.Fatal("the fight's gunfire should be folded for someone in it")
	}
}
