package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Companion moves (2.0.31): follow the player in their own car (whether the player drives or walks), back to
// following on foot, take the car the player is looking at for them, and following at gunpoint (the plain
// follower package, as before 2.0.16, for someone made to come along).

type carFollowState struct {
	since, lastBusy, lastCmd, lastCar time.Time
	lastExit                          time.Time
	mode                              string      // "car" (getting to their car), "after_car", "after_foot", "park"
	stopped                           atomic.Bool // (2.2.31) set by stopCarFollow, read by the session's loop
	gen                               int64       // (2.2.31) this session; an old session never touches a newer one
	slot                              int         // (2.2.31) place in the convoy (0: closest behind you)
	playerInCar                       bool
	wpX, wpY                          float64
	wpAt, wpSeen                      time.Time
	dismount                          bool
	// (2.0.34) stuck on the way to you: where they were, since when they haven't got anywhere
	sX, sY                       float64
	sAt, stuckSince, lastUnstick time.Time
	unsticks                     int
	wasIn                        bool
}

var (
	carFollowMu  sync.Mutex
	carFollow    = map[string]*carFollowState{} // NPC key -> following in their car
	carFollowGen atomic.Int64
)

// carFollowCurrent (2.2.31): gen is still the running session for key.
func carFollowCurrent(key string, gen int64) bool {
	carFollowMu.Lock()
	defer carFollowMu.Unlock()
	st := carFollow[key]
	return st != nil && st.gen == gen && !st.stopped.Load()
}

func carFollowing(key string) bool {
	carFollowMu.Lock()
	defer carFollowMu.Unlock()
	_, ok := carFollow[key]
	return ok
}

func startCarFollow(n NPC) {
	carFollowMu.Lock()
	if _, ok := carFollow[n.Key]; ok {
		carFollowMu.Unlock()
		return
	}
	st := &carFollowState{since: time.Now(), mode: "car", gen: carFollowGen.Add(1), slot: len(carFollow)}
	carFollow[n.Key] = st
	carFollowMu.Unlock()
	go runCarFollow(n.Key, st)
}

func stopCarFollow(key string) {
	carFollowMu.Lock()
	st := carFollow[key]
	delete(carFollow, key)
	carFollowMu.Unlock()
	if st != nil {
		st.stopped.Store(true)
	}
}

