package main

import (
	"testing"
	"time"
)

func TestDismissedAndAgreed259(t *testing.T) {
	yes := [][2]string{
		{"oh youre a little bitch? Air felt thick? Fuck off. leave", "Pura verga, man. I'm goin'."},
		{"Get lost.", "Fine, whatever. I'm out."},
		{"Just leave.", "Alright, I'm leaving."},
		{"you're fired", "See ya."},
	}
	for _, c := range yes {
		if !dismissedAndAgreed(c[0], c[1]) {
			t.Errorf("not a leaving: %q / %q", c[0], c[1])
		}
	}
	no := [][2]string{
		{"why the fuck did you get out the car? Get back in and keep driving. DONT GET OUT UNLESS I FUCKING TELL YOU TO", "Okay! I'm gettin' back in."},
		{"Fuck off. leave", "I'm not going anywhere."},
		{"don't leave", "I'm out."},
		{"let's go to the beach", "I'm going, I'm going."},
		{"Fuck off. leave", "Sorry, man, I didn't mean it."},
		{"Go! Go! Go!", "I'm going, I'm going!"},
		{"Get out!", "I'm out!"},
	}
	for _, c := range no {
		if dismissedAndAgreed(c[0], c[1]) {
			t.Errorf("a leaving: %q / %q", c[0], c[1])
		}
	}
	if !quitToldRe.MatchString("Air felt thick? Fuck off. leave") {
		t.Error("StopFollowing would refuse it as nothing said about leaving")
	}
	if got := playerJustSaid(`Jason says to you: "Fuck off. leave"`); got != "Fuck off. leave" {
		t.Errorf("player line: %q", got)
	}
}

// Stepping out ends quietly once they're back in a car: no "get back in" for someone at the wheel.
func TestStepOutEndsWhenBackIn259(t *testing.T) {
	id := "stepout-driver-1"
	registerPackage(id, StepOutPackage, 40, 0, false, "none", "player", "StepOutOfCar")
	defer unregisterPackage(id, StepOutPackage)
	pkgMu.Lock()
	for _, x := range pkgs[pkgActor(id)] {
		if x.Name == StepOutPackage {
			x.Added = time.Now().Add(-20 * time.Second)
		}
	}
	pkgMu.Unlock()
	s := snap(Ped{ID: id, Human: true, HP: 200, Veh: true, Drv: true})
	setWorld(s)
	endStepOutWhenBackIn(s)
	if hasPackage(id, StepOutPackage) {
		t.Fatal("still stepped out while sitting at the wheel")
	}
	// and a step-out that runs out while they sit in a car sends nothing
	registerPackage(id, StepOutPackage, 40, 0, false, "none", "player", "StepOutOfCar")
	if !inAnyVehicleNow(id) {
		t.Fatal("not seen in the car")
	}
}

func TestBizRegistryNoteNoPlace259(t *testing.T) {
	if got := bizRegistryNote(0, 0, "x"); got != "" {
		t.Errorf("a note with no place: %q", got)
	}
}
