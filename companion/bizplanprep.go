package main

// (2.2.69) A visit's endings get their missions when the visit is PLANNED, not only once the visitors walk up.
// A visit with a real person at its head (someone ViceNet keeps) has each ending that leads somewhere written as a
// checked draft mission as soon as it's on the calendar: you can look at each one (steps, people, places, pay and
// the quest system's own payload) on Missions & Hangouts → Business visits before they come. When they arrive the
// drafts become that visit's; when it's decided, the ending's mission starts (or waits for the time it names) and the
// others are thrown away; a visit called off or missed throws them all away. A visit whose people nobody keeps yet
// (made up for it) gets its drafts when they arrive, as before.

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

func planFollowable(pk bizPick) []string {
	var out []string
	ev := &bizEvent{Outcomes: pk.Outcomes, IfNoDo: pk.IfNoDo}
	for _, id := range bizEndings {
		if bizFollowFor(ev, id) != "" && !(id == "refuse" && pk.IfNoDo == "attack") {
			out = append(out, id)
		}
	}
	return out
}

// bizPlanAdded: a visit on the calendar: its ID now, and its endings' missions if it has a real person leading it.
func bizPlanAdded(p *bizPlan) {
	if p == nil {
		return
	}
	bizMu.Lock()
	if p.Done {
		bizMu.Unlock()
		return
	}
	if p.UID == "" {
		p.UID = storyUID("business", int(time.Now().UnixNano()%100000), time.Now())
	}
	pk, uid := p.Pick, p.UID
	bizMu.Unlock()
	if !prepFollowUpsOn() || len(pk.VisitorKeys) == 0 {
		return
	}
	g, ok := personaByKey(pk.VisitorKeys[0])
	if !ok || g.Deceased || g.VNID == "" {
		return
	}
	l := planFollowable(pk)
	if len(l) == 0 {
		return
	}
	prepSweep.Do(dropOldPreps)
	ev := &bizEvent{Outcomes: pk.Outcomes}
	bizPrepMu.Lock()
	p.preps = map[string]*bizPrep{}
	for _, id := range l {
		p.preps[id] = &bizPrep{Outcome: id, Plan: bizFollowFor(ev, id), State: "preparing", done: make(chan struct{}), leader: g.Key}
	}
	bizPrepMu.Unlock()
	cx := followCtx{UID: uid, Group: pk.Group, Place: p.Place, Purpose: pk.Purpose, IfYes: pk.IfYes, IfNo: pk.IfNo}
	for _, id := range l {
		bizPrepMu.Lock()
		pp := p.preps[id]
		bizPrepMu.Unlock()
		if pp == nil {
			continue
		}
		bizMu.Lock()
		gone := p.Done
		bizMu.Unlock()
		if gone {
			prepSet(pp, func() { pp.State = "dropped" })
		} else {
			waitPlayerFirst(15 * time.Second)
			prepSet(pp, func() { pp.Tries++ })
			_ = makeFollowUpFor(cx, g, pp)
		}
		close(pp.done)
	}
	bizMu.Lock()
	gone := p.Done && !p.Spawned
	bizMu.Unlock()
	if gone { // called off while they were being written
		bizPlanDropPreps(p, "the visit was called off")
	}
}

// bizPlanOf: the plan a visit that's just arriving came from (nil = none: a test visit, or not found).
func bizPlanOf(ev *bizEvent) *bizPlan {
	bizMu.Lock()
	defer bizMu.Unlock()
	for _, p := range bizPlans {
		if p.Spawned && !p.Done && (p.Ev == nil || p.Ev == ev) && strings.EqualFold(p.Place, ev.Place) && p.Pick.Purpose == ev.Purpose {
			return p
		}
	}
	return nil
}

// bizAdoptPlanPreps: the drafts made at planning become the arriving visit's (their missions now carry its ID).
func bizAdoptPlanPreps(ev *bizEvent) int {
	p := bizPlanOf(ev)
	if p == nil {
		return 0
	}
	bizPrepMu.Lock()
	n := 0
	if ev.preps == nil {
		ev.preps = map[string]*bizPrep{}
	}
	var ids []string
	for id, pp := range p.preps {
		if pp.State == "dropped" {
			continue
		}
		ev.preps[id] = pp
		ids = append(ids, pp.QuestID)
		n++
	}
	p.preps = nil
	bizPrepMu.Unlock()
	if ev.UID != "" {
		questMu.Lock()
		for _, qid := range ids {
			if q := questByID[qid]; q != nil {
				q.StoryID = ev.UID
			}
		}
		saveQuestsLocked()
		questMu.Unlock()
	}
	return n
}

// bizPlanDropPreps: a planned visit that won't happen: its drafts go.
func bizPlanDropPreps(p *bizPlan, why string) {
	bizPrepMu.Lock()
	var l []*bizPrep
	for _, pp := range p.preps {
		l = append(l, pp)
	}
	bizPrepMu.Unlock()
	for _, pp := range l {
		<-pp.done
		dropFollowUp(pp, why)
	}
	if len(l) > 0 {
		docWrite("intel", fmt.Sprintf("%s: %s: its prepared follow-up missions were thrown away", p.UID, why))
	}
}

// planPrepViews: a planned visit's follow-ups as the page shows them.
func planPrepViews(p *bizPlan) []map[string]any {
	bizPrepMu.Lock()
	var l []bizPrep
	for _, id := range bizEndings {
		if pp := p.preps[id]; pp != nil {
			l = append(l, *pp)
		}
	}
	bizPrepMu.Unlock()
	out := []map[string]any{}
	for _, pp := range l {
		out = append(out, prepView(pp))
	}
	return out
}

// storyQuestViews: the missions a visit set off, after the fact (by its ID: they outlive the session).
func storyQuestViews(uid string) []map[string]any {
	if uid == "" {
		return nil
	}
	var out []map[string]any
	for _, q := range allQuests() {
		if q.StoryID != uid {
			continue
		}
		v := prepView(bizPrep{QuestID: q.ID, State: string(q.Status), Payload: questPayload(q)})
		out = append(out, v)
	}
	return out
}

// removeBizPlan (2.2.70): one visit off the calendar by its ID (or its row among the ones coming up): a planned one
// is called off with its prepared missions; one going on ends now, the visitors leave and nothing comes of it.
func removeBizPlan(uid string, idx int) (string, error) {
	bizMu.Lock()
	var p *bizPlan
	i := 0
	for _, x := range bizPlans {
		if x.Done {
			continue
		}
		if (uid != "" && (x.UID == uid || (x.Ev != nil && x.Ev.UID == uid))) || (uid == "" && i == idx) {
			p = x
			break
		}
		i++
	}
	if p == nil {
		bizMu.Unlock()
		return "", errors.New("that visit isn't coming up any more")
	}
	what := p.Pick.Group + " at " + p.Place
	if p.Spawned && p.Ev != nil {
		ev := p.Ev
		bizMu.Unlock()
		if ev.removed == nil {
			bizMu.Lock()
			p.Done = true
			bizMu.Unlock()
			bizLeave(ev)
		} else {
			ev.removed.Store(true)
		}
		docWrite("intel", firstNonEmpty(ev.UID, p.UID)+": removed on the dashboard while it was going on: they leave")
		return what + ": removed (they're leaving)", nil
	}
	p.Done = true
	bizMu.Unlock()
	go bizPlanDropPreps(p, "the visit was removed")
	docWrite("intel", p.UID+": removed on the dashboard before it happened")
	return what + ": removed", nil
}
