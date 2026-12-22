package main

import "strings"

// calledFar returns the companion a line opens by calling, as in "Kyle, come here", where they are out of the player's
// earshot and nobody in it has that name. Otherwise it returns "".
func calledFar(s *Snapshot, line string) string {
	if s == nil {
		return ""
	}
	said, _ := splitWhisper(line)
	low := strings.ToLower(heardNames(said))
	called := func(id string) bool {
		name := npcName(id)
		first, _, _ := strings.Cut(name, " ")
		for _, n := range []string{name, first} {
			if rest, ok := strings.CutPrefix(low, strings.ToLower(n)); ok && n != "" && (rest == "" || strings.ContainsRune(",.!?:", rune(rest[0]))) {
				return true
			}
		}
		return false
	}
	for _, p := range earshot(s, len(s.Peds), "") {
		if called(p.ID) {
			return ""
		}
	}
	for _, p := range s.Peds {
		if !p.Dead && isCompanionNow(s, p.ID) && called(p.ID) {
			return p.ID
		}
	}
	return ""
}

// unheardNotice returns the notice for a line that nobody hears. An attack order for a companion out of earshot is
// dropped, so no other companion carries it out.
func unheardNotice(line string) string {
	if id := calledFar(currentWorld(), line); id != "" {
		clearAttackOrder()
		logf("%s is called by name and can't hear the player", npcName(id))
		return displayName(npcName(id)) + " can't hear you"
	}
	return "Nobody close enough heard you. Walk up to someone."
}
