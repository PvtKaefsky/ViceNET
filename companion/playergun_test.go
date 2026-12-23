package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gunsForTest(t *testing.T) {
	base := baseDir
	baseDir, _ = filepath.Abs("..")
	defer func() { baseDir = base }()
	loadRuntimeData()
	add := map[uint32]string{0x5DD5E66D: "Kozlov KZ-59", 0x01B42DD9: "Kozlov Hind", 0x5875B5DC: "Klose K17", 0xE685E32F: "Hawk & Little Mediator", 0x5EA6E528: "BZI Vatra"}
	old := map[uint32]string{}
	for h, n := range add {
		old[h], rtWeapons[h] = rtWeapons[h], n
	}
	t.Cleanup(func() {
		for h, n := range old {
			if n == "" {
				delete(rtWeapons, h)
			} else {
				rtWeapons[h] = n
			}
		}
		playerHeldGun = 0
	})
}

func TestPlayerGuns(t *testing.T) {
	gunsForTest(t)
	const kz, hind, k17 = uint32(0x5DD5E66D), uint32(0x01B42DD9), uint32(0x5875B5DC)
	s := snap()
	first := func(item string) uint32 {
		if l := playerGuns(s, item); len(l) > 0 {
			return l[0]
		}
		return 0
	}
	// never held anything: a full name still says which, "my gun" does not
	playerHeldGun = 0
	if first("Kozlov KZ-59") != kz || first("my gun") != 0 {
		t.Error("nothing held: the name decides")
	}
	// held a moment ago, put away while they answered
	playerHeldGun, playerHeldAt = kz, time.Now()
	for _, item := range []string{"Kozlov KZ-59", "Kozlov", "silenced Kozlov", "my gun", "the piece", "pistol"} {
		if first(item) != kz {
			t.Errorf("%q: got %X", item, first(item))
		}
	}
	for _, item := range []string{"pocket knife", "piece of cake", "nine dollars", "little bag", "car keys", "coffee", "bottle of water", "phone", "bat"} {
		if first(item) != 0 {
			t.Errorf("%q is not the gun", item)
		}
	}
	if first("Klose K17") != k17 {
		t.Error("another gun by its name")
	}
	// in hand: the one in hand, unless another is named
	s.Player.Armed, s.Player.Wpn = true, int64(hind)
	if first("gun") != hind || first("Kozlov") != hind || first("Kozlov KZ-59") != kz || first("Kazlov") != hind || first("pocket knife") != 0 {
		t.Error("in hand")
	}
	if a := playerGunArg([]uint32{kz, 7}); a != "player:1574299245,7" {
		t.Error(a)
	}
}

func TestTakesGunPutAway(t *testing.T) {
	gunsForTest(t)
	setWorld(snap())
	defer setWorld(nil)
	playerHeldGun, playerHeldAt = 0x5DD5E66D, time.Now()
	if n, ok := takesPlayersGun(`The player says: "Here take this Kozlov, it is silenced"`, "*smiles softly* Thanks. I'll keep a lookout for ya."); !ok || n != "Kozlov KZ-59" {
		t.Error("she took the Kozlov", n, ok)
	}
	if _, ok := takesPlayersGun(`"take this coffee"`, "Thanks"); ok {
		t.Error("a coffee")
	}
	playerHeldAt = time.Now().Add(-time.Hour)
	if _, ok := takesPlayersGun(`"take this gun"`, "Thanks"); ok {
		t.Error("held long ago")
	}
}

// The game says the player has none of them: nothing moves.
func TestPlayerHasNoGun(t *testing.T) {
	gunsForTest(t)
	id := strings.Repeat("7", 32)
	setWorld(snap(Ped{ID: id, Human: true, HP: 200}))
	defer setWorld(nil)
	getNPC(id)
	weapWait = nil
	pendingWeapon("player", id, "Kozlov KZ-59")
	weaponHanded("player", 0, false, "")
	if hasItem(npcSnapshot(id).Items, "Kozlov KZ-59") >= 0 {
		t.Error("they got a gun the player doesn't have")
	}
	pendingWeapon("player", id, "Kozlov")
	weaponHanded("player", 0x5DD5E66D, true, "")
	if hasItem(npcSnapshot(id).Items, "Kozlov KZ-59") < 0 {
		t.Error("the gun that left the player is theirs")
	}
}
