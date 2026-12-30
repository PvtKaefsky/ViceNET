package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestMyParkedCarAfterLoad(t *testing.T) {
	old := baseDir
	baseDir = t.TempDir()
	reset := func() { parkedMine, parkedSent, parkedAt = "", "", time.Time{} }
	defer func() { baseDir, myCarsOf, myCars, myCarIn = old, "", nil, false; reset() }()
	reset()
	_ = os.MkdirAll(chainDir(), 0o755)
	last := &myCar{Ent: "old1", MK: "AA11", X: -1207, Y: 45, At: time.Now().Add(-40 * time.Minute)}
	myCarsOf, myCars, myCarIn = chainDir(), []*myCar{last, {Ent: "old2", MK: "BB22", At: time.Now().Add(-time.Hour)}}, false
	car := VehInfo{ID: "new1", MK: "00AA11", X: -702, Y: -902, Driver: noID}
	other := VehInfo{ID: "x", MK: "BB22", X: -701, Y: -902, Driver: noID}
	s := &Snapshot{Player: Player{X: -704, Y: -902}, Vehs: []VehInfo{other, car}}
	locked := 2
	for what, f := range map[string]func(v *VehInfo){
		"driven": func(v *VehInfo) { v.Driver = "somebody" }, "people in it": func(v *VehInfo) { v.Pax = 1 }, "locked": func(v *VehInfo) { v.Lock = &locked },
		"moving": func(v *VehInfo) { v.Speed = 4 }, "far": func(v *VehInfo) { v.X = -680 }, "another model": func(v *VehInfo) { v.MK = "CC33" },
	} {
		v := car
		f(&v)
		s.Vehs = []VehInfo{other, v}
		if got := myParkedCar(s); got != "" {
			t.Errorf("%s: %s", what, got)
		}
	}
	s.Vehs = []VehInfo{other, car}
	told := func() (out []string) {
		for len(cmdCh) > 0 {
			if c := strings.TrimSpace(<-cmdCh); strings.Contains(c, "my_car") {
				out = append(out, c)
			}
		}
		return
	}
	told()
	tellMyCar(s)
	tellMyCar(s)
	if got := told(); len(got) != 1 || !strings.HasPrefix(got[0], "ACT\tmy_car\t"+noID+"\tnew1") {
		t.Errorf("told %q", got)
	}
	s.Vehs[1].Driver = "neil" // he took the wheel: still yours
	if myParkedCar(s) != "new1" {
		t.Error("forgotten once a companion sits in it")
	}
	s.Player.X = -500
	tellMyCar(s)
	if got := told(); len(got) != 1 || !strings.HasPrefix(got[0], "ACT\tmy_car\t"+noID+"\t"+noID) {
		t.Errorf("gone: told %q", got)
	}
	// his car's own id is around, further off: its twin beside him isn't it
	reset()
	s.Player.X = -704
	s.Vehs = []VehInfo{{ID: "old1", MK: "AA11", X: -650, Y: -902, Driver: noID}, car}
	if got := myParkedCar(s); got != "" {
		t.Error("the twin:", got)
	}
	last.At = time.Now().Add(-9 * 24 * time.Hour)
	s.Vehs = []VehInfo{car}
	if got := myParkedCar(s); got != "" {
		t.Error("long ago:", got)
	}
}
