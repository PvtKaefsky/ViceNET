package main

import (
	"strings"
	"testing"
	"time"
)

const wheelCar = "yw-cavalcade"

// wheelWorld: Yunior drives the player in the player's car.
func wheelWorld(t *testing.T, drv Ped, mine bool) *Snapshot {
	t.Helper()
	before := currentWorld()
	t.Cleanup(func() {
		setWorld(before)
		rideMu.Lock()
		delete(rides, memKey(drv.ID))
		rideMu.Unlock()
	})
	s := snap(drv)
	s.Player.Veh, s.Player.Drv, s.Player.Vmk = true, false, "abc123"
	s.Player.X, s.Player.Y = 1, 1
	d := noID
	if drv.Drv {
		d = drv.ID
	}
	s.Vehs = []VehInfo{{ID: wheelCar, MK: "ABC123", X: 1, Y: 1, Mine: mine, Driver: d}}
	setWorld(s)
	return s
}

func wheelNPC(id string, following bool) NPC {
	getNPC(id)
	withNPC(id, func(n *NPC) { n.Name, n.Following, n.LastSeen = "Yunior Gallegos", following, time.Now() }) // seen: a save in the background drops who wasn't
	return npcSnapshot(id)
}

// Whose car it is decides whether the driver gets out at the end: never the companion in yours.
func TestRideInTheirCar(t *testing.T) {
	d := Ped{ID: "yw-yunior", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: 1, Y: 1}
	s := wheelWorld(t, d, true)
	n := wheelNPC(d.ID, true)
	if rideInTheirCar(n, s) {
		t.Error("a companion in your car")
	}
	s = wheelWorld(t, d, false)
	if rideInTheirCar(n, s) {
		t.Error("a companion in a car that's nobody's")
	}
	if !rideInTheirCar(wheelNPC("yw-stranger", false), s) {
		t.Error("a driver you hopped in with, their car unknown: as before")
	}
	travelMu.Lock()
	ownCars[n.Key] = wheelCar
	travelMu.Unlock()
	t.Cleanup(func() { travelMu.Lock(); delete(ownCars, n.Key); travelMu.Unlock() })
	if !rideInTheirCar(n, s) {
		t.Error("their own car")
	}
}

func TestWheelTaker(t *testing.T) {
	p := Ped{ID: "yw-yunior", Human: true, HP: 200, X: 3}
	s := wheelWorld(t, p, true)
	if k := wheelTaker([]string{"a", "b"}, s, "b"); k != "b" {
		t.Errorf("the one who drove before: %q", k)
	}
	if k := wheelTaker([]string{"a", "b"}, s, "z"); k != "a" {
		t.Errorf("one of them: %q", k)
	}
	s.Player.Drv = true
	if k := wheelTaker([]string{"a"}, s, ""); k != "" {
		t.Error("you're driving")
	}
	s.Player.Drv = false
	s.Vehs[0].Driver = "yw-other"
	if k := wheelTaker([]string{"a"}, s, ""); k != "" {
		t.Error("somebody drives")
	}
	s.Vehs[0].Driver = ""
	s.Peds[0].Inpv, s.Peds[0].Drv = true, true
	if k := wheelTaker([]string{"a"}, s, ""); k != "" {
		t.Error("somebody is at the wheel already, the car's own report is late")
	}
	s.Vehs = nil
	if k := wheelTaker([]string{"a"}, s, ""); k != "" {
		t.Error("a car that isn't known")
	}
}

func TestCruiseOffered(t *testing.T) {
	has := func(id, want string) bool {
		for _, a := range eligibleFor(id) {
			if a.Name == want {
				return true
			}
		}
		return false
	}
	d := Ped{ID: "yw-yunior", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: 1, Y: 1}
	wheelWorld(t, d, true)
	wheelNPC(d.ID, true)
	if !has(d.ID, "CruiseAround") || !has(d.ID, "PullOver") || !has(d.ID, "DriveFaster") || !has(d.ID, "DriveSlower") {
		t.Error("not offered at your wheel")
	}
	d.Drv = false
	wheelWorld(t, d, true)
	if has(d.ID, "CruiseAround") || has(d.ID, "PullOver") || has(d.ID, "DriveFaster") {
		t.Error("offered to a passenger")
	}
}

