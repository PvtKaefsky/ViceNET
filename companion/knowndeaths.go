package main

import (
	"strings"
	"sync"
	"time"
)

// (2.1.40) Companions remember who died. A death they saw, a companion who died while they were with the player,
// or someone they knew dying goes on their record of known deaths (kept with them, at most 16), and every prompt
// of theirs says who on that list is dead: memories alone come and go with what's retrieved, and a dead friend
// isn't something to forget. Only people with a name (not "a man").

var (
	compSeenMu sync.Mutex
	compSeenAt = map[string]time.Time{} // the last time each person was seen following / guarding the player
)

// noteCompanionsSeen runs with each snapshot: who's with the player right now.
func noteCompanionsSeen(s *Snapshot) {
	if s == nil {
		return
	}
	compSeenMu.Lock()
	for _, p := range s.Peds {
		if (p.Follower || p.Guard) && !p.Dead {
			compSeenAt[p.ID] = time.Now()
		}
	}
	compSeenMu.Unlock()
}

// wasCompanionRecently: with the player within the last 30 s (a companion who just died isn't following any more).
func wasCompanionRecently(id string) bool {
	n := npcSnapshot(id)
	if n.Following || n.Guard {
		return true
	}
	compSeenMu.Lock()
	t := compSeenAt[id]
	compSeenMu.Unlock()
	return !t.IsZero() && time.Since(t) < 30*time.Second
}

// rememberDeath: put a death on someone's record (by NPC key or id).
func rememberDeath(who, deadName, how string) {
	deadName = strings.TrimSpace(deadName)
	if who == "" || deadName == "" || deadName == "someone" {
		return
	}
	entry := deadName + ": " + strings.TrimSpace(how) + ", " + time.Now().Format("Jan 2")
	withNPC(who, func(n *NPC) {
		for _, e := range n.KnownDeaths {
			if strings.HasPrefix(e, deadName+":") {
				return
			}
		}
		n.KnownDeaths = append(n.KnownDeaths, entry)
		if len(n.KnownDeaths) > 16 {
			n.KnownDeaths = n.KnownDeaths[len(n.KnownDeaths)-16:]
		}
	})
}

// knownDeathsNote: for their prompt.
func knownDeathsNote(n NPC) string {
	if len(n.KnownDeaths) == 0 {
		return ""
	}
	return "People you know are dead (you remember it; never talk about them as alive or expect to see them again): " + strings.Join(n.KnownDeaths, "; ") + "."
}
