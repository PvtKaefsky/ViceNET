package main

// (2.3.6) Conversational quest recovery. "I don't see your friends. Where are they?" - "They should've been here by
// now. Let me call them again." The person you ask (the quest giver, the hangout's organiser, or someone in the
// current step) sees, in their prompt, exactly who the step needs, who's here and who isn't (all from ViceNet's own
// records: no AI call works it out), and can act on it:
//
//   - LocateQuestParticipants: where the missing people are (they say it; the facts are in their prompt).
//   - RecallQuestParticipants: the missing people are brought now, through the same presence code as always
//     (bringToStepMode, recovery mode), through each person's one lifecycle (spawnPersonGuarded): someone already
//     here is left alone; someone on the way is sent again; someone stuck is re-sent; someone far away travels or is
//     moved out of sight; someone with no body is made again out of sight; a spawn still being resolved is waited
//     on; the dead stay dead; nobody is ever duplicated.
//   - ResumeQuestVisit: a visit for the step that fell through is set off again (the same visit, never a new one).
//   - ClarifyQuestObjective: what the step actually needs (in their prompt), and its place marked on your map
//     (your own marker is never replaced).
//
// They only work on the quest that's running: no replacement quests, no step completed for asking, nobody from a
// later step, a branch nobody chose, or a hostile encounter.
//
// Strict off-screen arrival (strictQuestArrivalSpot): a spot on the navmesh at the step's level and interior, nobody
// standing on it, no car moving through it, out of the camera's view, and (where the game's line-of-sight probe
// answers) with something solid between the camera and it. Behind you isn't "safe" by itself. None right now: tried
// again in a few seconds, never a visible spawn or teleport.

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// hostile steps: their people are opponents, never "your friends who are late"
var hostileStepTypes = map[string]bool{"DefeatHostiles": true, "SurviveEncounter": true, "EliminateTarget": true, "AmbushTarget": true}

type questRecovery struct {
	Q        Quest
	O        QuestObjective
	L        *QuestLocation
	Required []string // keys
	Present  []string
	Missing  []string // alive, not here
	Dead     []string
	AtPlace  bool // the player is at the step's place (within its arrival radius)
	Role     string
}

// resolveRelevantQuest: the running quest this person is part of (by their stable ViceNet ID / record key): its
// giver, its hangout's organiser or guest, or someone in its current step.
func resolveRelevantQuest(n NPC) (Quest, QuestObjective, string, bool) {
	if n.VNID == "" && n.Key == "" {
		return Quest{}, QuestObjective{}, "", false
	}
	questMu.Lock()
	defer questMu.Unlock()
	for _, q := range questsSortedLocked() {
		if q.Status != QInProgress {
			continue
		}
		o := q.cur()
		if o == nil || o.Status != ObjActive {
			continue
		}
		role := ""
		switch {
		case n.VNID != "" && q.GiverID == n.VNID:
			role = "giver"
		case q.Hangout != nil && q.Hangout.Organizer == n.Key:
			role = "organizer"
		default:
			cq := copyQuest(q)
			for _, k := range recoveryPeople(&cq, cq.Objectives[q.Current]) {
				if k == n.Key {
					role = "participant"
				}
			}
			if role == "" && q.Hangout != nil {
				for _, k := range q.Hangout.Participants {
					if k == n.Key {
						role = "participant"
					}
				}
			}
		}
		if role == "" {
			continue
		}
		cq := copyQuest(q)
		return cq, *cq.Objectives[q.Current], role, true
	}
	return Quest{}, QuestObjective{}, "", false
}

