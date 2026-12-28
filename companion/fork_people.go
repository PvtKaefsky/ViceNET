package main

import (
	"fmt"
	"maps"
	"os"
	"regexp"
	"strings"
	"sync"
)

var (
	thousandsRe    = regexp.MustCompile(`\b\d{1,3}(?:[\s\x{a0}\x{202f}.'_]\d{3})+\b`)
	commaDecimalRe = regexp.MustCompile(`(\d),(\d{1,2})\b`)
	ruThousandRe   = regexp.MustCompile(`(?i)(\d)[\s\x{a0}\x{202f}]*(?:ты[сщ]\pL*|косар\pL*|к(\PL|$))`)
	ruMillionRe    = regexp.MustCompile(`(?i)(\d)[\s\x{a0}\x{202f}]*(?:млн|миллион)\pL*`)
	copHitMu       sync.Mutex
)

// debtAmount returns the dollars a model wrote for a loan or a debt, 0 where there are none. It reads thousands set
// apart by a space, a dot or a comma, Russian words for thousand and million, and ignores a sign.
func debtAmount(s string) int {
	s = thousandsRe.ReplaceAllStringFunc(s, func(n string) string {
		return strings.Map(func(r rune) rune {
			if r < '0' || r > '9' {
				return -1
			}
			return r
		}, n)
	})
	s = commaDecimalRe.ReplaceAllString(s, "$1.$2")
	s = ruThousandRe.ReplaceAllString(s, "${1}k$2")
	s = ruMillionRe.ReplaceAllString(s, "$1 million")
	return amountParam(strings.TrimLeft(s, "$ -+"))
}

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
func rekeyMap[V any](m map[string]V, from, to string) {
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
		delete(m, k)
		m[nk] = v
	}
}

func rekeyHearts(from, to string) {
	hrtMu.Lock()
	hrtLoad()
	rekeyMap(hrt.Desire, from, to)
	rekeyMap(hrt.Prefs, from, to)
	hrtSave()
	hrtMu.Unlock()
	bondMu.Lock()
	defer bondMu.Unlock()
	bondLoadLocked()
	moved := false
	move := func(key *string) {
		if *key == from {
			*key, moved = to, true
		}
	}
	for _, b := range bondData.Bonds {
		if !isRomBond(b) {
			continue
		}
		move(&b.A)
		move(&b.B)
		if b.Rom != nil {
			move(&b.Rom.ConcernOf)
			for i := range b.Rom.KnownBy {
				move(&b.Rom.KnownBy[i])
			}
		}
	}
	if moved {
		bondSaveLocked()
	}
}

func rekeySever(from, to string) {
	svMu.Lock()
	defer svMu.Unlock()
	svLoad()
	rekeyMap(svDebts, from, to)
	rekeyMap(svBonds, from, to)
	rekeyMap(svBucked, from, to)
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

// dropStrangerRelations drops empty relations and those of people who cannot come back: not in known, and with a key
// that lasts one session. A nil known drops only the empty ones. The caller holds relMu.
func dropStrangerRelations(known map[string]bool) {
	if rels == nil {
		rels = map[string]*Relation{}
	}
	gone := func(key string) bool {
		return !known[key] && !strings.HasPrefix(key, "vn:") && !strings.HasPrefix(key, "pc:")
	}
	before := len(rels)
	maps.DeleteFunc(rels, func(_ string, r *Relation) bool {
		return r == nil || known != nil && (gone(r.A) || gone(r.B))
	})
	if n := before - len(rels); n > 0 {
		logf("store: %d relations that are empty or of people who cannot come back are dropped", n)
	}
}

// useCopKill marks the story of kill as told.
func useCopKill(kill CopKill) {
	nemMu.Lock()
	defer nemMu.Unlock()
	nemLoadLocked()
	for i, k := range nemData.CopKills {
		if k.At.Equal(kill.At) && k.Name == kill.Name {
			nemData.CopKills[i].Used = true
		}
	}
	nemSaveLocked()
}
