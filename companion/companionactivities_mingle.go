package main

// (2.5.8) Mingle: a companion goes up to people nearby on their own and starts real conversations (the usual
// dialogue: requestSpeak and npcRespondT, the other person answers or doesn't), one person at a time, then comes
// back. Preparing → SeekingPerson → Approaching → Conversing → EvaluatingNextActivity → ... → Returning →
// Completed. The walk is the locomotion controller's approach (ACT approach), confirmed by its own request and by
// where both really are. Nobody becomes a friend just by being picked: what the conversation does is what counts.

import (
	"fmt"
	"hash/fnv"
	"math"
	"strings"
	"time"
)

const (
	mingleSearchM      = 30.0 // who they look for
	mingleArriveM      = 2.6
	mingleApproachTime = 60 * time.Second
	mingleMaxTalks     = 3 // people, then they've done what they wanted
)

type MingleCandidate struct {
	EntityID string
	NPCKey   string
	Distance float64
	Score    float64
}

func execMingle(id, key string) {
	st, err := beginCompanionActivity(id, key, "Mingle")
	if err != nil {
		completeCompanionOrder(id, key, false, err.Error())
		return
	}
	defer releaseActivityTarget(st)
	activityPhase(st, phPreparing)
	talked, empty := 0, 0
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
		if activityMustPause(s, n) { // the player is talking with them: that comes first
			activityPhase(st, "talking with you")
			if !activitySleep(st, 3*time.Second) {
				return
			}
			continue
		}
		activityPhase(st, phSeeking)
		t, found := chooseMingleTarget(st, mingleCandidates(s, n, st))
		if !found {
			empty++
			if empty >= 3 {
				returnCompanionActivity(st, map[bool]string{true: "nobody else around to talk to", false: "nobody around to talk to"}[talked > 0])
				return
			}
			activityPhase(st, phLooking)
			if !activitySleep(st, activityDecisionInterval()) {
				return
			}
			continue
		}
		empty = 0
		if !reserveActivityTarget(st, t.EntityID) {
			st.RecentTargets[t.EntityID] = time.Now() // another companion is on them
			continue
		}
		docWrite("activity", fmt.Sprintf("[ACTIVITY] %s selected social target %s (%.0f m, score %.2f, order %s)", n.Name, npcName(t.EntityID), t.Distance, t.Score, st.OrderID))
		if !approachMingleTarget(st, n, t.EntityID) {
			st.Failures++
			st.RecentTargets[t.EntityID] = time.Now()
			releaseActivityTarget(st)
			if !activitySleep(st, 3*time.Second) {
				return
			}
			continue
		}
		startMingleConversation(st, n, t.EntityID)
		res := waitForMingleConversation(st, n, t.EntityID)
		finishMingleInteraction(st, n, t.EntityID, res)
		if res.opened {
			talked++
		}
		if talked >= mingleMaxTalks {
			returnCompanionActivity(st, fmt.Sprintf("talked with %d people", talked))
			return
		}
		activityPhase(st, phEvaluating)
		if !activitySleep(st, time.Duration(4+stableJitter(st.OrderID, fmt.Sprint(talked))%5)*time.Second) {
			return
		}
	}
}

func activityDecisionInterval() time.Duration {
	v := C().CompanionActivityDecisionIntervalS
	if v <= 0 {
		v = 15
	}
	return time.Duration(max(5, min(v, 120))) * time.Second
}

func activityTargetCooldown() time.Duration {
	v := C().CompanionActivityTargetCooldownS
	if v <= 0 {
		v = 300
	}
	return time.Duration(max(30, min(v, 3600))) * time.Second
}

// activityMustPause: the player is talking with them right now (their answer comes first, then the activity
// goes on if it still fits).
func activityMustPause(s *Snapshot, n NPC) bool {
	said, at := lastPlayerLineTo(n.ID)
	return said != "" && time.Since(at) < 20*time.Second
}

func stableJitter(a, b string) int {
	h := fnv.New32a()
	fmt.Fprintf(h, "%s|%s", a, b)
	return int(h.Sum32() % 1000)
}