// Stopped, then cruising, then a place; and it ends when you get out.
func TestRideLoose(t *testing.T) {
	d := Ped{ID: "yw-yunior", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: 1, Y: 1}
	s := wheelWorld(t, d, true)
	n := wheelNPC(d.ID, true)
	r := &Ride{Key: n.Key, Driver: d.ID, Name: n.Name, Passenger: "player", PassName: "V", State: "cruising", Own: true, Started: time.Now().Add(-time.Hour)}
	rideMu.Lock()
	rides[n.Key] = r
	rideMu.Unlock()
	if rideLoose(r, s, d, true) || r.State != "cruising" || r.lastCmd.IsZero() || time.Since(r.Started) > time.Minute {
		t.Errorf("cruising: %+v", r)
	}
	if l := rideNote(n.Key); len(l) != 1 || !strings.Contains(l[0], "nowhere in particular") {
		t.Errorf("the prompt: %q", l)
	}
	if err := rideTo(n, Place{Name: "Ocean View", X: 500}); err != nil || r.State != "driving" || r.DestName != "Ocean View" {
		t.Errorf("a place: %v %+v", err, r)
	}
	r.State = "stay"
	if rideLoose(r, s, d, true) || r.State != "stay" {
		t.Error("stopped, nothing new: stays")
	}
	r.State = "stay"
	if rideLoose(r, s, d, false) {
		t.Error("over at the first look: getting in shows a moment without you")
	}
	r.offSince = time.Now().Add(-4 * time.Second)
	if !rideLoose(r, s, d, false) || r.State != "arrived" {
		t.Errorf("you got out: %+v", r)
	}
}

// The whole ride, 16:53 again: a place next door. In your car nobody is told to get out or walk; in the driver's own car it stays as it was.
func TestRideArrivesInYourCar(t *testing.T) {
	yours := Ped{ID: "yw-yunior", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: 1, Y: 1}
	theirs := Ped{ID: "yw-owner", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: 1, Y: 1}
	wheelWorld(t, yours, true)
	s := currentWorld()
	s.Peds = append(s.Peds, theirs)
	setWorld(s)
	a, b := wheelNPC(yours.ID, true), wheelNPC(theirs.ID, true)
	travelMu.Lock()
	ownCars[b.Key] = wheelCar
	travelMu.Unlock()
	t.Cleanup(func() { travelMu.Lock(); delete(ownCars, b.Key); travelMu.Unlock() })
	for len(cmdCh) > 0 {
		<-cmdCh
	}
	roadNodeMu.Lock() // no game to ask for the road
	was, wasAt := roadNodeDead, roadNodeDeadAt
	roadNodeDead, roadNodeDeadAt = true, time.Now()
	roadNodeMu.Unlock()
	t.Cleanup(func() { roadNodeMu.Lock(); roadNodeDead, roadNodeDeadAt = was, wasAt; roadNodeMu.Unlock() })
	for _, n := range []NPC{a, b} {
		if err := rideTo(n, Place{Name: "Little Cuba Souvenir Store", X: 4, Y: 4}); err != nil {
			t.Fatal(err)
		}
	}
	sent := map[string][]string{}
	for end := time.After(24 * time.Second); len(sent["walked "+theirs.ID]) == 0; {
		select {
		case c := <-cmdCh:
			f := strings.Split(c, "\t")
			if f[0] == "ACT" {
				sent[f[2]] = append(sent[f[2]], f[1])
				if f[1] == "goto" {
					sent["walked "+f[2]] = f
				}
			} else if len(f) > 1 {
				deliverReply(f[1], []byte(`{"ok":false}`)) // nothing marked on the map, no road known here
			}
			continue
		case <-end:
		}
		break
	}
	time.Sleep(time.Second)
	y, o := strings.Join(sent[yours.ID], " "), strings.Join(sent[theirs.ID], " ")
	if !strings.Contains(o, "park") || !strings.Contains(o, "leave_vehicle goto") {
		t.Errorf("their own car: %s", o)
	}
	if !strings.Contains(y, "park") || !strings.Contains(y, "unbusy") || strings.Contains(y, "leave_vehicle") || strings.Contains(y, "goto") {
		t.Errorf("your car: %s", y)
	}
	if r := activeRide(a.Key); r == nil || r.State != "stay" {
		t.Errorf("not staying: %+v", r)
	}
	rideMu.Lock()
	for _, k := range []string{a.Key, b.Key} {
		if r := rides[k]; r != nil {
			r.State = "failed"
		}
	}
	rideMu.Unlock()
}

