package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeGame struct {
	mu     sync.Mutex
	marker string
	spot   string
	cmds   []string
}

func (g *fakeGame) setMarker(x, y float64) {
	g.mu.Lock()
	g.marker = fmt.Sprintf(`{"active":true,"x":%f,"y":%f}`, x, y)
	g.mu.Unlock()
}

func (g *fakeGame) sent(cmd string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, c := range g.cmds {
		if c == cmd {
			return true
		}
	}
	return false
}

func withFakeGame(t *testing.T, s *Snapshot) *fakeGame {
	t.Helper()
	uiConnected(t)
	prev := currentWorld()
	setWorld(s)
	g := &fakeGame{marker: `{"active":false}`}
	stop, done := make(chan bool), make(chan bool)
	go func() {
		defer close(done)
		tick := time.NewTicker(200 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				worldMu.Lock()
				lastSnapAt, lastGTMove = time.Now(), time.Now()
				worldMu.Unlock()
			case c := <-cmdCh:
				f := strings.Split(c, "\t")
				g.mu.Lock()
				g.cmds = append(g.cmds, strings.Join(f, " "))
				reply := "{}"
				switch f[0] {
				case "WPGET":
					reply = g.marker
				case "PEDSAFE":
					if g.spot != "" {
						reply = g.spot
					}
				case "WAYPOINT":
					reply = `{"ok":true}`
					var x, y, z float64
					if n, _ := fmt.Sscanf(f[2], "%f,%f,%f", &x, &y, &z); n == 3 {
						g.marker = fmt.Sprintf(`{"active":true,"x":%f,"y":%f}`, x, y)
					} else {
						g.marker = `{"active":false}`
					}
				}
				g.mu.Unlock()
				if len(f) > 1 {
					deliverReply(f[1], []byte(reply))
				}
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
		setWorld(prev)
	})
	return g
}

func eventually(t *testing.T, what string, d time.Duration, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("not within " + d.String() + ": " + what)
}

func testPed(digits string, x float64) Ped {
	return Ped{ID: strings.Repeat(digits, 32/len(digits)), X: x, Male: true, Human: true, HP: 200, MK: "ab" + digits}
}

func runBizVisit(t *testing.T, crew []Ped, s *Snapshot, after func()) (WorkEntry, string) {
	t.Helper()
	withFakeGame(t, s)
	old := bizFarFor
	bizFarFor = 100 * time.Millisecond
	loadStaff()
	emp := npcSnapshot(crew[0].ID).Key
	staffMu.Lock()
	oldStaff := staff
	staff.Employees = map[string]*Employee{emp: {Key: emp, Name: "Bea", Status: "active", WorkName: "The Test Bar", Manager: true}}
	staff.WorkLog = nil
	staffMu.Unlock()
	t.Cleanup(func() {
		bizFarFor = old
		staffMu.Lock()
		staff = oldStaff
		staffMu.Unlock()
	})
	ev := &bizEvent{Place: "The Test Bar", Group: "a crew", Stage: "talk"}
	for _, p := range crew {
		ev.IDs = append(ev.IDs, p.ID)
	}
	p := &bizPlan{Place: ev.Place, Day: "test", Pick: bizPick{Group: "a crew", Purpose: "a talk"}, Ev: ev}
	done := make(chan bool)
	go func() { bizRun(p, ev, "test"); close(done) }()
	time.Sleep(2500 * time.Millisecond)
	after()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		t.Fatal("the business visit never ended")
	}
	staffMu.Lock()
	defer staffMu.Unlock()
	if len(staff.WorkLog) == 0 {
		t.Fatal("no work log entry")
	}
	return staff.WorkLog[len(staff.WorkLog)-1], strings.Join(npcSnapshot(emp).Memories, "\n")
}

