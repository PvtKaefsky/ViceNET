package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// "Drive to a paint n spray": whoever drives you takes the car inside.
//   - "paint n spray", "get the car fixed", "a mechanic": the nearest one (placeKinds);
//   - the way in is learned: the last metres you drove before a repair or a respray, one per shop (workshop_doors.json), and stays so (shoplock.go).
//     The game's data has no gate;
//   - on arrival they follow that line at a walking pace and stop where you did. Nothing known yet: they stop outside and say so;
//   - the repair, the price and the menu stay the game's. Nothing after a while: they offer you the wheel (GiveWheel). Never by itself: moving you with
//     the shop's menu open would break it.

const repairShops = `pay .{0,2}n.{0,2} ?spray|stockyard speedshop|capri classic|coastal auto care|euroform automotive|lowballers customs|mud club auto repair|one-eyed willie.?s auto shop|rideout customs|vice auto customs|vice vinyl|wasteland off-road|whisler motorsport`

var (
	sprayNameRe  = regexp.MustCompile(`(?i)\bpay .{0,2}n.{0,2} ?spray\b`)
	repairNameRe = regexp.MustCompile(`(?i)\b(` + repairShops + `)\b`)
	notAShopRe   = regexp.MustCompile(`(?i)abandoned|motorcycle`)
	spraySaidRe  = regexp.MustCompile(`(?i)\b(pay|paint|spray)(ing)? ?(and|&|.?n.?) ?.?sprays?\b|\b(re)?spray shops?\b`)
	repairSaidRe = regexp.MustCompile(`(?i)\b((car )?mechanics?( shop)?|(car|auto|vehicle|body|mod) ?(repair )?(work)?shops?|(car|auto) repairs?|repair (work)?shops?|workshops?)\b`)
	fixSaidRe    = regexp.MustCompile(`(?i)\b(fix|repair|patch|respray|repaint) (up )?(the|my|our|this|that) (damn |fuckin'? |fucking )?(car|ride|whip|truck|van|thing|vehicle)\b|\b(the|my|our|this|that) (damn |fuckin'? |fucking )?(car|ride|whip|truck|van|thing|vehicle) (fixed|repaired|patched|resprayed|repainted)\b`)
	respraySaid  = regexp.MustCompile(`(?i)\bre(spray|paint)`)
)

var nearest = regexp.MustCompile(`(?i)\b(the|a|an|any|some|closest|nearest|near(by)?|close|here|around|from|to|us|me)\b`)

var carNow = time.Now // tests set the clock

// placeKinds: kinds of place people ask for that the map calls by other names.
var placeKinds = []struct{ said, name, not *regexp.Regexp }{
	{spraySaidRe, sprayNameRe, notAShopRe},
	{repairSaidRe, repairNameRe, notAShopRe},
}

// kindPlace: the nearest place of the kind named in the text. whole: the text must be nothing but the kind ("the closest
// mechanic"), so a place asked for by its own name is never swapped for a nearer one.
func kindPlace(text string, whole bool, s *Snapshot) (Place, bool) {
	if s == nil {
		return Place{}, false
	}
	for _, k := range placeKinds {
		m := k.said.FindString(text)
		if m == "" || whole && strings.Trim(nearest.ReplaceAllString(k.said.ReplaceAllString(text, ""), ""), " .,!?") != "" {
			continue
		}
		for _, sure := range []bool{true, false} { // one the map isn't sure about only when there's no other
			var best Place
			bd := math.MaxFloat64
			for _, p := range places {
				if !k.name.MatchString(p.Name) || k.not.MatchString(p.Name) || strings.Contains(p.Flags, "closed") || strings.Contains(p.Flags, "demolished") ||
					sure && (strings.Contains(p.Flags, "unconfirmed") || strings.Contains(p.Flags, "may-not-exist")) {
					continue
				}
				if d := math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y); d < bd {
					best, bd = p, d
				}
			}
			if best.Name != "" {
				return best, true
			}
		}
	}
	return Place{}, false
}