// runCarFollow: (2.1.87) FollowInCar on the overflow car's loop (overflow.go), the one that works: out of the
// companion loop altogether (OFCAR), straight into their own car at the wheel (no walking to it, and back in at
// once if they come out), and every 6 s the crew's drive to where you are, stopping 15 m short, at "Companions'
// car speed". Gone from the old loop: the busy hold (a fight cleared it and their driving task), the "that isn't
// their car: get out" check every 8 s, walking over to the car, the back-up-when-stuck moves and pulling up
// 50 m from you. You on foot: they wait in the car, and drive up again once you're 60 m off. Kept: they drive
// you when you get in their car as the passenger, and they get out and walk once you've both reached your map
// pin.
func runCarFollow(key string, st *carFollowState) {
	var veh, held string
	supervised := ""
	defer func() {
		if supervised != "" { // (2.2.31) the supervisor stops driving them for this session (never a newer one)
			sendCmd("CARFOL", supervised, "off", fmt.Sprint(st.gen))
		}
		if held != "" && !carFollowingOther(key, st.gen) {
			sendCmd("OFCAR", held, "0")
			sendCmd("ACT", "unbusy", held, noID, "")
			unregisterPackage(held, BusyPackage)
		}
	}()
	var lastCmd, lastHold time.Time
	missing := 0
	parked := false
	var lastSup time.Time
	for !st.stopped.Load() {
		if lastCmd.IsZero() {
			time.Sleep(500 * time.Millisecond)
		} else {
			time.Sleep(1500 * time.Millisecond)
		}
		if st.stopped.Load() { // told something else meanwhile (get out, wait in the car): nothing more from here
			return
		}
		n := npcSnapshot(key)
		if !(n.Following || n.Guard) || n.Deceased {
			stopCarFollow(key)
			return
		}
		s := currentWorld()
		if s == nil || !gameActive() || n.ID == "" {
			continue
		}
		p, ok := s.ped(n.ID)
		if !ok { // out of the nearby list (far behind): asked directly, as the overflow car does
			if e, got := entityInfo(n.ID); got && e.Exists {
				// (2.2.31) in a car isn't at the wheel: the car's driver seat says who drives
				drv := false
				if veh != "" && e.Veh {
					if ve, ok2 := entityInfo(veh); ok2 && ve.Exists && ve.Drv == n.ID {
						drv = true
					}
				}
				p, ok, missing = Ped{ID: n.ID, X: e.X, Y: e.Y, Z: e.Z, Veh: e.Veh, Drv: drv}, true, 0
			} else if missing++; missing >= 3 {
				docWrite("companion", n.Name+": FollowInCar stopped: they're gone")
				stopCarFollow(key)
				return
			} else {
				continue
			}
		}
		if p.Dead {
			continue
		}
		if veh == "" {
			// no car yet: they keep following on foot meanwhile (still in the companion loop); asked again every 30 s
			if time.Since(st.lastCar) < 30*time.Second {
				continue
			}
			st.lastCar = time.Now()
			v, why := ownCarNear(n)
			if v == "" {
				docWrite("companion", n.Name+": FollowInCar: no car for them ("+why+"); trying again in 30 s")
				continue
			}
			veh = v
		}
		if held != n.ID || time.Since(lastHold) > 5*time.Second {
			if held != "" && held != n.ID {
				sendCmd("OFCAR", held, "0")
			}
			held, lastHold = n.ID, time.Now()
			sendCmd("OFCAR", n.ID, "1")
			if !hasPackage(n.ID, BusyPackage) {
				registerPackage(n.ID, BusyPackage, 40, 0, false, "none", "", "car_follow")
			}
		}
		if !p.Veh || !p.Drv {
			// not at the wheel (just told, a crash, the game's reaction): straight in at the wheel of their car
			if p.Inpv && s.Player.Veh && !p.Drv {
				continue // riding in yours while you drive: they change cars at your next stop
			}
			if time.Since(st.lastExit) > 3*time.Second {
				st.lastExit = time.Now()
				// (2.2.31) not put back in: hurt or down, in a fight, told to get out, or their car moving with
				// someone else at the wheel
				if p.Combat || p.HP > 0 && p.HP < 110 || carExitOrdered(n.ID) {
					continue
				}
				if e, got := entityInfo(veh); got && e.Exists && e.Drv != "" && e.Drv != n.ID {
					docWrite("companion", n.Name+": FollowInCar: someone else is at the wheel of their car: not put back in")
					continue
				}
				if e, got := entityInfo(veh); !got || !e.Exists {
					veh, st.lastCar = "", time.Time{} // their car is gone: another one at once, on foot meanwhile
					sendCmd("OFCAR", n.ID, "0")
					held = ""
					continue
				}
				sendCmd("INTOVEH", n.ID, veh, "-1")
				lastCmd = time.Time{}
			}
			continue
		}
		if p.Inpv {
			continue // you're riding in their car: they're driving you
		}
		// at your map pin, both of you (2.0.33): they park and walk with you
		if s.Player.Veh && time.Since(st.wpAt) > 5*time.Second {
			if wx, wy, _, ok := waypointNow(); ok {
				st.wpX, st.wpY, st.wpSeen = wx, wy, time.Now()
			}
			st.wpAt = time.Now()
		}
		if st.playerInCar && !s.Player.Veh && !st.wpSeen.IsZero() && time.Since(st.wpSeen) < 15*time.Minute &&
			math.Hypot(s.Player.X-st.wpX, s.Player.Y-st.wpY) <= 200 {
			st.dismount = true
		}
		if s.Player.Veh {
			st.dismount = false
		}
		st.playerInCar = s.Player.Veh
		if st.dismount && math.Hypot(p.X-st.wpX, p.Y-st.wpY) <= 200 {
			stopCarFollow(key)
			if supervised != "" {
				sendCmd("CARFOL", supervised, "off", fmt.Sprint(st.gen))
				supervised = ""
			}
			sendCmd("OFCAR", n.ID, "0")
			sendCmd("ACT", "unbusy", n.ID, noID, "")
			unregisterPackage(n.ID, BusyPackage)
			held = ""
			sendCmd("ACT", "park", n.ID, noID, "")
			go func(id, k string) {
				// (2.2.31) out only once the car has stopped, and only if no new follow order came meanwhile
				for i := 0; i < 10; i++ {
					time.Sleep(time.Second)
					if carFollowing(k) {
						return
					}
					if w := currentWorld(); w != nil {
						if pp, ok := w.ped(id); ok && pp.Veh && pedCarSpeed(w, id) < 0.5 {
							break
						}
					}
				}
				if !carFollowing(k) {
					sendCmd("ACT", "leave_vehicle", id, noID, "")
				}
			}(n.ID, key)
			publish("action", n.Name, n.Name+" parks and follows you on foot (you're there)", nil)
			return
		}
		// (2.2.31) the supervisor in ViceNet.asi drives them: one task kept, its speed set every 200 ms, a slow
		// approach and a stop near you (Settings: "Follow-in-car supervisor"; off: the old 6 s drive orders below)
		if C().CarFollowSupervisor {
			if supervised != n.ID || time.Since(lastSup) > 10*time.Second {
				lastSup = time.Now()
				if supervised != "" && supervised != n.ID {
					sendCmd("CARFOL", supervised, "off", fmt.Sprint(st.gen))
				}
				supervised = n.ID
				rush := "0"
				if C().CompanionCarRush {
					rush = "1"
				}
				sendCmd("CARFOL", n.ID, veh, fmt.Sprintf("%.1f", ofSpeed()), rush, fmt.Sprint(st.slot), fmt.Sprint(carFollowTaskKind()), fmt.Sprint(st.gen))
			}
			continue
		}
		// the crew's driving: to where you are, every 6 s; you on foot, only once you're 60 m off
		d := math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y)
		// (2.1.89) up with you and you're stopped (or on foot): they pull up and stop (brake) instead of circling
		// round you; on again once you're 35 m off or moving (on foot: 60 m, as before)
		if parked && ((s.Player.Veh && (d > 35 || s.Player.Speed >= 4)) || (!s.Player.Veh && d > 60)) {
			parked, lastCmd = false, time.Time{}
		}
		if !p.Combat && !parked && d <= 25 && s.Player.Speed < 4 {
			parked = true
			sendCmd("ACT", "park", n.ID, noID, "")
		}
		if !p.Combat && !parked && (s.Player.Veh || d > 60) && time.Since(lastCmd) > 6*time.Second {
			lastCmd = time.Now()
			sendCmd("ACT", "drive_car", n.ID, noID, fmt.Sprintf("%.1f,%.1f,%.1f,15,fast,%.1f%s", s.Player.X, s.Player.Y, s.Player.Z, ofSpeed(), ofRush()))
		}
	}
}

