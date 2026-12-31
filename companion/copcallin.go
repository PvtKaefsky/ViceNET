package main

import (
	"regexp"
	"sync"
	"time"
)

// (2.5.8) A cop's words that are an arrest or a call-in: the wanted level follows them (dialogue.go).
var (
	copArrestRe = regexp.MustCompile(`(?i)\b(you'?re|you are|you'?re still|you are still|consider yourself) under arrest\b` +
		`|\b(i'?m|i am|we'?re|we are) (placing you under arrest|arresting you|arresting a\b|taking you in|bringing you in|booking you|calling (it|this|you) in|calling for backup)` +
		`|\bi'?m arresting\b|\bhands (on|behind) (the car|the hood|your head|your back)\b` +
		`|\bwe'?re going (down )?to the station\b|\bget in the (squad |patrol |cop )?car\b.{0,40}\bstation\b` +
		`|\b(called|calling) (it|you) in\b|\bdispatch,? (i need|send|requesting)\b`)
	copNotArrestRe = regexp.MustCompile(`(?i)\b(not|n't|never|won'?t|no need to|if you|unless|or i'?ll|or i will|before i)\b[^.!?]{0,24}\b(arrest|taking you in|bringing you in|call(ing)? (it|you) in|cuff)`)
	copCallMu      sync.Mutex
	copCallAt      = map[string]time.Time{}
)

// copArrestLine: the line arrests the player or calls him in (a threat of it, "or I'll arrest you", isn't one).
func copArrestLine(s string) bool {
	return copArrestRe.MatchString(s) && !copNotArrestRe.MatchString(s)
}

// copCallInOnce: one call-in per cop in 3 minutes (the same arrest said again isn't another crime).
func copCallInOnce(id string) bool {
	copCallMu.Lock()
	defer copCallMu.Unlock()
	if t, ok := copCallAt[id]; ok && time.Since(t) < 3*time.Minute {
		return false
	}
	copCallAt[id] = time.Now()
	return true
}

func playerWantedNow() bool {
	s := currentWorld()
	return s != nil && wanted(s)
}
