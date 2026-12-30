package main

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestTrafficJam(t *testing.T) {
	t0 := time.Now()
	run := func(j *trafficJam, from, to int, x func(s int) float64) map[int]int {
		out := map[int]int{}
		for s := from; s <= to; s++ {
			if do, _ := j.next(x(s), 0, false, t0.Add(time.Duration(s)*time.Second)); do != jamNo && do != jamHold {
				out[s] = do
			}
		}
		return out
	}
	still := func(int) float64 { return 100 }

	// locked in: round, back and left, back and right, given up; a minute later again
	j := &trafficJam{}
	got := run(j, 0, 78, still)
	want := map[int]int{40: jamGoRound, 55: jamBack, 59: jamTurn, 65: jamBack, 70: jamTurn, 76: jamGiveUp}
	if len(got) != len(want) {
		t.Errorf("%v", got)
	}
	for s, do := range want {
		if got[s] != do {
			t.Errorf("at %d s: %d, want %d (%v)", s, got[s], do, got)
		}
	}
	if got = run(j, 79, 137, still); len(got) != 1 || got[136] != jamGoRound {
		t.Errorf("a minute's rest: %v", got)
	}

	// a red light, a slow queue
	if got = run(&trafficJam{}, 0, 200, func(s int) float64 { return float64(s/35) * 30 }); len(got) != 0 {
		t.Errorf("lights: %v", got)
	}
	if got = run(&trafficJam{}, 0, 200, func(s int) float64 { return float64(s) * 0.4 }); len(got) != 0 {
		t.Errorf("a queue that moves: %v", got)
	}

	// round it, and free
	got = run(&trafficJam{}, 0, 60, func(s int) float64 { return float64(max(0, s-42)) * 5 })
	if got[40] != jamGoRound || got[47] != jamOut || len(got) != 2 {
		t.Errorf("free: %v", got)
	}
}

// Nose against a wall: backwards after 5 s; there again, off to a side; never "round the cars".
func TestNoseIn(t *testing.T) {
	t0 := time.Now()
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	var j trafficJam
	for s := 0; s < 5; s++ {
		if do, _ := j.next(0, 0, true, at(s)); do != jamNo {
			t.Fatalf("at %d s: %d", s, do)
		}
	}
	if do, way := j.next(0, 0, true, at(5)); do != jamBack || way != 1 || !j.wall {
		t.Fatalf("5 s: %d %d", do, way)
	}
	if do, _ := j.next(0, -4, false, at(7)); do != jamHold {
		t.Error("still backing up")
	}
	if do, _ := j.next(0, -5, false, at(9)); do != jamOut || j.step != 0 {
		t.Errorf("room again: %d", do)
	}
	// on, and into the same wall: back, then off to the left
	for s := 10; s < 15; s++ {
		j.next(0, 0, true, at(s))
	}
	if do, _ := j.next(0, 0, true, at(15)); do != jamBack || j.walls != 2 {
		t.Errorf("again: %d %d", do, j.walls)
	}
	if do, way := j.next(0, -5, false, at(19)); do != jamTurn || way != 1 {
		t.Errorf("to a side: %d %d", do, way)
	}
	// far from there: forgotten
	if do, _ := j.next(0, -60, false, at(21)); do != jamOut {
		t.Error("free")
	}
	if j.next(0, -60, false, at(22)); j.walls != 0 {
		t.Error("walls", j.walls)
	}
	// wedged at both ends: every way tried, then said
	j = trafficJam{}
	seen := []int{}
	for s := 0; s < 40; s++ {
		if do, _ := j.next(0, 0, true, at(s)); do != jamNo && do != jamHold {
			seen = append(seen, do)
			if do == jamGiveUp {
				break
			}
		}
	}
	if len(seen) != 5 || seen[0] != jamBack || seen[1] != jamTurn || seen[4] != jamGiveUp || !j.wall {
		t.Errorf("%v", seen)
	}
	// a post passed at a light for a moment
	j = trafficJam{}
	for s := 0; s < 30; s++ {
		if do, _ := j.next(0, 0, s%4 != 0, at(s)); do != jamNo {
			t.Fatalf("now and then: %d", do)
		}
	}
}

