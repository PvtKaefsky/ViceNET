package main

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// Every change of where they're driving you is written to the log: from where to where, and who marked it. The mark on the map can come from the
// player, from another mod, or from ViceNet (a mission, a meeting): the last is known, here.

type ownMarkPut struct {
	x, y float64
	at   time.Time
}

var (
	ownMarksMu sync.Mutex
	ownMarks   []ownMarkPut
)

// noteOwnMark: ViceNet just put the mark there.
func noteOwnMark(x, y float64) {
	ownMarksMu.Lock()
	defer ownMarksMu.Unlock()
	if len(ownMarks) >= 16 {
		ownMarks = ownMarks[1:]
	}
	ownMarks = append(ownMarks, ownMarkPut{x, y, time.Now()})
}

// markedBy: who put the mark there, as far as it's known.
func markedBy(x, y float64, now time.Time) string {
	ownMarksMu.Lock()
	defer ownMarksMu.Unlock()
	for i := len(ownMarks) - 1; i >= 0; i-- {
		if m := ownMarks[i]; math.Hypot(m.x-x, m.y-y) < 3 {
			return fmt.Sprintf("marked by ViceNet %.0f s ago", now.Sub(m.at).Seconds())
		}
	}
	return "not marked by ViceNet: on the map by hand, or another mod"
}

// missionAt: the mission whose step is there, if any.
func missionAt(x, y float64) string {
	s := currentWorld()
	for _, q := range allQuests() {
		if q.Status != QInProgress {
			continue
		}
		o := q.cur()
		if o == nil {
			continue
		}
		if qx, qy, _, ok := stepSpot(q, o, s); ok && math.Hypot(qx-x, qy-y) < 30 {
			return q.Title
		}
	}
	return ""
}

func destLine(name, was string, wx, wy, x, y float64, to, by, mission string) string {
	var b strings.Builder
	b.WriteString(name + ": where to: ")
	if was != "" {
		fmt.Fprintf(&b, "from %s (%.0f, %.0f) ", was, wx, wy)
	}
	fmt.Fprintf(&b, "to %s (%.0f, %.0f); %s", to, x, y, by)
	if mission != "" {
		b.WriteString("; the mission \"" + mission + "\" is there")
	}
	return b.String()
}

// noteDest: the ride goes to the mark on the map now; was, wx, wy: where it went before ("" nowhere yet).
func noteDest(r *Ride, was string, wx, wy float64) {
	docWrite("ride", destLine(r.Name, was, wx, wy, r.DX, r.DY, r.DestName, markedBy(r.DX, r.DY, time.Now()), missionAt(r.DX, r.DY)))
}
