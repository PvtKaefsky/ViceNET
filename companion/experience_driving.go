package main

// (2.5.4) Journeys as the passengers lived them. A journey starts when the player's car moves off with one of
// ViceNet's kept people riding in it and ends when the driver gets out, the car changes or the driver changes.
// Its driver is whoever really drives: the player, or a companion at the wheel (the player riding along is never
// blamed for it). Collisions come from the plugin's own collision telemetry (CarHit: each numbered once, a
// high-water mark per journey, a counter that starts again is noticed), so one crash is counted once, and only
// what the telemetry shows is a crash: a sudden stop alone isn't. A teleport, a reload or a jump of the car's
// position ends the journey without blaming anyone. Speeding isn't judged (the real speed limit isn't known).

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

type drivingJourney struct {
	Driver     string // "player" or the driving companion's key
	DriverEnt  string
	Passengers map[string]time.Time // kept people's keys -> boarded
	Started    time.Time
	StartPlace string
	StartX     float64
	StartY     float64
	LastX      float64
	LastY      float64
	Distance   float64
	HWM        int64 // the highest collision number counted
	Facts      []ExperienceFact
	Wanted     bool
	GotAway    bool
	GameStart  string
	Ended      bool
}

var (
	drvMu  sync.Mutex
	drvCur *drivingJourney
	drvGS  string
)

// observeDrivingExperience: every snapshot (cheap: a few comparisons).
func observeDrivingExperience(prev, cur *Snapshot) {
	if cur == nil || !expOn() {
		return
	}
	gs, _ := gameSess.Load().(string)
	drvMu.Lock()
	defer drvMu.Unlock()
	if drvGS != gs { // the game restarted: whatever was going on isn't a journey any more
		drvCur, drvGS = nil, gs
	}
	driver, drvEnt, pass := journeyPeople(cur)
	j := drvCur
	if j != nil {
		jump := math.Hypot(cur.Player.X-j.LastX, cur.Player.Y-j.LastY)
		switch {
		case !cur.Player.Veh || driver == "" || driver != j.Driver:
			finalizeDrivingEpisode(j, cur, "ended")
			drvCur = nil
			j = nil
		case jump > 250: // a teleport, a reload, a warp: not driving, nobody's fault
			expLog("experience", "a journey ended without blame: the car jumped "+fmt.Sprintf("%.0f m", jump))
			drvCur = nil
			j = nil
		}
	}
	if j == nil {
		if driver == "" || len(pass) == 0 || cur.Player.Speed < 2 {
			return
		}
		j = &drivingJourney{Driver: driver, DriverEnt: drvEnt, Passengers: map[string]time.Time{}, Started: time.Now(),
			StartPlace: describeLocation(cur.Player.X, cur.Player.Y, cur.Player.Interior), StartX: cur.Player.X, StartY: cur.Player.Y,
			LastX: cur.Player.X, LastY: cur.Player.Y, GameStart: clockText(cur)}
		for _, h := range cur.Player.Chits { // what was hit before it started isn't this journey's
			j.HWM = max(j.HWM, h.N)
		}
		drvCur = j
	}
	for _, k := range pass {
		if _, ok := j.Passengers[k]; !ok {
			j.Passengers[k] = time.Now()
		}
	}
	j.Distance += math.Hypot(cur.Player.X-j.LastX, cur.Player.Y-j.LastY)
	j.LastX, j.LastY = cur.Player.X, cur.Player.Y
	if cur.Player.Wanted > 0 {
		j.Wanted = true
	} else if j.Wanted {
		j.GotAway = true
	}
	updateDrivingEpisode(j, prev, cur)
}

// journeyPeople: who drives the player's car (the player, or a companion at its wheel) and the kept people riding.
func journeyPeople(s *Snapshot) (string, string, []string) {
	if !s.Player.Veh {
		return "", "", nil
	}
	driver, ent := "", ""
	if s.Player.Drv {
		driver = "player"
	}
	var pass []string
	for _, p := range s.Peds {
		if !p.Inpv || !p.Veh || p.Dead {
			continue
		}
		n := npcSnapshot(p.ID)
		if p.Drv {
			if n.Key != "" {
				driver, ent = n.Key, p.ID
			}
			continue
		}
		if n.Key != "" && n.VNID != "" && !n.Deceased {
			pass = append(pass, n.Key)
		}
	}
	return driver, ent, pass
}

