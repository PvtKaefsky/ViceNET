package main

import "regexp"

// (2.5.9) "Fuck off. Leave." to a companion, and they answer "Pura verga, man. I'm goin'.": that is them leaving.
// The AI gave no action, so they said they were going and stayed on as a companion (then wandered off to chat).
// Their words agreeing to go after being told to go run StopFollowing.
var (
	dismissRe = regexp.MustCompile(`(?i)\b(fuck off|piss off|get lost|beat it|go away|scram|get (the fuck |the hell )?out of (here|my face|my sight)|go home|you'?re fired|you'?re dismissed|dismissed|i don'?t need you( anymore| no more)?|you can go( now| home)?|get going|take off|we'?re done)\b` +
		`|(^|[.!?,;]\s*)(just |now |then |so |ok(ay)? |alright )?leave( now| already| then)?\s*([.!?]|$)`) // never a bare "go" or "get out" ("Go! Go!" in a getaway)
	notDismissRe = regexp.MustCompile(`(?i)\b(don'?t|do not|never|not|won'?t|can'?t)\s+(you\s+)?(leave|go|get out)\b|\bgo,? go\b|\bget (back )?in\b|\bthe car\b|\bkeep driving\b`)
	goingRe      = regexp.MustCompile(`(?i)\b(i'?m (go(ing|in'?)|leav(ing|in'?)|out|outta here|off|done|gone)|fine,? (i'?ll go|i'?m out|whatever)|i'?ll go|i'?ll leave|later\b|see (ya|you)|peace( out)?|bye|whatever,? (man|bro|then)|have it your way|suit yourself)\b`)
	stayingRe    = regexp.MustCompile(`(?i)\b(i'?m not (going|leaving|goin'?)|not going anywhere|i'?m staying|make me|no way|sorry,? (man|bro|i'?ll|i didn'?t))\b`)
)

// dismissedAndAgreed: the player just told them to go, and their answer goes.
func dismissedAndAgreed(said, reply string) bool {
	if said == "" || reply == "" || !dismissRe.MatchString(said) || notDismissRe.MatchString(said) {
		return false
	}
	return goingRe.MatchString(reply) && !stayingRe.MatchString(reply)
}