func Test_EVT_3_CrewLeftBehindIsNotDown(t *testing.T) {
	crew := []Ped{testPed("31", 2), testPed("32", 3), testPed("33", 4)}
	log, mem := runBizVisit(t, crew, snap(crew...), func() {
		away := snap()
		away.Player.X = 400
		setWorld(away)
	})
	if !strings.Contains(log.Text, "You left") || strings.Contains(log.Text+mem, "down") {
		t.Errorf("work log %q, memories %q", log.Text, mem)
	}
}

func Test_EVT_4_CrewDownNearPlayer(t *testing.T) {
	crew := []Ped{testPed("41", 2), testPed("42", 3), testPed("43", 4)}
	log, _ := runBizVisit(t, crew, snap(crew...), func() {
		dead := slices.Clone(crew)
		for i := range dead {
			dead[i].Dead = true
		}
		setWorld(snap(dead[:2]...))
		time.Sleep(2500 * time.Millisecond)
		setWorld(snap(dead[2]))
	})
	if !strings.Contains(log.Text, "all 3 of them are down") {
		t.Errorf("work log %q", log.Text)
	}
}

func startTestRide(t *testing.T, r *Ride) func(func() bool) bool {
	t.Helper()
	r.Started = time.Now()
	done := make(chan bool)
	go func() { runRide(r); close(done) }()
	locked := func(f func() bool) bool {
		rideMu.Lock()
		defer rideMu.Unlock()
		return f()
	}
	t.Cleanup(func() {
		locked(func() bool { r.State = "failed"; return true })
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the ride never ended")
		}
	})
	return locked
}

func Test_EVT_5_OldMarkerDoesNotRedirect(t *testing.T) {
	driver := testPed("51", 0)
	driver.Veh, driver.Drv, driver.Inpv = true, true, true
	observeNPCs(snap(driver))
	s := snap(driver)
	s.Player.Veh = true
	g := withFakeGame(t, s)
	g.setMarker(3000, 3000)
	n := npcSnapshot(driver.ID)
	r := &Ride{Key: n.Key, Driver: driver.ID, Name: n.Name, Passenger: "player", PassName: "you", State: "driving",
		DestName: "the beach", DX: 1000, HasDest: true, asked: true}
	startTestRide(t, r)
	driveTo := func(x int) func() bool {
		return func() bool {
			g.mu.Lock()
			defer g.mu.Unlock()
			for _, c := range g.cmds {
				if strings.HasPrefix(c, "ACT drive_car "+driver.ID) && strings.Contains(c, fmt.Sprintf(" %d.0,", x)) {
					return true
				}
			}
			return false
		}
	}
	eventually(t, "the drive to the beach", 12*time.Second, driveTo(1000))
	time.Sleep(2500 * time.Millisecond)
	if driveTo(3000)() {
		t.Fatal("the old marker redirected the ride")
	}
	g.setMarker(-2000, 500)
	eventually(t, "the drive to the moved marker", 15*time.Second, driveTo(-2000))
}

func Test_EVT_6_WaitingDriverStays(t *testing.T) {
	driver, pass := testPed("61", 0), testPed("62", 90)
	driver.Veh, driver.Drv = true, true
	observeNPCs(snap(driver, pass))
	withFakeGame(t, snap(driver, pass))
	turnMu.Lock()
	oldQ := turnQ
	turnQ = nil
	turnMu.Unlock()
	t.Cleanup(func() {
		turnMu.Lock()
		turnQ = oldQ
		turnMu.Unlock()
	})
	lines := map[*speakReq]bool{}
	n := npcSnapshot(driver.ID)
	r := &Ride{Key: n.Key, Driver: driver.ID, Name: n.Name, Passenger: pass.ID, PassName: "them", State: "coming",
		DestName: "the beach", DX: 1000, HasDest: true, bestD: 90, bestAt: time.Now().Add(-time.Minute)}
	locked := startTestRide(t, r)
	waiting := func() bool { return locked(func() bool { return r.State == "waiting" }) }
	eventually(t, "the driver waits", 5*time.Second, waiting)
	for i := 0; i < 80; i++ {
		time.Sleep(250 * time.Millisecond)
		if !waiting() {
			t.Fatal("the driver left the waiting state")
		}
		turnMu.Lock()
		for _, q := range turnQ {
			if q.key == "ride" {
				lines[q] = true
			}
		}
		turnMu.Unlock()
	}
	if len(lines) != 1 {
		t.Errorf("%d lines said, want 1", len(lines))
	}
}

