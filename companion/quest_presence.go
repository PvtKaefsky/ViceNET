package main

// (2.2.7) Quests: the people in a step are where the step says, and the step says where.
//
//   - Where: a step about a person ("Meet Brandi at The Vault") gets the place it means. It's the step's own
//     locationKey; or a quest place the step's words name ("at The Vault", "at her place", "at work"); or the
//     place the step before it ends at (you drove there, the next person is there). The map icon and waypoint
//     go there until the person is in sight, then to the person.
//   - There: when you're within 180 m of that place and the person isn't there, they're brought: walked over
//     when they're near, placed there out of sight when far, or (gone from the world) made again there, out of
//     sight. Never in front of you, never a companion of yours.
//   - After: someone you drove somewhere gets out of your car and goes to the place; someone who came with you
//     for an escort goes back to their own life (unless they were your companion already).

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"
)

// personSteps: the steps about people, and their person params.
var personSteps = map[string][]string{
	"MeetNPC": {"actorId"}, "SpeakToNPC": {"actorId"}, "ReturnToNPC": {"actorId"}, "ReportBack": {"actorId"},
	"RecruitNPC": {"actorId"}, "PersuadeNPC": {"actorId"}, "ObtainInformation": {"actorId"}, "MakeDecision": {"actorId"},
	"IntroduceNPCs": {"actorId", "otherId"},
}

// endsAt: the steps that end at their location (the next step's people can be there).
var endsAt = map[string]bool{"GoToLocation": true, "VisitLocation": true, "RemainInArea": true, "TransportNPC": true, "EscortNPC": true, "AttendEvent": true}

// inferStepLocation: give step i the place it means when it has none (see the top). Changes o.Params only.
func inferStepLocation(q *Quest, i int) {
	if i < 0 || i >= len(q.Objectives) {
		return
	}
	o := q.Objectives[i]
	if o == nil || personSteps[o.Type] == nil || pStr(o, "locationKey") != "" {
		return
	}
	if o.Type == "ReportBack" && pStr(o, "how") == "text" {
		return
	}
	if o.Type == "MakeDecision" && pStr(o, "how") == "text" {
		return
	}
	set := func(k string) {
		if o.Params == nil {
			o.Params = map[string]any{}
		}
		o.Params["locationKey"] = k
	}
	desc := strings.ToLower(o.Description)
	who := stepActor(q, o)
	// 1. a quest place the words name
	if desc != "" {
		for k, l := range q.Locations {
			if l == nil {
				continue
			}
			lab := strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(l.Label, "Bar "), "the "))
			if len(lab) >= 4 && strings.Contains(desc, lab) {
				set(k)
				return
			}
			if p := strings.ToLower(l.Place); len(p) >= 4 && strings.Contains(desc, strings.TrimPrefix(p, "bar ")) {
				set(k)
				return
			}
		}
		for k, l := range q.Locations {
			if l == nil || l.ActorID == "" || l.ActorID != who {
				continue
			}
			lt := strings.ToLower(l.LocationType)
			if lt == "home" && (strings.Contains(desc, "home") || strings.Contains(desc, "place") || strings.Contains(desc, "apartment") || strings.Contains(desc, "house")) {
				set(k)
				return
			}
			if lt == "work" && (strings.Contains(desc, "work") || strings.Contains(desc, "shift") || strings.Contains(desc, "job")) {
				set(k)
				return
			}
		}
	}
	// 2. where the step before it ends
	for j := i - 1; j >= 0; j-- {
		p := q.Objectives[j]
		if p == nil {
			continue
		}
		if k := pStr(p, "locationKey"); k != "" && (endsAt[p.Type] || personSteps[p.Type] != nil) {
			set(k)
			return
		}
	}
}

// stepPeople: the people a step needs there in person (for presence).
func stepPeople(q Quest, o *QuestObjective) []string {
	if ps := personSteps[o.Type]; ps != nil {
		var out []string
		for _, k := range ps {
			id := pStr(o, k)
			if id == "" && k == "actorId" {
				id = q.GiverID
			}
			if id != "" {
				out = append(out, id)
			}
		}
		return out
	}
	return nil
}

func init() {
	for t := range personSteps {
		if h := objHandlers[t]; h != nil {
			h.Params = append(h.Params, objParam{"locationKey", "string", "where they are for this step (a key of the quest's locations). Left out: the place the step's words name, or where the step before ends", false})
		}
	}
}

var (
	presMu   sync.Mutex
	presLast = map[string]time.Time{} // step + person -> last time they were sent or brought
)

func runQuestPresence() {
	for {
		time.Sleep(3 * time.Second)
		if !isConnected() || !gameActive() {
			continue
		}
		questPresenceTick()
	}
}

func questPresenceTick() {
	s := currentWorld()
	if s == nil {
		return
	}
	for _, st := range liveSteps() {
		q, o := st.q, st.o
		l := q.Locations[pStr(&o, "locationKey")]
		if l == nil || !l.Resolved || personSteps[o.Type] == nil {
			continue
		}
		if math.Hypot(s.Player.X-l.X, s.Player.Y-l.Y) > 180 {
			continue
		}
		for _, who := range stepPeople(q, &o) {
			bringToStep(s, q, &o, l, who)
		}
	}
}

