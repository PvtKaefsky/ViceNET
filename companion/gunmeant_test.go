package main

import (
	"path/filepath"
	"testing"
)

// A pistol in the hand, a rifle on the back, neither on their record.
func TestGunMeant(t *testing.T) {
	old := baseDir
	baseDir, _ = filepath.Abs("..")
	loadRuntimeData()
	baseDir = old
	const rifle = uint32(0xB371B958)
	pistol := gunByName("Duke 1922")
	if pistol == 0 || weaponName(rifle) != "Vom Feuer VF-G1" {
		t.Fatalf("names: %x, %q", pistol, weaponName(rifle))
	}
	id := "ab00000000000000000000000000cd51"
	world := func(p Ped) NPC {
		p.ID, p.Human, p.HP, p.X = id, true, 200, 1
		s := snap(p)
		setWorld(s)
		observeNPCs(s)
		return npcSnapshot(id)
	}
	defer setWorld(snap())
	n := world(Ped{Armed: true, Wpn: int64(pistol), Bwpn: int64(rifle)})
	for said, want := range map[string]uint32{
		"Vom Feuer VF-G1": rifle, "the VF-G1": rifle, "long gun": rifle, "my rifle": rifle,
		"Duke 1922": pistol, "the 1922": pistol,
		"the gun": 0, "Kozlov Hind": 0, "Kozlov Hind rifle": 0, "sunglasses": 0, // 0: the one in the hand, or nothing
	} {
		if got := gunTheyHave(n, said); got != want {
			t.Errorf("%q: %x, want %x", said, got, want)
		}
	}
	if !hasGameWeapon(n) || gunByName("Kozlov Hind") == 0 || gunByName("the gun") != 0 || gunByName("Switchblade") != 0 {
		t.Errorf("has %v, hind %x, gun %x, knife %x", hasGameWeapon(n), gunByName("Kozlov Hind"), gunByName("the gun"), gunByName("Switchblade"))
	}
	n = world(Ped{})
	if hasGameWeapon(n) || gunTheyHave(n, "Vom Feuer VF-G1") != 0 || gunTheyHave(n, "my rifle") != 0 {
		t.Error("nothing on them, yet a gun was found")
	}
	// put away and out of sight: the game's own list settles it
	if h := gunAmong(map[uint32]bool{pistol: true, rifle: true}, 0, "Vom Feuer VF-G1"); h != rifle {
		t.Errorf("from the list: %x", h)
	}
	if h := gunAmong(map[uint32]bool{pistol: true}, 0, "Vom Feuer VF-G1"); h != 0 {
		t.Errorf("swapped for %x", h)
	}
}