func Test_EVT_6_DriverWaitsForPlayer(t *testing.T) {
	driver := testPed("63", 110)
	driver.Veh, driver.Drv = true, true
	observeNPCs(snap(driver))
	withFakeGame(t, snap(driver))
	n := npcSnapshot(driver.ID)
	r := &Ride{Key: n.Key, Driver: driver.ID, Name: n.Name, Passenger: "player", PassName: "you", State: "waiting", waitSince: time.Now()}
	locked := startTestRide(t, r)
	time.Sleep(2500 * time.Millisecond)
	if !locked(func() bool { return r.State == "waiting" }) {
		t.Error("the driver gave up 110 m from the player")
	}
}

func Test_EVT_6_DriverComesAfterWalkOff(t *testing.T) {
	driver, pass := testPed("64", 0), testPed("65", 130)
	driver.Veh, driver.Drv = true, true
	observeNPCs(snap(driver, pass))
	withFakeGame(t, snap(driver, pass))
	n := npcSnapshot(driver.ID)
	r := &Ride{Key: n.Key, Driver: driver.ID, Name: n.Name, Passenger: pass.ID, PassName: "them", State: "waiting", waitSince: time.Now(),
		bestD: 90, bestAt: time.Now().Add(-time.Minute)}
	locked := startTestRide(t, r)
	coming := func() bool { return locked(func() bool { return r.State == "coming" }) }
	eventually(t, "the driver comes closer", 5*time.Second, coming)
	pass.X = 115
	setWorld(snap(driver, pass))
	time.Sleep(2500 * time.Millisecond)
	if !coming() {
		t.Error("the driver stopped 115 m away, timed from the first approach")
	}
}

func Test_EVT_7_VisitToRemovedPersonEnds(t *testing.T) {
	visitor, target := testPed("71", 60), testPed("72", 90)
	observeNPCs(snap(visitor, target))
	withFakeGame(t, snap(visitor))
	old := visitGoneFor
	visitGoneFor = 2 * time.Second
	t.Cleanup(func() { visitGoneFor = old })
	n := npcSnapshot(visitor.ID)
	v := &Visit{Key: n.Key, Name: n.Name, Target: target.ID, TargetName: "them", Ent: n.ID, State: "walking", Started: time.Now(), prepped: true}
	visitMu.Lock()
	visits[n.Key] = v
	visitMu.Unlock()
	go runVisit(v)
	eventually(t, "the end of the visit", 8*time.Second, func() bool {
		visitMu.Lock()
		defer visitMu.Unlock()
		return v.State == "failed"
	})
	if out, err := startVisit(n, "player", false, "test"); err != nil || strings.Contains(out, "already") {
		t.Errorf("a new visit: %q, %v", out, err)
	}
	visitMu.Lock()
	visits[n.Key].cancel = true
	visitMu.Unlock()
	eventually(t, "the end of the new visit", 8*time.Second, func() bool {
		visitMu.Lock()
		defer visitMu.Unlock()
		return visits[n.Key].State == "failed"
	})
}