// mingleCandidates: people nearby who could be talked to now, scored.
func mingleCandidates(s *Snapshot, n NPC, st *CompanionActivityState) []MingleCandidate {
	me, ok := s.ped(n.ID)
	if !ok {
		return nil
	}
	r := activityRadius()
	var out []MingleCandidate
	for _, q := range s.Peds {
		if q.ID == n.ID || q.Dead || !q.Human || q.Veh || q.Combat || q.Flee || q.Ragdoll || unconscious(q) || q.Prot || q.PC != 0 || q.Follower || q.Guard {
			continue
		}
		if isCompanionNow(s, q.ID) || pairedAgeOK(q.ID) != "" { // never another companion, never a minor
			continue
		}
		if mingleMoving(q) { // (2.5.11) someone walking by isn't someone to go up to: following them was a stop-and-go chase
			continue
		}
		d := pedDist(me, q)
		if d > mingleSearchM || math.Abs(q.Z-me.Z) > 3 || math.Hypot(q.X-st.AnchorX, q.Y-st.AnchorY) > r {
			continue
		}
		if t, ok := st.RecentTargets[q.ID]; ok && time.Since(t) < activityTargetCooldown() {
			continue
		}
		if _, af := afraidState(q.ID); af {
			continue
		}
		if _, agg := aggressorOf(q.ID); agg || bizVisitorOf(q.ID) != nil || inPlayerConvo(s, q.ID) || activityTargetTaken(q.ID) {
			continue
		}
		out = append(out, MingleCandidate{EntityID: q.ID, NPCKey: npcSnapshot(q.ID).Key, Distance: d, Score: scoreMingleCandidate(s, n, st, q, d)})
	}
	return out
}

var outgoingWords = []string{"outgoing", "social", "friendly", "charming", "charismatic", "talkative", "flirt", "extrovert", "bubbly", "warm", "chatty", "confident", "playful"}
var reservedWords = []string{"shy", "reserved", "introvert", "quiet", "loner", "awkward", "aloof", "guarded", "withdrawn", "private", "cold"}

func traitsHave(n NPC, words []string) bool {
	t := strings.ToLower(strings.Join(n.Traits, " "))
	for _, w := range words {
		if strings.Contains(t, w) {
			return true
		}
	}
	return false
}

// scoreMingleCandidate: proximity 25%, availability 25%, familiarity 15%, personality 15%, the moment 10%,
// novelty 10%, and a small variation that stays the same for this order and person.
func scoreMingleCandidate(s *Snapshot, n NPC, st *CompanionActivityState, q Ped, d float64) float64 {
	prox := 1 - math.Min(d/mingleSearchM, 1)
	avail := 1.0
	if inTalk(q.ID) {
		avail -= 0.6 // talking with someone else already
	}
	o := npcSnapshot(q.ID)
	fam := 0.0
	if o.Key != "" {
		r := getRelation(n.Key, o.Key)
		fam = math.Min(r.Familiarity/100, 1)
		if r.Affinity < -20 {
			avail -= 0.7 // someone they don't get on with: not who they go up to for fun
		}
	}
	pers := 0.5
	if o.Key != "" {
		switch {
		case traitsHave(n, outgoingWords) && traitsHave(o, outgoingWords):
			pers = 1
		case traitsHave(n, reservedWords) && traitsHave(o, outgoingWords):
			pers = 0.3
		}
	}
	moment := 0.5
	if m := strings.ToLower(o.Mood); strings.Contains(m, "relax") || strings.Contains(m, "happy") || strings.Contains(m, "cheer") || strings.Contains(m, "amused") {
		moment = 1
	} else if strings.Contains(m, "angry") || strings.Contains(m, "annoy") || strings.Contains(m, "upset") {
		moment = 0.1
	}
	novelty := 1.0
	if o.Key != "" {
		if r := getRelation(n.Key, o.Key); !r.Last.IsZero() && time.Since(r.Last) < 10*time.Minute {
			novelty = 0.3
		}
	}
	return 0.25*prox + 0.25*math.Max(avail, 0) + 0.15*fam + 0.15*pers + 0.10*moment + 0.10*novelty + float64(stableJitter(st.OrderID, q.ID))/20000
}

func chooseMingleTarget(st *CompanionActivityState, l []MingleCandidate) (MingleCandidate, bool) {
	best, ok := MingleCandidate{}, false
	for _, c := range l {
		if c.Score < 0.2 {
			continue
		}
		if !ok || c.Score > best.Score {
			best, ok = c, true
		}
	}
	return best, ok
}