func init() {
	actionDefs = append(actionDefs,
		&ActionDef{Name: "FollowInCar", Category: "Companion", DefaultOn: true,
			Description: "You're with the player and they asked you to follow them in YOUR car: get in your car and drive after them, whether they drive or walk (you pull up near them when they're on foot). A fight comes first.",
			Effect:      "gets in their own car (spawned nearby if it isn't), escorts the player's car or drives to where the player is on foot; combat AI takes over in a fight",
			When:        "following the player, not fighting",
			eligible:    func(p Ped, n NPC, s *Snapshot) bool { return (n.Following || p.Follower) && !p.Combat },
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				if r := activeRide(n.Key); r != nil { // (2.0.53) following you now, not driving you
					rideMu.Lock()
					r.State = "failed"
					r.Note = "follows you in their car instead"
					rideMu.Unlock()
				}
				forgetOverflow(n.Key) // (2.1.81) asked for: theirs to keep, not an overflow car that stops when you get out
				onPackageRemoved(n.ID, WaitPackage)
				unregisterPackage(n.ID, WaitPackage)
				startCarFollow(n)
				addMemory(n.Key, "You're following "+playerName()+" in your own car.")
				return n.Name + " follows you in their car"
			}},
		&ActionDef{Name: "FollowOnFoot", Category: "Companion", DefaultOn: true,
			Description: "You're with the player and they want you on foot with them: they said to get out of the car (\"get out\", \"hop out\", \"we're here\", \"let's walk\", \"park it, come on\") or asked you to follow on foot. Get out of the car you're in (yours or theirs) and walk with them. Pick this whenever they tell you to get out of the car.",
			Effect:      "ends any ride / following in their car, gets out of the vehicle, back to following the player on foot",
			When:        "following the player",
			eligible:    func(p Ped, n NPC, s *Snapshot) bool { return n.Following || p.Follower },
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				followOnFoot(n, "asked")
				return n.Name + " gets out and follows you on foot"
			}},
		&ActionDef{Name: "WaitInCar", Category: "Companion", DefaultOn: true,
			Description: "You're with the player and they asked you to wait in the car: get back into the last car you were in and wait there until they come back or call you (ComeAlong).",
			Effect:      "gets into the last vehicle they were in (their own at the wheel, the player's as a passenger) and waits there, out of the follow loop",
			When:        "following the player, not waiting, not fighting",
			eligible:    func(p Ped, n NPC, s *Snapshot) bool { return (n.Following || p.Follower) && !n.Waiting && !p.Combat },
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				stopCarFollow(n.Key)
				sendCmd("ACT", "board_last_car", n.ID, noID, "")
				withNPC(n.Key, func(x *NPC) { x.Waiting = true })
				registerPackage(n.ID, WaitPackage, 35, 0, true, "none", "player", "WaitInCar")
				return n.Name + " waits in the car"
			}},
		&ActionDef{Name: "HijackCarForPlayer", Category: "Crime", DefaultOn: true, Experimental: true,
			Params:      `{"car": "the car's ID from 'Cars around' (C1, C2...) that the player means: the one they're looking at, or the one they describe (colour, model, where). Empty when you can't tell which one they mean"}`,
			Description: "Take a car for the player when they ask: run over to it, pull out whoever's driving (if anyone) and bring it to them. Pick the car from 'Cars around'. Not sure which one they mean? Leave car empty: you'll ask them which.",
			Effect:      "TASK_ENTER_VEHICLE with jacking on that car; then drives it over to the player and stops",
			When:        "on foot, not fighting, cars nearby",
			// (2.1.50) any car near them, not only the one the player happens to look at (it hardly ever fired)
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				if p.Veh || p.Combat {
					return false
				}
				for _, v := range s.Vehs {
					if v.ID != "" && !v.Mine && math.Hypot(v.X-p.X, v.Y-p.Y) < 60 {
						return true
					}
				}
				return false
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				veh := ""
				if v, ok := carByRef(n.Key, prm["car"]); ok {
					veh = v.ID
				} else if s.Player.Look != nil && s.Player.Look.T == 2 && s.Player.Look.ID != "" {
					veh = s.Player.Look.ID
				}
				if veh == "" {
					go askWhichCar(n)
					return n.Name + " asks which car you mean"
				}
				act("jack_car", n, veh, "run")
				go bringCarToPlayer(n.Key, veh)
				go emitEvent("carjacking", map[string]any{"for": playerName()}, n.ID, "", EmitOpts{Text: n.Name + " is taking a car for " + playerName(), ShortLived: true, Importance: 4})
				return n.Name + " goes to take that car for you"
			}},
		&ActionDef{Name: "ForcedToFollow", Category: "Crime", DefaultOn: true,
			Description: "The player is holding you at gunpoint and makes you come with them: you follow them, scared and unwilling (no fighting for them, no friendship). Only when you're actually being forced.",
			Effect:      "the plain follower package (as before 2.0.16): follows the player without joining their side; ends with StopFollowing (let go)",
			When:        "not following, not police, the player is holding a weapon",
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				return !(n.Following || p.Follower) && !n.Police && s.Player.Armed
			},
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				sendCmd("ACT", "follow", n.ID, noID, "") // the old follower package, not the bodyguard
				withNPC(n.ID, func(x *NPC) { x.Following, x.Guard, x.Captive, x.Waiting = true, false, true, false })
				followMu.Lock()
				followChanged[n.ID] = time.Now()
				followMu.Unlock()
				go companionPackages(n.ID, true, false)
				addMemory(n.Key, playerName()+" is forcing you to go with them at gunpoint.")
				return n.Name + " is made to follow you at gunpoint"
			}},
	)
}

