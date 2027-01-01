package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func getawayRide(t *testing.T, state string) (*Ride, *Snapshot, Ped, NPC, func() string) {
	t.Helper()
	d := Ped{ID: "yw-yunior", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, Follower: true, Guard: true, X: 1, Y: 1}
	s := wheelWorld(t, d, true)
	wheelNPC(d.ID, true)
	withNPC(d.ID, func(x *NPC) { x.Guard = true }) // as the game has them: the suite's package loop keeps the two in step
	n := npcSnapshot(d.ID)
	r := &Ride{Key: n.Key, Driver: d.ID, Name: n.Name, Passenger: "player", PassName: "V", State: state, Own: true, asked: true, Started: time.Now()}
	rideMu.Lock()
	rides[n.Key] = r
	clear(wheelHold)
	rideMu.Unlock()
	low := llActive
	t.Cleanup(func() { llActive = low; clear(wheelHold) })
	llActive = false
	next := func() string { // the last order: "verb arg"
		c := ""
		for len(cmdCh) > 0 {
			if f := strings.Split(strings.TrimSpace(<-cmdCh), "\t"); len(f) >= 4 && f[0] == "ACT" {
				if f[2] != d.ID { // the whole suite: somebody else's, from an earlier test
					t.Log("not the driver's:", f)
					continue
				}
				if f[1] == "keep" { // the suite's own loop, every so often
					continue
				}
				c = strings.TrimSpace(f[1] + " " + strings.Join(f[4:], " "))
			}
		}
		return c
	}
	next()
	return r, s, d, n, next
}

func copBy(s *Snapshot, sees bool) {
	s.Peds = append(s.Peds[:1:1], Ped{ID: "cop", Human: true, HP: 200, Grp: int64(groupCOP), X: 30, Y: 1, Csee: &sees})
}

