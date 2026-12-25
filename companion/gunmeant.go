package main

import (
	"regexp"
	"strconv"
	"strings"
)

// "Give me your long gun": the AI answered with GiveItemToPlayer "Vom Feuer VF-G1", the rifle on their back, and the pistol
// in their hand went over. Their record of guns (weapon.game) was empty, so the name was found nowhere, and a gun that
// isn't found was left to be the one in the hand. So the guns that can be seen on them count too, the game is asked when
// that isn't enough, and a gun named in full that they don't have is never swapped for another.

var longGunRe = regexp.MustCompile(`(?i)\b(long ?guns?|(assault |sniper )?rifle|carbine|shotgun|smg|ak|ar-?15)\b`)

// gunsSeenOn: the gun in their hand and the long gun on their back, as the game shows them now (0: none).
func gunsSeenOn(id string) (hand, back uint32) {
	p, ok := currentWorldPed(id)
	if !ok {
		return 0, 0
	}
	if h := uint32(p.Wpn); p.Armed && isGunHash(h) {
		hand = h
	}
	if h := uint32(p.Bwpn); isGunHash(h) {
		back = h
	}
	return hand, back
}

// gunByName: the gun whose whole name was said, whoever has it. 0: none ("the gun", "my rifle", a knife).
func gunByName(said string) uint32 {
	loadRuntimeData()
	low, best := strings.ToLower(said), uint32(0)
	for h, name := range rtWeapons {
		if len(name) < 4 || !strings.Contains(low, strings.ToLower(name)) || !isGunHash(h) {
			continue
		}
		if b := rtWeapons[best]; best == 0 || len(name) > len(b) || (len(name) == len(b) && h < best) {
			best = h
		}
	}
	return best
}

// gunAmong: which of these guns was meant: its name, near enough its name, or "rifle", "long gun" for the one on their back.
func gunAmong(has map[uint32]bool, back uint32, said string) uint32 {
	best := uint32(0)
	for h := range has {
		name := rtWeapons[h]
		if strings.EqualFold(strings.TrimSpace(said), name) {
			return h
		}
		if soundsLikeGun(said, name) && (best == 0 || h < best) {
			best = h
		}
	}
	if best == 0 && back != 0 && longGunRe.MatchString(said) && gunByName(said) == 0 {
		return back
	}
	return best
}

// gunToPlayer: said in talk: they hand the player a gun of theirs.
func gunToPlayer(s *Snapshot, n NPC, said string) {
	hand := func(h uint32) {
		var guns []uint32
		arg := gunToHand(n, said)
		if h != 0 {
			guns, arg = []uint32{h}, strconv.FormatUint(uint64(h), 10)
		}
		talkHandover(s, n, false, "gun", said, guns, func() {
			pendingWeapon(n.ID, "player", said)
			act("drop_weapon", n, "", arg)
		})
	}
	h := gunTheyHave(n, said)
	if h != 0 || !gameConnected() {
		hand(h)
		return
	}
	go func() {
		l, err := gunsOn(n.ID)
		if err != nil { // the game didn't say: as before
			hand(0)
			return
		}
		has := map[uint32]bool{}
		for _, g := range l {
			has[g.Hash] = true
		}
		_, back := gunsSeenOn(n.ID)
		h := gunAmong(has, back, said)
		if h == 0 && gunByName(said) != 0 {
			gunNotThere(n, weaponName(gunByName(said)))
			return
		}
		hand(h)
	}()
}

// gunNotThere: they named a gun they don't have on them: nothing changes hands.
func gunNotThere(n NPC, name string) {
	addMemory(n.Key, "You meant to hand "+playerName()+" a "+name+", but you don't have one on you.")
	publish("item", n.Name, n.Name+" has no "+name+" to hand you: nothing changed hands", nil)
	uiNote("people", "ViceNet", shortName(n.ID)+" doesn't have a "+name+" on them")
}
