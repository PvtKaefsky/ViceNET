package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (g *fakeGame) markerAt() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.marker
}

func rideTurns(t *testing.T) func() []string {
	t.Helper()
	turnMu.Lock()
	old := turnQ
	turnQ = nil
	turnMu.Unlock()
	rideMu.Lock()
	clear(rideTold)
	rideMu.Unlock()
	t.Cleanup(func() {
		turnMu.Lock()
		turnQ = old
		turnMu.Unlock()
	})
	return func() (out []string) {
		turnMu.Lock()
		defer turnMu.Unlock()
		for _, r := range turnQ {
			if r.key == "ride" {
				out = append(out, r.text)
			}
		}
		return out
	}
}

func docDuring(t *testing.T, do func()) string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "log.txt"))
	if err != nil {
		t.Fatal(err)
	}
	docMu.Lock()
	old := docText
	docText = f
	docMu.Unlock()
	do()
	docMu.Lock()
	docText = old
	docMu.Unlock()
	f.Close()
	b, _ := os.ReadFile(f.Name())
	return string(b)
}

func rideWorld(t *testing.T, driver Ped, others ...Ped) *Snapshot {
	t.Helper()
	t.Cleanup(func() { withNPC(driver.ID, func(x *NPC) { x.Following, x.Guard = false, false }) })
	s := snap(append([]Ped{driver}, others...)...)
	s.Player.Veh = true
	return s
}

func driverPed(digits string) Ped {
	p := testPed(digits, 0.5)
	p.Veh, p.Drv, p.Inpv = true, true, true
	return p
}

func startedRide(t *testing.T, r *Ride) chan bool {
	t.Helper()
	rideMu.Lock()
	rides[r.Key] = r
	rideMu.Unlock()
	done := make(chan bool)
	go func() { runRide(r); close(done) }()
	t.Cleanup(func() {
		rideMu.Lock()
		if r.State != "arrived" {
			r.State = "failed"
		}
		rideMu.Unlock()
		<-done
		rideMu.Lock()
		delete(rides, r.Key)
		rideMu.Unlock()
	})
	return done
}

func Test_EVT_17_ProtectedDriverRefuses(t *testing.T) {
	lookupsPlaces(t)
	driver := driverPed("71")
	driver.Prot = true
	s := rideWorld(t, driver)
	observeNPCs(s)
	g := withFakeGame(t, s)
	n := npcSnapshot(driver.ID)
	for name, prm := range map[string]map[string]string{
		"SetRideDestination": {"place": "Vice City Hospital"},
		"GiveRide":           {"destination": "Vice City Hospital"},
		"GiveRideToPerson":   {"passenger": "anyone", "destination": "Vice City Hospital"},
	} {
		t.Run(name, func(t *testing.T) {
			said := rideTurns(t)
			for range 2 {
				if got := actionByName(name).run(s, n, prm); got != "" || prm["_failed"] == "" {
					t.Errorf("answered %q, failed %q", got, prm["_failed"])
				}
			}
			if l := said(); len(l) != 1 || !strings.Contains(l[0], "Tell them no") {
				t.Errorf("asked for the lines %q, want one refusal", l)
			}
			if activeRide(n.Key) != nil || strings.Contains(g.markerAt(), "true") || hasPackage(driver.ID, BusyPackage) || hasPackage(driver.ID, FollowPackage) || hasPackage(driver.ID, BodyguardPackage) {
				t.Errorf("ride %v, marker %s, or a package is on", activeRide(n.Key), g.markerAt())
			}
		})
	}
	if l := rideNote(n.Key); len(l) != 1 || !strings.Contains(l[0], "say no") {
		t.Errorf("the driver's prompt says %q", l)
	}
	if _, err := startRide(n, "player", nil, "you got into their car"); err != errRideProtected {
		t.Errorf("a ride by getting in gives %v", err)
	}
}

func Test_EVT_18_RenamedDriverStaysCompanion(t *testing.T) {
	driver := driverPed("72")
	driver.Guard = companionGuard()
	driver.Follower = true
	s := rideWorld(t, driver)
	observeNPCs(s)
	withFakeGame(t, s)
	setFollowing(driver.ID, true, true)
	eventually(t, "the companion package", 5*time.Second, func() bool { return hasPackage(driver.ID, FollowPackage) || hasPackage(driver.ID, BodyguardPackage) })
	withNPC(driver.ID, func(x *NPC) { x.Name, x.Last = "Misty King", "King" })
	settle := locked(&followMu, func() { followChanged[driver.ID] = time.Now().Add(-time.Minute) })
	settle()
	observeNPCs(s)
	syncCompanionPackages(s)
	if n := npcSnapshot(driver.ID); !n.Following && !n.Guard || !hasPackage(driver.ID, FollowPackage) && !hasPackage(driver.ID, BodyguardPackage) {
		t.Fatalf("after the rename: following %v, guard %v, packages gone", n.Following, n.Guard)
	}
	driver.Follower, driver.Guard = false, false
	lost := rideWorld(t, driver)
	observeNPCs(lost)
	settle()
	log := docDuring(t, func() { syncCompanionPackages(lost) })
	if hasPackage(driver.ID, FollowPackage) || hasPackage(driver.ID, BodyguardPackage) {
		t.Error("the packages stay on someone the game lost")
	}
	if !strings.Contains(log, "no longer your companion: the game doesn't have them as a follower") {
		t.Errorf("the log says %q", log)
	}
}

