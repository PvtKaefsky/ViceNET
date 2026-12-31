package main

import (
	"math"
	"regexp"
	"strings"
	"sync"
	"time"
)

// A waypoint ViceNet sets by itself (someone texts their location, a meeting, a tracked job) is not the player saying where to drive: it would end a
// cruise, and the driver would be told the player had marked it. Such marks are remembered here for as long as they're the one on the map; whoever
// drives the player leaves them alone.

type autoMark struct {
	x, y float64
	at   time.Time
}

var (
	autoMarkMu sync.Mutex
	autoMarks  []autoMark
)

const autoMarkNear = 30.0

// autoWaypoint: a waypoint the player neither set nor asked for.
func autoWaypoint(x, y, z float64) error {
	autoMarkMu.Lock()
	if len(autoMarks) >= 8 {
		autoMarks = autoMarks[1:]
	}
	autoMarks = append(autoMarks, autoMark{x, y, time.Now()})
	autoMarkMu.Unlock()
	return sendWaypoint(x, y, z)
}

// ownMark: the player's own wish now, the same place or not.
func ownMark(x, y float64) {
	autoMarkMu.Lock()
	defer autoMarkMu.Unlock()
	keep := autoMarks[:0]
	for _, m := range autoMarks {
		if math.Hypot(m.x-x, m.y-y) >= autoMarkNear {
			keep = append(keep, m)
		}
	}
	autoMarks = keep
}

// autoMarkSeen: what's on the map now (on: anything at all). A mark no longer there is forgotten: the same place marked later is the player's.
func autoMarkSeen(x, y float64, on bool) {
	autoMarkMu.Lock()
	defer autoMarkMu.Unlock()
	keep := autoMarks[:0]
	for _, m := range autoMarks {
		if time.Since(m.at) < 5*time.Second || on && math.Hypot(m.x-x, m.y-y) < autoMarkNear {
			keep = append(keep, m)
		}
	}
	autoMarks = keep
}

func isAutoMark(x, y float64) bool {
	autoMarkMu.Lock()
	defer autoMarkMu.Unlock()
	for _, m := range autoMarks {
		if math.Hypot(m.x-x, m.y-y) < autoMarkNear {
			return true
		}
	}
	return false
}

// wishedWaypoint: the waypoint, when it's the player's.
func wishedWaypoint() (x, y, z float64, ok bool) {
	x, y, z, ok = waypointNow()
	return x, y, z, ok && !isAutoMark(x, y)
}

// beingDriven: the player is somebody's passenger in one of ViceNet's rides.
func beingDriven(s *Snapshot) bool {
	if s == nil || !s.Player.Veh || s.Player.Drv {
		return false
	}
	rideMu.Lock()
	defer rideMu.Unlock()
	for _, r := range rides {
		if r.Passenger == "player" && r.State != "arrived" && r.State != "failed" {
			return true
		}
	}
	return false
}

// atThePlace: "at" once, as describeLocation often says it already.
func atThePlace(name string) string {
	if name = strings.TrimSpace(name); name == "" || strings.HasPrefix(strings.ToLower(name), "at ") {
		return name
	}
	return "at " + name
}

// mapMarkRe: "the ping", "the waypoint", "my pin on the map".
var mapMarkRe = regexp.MustCompile(`(?i)^(the |my |your |his |her |their |our |.{1,40}['’]s )?(map |gps )?(ping|pin|waypoint|way point|mark|marker|marked (spot|place|location)|gps|map)( (on|in) (the |my |your |his |her )?(map|gps))?$`)

func isMapMark(place string) bool { return mapMarkRe.MatchString(strings.TrimSpace(place)) }

// markedPlace: what's on the map now, asked for in words: the player's wish, whoever put it there.
func markedPlace() (Place, bool) {
	x, y, z, ok := waypointNow()
	if !ok {
		return Place{}, false
	}
	ownMark(x, y)
	return Place{X: x, Y: y, Z: z, Name: describeLocation(x, y, 0)}, true
}

// rideAskMark: they were told "my ping" with nothing on the map: they say so.
func rideAskMark(n NPC) {
	if r := activeRide(n.Key); r != nil {
		rideSay(r, "("+r.PassName+" wants to go to their mark on the map, but there is none. Tell them to mark it. Short.)", P1Directed)
	}
}
