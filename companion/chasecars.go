package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// What's after the car in a chase: a helicopter, a roadblock ahead, police cars on the tail. ViceNet.asi lists the emergency
// vehicles and helicopters it can find within 350 m while you're wanted and in a vehicle ("pol", getaway.h); how far the game's own list of
// nearby vehicles reaches is not verified, so nothing found is never told as "no helicopter".

type PolVeh struct {
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Z    float64 `json:"z"`
	Sp   float64 `json:"sp"`
	Heli bool    `json:"heli"`
}

type chaseFacts struct {
	Heli  bool
	Block float64 // m to the roadblock ahead, 0 none
	Tail  int
}

// chaseSees: from the vehicles listed. Two or more standing close together, ahead and in line with the car: a roadblock.
func chaseSees(s *Snapshot) (f chaseFacts) {
	pl := s.Player
	if pl.Wanted == 0 || !pl.Veh {
		return
	}
	var ahead []PolVeh
	for _, v := range s.Pol {
		d := math.Hypot(v.X-pl.X, v.Y-pl.Y)
		if v.Heli {
			f.Heli = f.Heli || v.Z > pl.Z+8 && d < 250
			continue
		}
		dir := directionFrom(pl.X, pl.Y, pl.H, v.X, v.Y)
		switch {
		case v.Sp < 1 && d > 25 && dir == "in front":
			ahead = append(ahead, v)
		case v.Sp > 3 && d < 80 && dir == "behind":
			f.Tail++
		}
	}
	for i, a := range ahead {
		for _, b := range ahead[i+1:] {
			if math.Hypot(a.X-b.X, a.Y-b.Y) < 20 {
				if d := math.Hypot(a.X-pl.X, a.Y-pl.Y); f.Block == 0 || d < f.Block {
					f.Block = d
				}
			}
		}
	}
	return
}

func (f chaseFacts) text() string {
	var out []string
	if f.Block > 0 {
		out = append(out, fmt.Sprintf("a police ROADBLOCK is ahead, about %.0f m away", math.Max(10, math.Round(f.Block/10)*10)))
	}
	if f.Heli {
		out = append(out, "a HELICOPTER is on you, overhead")
	}
	if f.Tail > 0 {
		out = append(out, fmt.Sprintf("%d police car%s right behind you", f.Tail, plural(f.Tail)))
	}
	return strings.Join(out, "; ")
}

var ( // events.go's own goroutine only
	ccHeli  bool // said this chase
	ccBlock time.Time
)

// watchChase runs with every snapshot (events.go): the first sight of a helicopter in a chase, or of a roadblock (once in 45 s), is called out by who
// drives you, or a companion in the car. Not by the game's own partner: she has lines of her own for it.
func watchChase(s *Snapshot) {
	if s.Player.Wanted == 0 {
		ccHeli, ccBlock = false, time.Time{}
		return
	}
	f := chaseSees(s)
	what := ""
	switch {
	case f.Block > 0 && time.Since(ccBlock) > 45*time.Second:
		ccBlock = time.Now()
		what = fmt.Sprintf("There's a police roadblock ahead, about %.0f m away", math.Max(10, math.Round(f.Block/10)*10))
	case f.Heli && !ccHeli:
		ccHeli = true
		what = "There's a helicopter on you now, overhead"
	default:
		return
	}
	docWrite("wanted", what)
	id, drives := "", false
	for _, p := range s.Peds {
		if p.Prot || p.Dead || !p.Inpv || !(p.Follower || p.Guard) {
			continue
		}
		if id == "" || p.Drv {
			id, drives = p.ID, p.Drv
		}
	}
	if id == "" {
		return
	}
	trig := "(" + what + ". Call it out to " + playerName() + " right now, a few words" + map[bool]string{true: ": you're the one driving.)", false: ".)"}[drives]
	speakIfAwake(s, id, trig)
}
