package main

// (2.4.0) The game's own staff are gone from a place that's yours. Standing in your business's premises or your
// building (the same records and spots as property_access.go), the people the game itself put there to work (its
// service staff: the clerk at the register, the shop assistant, the bartender) are taken out of the world, so
// nobody the game runs is left there to warn you off the back room or set off its trespass warning. It keeps
// looking every 2 s while you're there, so a clerk the game puts back is taken out too.
//
// Never taken: your companions and bodyguards, the staff you hired (Staff), anyone ViceNet made or brought (a
// visitor, the owner or manager who came over), a story character or a mission's ped, the police, anyone in a car,
// customers (the game's ordinary people), the dead. (2.4.1) The game gives its shop clerks a named-character
// record, the same as story characters: someone like that is only taken when they're in the game's staff groups,
// and the asi keeps them while another named character is within 30 m (a story scene or mission there). ViceNet's record of someone (their name, memories, phone
// number) stays: only the game's body is removed. Settings → World Registry: "Send the game's own staff home in
// places you own" (owned_place_clear_staff) turns it off.

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	ownedClearMu    sync.Mutex
	ownedClearGone  = map[string]time.Time{}  // ped id -> when it was removed (not asked again)
	ownedClearHard  = map[string]bool{}       // ped id -> asked a second time
	ownedClearAt    = map[string]accessSpot{} // ped id -> the place they were asked out of
	ownedClearIn    string                    // the place the player is in ("" = none)
	ownedClearLeft  time.Time                 // when they left it
	ownedClearSaid  = map[string]bool{}       // place -> the notice was shown this visit
	ownedClearSince time.Time                 // (2.5.1) when the player came into the place they're in
	ownedZFrom      float64                   // (2.4.2) the height the player has stood at inside
	ownedZSince     time.Time
)

// (2.4.5) clubs keep the game's staff (they're the place): these by name, and any nightclub, cabaret or strip club
var clubNames = []string{"nine1nine", "the vault", "jack of hearts", "the rusty anchor", "rusty anchor", "delights cabaret"}
var clubRe = regexp.MustCompile(`(?i)\b(night ?club|cabaret|strip ?club|gentlemen'?s club|dance club)\b`)

func clubPlace(names ...string) bool {
	for _, n := range names {
		l := strings.ToLower(strings.TrimSpace(n))
		if l == "" {
			continue
		}
		for _, c := range clubNames {
			if strings.Contains(l, c) {
				return true
			}
		}
		if clubRe.MatchString(l) {
			return true
		}
	}
	return false
}

func ownedStaffLoop() {
	for {
		time.Sleep(2 * time.Second)
		func() {
			defer func() { _ = recover() }()
			ownedStaffTick(currentWorld())
			premisesTick(currentWorld()) // (2.4.5) recording and checking premises
			nativeTick(currentWorld())   // (2.4.6) the game's staff positions checked and saved
		}()
	}
}

// spawnedByVN: ViceNet made this body (a visitor, a respawn, someone it brought over).
func spawnedByVN(ent string) bool {
	spawnedMu.Lock()
	defer spawnedMu.Unlock()
	loadSpawned()
	_, ok := spawned[ent]
	return ok
}

// gameStaffAt: someone the game put to work at the player's place, who may be taken out.
func gameStaffAt(p Ped, a accessSpot, s *Snapshot) bool {
	if !p.Human || p.Dead || p.Down || p.Follower || p.Guard || p.Veh || p.ID == "" || p.ID == s.Player.ID {
		return false
	}
	g := groupName(uint32(p.Grp))
	staffGroup := g == "REL_SERVICE" || g == "REL_BOUNCER" || g == "REL_GUARD"
	// (2.4.1) the game gives its shop clerks a named-character record, so they read as protected (a story
	// character): a protected one is only taken when they're in the game's staff groups (the asi checks again,
	// and keeps them while a story scene is near)
	if p.Prot && !staffGroup {
		return false
	}
	if g == "COP" || g == "REL_PLAYER_COP" || g == "MILITARY" || g == "PLAYER" || g == "REL_PLAYER_ALLY" || g == "REL_COMPANION_GROUP" {
		return false
	}
	in := int64(0)
	if p.Int != nil && *p.Int > 0 {
		in = *p.Int
	}
	if !a.covers(p.X, p.Y, p.Z, in) {
		return false
	}
	n := npcSnapshot(p.ID)
	if strings.HasPrefix(n.Key, "vn:") || n.Following || n.Guard || isCompanionID(p.ID) || spawnedByVN(p.ID) {
		return false
	}
	if n.Key != "" {
		if e, ok := employeeByKey(n.Key); ok && e.Status == "active" {
			return false
		}
	}
	return staffGroup || n.Key != "" && canonicalPropertyIDFast(n.ObservedWorkProperty) == a.propID
}

