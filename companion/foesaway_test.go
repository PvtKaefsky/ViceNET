package main

import (
	"strings"
	"testing"
	"time"
)

func TestFoesOnUs(t *testing.T) {
	d := Ped{ID: "fo-drv", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, Follower: true}
	s := snap(d)
	s.Player.Veh = true
	foe := Ped{ID: "fo-foe", Human: true, HP: 200, X: 60, Combat: true, Armed: true, Tgt: "player"}
	on := func(p Ped) bool { s.Peds = append(s.Peds[:1:1], p); return len(foesOnUs(s)) == 1 }
	for what, f := range map[string]func(*Ped){
		"a gun, 60 m off": func(p *Ped) {}, "in a car": func(p *Ped) { p.Armed, p.Veh = false, true },
		"fists, right here": func(p *Ped) { p.Armed, p.X = false, 5 }, "after the driver": func(p *Ped) { p.Tgt = d.ID },
	} {
		p := foe
		f(&p)
		if !on(p) {
			t.Error(what)
		}
	}
	for what, f := range map[string]func(*Ped){
		"fists, 60 m off": func(p *Ped) { p.Armed = false }, "somebody else's fight": func(p *Ped) { p.Tgt = "other" }, "dead": func(p *Ped) { p.Dead = true },
		"running away": func(p *Ped) { p.Flee = true }, "too far": func(p *Ped) { p.X = 400 }, "yours": func(p *Ped) { p.Guard = true },
		"not fighting": func(p *Ped) { p.Combat = false }, "no target": func(p *Ped) { p.Tgt = "" },
	} {
		p := foe
		f(&p)
		if on(p) {
			t.Error("not after you: " + what)
		}
	}
	on(foe)
	if n := foesNote(s); !strings.Contains(n, "UNDER ATTACK") || !strings.Contains(n, "someone, with guns") || !strings.Contains(n, "60 m") {
		t.Errorf("note: %s", n)
	}
	s.Player.Veh = false
	if len(foesOnUs(s)) != 0 {
		t.Error("on foot")
	}
}

// No star at all: they shoot at you, the driver gets away; still for 6 s once nobody is on you; an attack you ordered is a fight, not a getaway.
func TestGetawayFromFoes(t *testing.T) {
	r, s, d, n, next := getawayRide(t, "stay")
	notePlayerOrder("ok")
	foe := Ped{ID: "gf-foe", Human: true, HP: 200, X: 40, Combat: true, Armed: true, Tgt: "player"}
	step := func(what, want string) {
		t.Helper()
		r.stuckAt = time.Time{}
		if !rideGetaway(r, n, s, d, true, true) {
			rideLoose(r, s, d, true)
		}
		if got := next(); got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	s.Player.Speed = 12
	step("standing, nobody", "")
	s.Peds = append(s.Peds[:1:1], foe)
	step("shot at", "cruise 22,rush")
	if r.State != "cruising" || r.police != polFoes {
		t.Fatalf("state %s, mode %d", r.State, r.police)
	}
	s.Peds, r.foesAt = s.Peds[:1:1], time.Now() // each step takes seconds here: no game to ask about the map marker
	step("nobody for a second", "")
	r.foesAt = time.Now().Add(-foesFor)
	r.chasedAt = time.Now()
	step("lost them: fast for a minute more", "")
	r.chasedAt = time.Now().Add(-awayFor)
	step("then as usual", "cruise 15")
	s.Peds = append(s.Peds[:1:1], foe)
	notePlayerOrder("attack him")
	defer notePlayerOrder("ok")
	if attackOrdered() == "" {
		t.Fatal("no order")
	}
	step("you want the fight", "")
	notePlayerOrder("ok")
	step("not any more", "cruise 22,rush")
	s.Player.Wanted = 1
	copBy(s, true)
	step("the police too", "") // the same drive
	if r.police != polSeen {
		t.Error("the police come first")
	}
}