// mingleMoving (2.5.11): walking, running or the like: the snapshot's movement, or (2.5.12) having covered a metre or
// more in the last 2 s (the movement field is often empty)
func mingleMoving(q Ped) bool {
	switch q.Mv {
	case "still":
		return false
	case "":
		return pedMovingNow(q.ID)
	}
	return true
}

// approachMingleTarget: the locomotion controller's approach, owned by this activity: true once they're really
// next to the person (the controller's own new request, never an older one, and where both are now). (2.5.11) Someone
// who walks off isn't followed: after 4 s without getting closer while they're on the move, the walk over ends
// (approach_cancel: only that walk; a companion's own follow takes over).
func approachMingleTarget(st *CompanionActivityState, n NPC, target string) bool {
	ok := approachMingleTargetRun(st, n, target)
	if !ok {
		sendCmd("ACT", "approach_cancel", n.ID, target, "")
		sendCmd("ACT", "talk_hold", n.ID, target, "0")
	}
	return ok
}

func approachMingleTargetRun(st *CompanionActivityState, n NPC, target string) bool {
	activityPhase(st, phApproaching)
	old := locoNow(n.ID)
	sendCmd("ACT", "approach", n.ID, target, "walk")
	docWrite("activity", fmt.Sprintf("[ACTIVITY] %s: locomotion request started toward %s (order %s)", n.Name, npcName(target), st.OrderID))
	deadline := time.Now().Add(mingleApproachTime)
	started := time.Now()
	best := -1.0
	bestAt := time.Now()
	for time.Now().Before(deadline) {
		if !activitySleep(st, 500*time.Millisecond) {
			return false
		}
		if _, _, ok := activityLive(st); !ok {
			return false
		}
		s := currentWorld()
		if s == nil {
			continue
		}
		p, ok1 := s.ped(n.ID)
		q, ok2 := s.ped(target)
		if !ok1 || !ok2 || q.Dead || q.Veh || q.Combat || q.Flee || p.Combat || p.Veh {
			return false
		}
		if math.Hypot(q.X-st.AnchorX, q.Y-st.AnchorY) > activityRadius()+10 {
			return false // they walked off out of the area: not chased
		}
		if pedDist(p, q) <= mingleArriveM {
			docWrite("activity", fmt.Sprintf("[ACTIVITY] %s: arrival verified next to %s", n.Name, npcName(target)))
			return true
		}
		if d := pedDist(p, q); best < 0 || d < best-1 {
			best, bestAt = d, time.Now()
		}
		if mingleMoving(q) && time.Since(started) > 4*time.Second && time.Since(bestAt) > 4*time.Second {
			docWrite("activity", fmt.Sprintf("[ACTIVITY] %s: %s is walking away: not followed", n.Name, npcName(target)))
			return false
		}
		if ls := locoNow(n.ID); ls.Req != old.Req && (ls.State == "failed" || ls.State == "cancelled" || ls.State == "refused") {
			docWrite("activity", fmt.Sprintf("[ACTIVITY] %s: the walk to %s %s (%s)", n.Name, npcName(target), ls.State, ls.Why))
			return false
		}
	}
	return false
}

// startMingleConversation: the opening, through the usual dialogue (the other person answers in theirs).
func startMingleConversation(st *CompanionActivityState, n NPC, target string) {
	activityPhase(st, phConversing)
	other := npcSnapshot(target)
	knows := other.Key != "" && (getRelation(n.Key, other.Key).Familiarity > 0)
	trig := "(You walked over to this person to socialise. You don't know them: begin a short, natural conversation, introduce yourself if it fits. Don't assume their name or act as if you've met before.)"
	if knows {
		trig = fmt.Sprintf("(You walked over to %s, someone you know, to catch up. Begin a short, natural conversation.)", other.Name)
	}
	// a conversation intent owned by this activity, unless they already owe someone something important
	if ci, ok := openIntent(n.ID); !ok || !ci.Required || !ci.DeliveredAt.IsZero() {
		registerIntent(convIntent{Live: n.ID, Target: target, Source: "mingle:" + st.OrderID, Reason: "socialise with someone nearby", WantReply: true, Opening: trig})
		retagIntent(n.ID, func(ci *convIntent) { ci.Topic = "" }) // any line to them carries it
	}
	orderID, key, gen := st.OrderID, st.CompanionKey, st.EntityGen
	requestSpeak(P2Urgent, "mingle:"+orderID, trig, 0, func(t *SpeechTurn) {
		// asked again when its turn comes: the same order, person and body, the other person still there
		if !activityOwns(orderID, key, gen) {
			return
		}
		if w := currentWorld(); w != nil {
			if q, ok := w.ped(target); !ok || q.Dead {
				return
			}
		}
		npcRespondT(n.ID, target, trig, 1, t)
	})
}

