package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

// npcCopy copies a record and its maps. The caller holds npcMu.
func npcCopy(n *NPC) NPC {
	c := *n
	c.BankVotes = maps.Clone(n.BankVotes)
	c.Meta = maps.Clone(n.Meta)
	c.MetaBy = maps.Clone(n.MetaBy)
	c.TraitVals = maps.Clone(n.TraitVals)
	c.Nicknames = maps.Clone(n.Nicknames)
	return c
}

// nextFreeVN returns the number after the highest ViceNet ID in use, 1 where there is none. The caller holds npcMu.
func nextFreeVN() int {
	top := 0
	for _, n := range npcs {
		var v int
		if _, err := fmt.Sscanf(n.VNID, "vn-%d", &v); err == nil {
			top = max(top, v)
		}
	}
	return top + 1
}

// rekeyMap moves what m holds under from, alone or as one half of "a|b", to the same key with to.
func rekeyMap[V any](m map[string]V, from, to string, sorted bool) {
	for k, v := range maps.Clone(m) {
		a, b, pair := strings.Cut(k, "|")
		if a != from && b != from {
			continue
		}
		if a == from {
			a = to
		}
		if b == from {
			b = to
		}
		nk := a
		if pair {
			nk = a + "|" + b
		}
		if pair && sorted {
			nk, _, _ = hrtKey(a, b)
		}
		delete(m, k)
		m[nk] = v
	}
}

func rekeyHearts(from, to string) {
	hrtMu.Lock()
	defer hrtMu.Unlock()
	hrtLoad()
	rekeyMap(hrt.Pairs, from, to, true)
	rekeyMap(hrt.Checked, from, to, true)
	rekeyMap(hrt.Desire, from, to, false)
	rekeyMap(hrt.Seen, from, to, false)
	rekeyMap(hrt.Items, from, to, false)
	rekeyMap(hrt.Dates, from, to, false)
	rekeyMap(hrt.DateDay, from, to, false)
	rekeyMap(hrtCheated, from, to, false)
	for _, p := range hrt.Pairs {
		if i := slices.Index(p.KnownBy, from); i >= 0 {
			p.KnownBy[i] = to
		}
		if p.A == from {
			p.A = to
		}
		if p.B == from {
			p.B = to
		}
		if p.B < p.A {
			p.A, p.B, p.AName, p.BName = p.B, p.A, p.BName, p.AName
		}
	}
	hrtSave()
}

func rekeySever(from, to string) {
	svMu.Lock()
	defer svMu.Unlock()
	svLoad()
	rekeyMap(svDebts, from, to, false)
	rekeyMap(svBonds, from, to, false)
	rekeyMap(svBucked, from, to, false)
	for _, d := range svDebts {
		if d.Key == from {
			d.Key = to
		}
	}
	svSave()
}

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
