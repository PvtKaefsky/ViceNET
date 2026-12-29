package main

// (2.2.11) Walk-in customers. A role ticked "Customer-facing?" (the hire and job forms, the dashboard) gets
// ordinary people coming up to everyone in it while they're at work and the player is around the place, so a
// place you staffed looks alive:
//
//   - Only while you're within 150 m of the workplace, and only for an employee who's on the clock, not with you
//     as a companion, and inside their work area (35 m of the spot). They walk out of it: their customers leave.
//   - A customer is an ordinary person: the look of the ambient people around the place (the same sex as fits the
//     place: a strip club's customers are mostly men, a nail salon's mostly women), now and then someone who
//     isn't from around here. Never a kept (persistent) person, an employee, police or a story character.
//   - On foot: they appear out of your sight 40-70 m off and walk (sometimes jog) up. By car: the car is parked at
//     the kerb 70-100 m off, out of your sight, and they walk the rest of the way (no driving into the crowd).
//   - At the counter they ask for what the place offers, in their own words; the employee answers, and the talk
//     goes on as long as it needs. The employee serves them (ServeCustomer) or turns them away
//     (TurnAwayCustomer); the customer can call it too (CustomerDone). Then they leave: on foot out of your
//     sight, or back to the same car and off, and are removed once nobody sees them. If nobody settles it, they
//     give up after a few minutes.

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"
)

type customer struct {
	ID, Car    string
	Place      string
	Emp        string // the employee's key
	EmpID      string // their entity
	X, Y, Z    float64
	CarX, CarY float64
	CarZ       float64
	Stage      string // coming | talking | leaving
	Outcome    string // served | refused | gave up
	Spawned    time.Time
	TalkAt     time.Time
	Male       bool
	Run        string
	LastX      float64 // where they were at the last check (stuck: no progress)
	LastY      float64
	Stuck      int
	LastLine   time.Time // (2.2.14) the last line either of them said
	Nudges     int       // times the talk was picked back up after going quiet
	Met        bool      // the employee has started walking over to them
}

var (
	custMu    sync.Mutex
	custLive  = map[string]*customer{} // entity -> customer
	custNext  = map[string]time.Time{} // employee key -> when their next customer may come
	custPend  = map[string]int{}       // (2.2.11) place (lower case) -> customers being spawned right now
	custPendE = map[string]bool{}      // employee key -> one being spawned for them
)

const custCop = 0xA49E591C

func runCustomers() {
	t := time.NewTicker(3 * time.Second)
	defer t.Stop()
	for range t.C {
		func() {
			defer func() {
				if r := recover(); r != nil {
					logf("customers: recovered: %v", r)
				}
			}()
			custTick()
		}()
	}
}

func custTick() {
	s := currentWorld()
	if s == nil || !gameActive() {
		return
	}
	c := C()
	// the ones already here: walking up, at the counter, leaving
	custMu.Lock()
	live := make([]*customer, 0, len(custLive))
	for _, cu := range custLive {
		live = append(live, cu)
	}
	custMu.Unlock()
	for _, cu := range live {
		custStep(s, cu)
	}
	if !c.Customers {
		return
	}
	every := c.CustomerEveryMin
	if every < 0.5 {
		every = 0.5
	}
	maxAt := c.CustomerMaxAt
	if maxAt < 1 {
		maxAt = 1
	}
	for _, e := range activeEmployees() {
		if !roleCustomerFacing(e.Role) || !e.onDuty(s) {
			continue
		}
		if math.Hypot(s.Player.X-e.WorkX, s.Player.Y-e.WorkY) > 150 {
			continue
		}
		n := npcSnapshot(e.Key)
		if isCompanionNPC(n) || n.ID == "" {
			continue
		}
		p, ok := s.ped(n.ID)
		if !ok || p.Dead || p.Down || p.Veh || p.Combat {
			continue
		}
		if conf, in := empInPremises(e, p); (conf && !in) || (!conf && math.Hypot(p.X-e.WorkX, p.Y-e.WorkY) > 35) {
			continue // (2.4.5) recorded premises: only someone inside them serves (not one through a wall)
		}
		custMu.Lock()
		next, seen := custNext[e.Key]
		if !seen { // first time this session: the first one comes a little later, not the moment you arrive
			custNext[e.Key] = time.Now().Add(time.Duration((0.3 + rand.Float64()*0.7) * every * float64(time.Minute)))
			custMu.Unlock()
			continue
		}
		pk := strings.ToLower(e.WorkName)
		busy, atPlace := custPendE[e.Key], custPend[pk]
		for _, cu := range custLive {
			if cu.Emp == e.Key && cu.Stage != "leaving" {
				busy = true
			}
			if strings.EqualFold(cu.Place, e.WorkName) && cu.Stage != "leaving" {
				atPlace++
			}
		}
		due := time.Now().After(next) && !busy && atPlace < maxAt
		if due {
			// about one every N minutes, give or take half; staggered so a crew doesn't all get one at once
			custNext[e.Key] = time.Now().Add(time.Duration((0.5 + rand.Float64()) * every * float64(time.Minute)))
			custPend[pk]++ // counted before the spawn finishes: the limit per place holds (6 came at once)
			custPendE[e.Key] = true
		}
		custMu.Unlock()
		if due {
			go func(e Employee, eid, pk string) {
				defer func() {
					custMu.Lock()
					if custPend[pk]--; custPend[pk] <= 0 {
						delete(custPend, pk)
					}
					delete(custPendE, e.Key)
					custMu.Unlock()
				}()
				if err := spawnCustomer(e, eid); err != nil {
					docWrite("staff", "customer for "+e.Name+": "+err.Error())
				}
			}(e, n.ID, pk)
		}
	}
}

