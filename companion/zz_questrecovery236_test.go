package main

import "testing"

func recov236Snap() *Snapshot {
	s := &Snapshot{}
	s.Player.X, s.Player.Y = 0, 0
	s.Cam.X, s.Cam.Y, s.Cam.RZ = 0, -3, 0 // looking north (+y)
	return s
}

func TestStrictRecoverySpot236(t *testing.T) {
	oldO := recOccluded
	t.Cleanup(func() { recOccluded = oldO })
	recOccluded = func(x, y, z float64) (bool, bool) { return false, false } // the probe isn't there
	s := recov236Snap()
	l := &QuestLocation{X: 0, Y: 30, Resolved: true}
	cases := []struct {
		x, y, z  float64
		interior int
		ok       bool
		what     string
	}{
		{0, 20, 0, 0, false, "in view"},
		{0, -20, 0, 0, true, "behind the camera"},
		{0, -5, 0, 0, false, "too close"},
		{0, -20, 9, 0, false, "another floor"},
		{0, -20, 0, 77, false, "another interior"},
	}
	for _, c := range cases {
		if ok, why := strictSpotOK(s, l, c.x, c.y, c.z, c.interior); ok != c.ok {
			t.Fatalf("%s: %v (%s)", c.what, ok, why)
		}
	}
	s.Peds = []Ped{{ID: "x", X: 0.5, Y: -20}}
	if ok, _ := strictSpotOK(s, l, 0, -20, 0, 0); ok {
		t.Fatal("someone standing there")
	}
	s.Peds = nil
	s.Vehs = []VehInfo{{X: 3, Y: -20, Speed: 8}}
	if ok, _ := strictSpotOK(s, l, 0, -20, 0, 0); ok {
		t.Fatal("traffic through it")
	}
	s.Vehs = nil
	recOccluded = func(x, y, z float64) (bool, bool) { return false, true } // the probe says the camera sees it
	if ok, _ := strictSpotOK(s, l, 0, -20, 0, 0); ok {
		t.Fatal("visible from the camera (line of sight)")
	}
}

func TestStrictRecoveryNoSpotWaits236(t *testing.T) {
	oldS, oldO := recSafeSpot, recOccluded
	t.Cleanup(func() { recSafeSpot, recOccluded = oldS, oldO })
	recOccluded = func(x, y, z float64) (bool, bool) { return true, true }
	asked := 0
	recSafeSpot = func(x, y, z float64) (float64, float64, float64, int, bool) { asked++; return 0, 0, 0, 0, false }
	s := recov236Snap()
	l := &QuestLocation{X: 0, Y: 30, Resolved: true}
	o := &QuestObjective{Type: "GoToLocation"}
	if _, _, _, ok, _ := strictQuestArrivalSpot(s, o, l); ok {
		t.Fatal("no safe spot: none is made up (the caller retries)")
	}
	if asked > 14 {
		t.Fatalf("at most 14 navmesh questions: %d", asked)
	}
	// spots exist only in front of the camera: still none
	recSafeSpot = func(x, y, z float64) (float64, float64, float64, int, bool) { return 0, y*0 + 25, 0, 0, true }
	if _, _, _, ok, _ := strictQuestArrivalSpot(s, o, l); ok {
		t.Fatal("never a spot in view")
	}
	recSafeSpot = func(x, y, z float64) (float64, float64, float64, int, bool) { return x, y, z, 0, true }
	x, y, _, ok, _ := strictQuestArrivalSpot(s, o, l)
	if !ok || onScreen(s, x, y) {
		t.Fatalf("an out-of-view spot: %v %.0f,%.0f", ok, x, y)
	}
}

func TestQuestRecoveryValidation236(t *testing.T) {
	l := &QuestLocation{Label: "the pier", Resolved: true}
	if ok, _ := validateQuestRecovery(questRecovery{L: l, AtPlace: false, Missing: []string{"a"}}); ok {
		t.Fatal("not at the place yet: nobody is spawned early")
	}
	if ok, _ := validateQuestRecovery(questRecovery{L: l, AtPlace: true, Dead: []string{"a"}}); ok {
		t.Fatal("the dead aren't brought back")
	}
	if ok, _ := validateQuestRecovery(questRecovery{L: l, AtPlace: true, Present: []string{"a", "b"}}); ok {
		t.Fatal("everyone's here: nobody respawned")
	}
	if ok, _ := validateQuestRecovery(questRecovery{L: l, AtPlace: true, Present: []string{"a"}, Missing: []string{"b", "c"}}); !ok {
		t.Fatal("the missing are recovered")
	}
	// hostile steps never treat their people as late friends
	if p := recoveryPeople(&Quest{}, &QuestObjective{Type: "DefeatHostiles"}); len(p) != 0 {
		t.Fatal("hostile step")
	}
}
