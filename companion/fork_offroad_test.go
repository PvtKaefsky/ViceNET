package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	pavement = `{"ok":true,"x":30,"y":4,"z":1,"int":0}`
	toSafety = "30.0,4.0,1.0,run"
)

type roadScene struct {
	t    *testing.T
	g    *pipeGame
	s    *Snapshot
	id   string
	from time.Time
}

func onRoad(t *testing.T, digits string, change func(p *Ped, s *Snapshot)) *roadScene {
	t.Helper()
	p := testPed(digits, 3)
	p.Mv, p.Foot = "still", "road"
	s := snap(p)
	change(&s.Peds[0], s)
	observeNPCs(s)
	g := withFakeGame(t, s)
	g.mu.Lock()
	g.spot = pavement
	g.mu.Unlock()
	worldMu.Lock()
	lastGTMove = time.Now()
	worldMu.Unlock()
	pdMu.Lock()
	dest := pdLast
	pdLast = playerDest{}
	pdMu.Unlock()
	dlgMu.Lock()
	lines := slices.Clone(dlg)
	dlgMu.Unlock()
	t.Cleanup(func() {
		pdMu.Lock()
		pdLast = dest
		pdMu.Unlock()
		dlgMu.Lock()
		dlg = lines
		dlgMu.Unlock()
		roadMu.Lock()
		roadStands = map[string]*roadStand{}
		roadMu.Unlock()
		for _, k := range packageList(p.ID) {
			unregisterPackage(p.ID, k.Name)
		}
		withNPC(p.ID, func(n *NPC) { n.Following, n.Waiting, n.Captive = false, false, false })
	})
	return &roadScene{t: t, g: g, s: s, id: p.ID, from: time.Now()}
}

func passerBy(t *testing.T, digits string, change func(p *Ped, s *Snapshot)) *roadScene {
	t.Helper()
	r := onRoad(t, digits, change)
	r.talked(time.Minute)
	return r
}

func (r *roadScene) talked(ago time.Duration) {
	dlgMu.Lock()
	dlg = append(dlg, DLine{Time: r.from.Add(-ago), SpeakerID: r.id, TargetID: "player", Text: "Hey."})
	dlgMu.Unlock()
}

func (r *roadScene) companion(order string) {
	r.t.Helper()
	withNPC(r.id, func(n *NPC) { n.Following = true })
	if order != "" {
		actionByName(order).run(r.s, npcSnapshot(r.id), nil)
	}
}

func (r *roadScene) at(seconds ...float64) {
	for i, sec := range seconds {
		cur := *r.s
		cur.Peds = slices.Clone(r.s.Peds)
		cur.At = r.from.Add(time.Duration(sec * float64(time.Second)))
		if i > 0 {
			cur.Peds[0].Foot = ""
		}
		setWorld(&cur)
		detectEvents(r.s, &cur)
	}
}