// custMaleShare: how many of the place's customers are men, by what the place is.
func custMaleShare(e Employee) float64 {
	hay := strings.ToLower(e.WorkName + " " + e.Role + " " + e.Desc + " " + placeInfo(e.WorkName))
	for _, w := range []string{"strip", "gentlemen", "exotic", "dancer", "escort", "brothel", "prostitut", "hooker", "their body", "sex work", "barber", "gun", "ammu", "tattoo", "mechanic", "garage", "auto"} {
		if strings.Contains(hay, w) {
			return 0.85
		}
	}
	for _, w := range []string{"nail", "salon", "beauty", "spa", "lingerie", "boutique", "lash", "brow", "wax", "makeup"} {
		if strings.Contains(hay, w) {
			return 0.2
		}
	}
	return 0.5
}

// custLook: an ordinary person's look for a customer: mostly the people around the place, now and then someone
// who isn't from around here.
func custLook(s *Snapshot, e Employee, male bool) (string, bool) {
	if rand.Intn(100) >= C().CustomerOutsidePct {
		var pool []string
		for _, p := range s.Peds {
			if !p.Human || p.Dead || p.Prot || p.PC != 0 || p.Follower || p.Guard || p.Inpv || p.MK == "" || p.Male != male || p.Grp == custCop {
				continue
			}
			if math.Hypot(p.X-e.WorkX, p.Y-e.WorkY) > 150 || isPersisted(p.ID) {
				continue
			}
			if _, emp := employeeOf(p.ID); emp {
				continue
			}
			if mn := modelNameFor(p.MK); mn != "" && (nonAmbientModel(mn) || !strings.HasPrefix(strings.ToLower(mn), "a_")) {
				continue
			}
			pool = append(pool, p.MK)
		}
		if len(pool) > 0 {
			return pool[rand.Intn(len(pool))], true
		}
	}
	mk, _, ok := ambientLook(male, [2]float64{e.WorkX, e.WorkY}, false)
	return mk, ok
}

