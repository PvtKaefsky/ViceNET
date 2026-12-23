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
	"encoding/json"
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
			if lt == "home" && (strings.Contains(desc, "home") || strings.Contains(desc, "place") || strings.Contains(desc, "apartment") || strings.Contains(desc, "house") || questWordHome.MatchString(desc)) {
				set(k)
				return
			}
			if lt == "work" && (strings.Contains(desc, "work") || strings.Contains(desc, "shift") || strings.Contains(desc, "job") || questWordWork.MatchString(desc)) {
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
	// 3. (2.2.9) nothing says where: their work, else their home (where they'll be brought while they're out
	// of the world; once they're in it, the map follows them wherever they are)
	if who == "" || o.Type == "RecruitNPC" {
		return
	}
	if q.Locations == nil {
		q.Locations = map[string]*QuestLocation{}
	}
	for _, lt := range []string{"work", "home"} {
		k := "where_" + who
		if l := q.Locations[k]; l != nil && l.Resolved {
			set(k)
			return
		}
		l := &QuestLocation{LocationType: lt, ActorID: who}
		if resolveQuestLocation(q, k, l) == nil && l.Resolved && offLimitsAt(l.X, l.Y, "") == "" {
			q.Locations[k] = l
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
		if h := objHandlers[t]; h != nil && !hasParam(h, "locationKey") {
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
	if s == nil || s.Player.PDead {
		return
	}
	for _, st := range presenceSteps() {
		q, o := st.q, st.o
		l := q.Locations[pStr(&o, "locationKey")]
		if l == nil || !l.Resolved || personSteps[o.Type] == nil {
			continue
		}
		// (2.2.10) from 250 m: they're there before you are (at 180 m, with you already standing there, a spot out
		// of your sight often couldn't be found and nobody came)
		if math.Hypot(s.Player.X-l.X, s.Player.Y-l.Y) > 250 {
			continue
		}
		for _, who := range stepPeople(q, &o) {
			bringToStep(s, q, &o, l, who)
		}
	}
}

// presenceSteps (2.2.10): the current step of each running quest, and the step after it when the current one
// is getting you to a place (you're on your way to meet them: they're brought ahead of you).
func presenceSteps() []liveStep {
	questMu.Lock()
	defer questMu.Unlock()
	var out []liveStep
	for _, q := range questsSortedLocked() {
		if q.Status != QInProgress {
			continue
		}
		o := q.cur()
		if o == nil || o.Status != ObjActive {
			continue
		}
		out = append(out, liveStep{copyQuest(q), *o})
		if endsAt[o.Type] && q.Current+1 < len(q.Objectives) {
			nx := q.Objectives[q.Current+1]
			if nx != nil {
				c := copyQuest(q)
				inferStepLocation(&c, q.Current+1)
				out = append(out, liveStep{c, *c.Objectives[q.Current+1]})
			}
		}
	}
	return out
}

var presSaid = map[string]time.Time{} // (presMu) a "couldn't bring them" line, once every 20 s per person

func presLog(k, msg string) {
	presMu.Lock()
	t := presSaid[k]
	ok := time.Since(t) > 20*time.Second
	if ok {
		presSaid[k] = time.Now()
	}
	presMu.Unlock()
	if ok {
		docWrite("quests", msg)
	}
}

// bringToStep: who is at l (within 25 m), or on the way there. Never silent: what it couldn't do is logged.
func bringToStep(s *Snapshot, q Quest, o *QuestObjective, l *QuestLocation, who string) {
	n, ok := apiPerson(who)
	k := q.ID + "/" + o.ID + "/" + who
	if !ok {
		presLog(k, fmt.Sprintf("%s: %s isn't someone ViceNet keeps: can't be brought to %s", q.Title, who, l.Label))
		return
	}
	if n.Deceased || n.Following || n.Guard {
		return // dead, or a companion of yours (comes with you: never moved by a quest)
	}
	presMu.Lock()
	last := presLast[k]
	presMu.Unlock()
	mark := func() {
		presMu.Lock()
		presLast[k] = time.Now()
		presMu.Unlock()
	}
	if id, here := inWorld(s, n); here {
		p, _ := s.ped(id)
		d := math.Hypot(p.X-l.X, p.Y-l.Y)
		if d <= 25 || time.Since(last) < 20*time.Second {
			return
		}
		mark()
		if d > 150 && !onScreen(s, p.X, p.Y) {
			if x, y, z, ok := safeNear(s, l.X, l.Y, l.Z); ok { // on the navmesh, never inside a solid building
				placePed(id, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z))
				docWrite("quests", fmt.Sprintf("%s: %s placed at %s (out of sight) for %q", q.Title, n.Name, l.Label, objWords(q, o)))
				return
			}
		}
		tx, ty, tz := l.X, l.Y, l.Z
		if sx, sy, sz, _, ok := pedSafeSpot(l.X, l.Y, l.Z); ok { // a spot a person can actually stand on
			tx, ty, tz = sx, sy, sz
		}
		travel(n, tx+rand.Float64()*2-1, ty+rand.Float64()*2-1, tz, false)
		docWrite("quests", fmt.Sprintf("%s: %s heads to %s for %q (%.0f m off)", q.Title, n.Name, l.Label, objWords(q, o), d))
		return
	}
	// not in the world: made again there
	if time.Since(last) < 8*time.Second {
		return
	}
	if n.ModelKey == "" {
		presLog(k, fmt.Sprintf("%s: %s has no known look (model) to bring back with", q.Title, n.Name))
		return
	}
	mark()
	x, y, z, walk, ok := spawnSpotFor(s, l)
	if !ok {
		presLog(k, fmt.Sprintf("%s: no safe spot for %s near %s right now (trying again)", q.Title, n.Name, l.Label))
		return
	}
	nid, err := spawnPersonAt(n, x, y, z+0.3, 0)
	if err != nil {
		presLog(k, fmt.Sprintf("%s: %s couldn't be brought to %s (%v)", q.Title, n.Name, l.Label, err))
		return
	}
	linkEntity(n.Key, nid)
	keepAlive(nid)
	withNPC(n.Key, func(x *NPC) { x.Despawned = false; x.ID = nid })
	if walk {
		// made a little way off (you're right there): they walk over
		tx, ty, tz := l.X, l.Y, l.Z
		if sx, sy, sz, _, ok := pedSafeSpot(l.X, l.Y, l.Z); ok {
			tx, ty, tz = sx, sy, sz
		}
		go func(id string) {
			time.Sleep(1500 * time.Millisecond)
			sendCmd("ACT", "goto", id, noID, fmt.Sprintf("%.1f,%.1f,%.1f", tx, ty, tz))
		}(nid)
	}
	docWrite("quests", fmt.Sprintf("%s: %s is at %s for %q", q.Title, n.Name, l.Label, objWords(q, o)))
}

// spawnSpotFor (2.2.10): where to make someone again for a step at l. In order: right at the place out of your
// sight; a little way off (20-70 m) out of your sight, walking over; and, so they always come, a spot at the
// place you're not looking at, at least 10 m from you. Every spot is the game's own safe spot for a person.
func spawnSpotFor(s *Snapshot, l *QuestLocation) (float64, float64, float64, bool, bool) {
	if x, y, z, ok := safeNear(s, l.X, l.Y, l.Z); ok {
		return x, y, z, false, true
	}
	for try := 0; try < 6; try++ {
		a := rand.Float64() * 2 * math.Pi
		r := 20 + rand.Float64()*50
		cx, cy := l.X+r*math.Cos(a), l.Y+r*math.Sin(a)
		sx, sy, sz, _, ok := pedSafeSpot(cx, cy, l.Z)
		if !ok {
			continue
		}
		d := math.Hypot(sx-s.Player.X, sy-s.Player.Y)
		if d >= 15 && !onScreen(s, sx, sy) {
			return sx, sy, sz, true, true
		}
	}
	for try := 0; try < 6; try++ {
		a := rand.Float64() * 2 * math.Pi
		r := 5 + rand.Float64()*20
		sx, sy, sz, _, ok := pedSafeSpot(l.X+r*math.Cos(a), l.Y+r*math.Sin(a), l.Z)
		if !ok {
			continue
		}
		if math.Hypot(sx-s.Player.X, sy-s.Player.Y) >= 10 && !onScreen(s, sx, sy) {
			return sx, sy, sz, false, true
		}
	}
	return 0, 0, 0, false, false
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

// pedSafeSpot (2.2.9): the game's own safe spot for a person near (x, y, z): on its ped navmesh (a pavement, or a
// floor in a real interior), never inside a solid building that has no interior, and not in water. inter is the
// interior it's in (0: outside).
func pedSafeSpot(x, y, z float64) (float64, float64, float64, int, bool) {
	if !gameActive() {
		return 0, 0, 0, 0, false
	}
	// (2.2.10) outside first (not in an interior): a spot inside could be behind a locked door, and they walked into
	// it; then not isolated, not water; then anything on the navmesh
	for _, fl := range []int{2 | 4 | 8, 4 | 8, 2 | 8, 8} {
		req, ch := newReq()
		sendCmd("PEDSAFE", req, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z), fmt.Sprint(fl))
		b, err := awaitReply(req, ch, 3*time.Second)
		if err != nil {
			return 0, 0, 0, 0, false
		}
		var r struct {
			OK      bool `json:"ok"`
			X, Y, Z float64
			Int     float64 `json:"int"`
		}
		_ = json.Unmarshal(b, &r)
		if r.OK && math.Hypot(r.X-x, r.Y-y) < 60 {
			return r.X, r.Y, r.Z, int(r.Int), true
		}
	}
	return 0, 0, 0, 0, false
}

// safeNear (2.2.9): a safe spot for a person near the place, out of your sight (see offScreenNear), checked
// against the game's navmesh. Falls back to the pavement by the nearest road. ok=false: none right now.
func safeNear(s *Snapshot, x, y, z float64) (float64, float64, float64, bool) {
	for try := 0; try < 5; try++ {
		cx, cy, ok := offScreenNear(s, x, y, 4, 18)
		if !ok {
			return 0, 0, 0, false
		}
		sx, sy, sz, _, ok := pedSafeSpot(cx, cy, z)
		if !ok {
			continue
		}
		d := math.Hypot(sx-s.Player.X, sy-s.Player.Y)
		if d >= 60 || (d >= 25 && !onScreen(s, sx, sy)) {
			return sx, sy, sz, true
		}
	}
	// the pavement by the nearest road (a car's kerb, 4 m in)
	if rx, ry, rz, rh, ok := roadNode(x, y, z); ok {
		hr := rh * math.Pi / 180
		px, py := rx+math.Cos(hr)*4.2, ry+math.Sin(hr)*4.2
		d := math.Hypot(px-s.Player.X, py-s.Player.Y)
		if math.Hypot(px-x, py-y) < 80 && (d >= 60 || (d >= 25 && !onScreen(s, px, py))) {
			return px, py, rz, true
		}
	}
	return 0, 0, 0, false
}

// questDestFor (2.2.10): where a running job involving this person (as the giver, or someone in the current
// step) wants the player to go next: the current step's place, else the next step's. ok=false: none.
func questDestFor(vn string) (float64, float64, float64, string, bool) {
	if vn == "" {
		return 0, 0, 0, "", false
	}
	questMu.Lock()
	defer questMu.Unlock()
	for _, q := range questsSortedLocked() {
		if q.Status != QInProgress {
			continue
		}
		o := q.cur()
		if o == nil {
			continue
		}
		in := q.GiverID == vn
		for _, k := range []string{"actorId", "otherId"} {
			if pStr(o, k) == vn {
				in = true
			}
		}
		if !in {
			continue
		}
		for i := q.Current; i < len(q.Objectives) && i <= q.Current+1; i++ {
			if l := q.Locations[pStr(q.Objectives[i], "locationKey")]; l != nil && l.Resolved {
				return l.X, l.Y, l.Z, l.Label, true
			}
		}
	}
	return 0, 0, 0, "", false
}

func hasParam(h *objHandler, name string) bool {
	for _, p := range h.Params {
		if p.Name == name {
			return true
		}
	}
	return false
}
