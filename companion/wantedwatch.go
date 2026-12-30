package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// (2.1) The police chase as companions live it:
//   - lost the cops: the stars go to zero without you being arrested or killed -> the "wanted_lost" event, and a
//     companion with you says something about it (relief, a laugh, a jab), once per chase;
//   - laying low: still wanted, but the cops have lost sight of you -> they're searching the area and you're
//     hiding inside it (the game's grey stars): the "laying_low" event once per chase, and while it lasts companions
//     are told so (they keep their voice down, notice who drives by).
//
// (2.1.38) "Lost sight of you" now goes by the cops' own line of sight: no cop within 120 m with a clear line of
// sight to you (the game's LOS check, from each cop's side), nobody of theirs fighting you, for 6 s. ViceNet can't
// read the stars' colour itself, so this is how it tells. Without that data (an older ViceNet.asi) it falls back to
// the old rule: no cop within 90 m for 12 s.
// (2.1.38) What the police have seen of you this chase: whenever a cop can see you, ViceNet notes your car (in one)
// or your clothes (on foot). Companions are told what the cops have on you and whether you've since changed it.
// This is ViceNet's own record from what the cops could see; the game's own identifiers can't be read.
var (
	llSince   time.Time // when the cops stopped seeing you
	llActive  bool
	llSaid    bool // the laying-low event for this chase
	llStars   int
	wantedMax int // the most stars this chase
	llByLOS   bool

	polSawMu sync.Mutex
	psCar    string // the car they saw you in ("" none)
	psCarMK  string // its model key
	psCarAt  time.Time
	psOutfit string // the clothes they saw you in
	psOutKey int64  // the outfit hash then
	psOutAt  time.Time
	psEnded  time.Time // when the chase ended (the record is kept 10 more minutes)
)

func copsClose(s *Snapshot, r float64) bool {
	for _, p := range s.Peds {
		if p.Dead || !isCopGroup(p.Grp) {
			continue
		}
		if s.distToPlayer(p) < r || p.Tgt == "player" {
			return true
		}
	}
	return false
}

// copsSeeYou: any cop with a clear line of sight to you, or fighting you. ok=false when there's no LOS data.
func copsSeeYou(s *Snapshot) (seen, ok bool) {
	for _, p := range s.Peds {
		if p.Dead || !isCopGroup(p.Grp) {
			continue
		}
		if p.Tgt == "player" {
			return true, true
		}
		if p.Csee != nil {
			ok = true
			if *p.Csee {
				seen = true
			}
		}
	}
	return seen, ok
}

// notePoliceSaw: a cop can see you now: what they see goes on the record.
func notePoliceSaw(s *Snapshot) {
	pl := s.Player
	polSawMu.Lock()
	defer polSawMu.Unlock()
	if pl.Veh {
		if v := vehicleInfo(pl.Vmk); v != "" || pl.Vmk != "" {
			if v == "" {
				v = "the car you're in"
			}
			if psCarMK != pl.Vmk {
				docWrite("wanted", "the police saw "+playerName()+" in "+v)
			}
			psCar, psCarMK, psCarAt = v, pl.Vmk, time.Now()
		}
		return
	}
	if w := playerWearing(); w != "" {
		if psOutfit != w {
			docWrite("wanted", "the police saw "+playerName()+" wearing "+w)
		}
		psOutfit, psOutKey, psOutAt = w, pl.Outfit, time.Now()
	}
}