func spawnCustomer(e Employee, empID string) error {
	s := currentWorld()
	if s == nil {
		return fmt.Errorf("no game")
	}
	male := rand.Float64() < custMaleShare(e)
	mk, ok := custLook(s, e, male)
	if !ok {
		return fmt.Errorf("no ordinary look of that sex seen yet")
	}
	cu := &customer{Place: e.WorkName, Emp: e.Key, EmpID: empID, Stage: "coming", Spawned: time.Now(), Male: male}
	var sx, sy, sz, sh float64
	byCar := rand.Intn(100) < C().CustomerCarPct
	if byCar {
		// a kerb 70-100 m off, out of your sight; the car is parked there and they walk the rest
		// (2.2.29) a kerb 65-110 m off, out of your sight, through the spawn placement service (beside the road,
		// never in a lane or on another car); the car is parked there and they walk the rest
		found := false
		if sp, ok := vehParkSpot(e.WorkX, e.WorkY, e.WorkZ, 65, 100, "customer car", func(cx, cy float64) bool {
			dd := math.Hypot(cx-e.WorkX, cy-e.WorkY)
			return dd >= 65 && dd <= 110 && math.Hypot(cx-s.Player.X, cy-s.Player.Y) >= 40 && !onScreen(s, cx, cy)
		}); ok {
			if vmk := bizCarModel("customer"); vmk != "" {
				if veh, err := spawnParked(vmk, sp); err == nil {
					cu.Car, cu.CarX, cu.CarY, cu.CarZ = veh, sp.X, sp.Y, sp.Z
					sx, sy, sz, sh = sp.X+sp.KX*1.8, sp.Y+sp.KY*1.8, sp.Z+0.5, sp.H
					found = true
				}
			}
		}
		byCar = found
	}
	if !byCar {
		found := false
		for try := 0; try < 4 && !found; try++ {
			px, py, ok := offScreenNear(s, e.WorkX, e.WorkY, 40, 70)
			if !ok {
				continue
			}
			if x, y, z, _, ok := pedSafeSpot(px, py, e.WorkZ); ok && math.Hypot(x-s.Player.X, y-s.Player.Y) > 25 && !onScreen(s, x, y) {
				sx, sy, sz, found = x, y, z+0.3, true
			}
		}
		if !found {
			return fmt.Errorf("no spot out of your sight to come from")
		}
		sh = math.Atan2(-(e.WorkX-sx), e.WorkY-sy) * 180 / math.Pi
	}
	id, err := spawnPedAt(mk, sx, sy, sz, sh)
	if err != nil {
		if cu.Car != "" {
			sendCmd("ACT", "despawn_car", empID, cu.Car, "")
		}
		return err
	}
	cu.ID, cu.X, cu.Y, cu.Z = id, sx, sy, sz
	keepAlive(id)
	getNPC(id)
	what := e.Role
	if e.Desc != "" {
		what += " (" + truncate(e.Desc, 160) + ")"
	}
	info := ""
	if pi := placeInfo(e.WorkName); pi != "" {
		// (2.2.20) what the player wrote is what the place really is, whatever its name says
		info = " What this place REALLY is (this is why people come here, whatever its name or sign says): " + truncate(pi, 600) + " " + nameIsFront(e.WorkName)
	}
	addMemory(id, fmt.Sprintf("You're an ordinary customer at %s.%s You came to get something there from %s, the %s: something that place really offers and their job covers. You ask for it, talk it through if you need to, and once you've got it, or they won't help you, you say a short goodbye and go. You're a stranger to them: you don't know their names unless they tell you.",
		e.WorkName, info, strings.Split(e.Name, " ")[0], what))
	custMu.Lock()
	custLive[id] = cu
	custMu.Unlock()
	// walk up to the employee themselves with the game's route planner (around obstacles; it stops 2 m short):
	// a go-to a spot by them got people stuck on objects when the spot was off the walkable ground
	// (2.2.14) walking, always: they come in at a walk and the employee comes to meet them
	cu.Run = ""
	sendCmd("ACT", "approach", id, empID, "")
	how := "on foot"
	if cu.Car != "" {
		how = "by car (parked " + distWords(math.Hypot(cu.CarX-e.WorkX, cu.CarY-e.WorkY)) + " off)"
	}
	docWrite("staff", fmt.Sprintf("a customer for %s at %s, %s", e.Name, e.WorkName, how))
	return nil
}

