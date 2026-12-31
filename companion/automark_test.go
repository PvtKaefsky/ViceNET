package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// answerWaypoints: the game's side of WPGET / WAYPOINT; returns the mark on the map and the other orders sent.
func answerWaypoints(t *testing.T) (cur *Place, on *bool, orders func() []string) {
	t.Helper()
	cur, on = &Place{}, new(bool)
	var out []string
	stop, done := make(chan struct{}), make(chan struct{})
	for len(cmdCh) > 0 {
		<-cmdCh
	}
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case c := <-cmdCh:
				f := strings.Split(strings.TrimSpace(c), "\t")
				switch f[0] {
				case "WPGET":
					deliverReply(f[1], []byte(fmt.Sprintf(`{"active":%v,"x":%f,"y":%f,"z":0}`, *on, cur.X, cur.Y)))
				case "WAYPOINT":
					fmt.Sscanf(f[2], "%f,%f,%f", &cur.X, &cur.Y, &cur.Z)
					*on = true
					deliverReply(f[1], []byte(`{"ok":true}`))
				default:
					out = append(out, strings.Join(f, " "))
				}
			}
		}
	}()
	t.Cleanup(func() { close(stop); <-done })
	return cur, on, func() []string { return out }
}

// Cruising, and somebody's location arrives by text.
func TestAutoMarkLeavesTheDriver(t *testing.T) {
	autoMarks = nil
	cur, on, _ := answerWaypoints(t)
	r := &Ride{Key: "am", Passenger: "player", State: "cruising"}
	if err := autoWaypoint(-867, -812, 0); err != nil {
		t.Fatal(err)
	}
	if pl, ok := newMark(r); ok {
		t.Errorf("ViceNet's own mark taken for a wish: %+v", pl)
	}
	if _, _, _, ok := wishedWaypoint(); ok {
		t.Error("wished")
	}
	// the player marks a place himself
	cur.X, cur.Y = 300, 40
	if pl, ok := newMark(r); !ok || pl.X != 300 {
		t.Errorf("his own mark: %+v %v", pl, ok)
	}
	// ViceNet's mark is taken off, and later he marks that same place
	autoMarks = []autoMark{{-867, -812, time.Now().Add(-time.Minute)}}
	*on = false
	newMark(r)
	*on, cur.X, cur.Y = true, -860, -812
	if _, ok := newMark(r); !ok {
		t.Error("the same place, marked by him later")
	}
	// asked for in words
	autoMarks = nil
	_ = autoWaypoint(-867, -812, 0)
	_ = setWaypoint(-867, -812, 0)
	if _, _, _, ok := wishedWaypoint(); !ok {
		t.Error("asked for it: a wish")
	}
	autoMarks = nil
}

func TestBeingDriven(t *testing.T) {
	s := snap()
	s.Player.Veh = true
	rideMu.Lock()
	rides["bd"] = &Ride{Key: "bd", Passenger: "player", State: "cruising"}
	rideMu.Unlock()
	defer func() { rideMu.Lock(); delete(rides, "bd"); rideMu.Unlock() }()
	if !beingDriven(s) {
		t.Error("a cruise")
	}
	s.Player.Drv = true
	if beingDriven(s) {
		t.Error("he drives")
	}
	s.Player.Drv = false
	rideMu.Lock()
	rides["bd"].State = "arrived"
	rideMu.Unlock()
	if beingDriven(s) {
		t.Error("over")
	}
}

func TestParkIt(t *testing.T) {
	if !insteadOfPark("Park it", "LeaveVehicle") || insteadOfPark("Park it and get out", "LeaveVehicle") || insteadOfPark("Park it", "CruiseAround") || insteadOfPark("Park it", "") {
		t.Error("park it")
	}
	if atThePlace("at Neo Paloma Apartments") != "at Neo Paloma Apartments" || atThePlace("Ocean View") != "at Ocean View" || atThePlace("") != "" {
		t.Error("at")
	}
	// they push against a wall, so the car counts as standing
	s := snap()
	s.Player.Veh, s.Player.Speed = true, 1.4
	before := currentWorld()
	setWorld(s)
	defer setWorld(before)
	r := &Ride{State: "stay", DestName: "at Neo Paloma Apartments", PassName: "V", stayAt: time.Now().Add(-time.Minute)}
	if l := rideLooseNote(r); !strings.Contains(l, "still moving") || strings.Contains(l, "at at") {
		t.Error(l)
	}
	s.Player.Speed = 0
	if l := rideLooseNote(r); !strings.Contains(l, "stopped at Neo Paloma") {
		t.Error(l)
	}
}

func TestMapMark(t *testing.T) {
	for p, want := range map[string]bool{"Victor Rodríguez's ping": true, "my pin": true, "the waypoint": true, "marker on the map": true, "map": true, "GPS": true, "Pin Point Bar": false, "the Ping Pong club": false, "Market": false, "Stockyard Speedshop": false, "": false} {
		if isMapMark(p) != want {
			t.Errorf("%q", p)
		}
	}
	autoMarks = nil
	cur, on, _ := answerWaypoints(t)
	if _, ok := markedPlace(); ok {
		t.Error("nothing there")
	}
	_ = autoWaypoint(5, 6, 0)
	if pl, ok := markedPlace(); !ok || pl.X != 5 || isAutoMark(cur.X, cur.Y) || !*on {
		t.Errorf("asked for: %+v %v", pl, ok)
	}
	autoMarks = nil
}
