package main

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// "Park somewhere", the order lost in the menu's pause, and 45 km/h for minutes.
func TestStopLost(t *testing.T) {
	run := func(secs int, v func(i int) float64) (again int) {
		r, at := &Ride{}, time.Now()
		for i := 0; i < secs; i++ {
			if stopLost(r, v(i), at.Add(time.Duration(i)*time.Second)) {
				again++
			}
		}
		return
	}
	if n := run(4, func(int) float64 { return 12.5 }); n != 0 {
		t.Errorf("too soon: %d", n)
	}
	if n := run(5, func(int) float64 { return 12.5 }); n != 1 {
		t.Errorf("lost: %d", n)
	}
	if n := run(300, func(int) float64 { return 12.5 }); n != 5 {
		t.Errorf("no end to it: %d", n)
	}
	if n := run(60, func(i int) float64 { return max(5, 35-3*float64(i)) }); n != 0 { // slows down from 126 km/h, then looks for a place
		t.Errorf("slowing down: %d", n)
	}
	if n := run(60, func(int) float64 { return 5 }); n != 0 {
		t.Errorf("looking for a place: %d", n)
	}
}

// the ride itself: told again, and not while they cruise
func TestStopToldAgain(t *testing.T) {
	r, s, d, _, next := getawayRide(t, "stay")
	next()
	s.Player.Speed = 12.5
	r.rollSince, r.rollFrom = time.Now().Add(-5*time.Second), 12.5
	if rideLoose(r, s, d, true) || next() != "park stay" {
		t.Error("told to stop, drives on")
	}
	if rideLoose(r, s, d, true) || next() != "" {
		t.Error("told twice at once")
	}
	r.State, r.lastCmd = "cruising", time.Now()
	r.rollSince = time.Now().Add(-5 * time.Second)
	if rideLoose(r, s, d, true) || next() != "" {
		t.Error("cruising")
	}
}

// answerMarks: the game's side of WPGET, once `open` is closed (paused until then). The orders for the driver, in order.
func answerMarks(t *testing.T, id string, open chan struct{}, x, y float64) func() []string {
	var mu sync.Mutex
	var got []string
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	go func() {
		for {
			select {
			case <-stop:
				return
			case c := <-cmdCh:
				f := strings.Split(strings.TrimSpace(c), "\t")
				switch {
				case f[0] == "WPGET" && len(f) > 1:
					go func(req string) {
						select {
						case <-open:
							deliverReply(req, []byte(fmt.Sprintf(`{"Active":true,"X":%.1f,"Y":%.1f,"Z":0}`, x, y)))
						case <-stop:
						}
					}(f[1])
				case f[0] == "ACT" && len(f) >= 4 && f[2] == id && f[1] != "keep":
					mu.Lock()
					got = append(got, strings.TrimSpace(f[1]+" "+strings.Join(f[4:], " ")))
					mu.Unlock()
				}
			}
		}
	}()
	return func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(got) }
}

// the menu pauses the game right at "Park somewhere", with the ride's own second waiting for the map as "cruising".
func TestStopGoesBeforeTheMap(t *testing.T) {
	r, s, d, n, next := getawayRide(t, "cruising")
	next()
	open := make(chan struct{})
	orders := answerMarks(t, d.ID, open, 500, 500)
	r.lastCmd, r.seenWp, r.wpX, r.wpY = time.Now(), true, 500, 500
	loose := make(chan bool)
	go func() { loose <- rideLoose(r, s, d, true) }()
	time.Sleep(100 * time.Millisecond) // it asks the map
	at := time.Now()
	rideMode(n, "stay")
	if took := time.Since(at); took > 500*time.Millisecond {
		t.Errorf("the order waited %v for the map", took)
	}
	time.Sleep(100 * time.Millisecond)
	if o := orders(); !slices.Equal(o, []string{"park stay"}) {
		t.Errorf("before the game answers: %v", o)
	}
	close(open) // the game goes on
	<-loose
	for i := 0; i < 40 && func() bool { rideMu.Lock(); defer rideMu.Unlock(); return r.markAsk > 0 }(); i++ {
		time.Sleep(25 * time.Millisecond)
	}
	rideLoose(r, s, d, true)
	time.Sleep(100 * time.Millisecond)
	if o := orders(); !slices.Equal(o, []string{"park stay"}) {
		t.Errorf("told to stop, and then: %v", o)
	}
	if r.State != "stay" || !r.seenWp || r.wpX != 500 {
		t.Errorf("the mark there was: %v %v %v", r.State, r.seenWp, r.wpX)
	}
}
