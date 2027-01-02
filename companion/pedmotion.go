package main

// (2.5.12) Who is on the move, from where people are snapshot to snapshot (the snapshot's own movement field is
// often empty: it's only filled for some peds and some natives). Used by Mingle and Sandbox so a companion only
// walks up to someone standing or sitting, and gives up on someone who walks off.

import (
	"sync"
	"time"
)

type pedMotionMark struct {
	x, y   float64
	at     time.Time
	moving bool
	seen   time.Time
}

var (
	pedMotionMu sync.Mutex
	pedMotion   = map[string]*pedMotionMark{}
)

// notePedMotion: with every snapshot. Someone counts as moving when they covered 1 m or more within about 2 s.
func notePedMotion(s *Snapshot) {
	now := time.Now()
	pedMotionMu.Lock()
	defer pedMotionMu.Unlock()
	for _, p := range s.Peds {
		m := pedMotion[p.ID]
		if m == nil {
			pedMotion[p.ID] = &pedMotionMark{x: p.X, y: p.Y, at: now, seen: now}
			continue
		}
		m.seen = now
		d := hypot2(p.X, p.Y, m.x, m.y)
		switch {
		case d >= 1:
			m.moving = true
			m.x, m.y, m.at = p.X, p.Y, now
		case now.Sub(m.at) >= 2*time.Second:
			m.moving = false
			m.x, m.y, m.at = p.X, p.Y, now
		}
	}
	if len(pedMotion) > 600 {
		for id, m := range pedMotion {
			if now.Sub(m.seen) > time.Minute {
				delete(pedMotion, id)
			}
		}
	}
}

// pedMovingNow: covered 1 m or more in about the last 2 s
func pedMovingNow(id string) bool {
	pedMotionMu.Lock()
	defer pedMotionMu.Unlock()
	m := pedMotion[id]
	return m != nil && m.moving && time.Since(m.seen) < 3*time.Second
}
