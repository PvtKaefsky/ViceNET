package main

// "Here, take this", "give me your gun": the game's own hand-over (handover.go) where the two stand together and the real
// thing is in a hand, or a gun is on them. Otherwise it goes the older way, as before.

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

const handNearM = 3 // as in the plugin (HAND_NEAR_M)

var (
	// "this", "what's in your hand": whatever is there
	handAnyRe  = regexp.MustCompile(`(?i)^\W*(?:(?:it|this|that|these|those|thing|item|stuff|something|one|the|what|you|i|have|has|got|in|my|your|his|her|their|hand|hands|holding|is|are|'s|'re|'m)\W*)*$`)
	handFoodRe = regexp.MustCompile(`(?i)\b(drinks?|sips?|beverage|coffee|beers?|water|soda|juice|wine|champagne|cocktails?|shots?|food|snacks?|bites?|meal|sandwich|burger|chips|candy|chocolate|fruit|pizza|tacos?|donut|ice cream)\b`)
	handSmoke  = regexp.MustCompile(`(?i)\b(smokes?|cigs?)\b`)
	handWeed   = regexp.MustCompile(`(?i)\b(blunts?|spliffs?|weed)\b`)
)

func handWords(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(" \t,.;:!?'\"()-/", r) }) {
		if w = strings.TrimSuffix(w, "s"); len(w) > 3 {
			out[w] = true
		}
	}
	return out
}

// sameHandThing: is what was said the thing in the hand? Only then does the real one change hands: "take my sunglasses" with a
// coffee in the hand must not hand over the coffee. (The game's names are in its own language, so any food or drink will do
// for one; what is noted down is the one that really went.)
func sameHandThing(said string, held uint32) bool {
	if handAnyRe.MatchString(said) {
		return true
	}
	name := handThingName(held)
	theirs := handWords(name)
	for w := range handWords(said) {
		if theirs[w] {
			return true
		}
	}
	switch {
	case foodName(held) != "":
		return handFoodRe.MatchString(said)
	case name == "Joint":
		return handSmoke.MatchString(said) || handWeed.MatchString(said)
	case name == "Cigarette" || name == "Cigar":
		return handSmoke.MatchString(said)
	}
	return false
}

// thingInHand: what the giver holds right now that isn't a weapon, 0 for nothing.
func thingInHand(id string, give bool) uint32 {
	dir := "take"
	if give {
		dir = "give"
	}
	req, ch := newReq()
	sendCmd("PHAND", req, id, dir, "look")
	b, err := awaitReply(req, ch, 1500*time.Millisecond)
	var r struct {
		OK   bool   `json:"ok"`
		Item uint32 `json:"item"`
	}
	if err != nil || json.Unmarshal(b, &r) != nil || !r.OK {
		return 0
	}
	return r.Item
}

func canHandOver(s *Snapshot, id string) bool {
	if s == nil || s.Player.Veh {
		return false
	}
	p, ok := s.ped(id)
	return ok && onFoot(p) && s.distToPlayer(p) <= handNearM
}

// talkHandover: said in talk. instead: the older way, for when they are apart, in a car, or the game refuses.
func talkHandover(s *Snapshot, n NPC, give bool, what, said string, guns []uint32, instead func()) {
	if !gameConnected() || !canHandOver(s, n.ID) || (what == "gun" && partsOff()) {
		instead()
		return
	}
	go func() {
		if what == "item" {
			if held := thingInHand(n.ID, give); held == 0 || !sameHandThing(said, held) {
				instead()
				return
			}
		} else if len(guns) == 0 { // none named: what they really have
			l, _ := gunsOn(n.ID)
			for _, g := range l {
				guns = append(guns, g.Hash)
			}
		}
		err := gameHandover(n, give, what, guns, said)
		if err == nil {
			return
		}
		if err.Error() == handBusyWhy { // the same line twice, or the menu at that moment: it is being handed over already
			docWrite("action", "the hand-over with "+n.Name+" said in talk: "+handBusyWhy)
			return
		}
		docWrite("action", "the game's hand-over with "+n.Name+" ("+what+"): "+err.Error()+"; done the older way")
		instead()
	}()
}
