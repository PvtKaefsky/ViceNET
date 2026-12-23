package main

import "time"

// emoteCheckDue reports whether the last look at an animation began at least 20 seconds ago, and if so starts the next wait.
func emoteCheckDue() bool {
	fixMu.Lock()
	defer fixMu.Unlock()
	if time.Since(verifyAt) < 20*time.Second {
		return false
	}
	verifyAt = time.Now()
	return true
}
