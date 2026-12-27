package main

import (
	"sync"
	"sync/atomic"
	"time"
)

// (2.2.62) lines still being written: ped id -> how many of their lines are being made right now (the LLM call,
// the guardrails, the voice). While one is, their conversation package's countdown doesn't run (it starts again
// from the full hold once the line is out), so nobody walks off while their answer is still coming.
var respInFlight sync.Map

func respCounter(id string) *atomic.Int32 {
	c, _ := respInFlight.LoadOrStore(pkgActor(id), new(atomic.Int32))
	return c.(*atomic.Int32)
}

// respBegin marks a line of id's as being made; the returned func marks it done (once).
func respBegin(id string) func() {
	if id == "" || id == "player" || id == noID {
		return func() {}
	}
	c := respCounter(id)
	c.Add(1)
	var once sync.Once
	return func() {
		once.Do(func() {
			c.Add(-1)
			respDoneMu.Lock()
			respDoneAt[pkgActor(id)] = time.Now()
			respDoneMu.Unlock()
		})
	}
}

var (
	respDoneMu sync.Mutex
	respDoneAt = map[string]time.Time{}
)

// respPending: a line of id's is being made right now. id as the package list keys it (pkgActor's form: no
// lookup here, so it's safe under pkgMu).
func respPending(id string) bool {
	if c, ok := respInFlight.Load(id); ok {
		return c.(*atomic.Int32).Load() > 0
	}
	return false
}