func ownedStaffTick(s *Snapshot) {
	if s == nil || !C().WorldRegistry || (s.Player.X == 0 && s.Player.Y == 0) {
		return
	}
	worldEnsure()
	wrMu.Lock()
	a, ok := accessSpotAtLocked(s.Player.X, s.Player.Y, s.Player.Z, s.Player.Interior)
	wrMu.Unlock()
	// (2.4.4) the security lease: inside a place you own (owner or business owner), no wanted level there. Renewed
	// every 2 s for 5 s: leaving, selling it or ViceNet.exe stopping lets it lapse, and the asi restores the game's
	// wanted level at once.
	if ok && strings.EqualFold(C().OwnedPlaceSecurity, "full") && (a.level == "owner" || a.level == "business") {
		sendCmd("OWNSAFE", "5000", "2")
	}
	// (2.4.6) where the game's own staff work here: kept as the place's spots for the player's staff, whether
	// they're sent home or stay (a club, or the clearing turned off), and read before anyone is sent home
	if ok {
		observeNativeStaff(s, a)
	} else {
		ownedInteriorLearn(s) // (2.5.1) a big building of yours whose listed spot is far from its door
	}
	if !C().OwnedPlaceClearStaff {
		return
	}
	ownedClearMu.Lock()
	if !ok {
		ownedInteriorCheck(s)
		if ownedClearIn != "" {
			ownedClearIn, ownedClearLeft = "", time.Now()
		}
		if !ownedClearLeft.IsZero() && time.Since(ownedClearLeft) > 2*time.Minute {
			ownedClearSaid = map[string]bool{} // a new visit gets its one notice
		}
		ownedClearMu.Unlock()
		return
	}
	if ownedClearIn != a.propID {
		docWrite("staff", playerName()+" is in "+a.name+" (theirs): the game's own staff there are asked out")
		ownedZFrom, ownedZSince = 0, time.Time{}
		ownedClearSince = time.Now()
	}
	// (2.4.2) the floor it's on: where the player stands inside it for 10 s (Mezzasega is upstairs; its record said
	// the ground), so its map blip is at the right height
	if s.Player.Interior != 0 && !s.Player.Veh {
		if math.Abs(s.Player.Z-ownedZFrom) > 1 || ownedZSince.IsZero() {
			ownedZFrom, ownedZSince = s.Player.Z, time.Now()
		} else if time.Since(ownedZSince) > 10*time.Second {
			go learnPlaceZ(a.propID, ownedZFrom)
			go learnInnerFromPlayer(a.names, s.Player.X, s.Player.Y, ownedZFrom, s.Player.Interior) // (2.4.5)
			ownedZSince = time.Now().Add(time.Hour)                                                 // once per stay at that height
		}
	}
	ownedClearIn = a.propID
	for id, at := range ownedClearGone {
		if time.Since(at) > 10*time.Minute {
			delete(ownedClearGone, id)
			delete(ownedClearHard, id)
		}
	}
	ownedClearMu.Unlock()

	// (2.4.5) a club (Nine1Nine, The Vault, Jack of Hearts, The Rusty Anchor, Delights Cabaret, or any nightclub,
	// cabaret or strip club): nobody is taken out; its staff stay and know the player is their boss (employed through
	// an outside staffing firm). It went by a head count (over 40 people) in 2.4.4.
	if clubPlace(a.names...) {
		ownedClearMu.Lock()
		said := ownedClearSaid[a.propID]
		ownedClearSaid[a.propID] = true
		ownedClearMu.Unlock()
		if !said {
			docWrite("staff", a.name+" is a club: its staff stay")
			uiToast(a.name + " is yours. It's a club, so all its staff stay here: they know you're their boss. They aren't on your payroll: an outside staffing firm runs them.")
		}
		return
	}
	for _, p := range s.Peds {
		ownedClearMu.Lock()
		at, done := ownedClearGone[p.ID]
		hard := ownedClearHard[p.ID]
		ownedClearMu.Unlock()
		if done {
			// still listed 6 s later and not reported gone (a story scene was near, or the order was lost): asked
			// once more
			if !hard && time.Since(at) > 6*time.Second && !p.Dead && p.Z > -20 {
				ownedClearMu.Lock()
				ownedClearHard[p.ID] = true
				ownedClearMu.Unlock()
				sendCmd("ACT", "despawn_staff", p.ID, noID, "")
			}
			continue
		}
		if !gameStaffAt(p, a, s) {
			continue
		}
		n := npcSnapshot(p.ID)
		ownedClearMu.Lock()
		ownedClearGone[p.ID] = time.Now()
		ownedClearAt[p.ID] = a // (2.4.6) before the order: the asi's answer can come back at once
		ownedClearMu.Unlock()
		sendCmd("ACT", "despawn_staff", p.ID, noID, "")
		docWrite("staff", firstNonEmpty(n.Name, "a worker")+" (the game's staff) asked out of "+a.name+": it's "+playerName()+"'s")
	}
	// (2.5.1) the visit's one notice, also when nobody the game runs was there to send home (it came only with
	// someone sent home): after 6 s inside with nobody waiting on an answer
	ownedClearMu.Lock()
	waiting := false
	for _, w := range ownedClearAt {
		waiting = waiting || w.propID == a.propID
	}
	said := ownedClearSaid[a.propID]
	if !said && !waiting && !ownedClearSince.IsZero() && time.Since(ownedClearSince) > 6*time.Second {
		ownedClearSaid[a.propID] = true
	} else {
		said = true
	}
	ownedClearMu.Unlock()
	if !said {
		uiToast(a.name + " is yours: the game's own staff there have gone home, so nobody warns you off the back. Don't rob it: robbing your own store makes the game close it down.")
	}
}