// bringCarToPlayer: once they're at the wheel of the car they took, they drive it over to the player and stop.
func bringCarToPlayer(key, veh string) {
	t0 := time.Now()
	driving := false
	var last time.Time
	for time.Since(t0) < 3*time.Minute {
		time.Sleep(1500 * time.Millisecond)
		n := npcSnapshot(key)
		s := currentWorld()
		if s == nil || n.ID == "" {
			continue
		}
		p, ok := s.ped(n.ID)
		if !ok || p.Dead || p.Combat {
			if ok && p.Dead {
				return
			}
			continue
		}
		if !p.Veh || !p.Drv {
			if driving {
				return // got out (or were pulled out)
			}
			continue
		}
		driving = true
		d := math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y)
		if d <= 10 {
			sendCmd("ACT", "park", n.ID, noID, "")
			noteCarTaken(n, veh)
			return
		}
		if time.Since(last) > 6*time.Second {
			last = time.Now()
			sendCmd("ACT", "drive_car", n.ID, noID, fmt.Sprintf("%.1f,%.1f,%.1f,10,fast", s.Player.X, s.Player.Y, s.Player.Z))
		}
	}
}

func noteCarTaken(n NPC, veh string) {
	addMemory(n.Key, "You took a car for "+playerName()+" and brought it to them.")
	trig := "(You just stole a car for " + playerName() + " and pulled up next to them in it. One short line.)"
	requestSpeak(P1Directed, "hijack-done", trig, 0, func(t *SpeechTurn) { npcRespondT(n.ID, "player", trig, 1, t) })
}

