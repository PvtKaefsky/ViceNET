package main

import (
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"
)

// Local interactions (1.16.2): every person gets a short list of things around them they can use, each with an
// ID, and one action, LocalInteraction {id, what}, to use one. What the game lets a script do with them:
//   - the nearest seat or spot (bench, chair, bar stool, railing, wall...): the game's own scenario at that spot
//     (TASK_USE_NEAREST_SCENARIO_TO_COORD) — sit, lean, smoke, drink, whatever the spot is for;
//   - a shop, stand or bar nearby: walk in, and buy something (it goes into their ViceNet inventory);
//   - a positioned thing from the game's data (drive-thru speaker, pool table, EV charger...): walk to it and
//     use whatever scenario the game has there.
// The game gives scripts no way to pick up a single prop (an apple on a stand) or press an elevator button, so
// those are buys and walk-ups, not object handling.

type LocalThing struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	Kind  string  `json:"kind"`           // do (what someone near is doing), seat, shop, thing
	Scen  int64   `json:"scen,omitempty"` // do: the game's activity (scenario type hash)
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Z     float64 `json:"z"`
	D     float64 `json:"d"`
}

var (
	localMu     sync.Mutex
	localThings = map[string][]LocalThing{} // NPC key -> the list they were shown last
)

func localThingsFor(s *Snapshot, p Ped) []LocalThing {
	var out []LocalThing
	// (1.19) what the people around are doing right now: each is something the game can do right here, so
	// it's first on the list ("do what the guy by the wall is doing: leaning, smoking")
	if !p.Veh {
		seen := map[int64]bool{p.Scnt: p.Scnt != 0}
		type obs struct {
			q Ped
			d float64
		}
		var os []obs
		for _, q := range s.Peds {
			if q.ID == p.ID || q.Dead || !q.Human || q.Veh || q.Scnt == 0 || seen[q.Scnt] {
				continue
			}
			if d := pedDist(p, q); d < 30 {
				os = append(os, obs{q, d})
			}
		}
		sort.Slice(os, func(i, j int) bool { return os[i].d < os[j].d })
		for _, o := range os {
			if seen[o.q.Scnt] || len(out) >= 6 {
				continue
			}
			seen[o.q.Scnt] = true
			what := postureOf(o.q)
			if what == "" {
				what = scenarioName(o.q.Scnt)
			}
			if what == "" {
				continue
			}
			out = append(out, LocalThing{Label: fmt.Sprintf("do what %s is doing: %s", otherFor(p.ID, o.q), what), Kind: "do", Scen: o.q.Scnt,
				X: o.q.X, Y: o.q.Y, Z: o.q.Z, D: o.d})
		}
	}
	if !p.Veh {
		out = append(out, LocalThing{Label: "the nearest seat or spot to sit, lean or hang out at (whatever is right here)", Kind: "seat", X: p.X, Y: p.Y, Z: p.Z})
	}
	loadRuntimeExtras()
	for _, t := range rtThings {
		if d := math.Hypot(t.X-p.X, t.Y-p.Y); d < 30 && math.Abs(t.Z-p.Z) < 6 {
			out = append(out, LocalThing{Label: t.Name, Kind: "thing", X: t.X, Y: t.Y, Z: t.Z, D: d})
		}
	}
	for _, sp := range spotsNear(p.X, p.Y, 45, 5, nil) {
		k := strings.ToLower(sp.Kind)
		if k == "" || strings.Contains(k, "district") {
			continue
		}
		out = append(out, LocalThing{Label: fmt.Sprintf("%s (%s): go in, buy something", sp.Name, sp.Kind), Kind: "shop", X: sp.X, Y: sp.Y, Z: p.Z, D: math.Hypot(sp.X-p.X, sp.Y-p.Y)})
	}
	// (2.0.15) someone following you only picks things near you, in the same building, nothing like the bins
	if n := npcSnapshot(p.ID); n.Following || n.Guard {
		keep := out[:0]
		for _, t := range out {
			if followerThingOK(s, t) {
				keep = append(keep, t)
			}
		}
		out = keep
	}
	// what people are doing first (closest first), then the rest by distance
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Kind == "do") != (out[j].Kind == "do") {
			return out[i].Kind == "do"
		}
		return out[i].D < out[j].D
	})
	if len(out) > 12 {
		out = out[:12]
	}
	for i := range out {
		// Stable across prompt regeneration; a stale ID cannot silently select another target.
		h := fnv.New32a()
		fmt.Fprintf(h,"%s|%s|%d|%.1f|%.1f|%.1f",out[i].Kind,out[i].Label,out[i].Scen,out[i].X,out[i].Y,out[i].Z)
		out[i].ID = fmt.Sprintf("L%08X",h.Sum32())
	}
	return out
}

