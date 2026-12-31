package main

import "time"

const attackGap = time.Minute

// newAttack reports whether the player's damage on p, seen as o in the last snapshot, is an attack to record: the first
// one, or a drop in health at least attackGap after the last recorded one.
func newAttack(p, o Ped) bool {
	at, ok := dmgSeen[p.ID]
	return !ok || time.Since(at) >= attackGap && p.HP < o.HP
}

// ofReleaseAll puts the people with these keys back in the companion loop.
func ofReleaseAll(keys []string) {
	for _, k := range keys {
		if id := npcSnapshot(k).ID; id != "" {
			ofRelease(id)
		}
	}
}
