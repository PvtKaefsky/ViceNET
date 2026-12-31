package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestShopWayStays(t *testing.T) {
	shopWorld(t)
	const name = "Stockyard Speedshop"
	now := time.Now()
	s := snap()
	learn := func() string {
		wayNow, wayLast = nil, nil
		driveInto(s, &now, false)
		learnShopWay(s)
		return fmt.Sprint(shopWays[name])
	}
	crooked := [][3]float64{{-30, 60, 0}, {-10, 95, 0}, {0, 90, 0}}
	first := learn()
	if first == "[]" {
		t.Fatal("not learned")
	}

	shopWays[name] = crooked
	if got := learn(); got != fmt.Sprint(crooked) {
		t.Errorf("written over: %s", got)
	}
	shopWays = nil // after a restart too
	if got := learn(); got != first {
		t.Errorf("read back: %s", got)
	}

	// they couldn't get in: still the way they try, and the next one replaces it, also after a restart; then it stays again
	shopWays[name] = crooked
	r := &Ride{Key: "k", Passenger: "player", DX: 0, DY: 100, State: "garage", DestName: "Stockyard Speedshop (Stockyard), outdoors"}
	_, _, _ = answerWaypoints(t)
	insideShop(r, false)
	if way, _ := shopWay(r); fmt.Sprint(way) != fmt.Sprint(crooked) {
		t.Error("forgotten after one shut gate")
	}
	shopWays = nil
	if got := learn(); got != first || !wayLocked(name) {
		t.Errorf("after a failure: %s", got)
	}

	// a short one gives way to a longer one
	shopWays[name] = [][3]float64{{-9, 90, 0}, {0, 90, 0}}
	if got := learn(); got != first {
		t.Errorf("a short one: %s", got)
	}

	// your word
	for _, c := range []struct{ text, says string }{
		{"/shop", name}, {"/shop forget downtown", "No known shop called"}, {"/shop forget speed", "forgotten"}, {"/shop", "No way into"}, {"/shop forget", "near you"},
	} {
		if say, is := shopCommand(c.text, 0, 0); !is || !strings.Contains(say, c.says) {
			t.Errorf("%s: %q", c.text, say)
		}
	}
	if _, is := shopCommand("take us to the shop", 0, 0); is {
		t.Error("talk")
	}
	if got := learn(); got != first {
		t.Errorf("after forgetting: %s", got)
	}
	if say, _ := shopCommand("/shop forget", 10, 100); !strings.Contains(say, "forgotten") || len(shopWays) != 0 {
		t.Error("the nearest: ", say)
	}
}

func TestShopProvesItself(t *testing.T) {
	shopWorld(t)
	places = []Place{{Name: "Qwick-Fix Autocare - Port Gellhorn", X: 0, Y: 100}}
	r := &Ride{Passenger: "player", DX: 0, DY: 100}
	if _, shop := shopWay(r); shop {
		t.Error("nobody has seen it serve a car")
	}
	now := time.Now()
	s := snap()
	driveInto(s, &now, false)
	learnShopWay(s)
	if way, shop := shopWay(r); !shop || len(way) != 3 {
		t.Error("served there: ", way, shop)
	}
	// beside a sure one that one is meant, however near
	places = append(places, Place{Name: "Pay 'n' Spray - La Perle", X: 20, Y: 110})
	shopWays, wayNow, wayLast = map[string][][3]float64{}, nil, nil
	driveInto(s, &now, false)
	learnShopWay(s)
	if len(shopWays["Pay 'n' Spray - La Perle"]) != 3 || len(shopWays) != 1 {
		t.Error(shopWays)
	}
}

func TestCleanWay(t *testing.T) {
	var w []wayPt
	add := func(x, y, h float64) { w = append(w, wayPt{X: x, Y: y, H: h}) }
	for y := 0.0; y <= 20; y++ {
		add(0, y, 0)
	}
	for y := 19.0; y >= 5; y-- { // past it, and back
		add(0, y, 0)
	}
	for y := 6.0; y <= 15; y++ {
		add(3, y, 0)
	}
	if c := cleanWay(w); wayLen(c) > 13 || c[0].Y > 6 || c[len(c)-1].Y != 15 {
		t.Error(wayLen(c), c[0])
	}
}