// localThingsText: the list for a person's prompt (and it's remembered for their LocalInteraction).
func localThingsText(id string) string {
	s := currentWorld()
	if s == nil {
		return ""
	}
	p, ok := s.ped(id)
	if !ok {
		return ""
	}
	l := localThingsFor(s, p)
	n := npcSnapshot(id)
	localMu.Lock()
	localThings[n.Key] = l
	localMu.Unlock()
	var b strings.Builder
	for _, t := range l {
		if ago, done := localDoneAgo(n.Key, t.Label); done {
			fmt.Fprintf(&b, "- (done %s ago: %s; you finished it, move on)\n", humanDur(ago), t.Label)
			continue
		}
		if t.D > 0 {
			fmt.Fprintf(&b, "- %s: %s, %.0f m\n", t.ID, t.Label, t.D)
		} else {
			fmt.Fprintf(&b, "- %s: %s\n", t.ID, t.Label)
		}
	}
	return strings.TrimSpace(b.String())
}

// LocalInteractionOptions (2.5.8): how a local interaction is run. ManageDetour: a companion is let go of the
// follow loop for it (the action's own way); off when an order already holds them (Sandbox), so no second detour
// with its own end runs. OnDone: told once how it ended (completed: the scenario ran its time, or the service was
// asked for); never told when it didn't start (the error says why).
type LocalInteractionOptions struct {
	OwnerID      string
	ManageDetour bool
	OnDone       func(completed bool)
}

// localInteraction carries out LocalInteraction {id, what}.
func localInteraction(s *Snapshot, n NPC, id, what string) (string, error) {
	return localInteractionWithOptions(s, n, id, what, LocalInteractionOptions{ManageDetour: true})
}

func localInteractionWithOptions(s *Snapshot, n NPC, id, what string, opts LocalInteractionOptions) (string, error) {
	done := func(ok bool) {
		if opts.OnDone != nil {
			opts.OnDone(ok)
		}
	}
	if s == nil { return "", fmt.Errorf("no live world") }
	p, ok := s.ped(n.ID)
	if !ok || p.Dead || p.Combat || p.Flee || p.Veh || carFollowing(n.Key) {
		return "", fmt.Errorf("actor unavailable")
	}
	localMu.Lock()
	l := append([]LocalThing(nil), localThings[n.Key]...)
	localMu.Unlock()
	var t *LocalThing
	for i := range l {
		if strings.EqualFold(strings.TrimSpace(id), l[i].ID) { t = &l[i]; break }
	}
	if t == nil { return "", fmt.Errorf("interaction is no longer available") }
	// Reject a target which is no longer present in the current snapshot.
	present := false
	for _, now := range localThingsFor(s,p) { if now.ID == t.ID { present = true; break } }
	if !present { return "",fmt.Errorf("interaction target is stale") }
	if _, done := localDoneAgo(n.Key, t.Label); done { return "", fmt.Errorf("already completed recently") }
	if math.Abs(p.Z-t.Z) > 2 || math.Hypot(p.X-t.X,p.Y-t.Y) > 50 {
		return "", fmt.Errorf("interaction target moved or is on another level")
	}
	if isCompanionNPC(n) && !followerThingOK(s, *t) { return "", fmt.Errorf("outside companion's local area") }
	stay := time.Duration(60+rand.Intn(31))*time.Second
	allow := stay+20*time.Second+time.Duration(t.D/1.4)*time.Second
	releaseForAction(n.ID, allow)
	follower := isCompanionNPC(n) && opts.ManageDetour
	if follower { startDetour(n, allow, "LocalInteraction") }
	success := false
	defer func() {
		if !success {
			unregisterPackage(n.ID, InteractionPackage)
			if follower { endDetour(n.Key,n.ID,"local interaction did not start") }
		}
	}()
	if t.Kind == "shop" || t.Kind == "thing" {
		old := locoNow(n.ID)
		act("goto", n, "", fmt.Sprintf("%.1f,%.1f,%.1f",t.X,t.Y,t.Z))
		deadline := time.Now().Add(45*time.Second)
		arrived := false
		for time.Now().Before(deadline) {
			time.Sleep(250*time.Millisecond)
			w := currentWorld()
			if w == nil { continue }
			q, ok := w.ped(n.ID)
			if !ok || q.Dead || q.Combat || q.Flee { break }
			st := locoNow(n.ID)
			if st.Req == old.Req || st.Owner != "goto" { continue }
			if st.State == "failed" || st.State == "cancelled" || st.State == "refused" { break }
			if st.State == "completed" && math.Abs(q.Z-t.Z) <= 1.5 && math.Hypot(q.X-t.X,q.Y-t.Y) <= 3.5 {
				arrived = true; break
			}
		}
		if !arrived { return "", fmt.Errorf("could not reach %s",t.Label) }
		if t.Kind == "shop" {
			w := currentWorld()
			if w == nil { return "", fmt.Errorf("world unavailable") }
			staff := staffNear(w,t.X,t.Y,n.ID)
			if staff == "" { return "", fmt.Errorf("no service provider available at %s",t.Label) }
			item := strings.TrimSpace(what)
			if item == "" { item = "something" }
			place := strings.SplitN(t.Label," (",2)[0]
			trig := fmt.Sprintf("(You're at %s. Order %s from %s, short and natural.)",place,item,npcName(staff))
			requestSpeak(P2Urgent,"order",trig,0,func(ts *SpeechTurn){ npcRespondT(n.ID,staff,trig,2,ts) })
			// The real service action, not this walk, is responsible for the purchase.
			unregisterPackage(n.ID,InteractionPackage)
			if follower { endDetour(n.Key,n.ID,"arrived at service provider") }
			success = true
			done(true)
			return "LocalInteraction: requested service at "+place,nil
		}
		return "", fmt.Errorf("no verified scenario type for %s",t.Label)
	}
	hash, coords := "", ""
	if t.Kind == "do" {
		hash = fmt.Sprintf("0x%08X",uint32(t.Scen))
		if needsFurniture(strings.ToLower(scenarioName(t.Scen))) || needsFurniture(strings.ToLower(t.Label)) {
			coords = fmt.Sprintf("%.1f,%.1f,%.1f",t.X,t.Y,t.Z)
		}
	} else if t.Kind == "seat" {
		coords = fmt.Sprintf("%.1f,%.1f,%.1f",t.X,t.Y,t.Z)
	} else { return "", fmt.Errorf("unsupported interaction") }
	if !executeNPCActivity(n.ID,hash,coords,stay.Milliseconds()) {
		return "", fmt.Errorf("native activity did not start: %s",t.Label)
	}
	success = true
	go func() {
		deadline := time.Now().Add(stay)
		completed := true
		for time.Now().Before(deadline) {
			time.Sleep(time.Second)
			w := currentWorld()
			if w == nil { continue }
			p, ok := w.ped(n.ID)
			if !ok || p.Dead || p.Combat || p.Flee || !p.Scen {
				// Scenario may end normally just before our snapshot countdown.
				completed = time.Until(deadline) <= 3*time.Second && ok && !p.Dead && !p.Combat && !p.Flee
				break
			}
		}
		if completed { localDone(n.Key,t.Label) }
		unregisterPackage(n.ID,InteractionPackage)
		if follower { endDetour(n.Key,n.ID,"local interaction ended") }
		done(completed)
		docWrite("action",n.Name+": LocalInteraction ended: "+t.Label)
	}()
	return "LocalInteraction started: "+t.Label,nil
}