// captiveNote: someone held at gunpoint knows it.
func captiveNote(n NPC) []string {
	if !n.Captive {
		return nil
	}
	return []string{playerName() + " is forcing you to go with them at gunpoint. You're scared and you don't want to be here; you do what you're told (for now), and you're not on their side."}
}

// carSpotBehind (2.0.34): a road node out of view behind the player, 60-110 m off.
func carSpotBehind(s *Snapshot) (float64, float64, float64, bool) {
	for _, d := range []float64{80, 110, 60} {
		for _, turn := range []float64{0, 35, -35} {
			bx, by, bz := spawnBehindTurn(s, d, turn)
			if x, y, z, _, ok := roadNode(bx, by, bz); ok {
				if dd := math.Hypot(x-s.Player.X, y-s.Player.Y); dd >= 45 && dd <= 160 {
					return x, y, z, true
				}
			}
		}
	}
	return 0, 0, 0, false
}

// (2.0.55) farCarCatchUp is gone: a companion's car is never moved to you any more (you asked: no teleports).
// They keep driving after you on a set destination; on foot you, they stop within 50 m of you.

// followOnFoot (2.0.49): out of the car and on foot with the player. Ends following in their car, any ride
// (it would keep them at the wheel), waiting in the car and the busy package, then gets them out. If you're
// still getting out yourself, they're told again once you're out (the game's group follow can sit them back in
// a car you're in for a moment).
func followOnFoot(n NPC, why string) {
	stopCarFollow(n.Key)
	leaveOverflow(n.Key) // (2.1.85)
	if r := activeRide(n.Key); r != nil {
		rideMu.Lock()
		r.State = "failed"
		r.Note = "you told them to get out"
		rideMu.Unlock()
	}
	onPackageRemoved(n.ID, WaitPackage)
	unregisterPackage(n.ID, WaitPackage)
	unregisterPackage(n.ID, BusyPackage)
	sendCmd("ACT", "unbusy", n.ID, noID, "")
	sendCmd("ACT", "leave_vehicle", n.ID, noID, "")
	docWrite("companion", fmt.Sprintf("%s: out of the car, following you on foot (%s)", n.Name, why))
	go func(key string) {
		for i := 0; i < 20; i++ { // 20 s
			time.Sleep(time.Second)
			s := currentWorld()
			f := npcSnapshot(key)
			if s == nil || f.ID == "" || (!f.Following && !f.Guard) || carFollowing(key) {
				return
			}
			p, ok := s.ped(f.ID)
			if !ok || p.Dead {
				return
			}
			if !p.Veh {
				if i >= 4 {
					return
				}
				continue
			}
			if !s.Player.Veh && i%3 == 2 { // you're out and they're still in: again
				sendCmd("ACT", "leave_vehicle", f.ID, noID, "")
			}
		}
	}(n.Key)
}