// As usual with a star nobody saw, away the second they see you, fast too once they've lost you and for a minute after it, then as usual.
func TestGetawayModes(t *testing.T) {
	r, s, d, n, next := getawayRide(t, "cruising")
	step := func(what, want string) {
		t.Helper()
		r.stuckAt = time.Time{}
		if !rideGetaway(r, n, s, d, true, true) {
			rideLoose(r, s, d, true)
		}
		if got := next(); got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	s.Player.Speed = 12
	step("nothing going on", "cruise 15")
	s.Player.Wanted = 1
	copBy(s, false)
	step("a star, not seen yet", "")
	copBy(s, true)
	step("seen", "cruise 22,rush")
	step("still seen", "")
	if a := paceArg(r); a != ",rush,22" {
		t.Errorf("to a place: %q", a)
	}
	copBy(s, false)
	step("out of sight for a moment", "")
	llActive = true
	step("they've lost you", "") // the same fast drive
	if a := paceArg(r); a != ",rush,22" {
		t.Errorf("to a place, lying low: %q", a)
	}
	copBy(s, true)
	step("seen again", "")
	ridePace(n, -1)
	if got := next(); got != "drive_pace 20" {
		t.Errorf("not so fast: %q", got)
	}
	copBy(s, false)
	step("slower, and they've lost you", "cruise 9")
	ridePace(n, 1)
	next()
	step("not slower any more", "cruise 22,rush")
	s.Player.Wanted = 0
	r.chasedAt = time.Now()
	step("over: fast for a minute", "")
	if r.police != polAway {
		t.Errorf("mode %d", r.police)
	}
	r.chasedAt = time.Now().Add(-awayFor)
	step("a minute later", "cruise 15")
	ridePace(n, -1)
	next()
	s.Player.Wanted = 1
	copBy(s, true)
	step("a new chase, still at the slower pace", "cruise 20,rush")
	s.Player.Wanted = 0
	step("over, slower asked for", "cruise 9") // the pace asked for stays
	updateConfig(func(c *Config) { c.CompGetaway = false })
	defer updateConfig(func(c *Config) { c.CompGetaway = true })
	s.Player.Wanted = 3
	step("switched off", "")
}

// Stopped at the wheel they drive off, unless you had them stop with the police already after you. Paused, or you out of the car: nothing.
func TestGetawayFromStanding(t *testing.T) {
	r, s, d, n, _ := getawayRide(t, "stay")
	s.Player.Wanted = 2
	copBy(s, true)
	if rideGetaway(r, n, s, d, true, false); r.State != "stay" {
		t.Error("paused")
	}
	if rideGetaway(r, n, s, d, false, true); r.State != "stay" {
		t.Error("you're not in the car")
	}
	wheelHold[r.Key] = true
	if rideGetaway(r, n, s, d, true, true); r.State != "stay" {
		t.Error("told to stop: your word first")
	}
	s.Player.Wanted = 0
	watchGetaway(s)
	s.Player.Wanted = 2
	if rideGetaway(r, n, s, d, true, true); r.State != "cruising" {
		t.Errorf("a new chase: %s", r.State)
	}
	r.State, r.DestName = "driving", "Ocean View"
	if !notHere(r) || r.State != "cruising" {
		t.Error("no stopping at the place with the police there")
	}
	r.State, r.police = "driving", polLow
	if notHere(r) {
		t.Error("lying low they may arrive")
	}
	r.police, r.chasedAt = polAway, time.Now().Add(-time.Second)
	if !notHere(r) || r.State != "cruising" {
		t.Error("a second after the fight: not here")
	}
	r.State, r.chasedAt = "driving", time.Now().Add(-20*time.Second)
	if notHere(r) {
		t.Error("20 s after it they may arrive")
	}
}

// Back and forth within 8 m for 25 s.
func TestWedged(t *testing.T) {
	at := time.Now()
	r := &Ride{}
	var got []string
	for i := 0; i < 60; i++ {
		x := float64(i % 2 * 8)
		if w := wedged(r, x, 0, at.Add(time.Duration(i)*time.Second)); w != 0 {
			got = append(got, fmt.Sprintf("%d@%d", w, i))
		}
	}
	if len(got) < 5 || got[0] != "1@3" || got[1] != "2@10" || got[2] != "3@18" || strings.Count(strings.Join(got, " "), "3@") != 1 {
		t.Errorf("%v", got)
	}
	r = &Ride{}
	for i := 0; i < 60; i++ {
		if w := wedged(r, float64(i*6), 0, at.Add(time.Duration(i)*time.Second)); w != 0 {
			t.Fatalf("driving: %d at %d s", w, i)
		}
	}
	for _, h := range []float64{0, 90, 200, 340} {
		x, y := sidePoint(5, 5, h, 1)
		if l := directionFrom(5, 5, h, x, y); !strings.Contains(l, "left") && !strings.Contains(l, "behind") {
			t.Errorf("heading %v: %s", h, l)
		}
		lx, ly := sidePoint(5, 5, h, 1)
		rx, ry := sidePoint(5, 5, h, 2)
		t.Log(h, directionFrom(5, 5, h, lx, ly), "/", directionFrom(5, 5, h, rx, ry))
	}
}

func TestWedgedOrders(t *testing.T) {
	r, s, d, n, next := getawayRide(t, "cruising")
	s.Player.Wanted = 3
	copBy(s, true)
	rideGetaway(r, n, s, d, true, true)
	r.stuckAt = time.Now().Add(-4 * time.Second)
	if !rideGetaway(r, n, s, d, true, true) || next() != "back_out 5,3500" {
		t.Fatal("back up first")
	}
	if !rideGetaway(r, n, s, d, true, true) || next() != "" {
		t.Error("nothing meanwhile")
	}
	// far enough back before the time is up, or it won't go: on at once
	now := time.Now()
	if backedOut(r, d.X, d.Y-3, 2, now) || !backedOut(r, d.X, d.Y-5, 2, now) {
		t.Error("5 m")
	}
	if backedOut(r, d.X, d.Y, 0, now.Add(time.Second)) || !backedOut(r, d.X, d.Y, 0, now.Add(2600*time.Millisecond)) {
		t.Error("wedged at both ends")
	}
	r.backUntil = time.Now()
	if rideGetaway(r, n, s, d, true, true); !strings.HasPrefix(next(), "drive_car ") {
		t.Error("then off to the side")
	}
	r.backUntil = time.Now()
	if rideGetaway(r, n, s, d, true, true) {
		t.Error("then on")
	}
	rideLoose(r, s, d, true)
	if got := next(); got != "cruise 22,rush" {
		t.Errorf("on: %q", got)
	}
}

func TestRoadSpeed(t *testing.T) {
	at := time.Now()
	r := &Ride{}
	run := func(v float64, secs int) {
		for i := 0; i < secs; i++ {
			at = at.Add(time.Second)
			roadSpeed(r, v, at)
		}
	}
	for i := 0; i < 60; i++ {
		run(float64(rideSpeed(r)), 1)
	}
	if rideSpeed(r) != 30 {
		t.Errorf("a clear road: %d", rideSpeed(r))
	}
	run(22, 10)
	if rideSpeed(r) != 30 {
		t.Errorf("a little slower: %d", rideSpeed(r))
	}
	run(8, 1)
	if rideSpeed(r) != 15 {
		t.Errorf("a bend, a light: %d", rideSpeed(r))
	}
	run(11, 60)
	if rideSpeed(r) != 15 {
		t.Errorf("town traffic: %d", rideSpeed(r))
	}
	// a getaway: slower to begin with, fast within seconds where the road is clear, and slower again at a corner
	r = &Ride{police: polSeen}
	secs := 0
	for ; secs < 30 && rideSpeed(r) < 40; secs++ {
		run(float64(rideSpeed(r)), 1)
	}
	if secs < 6 || secs > 12 {
		t.Errorf("fast after %d s", secs)
	}
	if run(15, 1); rideSpeed(r) != 22 {
		t.Errorf("a corner: %d", rideSpeed(r))
	}
	for _, c := range [][3]int{{polLow, 0, 40}, {polAway, 0, 40}, {polAway, -1, 9}, {polNone, -1, 9}, {polSeen, 0, 40}} {
		r = &Ride{police: c[0], pace: c[1]}
		for i := 0; i < 90; i++ {
			run(float64(rideSpeed(r)), 1)
		}
		if rideSpeed(r) != c[2] {
			t.Errorf("%v: %d", c, rideSpeed(r))
		}
	}
}

// The driver must not blame the passenger for the driving.
func TestDriverKnows(t *testing.T) {
	_, s, d, n, _ := getawayRide(t, "cruising")
	withNPC(d.ID, func(x *NPC) { x.Following, x.Guard = false, false }) // whoever it is, as the game's own partner
	now := selfNow(d)
	if !strings.Contains(now, "YOU are the one driving") || strings.Contains(now, "police") {
		t.Errorf("at the wheel: %s", now)
	}
	s.Player.Wanted = 3
	copBy(s, true)
	if now = selfNow(d); !strings.Contains(now, "CHASING this car right now (3 stars)") {
		t.Errorf("a chase: %s", now)
	}
	copBy(s, false)
	llActive = true
	if now = selfNow(d); !strings.Contains(now, "lost sight of the car") {
		t.Errorf("lying low: %s", now)
	}
	ev := "A man's car was hit by " + playersCar(s)
	if got := forDriver(d.ID, ev); got != "A man's car was hit by the car YOU are driving" {
		t.Errorf("the news, to the driver: %q", got)
	}
	if got := forDriver("somebody", ev); got != "A man's car was hit by the car "+n.Name+" is driving" {
		t.Errorf("the news, to others: %q", got)
	}
	for _, a := range eligibleFor(d.ID) {
		switch a.Name {
		case "TakeDriverSeat", "SwitchSeat", "GiveRide", "DriveUsThere", "HotCofVIe_StartScene", "HotCofVIe_StartCarScene":
			t.Errorf("offered at the wheel: %s", a.Name)
		}
	}
	s.Player.Drv, s.Peds[0].Drv = true, false
	if now = selfNow(s.Peds[0]); strings.Contains(now, "YOU are the one driving") || playersCar(s) != playerName()+"'s car" {
		t.Errorf("the player drives: %s", now)
	}
}

func TestChaseSees(t *testing.T) {
	_, s, d, _, _ := getawayRide(t, "cruising")
	s.Player.H, s.Player.Z = 0, 5 // north
	s.Player.Wanted = 3
	car := func(x, y, sp float64) PolVeh { return PolVeh{X: x, Y: y, Z: 5, Sp: sp} }
	for _, c := range []struct {
		what string
		pol  []PolVeh
		want string
	}{
		{"nothing", nil, ""},
		{"two across the road ahead", []PolVeh{car(-2, 120, 0), car(6, 121, 0)}, "ROADBLOCK is ahead, about 120 m"},
		{"one standing ahead", []PolVeh{car(0, 120, 0)}, ""},
		{"two standing apart", []PolVeh{car(0, 60, 0), car(0, 160, 0)}, ""},
		{"two standing behind", []PolVeh{car(0, -60, 0), car(4, -60, 0)}, ""},
		{"two after you", []PolVeh{car(0, -30, 25), car(4, -40, 25)}, "2 police cars right behind you"},
		{"over you", []PolVeh{{X: 40, Y: 10, Z: 60, Sp: 20, Heli: true}}, "HELICOPTER"},
		{"parked on a pad", []PolVeh{{X: 40, Y: 10, Z: 5, Heli: true}}, ""},
	} {
		s.Pol = c.pol
		got := chaseSees(s).text()
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", c.what, got)
		}
		if c.want != "" && !strings.Contains(selfNow(d), c.want) {
			t.Errorf("%s: the driver isn't told", c.what)
		}
	}
	s.Player.Wanted = 0
	if chaseSees(s) != (chaseFacts{}) {
		t.Error("no chase")
	}
}