func Test_EVT_7_VisitTargetSeenAgain(t *testing.T) {
	target := testPed("73", 90)
	v := &Visit{Target: target.ID, goneSince: time.Now().Add(-time.Hour), goneCheck: time.Now()}
	if visitTargetGone(v, snap(target)) || !v.goneSince.IsZero() {
		t.Error("a target in sight counts as gone")
	}
	if visitTargetGone(v, snap()) {
		t.Error("a target out of sight for a moment counts as gone")
	}
	if v.goneSince = time.Now().Add(-6 * time.Minute); !visitTargetGone(v, snap()) {
		t.Error("a target gone for six minutes does not end the visit")
	}
	v.goneSince, v.goneCheck = time.Now().Add(-6*time.Minute), time.Now().Add(-6*time.Minute)
	if visitTargetGone(v, snap()) {
		t.Error("six minutes with the game paused end the visit")
	}
	if v.Target = "player"; visitTargetGone(v, snap()) {
		t.Error("a visit to the player ends as one to a removed person")
	}
}

func Test_EVT_15_VisitorAnswersGroupLine(t *testing.T) {
	p := testPed("76", 20)
	observeNPCs(snap(p))
	n := npcSnapshot(p.ID)
	visitMu.Lock()
	visits[n.Key] = &Visit{Key: n.Key, Name: n.Name, Target: "player", Ent: n.ID, State: "walking", Started: time.Now()}
	visitMu.Unlock()
	t.Cleanup(func() {
		visitMu.Lock()
		delete(visits, n.Key)
		visitMu.Unlock()
	})
	for trigger, held := range map[string]bool{
		playerName() + ` says to all of you (the whole group: Ann, Bob): "ready?". Answer for yourself; the others hear it too.`:          false,
		"(" + playerName() + ` says to the whole group (Ann, Bob): "ready?". It was said to you too: answer briefly, in your own words.)`: false,
		"(" + playerName() + ` says to Ann, Bob (you among them): "ready?". It was said to you too: answer briefly, in your own words.)`:  false,
		playerName() + ` says to you: "ready?"`: false,
		`(You notice someone nearby.)`:          true,
	} {
		if got := visitorHolding(p.ID, trigger); got != held {
			t.Errorf("%s: held %v, want %v", trigger, got, held)
		}
	}
}

func Test_EVT_8_NoSeatReleased(t *testing.T) {
	p := testPed("81", 5)
	observeNPCs(snap(p))
	s := snap(p)
	s.Player.Veh = true
	key := npcSnapshot(p.ID).Key
	for name, end := range map[string]func(){
		"no second car": func() {
			ofMu.Lock()
			ofPending[key] = time.Now()
			ofMu.Unlock()
			assignOverflow()
		},
		"the player got out": func() {
			setWorld(snap(p))
			ofMu.Lock()
			ofPending[key] = time.Now()
			ofMu.Unlock()
			assignOverflow()
		},
		"asked to do something else": func() {
			ofMu.Lock()
			ofActive = append(ofActive, &overflowRun{driver: key})
			ofMu.Unlock()
			forgetOverflow(key)
		},
	} {
		t.Run(name, func(t *testing.T) {
			g := withFakeGame(t, s)
			ofHold(p.ID)
			if !hasPackage(p.ID, BusyPackage) {
				t.Fatal("not busy to begin with")
			}
			end()
			if hasPackage(p.ID, BusyPackage) {
				t.Error("still busy in the companion program")
			}
			eventually(t, "the release in the plugin", time.Second, func() bool {
				return g.sent("OFCAR "+p.ID+" 0") && g.sent("ACT unbusy "+p.ID+" "+noID+" ")
			})
		})
	}
}

func Test_EVT_9_ErrandTime(t *testing.T) {
	p := testPed("91", 5)
	observeNPCs(snap(p))
	withFakeGame(t, snap(p))
	for in, want := range map[string]string{
		"20 minutes": "2:20 PM", "5 minutes": "2:05 PM", "in 20 minutes": "2:20 PM", "2 hours": "4:00 PM", "an hour": "3:00 PM",
		"9 pm": "9:00 PM", "9:30 pm": "9:30 PM", "at 9 pm": "9:00 PM", "": "2:30 PM", "whenever": "2:30 PM",
	} {
		localUntil(npcSnapshot(p.ID), in)
		markDismissed(p.ID)
		mem := npcSnapshot(p.ID).Memories
		if got := mem[len(mem)-1]; !strings.HasSuffix(got, "done at "+want+".") {
			t.Errorf("%q: %q, want %s", in, got, want)
		}
	}
	time.Sleep(100 * time.Millisecond)
	markDismissed(p.ID)
}