// shopAsked: the kind of shop the player's line asks for, "" for none.
func shopAsked(said string) string {
	switch {
	case said == "" || askNotRe.MatchString(said):
		return ""
	case spraySaidRe.MatchString(said) || fixSaidRe.MatchString(said) && respraySaid.MatchString(said):
		return "pay 'n' spray"
	case repairSaidRe.MatchString(said) || fixSaidRe.MatchString(said):
		return "mechanic"
	}
	return ""
}

// shopRide: the place for a SetRideDestination after such a line: the AI's own when it is such a shop, else the kind. "" when it isn't about one.
func shopRide(said, reply, action, place string) string {
	kind := shopAsked(said)
	if kind == "" || soundsLikeDecline(reply) || wheelNoRe.MatchString(reply) {
		return ""
	}
	switch a := strings.ToLower(strings.TrimSpace(action)); a {
	case "", "none":
	case "setridedestination":
		name := repairNameRe
		if kind != "mechanic" {
			name = sprayNameRe
		}
		if name.MatchString(place) {
			return ""
		}
	default:
		return ""
	}
	return kind
}

// ---------------------------------------------------------------- the way in

type wayPt struct {
	X, Y, Z, H float64
	at         time.Time
}

var (
	wayMu           sync.Mutex
	wayNow, wayLast []wayPt // where you've just driven; wayLast: before the car was last set down elsewhere (the shop's own scene)
	shopWays        map[string][][3]float64
	shopServed      time.Time // the last repair or respray
)

func shopWaysFile() string { return filepath.Join(baseDir, "workshop_doors.json") }

// loadShopWays: wayMu held.
func loadShopWays() {
	if shopWays != nil {
		return
	}
	shopWays = map[string][][3]float64{}
	if b, err := os.ReadFile(shopWaysFile()); err == nil {
		if json.Unmarshal(b, &shopWays) != nil || shopWays == nil {
			shopWays = map[string][][3]float64{}
		}
	}
}

func wayLen(w []wayPt) float64 {
	l := 0.0
	for i := 1; i < len(w); i++ {
		l += math.Hypot(w[i].X-w[i-1].X, w[i].Y-w[i-1].Y)
	}
	return l
}

// lastMetres: the end of w, m metres of it.
func lastMetres(w []wayPt, m float64) []wayPt {
	l := 0.0
	for i := len(w) - 1; i > 0; i-- {
		if l += math.Hypot(w[i].X-w[i-1].X, w[i].Y-w[i-1].Y); l >= m {
			return w[i-1:]
		}
	}
	return w
}

// noteWay: every look at the game (4 a second), before the repairs are looked at.
func noteWay(s *Snapshot) {
	pl := s.Player
	if !pl.Veh || !pl.Drv {
		return
	}
	p := wayPt{pl.X, pl.Y, pl.Z, pl.H, carNow()}
	wayMu.Lock()
	defer wayMu.Unlock()
	if n := len(wayNow); n > 0 {
		q := wayNow[n-1]
		d := math.Hypot(p.X-q.X, p.Y-q.Y)
		if d < 0.5 {
			wayNow[n-1].at = p.at
			return
		}
		if d > 6+(pl.Speed+8)*math.Min(p.at.Sub(q.at).Seconds(), 1) {
			if wayLen(wayNow) >= 8 {
				wayLast = wayNow
			}
			wayNow = nil
		}
	}
	wayNow = append(wayNow, p)
	if len(wayNow) > 160 {
		wayNow = append([]wayPt(nil), lastMetres(wayNow, 60)...)
		if len(wayNow) > 150 {
			wayNow = wayNow[len(wayNow)-150:]
		}
	}
}