func TestRideJam(t *testing.T) {
	d := Ped{ID: "jam-horace", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: 1, Y: 1}
	s := wheelWorld(t, d, true)
	n := wheelNPC(d.ID, true)
	r := &Ride{Key: n.Key, Driver: d.ID, Name: n.Name, Passenger: "player", PassName: "V", State: "driving", DestName: "Aurum Condos", pX: 500, HasDest: true, Own: true, Started: time.Now(), lastCmd: time.Now()}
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
	stuck := func() { r.jam = trafficJam{x: 1, y: 1, at: time.Now().Add(-41 * time.Second)} }
	last()
	stuck()
	if !strings.Contains(paceNote(r), "hardly moving") {
		t.Error(paceNote(r))
	}
	if !rideGetaway(r, n, s, d, true, true) || !strings.HasSuffix(last(), "500.0,0.0,0.0,5,around,8") {
		t.Error("driving: round them")
	}
	if !rideGetaway(r, n, s, d, true, true) || last() != "" {
		t.Error("no other order meanwhile")
	}
	// another place named meanwhile: that first
	r.lastCmd = time.Time{}
	if rideGetaway(r, n, s, d, true, true) || r.jam.step != 0 {
		t.Error("a new order")
	}
	r.lastCmd = time.Now()
	stuck()
	r.State = "cruising"
	if !rideGetaway(r, n, s, d, true, true) || !strings.HasSuffix(last(), "\t8,around") {
		t.Error("cruising")
	}
	r.jam.until = time.Time{}
	if !rideGetaway(r, n, s, d, true, true) || !strings.Contains(last(), "back_out") {
		t.Error("back up")
	}
	// nose against a wall: no waiting for traffic, no "round the cars"
	r.jam = trafficJam{x: 1, y: 1, at: time.Now().Add(-6 * time.Second), noseAt: time.Now().Add(-6 * time.Second)}
	s.Nose = true
	if !rideGetaway(r, n, s, d, true, true) || !strings.HasSuffix(last(), "\t5,3500") || !strings.Contains(paceNote(r), "nose-first") {
		t.Error("nose in", paceNote(r))
	}
	s.Nose = false
	// out of it: the usual order at once
	d.X = 40
	if rideGetaway(r, n, s, d, true, true) || !r.lastCmd.IsZero() {
		t.Error("free")
	}
	// told to stop, or paused: no jam
	r.lastCmd = time.Now()
	for what, f := range map[string]func() bool{
		"stopped": func() bool { r.State = "stay"; return true }, "paused": func() bool { r.State = "driving"; return false },
	} {
		d.X = 1
		stuck()
		if rideGetaway(r, n, s, d, true, f()) || !r.jam.at.IsZero() {
			t.Error(what)
		}
	}
}

// at a red light, bumper to bumper, 41 s: "round the cars" pushed the one ahead.
func TestJamAtLight(t *testing.T) {
	t0 := time.Now()
	run := func(j *trafficJam, from, to int, light, car func(s int) bool) (seen [][2]int) {
		for s := from; s <= to; s++ {
			j.light, j.car = light(s), car(s)
			if do, _ := j.next(0, 0, false, t0.Add(time.Duration(s)*time.Second)); do != jamNo && do != jamHold {
				seen = append(seen, [2]int{s, do})
			}
		}
		return
	}
	yes, no := func(int) bool { return true }, func(int) bool { return false }
	// a long red light, then 10 s for the queue to move off; not for ever
	if got := run(&trafficJam{}, 0, 84, func(s int) bool { return s <= 75 }, yes); len(got) != 0 {
		t.Errorf("red: %v", got)
	}
	if got := run(&trafficJam{}, 0, 160, yes, no); len(got) == 0 || got[0] != [2]int{90, jamGoRound} {
		t.Errorf("a light for ever: %v", got)
	}
	// a car at the bumper: back first; no room behind: no way on, they wait
	got := run(&trafficJam{}, 0, 90, no, yes)
	if len(got) != 2 || got[0] != [2]int{40, jamBack} || got[1][1] != jamGiveUp {
		t.Errorf("shut in: %v", got)
	}
	// room after backing up: off to the side
	got = run(&trafficJam{}, 0, 46, no, func(s int) bool { return s < 42 })
	if len(got) != 2 || got[0][1] != jamBack || got[1][1] != jamTurn {
		t.Errorf("room: %v", got)
	}
	// up against one on the way round: 2 s, not 15
	got = run(&trafficJam{}, 0, 46, no, func(s int) bool { return s > 42 })
	if len(got) != 2 || got[0] != [2]int{40, jamGoRound} || got[1] != [2]int{45, jamBack} {
		t.Errorf("round, into one: %v", got)
	}
	// shut in for good: the third time they push on
	pushed := 0
	for _, x := range run(&trafficJam{}, 0, 400, no, yes) {
		if x[1] == jamGoRound {
			pushed = x[0]
			break
		}
	}
	if pushed < 120 || pushed > 200 {
		t.Errorf("for good: %d", pushed)
	}
}

