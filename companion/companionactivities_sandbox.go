package main

// (2.5.8) Sandbox: a companion does their own thing nearby, picked from what the game can really do right there
// (localThingsFor: a seat or spot, what people around are doing, a counter with someone serving), or a chat with
// someone (Mingle's approach and opening). Picked by who they are (traits), how they feel (mood) and what they did
// last (never the same thing twice in a row, and nothing done lately), without an AI call: it works with the AI
// off. Only what the game confirms counts as done: a scenario that ran its time, a service asked for at a counter,
// a conversation that was really opened. Nothing is bought, called or visited in words only.

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const sandboxMaxDone = 5 // things, then they've had their time

type SandboxOpportunity struct {
	ID          string
	Kind        string // social | rest | local_activity | service
	Label       string
	TargetID    string // social: the person
	LocalThing  string // the LocalThing's stable ID
	X, Y, Z     float64
	Score       float64
	MaxDuration time.Duration
}

func execSandbox(id, key string) {
	st, err := beginCompanionActivity(id, key, "Sandbox")
	if err != nil {
		completeCompanionOrder(id, key, false, err.Error())
		return
	}
	defer releaseActivityTarget(st)
	activityPhase(st, phPreparing)
	empty := 0
	for {
		n, _, ok := activityLive(st)
		if !ok {
			return
		}
		s := currentWorld()
		if s == nil {
			if !activitySleep(st, 2*time.Second) {
				return
			}
			continue
		}
		if why := activityShouldReturn(s, n, st); why != "" {
			if why == phDanger {
				activityPhase(st, phDanger)
			}
			returnCompanionActivity(st, why)
			return
		}
		if activityMustPause(s, n) {
			activityPhase(st, "talking with you")
			if !activitySleep(st, 3*time.Second) {
				return
			}
			continue
		}
		if time.Since(st.busyAt) > 5*time.Minute {
			sandboxBusy(st, n) // (2.5.12) still on their own: no following, however long it goes on
		}
		activityPhase(st, phLooking)
		chosen, found := chooseSandboxOpportunity(n, st, collectSandboxOpportunities(s, n, st))
		if !found {
			// (2.5.12) nothing to do right now isn't a reason to come back: they stay where they are and look again
			empty++
			if empty == 3 {
				docWrite("activity", fmt.Sprintf("[ACTIVITY] %s: nothing to do right here for now; staying around (order %s)", n.Name, st.OrderID))
			}
			if !activitySleep(st, activityDecisionInterval()) {
				return
			}
			continue
		}
		empty = 0
		ok, what := executeSandboxOpportunity(st, n, chosen)
		finishSandboxOpportunity(st, chosen, ok, what)
		if _, o, live := activityLive(st); !live || time.Now().After(o.ActivityUntil) {
			if live {
				returnCompanionActivity(st, "the time was up")
			}
			return
		}
		if !activitySleep(st, time.Duration(5+stableJitter(st.OrderID, chosen.ID)%6)*time.Second) {
			return
		}
	}
}

// collectSandboxOpportunities: what is really around them now (the game's data and the people there).
func collectSandboxOpportunities(s *Snapshot, n NPC, st *CompanionActivityState) []SandboxOpportunity {
	p, ok := s.ped(n.ID)
	if !ok {
		return nil
	}
	r := activityRadius()
	var out []SandboxOpportunity
	things := localThingsFor(s, p)
	localMu.Lock()
	localThings[n.Key] = things // LocalInteraction finds its target in the list shown last
	localMu.Unlock()
	for _, t := range things {
		kind := ""
		switch t.Kind {
		case "seat":
			kind = "rest"
		case "do":
			kind = "local_activity"
		case "shop":
			kind = "service"
		default:
			continue // a positioned thing with no verified scenario: nothing to really do there
		}
		if math.Hypot(t.X-st.AnchorX, t.Y-st.AnchorY) > r {
			continue
		}
		if _, done := localDoneAgo(n.Key, t.Label); done {
			continue
		}
		out = append(out, SandboxOpportunity{ID: "L:" + t.ID, Kind: kind, Label: t.Label, LocalThing: t.ID, X: t.X, Y: t.Y, Z: t.Z})
	}
	if c, ok := chooseMingleTarget(st, mingleCandidates(s, n, st)); ok {
		q, _ := s.ped(c.EntityID)
		out = append(out, SandboxOpportunity{ID: "P:" + c.EntityID, Kind: "social", Label: "a chat with " + npcName(c.EntityID), TargetID: c.EntityID, X: q.X, Y: q.Y, Z: q.Z})
	}
	for i := range out {
		out[i].Score = scoreSandboxOpportunity(n, st, p, out[i])
	}
	return out
}