func Test_EVT_10_CallAndMutterNotToPlayer(t *testing.T) {
	var line atomic.Value
	line.Store("")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"content":` + jsonQuote(line.Load().(string)) + `}}]}`))
	}))
	defer srv.Close()
	base := C()
	oldBase := ""
	updateConfig(func(c *Config) {
		roles := map[string]Role{}
		for k := range c.Roles {
			roles[k] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}}
		}
		c.Roles = roles
		c.EmoteVerify = false
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				oldBase, c.Providers[i].BaseURL = c.Providers[i].BaseURL, srv.URL+"/v1"
			}
		}
	})
	t.Cleanup(func() {
		updateConfig(func(c *Config) {
			*c = base
			for i := range c.Providers {
				if c.Providers[i].ID == "lmstudio" {
					c.Providers[i].BaseURL = oldBase
				}
			}
		})
	})
	for _, phone := range []bool{true, false, true} {
		p := testPed(map[bool]string{true: "a1", false: "a2"}[phone], 5)
		p.Follower = true
		line.Store(map[bool]string{true: "Yeah, see you on Tuesday.", false: "Smells like rain again."}[phone])
		observeNPCs(snap(p))
		withFakeGame(t, snap(p))
		withNPC(p.ID, func(n *NPC) { n.History = nil })
		turnMu.Lock()
		turnQ = nil
		turnMu.Unlock()
		companionAside(p.ID, phone)
		turnMu.Lock()
		if len(turnQ) != 1 {
			t.Fatalf("%d lines asked for", len(turnQ))
		}
		req := turnQ[0]
		turnQ = nil
		turnMu.Unlock()
		had := len(dialogueLog())
		req.run(&SpeechTurn{Merged: 1})
		var said []DLine
		for _, l := range dialogueLog()[had:] {
			if l.SpeakerID == p.ID {
				said = append(said, l)
			}
		}
		if len(said) == 0 {
			t.Fatalf("phone %v: nothing said", phone)
		}
		for _, l := range said {
			if l.TargetID == "player" || l.Target == playerName() {
				t.Errorf("phone %v: %q recorded as said to the player", phone, l.Text)
			}
		}
	}
}

func Test_EVT_11_SecondAttack(t *testing.T) {
	count := func(id string) int {
		evMu.Lock()
		defer evMu.Unlock()
		n := 0
		for _, e := range events {
			if e.Kind == "assault" && len(e.Actors) > 1 && e.Actors[1] == id {
				n++
			}
		}
		return n
	}
	hit := func(p Ped, from, to int) {
		a, b := p, p
		a.HP, b.HP, b.Dmg = from, to, true
		a.Dmg = from < 200
		observeNPCs(snap(b))
		detectEvents(snap(a), snap(b))
	}
	for digits, want := range map[string]int{"b1": 2, "b2": 1} {
		p := testPed(digits, 5)
		p.Prot = true
		hit(p, 200, 180)
		hit(p, 180, 170)
		if n := count(p.ID); n != 1 {
			t.Fatalf("%d attacks after the first hits", n)
		}
		dmgSeen[p.ID] = time.Now().Add(-90 * time.Second)
		evMu.Lock()
		if at, ok := cooldowns["dmg-"+p.ID]; ok {
			cooldowns["dmg-"+p.ID] = at.Add(-90 * time.Second)
		}
		evMu.Unlock()
		if want == 2 {
			hit(p, 170, 150)
		} else {
			hit(p, 170, 170)
		}
		if n := count(p.ID); n != want {
			t.Errorf("%d attacks recorded, want %d", n, want)
		}
	}
}
