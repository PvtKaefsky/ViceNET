package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func shopWorld(t *testing.T) {
	t.Helper()
	oldDir, oldPlaces, oldNow, oldWays := baseDir, places, carNow, shopWays
	baseDir, shopWays, wayNow, wayLast, shopServed = t.TempDir(), nil, nil, nil, time.Time{}
	places = []Place{
		{Name: "Stockyard Speedshop", X: 0, Y: 100}, {Name: "Pay 'n' Spray - Stockyard", X: 300, Y: 0},
		{Name: "Pay 'n' Spray - Downtown", X: 900, Y: 0}, {Name: "Ledford Motorcycle Workshop", X: 5, Y: 5}, {Name: "Spray Tan Bar", X: 1, Y: 1},
	}
	t.Cleanup(func() {
		baseDir, places, carNow, shopWays, wayNow, wayLast, shopServed = oldDir, oldPlaces, oldNow, oldWays, nil, nil, time.Time{}
	})
}

func TestShopAsked(t *testing.T) {
	for said, want := range map[string]string{
		"Drive to a paint n spray": "pay 'n' spray", "take us to the pay 'n' spray": "pay 'n' spray", "Pay and Spray, now": "pay 'n' spray", "get this car resprayed": "pay 'n' spray",
		"fix the car": "mechanic", "Get my ride fixed": "mechanic", "take it to a mechanic": "mechanic", "let's hit a repair shop": "mechanic", "find a body shop": "mechanic",
		"don't fix the car": "", "Drive to my ping": "", "fix your face": "", "Floor it": "", "go to the coffee shop": "", "": "",
	} {
		if got := shopAsked(said); got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
	said := "Drive to a paint n spray"
	if shopRide(said, "Aight.", "SetRideDestination", "Stockyard Speedshop") != "pay 'n' spray" || shopRide(said, "Aight.", "NONE", "") != "pay 'n' spray" {
		t.Error("the shop two blocks off")
	}
	if shopRide(said, "Aight.", "SetRideDestination", "Pay 'n' Spray - Downtown") != "" || shopRide(said, "Aight.", "PullOver", "") != "" || shopRide(said, "No way, man.", "NONE", "") != "" ||
		shopRide("take me to Stockyard Speedshop", "Aight.", "SetRideDestination", "Stockyard Speedshop") != "" {
		t.Error("left alone")
	}
}

func TestShopPlaces(t *testing.T) {
	shopWorld(t)
	before := currentWorld()
	s := snap()
	s.Player.X, s.Player.Y = 0, 0
	setWorld(s)
	defer setWorld(before)
	for q, want := range map[string]string{"pay 'n' spray": "Pay 'n' Spray - Stockyard", "the nearest paint n spray": "Pay 'n' Spray - Stockyard", "mechanic": "Stockyard Speedshop",
		"Pay 'n' Spray - Downtown": "Pay 'n' Spray - Downtown", "Stockyard Speedshop": "Stockyard Speedshop"} {
		if p, ok := resolvePlace(q, ""); !ok || p.Name != want {
			t.Errorf("%q: %q, want %q", q, p.Name, want)
		}
	}
}

// driveIn: north along the street, then a right turn into the shop; the service begins there.
func driveInto(s *Snapshot, now *time.Time, reverse bool) {
	carNow = func() time.Time { return *now }
	s.Player.Veh, s.Player.Drv, s.Player.Speed = true, true, 5
	step := func(x, y, h float64) {
		s.Player.X, s.Player.Y, s.Player.H = x, y, h
		if reverse {
			s.Player.H = math.Mod(h+180, 360)
		}
		*now = now.Add(250 * time.Millisecond)
		noteWay(s)
	}
	for y := 40.0; y <= 90; y += 1.25 {
		step(-20, y, 0)
	}
	for x := -19.0; x <= 0; x += 1.25 {
		step(x, 90, 270) // east
	}
}

func TestLearnShopWay(t *testing.T) {
	shopWorld(t)
	now := time.Now()
	s := snap()
	driveInto(s, &now, false)
	learnShopWay(s)
	w := shopWays["Stockyard Speedshop"]
	if len(w) != 3 || math.Hypot(w[1][0]+20, w[1][1]-90) > 1.5 || w[2][0] < -1.5 || w[0][1] > 75 {
		t.Fatalf("%v", w)
	}
	if b, err := os.ReadFile(filepath.Join(baseDir, "workshop_doors.json")); err != nil || !strings.Contains(string(b), "Speedshop") {
		t.Error(err, string(b))
	}
	shopWays = nil // read back
	if way, shop := shopWay(&Ride{Passenger: "player", DX: 0, DY: 100}); !shop || len(way) != 3 {
		t.Error(way, shop)
	}
	if way, shop := shopWay(&Ride{Passenger: "player", DX: 300, DY: 0}); !shop || way != nil {
		t.Error("not known yet", way, shop)
	}
	if _, shop := shopWay(&Ride{Passenger: "player", DX: 600, DY: 0}); shop {
		t.Error("no shop")
	}

	// the shop's scene sets the car down 20 m off: the way before it counts
	shopWays, wayNow, wayLast = map[string][][3]float64{}, nil, nil
	driveInto(s, &now, false)
	s.Player.X, s.Player.Y, s.Player.Speed = 2, 108, 0
	now = now.Add(250 * time.Millisecond)
	noteWay(s)
	learnShopWay(s)
	if w := shopWays["Stockyard Speedshop"]; len(w) != 3 {
		t.Errorf("after the scene: %v", w)
	}

	for what, f := range map[string]func(){
		"backwards": func() { driveInto(s, &now, true) },
		"somebody else at the wheel": func() {
			driveInto(s, &now, false)
			s.Player.Drv = false
		},
		"a motorbike": func() {
			driveInto(s, &now, false)
			c := 8
			s.Player.VInfo = &VehInfo{Cls: &c}
		},
		"a trainer, far from any shop": func() {
			driveInto(s, &now, false)
			places = nil
		},
	} {
		shopWays, wayNow, wayLast = map[string][][3]float64{}, nil, nil
		keep := places
		s.Player.VInfo = nil
		f()
		learnShopWay(s)
		if len(shopWays) != 0 {
			t.Errorf("%s: %v", what, shopWays)
		}
		places = keep
	}
}

func TestGoingIn(t *testing.T) {
	shopWorld(t)
	d := Ped{ID: "ws-neil", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: -20, Y: 60}
	s := wheelWorld(t, d, true)
	n := wheelNPC(d.ID, true)
	r := &Ride{Key: n.Key, Driver: d.ID, Name: n.Name, Passenger: "player", PassName: "V", State: "driving", DestName: "Stockyard Speedshop", DX: 0, DY: 100, HasDest: true, Own: true, Started: time.Now()}
	rideMu.Lock()
	rides[n.Key] = r
	rideMu.Unlock()
	_, _, orders := answerWaypoints(t)
	got := func(want string) {
		t.Helper()
		for i := 0; i < 40; i++ {
			if strings.Contains(strings.Join(orders(), "|"), want) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Errorf("no %q in %q", want, orders())
	}
	way := [][3]float64{{-20, 60, 0}, {-20, 90, 0}, {0, 90, 0}}
	startGoingIn(r, way, d.X, d.Y)
	if r.State != "garage" || r.in.next != 1 {
		t.Fatal(r.State, r.in)
	}
	rideGarage(r, d, true)
	got("drive_in ws-neil " + noID + " -20.0,90.0,0.0,5")
	d.Y = 88
	rideGarage(r, d, true)
	got("0.7,90.0,0.0,3")
	d.X, d.Y = -2, 90 // the tail is still outside
	rideGarage(r, d, true)
	if r.State != "garage" {
		t.Error("stopped short:", r.State)
	}
	d.X = -0.5
	rideGarage(r, d, true)
	got("park ws-neil " + noID + " here")
	if r.State != "stay" || r.in != nil {
		t.Error(r.State)
	}

	// the gate stays shut
	startGoingIn(r, way, -20, 60)
	d.X, d.Y = -20, 70
	rideGarage(r, d, true)
	r.in.gain = time.Now().Add(-13 * time.Second)
	rideGarage(r, d, true)
	if r.State != "stay" {
		t.Error("shut:", r.State)
	}
	// you get out on the way in
	startGoingIn(r, way, -20, 60)
	if !rideGarage(r, d, false) || r.State != "arrived" {
		t.Error("out:", r.State)
	}
	got("park ws-neil " + noID + " out")

	// the wheel: asked for, or yes to the offer
	r.State = "stay"
	if wheelWanted(n.Key, "Yeah, do it") || !wheelWanted(n.Key, "Let me take the wheel") || wheelWanted(n.Key, "don't let me drive") {
		t.Error("wanted, no offer")
	}
	rideMu.Lock()
	wheelOffered[n.Key] = time.Now()
	rideMu.Unlock()
	if !wheelWanted(n.Key, "Yeah, do it") || wheelWanted(n.Key, "What's that smell?") {
		t.Error("wanted, offered")
	}
	s.Player.Speed = 0
	setWorld(s)
	if giveWheel(n) == "" {
		t.Error("give")
	}
	got("give_wheel ws-neil")
	if wheelWanted(n.Key, "Yeah") {
		t.Error("the offer is used up")
	}
}