// "Stop the car", he pulls over, five seconds later somebody attacks: he drove off into the cars around, and on for good.
func TestToldToStop(t *testing.T) {
	r, s, d, n, next := getawayRide(t, "cruising")
	notePlayerOrder("ok")
	wheelSaid("Stop the car", groupTarget)
	if got := next(); r.State != "stay" || got != "park stay" {
		t.Fatalf("%s, %q", r.State, got)
	}
	r.stayAt = time.Time{}
	if wheelLate(n, "PullOver") == "" || !r.stayAt.IsZero() || next() != "" {
		t.Error("the answer's own action: done already")
	}
	foe := Ped{ID: "ts-foe", Human: true, HP: 200, X: 40, Combat: true, Armed: true, Tgt: "player"}
	s.Peds = append(s.Peds[:1:1], foe)
	if rideGetaway(r, n, s, d, true, true); r.State != "stay" {
		t.Error("just told to stop")
	}
	wheelSaid("run fucker", groupTarget)
	if r.State != "cruising" {
		t.Error("run!")
	}
	next()
	// told to stop a while ago: they get away, and stop again after it
	rideMode(n, "stay")
	clear(wheelHold)
	r.toldStop = time.Now().Add(-holdFor)
	if rideGetaway(r, n, s, d, true, true); r.State != "cruising" || !r.backToStop {
		t.Error("shot at, standing for long")
	}
	s.Peds = s.Peds[:1:1]
	r.foesAt, r.chasedAt = time.Time{}, time.Now().Add(-awayFor)
	next()
	if rideGetaway(r, n, s, d, true, true); r.State != "stay" || next() != "park stay" {
		t.Error("over: stopped again")
	}
	// not for them, or not plain
	rideMode(n, "cruising")
	next()
	wheelSaid("Stop the car", "somebody else")
	wheelSaid("don't stop the car", groupTarget)
	wheelSaid("run it by me again, will you, I didn't get it", groupTarget)
	if r.State != "cruising" || next() != "" {
		t.Error("nothing asked of them")
	}
}