// custStep: one customer, one tick.
func custStep(s *Snapshot, cu *customer) {
	p, ok := s.ped(cu.ID)
	if !ok {
		// not in the game's list (yet, or any more): a fresh spawn gets a moment; after that they're gone
		if time.Since(cu.Spawned) > 20*time.Second {
			custDrop(cu, cu.Stage == "leaving")
		}
		return
	}
	if p.Dead {
		custDrop(cu, false) // left to the game, like anyone who died
		return
	}
	e, isEmp := employeeByKey(cu.Emp)
	ep, epOK := s.ped(cu.EmpID)
	empGone := !isEmp || !epOK || ep.Dead || ep.Down || isCompanionNPC(npcSnapshot(cu.Emp))
	conf := false
	if !empGone {
		in := false
		conf, in = empInPremises(e, ep)
		empGone = (conf && !in) || (!conf && math.Hypot(ep.X-e.WorkX, ep.Y-e.WorkY) > 35)
	}
	switch cu.Stage {
	case "coming":
		if empGone || math.Hypot(s.Player.X-e.WorkX, s.Player.Y-e.WorkY) > 220 {
			custLeave(cu, "gave up")
			return
		}
		if time.Since(cu.Spawned) > 3*time.Minute { // stuck on the way
			custLeave(cu, "gave up")
			return
		}
		d := math.Hypot(p.X-ep.X, p.Y-ep.Y)
		// (2.2.14) the employee sees them coming and walks over to meet them (not waiting like a statue)
		if d < 14 && !cu.Met && !ep.Combat && !ep.Veh {
			cu.Met = true
			if !conf { // (2.4.5) kept to their premises: they wait at their spot; the customer comes in to them
				sendCmd("ACT", "approach", cu.EmpID, cu.ID, "")
			} else {
				sendCmd("ACT", "face", cu.EmpID, cu.ID, "")
			}
		}
		if d > 3.2 {
			if time.Since(cu.TalkAt) > 9*time.Second { // every 9 s: re-aim at the employee; not moving = stuck
				cu.TalkAt = time.Now()
				if math.Hypot(p.X-cu.LastX, p.Y-cu.LastY) < 1.5 && cu.LastX != 0 {
					cu.Stuck++
				} else {
					cu.Stuck = 0
				}
				cu.LastX, cu.LastY = p.X, p.Y
				if cu.Stuck >= 2 && d < 60 { // caught on something for 18 s+: set down on safe ground by them, out of sight
					x, y, z, ok := 0.0, 0.0, 0.0, false
					if prem, c := confinedPremises(e); c { // (2.4.5) inside the premises, by the employee
						if a, found := nearestPremisesAnchor(prem, ep); found {
							x, y, z, ok = a.X, a.Y, a.Z+0.3, true
						}
					} else {
						x, y, z, _, ok = pedSafeSpot(ep.X+4, ep.Y+4, ep.Z)
					}
					if ok && !onScreen(s, p.X, p.Y) && !onScreen(s, x, y) {
						placePed(cu.ID, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z))
						docWrite("staff", "a customer was stuck on the way: moved by the employee (out of your sight)")
					}
					cu.Stuck = 0
				}
				sendCmd("ACT", "approach", cu.ID, cu.EmpID, cu.Run)
			}
			return
		}
		cu.Stage, cu.TalkAt = "talking", time.Now()
		sendCmd("ACT", "face", cu.ID, cu.EmpID, "")
		sendCmd("ACT", "face", cu.EmpID, cu.ID, "")
		trig := fmt.Sprintf("(You just walked up to %s at %s, the staff there. Ask for what you came for, in your own words: short, the way a customer does.)", strings.Split(e.Name, " ")[0], e.WorkName)
		if pi := placeInfo(e.WorkName); pi != "" { // (2.2.20) what you came for comes from what the place really is
			trig = fmt.Sprintf("(You just walked up to %s, the staff here. What this place really is, and why you came: %s %s Ask for what you came for, in your own words: short, the way a customer like you does.)", strings.Split(e.Name, " ")[0], truncate(pi, 600), nameIsFront(e.WorkName))
		}
		id, emp := cu.ID, cu.EmpID
		requestSpeak(P3Reaction, "customer", trig, 0, func(t *SpeechTurn) { npcRespondT(id, emp, trig, 0, t) })
	case "talking":
		if empGone {
			custLeave(cu, "gave up")
			return
		}
		// (2.2.14) the talk goes on until it's settled: gone quiet for 12 s, the customer picks it back up (asks
		// again, answers, pushes, or wraps it up); after 5 of those, or 4 minutes, they give up
		last := cu.LastLine
		if last.IsZero() {
			last = cu.TalkAt
		}
		if time.Since(cu.TalkAt) > 4*time.Minute {
			custLeave(cu, "gave up")
			return
		}
		if time.Since(last) > 12*time.Second && !pedSpeakingNow(cu.ID) && !pedSpeakingNow(cu.EmpID) {
			if cu.Nudges >= 5 {
				custLeave(cu, "gave up")
				return
			}
			cu.Nudges++
			cu.LastLine = time.Now()
			sendCmd("ACT", "face", cu.ID, cu.EmpID, "")
			sendCmd("ACT", "face", cu.EmpID, cu.ID, "")
			trig := fmt.Sprintf("(You're still at the counter with %s and you haven't got what you came for yet. Keep it going: answer them, ask again, push a little, or say how you'll take it. If it's settled (you've got it, or they won't), say a short goodbye and use CustomerDone.)", strings.Split(e.Name, " ")[0])
			id, emp := cu.ID, cu.EmpID
			requestSpeak(P3Reaction, "customer", trig, 0, func(t *SpeechTurn) { npcRespondT(id, emp, trig, 0, t) })
		}
	case "leaving":
		// removed once out of your sight and far enough (or after a good while, wherever they are)
		far := math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y)
		if (far > 45 && !onScreen(s, p.X, p.Y)) || far > 160 || time.Since(cu.TalkAt) > 4*time.Minute {
			custDrop(cu, true)
		}
	}
}