// recoveryPeople: the keys the step itself needs (never a later step's, never opponents).
func recoveryPeople(q *Quest, o *QuestObjective) []string {
	if hostileStepTypes[o.Type] {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(k string) {
		if k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for _, who := range stepPeople(*q, o) {
		if n, ok := apiPerson(who); ok {
			add(n.Key)
		}
	}
	if hangoutBrings(*q, o) {
		for _, k := range objPeopleKeys(q, o) {
			add(k)
		}
	}
	return out
}

// findMissingQuestParticipants: who the current step needs at its place, and who of them isn't there.
func findMissingQuestParticipants(s *Snapshot, q Quest, o QuestObjective, self NPC) (questRecovery, bool) {
	r := questRecovery{Q: q, O: o}
	l := q.Locations[pStr(&o, "locationKey")]
	if l == nil {
		if ql, err := questLoc(&q, &o); err == nil {
			l = ql
		}
	}
	if l == nil || !l.Resolved || s == nil {
		return r, false
	}
	r.L = l
	r.AtPlace = questArrivalPlayerReady(s, &o, l) || math.Hypot(s.Player.X-l.X, s.Player.Y-l.Y) <= min(25, placeR(&o, 25))
	for _, k := range recoveryPeople(&q, &o) {
		if k == self.Key && self.Key != "" {
			continue // the one you're talking to is here
		}
		n, ok := personaByKey(k)
		if !ok {
			n = npcSnapshot(entOf(k))
		}
		if n.Key == "" {
			continue
		}
		r.Required = append(r.Required, k)
		if n.Deceased {
			r.Dead = append(r.Dead, k)
			continue
		}
		here := false
		if n.ID != "" {
			if p, ok := s.ped(n.ID); ok && !p.Dead && math.Hypot(p.X-l.X, p.Y-l.Y) <= 25 && math.Abs(p.Z-l.Z) <= 4 {
				here = true
			}
		}
		if here {
			r.Present = append(r.Present, k)
		} else {
			r.Missing = append(r.Missing, k)
		}
	}
	return r, len(r.Required) > 0
}

// validateQuestRecovery: may this be done now, and why not.
func validateQuestRecovery(r questRecovery) (bool, string) {
	switch {
	case r.L == nil:
		return false, "the step has no place"
	case !r.AtPlace:
		return false, "you aren't at " + r.L.Label + " yet"
	case len(r.Missing) == 0 && len(r.Dead) > 0:
		return false, "the ones not here are dead"
	case len(r.Missing) == 0:
		return false, "everyone's here"
	}
	return true, ""
}

var (
	recMu    sync.Mutex
	recRetry = map[string]time.Time{} // quest/step/person -> a recovery retry is queued until
)

// recoverQuestParticipants: each missing person brought now (presence code, recovery mode); a person with no
// safe spot right now is tried again every 4 s for up to a minute, while you're still there.
func recoverQuestParticipants(r questRecovery) []string {
	var asked []string
	for _, k := range r.Missing {
		n, ok := personaByKey(k)
		if !ok {
			continue
		}
		who := firstNonEmpty(n.VNID, k)
		asked = append(asked, n.Name)
		go recoverOne(r.Q.ID, r.O.ID, who)
	}
	return asked
}

func recoverOne(qid, oid, who string) {
	k := qid + "/" + oid + "/" + who
	recMu.Lock()
	if time.Now().Before(recRetry[k]) {
		recMu.Unlock()
		return // already being brought (asking twice doesn't bring two)
	}
	recRetry[k] = time.Now().Add(time.Minute)
	recMu.Unlock()
	defer func() {
		recMu.Lock()
		delete(recRetry, k)
		recMu.Unlock()
	}()
	for try := 0; try < 15; try++ {
		s := currentWorld()
		q, o, ok := liveQuestStep(qid, oid)
		if !ok || s == nil {
			return // the step moved on (or the quest ended): nothing to bring them for
		}
		l := q.Locations[pStr(&o, "locationKey")]
		if l == nil {
			if ql, err := questLoc(&q, &o); err == nil {
				l = ql
			}
		}
		if l == nil || !questArrivalPlayerReadyLoose(s, &o, l) {
			return
		}
		if bringToStepMode(s, q, &o, l, who, true) {
			return
		}
		time.Sleep(4 * time.Second)
	}
}

// questArrivalPlayerReadyLoose: you're at the step's place (on foot or just stopped; the strict readiness check
// also wants you standing still).
func questArrivalPlayerReadyLoose(s *Snapshot, o *QuestObjective, l *QuestLocation) bool {
	return questArrivalPlayerReady(s, o, l) || math.Hypot(s.Player.X-l.X, s.Player.Y-l.Y) <= min(25, placeR(o, 25))
}

// liveQuestStep: the quest's step as it is now, if it's still the current one.
func liveQuestStep(qid, oid string) (Quest, QuestObjective, bool) {
	questMu.Lock()
	defer questMu.Unlock()
	q := questByID[qid]
	if q == nil || q.Status != QInProgress {
		return Quest{}, QuestObjective{}, false
	}
	o := q.cur()
	if o == nil || o.ID != oid || o.Status != ObjActive {
		return Quest{}, QuestObjective{}, false
	}
	cq := copyQuest(q)
	return cq, *cq.Objectives[q.Current], true
}

// ---------------------------------------------------------------- strict off-screen spots

// test hooks: the game's answers
var (
	recSafeSpot = pedSafeSpot
	recOccluded = camOccluded
)

// strictSpotOK: every check of strict recovery mode for one spot.
func strictSpotOK(s *Snapshot, l *QuestLocation, x, y, z float64, interior int) (bool, string) {
	d := math.Hypot(x-s.Player.X, y-s.Player.Y)
	switch {
	case d < 8:
		return false, "too close to you"
	case math.Abs(z-s.Player.Z) > 3 && math.Abs(z-l.Z) > 3:
		return false, "another floor"
	case int64(interior) != s.Player.Interior:
		return false, "another interior"
	case onScreen(s, x, y):
		return false, "in view"
	}
	for _, p := range s.Peds {
		if !p.Dead && dist(x, y, z, p.X, p.Y, p.Z) < 1.25 {
			return false, "someone's standing there"
		}
	}
	for _, v := range s.Vehs {
		if math.Hypot(v.X-x, v.Y-y) < 6 && v.Speed > 1 {
			return false, "traffic"
		}
		if math.Hypot(v.X-x, v.Y-y) < 2.5 {
			return false, "a car's there"
		}
	}
	if d < 60 { // close enough to be seen if nothing's in the way: the game's line of sight decides
		if occ, known := recOccluded(x, y, z); known && !occ {
			return false, "visible from the camera"
		}
	}
	return true, ""
}

// strictQuestArrivalSpot: a strict off-screen spot near the step's place (spawnSpotFor's strict mode).
func strictQuestArrivalSpot(s *Snapshot, o *QuestObjective, l *QuestLocation) (float64, float64, float64, bool, string) {
	why := "no candidate spot"
	type c struct{ x, y, z float64 }
	var cands []c
	// around the place first (they come to it), then around you on the far side of the camera
	for _, r := range []float64{14, 22, 32} {
		for i := 0; i < 8 && len(cands) < 12; i++ {
			a := float64(i)*math.Pi/4 + r/7
			cands = append(cands, c{l.X + r*math.Cos(a), l.Y + r*math.Sin(a), l.Z})
		}
	}
	h := s.Cam.RZ * math.Pi / 180
	bx, by := math.Sin(h), -math.Cos(h) // away from where the camera looks
	for _, r := range []float64{12, 20} {
		cands = append(cands, c{s.Player.X + bx*r, s.Player.Y + by*r, s.Player.Z})
	}
	for i, cd := range cands {
		if i >= 14 { // at most 14 navmesh questions per try
			break
		}
		sx, sy, sz, interior, ok := recSafeSpot(cd.x, cd.y, cd.z)
		if !ok {
			why = "not on the navmesh"
			continue
		}
		if good, w := strictSpotOK(s, l, sx, sy, sz, interior); good {
			return sx, sy, sz, true, ""
		} else {
			why = w
		}
	}
	return 0, 0, 0, false, why
}

// camOccluded: the game's own answer whether something solid stands between the camera and a person at (x,y,z).
// known=false: the probe isn't there or didn't answer (then only the view cone counts).
func camOccluded(x, y, z float64) (occluded, known bool) {
	if !isConnected() {
		return false, false
	}
	req, ch := newReq()
	sendCmd("CAMLOS", req, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z))
	b, err := awaitReply(req, ch, 2*time.Second)
	if err != nil {
		return false, false
	}
	var r struct {
		OK       bool `json:"ok"`
		Occluded bool `json:"occluded"`
	}
	_ = json.Unmarshal(b, &r)
	return r.Occluded, r.OK
}

// ---------------------------------------------------------------- the prompt

// questRecoveryNote: the step's people, for the person you're talking to (one short block, only while they're in
// a running step that has people at a place).
func questRecoveryNote(n NPC) []string {
	q, o, _, ok := resolveRelevantQuest(n)
	if !ok {
		return nil
	}
	s := currentWorld()
	r, ok := findMissingQuestParticipants(s, q, o, n)
	if !ok {
		return nil
	}
	names := func(keys []string) string {
		var l []string
		for _, k := range keys {
			l = append(l, socialKeyName(k))
		}
		return joinNames(l)
	}
	kind := "Job"
	if q.Hangout != nil {
		kind = "Hangout"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s. Current step: %s. Needed there: %d", kind, q.Title, objWords(q, &o), len(r.Required)+1)
	fmt.Fprintf(&b, "; here: %d", len(r.Present)+1)
	if len(r.Missing) > 0 {
		fmt.Fprintf(&b, "; not here yet: %s", names(r.Missing))
	}
	if len(r.Dead) > 0 {
		fmt.Fprintf(&b, "; dead (never coming): %s", names(r.Dead))
	}
	if r.AtPlace {
		b.WriteString(". " + playerName() + " is at " + r.L.Label + ".")
		if len(r.Missing) > 0 {
			b.WriteString(" If asked where they are, you can call them again (RecallQuestParticipants).")
		}
	} else {
		b.WriteString(". " + playerName() + " isn't at " + r.L.Label + " yet.")
	}
	return []string{b.String()}
}

// questRecoveryOpen: the recovery actions apply to this person now.
func questRecoveryOpen(n NPC) bool {
	q, o, _, ok := resolveRelevantQuest(n)
	if !ok {
		return false
	}
	_, ok = findMissingQuestParticipants(currentWorld(), q, o, n)
	return ok || o.Type == "VisitPlayer"
}

// ---------------------------------------------------------------- the actions

func init() { actionDefs = append(actionDefs, questRecoveryActions()...) }

func questRecoveryActions() []*ActionDef {
	open := func(p Ped, n NPC, s *Snapshot) bool { return !p.Combat && n.VNID != "" && questRecoveryOpen(n) }
	return []*ActionDef{
		{Name: "LocateQuestParticipants", Category: "Quests", DefaultOn: true,
			Description: "Asked where the people of the current job or hangout step are: say who's here and who isn't (it's in your notes). Nothing else happens.",
			Effect:      "none (the facts are in your prompt)", When: "the player asks where the others are",
			eligible: open,
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				q, o, _, ok := resolveRelevantQuest(n)
				if !ok {
					prm["_failed"] = "no running step of yours"
					return ""
				}
				if r, ok := findMissingQuestParticipants(s, q, o, n); ok {
					docWrite("quests", fmt.Sprintf("%s: %s says where everyone is (%d needed, %d missing)", q.Title, n.Name, len(r.Required), len(r.Missing)))
				}
				return ""
			}},
		{Name: "RecallQuestParticipants", Category: "Quests", DefaultOn: true,
			Description: "The people the current step needs aren't here and the player is at the place: call them again so they come now. Only if your notes say someone's missing.",
			Effect:      "the missing people of the current step come to the place (out of sight, then walking over)", When: "the player asks where the others are, or why nobody came",
			eligible: open,
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				q, o, _, ok := resolveRelevantQuest(n)
				if !ok {
					prm["_failed"] = "no running step of yours"
					return ""
				}
				r, ok := findMissingQuestParticipants(s, q, o, n)
				if !ok {
					prm["_failed"] = "this step has nobody to bring"
					return ""
				}
				if good, why := validateQuestRecovery(r); !good {
					prm["_failed"] = why
					return ""
				}
				who := recoverQuestParticipants(r)
				docWrite("quests", fmt.Sprintf("%s: %s calls %s again", q.Title, n.Name, joinNames(who)))
				return ""
			}},
		{Name: "ResumeQuestVisit", Category: "Quests", DefaultOn: true,
			Description: "Someone's visit for the current step fell through (they never came): set it going again. Never a new job.",
			Effect:      "the step's visit is set off again (the same visit)", When: "the player says the visitor never showed",
			eligible: open,
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				q, o, _, ok := resolveRelevantQuest(n)
				if !ok {
					prm["_failed"] = "no running step of yours"
					return ""
				}
				if msg, ok := resumeQuestVisit(q, o); !ok {
					prm["_failed"] = msg
				}
				return ""
			}},
		{Name: "ClarifyQuestObjective", Category: "Quests", DefaultOn: true,
			Description: "Asked what the job or hangout needs now: say what the current step is and what it takes (it's in your notes). Its place goes on the player's map.",
			Effect:      "the step's place is marked on the map (the player's own marker stays)", When: "the player is unsure what to do next",
			eligible: open,
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				q, o, _, ok := resolveRelevantQuest(n)
				if !ok {
					prm["_failed"] = "no running step of yours"
					return ""
				}
				if l, err := questLoc(&q, &o); err == nil && l.Resolved {
					_ = setWaypointSoft(l.X, l.Y, l.Z)
				}
				return ""
			}},
	}
}

// resumeQuestVisit: the step's visit set off again, only when it actually fell through (never a second one).
func resumeQuestVisit(q Quest, o QuestObjective) (string, bool) {
	if o.Type != "VisitPlayer" {
		return "the current step isn't a visit", false
	}
	n, ok := apiPerson(stepActor(&q, &o))
	if !ok {
		return "nobody to visit", false
	}
	if n.Deceased {
		return n.Name + " is dead", false
	}
	if v := visitOf(n.Key); v != nil && v.State != "failed" && v.State != "arrived" {
		return n.Name + " is already on the way", false
	}
	go visitPlayerStart(q, o)
	return "", true
}