// straighten: the corners of a way, everything within tol of the lines between them.
func straighten(w []wayPt, tol float64) []wayPt {
	if len(w) < 3 {
		return w
	}
	a, b := w[0], w[len(w)-1]
	l := math.Hypot(b.X-a.X, b.Y-a.Y)
	far, at := 0.0, 0
	for i := 1; i < len(w)-1; i++ {
		d := math.Hypot(w[i].X-a.X, w[i].Y-a.Y)
		if l > 0.1 {
			t := math.Max(0, math.Min(1, ((w[i].X-a.X)*(b.X-a.X)+(w[i].Y-a.Y)*(b.Y-a.Y))/(l*l)))
			d = math.Hypot(w[i].X-a.X-t*(b.X-a.X), w[i].Y-a.Y-t*(b.Y-a.Y))
		}
		if d > far {
			far, at = d, i
		}
	}
	if far <= tol {
		return []wayPt{a, b}
	}
	left := straighten(w[:at+1], tol)
	return append(append([]wayPt(nil), left[:len(left)-1]...), straighten(w[at:], tol)...)
}

// shopAt: the repair shop within m metres. wayMu held.
func shopAt(x, y, m float64) (Place, bool) {
	var best Place
	for _, p := range places {
		if d := math.Hypot(p.X-x, p.Y-y); d < m && repairNameRe.MatchString(p.Name) && !notAShopRe.MatchString(p.Name) {
			best, m = p, d
		}
	}
	if best.Name == "" { // shoplock.go: one of the others, once it's known to be one
		if p, ok := maybeShopAt(x, y, m); ok && len(shopWays[p.Name]) > 1 {
			return p, true
		}
	}
	return best, best.Name != ""
}

// learnShopWay: a repair or a respray has just begun. What you drove to get there is the way in.
func learnShopWay(s *Snapshot) {
	pl := s.Player
	wayMu.Lock()
	defer wayMu.Unlock()
	shopServed = time.Now()
	if !pl.Veh || !pl.Drv || pl.VInfo != nil && pl.VInfo.Cls != nil && (*pl.VInfo.Cls == 8 || *pl.VInfo.Cls == 13) {
		return
	}
	w := wayNow
	if wayLen(w) < 8 { // the shop's own scene set the car down: what came before it
		if len(wayLast) == 0 || carNow().Sub(wayLast[len(wayLast)-1].at) > 3*time.Minute {
			return
		}
		w = wayLast
	}
	loadShopWays()
	end := w[len(w)-1]
	if math.Hypot(end.X-pl.X, end.Y-pl.Y) > 25 {
		return
	}
	shop, ok := shopAt(end.X, end.Y, 45)
	if !ok {
		shop, ok = maybeShopAt(end.X, end.Y, 45) // it has just served you
	}
	if !ok {
		return // a gas station, a trainer
	}
	w = lastMetres(w, 40)
	// driven in backwards: not a line to follow
	b := w[len(w)-2]
	h := end.H * math.Pi / 180
	if (end.X-b.X)*-math.Sin(h)+(end.Y-b.Y)*math.Cos(h) < 0 {
		return
	}
	if w = cleanWay(w); wayLen(w) < 8 {
		return
	}
	if wayLocked(shop.Name) || len(shopWays[shop.Name]) > 1 && wayLen(w) < wayEnough { // shoplock.go
		return // the one known stays
	}
	var pts [][3]float64
	for _, p := range straighten(w, 0.8) {
		pts = append(pts, [3]float64{math.Round(p.X*10) / 10, math.Round(p.Y*10) / 10, math.Round(p.Z*10) / 10})
	}
	shopWays[shop.Name] = pts
	delete(shopWays, wayAgain+shop.Name)
	if saveShopWays() == nil {
		uiHintMsg("The way into " + shop.Name + " is known now: whoever drives you can take the car in.")
	}
	docWrite("ride", fmt.Sprintf("the way into %s is known now (%.0f m, %d points): whoever drives you can take the car in", shop.Name, wayLen(w), len(pts)))
}

// shopWay: the way into the shop a ride goes to. shop: the destination is one, known or not.
func shopWay(r *Ride) (way [][3]float64, shop bool) {
	if r.Passenger != "player" {
		return nil, false
	}
	wayMu.Lock()
	defer wayMu.Unlock()
	loadShopWays()
	pl, ok := shopAt(r.DX, r.DY, 20)
	if !ok {
		return nil, false
	}
	if w := shopWays[pl.Name]; len(w) > 1 {
		return w, true
	}
	return nil, true
}

// ---------------------------------------------------------------- going in

