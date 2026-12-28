package main

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"time"
)

// (2.1.31) People coming after the player (off-duty cops, a hitman, a crew) mostly arrive by car: a car is spawned
// on a road out of sight behind the player with them inside, drives up, and they get out and go for it. The
// IntelEngine setting "Hostile arrivals by car (%)" decides how often (the rest come on foot as before).

// hostileByCar: this arrival comes by car (the setting's share).
func hostileByCar() bool {
	pct := 80.0
	if p := intelPlugin(); p != nil {
		if v := p.num("hostile_car_pct"); v >= 0 && v <= 100 {
			pct = v
		}
	}
	return rand.Float64()*100 < pct
}

// hostileBy: "car" or "foot" for a hostile visit.
func hostileBy() string {
	if hostileByCar() {
		return "car"
	}
	return "foot"
}

// crewCarModel: a plain four-door car for a crew (cops off duty come in an unmarked one).
func crewCarModel(leader NPC) string {
	if c := leader.Car; c != nil && !c.Police {
		if mk := carMK(c); mk != "" && carSeatsFour(mk) {
			return mk
		}
	}
	// (2.1.95) a different car each time: it was always the first one there (the Stanier G2), so every off-duty
	// cop crew came in the same grey sedan. Now any of the three unmarked-capable police models or a plain
	// four-door from the everyday cars.
	var opts []string
	seen := map[string]bool{}
	add := func(m string) {
		mk := modelKeyOf(m)
		if mk != "" && !seen[mk] && (len(rtVehicles) == 0 || rtHas(mk)) && carSeatsFour(mk) {
			seen[mk] = true
			opts = append(opts, mk)
		}
	}
	for _, m := range []string{"stanierg2", "buffalo6", "lowline"} {
		add(m)
	}
	for _, c := range carTiers["mid"] {
		add(c.model)
	}
	if len(opts) == 0 {
		return ""
	}
	return opts[rand.Intn(len(opts))]
}

func carSeatsFour(mk string) bool {
	v, ok := rtVehicles[normKey(mk)]
	if !ok {
		return true
	}
	c := strings.ToLower(v.Class)
	for _, no := range []string{"motorcycle", "bike", "boat", "heli", "plane", "craft", "scooter", "quad", "cycle", "trailer", "industrial"} {
		if strings.Contains(c, no) {
			return false
		}
	}
	return true
}

// spawnCrewCars (2.1.65): n people carpooling, at most 4 to a car, in as many cars as it takes (up to 3); the
// cars are carMK (a crew car when that's empty). Returns the first one spawned.
func spawnCrewCars(s *Snapshot, carMK string, models []string, n int, target string, onSpawn func(id string)) (string, error) {
	first := ""
	var lastErr error
	for cars := 0; n > 0 && cars < 3; cars++ {
		k := n
		if k > 4 {
			k = 4
		}
		mk := carMK
		if mk == "" {
			mk = bizCarModel("rival_crew")
		}
		id, err := spawnCrewCar(s, mk, models, k, target, onSpawn)
		if err != nil {
			lastErr = err
			break
		}
		if first == "" {
			first = id
		}
		n -= k
	}
	if first == "" {
		return "", lastErr
	}
	return first, nil
}

// spawnCrewCar: a car on a road ~120-160 m behind the player, out of sight, with these people in it (the first
// one drives). It drives up to target ("player" or a ped id); within 18 m (or stuck) they all get out and attack.
// Returns the driver's id.
func spawnCrewCar(s *Snapshot, carMK string, models []string, n int, target string, onSpawn func(id string)) (string, error) {
	if carMK == "" || len(models) == 0 || n <= 0 {
		return "", errors.New("no car or no people")
	}
	if s.Player.Interior != 0 {
		return "", errors.New("you're indoors")
	}
	var x, y, z, h float64
	ok := false
	for _, d := range []float64{140, 120, 170, 100} {
		bx, by, bz := spawnBehindTurn(s, d, float64(rand.Intn(50)-25))
		if rx, ry, rz, rh, good := roadNode(bx, by, bz); good && !aheadOfDriver(s, rx, ry) { // (2.1.50)
			x, y, z, h, ok = rx, ry, rz, rh, true
			break
		}
	}
	if !ok {
		return "", errors.New("no road out of sight behind you")
	}
	// facing the player, roughly (the drive task turns them anyway)
	if dh := math.Atan2(-(s.Player.X-x), s.Player.Y-y) * 180 / math.Pi; !math.IsNaN(dh) {
		h = dh
	}
	veh, err := spawnVehAt(carMK, x, y, z+0.3, h)
	if err != nil {
		return "", err
	}
	if n > 4 {
		n = 4
	}
	var ids []string
	for i := 0; i < n; i++ {
		id, err := spawnPedAt(models[rand.Intn(len(models))], x+2.5+float64(i), y+2, z+0.5, h)
		if err != nil {
			continue
		}
		ids = append(ids, id)
		keepAlive(id)
		getNPC(id)
		if onSpawn != nil {
			onSpawn(id)
		}
	}
	if len(ids) == 0 {
		return "", errors.New("nobody spawned")
	}
	for i, id := range ids {
		if waitSeen(id, 3*time.Second) {
			sendCmd("INTOVEH", id, veh, fmt.Sprint(i-1)) // -1 driver, 0 front passenger, 1-2 rear
		}
	}
	go crewDriveUp(ids, target)
	return ids[0], nil
}

