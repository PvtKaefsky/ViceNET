package main

import (
	"fmt"
	"sync"
	"time"
)

// (2.1.91) What just happened to them, kept in their own prompt for a while. A companion got run over, got up
// moaning, and a moment later offered to fetch someone a coffee as if nothing happened: the hit was an event
// (gone from their prompt in seconds) and nothing told them it was them. Now getting hit by a car, knocked out
// or knocked down is theirs: a memory, and for the next 15 minutes a note that it's still what's on their mind
// (shaken, hurting, angry or scared), and that they don't carry on as if nothing happened.

type ordeal struct {
	what string
	at   time.Time
}

var (
	ordealMu sync.Mutex
	ordeals  = map[string]ordeal{} // ped id -> the last thing that happened to them
)

func noteOrdeal(id, what string) {
	if id == "" || id == "player" {
		return
	}
	ordealMu.Lock()
	ordeals[id] = ordeal{what, time.Now()}
	ordealMu.Unlock()
	addMemory(id, "I "+what+".")
}

// ordealNote: for their prompt, 15 minutes after.
func ordealNote(id string) []string {
	ordealMu.Lock()
	o, ok := ordeals[id]
	ordealMu.Unlock()
	if !ok || time.Since(o.at) > 15*time.Minute {
		return nil
	}
	ago := "just now"
	if d := time.Since(o.at); d > 40*time.Second {
		ago = agoText(d) + " ago"
	}
	return []string{fmt.Sprintf("You %s (%s): that happened to YOU. It's still the main thing on your mind: you're shaken and hurting (angry, scared or in shock, whatever fits you), and you react to it, not past it. Don't carry on as if nothing happened: no cheerful small talk, no offering to fetch anything or run errands right now.", o.what, ago)}
}

func lastOrdeal(id string) (ordeal, bool) {
	ordealMu.Lock()
	defer ordealMu.Unlock()
	o, ok := ordeals[id]
	return o, ok
}
