package main

import (
	"maps"
	"os"
)

// storedPeople returns the keys of everyone loaded from the chain's npcs.json, nil where that file is missing or was
// ever damaged.
func storedPeople() map[string]bool {
	if _, err := os.Stat(npcStorePath()); err != nil {
		return nil
	}
	if _, err := os.Stat(npcStorePath() + ".bad"); err == nil {
		return nil
	}
	storeMu.Lock()
	damaged := storeDamaged[npcStorePath()]
	storeMu.Unlock()
	if damaged {
		return nil
	}
	npcMu.Lock()
	defer npcMu.Unlock()
	known := map[string]bool{"player": true}
	for k := range npcs {
		known[k] = true
	}
	return known
}

func dropStrangerRelations(known map[string]bool) {
	if rels == nil {
		rels = map[string]*Relation{}
	}
	before := len(rels)
	maps.DeleteFunc(rels, func(_ string, r *Relation) bool {
		return r == nil || known != nil && (!known[r.A] || !known[r.B])
	})
	if n := before - len(rels); n > 0 {
		logf("store: %d relations that are empty or of people no longer stored are dropped", n)
	}
}