// staffGone: the asi removed (or hid) the game's worker: logged, and one notice per visit.
func staffGone(id string, kept bool, orig ...staffOrig) {
	ownedClearMu.Lock()
	a, ok := ownedClearAt[id]
	delete(ownedClearAt, id)
	said := ownedClearSaid[a.propID]
	if ok {
		ownedClearSaid[a.propID] = true
	}
	ownedClearMu.Unlock()
	how := "removed"
	if kept {
		how = "hidden (the game kept the body)"
	}
	docWrite("staff", npcName(id)+" (the game's staff) "+how+": nobody the game runs is left to warn "+playerName()+" off")
	if !ok {
		return
	}
	if len(orig) > 0 && orig[0].Have { // (2.4.6) where they were working, as the asi read it before sending them home
		o := orig[0]
		staffGoneAt(id, a, true, o.X, o.Y, o.Z, o.H, o.Int, o.Group, o.Scen, o.Busy, o.Speed)
		flushNativeAnchors(false)
	}
	go clearTrespassNear(a.x, a.y, 60)
	if !said {
		uiToast(a.name + " is yours: the game's own staff there have gone home, so nobody warns you off the back. Don't rob it: robbing your own store makes the game close it down.")
	}
}

var ownedInteriorSaid = map[string]bool{}

// ownedInteriorCheck: right by a place of the player's, inside an interior other than the one saved for it: noted
// once (the saved interior decides whether they're in it).
func ownedInteriorCheck(s *Snapshot) {
	if s.Player.Interior == 0 {
		return
	}
	wrMu.Lock()
	defer wrMu.Unlock()
	for _, a := range accessIndexLocked() {
		if a.interior != 0 && a.interior != s.Player.Interior && math.Hypot(a.x-s.Player.X, a.y-s.Player.Y) < 10 && !ownedInteriorSaid[a.propID] {
			ownedInteriorSaid[a.propID] = true
			docWrite("staff", fmt.Sprintf("%s is by %s but in interior %d (saved for it: %d): not counted as inside it", playerName(), a.name, s.Player.Interior, a.interior))
		}
	}
}

