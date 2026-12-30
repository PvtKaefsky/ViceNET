package main

// (2.5.2) Someone who isn't with the player, handed something (an item, a drink, a gun): they say something about
// it, nearly always (the trigger for this, vicenet_item_given_reacts, fires 80% of the time and only once every 30 s
// for everyone, and a stranger handed something often said nothing at all). Their line is about who the player is
// to them: a stranger is surprised, wary or pleased; a friend takes it as a friend would; someone who doesn't like
// the player is suspicious; a gun from a stranger is a big deal. Companions keep their trigger (no second line).

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"
)

var (
	handReactMu sync.Mutex
	handReactAt = map[string]time.Time{} // person -> last reaction
)

func handReactFromEvent(e Event) {
	if e.Originator != "player" || e.Target == "" || e.Target == "player" || e.Target == noID {
		return
	}
	var what string
	gun := false
	switch e.Type {
	case "item_handed":
		what, _ = e.Data["item"].(string)
	case "gun_given":
		what, _ = e.Data["gun"].(string)
		gun = true
	default:
		return
	}
	n := npcSnapshot(e.Target)
	if n.Following {
		return // a companion: their trigger reacts
	}
	what = firstNonEmpty(strings.TrimSpace(what), "something")
	handReactMu.Lock()
	if t, ok := handReactAt[e.Target]; ok && time.Since(t) < 8*time.Second { // item_given and item_handed: one line
		handReactMu.Unlock()
		return
	}
	handReactAt[e.Target] = time.Now()
	handReactMu.Unlock()
	if rand.Float64() > 0.95 {
		return
	}
	rel := firstNonEmpty(playerRelationWords(relKey(e.Target)), "a stranger")
	known := rel != "a stranger" && rel != "stranger"
	var how string
	switch {
	case gun && !known:
		how = "A stranger just put a gun in your hand: that's a big deal. React the way you really would: shocked, scared, suspicious, or (if it's who you are) interested."
	case gun:
		how = "React to being handed a gun by them, given what you are to each other: what it means that they gave it to you."
	case !known:
		how = "A stranger just handed you this: react the way you really would to that (surprised, wary, pleased, amused, or you don't want it), and say so."
	default:
		how = "React the way you would to them giving you this, given what you are to each other: thank them, tease them, or honestly don't like it."
	}
	trig := fmt.Sprintf("(*%s just handed you %s.* You and %s: %s. %s Why they did it is your own guess from what happened before. One short line, in your own voice.)",
		playerName(), what, playerName(), rel, how)
	id := firstNonEmpty(n.ID, e.Target)
	go func() {
		time.Sleep(1200 * time.Millisecond)
		if recentTriggerFor(n.Name, "vicenet_item_given_reacts", "vicenet_gun_given_reacts") {
			return // the trigger reacted already
		}
		requestSpeak(P4Continuation, "", trig, 0, func(t *SpeechTurn) { npcRespondT(id, "player", trig, 1, t) })
	}()
	docWrite("action", fmt.Sprintf("%s (%s) handed %s: they react", n.Name, rel, what))
}

// recentTriggerFor: one of these triggers fired in the last 5 s on an event naming them.
func recentTriggerFor(name string, names ...string) bool {
	trigMu.Lock()
	defer trigMu.Unlock()
	for i := len(trigFires) - 1; i >= 0; i-- {
		f := trigFires[i]
		if time.Since(f.Time) > 5*time.Second {
			break
		}
		for _, n := range names {
			if f.Trigger == n && (name == "" || strings.Contains(f.Event, name)) && f.Error == "" {
				return true
			}
		}
	}
	return false
}