// 108 km/h on a clear stretch must not be asked for into the bend.
func TestBendNow(t *testing.T) {
	at, h := time.Now(), 350.0
	r := &Ride{}
	drive := func(v, turn float64, secs int) (changed bool) {
		for i := 0; i < secs; i++ {
			at, h = at.Add(time.Second), math.Mod(h+turn+360, 360)
			b := bendNow(r, h, v, at)
			changed = changed || b
			if !b {
				roadSpeed(r, v, at)
			}
		}
		return
	}
	// a town street: 20 within seconds, no more than that before a long clear stretch
	if drive(15, 0, 8); rideSpeed(r) != 20 {
		t.Errorf("clear: %d", rideSpeed(r))
	}
	if drive(20, 0, 10); rideSpeed(r) != 20 {
		t.Errorf("a town street: %d", rideSpeed(r))
	}
	for i := 0; i < 40; i++ {
		drive(float64(rideSpeed(r)), 0, 1)
	}
	if rideSpeed(r) != 30 {
		t.Errorf("a long clear road: %d", rideSpeed(r))
	}
	// the highway's own sweep (300 m and wider) isn't a bend; a street corner is, at the first look, the heading past north too
	if drive(30, 4, 5) || rideSpeed(r) != 30 {
		t.Errorf("a wide sweep: %d", rideSpeed(r))
	}
	h, r.turnH = 355, 355
	drive(30, 0, 1)
	if !drive(28, 15, 1) || rideSpeed(r) != 15 {
		t.Errorf("a corner: %d", rideSpeed(r))
	}
	// a getaway: only the sharp ones; a gap (paused): nothing to compare with
	r = &Ride{police: polSeen, speed: 40}
	if drive(30, 9, 3) {
		t.Error("a getaway, a sweep")
	}
	if !drive(30, 20, 1) || rideSpeed(r) != 22 {
		t.Errorf("a getaway, a corner: %d", rideSpeed(r))
	}
	r = &Ride{speed: 30}
	drive(30, 0, 1)
	at = at.Add(time.Minute)
	if drive(30, 90, 1) {
		t.Error("after a gap")
	}
}