// updateDrivingEpisode / recordDrivingIncident: the collisions, once each by their number.
func updateDrivingEpisode(j *drivingJourney, prev, cur *Snapshot) {
	hits := cur.Player.Chits
	if hits != nil {
		top := int64(0)
		for _, h := range hits {
			top = max(top, h.N)
		}
		if len(hits) > 0 && top < j.HWM && j.HWM-top > 1000 { // the counter started again (a new plugin run)
			j.HWM = 0
		}
		for _, h := range hits {
			if h.N <= j.HWM {
				continue
			}
			j.HWM = h.N
			recordDrivingIncident(j, h)
		}
		return
	}
	// an older plugin (no telemetry): the game's own "hit something" flag, coming on at speed
	if prev != nil && cur.Player.Vcol && !prev.Player.Vcol && prev.Player.Speed > 8 {
		j.Facts = append(j.Facts, ExperienceFact{ID: fmt.Sprintf("f%d", len(j.Facts)+1), Type: "collision", Text: "hit something", Confidence: 0.6, Source: "observed"})
	}
}

func recordDrivingIncident(j *drivingJourney, h CarHit) {
	f := ExperienceFact{ID: fmt.Sprintf("f%d", len(j.Facts)+1), Confidence: 1, Source: "telemetry"}
	switch {
	case h.K == "p" && h.Hurt && !h.Dead:
		f.Type, f.Text = "injury", "hit someone on foot"
	case h.K == "p" && h.Dead:
		return // already dead: not this driving
	case h.F >= 6000 || h.Sp >= 15:
		f.Type, f.Text = "serious_collision", map[string]string{"v": "slammed into another car", "f": "hit a wall hard", "o": "smashed into something"}[h.K]
	case h.F >= 1500 || h.Sp >= 7:
		f.Type, f.Text = "collision", map[string]string{"v": "hit another car", "f": "hit a wall", "o": "hit something"}[h.K]
	default:
		f.Type, f.Text = "minor_collision", "bumped something"
	}
	if f.Text == "" {
		f.Text = "hit something"
	}
	j.Facts = append(j.Facts, f)
}

