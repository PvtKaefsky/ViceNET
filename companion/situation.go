package main

// (2.2.59) Situational awareness: what's going on, not just what happened. The events and the game's own state
// (who's really attacking the player, who's with him, the car, the wanted level, hangouts, business visits,
// jobs) are joined into a few active situations: an ambush that turns into an escape and a chase, a hangout an
// ambush interrupts, a business visit that turns into a fight. Each one has its people with their side and role
// (attackers are never allies, however well their names are known), what's confirmed, what's only likely (police
// may come after gunfire; he's probably trying to lose them), and a phase that changes with real threat
// indicators, not with getting into a car or a lull in the shooting. Each person in it is given only what they
// were there for, in a short block of their prompt; when a dangerous situation ends it becomes one memory each,
// not one per gunshot. All of it is rules on what's already observed: no extra AI calls.

import (
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// SitPart: someone in a situation.
type SitPart struct {
	ID    string   `json:"actorId"` // "player", a ped id, or a ViceNet key for someone not in the world now
	Key   string   `json:"key,omitempty"`
	Name  string   `json:"name"` // their name, or how they look ("a young man in a red shirt") when nobody knows it
	Named bool     `json:"named"`
	Side  string   `json:"side"` // A: the player's side; B: against him; N: bystander / neutral
	Roles []string `json:"roles"`
}

// SitFact: one thing about it, with how sure it is.
type SitFact struct {
	Text  string    `json:"text"`
	Level string    `json:"level"` // confirmed | likely | unknown
	At    time.Time `json:"at"`
	Key   string    `json:"key,omitempty"` // one fact per key (replaced, not repeated)
	// (2.2.61) optional: evidence from a picture (OmniSight) and who could see it
	Source   string   `json:"source,omitempty"` // "" (the game) | vision
	ObsFrame int      `json:"observationFrame,omitempty"`
	Scope    []string `json:"witnessScope,omitempty"` // record keys; empty: everyone who knows the situation
	Quality  string   `json:"evidenceQuality,omitempty"`
}

// Situation: one ongoing situation.
type Situation struct {
	ID           string              `json:"situationId"`
	Type         string              `json:"type"`
	Phase        string              `json:"phase"`
	Status       string              `json:"status"` // active | suspended | aftermath | resolved
	Started      time.Time           `json:"startedAt"`
	LastAt       time.Time           `json:"lastRelevantEventAt"`
	ThreatAt     time.Time           `json:"lastThreatAt,omitempty"`
	Place        string              `json:"location"`
	X, Y         float64             `json:"-"`
	Origin       string              `json:"origin"`
	Parts        map[string]*SitPart `json:"participants"`
	Facts        []SitFact           `json:"observedFacts"`
	Infer        []SitFact           `json:"inferredFacts"`
	Events       []int64             `json:"recentEventIds"`
	Threat       string              `json:"threatStatus"` // active | recent | none
	Confidence   float64             `json:"confidence"`
	QuestID      string              `json:"questId,omitempty"`
	EncounterID  string              `json:"encounterId,omitempty"`
	BusinessID   string              `json:"businessId,omitempty"`
	SuspendedBy  string              `json:"suspendedBy,omitempty"`
	Interrupted  string              `json:"interrupted,omitempty"` // the situation this one interrupted
	Knowers      map[string]bool     `json:"-"`                     // keys of the people who know it (were there)
	Said         map[string]int      `json:"-"`                     // key -> lines they've had about it since it started
	Consolidated bool                `json:"consolidated,omitempty"`
	carHitN      int64
	attackers    int
	escaping     bool
	inCarWith    []string
}

var (
	sitMu  sync.Mutex
	sits   []*Situation
	sitSeq int
)

const sitMax = 8

func sitRecentS() time.Duration {
	if v := C().SituationRecentS; v > 0 {
		return time.Duration(v) * time.Second
	}
	return 30 * time.Second
}

func sitAftermathS() time.Duration {
	if v := C().SituationAftermathS; v > 0 {
		return time.Duration(v) * time.Second
	}
	return 180 * time.Second
}

var sitDanger = map[string]bool{"ambush": true, "unprovoked attack": true, "fight the player started": true, "gunfight": true, "hostile pursuit": true,
	"police pursuit": true, "robbery": true, "carjacking": true, "kidnapping": true, "business dispute": true, "quest complication": true}

func (st *Situation) danger() bool { return sitDanger[st.Type] }

// ---------------------------------------------------------------- store helpers (under sitMu)

func newSituationLocked(typ, origin string, x, y float64) *Situation {
	sitSeq++
	st := &Situation{ID: fmt.Sprintf("sit_%03d", sitSeq), Type: typ, Phase: "developing", Status: "active", Started: time.Now(), LastAt: time.Now(),
		Origin: origin, X: x, Y: y, Parts: map[string]*SitPart{}, Knowers: map[string]bool{}, Said: map[string]int{}, Confidence: 0.7, Threat: "none"}
	st.Place = describeLocation(x, y, 0)
	sits = append(sits, st)
	sitTrimLocked()
	return st
}

func sitTrimLocked() {
	// resolved ones go first, oldest first, then the oldest suspended
	for len(sits) > sitMax {
		drop := -1
		for i, s := range sits {
			if s.Status == "resolved" {
				drop = i
				break
			}
		}
		if drop < 0 {
			drop = 0
		}
		sits = append(sits[:drop], sits[drop+1:]...)
	}
}

func (st *Situation) part(id, side string, roles ...string) *SitPart {
	p := st.Parts[id]
	if p == nil {
		p = &SitPart{ID: id, Side: side}
		if id == "player" {
			p.Name, p.Named, p.Key = playerName(), true, "player"
		} else {
			p.Key = relKey(id)
			n := npcSnapshot(id)
			p.Name = n.Name
			p.Named = n.Name != "" && n.Name != "someone" && len(n.History) > 0 || n.VNID != ""
			if !p.Named {
				if s := currentWorld(); s != nil {
					if pd, ok := s.ped(id); ok {
						p.Name = lookOf(pd)
					}
				}
			}
			if p.Name == "" {
				p.Name = "someone"
			}
		}
		st.Parts[id] = p
	}
	if side != "" && (p.Side == "" || p.Side == "N" || side == "B") {
		p.Side = side // what they do now wins over what they were (an attacker is B, whatever came before)
	}
	for _, r := range roles {
		if indexOf(p.Roles, r) < 0 {
			p.Roles = append(p.Roles, r)
		}
	}
	if p.Key != "" && side != "B" {
		st.Knowers[p.Key] = true
	}
	return p
}

func (st *Situation) fact(level, key, text string) {
	list := &st.Facts
	if level != "confirmed" {
		list = &st.Infer
	}
	for i, f := range *list {
		if key != "" && f.Key == key {
			(*list)[i] = SitFact{Text: text, Level: level, At: time.Now(), Key: key}
			return
		}
		if f.Text == text {
			return
		}
	}
	*list = append(*list, SitFact{Text: text, Level: level, At: time.Now(), Key: key})
	if len(*list) > 10 {
		*list = (*list)[len(*list)-10:]
	}
}

func (st *Situation) dropFact(key string) {
	for _, list := range []*[]SitFact{&st.Facts, &st.Infer} {
		k := (*list)[:0]
		for _, f := range *list {
			if f.Key != key {
				k = append(k, f)
			}
		}
		*list = k
	}
}

func (st *Situation) setPhase(ph string) {
	if st.Phase != ph {
		st.Phase = ph
		st.LastAt = time.Now()
	}
}

func (st *Situation) noteEvent(id int64) {
	if id == 0 {
		return
	}
	for _, x := range st.Events {
		if x == id {
			return
		}
	}
	st.Events = append(st.Events, id)
	if len(st.Events) > 20 {
		st.Events = st.Events[len(st.Events)-20:]
	}
	st.LastAt = time.Now()
}

// activeDangerLocked: the live dangerous situation (one at most dominates).
func activeDangerLocked() *Situation {
	for i := len(sits) - 1; i >= 0; i-- {
		if s := sits[i]; s.danger() && (s.Status == "active" || s.Status == "aftermath") {
			return s
		}
	}
	return nil
}

func sitByTypeLocked(typ string, active bool) *Situation {
	for i := len(sits) - 1; i >= 0; i-- {
		if s := sits[i]; s.Type == typ && (!active || s.Status == "active" || s.Status == "suspended") {
			return s
		}
	}
	return nil
}

// suspendOthersLocked: a danger takes over: the social or business situations of the same people wait.
func suspendOthersLocked(d *Situation) {
	for _, s := range sits {
		if s == d || s.danger() || s.Status != "active" {
			continue
		}
		shared := false
		for k := range s.Knowers {
			if d.Knowers[k] {
				shared = true
			}
		}
		if shared || len(s.Knowers) == 0 {
			s.Status, s.SuspendedBy = "suspended", d.ID
			if d.Interrupted == "" {
				d.Interrupted = s.ID
				d.fact("confirmed", "interrupted", "It interrupted "+s.summaryWords())
			}
		}
	}
}

func (s *Situation) summaryWords() string {
	var who []string
	for _, p := range s.sortedParts() {
		if p.ID != "player" && p.Side != "B" {
			who = append(who, p.Name)
		}
	}
	w := s.Type
	if len(who) > 0 {
		w += " with " + strings.Join(who, " and ")
	}
	return w
}

func (s *Situation) sortedParts() []*SitPart {
	l := make([]*SitPart, 0, len(s.Parts))
	for _, p := range s.Parts {
		l = append(l, p)
	}
	sort.Slice(l, func(i, j int) bool {
		if l[i].Side != l[j].Side {
			return l[i].Side < l[j].Side
		}
		return l[i].ID < l[j].ID
	})
	return l
}

// ---------------------------------------------------------------- the game's state, once a second

var sitPrevWanted int

func runSituations() {
	for {
		time.Sleep(time.Second)
		if !isConnected() || !gameActive() || !C().SituationAwareness {
			continue
		}
		sitTick(currentWorld())
	}
}

// sitTick: real threat indicators drive the dangerous situations; hangouts and business visits are their own.
func sitTick(s *Snapshot) {
	if s == nil {
		return
	}
	atk := playerAttackers(s)
	var comps []Ped
	for _, p := range s.Peds {
		if (p.Follower || p.Guard) && !p.Dead && s.distToPlayer(p) < 60 {
			comps = append(comps, p)
		}
	}
	hang := sitHangoutsNow()
	biz := sitBizNow()
	sitMu.Lock()
	defer sitMu.Unlock()
	now := time.Now()
	d := activeDangerLocked()
	// someone really attacking the player or a companion
	if len(atk) > 0 {
		if d == nil || d.Status == "aftermath" && now.Sub(d.ThreatAt) > sitAftermathS() {
			typ, why := sitAttackType(s, atk, biz)
			d = newSituationLocked(typ, "observed", s.Player.X, s.Player.Y)
			d.fact("confirmed", "start", why)
			if biz != nil && biz.ID != "" {
				d.BusinessID = biz.ID
				d.fact("confirmed", "biz", "It started at "+biz.Place+", during the business visit: "+biz.Purpose)
			}
			if q, ok := sitQuestNow(); ok {
				d.QuestID = q.ID
				if d.Type == "unprovoked attack" || d.Type == "ambush" {
					d.fact("likely", "quest", "It came in the middle of "+playerName()+"'s job \""+q.Title+"\": it may be connected (not known)")
				}
			}
			d.Confidence = 0.9
		}
		d.Status = "active"
		d.ThreatAt = now
		d.Threat = "active"
		d.part("player", "A", "defender")
		for _, c := range comps {
			d.part(c.ID, "A", "ally", "defender")
		}
		for _, k := range hang {
			if p, ok := s.ped(entOf(k)); ok && s.distToPlayer(p) < 60 {
				d.part(p.ID, "A", "ally")
			}
		}
		vehAtk := 0
		for _, a := range atk {
			roles := []string{"attacker", "enemy"}
			if d.escaping {
				roles = append(roles, "pursuer")
			}
			d.part(a.ID, "B", roles...)
			if a.Veh {
				vehAtk++
			}
			if ag, ok := aggressorOf(a.ID); ok && d.EncounterID == "" {
				d.EncounterID = "intel:" + a.ID // IntelEngine sent them (its reason stays theirs)
				_ = ag
			}
		}
		if len(atk) > d.attackers && d.attackers > 0 {
			d.setPhase("escalating")
			d.fact("confirmed", "more", "More attackers joined in")
		}
		if len(atk) > d.attackers {
			d.attackers = len(atk)
		}
		switch {
		case d.escaping && (vehAtk > 0 || s.Player.Veh):
			if d.Type != "hostile pursuit" {
				d.fact("confirmed", "pursuit", "Attackers are still after you while you get away"+map[bool]string{true: " (shooting from a car)", false: ""}[vehAtk > 0])
			}
			d.setPhase("hostile pursuit")
		case d.Phase == "developing" || d.Phase == "recovering" || d.Phase == "de-escalating":
			d.setPhase("active")
		}
		if len(comps) > 0 {
			var names []string
			for _, c := range comps {
				names = append(names, npcName(c.ID))
			}
			d.fact("confirmed", "together", strings.Join(names, " and ")+" and "+playerName()+" are on the same side: they fight the attackers together")
		}
	}
	if d != nil && d.Status != "resolved" {
		sitDangerUpdateLocked(d, s, comps, len(atk) > 0)
	}
	// police: confirmed only when the game says so
	if s.Player.Wanted > 0 && d != nil {
		d.fact("confirmed", "police", fmt.Sprintf("Police are after %s (wanted level %d)", playerName(), s.Player.Wanted))
		d.dropFact("police?")
		d.ThreatAt = now
	} else if s.Player.Wanted == 0 && sitPrevWanted > 0 && d != nil {
		d.fact("confirmed", "police", "The police lost "+playerName())
	}
	sitPrevWanted = s.Player.Wanted
	// hangouts and business visits: their own situations
	sitSocialLocked(s, hang)
	sitBizLocked(biz)
	// resolved: a danger's memory, once
	for _, st := range sits {
		if !st.danger() && st.Status == "resolved" && !st.Consolidated && len(st.Facts) > 0 {
			// (2.5.5) a meaningful situation that wasn't a danger (a hangout, a business visit): an experience, no
			// danger memory
			st.Consolidated = true
			go experienceFromSituation(copySituation(st), st.knowersList())
		}
		if st.danger() && st.Status == "resolved" && !st.Consolidated {
			st.Consolidated = true
			go sitConsolidate(*st, st.knowersList())
		}
	}
}

// sitAttackType: what kind of attack it is, from who started it.
func sitAttackType(s *Snapshot, atk []Ped, biz *sitBiz) (string, string) {
	pn := playerName()
	provoked := ""
	for _, a := range atk {
		if why, real := fightCause(s, a, false); real && strings.HasPrefix(why, pn) && !strings.Contains(why, "near your gang") && !strings.Contains(why, "wanted") {
			provoked = why
			break
		}
	}
	switch {
	case biz != nil:
		return "business dispute", "The business visit turned violent"
	case provoked != "":
		return "fight the player started", fmt.Sprintf("A fight broke out: %s (from the attackers' side: %s)", pn+" went at them first", provoked)
	case len(atk) >= 2:
		return "ambush", fmt.Sprintf("%s and the people with him were attacked without warning by %d people", pn, len(atk))
	default:
		return "unprovoked attack", pn + " was attacked without warning"
	}
}

// sitDangerUpdateLocked: the phases, from real threat indicators.
func sitDangerUpdateLocked(d *Situation, s *Snapshot, comps []Ped, attacking bool) {
	now := time.Now()
	pn := playerName()
	sinceThreat := now.Sub(d.ThreatAt)
	// in the car and driving off while the threat is recent: an escape (not a joyride)
	if s.Player.Veh && s.Player.Speed > 8 && sinceThreat < 90*time.Second {
		var with []string
		for _, p := range s.Peds {
			if p.Inpv && !p.Dead {
				with = append(with, npcName(p.ID))
				d.part(p.ID, "A", "ally")
			}
		}
		if !d.escaping {
			d.escaping = true
			w := ""
			if len(with) > 0 {
				w = " with " + strings.Join(with, " and ") + " in the car"
			}
			d.fact("confirmed", "drove", pn+" drove off fast"+w+" right after the attack")
			d.fact("likely", "intent", pn+" is probably trying to get away from the attackers (a guess from what he's doing: fast and reckless driving is part of getting away)")
		}
		if d.Phase != "hostile pursuit" {
			d.setPhase("escaping")
		}
		d.inCarWith = with
	}
	// people hit by the car while getting away: who they were only when known
	if d.escaping && s.Player.Veh && s.Player.Chits != nil {
		for _, h := range s.Player.Chits {
			if h.N <= d.carHitN || h.K != "p" || !h.Hurt {
				continue
			}
			d.carHitN = h.N
			who := "someone (who it was isn't known: maybe a bystander)"
			if p := d.Parts[h.ID]; p != nil && p.Side == "B" {
				who = "one of the attackers (" + p.Name + ")"
			}
			d.fact("confirmed", fmt.Sprintf("hit%d", h.N), pn+" ran over "+who+" while getting away")
		}
	}
	if attacking {
		return
	}
	// police likely after gunfire in town (never claimed as happening)
	if s.Player.Wanted == 0 && d.Status == "active" {
		d.fact("likely", "police?", "Police may come after the gunfire (not here yet: unconfirmed)")
	}
	switch {
	case sinceThreat < sitRecentS():
		if d.Phase == "active" || d.Phase == "escalating" {
			d.setPhase("de-escalating")
		}
	case sinceThreat < sitAftermathS() || s.Player.Wanted > 0:
		if d.Status == "active" {
			d.Status = "aftermath"
			d.Threat = "recent"
			d.setPhase("recovering")
			if d.escaping {
				d.fact("confirmed", "safe", "You got away: no attackers seen for a while now")
			} else {
				d.fact("confirmed", "safe", "The shooting stopped: no attackers seen for a while now")
			}
			d.fact("unknown", "more?", "Whether more of them will come isn't known")
			// what it interrupted can come back once it's safe
			for _, o := range sits {
				if o.SuspendedBy == d.ID && o.Status == "suspended" {
					o.Status = "active"
					o.fact("confirmed", "interrupted", "It was interrupted by the "+d.Type+" and picked up again afterwards")
				}
			}
		}
	default:
		if s.Player.Wanted == 0 && d.Status != "resolved" {
			d.Status, d.Threat = "resolved", "none"
			d.setPhase("resolved")
		}
	}
}

// ---------------------------------------------------------------- social and business situations

type sitBiz struct{ ID, Place, Purpose string }

func sitBizNow() *sitBiz {
	bizMu.Lock()
	defer bizMu.Unlock()
	a := bizActiveLocked()
	if a == nil || !a.Spawned {
		return nil
	}
	return &sitBiz{ID: "biz:" + a.Place + ":" + a.Day, Place: a.Place, Purpose: a.Pick.Purpose}
}

func sitHangoutsNow() []string {
	var out []string
	questMu.Lock()
	for _, q := range questByID {
		if q.Hangout != nil && q.Status == QInProgress {
			out = append(out, append([]string{q.Hangout.Organizer}, q.Hangout.Participants...)...)
		}
	}
	questMu.Unlock()
	return out
}

func sitQuestNow() (Quest, bool) {
	questMu.Lock()
	defer questMu.Unlock()
	for _, q := range questByID {
		if q.Status == QInProgress && q.Hangout == nil && q.Tracked {
			return copyQuest(q), true
		}
	}
	return Quest{}, false
}

func sitSocialLocked(s *Snapshot, hang []string) {
	st := sitByTypeLocked("hangout", true)
	if len(hang) == 0 {
		if st != nil && st.Status != "resolved" {
			st.Status = "resolved"
			st.setPhase("resolved")
		}
		return
	}
	if st == nil {
		st = newSituationLocked("hangout", "quest", s.Player.X, s.Player.Y)
		st.part("player", "A", "guest")
		st.fact("confirmed", "what", "A hangout is on (just for fun)")
		if d := activeDangerLocked(); d != nil && d.Status == "active" {
			st.Status, st.SuspendedBy = "suspended", d.ID
		}
	}
	for _, k := range hang {
		if p, ok := s.ped(entOf(k)); ok {
			st.part(p.ID, "A", "guest")
		}
	}
}

// sitRomance: a romantic moment (holding hands, a kiss): its situation, for a while.
func sitRomanceLocked(e Event) {
	st := sitByTypeLocked("romantic moment", true)
	if st == nil || time.Since(st.LastAt) > 10*time.Minute {
		st = newSituationLocked("romantic moment", "observed", e.X, e.Y)
	}
	st.part("player", "A", "initiator")
	other := e.Target
	if other == "player" {
		other = e.Originator
	}
	if other != "" && other != "player" {
		st.part(other, "A", "partner")
	}
	st.fact("confirmed", "what", truncate(e.Text, 120))
	if d := activeDangerLocked(); d != nil && d.Status == "active" {
		st.Status, st.SuspendedBy = "suspended", d.ID
	}
}

func sitBizLocked(b *sitBiz) {
	st := sitByTypeLocked("business visit", true)
	if b == nil {
		if st != nil && st.Status != "resolved" {
			st.Status = "resolved"
			st.setPhase("resolved")
		}
		return
	}
	if st == nil || st.BusinessID != b.ID {
		st = newSituationLocked("business visit", "business", 0, 0)
		st.BusinessID = b.ID
		st.Place = b.Place
		st.fact("confirmed", "why", "Visitors came to "+b.Place+": "+b.Purpose)
	}
	if d := activeDangerLocked(); d != nil && d.Status == "active" && d.BusinessID == b.ID {
		st.Status, st.SuspendedBy = "suspended", d.ID
		d.Interrupted = st.ID
		d.fact("confirmed", "biz", "The visit was about: "+b.Purpose+"; then it turned into a fight")
	}
}

// ---------------------------------------------------------------- events

// sitObserve: an event joins the situation it belongs to (time, place, the people in it), or starts one.
func sitObserve(e Event) {
	if !C().SituationAwareness {
		return
	}
	sitMu.Lock()
	defer sitMu.Unlock()
	d := activeDangerLocked()
	near := func(st *Situation) bool {
		if st == nil {
			return false
		}
		if e.X == 0 && e.Y == 0 || st.X == 0 && st.Y == 0 {
			return true
		}
		return math.Hypot(e.X-st.X, e.Y-st.Y) < 400 || st.escaping
	}
	shares := func(st *Situation) bool {
		return st != nil && (st.Parts[e.Originator] != nil || st.Parts[e.Target] != nil)
	}
	switch e.Type {
	case "gunfire", "assault", "fight", "aim_at", "weapon_threat", "threat", "knockdown", "downed", "hurt", "player_hurt", "explosion", "carjacking", "kidnap", "robbery":
		if d != nil && (near(d) || shares(d)) && time.Since(d.LastAt) < sitAftermathS() {
			d.noteEvent(e.ID)
			for _, w := range e.Witnesses {
				if k := relKey(w); k != "" && (d.Parts[w] == nil || d.Parts[w].Side != "B") {
					d.Knowers[k] = true
				}
			}
			switch e.Type {
			case "carjacking", "robbery", "kidnap":
				d.fact("confirmed", e.Type, truncate(e.Text, 140))
			}
			if d.Status == "active" {
				suspendOthersLocked(d)
			}
		} else if e.Type == "carjacking" || e.Type == "robbery" || e.Type == "kidnap" {
			st := newSituationLocked(e.Type, "observed", e.X, e.Y)
			st.fact("confirmed", "start", truncate(e.Text, 140))
			st.ThreatAt, st.Threat = time.Now(), "active"
			if e.Originator != "" && e.Originator != "player" {
				st.part(e.Originator, "B", "attacker")
			}
			if e.Target != "" {
				st.part(e.Target, "A", "victim")
			}
			st.noteEvent(e.ID)
		}
	case "player_entered_vehicle", "entered_vehicle", "player_left_vehicle", "left_vehicle", "car_hit", "crash", "vehicle_crash":
		if d != nil && d.Status != "resolved" && time.Since(d.ThreatAt) < sitAftermathS() {
			d.noteEvent(e.ID) // part of the same situation: getting into a car doesn't end it
		}
	case "wanted_level_changed", "wanted", "police_called", "siren_passing", "wanted_lost", "player_busted":
		if d != nil && d.Status != "resolved" {
			d.noteEvent(e.ID)
			if e.Type == "police_called" {
				d.fact("confirmed", "called", "Someone called the police")
			}
		}
	case "hand_hold", "paired_anim":
		if e.Originator == "player" || e.Target == "player" {
			t := strings.ToLower(e.Text)
			if e.Type == "hand_hold" || strings.Contains(t, "kiss") || strings.Contains(t, "hug") {
				sitRomanceLocked(e)
			}
		}
	case "activity_started", "activity_interrupted", "activity_completed", "ext_interaction", "mod_event":
		sitActivityLocked(e)
	}
}

// sitActivityLocked: the activity system and outside mods' activities (start, interruption, end) as situations.
func sitActivityLocked(e Event) {
	typ, _ := e.Data["activity"].(string)
	if typ == "" {
		typ, _ = e.Data["activityType"].(string)
	}
	if typ == "" {
		return
	}
	sid, _ := e.Data["situationId"].(string)
	var st *Situation
	for _, x := range sits {
		if (sid != "" && x.ID == sid) || (x.Type == typ && x.Status != "resolved") {
			st = x
		}
	}
	phase, _ := e.Data["phase"].(string)
	switch {
	case e.Type == "activity_completed" || phase == "completed":
		if st != nil {
			st.Status = "resolved"
			st.setPhase("resolved")
			if o, _ := e.Data["outcome"].(string); o != "" {
				st.fact("confirmed", "outcome", "Outcome: "+o)
			}
		}
		return
	case e.Type == "activity_interrupted" || phase == "interrupted":
		if st != nil {
			st.Status = "suspended"
			st.setPhase("interrupted")
		}
		return
	}
	if st == nil {
		st = newSituationLocked(typ, firstNonEmpty(e.Source, "activity"), e.X, e.Y)
	}
	st.noteEvent(e.ID)
	if q, _ := e.Data["questId"].(string); q != "" {
		st.QuestID = q
	}
	for _, a := range []string{e.Originator, e.Target} {
		if a != "" {
			st.part(a, "A", "participant")
		}
	}
	if ps, ok := e.Data["participantIds"].([]any); ok {
		for _, p := range ps {
			if id, ok := p.(string); ok && id != "" {
				st.part(id, "A", "participant")
			}
		}
	}
	if e.Text != "" {
		st.fact("confirmed", "last", truncate(e.Text, 140))
	}
}

// sitAbsorbs: an event that's one step of a live dangerous situation: not its own memory (the situation's
// memory comes when it's over).
func sitAbsorbs(e Event) bool {
	switch e.Type {
	case "gunfire", "gunfire_silenced", "assault", "fight", "aim_at", "weapon_threat", "threat", "knockdown", "downed", "hurt", "player_hurt", "player_entered_vehicle", "player_left_vehicle", "entered_vehicle", "left_vehicle", "panic", "weapon_drawn", "weapon_out", "weapon_away", "weapon_holstered", "started_running":
	default:
		return false
	}
	sitMu.Lock()
	defer sitMu.Unlock()
	d := activeDangerLocked()
	return d != nil && d.Status == "active"
}

func (st *Situation) knowersList() []string {
	var out []string
	for k := range st.Knowers {
		if k != "player" {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// sitConsolidate: a dangerous situation is over: one memory each for the people who were there (on the player's
// side), built from its facts; never one per event, never twice (the situation ID).
func sitConsolidate(st Situation, knowers []string) {
	if len(st.Facts) == 0 {
		return
	}
	var atk []string
	for _, p := range st.sortedParts() {
		if p.Side == "B" {
			atk = append(atk, p.Name)
		}
	}
	for _, k := range knowers {
		n, ok := personaByKey(k)
		if !ok || n.Deceased {
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "[%s] %s", st.ID, strings.ToUpper(st.Type[:1])+st.Type[1:])
		if st.Place != "" {
			b.WriteString(" near " + st.Place)
		}
		b.WriteString(": ")
		var parts []string
		for _, f := range st.Facts {
			if f.Key == "together" || strings.HasPrefix(f.Key, "hit") || f.Key == "start" || f.Key == "drove" || f.Key == "pursuit" || f.Key == "interrupted" || f.Key == "police" || f.Key == "safe" {
				parts = append(parts, f.Text)
			}
		}
		if len(atk) > 0 && len(atk) <= 5 {
			parts = append(parts, "The attackers: "+strings.Join(atk, ", "))
		}
		b.WriteString(strings.Join(parts, ". ") + ".")
		addMemory(entOf(k), b.String())
	}
	docWrite("memory", fmt.Sprintf("situation %s (%s) over: one memory each for %d people", st.ID, st.Type, len(knowers)))
	experienceFromSituation(st, knowers) // (2.5.4) and the one searchable memory each of it (it absorbed the events)
}

// experienceFromSituation (2.5.4): the situation as an episode: its confirmed facts (likely ones kept as likely),
// each knower's part, one structured memory each (the one writer for it: not for someone the Fight Summaries
// already wrote this fight up for).
func experienceFromSituation(st Situation, knowers []string) {
	if !expOn() || len(st.Facts) == 0 {
		return
	}
	cat := "danger"
	if !st.danger() {
		cat = "social"
	}
	ep := &ExperienceEpisode{ID: "ep-sit-" + st.ID, Category: cat, Subcategory: st.Type, StartedAt: st.Started, EndedAt: st.LastAt,
		PlaceName: st.Place, District: districtAt(st.X, st.Y), SituationID: st.ID, QuestID: st.QuestID, Subject: "player",
		Factors: map[string]bool{}, ParticipantRoles: map[string]string{}, OutcomeConfidence: st.Confidence}
	var parts []string
	for i, f := range st.Facts {
		conf := map[string]float64{"confirmed": 1, "likely": 0.6}[f.Level]
		if conf == 0 {
			continue
		}
		ep.Facts = append(ep.Facts, ExperienceFact{ID: fmt.Sprintf("f%d", i+1), Type: f.Key, Text: f.Text, Confidence: conf, Source: "situation", WitnessKeys: f.Scope})
		switch {
		case f.Key == "safe":
			ep.Factors["safe"] = true
		case f.Key == "police":
			ep.Factors["police"] = true
		case f.Key == "pursuit", f.Key == "drove":
			ep.Factors["escaped"] = true
		case strings.HasPrefix(f.Key, "hit"):
			ep.Factors["they_were_hurt"] = true
		}
		if f.Key == "together" || strings.HasPrefix(f.Key, "hit") || f.Key == "start" || f.Key == "drove" || f.Key == "pursuit" || f.Key == "interrupted" || f.Key == "police" || f.Key == "safe" {
			t := f.Text
			if f.Level == "likely" {
				t = "probably " + strings.TrimSuffix(t, ".")
			}
			parts = append(parts, strings.TrimSuffix(t, "."))
		}
	}
	if len(parts) == 0 {
		return
	}
	what := strings.ToUpper(st.Type[:1]) + st.Type[1:]
	if st.Place != "" {
		what += " near " + st.Place
	}
	ep.Summary = what + ": " + strings.Join(parts, ". ") + "."
	ep.Importance = map[bool]float64{true: 0.65, false: 0.45}[st.danger()]
	if st.danger() {
		ep.Outcome = map[bool]string{true: "got away", false: "over"}[ep.Factors["escaped"] || ep.Factors["safe"]]
	}
	side := map[string]string{}
	for _, p := range st.Parts {
		if p.Key != "" {
			side[p.Key] = p.Side
		} else if k := memKey(p.ID); k != "" && p.ID != "player" {
			side[k] = p.Side
		}
	}
	var people []PersonalExperience
	for _, k := range knowers {
		n, ok := personaByKey(k)
		if !ok || n.Deceased || n.VNID == "" {
			continue
		}
		// (2.5.5) the Fight Summaries memory they already have of this fight is the episode's memory (linked, not a
		// second one): they still take it in and learn from it
		canon := fsMemorySince(k, st.Started)
		perc, role := "direct_witness", "witness"
		if side[k] == "A" || side[k] == "B" {
			perc, role = "participant", "participant"
		}
		ep.ParticipantRoles[k] = role
		ep.ActorKeys = append(ep.ActorKeys, k)
		people = append(people, PersonalExperience{NPCKey: k, Role: role, Perception: perc, Confidence: max(0.6, st.Confidence), MemoryID: canon})
	}
	commitEpisode(ep, people)
}

// fsMemorySince (2.5.5): the Fight Summaries memory written for this person since t (0 none).
func fsMemorySince(key string, t time.Time) int64 {
	memMu.Lock()
	defer memMu.Unlock()
	for _, m := range memories[key] {
		if m.Source == "Fight Summaries" && m.Time.After(t.Add(-time.Minute)) {
			return m.ID
		}
	}
	return 0
}

// copySituation (2.5.5): a copy safe for another goroutine.
func copySituation(st *Situation) Situation {
	c := *st
	c.Facts = append([]SitFact(nil), st.Facts...)
	c.Parts = map[string]*SitPart{}
	for k, v := range st.Parts {
		pv := *v
		pv.Roles = append([]string(nil), v.Roles...)
		c.Parts[k] = &pv
	}
	return c
}

// fsWroteSince: the Fight Summaries already wrote this person a memory of a fight since t.
func fsWroteSince(key string, t time.Time) bool {
	memMu.Lock()
	defer memMu.Unlock()
	for _, m := range memories[key] {
		if m.Source == "Fight Summaries" && m.Time.After(t.Add(-time.Minute)) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- what each person is told

// sitNote: the situations this person was there for, in a few lines.
func sitNote(n NPC) []string {
	if !C().SituationAwareness || n.Key == "" {
		return nil
	}
	sitMu.Lock()
	defer sitMu.Unlock()
	var out []string
	var dom *Situation
	for i := len(sits) - 1; i >= 0; i-- {
		st := sits[i]
		if st.Status == "resolved" && time.Since(st.LastAt) > 10*time.Minute {
			continue
		}
		if !st.Knowers[n.Key] {
			continue
		}
		if dom == nil && (st.Status == "active" || st.Status == "aftermath") && (st.danger() || dom == nil) {
			dom = st
		}
	}
	for i := len(sits) - 1; i >= 0 && len(out) < 2; i-- {
		st := sits[i]
		if !st.Knowers[n.Key] || (st.Status == "resolved" && time.Since(st.LastAt) > 10*time.Minute) {
			continue
		}
		if st != dom && st.Status != "suspended" && st.Status != "resolved" {
			continue
		}
		if st.Status == "suspended" && dom != nil && st.SuspendedBy != dom.ID {
			continue
		}
		out = append(out, st.noteFor(n, st == dom))
		st.Said[n.Key]++
	}
	return out
}

// noteFor: one situation, as this person knows it (attackers on the other side never get the player's side's
// view: they have their own reason from IntelEngine).
func (st *Situation) noteFor(n NPC, dominant bool) string {
	pn := playerName()
	var b strings.Builder
	label := st.Type + " / " + st.Phase
	switch st.Status {
	case "suspended":
		label = st.Type + " (on hold: interrupted)"
	case "resolved":
		label = st.Type + " (over, " + ago(st.LastAt) + ")"
	}
	b.WriteString("[SITUATION: " + label + "] ")
	if !dominant && st.Status != "resolved" {
		b.WriteString("What you were doing before: ")
	}
	var lines []string
	for _, f := range st.Facts {
		if len(f.Scope) > 0 && !containsStr(f.Scope, n.Key) { // (2.2.61) seen in a picture: only by who could see it
			continue
		}
		lines = append(lines, f.Text+" ("+ago(f.At)+")")
	}
	if st.danger() {
		var allies, foes []string
		for _, p := range st.sortedParts() {
			if p.Key == n.Key {
				continue
			}
			name := p.Name
			if p.ID != "player" && !knowsNameOf(n.Key, p.Key) && !p.Named {
				name = "unknown " + strings.TrimPrefix(strings.TrimPrefix(p.Name, "a "), "an ")
			} else if p.ID != "player" && !knowsNameOf(n.Key, p.Key) {
				if s := currentWorld(); s != nil {
					if pd, ok := s.ped(p.ID); ok {
						name = "unknown " + strings.TrimPrefix(lookOf(pd), "a ")
					}
				}
			}
			switch p.Side {
			case "A":
				allies = append(allies, name)
			case "B":
				foes = append(foes, name)
			}
		}
		if len(allies) > 0 {
			lines = append(lines, "On your side: "+strings.Join(allies, ", "))
		}
		if len(foes) > 0 {
			lines = append(lines, "HOSTILE (the attackers: enemies, not allies, even if you know their names; never warn, encourage or look out for them): "+strings.Join(foes, ", "))
		}
	}
	for _, f := range st.Infer {
		tag := "likely"
		if f.Level == "unknown" {
			tag = "unknown"
		}
		lines = append(lines, f.Text+" ["+tag+"]")
	}
	b.WriteString(strings.Join(lines, "; ") + ".")
	if st.danger() {
		switch {
		case st.Status == "active" && (st.Phase == "escaping" || st.Phase == "hostile pursuit"):
			b.WriteString(" It isn't over: you're getting away and they may still be after you. " + pn + "'s fast driving is how you get away: don't tell him to stop or pull over; warnings about the attackers and the road are what help.")
		case st.Status == "active":
			b.WriteString(" It's happening now: what you say is about staying alive (warnings go to " + pn + " and your side).")
		case st.Status == "aftermath":
			b.WriteString(" It's just over: you can react to it (are you both OK, who were they, the police may come, somewhere safe), once, in your own way; don't go back to small talk as if nothing happened, and don't keep repeating it either.")
		}
		if st.Said[n.Key] > 3 && st.Status != "active" {
			b.WriteString(" You've already talked about it: only bring it up again if it matters now.")
		}
	}
	if st.Interrupted != "" {
		for _, o := range sits {
			if o.ID == st.Interrupted {
				b.WriteString(" Before it: " + o.summaryWords() + " (interrupted).")
			}
		}
	}
	return b.String()
}

// ---------------------------------------------------------------- who a line is for, during a fight

var sitSupportRe = regexp.MustCompile(`(?i)\b(watch out|look out|careful|be careful|you ok(ay)?|are you (ok|okay|hurt|alright)|get down|take cover|stay (down|with me|close|behind me)|behind you|hang in there|cover me|i got you|i'?ve got you|let'?s go|we gotta go|move!?|run!?|on your (left|right|six))\b`)

// sitHostileTo: the speaker's live situation puts this person on the other side.
func sitHostileTo(speaker, id string) bool {
	sk := relKey(speaker)
	sitMu.Lock()
	defer sitMu.Unlock()
	d := activeDangerLocked()
	if d == nil || (sk != "" && !d.Knowers[sk]) {
		return false
	}
	sp := d.Parts[speaker]
	p := d.Parts[id]
	if p == nil {
		return false
	}
	if sp != nil && sp.Side == "B" {
		return p.Side == "A"
	}
	return p.Side == "B"
}

// sitFixRecipient: a supportive line ("watch out", "you okay?") never goes to someone on the other side: it goes to
// the player. A supportive line that calls an attacker by name ("Watch out, Glen!") calls the player instead.
// Returns the new target and line.
func sitFixRecipient(speaker, target, line string) (string, string, bool) {
	if !sitSupportRe.MatchString(line) {
		return target, line, false
	}
	changed := false
	to := target
	if target != "" && target != "player" && sitHostileTo(speaker, target) {
		to, changed = "player", true
	}
	// a vocative naming an attacker
	for _, nm := range sitHostileNames(speaker) {
		first := firstWord(nm)
		if first == "" || first == "someone" || first == "a" || first == "an" {
			continue
		}
		for _, pat := range []string{", " + first + "!", ", " + first + ".", ", " + first + "?", ", " + first + ",", first + ", ", " " + first + "!"} {
			if strings.Contains(line, pat) {
				line = strings.Replace(line, pat, strings.Replace(pat, first, firstWord(playerName()), 1), 1)
				changed = true
				break
			}
		}
	}
	if changed {
		docWrite("turn", fmt.Sprintf("%s: a supportive line (%q) was meant for someone attacking you: it goes to %s", npcName(speaker), truncate(line, 60), playerName()))
	}
	return to, line, changed
}

// sitHostileNames: the names (as the situation has them, and as the game has them now) of the other side.
func sitHostileNames(speaker string) []string {
	var out []string
	sitMu.Lock()
	d := activeDangerLocked()
	sitMu.Unlock()
	for _, id := range sitHostileIDs(speaker) {
		sitMu.Lock()
		if d != nil && d.Parts[id] != nil && d.Parts[id].Named {
			out = append(out, d.Parts[id].Name)
		}
		sitMu.Unlock()
		out = append(out, npcName(id))
	}
	return out
}

// sitHostileIDs: the people on the other side of the speaker's live situation.
func sitHostileIDs(speaker string) []string {
	sk := relKey(speaker)
	sitMu.Lock()
	defer sitMu.Unlock()
	d := activeDangerLocked()
	if d == nil || (sk != "" && !d.Knowers[sk]) {
		return nil
	}
	mine := "A"
	if sp := d.Parts[speaker]; sp != nil && sp.Side == "B" {
		mine = "B"
	}
	var out []string
	for id, p := range d.Parts {
		if p.Side != mine && p.Side != "N" && p.Side != "" && id != "player" {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// sitView: everything, for the dashboard (and one person's view of it).
func sitView(forKey string) map[string]any {
	sitMu.Lock()
	var list []map[string]any
	dom := ""
	if d := activeDangerLocked(); d != nil {
		dom = d.ID
	}
	type mineRec struct{ id, typ, phase, status, side string }
	var mine []mineRec
	var n NPC
	if forKey != "" {
		n, _ = apiPerson(forKey)
	}
	for _, st := range sits {
		var parts []SitPart
		for _, p := range st.sortedParts() {
			c := *p
			c.Roles = append([]string(nil), p.Roles...)
			parts = append(parts, c)
		}
		var knowers []string
		for _, k := range st.knowersList() {
			knowers = append(knowers, socialKeyName(k))
		}
		list = append(list, map[string]any{"situationId": st.ID, "type": st.Type, "phase": st.Phase, "status": st.Status,
			"startedAgoS": int(time.Since(st.Started).Seconds()), "lastEventAgoS": int(time.Since(st.LastAt).Seconds()),
			"location": st.Place, "origin": st.Origin, "participants": parts, "observedFacts": append([]SitFact(nil), st.Facts...),
			"inferredFacts": append([]SitFact(nil), st.Infer...), "recentEventIds": append([]int64(nil), st.Events...), "threatStatus": st.Threat,
			"confidence": st.Confidence, "questId": st.QuestID, "encounterId": st.EncounterID, "businessId": st.BusinessID,
			"suspendedBy": st.SuspendedBy, "interrupted": st.Interrupted, "knowers": knowers, "dominant": st.ID == dom})
		if n.Key != "" && st.Knowers[n.Key] {
			side := ""
			if p := st.Parts[n.ID]; p != nil {
				side = p.Side
			}
			mine = append(mine, mineRec{st.ID, st.Type, st.Phase, st.Status, side})
		}
	}
	sitMu.Unlock()
	if list == nil {
		list = []map[string]any{}
	}
	out := map[string]any{"situations": list, "dominant": dom, "aftermath_s": int(sitAftermathS().Seconds()), "recent_s": int(sitRecentS().Seconds())}
	if n.Key != "" {
		out["npc"] = n.Name
		ctx := sitNote(n)
		if ctx == nil {
			ctx = []string{}
		}
		out["context"] = ctx
		var m []map[string]any
		for _, r := range mine {
			m = append(m, map[string]any{"situationId": r.id, "type": r.typ, "phase": r.phase, "status": r.status, "theirSide": r.side})
		}
		out["knows"] = m
	}
	return out
}

// sitInDanger: the speaker is in a live dangerous situation (active, or getting away).
func sitInDanger(speaker string) bool {
	sk := relKey(speaker)
	sitMu.Lock()
	defer sitMu.Unlock()
	d := activeDangerLocked()
	return d != nil && d.Status == "active" && (sk == "" || d.Knowers[sk] || d.Parts[speaker] != nil)
}

var sitLeisureRe = regexp.MustCompile(`(?i)(hangout|invite|shop|plan|quest|mission|errand|date|outfit|wear|clothes|dance|drink|eat|meal|schedule|visit|stepout|pullover|pull_over|stopcar|stop_car)`)

// sitActionAdjust: how an action ranks during danger: a mod's own tags first ("danger_ok"/"combat"/"safety" up,
// "leisure"/"not_in_danger" down), then its category and name.
func sitActionAdjust(a *ActionDef) (float64, string) {
	for _, t := range a.File.Tags {
		switch strings.ToLower(t) {
		case "danger_ok", "combat", "safety", "escape", "urgent":
			return 0.6, "fits the danger (tag " + t + ")"
		case "leisure", "not_in_danger", "casual":
			return -2, "not now: in danger (tag " + t + ")"
		}
	}
	switch strings.ToLower(a.Category) {
	case "combat", "fear & fight", "police", "companion":
		return 0.3, "fits the danger"
	case "quests", "emotes":
		return -1.5, "not now: in danger"
	}
	if sitLeisureRe.MatchString(a.Name) {
		return -1.5, "not now: in danger"
	}
	return 0, ""
}

func apiSituations(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/v1/situations", func(w http.ResponseWriter, r *http.Request) {
		ok(w, sitView(r.URL.Query().Get("npc")))
	})
}