// bringToStep: who is at l (within 25 m), or on the way there.
func bringToStep(s *Snapshot, q Quest, o *QuestObjective, l *QuestLocation, who string) {
	n, ok := apiPerson(who)
	if !ok || n.Deceased || n.Following || n.Guard {
		return // a companion of yours comes with you: never moved by a quest
	}
	k := q.ID + "/" + o.ID + "/" + who
	presMu.Lock()
	last := presLast[k]
	presMu.Unlock()
	id, here := "", false
	if n.ID != "" {
		if p, ok := s.ped(n.ID); ok && !p.Dead {
			id, here = n.ID, true
		}
	}
	if !here {
		if x, ok := inWorld(s, n); ok {
			id, here = x, true
		}
	}
	mark := func() {
		presMu.Lock()
		presLast[k] = time.Now()
		presMu.Unlock()
	}
	if here {
		p, _ := s.ped(id)
		d := math.Hypot(p.X-l.X, p.Y-l.Y)
		if d <= 25 || time.Since(last) < 25*time.Second {
			return
		}
		mark()
		if d > 150 && !onScreen(s, p.X, p.Y) {
			if x, y, ok := offScreenNear(s, l.X, l.Y, 6, 20); ok {
				placePed(id, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, l.Z))
				docWrite("quests", fmt.Sprintf("%s: %s placed at %s (out of sight) for %q", q.Title, n.Name, l.Label, objWords(q, o)))
				return
			}
		}
		travel(n, l.X+rand.Float64()*3-1.5, l.Y+rand.Float64()*3-1.5, l.Z, false)
		docWrite("quests", fmt.Sprintf("%s: %s heads to %s for %q (%.0f m off)", q.Title, n.Name, l.Label, objWords(q, o), d))
		return
	}
	// not in the world: made again there, out of sight (and not right where you stand)
	if time.Since(last) < 20*time.Second || n.ModelKey == "" {
		return
	}
	x, y, ok := offScreenNear(s, l.X, l.Y, 4, 18)
	if !ok {
		return // you're looking right at it: next time
	}
	mark()
	nid, err := spawnPersonAt(n, x, y, l.Z+0.5, 0)
	if err != nil {
		docWrite("quests", fmt.Sprintf("%s: %s couldn't be brought to %s (%v)", q.Title, n.Name, l.Label, err))
		return
	}
	linkEntity(n.Key, nid)
	keepAlive(nid)
	withNPC(n.Key, func(x *NPC) { x.Despawned = false })
	docWrite("quests", fmt.Sprintf("%s: %s is at %s for %q", q.Title, n.Name, l.Label, objWords(q, o)))
}

// offScreenNear: a point min-max m from (x,y), at least 25 m from you and out of the camera's view, or within
// the place's radius when you're far enough (60 m+) that it doesn't matter.
func offScreenNear(s *Snapshot, x, y, min, max float64) (float64, float64, bool) {
	for try := 0; try < 16; try++ {
		a := rand.Float64() * 2 * math.Pi
		r := min + rand.Float64()*(max-min)
		px, py := x+r*math.Cos(a), y+r*math.Sin(a)
		d := math.Hypot(px-s.Player.X, py-s.Player.Y)
		if d >= 60 || (d >= 25 && !onScreen(s, px, py)) {
			return px, py, true
		}
	}
	return 0, 0, false
}

// questStepDone: what happens in the world when a step is done (outside the quest lock).
func questStepDone(q Quest, o QuestObjective, escorted bool) {
	switch o.Type {
	case "TransportNPC":
		n, ok := apiPerson(pStr(&o, "actorId"))
		if !ok || n.ID == "" || n.Following || n.Guard {
			return // your companion stays with you
		}
		l := q.Locations[pStr(&o, "locationKey")]
		sendCmd("ACT", "leave_vehicle", n.ID, noID, "")
		docWrite("quests", fmt.Sprintf("%s: %s gets out at %s", q.Title, n.Name, firstNonEmpty(func() string {
			if l != nil {
				return l.Label
			}
			return ""
		}(), "the drop-off")))
		if l != nil {
			go func(id string, x, y, z float64) {
				time.Sleep(4 * time.Second) // out of the car first
				sendCmd("ACT", "goto", id, noID, fmt.Sprintf("%.1f,%.1f,%.1f", x, y, z))
			}(n.ID, l.X, l.Y, l.Z)
		}
	case "EscortNPC":
		if !escorted {
			return
		}
		n, ok := apiPerson(pStr(&o, "actorId"))
		if !ok || n.ID == "" || !(n.Following || n.Guard) {
			return
		}
		act("stop_following", n, "", "")
		setFollowing(n.ID, false, false)
		markDismissed(n.ID)
		dropTalk(n.ID)
		docWrite("quests", fmt.Sprintf("%s: %s is where they needed to be; back to their own life", q.Title, n.Name))
	}
}