// against a tree with the police around: 3 s to notice, 2.5 s to the side and into it again, and after the third try 15 s of nothing.
func TestWedgedQuicker(t *testing.T) {
	at := time.Now()
	tries := func(police int, standing bool) (got []int) {
		r := &Ride{police: police}
		if standing {
			r.stillAt = at
		}
		for i := 0; i < 60; i++ {
			if w := wedged(r, 0, 0, at.Add(time.Duration(i)*time.Second)); w != 0 {
				got = append(got, i)
				if standing {
					r.stillAt = at.Add(time.Duration(i)*time.Second + backMost(w))
				}
			}
		}
		return
	}
	if g := tries(polSeen, true); g[0] != 2 || len(g) < 5 || g[3]-g[2] > 5 {
		t.Errorf("standing, chased: %v", g)
	}
	if g := tries(polSeen, false); g[0] != 3 || g[3]-g[2] > 5 {
		t.Errorf("back and forth, chased: %v", g)
	}
	if g := tries(polLow, true); g[0] != 4 {
		t.Errorf("standing, nobody behind: %v", g)
	}
	if g := tries(polLow, false); g[0] != 8 || g[3]-g[2] < 15 {
		t.Errorf("nobody behind: %v", g)
	}
	// to the side until well away from it, or it gets them nowhere
	r := &Ride{backUntil: at.Add(sideMost)}
	if sideDone(r, 8, 0, 6, at.Add(time.Second)) || !sideDone(r, 16, 0, 6, at.Add(time.Second)) {
		t.Error("how far")
	}
	if sideDone(r, 5, 0, 0, at.Add(time.Second)) || !sideDone(r, 5, 0, 0, at.Add(2100*time.Millisecond)) {
		t.Error("not getting anywhere")
	}
	if r.sideWay = 1; sideDone(r, 16, 0, 6, at) {
		t.Error("still backing up")
	}
}