// scoreSandboxOpportunity: availability + personality + feelings + what they did lately - repetition - distance.
func scoreSandboxOpportunity(n NPC, st *CompanionActivityState, me Ped, op SandboxOpportunity) float64 {
	score := map[string]float64{"social": 0.5, "rest": 0.45, "local_activity": 0.5, "service": 0.4}[op.Kind]
	outgoing, reserved := traitsHave(n, outgoingWords), traitsHave(n, reservedWords)
	switch op.Kind {
	case "social":
		if outgoing {
			score += 0.3
		}
		if reserved {
			score -= 0.2
		}
	case "rest", "local_activity":
		if reserved {
			score += 0.2
		}
	}
	m := strings.ToLower(n.Mood)
	switch {
	case strings.Contains(m, "upset") || strings.Contains(m, "sad") || strings.Contains(m, "tired") || strings.Contains(m, "shaken") || strings.Contains(m, "stress"):
		if op.Kind == "rest" {
			score += 0.25 // something quiet after a bad time
		}
		if op.Kind == "social" {
			score -= 0.15
		}
	case strings.Contains(m, "happy") || strings.Contains(m, "excited") || strings.Contains(m, "bored") || strings.Contains(m, "playful"):
		if op.Kind == "social" || op.Kind == "service" {
			score += 0.15
		}
	}
	if t, ok := st.RecentActions[op.ID]; ok && time.Since(t) < 15*time.Minute {
		score -= 0.8 // the same thing again: no
	}
	if st.CurrentKind == op.Kind {
		score -= 0.25 // something different from last time
	}
	d := math.Hypot(op.X-me.X, op.Y-me.Y)
	score -= d / 120
	return score + float64(stableJitter(st.OrderID, op.ID))/20000
}

func chooseSandboxOpportunity(n NPC, st *CompanionActivityState, l []SandboxOpportunity) (SandboxOpportunity, bool) {
	best, ok := SandboxOpportunity{}, false
	for _, op := range l {
		if op.Score < 0.1 {
			continue
		}
		if !ok || op.Score > best.Score {
			best, ok = op, true
		}
	}
	return best, ok
}

// executeSandboxOpportunity: does it, and says whether the game confirmed it.
func executeSandboxOpportunity(st *CompanionActivityState, n NPC, op SandboxOpportunity) (bool, string) {
	st.RecentActions[op.ID] = time.Now()
	st.CurrentKind = op.Kind
	switch op.Kind {
	case "social":
		if !reserveActivityTarget(st, op.TargetID) {
			return false, ""
		}
		if !approachMingleTarget(st, n, op.TargetID) {
			releaseActivityTarget(st)
			st.RecentTargets[op.TargetID] = time.Now()
			return false, ""
		}
		startMingleConversation(st, n, op.TargetID)
		r := waitForMingleConversation(st, n, op.TargetID)
		finishMingleInteraction(st, n, op.TargetID, r) // records it when it really happened
		return false, ""                               // (already recorded there)
	default:
		activityPhase(st, phRelaxing)
		docWrite("activity", fmt.Sprintf("[ACTIVITY] %s selected local %s: %s (order %s)", n.Name, op.Kind, op.Label, st.OrderID))
		res := make(chan bool, 1)
		s := currentWorld()
		_, err := localInteractionWithOptions(s, n, op.LocalThing, "", LocalInteractionOptions{OwnerID: st.OrderID, ManageDetour: false,
			OnDone: func(ok bool) { res <- ok }})
		if err != nil {
			docWrite("activity", "[ACTIVITY] "+n.Name+": "+op.Label+": "+err.Error())
			return false, ""
		}
		select {
		case ok := <-res:
			return ok, op.Label
		case <-st.stop:
			sendCmd("ACT", "activity_cancel", n.ID, noID, "")
			return false, ""
		case <-time.After(3 * time.Minute):
			return false, ""
		}
	}
}

// verifySandboxOpportunity / finishSandboxOpportunity: what the game confirmed becomes theirs (memory, event); what
// didn't happen is only counted, never told as done.
func finishSandboxOpportunity(st *CompanionActivityState, op SandboxOpportunity, ok bool, what string) {
	if op.Kind == "social" {
		return
	}
	if !ok {
		st.Failures++
		return
	}
	place := strings.SplitN(what, " (", 2)[0]
	switch op.Kind {
	case "service":
		recordVerifiedActivity(st, "went up to "+place+" and asked for something", "With some time to yourself you went over to "+place+" and asked for something there.")
	case "rest":
		recordVerifiedActivity(st, "took a seat for a while", "With some time to yourself you found a spot nearby and settled there for a while.")
	default:
		w := place
		if i := strings.LastIndex(w, ": "); i >= 0 {
			w = w[i+2:] // "do what the man by the wall is doing: leaning" -> "leaning"
		}
		recordVerifiedActivity(st, "spent a while "+w, "With some time to yourself you spent a while nearby: "+w+".")
	}
}