func Test_EVT_19_EndedRideIsExplainedOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		state, want string
		change      func(p *Ped)
		limit       time.Duration
	}{
		"in the player's car": {"car", "a passenger in", func(p *Ped) { p.Drv, p.Vmk = false, "00000000DEADBEEF" }, rideLimit},
		"took too long":       {"waiting", "far too long", func(*Ped) {}, 0},
		"the game took them":  {"driving", "Something urgent", func(p *Ped) { p.Prot = true }, rideLimit},
	} {
		t.Run(name, func(t *testing.T) {
			driver := driverPed("73")
			tc.change(&driver)
			s := rideWorld(t, driver)
			observeNPCs(s)
			withFakeGame(t, s)
			withNPC(driver.ID, func(x *NPC) { x.Car = &Car{Police: true, MK: "00000000CAFEBABE"} })
			said := rideTurns(t)
			old := rideLimit
			rideLimit = tc.limit
			t.Cleanup(func() { rideLimit = old })
			n := npcSnapshot(driver.ID)
			r := &Ride{Key: n.Key, Driver: driver.ID, Name: n.Name, Passenger: "player", PassName: "you", State: tc.state, HasDest: true, DX: 1000, DestName: "the beach", Started: time.Now()}
			select {
			case <-startedRide(t, r):
			case <-time.After(15 * time.Second):
				t.Fatal("the ride never ended")
			}
			var why []string
			for _, l := range said() {
				if strings.Contains(l, tc.want) {
					why = append(why, l)
				}
			}
			if len(why) != 1 || rideCalledOff(r) {
				t.Errorf("reasons %q among %q, called off %v", why, said(), rideCalledOff(r))
			}
		})
	}
}

func Test_EVT_20_EndedRideTakesItsMarkerAway(t *testing.T) {
	lookupsPlaces(t)
	summaries := C().MemorySummaries
	updateConfig(func(c *Config) { c.MemorySummaries = false })
	t.Cleanup(func() { updateConfig(func(c *Config) { c.MemorySummaries = summaries }) })
	driver := driverPed("74")
	s := rideWorld(t, driver)
	observeNPCs(s)
	g := withFakeGame(t, s)
	n := npcSnapshot(driver.ID)
	dest, _ := resolvePlace("Vice City Hospital", driver.ID)
	at := fmt.Sprintf("%f", dest.X)
	for name, tc := range map[string]struct {
		before, after, arrives bool
		want                   string
	}{
		"called off":                    {false, false, false, `"active":false`},
		"arrived":                       {false, false, true, at},
		"the player moved the marker":   {false, true, false, "500.0"},
		"the player's marker was there": {true, false, false, at},
	} {
		t.Run(name, func(t *testing.T) {
			rideTurns(t)
			setWorld(s)
			_ = setWaypoint(-3000, 0, 0)
			if tc.before {
				g.setMarker(dest.X, dest.Y)
			}
			r := &Ride{Key: n.Key, Driver: driver.ID, Name: n.Name, Passenger: "player", PassName: "you", State: "driving", Started: time.Now()}
			done := startedRide(t, r)
			actionByName("SetRideDestination").run(s, n, map[string]string{"place": "Vice City Hospital"})
			if got := g.markerAt(); !strings.Contains(got, at) {
				t.Fatalf("on the way the marker is %s, want %s", got, at)
			}
			if tc.after {
				g.setMarker(500, 0)
			}
			if tc.arrives {
				there := driver
				there.X, there.Y = dest.X, dest.Y
				w := snap(there)
				w.Player.Veh, w.Player.X, w.Player.Y = true, dest.X, dest.Y
				setWorld(w)
			} else {
				rideMu.Lock()
				r.State = "failed"
				rideMu.Unlock()
			}
			select {
			case <-done:
			case <-time.After(15 * time.Second):
				t.Fatal("the ride never ended")
			}
			if got := g.markerAt(); !strings.Contains(got, tc.want) {
				t.Errorf("the marker is %s, want %s", got, tc.want)
			}
		})
	}
}

func Test_EVT_23_UnknownPlaceIsSaid(t *testing.T) {
	lookupsPlaces(t)
	driver, rider := driverPed("75"), testPed("89", 1)
	s := rideWorld(t, driver, rider)
	observeNPCs(s)
	withNPC(rider.ID, func(x *NPC) { x.Name, x.First = "Vera Bell", "Vera" })
	g := withFakeGame(t, s)
	n := npcSnapshot(driver.ID)
	for name, prm := range map[string]map[string]string{
		"SetRideDestination": {"place": "Qwertyville"},
		"GiveRideToPerson":   {"passenger": "Vera Bell", "destination": "Qwertyville"},
	} {
		said := rideTurns(t)
		actionByName(name).run(s, n, prm)
		if l := said(); len(l) != 1 || !strings.Contains(l[0], "Qwertyville") || prm["_failed"] == "" || activeRide(n.Key) != nil {
			t.Errorf("%s: lines %q, failed %q, ride %v", name, l, prm["_failed"], activeRide(n.Key))
		}
	}

	said := rideTurns(t)
	prm := map[string]string{"destination": "Qwertyville"}
	actionByName("GiveRide").run(s, n, prm)
	if l := said(); len(l) != 1 || !strings.Contains(l[0], "Qwertyville") || prm["_failed"] != "" {
		t.Errorf("GiveRide: lines %q, failed %q", l, prm["_failed"])
	}
	r := activeRide(n.Key)
	if r == nil {
		t.Fatal("GiveRide: no ride")
	}
	lookupsWait(t, "the ride never began", func() bool { return hasPackage(driver.ID, BusyPackage) })
	rideMu.Lock()
	hasDest := r.HasDest
	r.State = "failed"
	rideMu.Unlock()
	lookupsWait(t, "the ride never ended", func() bool { return !hasPackage(driver.ID, BusyPackage) })
	if hasDest {
		t.Error("GiveRide: the ride has a destination")
	}
	if strings.Contains(g.markerAt(), "true") {
		t.Error("a marker is set")
	}
}
