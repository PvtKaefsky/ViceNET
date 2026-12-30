package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestMyParkedCar(t *testing.T) {
	old := baseDir
	baseDir = t.TempDir()
	defer func() { baseDir, myCarsOf, myCars, myCarIn = old, "", nil, false; setWorld(nil) }()
	_ = os.MkdirAll(chainDir(), 0o755)
	myCarsOf, myCars, myCarIn = chainDir(), nil, false
	car := VehInfo{ID: "v1", MK: "00AA11", X: 100, Y: 100, Mine: true}
	twin := VehInfo{ID: "v2", MK: "00AA11", X: 110, Y: 100}
	in := &Snapshot{Player: Player{X: 100, Y: 100, Veh: true, Drv: true, Vmk: "AA11"}, Vehs: []VehInfo{car, twin}}
	noteMyCar(in)
	if len(myCars) != 1 || myCars[0].Ent != "v1" {
		t.Fatal(myCars)
	}
	myCars[0].Knows["molly"] = time.Now()
	molly, stranger := NPC{Key: "molly", ID: "m"}, NPC{Key: "x", ID: "x"}
	car.Mine = false
	out := &Snapshot{Player: Player{X: 105, Y: 110}, Vehs: []VehInfo{twin, car}}
	noteMyCar(out)
	k := knownMyCars(molly)
	if l := myCarLabel(out, molly, car, k); !strings.HasSuffix(l, "'s car") {
		t.Error("she rode in it:", l)
	}
	if l := myCarLabel(out, molly, twin, k); l != "" {
		t.Error("the same model next to it:", l)
	}
	if len(knownMyCars(stranger)) != 0 {
		t.Error("a stranger never saw it")
	}
	if len(knownMyCars(NPC{Key: "kev", Following: true})) != 1 {
		t.Error("a companion knows it")
	}
	// a restart: from the file, a new entity where it was left
	myCarsOf, myCars = "", nil
	car.ID = "v9"
	out.Vehs = []VehInfo{twin, car}
	k = knownMyCars(molly)
	if len(k) != 1 || myCarLabel(out, molly, car, k) == "" || myCarLabel(out, molly, twin, k) != "" {
		t.Error("after a restart", k)
	}
	// a ride in someone's car is not the player's
	in.Player.Drv, in.Player.Vmk = false, "BB22"
	noteMyCar(in)
	if len(myCars) != 1 {
		t.Error("a cab")
	}
}
