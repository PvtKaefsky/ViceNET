package main

// (2.2.59) A HUD notice (left side) when someone on a hangout with the player likes them more or less: during
// it (how lines landed, gifts, anything that moves the relationship) and when it ends (its reward). Changes close
// together are added up into one notice per person (20 s), so a chatty stretch isn't a stack of notices.

import (
	"fmt"
	"math"
	"sync"
	"time"
)

var (
	relHudMu  sync.Mutex
	relHudSum = map[string]float64{}
	relHudWhy = map[string]string{}
	relHudDue = map[string]bool{}
)

// relHudNote: a change in how this person feels about the player, shown if they're on a hangout with them (or
// it's the hangout's own reward).
func relHudNote(key string, affinity float64, why string, hangout bool) {
	if key == "" || key == "player" || math.Abs(affinity) < 0.05 {
		return
	}
	if !hangout {
		if _, on := activeHangoutOf(key); !on {
			return
		}
	}
	relHudMu.Lock()
	relHudSum[key] += affinity
	relHudWhy[key] = why
	if relHudDue[key] {
		relHudMu.Unlock()
		return
	}
	relHudDue[key] = true
	relHudMu.Unlock()
	time.AfterFunc(20*time.Second, func() {
		relHudMu.Lock()
		sum, w := relHudSum[key], relHudWhy[key]
		delete(relHudSum, key)
		delete(relHudWhy, key)
		delete(relHudDue, key)
		relHudMu.Unlock()
		if math.Abs(sum) < 0.05 {
			return
		}
		name := socialKeyName(key)
		dir := "likes you more"
		if sum < 0 {
			dir = "likes you less"
		}
		lv := relationLevel(getRelation(key, "player"))
		txt := fmt.Sprintf("%s %s (%+.1f)", firstNonEmpty(name, "Someone"), dir, sum)
		if lv != "" {
			txt += ": " + lv
		}
		if w != "" {
			txt += " · " + w
		}
		noticeInfo("", "Relationship", txt)
	})
}