// custLeave: they're done (served, refused, or gave up): back to their car, or off on foot out of sight.
func custLeave(cu *customer, outcome string) {
	custMu.Lock()
	if cu.Stage == "leaving" {
		custMu.Unlock()
		return
	}
	cu.Stage, cu.Outcome, cu.TalkAt = "leaving", outcome, time.Now()
	custMu.Unlock()
	s := currentWorld()
	if cu.Car != "" {
		sendCmd("ACT", "take_car", cu.ID, cu.Car, "")
		id := cu.ID
		go func() {
			for i := 0; i < 20; i++ { // in the car: drive off, away from the place
				time.Sleep(2 * time.Second)
				w := currentWorld()
				if w == nil {
					return
				}
				p, ok := w.ped(id)
				if !ok || p.Dead {
					return
				}
				if p.Veh {
					a := rand.Float64() * 2 * math.Pi
					sendCmd("ACT", "drive_car", id, noID, fmt.Sprintf("%.1f,%.1f,%.1f,10", cu.X+500*math.Cos(a), cu.Y+500*math.Sin(a), cu.Z))
					return
				}
			}
		}()
	} else if s != nil {
		// on foot: away from you, to a spot out of your sight
		if p, ok := s.ped(cu.ID); ok {
			a := math.Atan2(p.Y-s.Player.Y, p.X-s.Player.X) + (rand.Float64()-0.5)*1.2
			tx, ty := p.X+80*math.Cos(a), p.Y+80*math.Sin(a)
			if x, y, z, _, ok := pedSafeSpot(tx, ty, p.Z); ok {
				sendCmd("ACT", "goto", cu.ID, noID, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z))
			} else {
				sendCmd("ACT", "wander", cu.ID, noID, "")
			}
		}
	}
	e, _ := employeeByKey(cu.Emp)
	switch outcome {
	case "served":
		addMemory(cu.Emp, "You served a customer at "+e.WorkName+".")
	case "refused":
		addMemory(cu.Emp, "You turned a customer away at "+e.WorkName+".")
	}
	docWrite("staff", fmt.Sprintf("customer at %s (%s): %s, leaving", e.WorkName, e.Name, outcome))
}

// custDrop: out of the world (the car too) and forgotten.
func custDrop(cu *customer, despawn bool) {
	custMu.Lock()
	delete(custLive, cu.ID)
	custMu.Unlock()
	if despawn {
		if cu.Car != "" {
			sendCmd("ACT", "despawn_car", cu.ID, cu.Car, "")
		}
		time.AfterFunc(500*time.Millisecond, func() { despawnPed(cu.ID) })
	} else {
		sendCmd("ACT", "release", cu.ID, noID, "")
	}
}

// customerOf: the live customer this entity is (nil: not one).
func customerOf(id string) *customer {
	custMu.Lock()
	defer custMu.Unlock()
	return custLive[id]
}