// getOutRe (2.0.49): the player telling whoever's in the car with them to get out.
var getOutRe = regexp.MustCompile(`(?i)\b(get|hop|step|jump|climb) out\b|\bwe(?:'| a)?re here\b|\bout of the (car|truck|ride|whip)\b|\blet'?s walk\b|\bon foot\b|\bwalk with me\b`)
var getOutNotRe = regexp.MustCompile(`(?i)\b(don'?t|do not|stay in|no need to)\b[^.!?]{0,12}\b(get|hop|step|jump|climb|out)\b|\bget out of (here|my)\b`)

// getOutCommand (2.0.49): "get out, we're here" makes the companions in a car around you (the one you're in, or
// theirs close by) get out and follow on foot - right away, not only if the AI picks FollowOnFoot. The line still
// goes to them as usual for their answer.
func getOutCommand(target, text string) {
	if !getOutRe.MatchString(text) || getOutNotRe.MatchString(text) {
		return
	}
	if c := C(); c.Actions != nil {
		if a, ok := c.Actions["FollowOnFoot"]; ok && !a.Enabled {
			return
		}
	}
	s := currentWorld()
	if s == nil {
		return
	}
	for _, n := range allNPCs() {
		if !n.Following && !n.Guard {
			continue
		}
		p, ok := s.ped(n.ID)
		if !ok || !p.Veh || p.Dead || p.Combat {
			continue
		}
		if target != "" && target != noID && target != groupTarget && target != n.ID && !p.Inpv {
			continue // you spoke to someone else: only who's in the car with you
		}
		if !p.Inpv && s.distToPlayer(p) > 60 {
			continue
		}
		noteExitOrder(n.ID) // (2.2.31) not put back in the car on their own
		followOnFoot(n, "you told them to get out")
	}
}

// carFollowTimes (2.0.50): seconds between new destinations for a companion following in their car - within
// 100 m, within 300 m, further off (Settings → Companions).
func carFollowTimes() string {
	c := C()
	clamp := func(v, d int) int {
		if v < 1 || v > 120 {
			return d
		}
		return v
	}
	return fmt.Sprintf("%d,%d,%d", clamp(c.CarFollowNearS, 5), clamp(c.CarFollowMidS, 10), clamp(c.CarFollowFarS, 20))
}