// crewDriveUp: drives the car to the target and puts everyone out and on them once there (or stuck, or after 4
// minutes). Anyone who never got in goes on foot.
func crewDriveUp(ids []string, target string) {
	tgt := target
	if tgt == "player" {
		tgt = noID
	}
	attack := func(why string) {
		// (2.1.95) out of the car first, for real: told to fight while still inside, they fought from the car,
		// circling and ramming things and never getting out (5 off-duty cops, 23:50). The car stops, they get
		// out (told again while anyone's still in), and only someone on their feet is sent at you; after 8 s
		// whoever's still inside is sent anyway.
		sendCmd("ACT", "park", ids[0], noID, "")
		time.Sleep(800 * time.Millisecond)
		for _, id := range ids {
			sendCmd("ACT", "leave_vehicle", id, noID, "")
		}
		sent := map[string]bool{}
		for t0 := time.Now(); time.Since(t0) < 8*time.Second && len(sent) < len(ids); time.Sleep(500 * time.Millisecond) {
			s := currentWorld()
			if s == nil {
				continue
			}
			again := time.Since(t0) > 2500*time.Millisecond && int(time.Since(t0)/time.Second)%2 == 0
			for _, id := range ids {
				if sent[id] {
					continue
				}
				p, ok := s.ped(id)
				if ok && p.Dead {
					sent[id] = true
					continue
				}
				if ok && !p.Veh {
					sendCmd("ACT", crewAttackAct(id), id, tgt, "")
					sent[id] = true
				} else if again {
					sendCmd("ACT", "leave_vehicle", id, noID, "")
				}
			}
		}
		for _, id := range ids {
			if !sent[id] {
				sendCmd("ACT", crewAttackAct(id), id, tgt, "")
			}
		}
		// (2.1.96) and they really go for you: anyone out of the car who isn't fighting a few seconds later is
		// told again (4 cops got out, stood there with their guns drawn and never came at you)
		go func() {
			for try := 0; try < 4; try++ {
				time.Sleep(3 * time.Second)
				s := currentWorld()
				if s == nil {
					continue
				}
				idle := 0
				for _, id := range ids {
					if p, ok := s.ped(id); ok && !p.Dead && !p.Down && !p.Combat {
						idle++
						sendCmd("ACT", crewAttackAct(id), id, tgt, "")
					}
				}
				if idle == 0 {
					return
				}
				docWrite("intel", fmt.Sprintf("crew: %d of them weren't fighting yet: told again", idle))
			}
		}()
		docWrite("intel", fmt.Sprintf("crew of %d out of their car: %s", len(ids), why))
		// (2.1.74) one of them says what this is as they go for you: you were being dragged out of your car by
		// people who never said a word
		who := ""
		if s := currentWorld(); s != nil {
			for _, id := range ids {
				if p, ok := s.ped(id); ok && !p.Dead {
					who = id
					break
				}
			}
		}
		if who != "" {
			tn := playerName()
			if target != "player" {
				tn = npcName(target)
			}
			trig := "(You and your crew just pulled up on " + tn + " and you're going for them right now. One short, shouted line at them that makes clear why you're here (what you know they did, or who sent you); if they're in a car, tell them to get out of it.)"
			speakWhenClose(who, target, trig, "crew-pullup")
		}
	}
	time.Sleep(2 * time.Second)
	best, bestAt := math.MaxFloat64, time.Now()
	var lastCmd, missing time.Time
	for t0 := time.Now(); time.Since(t0) < 4*time.Minute; time.Sleep(1500 * time.Millisecond) {
		s := currentWorld()
		if s == nil {
			continue
		}
		drv, ok := s.ped(ids[0])
		if ok && drv.Dead {
			attack("their driver is dead")
			return
		}
		if !ok {
			// (2.1.95) not in range yet (they're set down far off): that isn't "gone". Out of range at 2 s,
			// they were told to fight from 300 m away in their car. They keep driving; 45 s unseen: gone.
			if missing.IsZero() {
				missing = time.Now()
			} else if time.Since(missing) > 45*time.Second {
				attack("their driver is gone")
				return
			}
			if time.Since(lastCmd) > 6*time.Second {
				lastCmd = time.Now()
				sendCmd("ACT", "drive_car", ids[0], noID, fmt.Sprintf("%.1f,%.1f,%.1f,10,fast", s.Player.X, s.Player.Y, s.Player.Z))
			}
			continue
		}
		missing = time.Time{}
		tx, ty, tz := s.Player.X, s.Player.Y, s.Player.Z
		if target != "player" {
			p, ok := s.ped(target)
			if !ok {
				attack("lost their target")
				return
			}
			tx, ty, tz = p.X, p.Y, p.Z
		}
		if !drv.Veh {
			// never got in (or got out): on foot from here
			for _, id := range ids {
				sendCmd("ACT", crewAttackAct(id), id, tgt, "")
			}
			return
		}
		d := math.Hypot(drv.X-tx, drv.Y-ty)
		if d < 18 {
			attack("they pulled up")
			return
		}
		if d < best-5 {
			best, bestAt = d, time.Now()
		}
		if time.Since(bestAt) > 40*time.Second {
			attack("stuck on the way, out on foot")
			return
		}
		if time.Since(lastCmd) > 6*time.Second {
			lastCmd = time.Now()
			sendCmd("ACT", "drive_car", ids[0], noID, fmt.Sprintf("%.1f,%.1f,%.1f,10,fast", tx, ty, tz))
		}
	}
	attack("took too long: out on foot")
}

// crewAttackAct (2.2.6): a crew that came with fists fights with fists; everyone else attacks with what they have.
func crewAttackAct(id string) string {
	if st, _ := hostileStyle.Load(id); st == "fists" {
		return "brawl"
	}
	return "attack"
}