// "Floor it" in town, one crash after another. 65 km/h there, as fast as ever on a clear road; and a sharp bend slows a getaway too.
func TestFloorTown(t *testing.T) {
	for pace, want := range map[int][2]int{0: {18, 40}, 1: {22, 40}, -1: {9, 9}} {
		if b, top := rideSpeeds(polFloor, pace); b != want[0] || top != want[1] {
			t.Errorf("pace %d: %d to %d", pace, b, top)
		}
	}
	if b, top := rideSpeeds(polSeen, 0); b != 22 || top != 40 {
		t.Errorf("the police: %d to %d", b, top)
	}
	at := time.Now()
	bend := func(turn float64) (bool, int) {
		r := &Ride{police: polSeen, speed: 40, turnH: 90, turnAt: at}
		return bendNow(r, 90+turn, 20, at.Add(time.Second)), r.speed
	}
	if ok, v := bend(12); ok || v != 40 { // 4.2 m/s2
		t.Errorf("a wide one: %v %d", ok, v)
	}
	if ok, v := bend(25); !ok || v != 22 { // 8.7
		t.Errorf("a corner: %v %d", ok, v)
	}
}

// it changed lanes at 122 km/h, nobody ahead, and braked to 65.
func TestLaneChangeIsNoBend(t *testing.T) {
	run := func(v float64, turns ...float64) (least int) {
		at, h := time.Now(), 355.0
		r := &Ride{police: polFloor, speed: 40, turnH: h, turnAt: at}
		least = 40
		for _, d := range turns {
			at, h = at.Add(500*time.Millisecond), math.Mod(h+d+360, 360)
			bendNow(r, h, v, at)
			least = min(least, rideSpeed(r))
		}
		return
	}
	for _, dir := range []float64{1, -1} {
		if got := run(34, 0, 7*dir, -7*dir, 0); got != 40 {
			t.Errorf("a lane change: %d", got)
		}
		if got := run(34, 2*dir, 8*dir, -2*dir, -8*dir, 0); got != 40 {
			t.Errorf("a slower one: %d", got)
		}
		if got := run(34, 5.5*dir, 5.5*dir, 5.5*dir); got < 30 || got >= 40 { // some 180 m wide: 6.5 m/s2
			t.Errorf("a fast sweep: %d", got)
		}
		if got := run(34, 9*dir, 9*dir); got < 22 || got > 28 { // 108 m: 10.7
			t.Errorf("a bend: %d", got)
		}
		if got := run(20, 20*dir); got != 18 { // a corner, at the first look
			t.Errorf("a corner: %d", got)
		}
	}
}

func TestRideStep(t *testing.T) {
	if a, b := rideStep(&Ride{}), rideStep(&Ride{police: polFloor}); a != time.Second || b != 500*time.Millisecond {
		t.Error(a, b)
	}
}

// "Floor it", standing behind a queue at the lights: it waits, as long as nobody is after you.
func TestInQueue(t *testing.T) {
	at := time.Now()
	for _, c := range []struct {
		police       int
		queue, light bool
		waits        int // s
	}{{polFloor, true, true, 92}, {polFloor, true, false, 14}, {polFloor, false, true, 0}, {polSeen, true, true, 0}, {polLow, true, true, 0}, {polAway, true, true, 92}} {
		r, s, n := &Ride{police: c.police}, &Snapshot{Queue: c.queue, Light: c.light}, 0
		for i := 0; i < 120 && inQueue(r, s, at.Add(time.Duration(i)*time.Second)); i++ {
			n++
		}
		if n != c.waits {
			t.Errorf("%+v: %d s", c, n)
		}
	}
	if a, b := calmArg(&Ride{police: polFloor}), calmArg(&Ride{police: polSeen}); a != ",calm" || b != "" {
		t.Error(a, b)
	}
}