// Done interactions (1.30): what someone did lately (so they don't go and do the same thing again and again).
var (
	localDoneMu sync.Mutex
	localDoneAt = map[string]map[string]time.Time{}
)

func localDoneKey(label string) string {
	return strings.ToLower(strings.TrimSpace(strings.SplitN(label, " (", 2)[0]))
}

func localDone(key, label string) {
	localDoneMu.Lock()
	defer localDoneMu.Unlock()
	if localDoneAt[key] == nil {
		localDoneAt[key] = map[string]time.Time{}
	}
	localDoneAt[key][localDoneKey(label)] = time.Now()
}

func localDoneAgo(key, label string) (time.Duration, bool) {
	localDoneMu.Lock()
	defer localDoneMu.Unlock()
	if t, ok := localDoneAt[key][localDoneKey(label)]; ok && time.Since(t) < 25*time.Minute {
		return time.Since(t), true
	}
	return 0, false
}

func humanDur(d time.Duration) string {
	if d < time.Minute {
		return "a moment"
	}
	return fmt.Sprintf("%d min", int(d.Minutes()))
}

// staffNear: someone working at a spot (the game's service group, or using a scenario right there).
func staffNear(s *Snapshot, x, y float64, except string) string {
	if s == nil {
		return ""
	}
	best, bd := "", 12.0
	for _, q := range s.Peds {
		if q.ID == except || q.Dead || !q.Human || q.Follower || q.Guard || q.Prot {
			continue
		}
		d := math.Hypot(q.X-x, q.Y-y)
		if d >= bd {
			continue
		}
		if groupName(uint32(q.Grp)) == "REL_SERVICE" || (q.Scen && d < 6) {
			best, bd = q.ID, d
		}
	}
	return best
}

func peopleNear(s *Snapshot, x, y float64, except string, r float64) int {
	n := 0
	if s == nil {
		return 0
	}
	for _, q := range s.Peds {
		if q.ID != except && !q.Dead && q.Human && math.Hypot(q.X-x, q.Y-y) < r {
			n++
		}
	}
	return n
}