// askWhichCar (2.1.50): the player asked for a car without saying which: the companion names the nearest few
// and asks which one.
func askWhichCar(n NPC) {
	time.Sleep(1200 * time.Millisecond)
	carsMu.Lock()
	refs := append([]carRef(nil), carsShown[n.Key]...)
	carsMu.Unlock()
	var opts []string
	for _, r := range refs {
		if r.V.Mine || len(opts) >= 3 {
			continue
		}
		opts = append(opts, r.Label)
	}
	if len(opts) == 0 {
		return
	}
	trig := "(" + playerName() + " wants you to take a car for them, but you can't tell which one. Ask which, naming these (short, by model and where they are): " + strings.Join(opts, "; ") + ".)"
	id := n.ID
	requestSpeak(P1Directed, "which-car", trig, 0, func(t *SpeechTurn) { npcRespondT(id, "player", trig, 1, t) })
}

// carFollowingOther (2.2.31): a newer follow-in-car session for key has started (the old one leaves its car alone).
func carFollowingOther(key string, gen int64) bool {
	carFollowMu.Lock()
	defer carFollowMu.Unlock()
	st := carFollow[key]
	return st != nil && st.gen != gen
}

// carFollowTaskKind: the supervisor's driving task: 0 drive-to-coordinate (default), 1 the game's vehicle-follow
// task, 2 its escort task.
func carFollowTaskKind() int {
	switch C().CarFollowTask {
	case "follow":
		return 1
	case "escort":
		return 2
	}
	return 0
}

// pedCarSpeed: how fast the car someone sits in goes (from the snapshot's vehicles: the closest one to them).
func pedCarSpeed(s *Snapshot, id string) float64 {
	p, ok := s.ped(id)
	if !ok {
		return 0
	}
	best, bd := 0.0, 6.0
	for _, v := range s.Vehs {
		if d := math.Hypot(v.X-p.X, v.Y-p.Y); d < bd {
			best, bd = v.Speed, d
		}
	}
	return best
}

var exitOrders sync.Map // (2.2.31) ped -> when you told them to get out

func noteExitOrder(id string) { exitOrders.Store(id, time.Now()) }

// carExitOrdered: you told them to get out in the last 2 minutes (not put back in the car).
func carExitOrdered(id string) bool {
	v, ok := exitOrders.Load(id)
	return ok && time.Since(v.(time.Time)) < 2*time.Minute
}

type carFolState struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Gen      int64     `json:"gen"`
	Mode     string    `json:"mode"`
	D        float64   `json:"d"`
	DZ       float64   `json:"dz"`
	My       float64   `json:"my"`
	You      float64   `json:"you"`
	Closing  float64   `json:"closing"`
	BrakeM   float64   `json:"brake_m"`
	Cruise   float64   `json:"cruise"`
	Max      float64   `json:"max"`
	Reissues int       `json:"reissues"`
	Task     int       `json:"task"`
	Style    int64     `json:"style"`
	Parked   bool      `json:"parked"`
	At       time.Time `json:"at"`
}

var carFolLast sync.Map // driver -> carFolState

// onCarFol: the supervisor's state line from ViceNet.asi.
func onCarFol(line []byte) {
	var st carFolState
	if json.Unmarshal(line, &st) != nil || st.ID == "" {
		return
	}
	st.Name, st.At = npcName(st.ID), time.Now()
	carFolLast.Store(st.ID, st)
}

func webCarFollow(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/carfollow", func(w http.ResponseWriter, r *http.Request) {
		var out []carFolState
		carFolLast.Range(func(_, v any) bool {
			if s := v.(carFolState); time.Since(s.At) < 30*time.Second {
				out = append(out, s)
			}
			return true
		})
		carFollowMu.Lock()
		var sessions []map[string]any
		for k, st := range carFollow {
			sessions = append(sessions, map[string]any{"npc": k, "name": socialKeyName(k), "gen": st.gen, "slot": st.slot, "since": st.since})
		}
		carFollowMu.Unlock()
		writeJSON(w, map[string]any{"supervised": out, "sessions": sessions, "supervisor_on": C().CarFollowSupervisor, "task": C().CarFollowTask})
	})
}