// watchWanted runs with every snapshot pair (events.go).
func watchWanted(prev, cur *Snapshot) {
	pl, pp := cur.Player, prev.Player
	if pl.Wanted > wantedMax {
		wantedMax = pl.Wanted
	}
	// lost them
	if pp.Wanted > 0 && pl.Wanted == 0 {
		stars := wantedMax
		wantedMax, llActive, llSaid, llSince = 0, false, false, time.Time{}
		polSawMu.Lock()
		psEnded = time.Now()
		polSawMu.Unlock()
		if pl.Arr || pl.PDead || pl.HP <= 0 {
			return // busted or wasted: not getting away
		}
		text := fmt.Sprintf("%s lost the cops: the %d-star chase is over and nobody's after them now", playerName(), stars)
		addEventData(cur, "wanted_lost", "wanted-lost-ev", 30*time.Second, 3, text, pl.X, pl.Y, pl.Z, []string{"player"}, false, map[string]any{"stars": stars})
		companionsReact(cur, fmt.Sprintf("(You and %s just shook off the police: the %d-star chase is over, nobody's after you any more. React to it right now, the way you would: relief, a laugh, adrenaline, a jab at their driving.)", playerName(), stars))
		return
	}
	if pl.Wanted == 0 {
		llActive, llSince = false, time.Time{}
		polSawMu.Lock()
		if !psEnded.IsZero() && time.Since(psEnded) > 10*time.Minute {
			psCar, psCarMK, psOutfit, psOutKey, psEnded = "", "", "", 0, time.Time{}
		}
		polSawMu.Unlock()
		return
	}
	if pp.Wanted == 0 { // a new chase: a fresh record
		polSawMu.Lock()
		psCar, psCarMK, psOutfit, psOutKey, psEnded = "", "", "", 0, time.Time{}
		polSawMu.Unlock()
	}
	// do the cops see you?
	seen, byLOS := copsSeeYou(cur)
	wait := 6 * time.Second
	if !byLOS {
		seen, wait = copsClose(cur, 90), 12*time.Second
	}
	if seen {
		notePoliceSaw(cur)
		llSince = time.Time{}
		if llActive {
			llActive = false
			docWrite("wanted", "the cops can see you again: no longer laying low")
		}
		return
	}
	if llSince.IsZero() {
		llSince = time.Now()
		return
	}
	if !llActive && time.Since(llSince) > wait {
		llActive, llStars, llByLOS = true, pl.Wanted, byLOS
		how := "no cop close for 12 s"
		if byLOS {
			how = "no cop can see you for 6 s"
		}
		docWrite("wanted", fmt.Sprintf("laying low (grey stars, most likely): %d stars, %s", pl.Wanted, how))
		if !llSaid {
			llSaid = true
			text := fmt.Sprintf("%s is laying low: still wanted (%d star%s, greyed out), the police are searching the area, but they've lost sight of them for now", playerName(), pl.Wanted, plural(pl.Wanted))
			addEventData(cur, "laying_low", "laying-low", 2*time.Minute, 2, text, pl.X, pl.Y, pl.Z, []string{"player"}, false, map[string]any{"stars": pl.Wanted})
		}
	}
}

// policeSawText: what the cops have on the player this chase, and whether it's still true ("" = nothing).
func policeSawText(s *Snapshot) string {
	polSawMu.Lock()
	car, carMK, outfit, outKey := psCar, psCarMK, psOutfit, psOutKey
	polSawMu.Unlock()
	if s == nil || (car == "" && outfit == "") {
		return ""
	}
	pl := s.Player
	var parts []string
	if car != "" {
		st := "you're not in it now"
		if pl.Veh && pl.Vmk == carMK {
			st = "you're still in it"
		} else if pl.Veh {
			st = "you've switched to another vehicle since: that's one thing less they have on you"
		}
		parts = append(parts, fmt.Sprintf("the car (%s; %s)", car, st))
	}
	if outfit != "" {
		st := "still wearing them"
		if (outKey != 0 && pl.Outfit != 0 && pl.Outfit != outKey) || (playerWearing() != "" && playerWearing() != outfit) {
			st = "changed since: that's one thing less they have on you"
		}
		parts = append(parts, fmt.Sprintf("the clothes (%s; %s)", truncate(outfit, 90), st))
	}
	return "What the police have seen of " + playerName() + " this chase: " + strings.Join(parts, "; ") + "."
}

// layingLowNote: the police side of things, for a companion's prompt: laying low (grey stars) or seen, and what
// the cops have on the player.
func layingLowNote(n NPC) []string {
	if !isCompanionNPC(n) {
		return nil
	}
	s := currentWorld()
	if s == nil {
		return nil
	}
	var out []string
	switch {
	case s.Player.Wanted > 0 && llActive:
		out = append(out, strings.TrimSpace(fmt.Sprintf("You're laying low with %s: the cops (%d star%s, greyed out) are searching the area right now but have lost sight of you. Keep your voice down, keep an eye out for patrol cars and helicopters, don't draw attention; the stars go away if you stay out of sight.", playerName(), s.Player.Wanted, plural(s.Player.Wanted))))
	case s.Player.Wanted > 0:
		out = append(out, fmt.Sprintf("The police are on %s right now (%d star%s) and can see you.", playerName(), s.Player.Wanted, plural(s.Player.Wanted)))
	}
	if t := chaseSees(s).text(); t != "" && !drivesPlayer(s, n.ID) { // the driver has it with the driving (driverknows.go)
		out = append(out, "Around the car right now: "+t+".")
	}
	if t := policeSawText(s); t != "" {
		if s.Player.Wanted == 0 {
			t = strings.Replace(t, "this chase", "in the chase that just ended", 1)
		}
		out = append(out, t)
	}
	// (2.1.91) how it works, as any street-smart person knows: what the cops go on is what they saw
	if s.Player.Wanted > 0 {
		out = append(out, "You know how it works: the cops go on what they saw. Every piece of that "+playerName()+" changes takes away part of what they have to go on: new clothes (buying some at a clothing store, or changing into others) and switching to a different car make "+playerName()+" harder to recognise and easier to lose them. Changing both is better than one. You can say so or suggest it when it fits.")
	}
	return out
}