func (r *roadScene) sent(prefix string) []string {
	r.g.mu.Lock()
	defer r.g.mu.Unlock()
	var out []string
	for _, c := range r.g.cmds {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

func (r *roadScene) sentOff(what string, times int) {
	r.t.Helper()
	var got []string
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end) && len(got) < times; time.Sleep(10 * time.Millisecond) {
		got = r.sent("ACT goto " + r.id)
	}
	time.Sleep(100 * time.Millisecond)
	got = r.sent("ACT goto " + r.id)
	want := fmt.Sprintf("ACT goto %s %s %s", r.id, noID, toSafety)
	if len(got) != times || slices.ContainsFunc(got, func(c string) bool { return c != want }) {
		r.t.Errorf("%s: the game got %q, want %d times %q", what, got, times, want)
	}
}

func (r *roadScene) leftAlone(what string) {
	r.t.Helper()
	time.Sleep(150 * time.Millisecond)
	if got := append(r.sent("PEDSAFE"), r.sent("ACT goto "+r.id)...); len(got) != 0 {
		r.t.Errorf("%s: the game got %q, want nothing", what, got)
	}
}

func Test_WAIT_10_GetsOutInTraffic(t *testing.T) {
	for i, pc := range []int64{0, 0x1234567} {
		t.Run(fmt.Sprintf("pc %x", pc), func(t *testing.T) {
			r := onRoad(t, fmt.Sprintf("e10%x", i), func(p *Ped, s *Snapshot) {
				p.PC, p.Follower = pc, true
				p.Veh, p.Inpv, s.Player.Veh = true, true, true
			})
			r.companion("LeaveVehicle")
			r.at(0, 5)
			r.leftAlone("WAIT-10, still in the car")
			r.s.Peds[0].Veh, r.s.Peds[0].Inpv = false, false
			r.at(6, 7, 7.75)
			r.leftAlone("WAIT-10, before 2 s are over")
			r.at(8, 8.25, 8.5)
			r.sentOff("WAIT-10", 1)
			r.s.Player.Veh = false
			r.at(13.5)
			r.sentOff("WAIT-10, the player got out after them", 2)
		})
	}
}

func Test_WAIT_11_WaitsOnTheRoad(t *testing.T) {
	for i, order := range []string{"WaitHere", "StepOutOfCar"} {
		t.Run(order, func(t *testing.T) {
			r := onRoad(t, fmt.Sprintf("e11%x", i), func(p *Ped, s *Snapshot) { p.Follower, s.Player.Veh = true, order == "StepOutOfCar" })
			r.companion(order)
			r.at(0, 2)
			r.sentOff("WAIT-11 "+order, 1)
			r.at(6.5)
			r.sentOff("WAIT-11 "+order+", before 5 s are over", 1)
			r.at(7)
			r.sentOff("WAIT-11 "+order+", 5 s later", 2)
			r.at(12)
			r.sentOff("WAIT-11 "+order+", 10 s later", 3)
			r.at(17, 30)
			r.sentOff("WAIT-11 "+order+", after three times", 3)
			if want := map[string]string{"WaitHere": WaitPackage, "StepOutOfCar": StepOutPackage}[order]; !hasPackage(r.id, want) {
				t.Errorf("WAIT-11: %s ended, have %v", order, packageNames(r.id))
			}
		})
	}
}

func Test_WAIT_12_AfterATalk(t *testing.T) {
	r := passerBy(t, "e120", func(*Ped, *Snapshot) {})
	r.at(0, 1, 1.75)
	r.leftAlone("WAIT-12, before 2 s are over")
	logged := docDuring(t, func() {
		r.at(2)
		r.sentOff("WAIT-12", 1)
	})
	if !strings.Contains(logged, "steps off the road") {
		t.Errorf("WAIT-12: the log has no line for them: %q", logged)
	}
}

func Test_WAIT_13_PlayerLeavesTheTalk(t *testing.T) {
	for i, inCar := range []bool{false, true} {
		t.Run(fmt.Sprintf("in a car %v", inCar), func(t *testing.T) {
			r := onRoad(t, fmt.Sprintf("e13%x", i), func(p *Ped, s *Snapshot) { s.Player.X, s.Player.Veh = p.X-10.5, inCar })
			r.talked(5 * time.Second)
			registerPackage(r.id, TalkToPlayerPackage, 50, 0, false, "talk", "player", "builtin")
			r.at(0, 2)
			r.sentOff("WAIT-13", 1)
			if inTalk(r.id) {
				t.Errorf("WAIT-13: still held by the talk")
			}
			r.g.mu.Lock()
			freed := slices.Index(r.g.cmds, "PKG "+r.id+" clear "+noID)
			sent := slices.IndexFunc(r.g.cmds, func(c string) bool { return strings.HasPrefix(c, "ACT goto "+r.id) })
			r.g.mu.Unlock()
			if freed < 0 || freed > sent {
				t.Errorf("WAIT-13: the talk ends at command %d and the goto is command %d", freed, sent)
			}
		})
	}
}

func Test_WAIT_14_TheTalkGoesOn(t *testing.T) {
	for i, inCar := range []bool{false, true} {
		for j, held := range []bool{false, true} {
			t.Run(fmt.Sprintf("in a car %v, held by a package %v", inCar, held), func(t *testing.T) {
				r := onRoad(t, fmt.Sprintf("e14%x", 2*i+j), func(p *Ped, s *Snapshot) { s.Player.X, s.Player.Veh = p.X-9.5, inCar })
				if held {
					r.talked(time.Minute)
					registerPackage(r.id, TalkToPlayerPackage, 50, 0, false, "talk", "player", "builtin")
				} else {
					r.talked(5 * time.Second)
				}
				r.at(0, 2, 8)
				r.leftAlone("WAIT-14")
			})
		}
	}
}

func Test_WAIT_15_NeverMoved(t *testing.T) {
	lucia := int64(0xD058819F)
	waits := func(r *roadScene) { r.companion("WaitHere") }
	talks := func(r *roadScene) { r.talked(time.Minute) }
	ped := func(f func(p *Ped)) func(*Ped, *Snapshot) { return func(p *Ped, _ *Snapshot) { f(p) } }
	for i, c := range []struct {
		name   string
		change func(p *Ped, s *Snapshot)
		then   func(r *roadScene)
	}{
		{"a companion who follows", ped(func(p *Ped) { p.Follower = true }), func(r *roadScene) { r.companion(""); talks(r) }},
		{"a companion on an errand", func(p *Ped, s *Snapshot) { p.Follower, s.Player.Veh = true, true }, func(r *roadScene) {
			r.companion("")
			registerPackage(r.id, DetourPackage, 45, 0, false, "none", "", "GoOver")
			registerPackage(r.id, BusyPackage, 40, 0, false, "none", "", "leave_vehicle")
		}},
		{"a companion who follows after a step out", ped(func(p *Ped) { p.Follower = true }), func(r *roadScene) { r.companion("StepOutOfCar") }},
		{"a companion the player drove away from in a step out", func(p *Ped, s *Snapshot) {
			p.Follower, s.Player.Veh, s.Player.X = true, true, p.X-25.5
		}, func(r *roadScene) { r.companion("StepOutOfCar") }},
		{"a companion who follows after a car exit", ped(func(p *Ped) { p.Follower = true }), func(r *roadScene) {
			r.companion("")
			registerPackage(r.id, BusyPackage, 40, 0, false, "none", "", "leave_vehicle")
		}},
		{"the partner", ped(func(p *Ped) { p.PC, p.Follower = lucia, true }), waits},
		{"the partner with prot", ped(func(p *Ped) { p.PC, p.Prot, p.Follower = lucia, true, true }), waits},
		{"a story character", ped(func(p *Ped) { p.PC, p.Prot = 0x2345678, true }), talks},
		{"an employee at work", ped(func(*Ped) {}), func(r *roadScene) {
			talks(r)
			loadStaff()
			key := npcSnapshot(r.id).Key
			staffMu.Lock()
			old := staff
			staff.Employees = map[string]*Employee{key: {Key: key, Name: "Bea", Status: "active", WorkName: "The Test Bar", WorkX: 3, WorkY: 1, AllDay: true}}
			staff.Inner = map[string]*innerSpot{"the test bar": {}}
			staffMu.Unlock()
			r.t.Cleanup(func() {
				staffMu.Lock()
				staff = old
				staffMu.Unlock()
			})
		}},
		{"a walk-in customer", ped(func(*Ped) {}), func(r *roadScene) {
			talks(r)
			custMu.Lock()
			custLive[r.id] = &customer{ID: r.id, Stage: "coming"}
			custMu.Unlock()
			r.t.Cleanup(func() {
				custMu.Lock()
				delete(custLive, r.id)
				custMu.Unlock()
			})
		}},
		{"in a running job's current step", ped(func(*Ped) {}), func(r *roadScene) {
			talks(r)
			const quest, vn = "wait-15", "vn-wait-15"
			withNPC(r.id, func(n *NPC) { n.VNID = vn })
			questMu.Lock()
			questByID[quest] = &Quest{ID: quest, Status: QInProgress, Objectives: []*QuestObjective{
				{Type: "DeliverItem", Status: ObjActive, Params: map[string]any{"actorId": vn}},
			}}
			questMu.Unlock()
			r.t.Cleanup(func() {
				questMu.Lock()
				delete(questByID, quest)
				questMu.Unlock()
				withNPC(r.id, func(n *NPC) { n.VNID = "" })
			})
		}},
		{"a captive", ped(func(*Ped) {}), func(r *roadScene) { talks(r); withNPC(r.id, func(n *NPC) { n.Captive = true }) }},
		{"in a fight", ped(func(p *Ped) { p.Combat = true }), talks},
		{"in a fist fight", ped(func(p *Ped) { p.Mel = true }), talks},
		{"shooting", ped(func(p *Ped) { p.Shoot = true }), talks},
		{"aiming", ped(func(p *Ped) { p.Aimg = true }), talks},
		{"fleeing", ped(func(p *Ped) { p.Flee = true }), talks},
		{"cowering", ped(func(p *Ped) { p.Cow = true }), talks},
		{"stunned", ped(func(p *Ped) { p.Stun = true }), talks},
		{"unconscious", ped(func(p *Ped) { p.Down = true }), talks},
		{"dead", ped(func(p *Ped) { p.Dead = true }), talks},
		{"aimed at", func(p *Ped, s *Snapshot) { s.Player.Aim = p.ID }, talks},
		{"in a scenario", ped(func(p *Ped) { p.Scen = true }), talks},
		{"in an interaction", ped(func(*Ped) {}), func(r *roadScene) {
			talks(r)
			registerPackage(r.id, InteractionPackage, 60, 0, false, "none", "", "action")
		}},
		{"in a talk with somebody else", ped(func(*Ped) {}), func(r *roadScene) {
			talks(r)
			registerPackage(r.id, TalkPackage, 50, 0, false, "talk", strings.Repeat("e", 32), "builtin")
		}},
		{"in a planned ride", ped(func(*Ped) {}), func(r *roadScene) {
			talks(r)
			key := npcSnapshot(r.id).Key
			rideMu.Lock()
			rides[key] = &Ride{Key: key, Driver: r.id, Passenger: "player", State: "coming"}
			rideMu.Unlock()
			r.t.Cleanup(func() {
				rideMu.Lock()
				delete(rides, key)
				rideMu.Unlock()
			})
		}},
		{"never talked to", ped(func(*Ped) {}), func(*roadScene) {}},
		{"talked to 11 minutes ago", ped(func(*Ped) {}), func(r *roadScene) { r.talked(11 * time.Minute) }},
		{"the player is wanted", func(_ *Ped, s *Snapshot) { s.Player.Wanted = 1 }, talks},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := onRoad(t, fmt.Sprintf("e5%02x", i), c.change)
			c.then(r)
			r.at(0, 2, 8)
			r.leftAlone("WAIT-15")
		})
	}
}