type goingIn struct {
	way   [][3]float64
	next  int
	best  float64 // the nearest yet to the point they're on their way to
	gain  time.Time
	sent  time.Time
	since time.Time
}

// startGoingIn: at the beginning of the way in: a point they already stand at is left out.
func startGoingIn(r *Ride, way [][3]float64, x, y float64) {
	g := &goingIn{way: way, best: math.MaxFloat64, gain: time.Now(), since: time.Now()}
	for i := 0; i < len(way)-1; i++ {
		if math.Hypot(way[i][0]-x, way[i][1]-y) < 5 {
			g.next = i + 1
		}
	}
	rideMu.Lock()
	r.in, r.State = g, "garage"
	rideMu.Unlock()
	docWrite("ride", r.Name+" drives into "+r.DestName)
}

// The end of the way is where the repair began for you: short of it, the tail stands outside the gate.
const shopThere = 0.8

// pastEnd: the end of the way and 0.7 m on: the game's drive stops a metre before the point it's given.
func pastEnd(w [][3]float64) [3]float64 {
	a, b := w[len(w)-2], w[len(w)-1]
	if l := math.Hypot(b[0]-a[0], b[1]-a[1]); l > 0.1 {
		b[0], b[1] = b[0]+(b[0]-a[0])/l*0.7, b[1]+(b[1]-a[1])/l*0.7
	}
	return b
}

// rideGarage: a second of it.
func rideGarage(r *Ride, dp Ped, aboard bool) (over bool) {
	g := r.in
	if g == nil || !dp.Drv {
		rideMu.Lock()
		r.State = "stay" // rideLoose ends it when they aren't driving you any more
		rideMu.Unlock()
		return false
	}
	if !aboard { // you got out: the plugin has braked already
		sendCmd("ACT", "park", r.Driver, noID, "out")
		rideMu.Lock()
		r.State = "arrived"
		rideMu.Unlock()
		return true
	}
	now := time.Now()
	last := g.next == len(g.way)-1
	to := g.way[g.next]
	d := math.Hypot(dp.X-to[0], dp.Y-to[1])
	if d < g.best-0.7 {
		g.best, g.gain = d, now
	}
	switch {
	case d < shopThere || !last && d < 4 || last && d < 5 && now.Sub(g.gain) > 4*time.Second:
		if last {
			insideShop(r, true)
			return false
		}
		g.next, g.best, g.gain, g.sent = g.next+1, math.MaxFloat64, now, time.Time{}
	case now.Sub(g.gain) > 12*time.Second || now.Sub(g.since) > 90*time.Second:
		insideShop(r, false)
		return false
	}
	if now.Sub(g.sent) > 8*time.Second {
		g.sent = now
		to = g.way[g.next]
		if last = g.next == len(g.way)-1; last {
			to = pastEnd(g.way)
		}
		sendCmd("ACT", "drive_in", r.Driver, noID, fmt.Sprintf("%.1f,%.1f,%.1f,%d", to[0], to[1], to[2], map[bool]int{true: 3, false: 5}[last]))
	}
	return false
}

// insideShop: they stop there and stay at the wheel. in: it worked; else something is in the way.
func insideShop(r *Ride, in bool) {
	x, y, _, on := waypointNow()
	rideMu.Lock()
	dest := r.DestName
	r.State, r.in, r.seenWp, r.wpX, r.wpY, r.pace, r.stayAt = "stay", nil, on, x, y, 0, time.Now()
	if in {
		r.shopIn = r.stayAt
	}
	rideMu.Unlock()
	sendCmd("ACT", "park", r.Driver, noID, "here")
	if !in {
		docWrite("ride", r.Name+" can't get into "+dest+": stopped")
		wayMu.Lock()
		loadShopWays()
		shop, ok := shopAt(r.DX, r.DY, 20)
		wayMu.Unlock()
		if ok {
			wayFailed(shop.Name)
		}
		rideSay(r, fmt.Sprintf("(You tried to drive into %s with %s, but you can't get in: the gate is shut or something is in the way. You stopped. Say so.)", dest, r.PassName), P1Directed)
		return
	}
	docWrite("ride", r.Name+" is inside "+dest+" with the car")
	addMemory(r.Key, "You drove "+r.PassName+" into "+dest+" to get the car seen to")
	emitEvent("ride_arrived", map[string]any{"destination": dest}, r.Driver, r.Passenger, EmitOpts{Text: r.Name + " drove " + r.PassName + " into " + dest, Importance: 2})
	go offerWheel(r, dest, time.Now(), 10*time.Second)
}

