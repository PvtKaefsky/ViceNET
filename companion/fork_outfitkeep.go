package main

import (
	"sync"
	"time"
)

const keptRepairs = 3

var (
	keptRepaired = map[string]int{}
	keptHidden   = map[string][]string{}
	keptBared    sync.Map
	secondCopy   sync.Map
)

// keptBodyLost reports whether a companion's kept outfit has to wait because part of their own body is missing with nothing in
// its place, and starts the repair: at most keptRepairs times until the body is whole, none in a vehicle. Under a hat, a
// helmet or a mask the head is bared first: a part that is back then was only hidden, and is not looked for under one again.
func keptBodyLost(p Ped, key string, items []string) bool {
	if clothRepairing(p.ID) {
		return true
	}
	own, covered := ownBody(p.ID), headCovered(items)
	miss := bodyMissing(own, items)
	if len(miss) <= bodyForeign(own, items) {
		miss = nil
	} else if covered {
		miss = bodyMissing(miss, keptHidden[key])
	}
	if len(miss) == 0 {
		delete(keptRepaired, key)
		if _, bared := keptBared.Load(key); bared {
			keptBared.Store(key, []string(nil))
		}
		return false
	}
	if p.Veh {
		return true
	}
	if keptRepaired[key] >= keptRepairs {
		return false
	}
	keptTry[key] = time.Now()
	keptRepaired[key]++
	docWrite("outfits", npcName(p.ID)+": part of their own body is missing: repaired before their kept outfit is looked at")
	if !covered {
		go bodyRepair(p.ID, nil, true)
		return true
	}
	var hats, kits []string
	for _, w := range wornPieces(items) {
		if headCovered([]string{w.Item}) {
			hats, kits = append(hats, w.Item), append(kits, w.ID)
		}
	}
	if err := clothSet(p.ID, nil, kits); err != nil {
		docWrite("outfits", npcName(p.ID)+": their head couldn't be bared: "+err.Error())
		return true
	}
	time.Sleep(time.Second)
	if bare, err := listWorn(p.ID); err == nil && len(bodyMissing(own, bare)) == 0 {
		keptHidden[key] = append(keptHidden[key], miss...)
	} else {
		keptBared.LoadOrStore(key, hats)
	}
	return true
}

// bodyForeign counts the body items a person has on that aren't their own.
func bodyForeign(own, items []string) (n int) {
	for _, it := range bodyMissing(items, own) {
		if cloth, known := gameSaysCloth(it[8:]); known && !cloth {
			n++
		}
	}
	return n
}

// keptAsWorn makes what a companion wears after a repair the outfit they keep, so a set that cost them part of their body
// is not put back on. A hat that was taken off to bare the head stays in the outfit until the body is whole, once in a run
// of the program, so a hat that costs them their body again is left out. Someone dressed for the place, and someone no clothes are read on, keep the outfit they had.
func keptAsWorn(key string) {
	n := npcSnapshot(key)
	envMu.Lock()
	dressedFor := envOn[key]
	envMu.Unlock()
	if len(n.KeptClothes) == 0 || dressedFor != "" {
		return
	}
	items, err := listWorn(n.ID)
	if err != nil {
		return
	}
	worn := pieceItems(wornPieces(items))
	if len(worn) == 0 {
		return
	}
	if v, ok := keptBared.Load(key); ok && !headCovered(items) {
		worn = append(worn, v.([]string)...)
	}
	if !sameSet(worn, n.KeptClothes) {
		withNPC(key, func(x *NPC) { x.KeptClothes = worn })
		docWrite("outfits", n.Name+": the outfit they keep is now what they have on")
	}
}

// ownLookAgain makes one more fresh copy of a person whose first copy lost part of its body to the clothes put on it and is
// back in the clothes of the first look, which don't bring that part back.
func ownLookAgain(key, pedID string, own []string) error {
	if _, again := secondCopy.LoadOrStore(key, true); again {
		return nil
	}
	defer secondCopy.Delete(key)
	items, err := listWorn(pedID)
	if err != nil || len(bodyMissing(own, items)) == 0 {
		return err
	}
	respawnLast.Delete(key)
	return respawnOwnLook(pedID)
}