// learnPlaceZ (2.4.2): the place's height, from where the player stands in it (only a real change: 2.5 m or more).
func learnPlaceZ(propID string, z float64) {
	if premisesFixedHeight(propID) { // (2.4.5) its premises set the marker's height (an entrance, several floors)
		return
	}
	wrMu.Lock()
	p := wr.Props[propID]
	if p == nil || math.Abs(p.Z-z) < 2.5 {
		wrMu.Unlock()
		return
	}
	old := p.Z
	p.Z = z
	p.Revision++
	name := p.Name
	saveWorldLocked()
	wrMu.Unlock()
	docWrite("world", fmt.Sprintf("%s: its floor is at %.1f (was %.1f), from where %s stood in it", name, z, old, playerName()))
}

// staffOrig (2.4.6): where a game worker was when the asi sent them home.
type staffOrig struct {
	Have       bool
	X, Y, Z, H float64
	Int        int64
	Group      uint32
	Scen, Busy bool
	Speed      float64
}

// propMarkerXYZ (2.5.1): where a property's map marker goes: the door the player walked in by, when learned, else
// its registered spot.
func propMarkerXYZ(p *WRProperty) [3]float64 {
	if p.DoorX != 0 || p.DoorY != 0 {
		return [3]float64{p.DoorX, p.DoorY, p.DoorZ}
	}
	return [3]float64{p.X, p.Y, p.Z}
}

var (
	ownedLearnMu sync.Mutex
	ownedLearnAt = map[int64]time.Time{} // interior -> last asked
)

// ownedInteriorLearn (2.5.1): inside an interior near a place of the player's whose interior isn't known (a big
// building: The Sumerian's listed spot is 200 ft from its lobby, outside the 115 ft it covers, so ViceNet never knew
// you were in it). The game is asked which interior its listed spot (and the game's own label of the same name close
// by) is in, at the player's height: the one they're standing in, and it's that place's from then on, with the door
// they came in by as its marker. Only the game's answer decides; nothing is guessed from distance.
func ownedInteriorLearn(s *Snapshot) {
	in := s.Player.Interior
	if in <= 0 || s.Player.Veh {
		return
	}
	ownedLearnMu.Lock()
	if t, ok := ownedLearnAt[in]; ok && time.Since(t) < 30*time.Second {
		ownedLearnMu.Unlock()
		return
	}
	ownedLearnAt[in] = time.Now()
	ownedLearnMu.Unlock()
	type probe struct {
		propID, name string
		x, y, z      float64
	}
	var probes []probe
	worldEnsure()
	wrMu.Lock()
	for _, a := range accessIndexLocked() {
		if a.interior != 0 || math.Hypot(a.x-s.Player.X, a.y-s.Player.Y) > 150 {
			continue
		}
		probes = append(probes, probe{a.propID, a.name, a.x, a.y, a.z})
		sig := placeNameTokens(a.name)
		for _, pl := range nearestPlaces(a.x, a.y, 8, nil) { // the game's own label of the same name, close by
			if math.Hypot(pl.X-a.x, pl.Y-a.y) <= 150 && sig != "" && placeNameTokens(pl.Name) == sig {
				probes = append(probes, probe{a.propID, a.name, pl.X, pl.Y, pl.Z})
			}
		}
	}
	wrMu.Unlock()
	for _, p := range probes {
		hit := false
		for _, z := range []float64{s.Player.Z, p.z} {
			if z == 0 {
				continue
			}
			if id := interiorAt(p.x, p.y, z); id > 0 && int64(id) == in {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		wrMu.Lock()
		if pr := canonicalPropertyLocked(p.propID); pr != nil && pr.InteriorID == 0 {
			pr.InteriorID = in
			pr.DoorX, pr.DoorY, pr.DoorZ = s.Player.X, s.Player.Y, s.Player.Z
			pr.Revision++
			saveWorldLocked()
			accessIdx = nil
		}
		wrMu.Unlock()
		docWrite("staff", fmt.Sprintf("%s: its interior is %d (the game puts its listed spot in the interior %s is standing in); its marker is the door they came in by", p.name, in, playerName()))
		return
	}
}