// Faster and slower: on the drive going on, kept when the order is given again, gone after a stop, and nothing while standing.
func TestRidePace(t *testing.T) {
	d := Ped{ID: "yw-yunior", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: 1, Y: 1}
	s := wheelWorld(t, d, true)
	n := wheelNPC(d.ID, true)
	r := &Ride{Key: n.Key, Driver: d.ID, Name: n.Name, Passenger: "player", PassName: "V", State: "cruising", Own: true, Started: time.Now()}
	rideMu.Lock()
	rides[n.Key] = r
	rideMu.Unlock()
	last := func() string {
		c := ""
		for len(cmdCh) > 0 {
			if x := <-cmdCh; strings.HasPrefix(x, "ACT") {
				c = strings.TrimSpace(x)
			}
		}
		return c
	}
	want := func(what, verb, arg string) {
		t.Helper()
		if f := strings.Split(last(), "\t"); len(f) < 5 || f[1] != verb || f[4] != arg {
			t.Errorf("%s: %q, want %s %s", what, f, verb, arg)
		}
	}
	last()
	rideLoose(r, s, d, true)
	want("usual", "cruise", "15")
	ridePace(n, 1)
	want("faster", "drive_pace", "25")
	ridePace(n, 1)
	want("no more than that", "drive_pace", "25")
	r.lastCmd = time.Time{}
	rideLoose(r, s, d, true)
	want("given again", "cruise", "25")
	if l := rideNote(n.Key); !strings.Contains(l[0], "going fast") {
		t.Errorf("the prompt: %q", l)
	}
	ridePace(n, -1)
	want("back to the usual", "drive_pace", "15")
	ridePace(n, -1)
	want("slow", "drive_pace", "9")
	if a := paceArg(r); a != ",pace,9" {
		t.Errorf("to a place: %q", a)
	}
	rideMode(n, "stay")
	last()
	if ridePace(n, 1) != "" || last() != "" || r.pace != 0 || paceArg(r) != "" {
		t.Errorf("standing: pace %d", r.pace)
	}
	d.Drv = false
	wheelWorld(t, d, true)
	if ridePace(n, 1) != "" || last() != "" {
		t.Error("not at the wheel")
	}
}

func TestWheelAsked(t *testing.T) {
	for said, want := range map[string]string{
		"Just cruising around": "CruiseAround", "drive around for a bit": "CruiseAround", "Just drive": "CruiseAround", "let's ride": "CruiseAround",
		"Pull over": "PullOver", "stop the car": "PullOver", "park here": "PullOver",
		"Park it": "PullOver", "Park the car, man": "PullOver", "park": "PullOver", "Just park.": "PullOver", "park over there": "PullOver", "Park around here": "PullOver", "Horace, park somewhere around here": "PullOver", "ok, just park near the corner": "PullOver", "is there a park around here?": "", "the park near the beach": "", "don't park around here": "", "take us to the park": "", "Ocean Park is nice": "", "don't park it": "",
		"Go faster": "DriveFaster", "step on it": "DriveFaster", "Speed up, man": "DriveFaster", "cruise around, but faster than this": "CruiseAround",
		"Slow down": "DriveSlower", "slow down a bit, bro": "DriveSlower", "not so fast": "DriveSlower", "you're driving too fast!": "DriveSlower",
		"Slow down on the drinking": "", "I love driving fast": "", "don't slow down": "", "she runs faster than me": "",
		"Stop cruising": "", "don't pull over": "", "We were cruising around yesterday": "", "Take us to Ocean Beach": "", "just drive to the port": "", "nice cruiser": "", "": "",
	} {
		if got := wheelAsked(said, "Aight, I got you."); got != want {
			t.Errorf("%q gives %q, want %q", said, got, want)
		}
	}
	if wheelAsked("Go faster", "Nope, not with cops around.") != "" {
		t.Error("a no to faster")
	}
	if wheelAsked("Just cruising around", "No way, I ain't goin'.") != "" {
		t.Error("a no")
	}
}
