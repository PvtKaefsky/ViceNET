package main

import (
	"strings"
	"testing"
)

func TestBackGun(t *testing.T) {
	const h = 1587995944
	if st := pedState(Ped{Human: true, HP: 150, Bwpn: h}); !strings.Contains(st, "slung on their back") {
		t.Fatal(st)
	}
	if st := pedState(Ped{Human: true, HP: 150, Veh: true, Bwpn: h}); strings.Contains(st, "slung") {
		t.Fatal("in a car: " + st)
	}
	if st := pedState(Ped{Human: true, HP: 150}); strings.Contains(st, "slung") {
		t.Fatal(st)
	}
	worldMu.Lock()
	old := world
	world = &Snapshot{Player: Player{X: 500}, Peds: []Ped{
		{ID: "bg-wearer", Human: true, HP: 150, Follower: true, Bwpn: h},
		{ID: "bg-friend", Human: true, HP: 150, Follower: true, X: 2},
		{ID: "bg-walker", Human: true, HP: 150, X: 4, H: 90},
		{ID: "bg-far", Human: true, HP: 150, X: 90},
	}}
	worldMu.Unlock()
	defer func() { worldMu.Lock(); world = old; worldMu.Unlock() }()
	note := func(id string, f bool) string { return strings.Join(backGunNotes(NPC{ID: id, Following: f}), "\n") }
	if m := note("bg-wearer", true); !strings.Contains(m, "slung on your back") || strings.Contains(m, "in plain view. That") {
		t.Fatal("the one who wears it: " + m)
	}
	if m := note("bg-friend", true); !strings.Contains(m, "nothing new to you") {
		t.Fatal("a companion: " + m)
	}
	if m := note("bg-walker", false); !strings.Contains(m, "they're armed") {
		t.Fatal("a passer-by: " + m)
	}
	if m := note("bg-far", false); m != "" {
		t.Fatal("too far: " + m)
	}
}

// The back gun is a setting, off by default; the plugin hears it with the formation.
func TestBackGunsSetting(t *testing.T) {
	if !defaultConfig().BackGuns {
		t.Fatal("back_guns should be on by default (2.2.4)")
	}
	page, err := webFS.ReadFile("web/index.html")
	if err != nil || !strings.Contains(string(page), "b('back_guns'") {
		t.Fatal("no back_guns switch on the settings page")
	}
}