var wheelOffered = map[string]time.Time{} // rideMu

func servedSince(t time.Time) bool {
	wayMu.Lock()
	defer wayMu.Unlock()
	return shopServed.After(t)
}

// offerWheel: inside, and nothing has happened to the car: they say so and offer you the wheel, once.
func offerWheel(r *Ride, dest string, in time.Time, wait time.Duration) {
	time.Sleep(wait)
	s := currentWorld()
	rideMu.Lock()
	stay := r.State == "stay"
	rideMu.Unlock()
	if !stay || !drivesPlayer(s, r.Driver) || s.Player.Speed > 0.7 || servedSince(in) || !gameActive() {
		return
	}
	rideMu.Lock()
	wheelOffered[r.Key] = time.Now()
	rideMu.Unlock()
	rideSay(r, fmt.Sprintf("(You're inside %s with the car. If the shop hasn't started on it, they may only serve whoever is at the wheel: offer %s the wheel, you'd swap seats. One short line.)", dest, r.PassName), P1Directed)
}

var (
	giveWheelRe = regexp.MustCompile(`(?i)\b(let me|i'?ll|i wanna|i want to|i can|i'?m gonna|lemme) (take|have|get) (over|the wheel)\b|\b(let me|lemme|i'?ll|i wanna|i want to|i'?m gonna) drive\b|\b(give|hand|pass) me the wheel\b|\bswitch (seats|places|with me)\b|\bswap (seats|places|with me)\b|\bmove over\b|\bscoot over\b`)
	yesRe       = regexp.MustCompile(`(?i)^\W*(yes|yeah|yea|yep|yup|sure|ok|okay|alright|aight|fine|do it|go ahead|please|bet|let'?s do (it|that))\b`)
)

// wheelWanted: the player takes the wheel: said so, or said yes to the offer.
func wheelWanted(key, said string) bool {
	if said == "" || askNotRe.MatchString(said) {
		return false
	}
	rideMu.Lock()
	at := wheelOffered[key]
	rideMu.Unlock()
	return giveWheelRe.MatchString(said) || time.Since(at) < 90*time.Second && !servedSince(at) && utf8.RuneCountInString(said) < 40 && yesRe.MatchString(said)
}

// giveWheel: you change places in the standing car.
func giveWheel(n NPC) string {
	s := currentWorld()
	if !drivesPlayer(s, n.ID) {
		publish("action", n.Name, "not driving you: nothing to swap", nil)
		return ""
	}
	standForSwap(n.Key) // wheelswap.go
	sendCmd("ACT", "park", n.ID, noID, "here")
	go func() {
		for i := 0; i < 20; i++ {
			if w := currentWorld(); !drivesPlayer(w, n.ID) {
				return
			} else if w.Player.Speed < 0.7 {
				sendCmd("ACT", "give_wheel", n.ID, noID, "")
				return
			}
			time.Sleep(500 * time.Millisecond)
		}
	}()
	return n.Name + " gives you the wheel"
}

func init() {
	actionDefs = append(actionDefs, &ActionDef{Name: "GiveWheel", Category: "Rides", DefaultOn: true,
		Description: "You're driving and the player is your passenger: stop and swap seats, they take the wheel (\"let me drive\", \"give me the wheel\", or yes when you offered it).",
		Effect:      "the car stops and you two change seats (SET_PED_INTO_VEHICLE)", When: "you're driving, the player is in the car",
		eligible: func(p Ped, n NPC, s *Snapshot) bool { return p.Veh && p.Drv && p.Inpv && s.Player.Veh },
		run:      func(s *Snapshot, n NPC, _ map[string]string) string { return giveWheel(n) }})
}