// beginDrivingEpisode is the journey's start above (observeDrivingExperience). finalizeDrivingEpisode: the
// journey, for each passenger who rode at least 20 s of it (or through a crash).
func finalizeDrivingEpisode(j *drivingJourney, s *Snapshot, why string) {
	if j == nil || j.Ended {
		return
	}
	j.Ended = true
	dur := time.Since(j.Started)
	ep := &ExperienceEpisode{Category: "driving", StartedAt: j.Started, EndedAt: time.Now(), GameStartedAt: j.GameStart, Subject: j.Driver,
		PlaceName: describeLocation(j.LastX, j.LastY, 0), District: districtAt(j.LastX, j.LastY), Facts: j.Facts,
		Factors: map[string]bool{}, OutcomeConfidence: 1, ParticipantRoles: map[string]string{}}
	if s != nil {
		ep.GameEndedAt = clockText(s)
	}
	serious, meaningful, injury := 0, 0, false
	for _, f := range j.Facts {
		switch f.Type {
		case "serious_collision":
			serious++
			meaningful++
		case "collision":
			meaningful++
		case "injury":
			injury = true
		}
	}
	ep.Factors["safe"] = meaningful == 0 && !injury
	ep.Factors["long_enough"] = dur >= 2*time.Minute && j.Distance > 400
	ep.Factors["escape"], ep.Factors["got_away"] = j.Wanted, j.GotAway
	ep.Factors["injury"] = injury
	if meaningful == 0 && !injury && !j.Wanted && !ep.Factors["long_enough"] {
		return // a short, uneventful hop: nothing to remember
	}
	drvName := playerName()
	if j.Driver != "player" {
		drvName = npcName(j.Driver)
	}
	var people []PersonalExperience
	for k, boarded := range j.Passengers {
		if time.Since(boarded) < 20*time.Second && meaningful == 0 {
			continue
		}
		ep.ParticipantRoles[k] = "passenger"
		ep.ActorKeys = append(ep.ActorKeys, k)
		people = append(people, PersonalExperience{NPCKey: k, Role: "passenger", Perception: "passenger", Confidence: 1})
	}
	if len(people) == 0 {
		return
	}
	ep.ActorKeys = append(ep.ActorKeys, j.Driver)
	ep.ParticipantRoles[j.Driver] = "driver"
	var b strings.Builder
	fmt.Fprintf(&b, "%s drove (%s, from %s to %s)", drvName, gameSpan(dur), j.StartPlace, ep.PlaceName)
	var incidents []string
	for _, f := range j.Facts {
		if f.Type != "minor_collision" {
			incidents = append(incidents, f.Text)
		}
	}
	switch {
	case len(incidents) > 0:
		fmt.Fprintf(&b, ": %s", joinAnd(dedupCount(incidents)))
	case ep.Factors["safe"]:
		b.WriteString(": a smooth, safe ride")
	}
	if j.Wanted {
		if j.GotAway {
			b.WriteString(", running from the police, and you got away")
		} else {
			b.WriteString(", with the police after you")
		}
	}
	b.WriteString(".")
	ep.Summary = b.String()
	ep.Importance = 0.3
	if meaningful > 0 || injury {
		ep.Importance = unit(0.5 + 0.12*float64(serious) + 0.2*b2f(injury))
	}
	if j.Wanted {
		ep.Importance = max(ep.Importance, 0.6)
	}
	ep.Outcome = map[bool]string{true: "safe", false: "incident"}[ep.Factors["safe"]]
	go commitEpisode(ep, people)
}

// dedupCount: ["hit a wall", "hit a wall", "hit another car"] -> ["hit a wall twice", "hit another car"].
func dedupCount(l []string) []string {
	n := map[string]int{}
	var order []string
	for _, x := range l {
		if n[x] == 0 {
			order = append(order, x)
		}
		n[x]++
	}
	var out []string
	for _, x := range order {
		switch n[x] {
		case 1:
			out = append(out, x)
		case 2:
			out = append(out, x+" twice")
		default:
			out = append(out, fmt.Sprintf("%s %d times", x, n[x]))
		}
	}
	return out
}

// updatePassengerDrivingBeliefs: done in learnFromExperience (experience_learning.go) when the episode is
// committed, once per passenger.

// drivingExperienceNote: for someone riding in the player's car now: what they've come to expect of this driver,
// how many of their rides with them went badly, and the last bad one (not every journey's complaint: their
// expectation, and one relevant memory).
func drivingExperienceNote(n NPC, s *Snapshot) []string {
	if s == nil || n.Key == "" {
		return nil
	}
	p, ok := s.ped(n.ID)
	if !ok || !p.Inpv || p.Drv {
		return nil
	}
	driver, drvName := "player", playerName()
	if !s.Player.Drv {
		d, _, _ := journeyPeople(s)
		if d == "" || d == n.Key {
			return nil
		}
		driver, drvName = d, npcName(d)
	}
	var out []string
	out = append(out, relevantBeliefsForContext(n.Key, driver, drvName, "driving_safety", "driving_competence")...)
	rides, bad := 0, 0
	var last *ExperienceEpisode
	for _, x := range episodesOf(n.Key) {
		if x.E.Category != "driving" || x.E.Subject != driver {
			continue
		}
		rides++
		if !x.E.Factors["safe"] {
			bad++
			if last == nil {
				e := x.E
				last = &e
			}
		}
	}
	if rides >= 2 {
		out = append(out, fmt.Sprintf("you've ridden with %s %d times you remember; %d of those went badly", drvName, rides, bad))
	}
	if last != nil && time.Since(last.EndedAt) < 30*24*time.Hour {
		out = append(out, "the last bad one ("+humanAgo(last.EndedAt)+"): "+last.Summary)
	}
	return out
}