// cruising again from where they had parked, behind others at a light: 8 s, and round them across the lanes.
func TestStartInQueue(t *testing.T) {
	t0 := time.Now()
	first := func(queue bool, light func(s int) bool) int {
		j := &trafficJam{ready: t0}
		for s := 0; s <= 120; s++ {
			j.queue, j.light = queue, light(s)
			if do, _ := j.next(0, 0, false, t0.Add(time.Duration(s)*time.Second)); do == jamGoRound {
				return s
			}
		}
		return -1
	}
	no := func(int) bool { return false }
	if s := first(false, no); s != 8 {
		t.Errorf("nobody ahead: %d", s)
	}
	if s := first(true, no); s != 40 {
		t.Errorf("a queue: %d", s)
	}
	if s := first(true, func(s int) bool { return s < 60 }); s < 69 {
		t.Errorf("a queue at a light: %d", s)
	}
}

// a light that never changed: 60 cm, and "out of the jam".
func TestJamLightStuck(t *testing.T) {
	t0 := time.Now()
	run := func(j *trafficJam, to int, x func(s int) float64) (seen [][2]int) {
		for s := 0; s <= to; s++ {
			j.light, j.car, j.queue = true, true, true
			if do, _ := j.next(x(s), 0, false, t0.Add(time.Duration(s)*time.Second)); do != jamNo && do != jamHold {
				seen = append(seen, [2]int{s, do})
			}
		}
		return
	}
	same := func(got [][2]int, want ...[2]int) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%v, want %v", got, want)
			return
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%v, want %v", got, want)
			}
		}
	}
	// no way out: nobody pushed, no blind turn; again after the rest. The third time as before
	j := &trafficJam{}
	same(run(j, 260, func(int) float64 { return 0 }), [2]int{90, jamGoRound}, [2]int{135, jamGiveUp}, [2]int{225, jamGoRound})
	// crept up 7.9 m before, then 60 cm: that's not out of it
	same(run(&trafficJam{}, 150, func(s int) float64 {
		if s < 20 {
			return float64(s) * 0.4
		}
		return 7.9 + map[bool]float64{true: 0.6}[s > 112]
	}), [2]int{106, jamGoRound})
	// a queue that creeps on: it is moving
	same(run(&trafficJam{}, 300, func(s int) float64 { return float64(s/50) * 2 }))
	// backs up 3 m, then out and past the junction
	same(run(&trafficJam{}, 112, func(s int) float64 { return -3*math.Min(1, math.Max(0, float64(s-90))) + math.Max(0, float64(s-95))*4 }), [2]int{90, jamGoRound}, [2]int{111, jamOut})
	// out, and standing again further on: the usual driving
	same(run(&trafficJam{}, 125, func(s int) float64 { return math.Min(24, math.Max(0, float64(s-95))*4) }), [2]int{90, jamGoRound}, [2]int{111, jamOut})
}

func TestRideJamLight(t *testing.T) {
	d := Ped{ID: "jam-light", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: 1, Y: 1}
	s := wheelWorld(t, d, true)
	n := wheelNPC(d.ID, true)
	r := &Ride{Key: n.Key, Driver: d.ID, Name: n.Name, Passenger: "player", PassName: "V", State: "driving", DestName: "Aurum Condos", pX: 500, HasDest: true, Own: true, Started: time.Now(), lastCmd: time.Now()}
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
	last()
	s.Light, s.CarBy, s.Queue = true, true, true
	for state, want := range map[string]string{"driving": "500.0,0.0,0.0,5,rush,8,calm,stuck", "cruising": "\t8,rush,calm,stuck"} {
		r.State, r.lastCmd = state, time.Now()
		r.jam = trafficJam{x: 1, y: 1, at: time.Now().Add(-91 * time.Second)}
		if !rideGetaway(r, n, s, d, true, true) {
			t.Error(state)
		}
		if c := last(); !strings.HasSuffix(c, want) {
			t.Errorf("%s: %q", state, c)
		}
		if !rideGetaway(r, n, s, d, true, true) || last() != "" {
			t.Error("no other order meanwhile")
		}
	}
	// told to run the lights: none of that
	r.noLights, r.lastCmd = true, time.Now()
	r.jam = trafficJam{x: 1, y: 1, at: time.Now().Add(-91 * time.Second)}
	if rideGetaway(r, n, s, d, true, true); strings.Contains(last(), "stuck") {
		t.Error("runs the lights anyway")
	}
}
