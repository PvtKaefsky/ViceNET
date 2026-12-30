package main

import (
	"strings"
	"testing"
	"time"
)

func TestDriveMineAsked(t *testing.T) {
	for said, want := range map[string]bool{
		"U drive!": true, "You drive": true, "Neil, you're driving": true, "take the wheel, bro": true, "Get behind the wheel!": true, "you can drive": true,
		"drive my car": true, "Come on, ya drive, let's go": true,
		"Do you drive?": false, "you drive like shit": false, "You drive me crazy": false, "don't you drive": false, "who drives?": false, "how you drive that thing": false,
		"you drive your car": false, "you drive, follow me": false, "we take yours, you drive": false, "You drive from now on": false, "you drove us here": false, "nice drive": false, "": false,
	} {
		if got := driveMineAsked(said, "Yeah, yeah, I'm drivin'. Get in the car, Vic."); got != want {
			t.Errorf("%q: %v", said, got)
		}
	}
	if driveMineAsked("U drive!", "Hell no, I ain't drivin' that.") {
		t.Error("a no")
	}
}

// The companion on foot, the player's car 4 m off.
func TestDriveTheirCar(t *testing.T) {
	before := currentWorld()
	t.Cleanup(func() { setWorld(before) })
	d := Ped{ID: "dy-neil", Human: true, HP: 200, Follower: true, X: 3, Y: 1}
	s := snap(d)
	s.Player.X, s.Player.Y = 1, 1
	cls := 2
	s.Vehs = []VehInfo{{ID: "dy-other", MK: "FFF", X: 2, Y: 2, Driver: noID}, {ID: "dy-car", MK: "ABC777", X: 5, Y: 4, Driver: noID, Cls: &cls}}
	setWorld(s)
	getNPC(d.ID)
	withNPC(d.ID, func(n *NPC) { n.Name, n.Following = "Neil Cooper", true })
	n := npcSnapshot(d.ID)
	myCarMu.Lock()
	myCarsLoad()
	old := myCars
	myCars = []*myCar{{Ent: "dy-car", MK: "ABC777", X: 5, Y: 4, At: time.Now()}}
	myCarMu.Unlock()
	t.Cleanup(func() {
		myCarMu.Lock()
		myCars = old
		myCarMu.Unlock()
		npcMu.Lock()
		delete(npcs, byEntity[d.ID])
		delete(byEntity, d.ID)
		npcMu.Unlock()
	})
	offered := func() bool {
		for _, a := range eligibleFor(d.ID) {
			if a.Name == "DriveTheirCar" {
				return true
			}
		}
		return false
	}
	if theirCarNear(d, n, s) != "dy-car" || !offered() {
		t.Fatal("not offered beside your car")
	}
	for len(cmdCh) > 0 {
		<-cmdCh
	}
	driveTheirCar(s, n, "")
	got := ""
	for len(cmdCh) > 0 {
		if c := strings.TrimSpace(<-cmdCh); strings.Contains(c, "my_wheel") {
			got = c
		}
	}
	if !strings.HasPrefix(got, "ACT\tmy_wheel\tdy-neil\tdy-car") {
		t.Errorf("sent %q", got)
	}
	for what, f := range map[string]func(){
		"somebody at its wheel": func() { s.Vehs[1].Driver = "x" }, "too far": func() { s.Vehs[1].X = 90 }, "a bike": func() { b := 8; s.Vehs[1].Cls = &b },
		"moving": func() { s.Vehs[1].Speed = 5 }, "you're in it": func() { s.Player.Veh = true },
	} {
		v := s.Vehs[1]
		f()
		if theirCarNear(d, n, s) != "" {
			t.Error(what)
		}
		s.Vehs[1], s.Player.Veh = v, false
	}
	withNPC(d.ID, func(n *NPC) { n.Following = false })
	if theirCarNear(d, npcSnapshot(d.ID), s) != "" {
		t.Error("not a companion")
	}
	wheelDestMu.Lock()
	wheelDest["k"] = wheelPlace{Place{Name: "Ocean Beach"}, time.Now()}
	wheelDestMu.Unlock()
	if pl, ok := wheelDestOf("k"); !ok || pl.Name != "Ocean Beach" {
		t.Error("the place named is lost")
	}
	if _, ok := wheelDestOf("k"); ok {
		t.Error("used twice")
	}
}