func Test_WAIT_16_NowhereToGo(t *testing.T) {
	for i, spot := range []string{`{"ok":false}`, `{"ok":true,"x":44,"y":0,"z":1,"int":0}`, `{"ok":true,"x":30,"y":4,"z":1,"int":7}`} {
		t.Run(spot, func(t *testing.T) {
			r := passerBy(t, fmt.Sprintf("e16%x", i), func(*Ped, *Snapshot) {})
			r.g.mu.Lock()
			r.g.spot = spot
			r.g.mu.Unlock()
			r.at(0, 2)
			eventually(t, "WAIT-16: the game was asked for a spot", 2*time.Second, func() bool { return len(r.sent("PEDSAFE")) > 0 })
			r.sentOff("WAIT-16", 0)
		})
	}
	t.Run("off the road", func(t *testing.T) {
		r := passerBy(t, "e164", func(p *Ped, _ *Snapshot) { p.Foot = "grass" })
		r.at(0, 2, 8)
		r.leftAlone("WAIT-16, off the road")
	})
	for i, c := range []struct {
		name   string
		change func(later *Snapshot)
	}{
		{"walks on", func(later *Snapshot) { later.Peds[0].X += 2 }},
		{"the player is wanted by then", func(later *Snapshot) { later.Player.Wanted = 1 }},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := passerBy(t, fmt.Sprintf("e17%x", i), func(*Ped, *Snapshot) {})
			r.at(0)
			due := *r.s
			due.At = r.from.Add(2 * time.Second)
			later := due
			later.Peds = slices.Clone(r.s.Peds)
			c.change(&later)
			setWorld(&later)
			detectEvents(r.s, &due)
			eventually(t, "WAIT-16: the game was asked for a spot", 2*time.Second, func() bool { return len(r.sent("PEDSAFE")) > 0 })
			r.sentOff("WAIT-16", 0)
		})
	}
}
