package main

import "time"

// rideCalledOff reports whether something other than the ride's own course ended it, such as an order to get out.
func rideCalledOff(r *Ride) bool {
	rideMu.Lock()
	defer rideMu.Unlock()
	return r.State == "failed" && !r.ended
}

// whileRideOn runs say, which writes and speaks a line of the ride r in the turn t. A ride called off before say
// starts drops the line, and one called off while the line is written cancels the turn.
func whileRideOn(r *Ride, t *SpeechTurn, say func()) {
	if rideCalledOff(r) {
		return
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		for !rideCalledOff(r) {
			select {
			case <-done:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
		t.cancelled.Store(true)
	}()
	say()
}