func activityOwns(orderID, key string, gen int) bool {
	actStMu.Lock()
	st := actStates[orderID]
	actStMu.Unlock()
	if st == nil || st.CompanionKey != key || st.EntityGen != gen {
		return false
	}
	select {
	case <-st.stop:
		return false
	default:
		return entityGenOf(key) == gen
	}
}

type mingleResult struct {
	opened  bool // their opening was really said
	replies int  // lines the other person said back
	lines   int
	why     string
}

// waitForMingleConversation: until it ends by itself, reaches the line limit, the other person leaves, or nothing
// comes for a while.
func waitForMingleConversation(st *CompanionActivityState, n NPC, target string) mingleResult {
	maxLines := C().CompanionActivityMaxConversationLines
	if maxLines <= 0 {
		maxLines = 6
	}
	maxLines = max(2, min(maxLines, 20))
	t0 := time.Now()
	last := t0
	var r mingleResult
	for {
		if !activitySleep(st, time.Second) {
			r.why = "called off"
			return r
		}
		nn, _, ok := activityLive(st)
		if !ok {
			r.why = "called off"
			return r
		}
		lines, replies, opened, at := 0, 0, false, time.Time{}
		for _, d := range lastDLines(80) {
			if d.Time.Before(t0) {
				continue
			}
			switch {
			case d.SpeakerID == nn.ID && d.TargetID == target:
				lines++
				opened = true
			case d.SpeakerID == target && d.TargetID == nn.ID:
				lines++
				replies++
			default:
				continue
			}
			if d.Time.After(at) {
				at = d.Time
			}
		}
		if at.After(last) {
			last = at
		}
		r.lines, r.replies, r.opened = lines, replies, opened
		s := currentWorld()
		if s != nil {
			if why := activityShouldReturn(s, nn, st); why != "" {
				r.why = why
				return r
			}
			p, ok1 := s.ped(nn.ID)
			q, ok2 := s.ped(target)
			if !ok2 || q.Dead || (ok1 && pedDist(p, q) > 10) {
				r.why = "they left"
				return r
			}
		}
		switch {
		case lines >= maxLines:
			r.why = "a natural end"
			return r
		case !opened && time.Since(t0) > 40*time.Second:
			r.why = "the opening never came"
			return r
		case opened && time.Since(last) > 25*time.Second:
			r.why = "the conversation ran out"
			return r
		case time.Since(t0) > 3*time.Minute:
			r.why = "long enough"
			return r
		}
	}
}

// finishMingleInteraction: the person is let go, not gone up to again for a while; what really happened is theirs
// to remember (an opening that got no answer is a real experience too).
func finishMingleInteraction(st *CompanionActivityState, n NPC, target string, r mingleResult) {
	name := npcName(target)
	releaseActivityTarget(st)
	st.RecentTargets[target] = time.Now()
	if ci, ok := openIntent(n.ID); ok && ci.Source == "mingle:"+st.OrderID {
		state := "completed"
		if !r.opened {
			state = "cancelled"
		}
		endIntent(n.ID, state, "the Mingle conversation ended ("+r.why+")")
	}
	docWrite("activity", fmt.Sprintf("[ACTIVITY] %s: conversation with %s completed (%d lines, %d from them: %s)", n.Name, name, r.lines, r.replies, r.why))
	switch {
	case !r.opened:
		st.Failures++
	case r.replies == 0:
		recordVerifiedActivity(st, "tried talking to "+name+", who didn't really answer",
			"While mingling you went up to "+name+" and spoke to them, but they barely answered you.", target)
	default:
		recordVerifiedActivity(st, "talked with "+name,
			fmt.Sprintf("While mingling you went up to %s and the two of you talked for a bit.", name), target)
	}
}
