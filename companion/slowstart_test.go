package main

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestUnsaidActs(t *testing.T) {
	for _, c := range []struct {
		target, action, speech string
		want                   bool
	}{
		{"player", "SetRideDestination", "Neil, you right, I got de ping, cher.", true},
		{"player", "WaitHere", "Aight, waitin'.", true},
		{"player", "", "Aight.", false},
		{"player", "NONE", "Aight.", false},
		{"ped-neil", "SetRideDestination", "I got de ping.", false},
		{"player", "SetRideDestination", "Nah, I can't do that.", false},
		{"player", "CallAmbulance", "Callin' 911.", false}, // the one who said it calls
		{"player", "PlanHangout", "Beach tomorrow, then.", false},
	} {
		if got := unsaidActs(c.target, c.action, c.speech); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
	// something newer said meanwhile: the old answer does nothing
	d := Ped{ID: "ss-old", Human: true, HP: 200, X: 1, Y: 1}
	wheelWorld(t, d, false)
	n := wheelNPC(d.ID, true)
	sent := func(turn *SpeechTurn) int {
		for len(cmdCh) > 0 {
			<-cmdCh
		}
		doUnsaid(n, d.ID, "player", 0, "WaitHere", "Aight.", nil, turn)
		return len(cmdCh)
	}
	if sent(&SpeechTurn{}) == 0 {
		t.Error("not done without the words")
	}
	old := &SpeechTurn{}
	old.cancelled.Store(true)
	if sent(old) != 0 {
		t.Error("done for a line that's been replaced")
	}
}

func TestDriverFirst(t *testing.T) {
	who := []string{"neil", "yunior", "horace"}
	first := []string{"horace", "neil", "yunior"}
	for text, want := range map[string][]string{
		"Drive to the ping":   first,
		"Drive at once":       first,
		"Fucking drive":       first,
		"Come on, let's go":   first,
		"take us to the port": first,
		"Stop the car":        first,
		"Vamos, acelera":      first,
		"You guys hungry?":    who,
		"Just got a tip, there is some rivals ahead":      who,
		"They didnt send a gps man, they just gave a tip": who,
		"Get ready to pop, if those cops are on us":       who,
		"Neil, drive": who, // called by name: as it was
	} {
		if got := driverFirst(who, "horace", text, strings.HasPrefix(text, "Neil")); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v", text, got)
		}
	}
	if got := driverFirst(who, "", "Drive", false); !reflect.DeepEqual(got, who) {
		t.Error("nobody of them drives you: ", got)
	}
}

// The car that never moved since the drive began: 8 s; one that has, waits at the light as before.
func TestNeverGotGoing(t *testing.T) {
	t0 := time.Now()
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	first := func(j *trafficJam, x func(int) float64) int {
		for s := 0; s <= 60; s++ {
			if do, _ := j.next(x(s), 0, false, at(s)); do == jamGoRound {
				return s
			}
		}
		return -1
	}
	still := func(int) float64 { return 100 }
	if s := first(&trafficJam{ready: at(0)}, still); s != 8 {
		t.Error("never got going: ", s)
	}
	if s := first(&trafficJam{ready: at(20)}, still); s != 28 {
		t.Error("somebody got in after 20 s: ", s)
	}
	if s := first(&trafficJam{}, still); s != 40 {
		t.Error("not told to drive, or somebody still outside: ", s)
	}
	if s := first(&trafficJam{ready: at(0), going: true}, still); s != 40 {
		t.Error("a red light on the way: ", s)
	}
	if s := first(&trafficJam{ready: at(0)}, func(s int) float64 { return min(float64(s), 5) }); s != 40 { // out of the parking space, then a queue
		t.Error("a few metres, then held up: ", s)
	}
}

func TestRideNeverGotGoing(t *testing.T) {
	d := Ped{ID: "ss-horace", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: 1, Y: 1}
	s := wheelWorld(t, d, true)
	n := wheelNPC(d.ID, true)
	r := &Ride{Key: n.Key, Driver: d.ID, Name: n.Name, Passenger: "player", PassName: "V", State: "driving", DestName: "Aurum Condos", pX: 500, HasDest: true, Own: true, Started: time.Now(), lastCmd: time.Now()}
	rideMu.Lock()
	rides[n.Key] = r
	rideMu.Unlock()
	defer func() { rideMu.Lock(); delete(rides, n.Key); rideMu.Unlock() }()
	round := func() bool {
		for len(cmdCh) > 0 {
			<-cmdCh
		}
		if !rideGetaway(r, n, s, d, true, true) {
			return false
		}
		for len(cmdCh) > 0 {
			if strings.Contains(<-cmdCh, "around") {
				return true
			}
		}
		return false
	}
	back := func(by time.Duration) { r.jam.at, r.jam.ready = r.jam.at.Add(-by), r.jam.ready.Add(-by) }
	if round() || r.jam.ready.IsZero() {
		t.Fatal("the first second")
	}
	if back(9 * time.Second); !round() {
		t.Error("standing for 9 s since the drive began")
	}
	// under way, then paused at a light: no fresh start when it goes on
	r.jam = trafficJam{going: true}
	if rideGetaway(r, n, s, d, true, false); !r.jam.going {
		t.Error("paused")
	}
	round()
	if back(9 * time.Second); round() {
		t.Error("a light, 9 s")
	}
	// after a chase as well
	r.jam = trafficJam{}
	if rideGetaway(r, n, s, d, false, true); r.jam.going {
		t.Error("you got out: the next drive is a new one")
	}
	r.State, r.jam = "stay", trafficJam{going: true}
	if rideGetaway(r, n, s, d, true, true); r.jam.going {
		t.Error("stopped: the next drive is a new one")
	}
}