// customerAt: the customer talking with this employee entity right now.
func customerAt(empID string) *customer {
	custMu.Lock()
	defer custMu.Unlock()
	for _, cu := range custLive {
		if cu.EmpID == empID && cu.Stage == "talking" {
			return cu
		}
	}
	return nil
}

// custSettle: the employee or the customer called it; the customer says nothing more and goes after a beat.
func custSettle(cu *customer, outcome string) {
	if cu == nil {
		return
	}
	time.AfterFunc(6*time.Second, func() { custLeave(cu, outcome) }) // the closing line gets said first
}

func customerActions() []*ActionDef {
	return []*ActionDef{
		{Name: "ServeCustomer", Category: "Work", DefaultOn: true, Params: `{"what": "what you give them or do for them"}`,
			Description: "At work: you give the customer in front of you what they asked for (the sale, the service). Once it's done, they go.",
			Effect:      "the customer gets it and leaves", When: "a customer is at your counter",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return customerAt(p.ID) != nil },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				cu := customerAt(n.ID)
				if cu == nil {
					return ""
				}
				custSettle(cu, "served")
				if w := strings.TrimSpace(prm["what"]); w != "" {
					return n.Name + " served a customer: " + w
				}
				return n.Name + " served a customer"
			}},
		{Name: "TurnAwayCustomer", Category: "Work", DefaultOn: true, Params: `{"why": "why not"}`,
			Description: "At work: you won't (or can't) give the customer in front of you what they want. They go.",
			Effect:      "the customer leaves without it", When: "a customer is at your counter",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return customerAt(p.ID) != nil },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				cu := customerAt(n.ID)
				if cu == nil {
					return ""
				}
				custSettle(cu, "refused")
				return n.Name + " turned a customer away"
			}},
		{Name: "CustomerDone", Category: "Work", DefaultOn: true, Params: `{"got_it": "yes or no"}`,
			Description: "You're a customer: you got what you came for (or they won't help you), so you go now.",
			Effect:      "you leave", When: "you're a customer here",
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				cu := customerOf(p.ID)
				return cu != nil && cu.Stage == "talking"
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				cu := customerOf(n.ID)
				if cu == nil {
					return ""
				}
				out := "served"
				if g := strings.ToLower(strings.TrimSpace(prm["got_it"])); g == "no" || g == "false" {
					out = "refused"
				}
				custSettle(cu, out)
				return ""
			}},
	}
}

func init() { actionDefs = append(actionDefs, customerActions()...) }

// customerNote: the customer knows they're one; the employee knows who's at the counter and how it ends.
func customerNote(speaker string) []string {
	truth := func(place string) string {
		if pi := placeInfo(place); pi != "" {
			return " What " + place + " REALLY is (this overrides its name and sign, and decides what's asked for and sold here): " + truncate(pi, 600) + " " + nameIsFront(place)
		}
		return ""
	}
	if cu := customerOf(speaker); cu != nil && cu.Stage == "talking" {
		return []string{"[CUSTOMER] You're a customer here, talking to the staff. Keep it to what you came for." + truth(cu.Place) + " When you've got it, or they won't help you, say a short goodbye and use CustomerDone."}
	}
	if cu := customerAt(speaker); cu != nil {
		return []string{"[CUSTOMER] A customer is in front of you at work, asking for something." + truth(cu.Place) + " Deal with them the way your job and the place go: help them, sell to them, or say no. When you've given them what they asked for, use ServeCustomer; if you won't or can't, use TurnAwayCustomer. They're a stranger to you."}
	}
	return nil
}

// custNoteLine (2.2.14): someone said a line; if it's a customer or the employee serving one, their talk is alive.
func custNoteLine(id string) {
	custMu.Lock()
	defer custMu.Unlock()
	if cu := custLive[id]; cu != nil {
		cu.LastLine = time.Now()
		return
	}
	for _, cu := range custLive {
		if cu.EmpID == id && cu.Stage == "talking" {
			cu.LastLine = time.Now()
		}
	}
}

// nameIsFront (2.2.26): a place whose "About this place" says what it really is: its name is only a front. A
// customer at "Wholesale Furniture Outlet", described as a place for sex work, still came in "lookin' for a new
// sofa": the name outweighed the description.
func nameIsFront(place string) string {
	return "\"" + place + "\" is only the name on the sign: nobody comes here for what that name suggests, and you never ask for it."
}
