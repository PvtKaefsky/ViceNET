package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

// (2.1.56) Phone plans with real places only. A Game Master text had Daniela invite you to "Green Gento in
// Morningwood": neither exists in Vice City, so the meet-up and the directions she gave had nothing to point at,
// and nothing happened. Texts now get a list of real places to meet (food, drink, fun, nature, shops, within
// about 3 km of you), the place in a Game Master invite must be one the game knows (or it's asked for again, then
// dropped), and a meet-up held for "no time agreed yet" goes through once the time is settled in a later text.

// meetSpots: real places to meet near the player: food & drink, entertainment, landmarks, shops, nearest first,
// a few of each kind.
func meetSpots(limit int) []Place {
	s := currentWorld()
	if s == nil || len(places) == 0 {
		return nil
	}
	want := map[string]int{"Food & Drink": 7, "Entertainment & Leisure": 4, "Nature & Landmarks": 3, "Shops": 2, "Hotels & Motels": 1}
	type pd struct {
		p Place
		d float64
	}
	var l []pd
	seen := map[string]bool{}
	for _, p := range places {
		if _, ok := want[p.Category]; !ok || offLimitsPlace(p) != "" || seen[p.Name] || p.Name == "" || strings.ContainsAny(p.Name, "?\"") || storyHomeName(p.Name) {
			continue
		}
		if strings.Contains(p.Flags, "closed") || strings.Contains(p.Flags, "demolished") || strings.Contains(p.Flags, "may-not-exist") || strings.Contains(p.Flags, "under-construction") {
			continue
		}
		d := math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y)
		if d > 3000 {
			continue
		}
		seen[p.Name] = true
		l = append(l, pd{p, d})
	}
	sort.Slice(l, func(i, j int) bool { return l[i].d < l[j].d })
	got := map[string]int{}
	var out []Place
	for _, e := range l {
		if got[e.p.Category] >= want[e.p.Category] {
			continue
		}
		got[e.p.Category]++
		out = append(out, e.p)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func meetSpotsText() string {
	ps := meetSpots(16)
	if len(ps) == 0 {
		return ""
	}
	s := currentWorld()
	var b []string
	for _, p := range ps {
		where := p.District
		if where == "" {
			where = p.Area
		}
		d := ""
		if s != nil {
			d = fmt.Sprintf(", %.1f km", math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y)/1000)
		}
		b = append(b, fmt.Sprintf("%s (%s, %s%s)", p.Name, strings.ToLower(strings.TrimSuffix(p.Category, " & Other")), where, d))
	}
	return "Real places to meet near " + playerName() + " (if a meet-up place comes up, it's one of these, by this exact name; never make up a business, street or district): " + strings.Join(b, "; ") + ". " + mealRule // (2.2.9)
}

// realPlace: name is a place the game knows (not a district guessed from part of a made-up name).
func realPlace(name string) (Place, bool) {
	q := strings.ToLower(strings.TrimSpace(name))
	if q == "" {
		return Place{}, false
	}
	if hereWords[q] || (strings.HasPrefix(q, "where ") && strings.Contains(q, strings.ToLower(playerName()))) {
		pl, ok := resolvePlace("here", "")
		pl.Name = "here" // (2.2.1) stays "here": its name ("where Jason is") was matched to "Jason's House" next
		return pl, ok
	}
	if pl, ok := placeByName(name); ok {
		return pl, true
	}
	head := strings.TrimSpace(strings.Split(q, ",")[0]) // "Joe's, Little Cuba" -> "joe's"
	for _, p := range places {
		n := strings.ToLower(p.Name)
		if storyHomeName(n) && n != q {
			continue // (2.2.1)
		}
		if n == q || n == head || (len(head) >= 5 && strings.Contains(n, head)) || (len(n) >= 5 && strings.Contains(head, n)) {
			return resolvePlace(p.Name, "")
		}
	}
	for _, d := range rtDistricts {
		n := strings.ToLower(d.Name)
		if n != "" && (n == q || n == head) {
			return resolvePlace(d.Name, "")
		}
	}
	return Place{}, false
}

// held meet-ups: waiting for a time to be agreed
var (
	heldMu    sync.Mutex
	heldPlans = map[string]heldPlan{}
)

type heldPlan struct {
	action string
	params map[string]string
	at     time.Time
}

func holdPlan(key, action string, params map[string]string) {
	cp := map[string]string{}
	for k, v := range params {
		cp[k] = v
	}
	heldMu.Lock()
	heldPlans[key] = heldPlan{action, cp, time.Now()}
	heldMu.Unlock()
}

// retryHeldPlan: a meet-up held for want of a time goes through now that a time is in the texts.
func retryHeldPlan(n NPC, reply, player string) string {
	heldMu.Lock()
	h, ok := heldPlans[n.Key]
	if ok && time.Since(h.at) > 20*time.Minute {
		delete(heldPlans, n.Key)
		ok = false
	}
	heldMu.Unlock()
	if !ok {
		return ""
	}
	p := map[string]string{}
	for k, v := range h.params {
		p[k] = v
	}
	p["_reply"], p["_player"] = reply, player
	if missingPlanInfo(h.action, p) != "" || soundsLikeDecline(reply) || soundsLikeDecline(player) {
		return ""
	}
	heldMu.Lock()
	delete(heldPlans, n.Key)
	heldMu.Unlock()
	publish("action", n.Name, h.action+": the time is settled now: going ahead", nil)
	return withActionDetails(runPhoneAction(n, h.action, p), p)
}

func withMeetSpots(k []string) []string {
	if ms := meetSpotsText(); ms != "" {
		return append(k, ms)
	}
	return k
}
