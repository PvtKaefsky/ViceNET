package main

import (
	"maps"
	"slices"
	"time"
)

type sharedEvent struct {
	Event
	chain string
}

// sharedEvents are the recent events only the people in them know of, oldest first. evMu guards them.
var sharedEvents []sharedEvent

// emitShared is emitEvent for a text or an agreement: the event is also kept as a recent event, but only for the
// originator and the target. recentEvents without a witness, the Game Master and bystanders never get it.
func emitShared(typ string, data map[string]any, originator, target string, o EmitOpts) {
	e := emitEvent(typ, data, originator, target, o)
	e.Text, e.ShortLived, e.Data = o.Text, true, maps.Clone(e.Data)
	e.Data["text"] = o.Text
	chain := C().SaveChain
	evMu.Lock()
	defer evMu.Unlock()
	sharedEvents = append(sharedEvents, sharedEvent{e, chain})
	if len(sharedEvents) > 300 {
		sharedEvents = slices.Delete(sharedEvents, 0, len(sharedEvents)-300)
	}
}

// withSharedEvents adds to evs the unexpired events of this save chain the witness took part in: newest first, limit
// at most. The witness stands in them under the id it was asked for by. A player hiding from the witness has no id in
// them, so that no prompt says where the player is. The caller holds evMu.
func withSharedEvents(evs []Event, witness string, limit int) []Event {
	if witness == "" || len(sharedEvents) == 0 {
		return evs
	}
	key, chain, now := relKey(witness), C().SaveChain, time.Now()
	hidden := !awareOfPlayer(witness)
	for _, e := range sharedEvents {
		if e.chain != chain || now.After(e.Expires) || !inList(e.Actors, key) {
			continue
		}
		as := func(id string) string {
			switch {
			case id == key:
				return witness
			case id == "player" && hidden:
				return ""
			}
			return id
		}
		e.Originator, e.Target = as(e.Originator), as(e.Target)
		e.Actors = []string{e.Originator, e.Target}
		evs = append(evs, e.Event)
	}
	slices.SortStableFunc(evs, func(a, b Event) int { return int(b.ID - a.ID) })
	return evs[:max(0, min(len(evs), limit))]
}
