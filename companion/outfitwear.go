package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

// (2.1.28) What people wear: the game's own clothing pieces, and how people react to a revealing outfit.
//
//   - Worn pieces: ViceNet.asi can't list what a person has on. Hot-CofVIe can (one person at a time, the pieces with
//     ids). A mod sends that list here (POST /api/v1/actors/{id}/worn, short ids) and ViceNet names every piece from
//     the game's clothing catalogue (gamedata\runtime\items\clothing.tsv). The named pieces are then what everyone
//     sees on that person, ahead of the Vision model's description, and the Vision model isn't asked about them.
//   - Revealing outfits: a bikini, lingerie, underwear, topless or naked (from the worn pieces, the description, or a
//     mod's status like Hot-CofVIeNet's "topless") somewhere people don't dress like that (not a beach, pool, strip
//     club, nightclub, spa or someone's home). Everyone near sees "dressed revealingly for here" next to them, and
//     the people around react once (an event) for that person in that place.

type wornSet struct {
	Names  []string
	Street bool // they also have street clothes on that have no ids (unnamed)
	At     time.Time
}

var (
	wornMu sync.Mutex
	worn   = map[string]wornSet{} // actor key ("player" for the player) -> what they have on
)

func wornKey(id string) string {
	if id == "" {
		return ""
	}
	if id == "player" {
		return "player"
	}
	if k := memKey(id); k != "" {
		return k
	}
	return strings.ToLower(id)
}

// wornNames: the named pieces someone has on ("" when no mod sent a list).
func wornNames(id string) string {
	wornMu.Lock()
	ws, ok := worn[wornKey(id)]
	wornMu.Unlock()
	if !ok || len(ws.Names) == 0 {
		return ""
	}
	t := strings.Join(ws.Names, ", ")
	if ws.Street {
		t += ", plus street clothes"
	}
	return t
}

func hasWornList(id string) bool {
	wornMu.Lock()
	defer wornMu.Unlock()
	_, ok := worn[wornKey(id)]
	return ok
}

func apiWorn(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("POST /api/v1/actors/{id}/worn", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Items  []string `json:"items"`  // short ids (8 hex digits), as Hot-CofVIe shows them
			Street bool     `json:"street"` // they also wear unnamed street clothes
		}
		if readJSON(r, &in) != nil {
			fail(w, 400, "bad JSON")
			return
		}
		ws := wornSet{Street: in.Street, At: time.Now()}
		var unknown []string
		for _, it := range in.Items {
			id := strings.ToUpper(strings.TrimSpace(it))
			if len(id) > 8 {
				id = id[len(id)-8:]
			}
			if n := clothingName(id); n != "" {
				ws.Names = append(ws.Names, n)
			} else if id != "" {
				unknown = append(unknown, id)
			}
		}
		key := wornKey(r.PathValue("id"))
		if key == "" {
			fail(w, 400, "unknown actor")
			return
		}
		wornMu.Lock()
		if key == "player" { // (2.1.38) a new piece list for the player: checked against a picture again
			if old := worn[key]; strings.Join(old.Names, "|") != strings.Join(ws.Names, "|") || old.Street != ws.Street {
				notePlayerClaim()
			}
		}
		if len(in.Items) == 0 && !in.Street {
			delete(worn, key)
		} else {
			worn[key] = ws
		}
		wornMu.Unlock()
		ok(w, map[string]any{"named": ws.Names, "unknown": unknown})
	})
	h("GET /api/v1/actors/{id}/worn", func(w http.ResponseWriter, r *http.Request) {
		wornMu.Lock()
		ws := worn[wornKey(r.PathValue("id"))]
		wornMu.Unlock()
		ok(w, map[string]any{"items": ws.Names, "street": ws.Street})
	})
}

// ---- revealing outfits

var (
	nakedRe     = regexp.MustCompile(`(?i)\b(naked|nude|nothing on|bottomless|nothing on below the waist)\b`)
	revealingRe = regexp.MustCompile(`(?i)\b(topless|bikini|lingerie|underwear|bra\b|bralette|panties|thong|g-string|briefs|boxers|swimsuit|one-piece swim|pasties|fishnets?|see-through|sheer|micro ?skirt|booty shorts|pasty|nipple|in a towel|towel\b)`)
	shirtlessRe = regexp.MustCompile(`(?i)\bshirtless\b`)
)

// revealingLevel: 2 naked, 1 revealing (swimwear, underwear, topless...), 0 dressed.
func revealingLevel(text string, male bool) int {
	switch {
	case text == "":
		return 0
	case nakedRe.MatchString(text):
		return 2
	case revealingRe.MatchString(text):
		return 1
	case shirtlessRe.MatchString(text) && !male:
		return 1
	}
	return 0
}

// dressedNormallyHere: a place where swimwear or less is normal.
func dressedNormallyHere(x, y float64, interior int64) bool {
	l := nearestPlaces(x, y, 1, nil)
	if len(l) == 0 {
		return false
	}
	p := l[0]
	if dist2(p.X, p.Y, x, y) > 90*90 {
		return false
	}
	s := strings.ToLower(p.Name + " " + p.Category)
	for _, w := range []string{"beach", "pool", "strip", "gentlemen", "nightclub", "club", "spa", "sauna", "marina", "pier", "boardwalk", "surf", "lagoon", "motel", "hotel", "apartment", "residence", "house", "home", "condo", "tattoo"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

func dist2(ax, ay, bx, by float64) float64 { return (ax-bx)*(ax-bx) + (ay-by)*(ay-by) }

// outfitTextFor: everything known about what someone has on (pieces, description, a mod's status on them).
func outfitTextFor(id string) string {
	if id == "player" {
		return strings.TrimSpace(playerWearing() + " " + statusTagOf("player"))
	}
	return strings.TrimSpace(wearingOf(id) + " " + statusTagOf(id))
}

// revealLevelOf (2.1.38): how revealing someone is. For the player with the picture check on, a mod's word counts
// only once a picture agrees (or says otherwise): until then it's 0, so nobody reacts to "naked" in a black suit.
func revealLevelOf(id string, male bool) int {
	if id == "player" && playerCoverCheckOn() {
		if revealingLevel(rawPlayerClaimText(), male) == 0 {
			return revealingLevel(outfitTextFor(id), male)
		}
		lvl, ok := playerPictureLevel(male)
		if !ok {
			return 0
		}
		return lvl
	}
	return revealingLevel(outfitTextFor(id), male)
}

// revealingNote: "; dressed revealingly for here" (or "; naked in public") when it fits, else "".
func revealingNote(id string, male bool, x, y float64, interior int64) string {
	if w := workOutfitNoteFor(id); w != "" {
		return w // (2.2.10) the job's outfit at work isn't "dressed revealingly": it's their uniform
	}
	lvl := revealLevelOf(id, male)
	if lvl == 0 || dressedNormallyHere(x, y, interior) {
		return ""
	}
	if lvl == 2 {
		return "; naked in public: people stare, react, film, call it out"
	}
	return "; dressed revealingly for here (swimwear/underwear-level, not beach or club clothes): people notice and react"
}

var revealSeen = map[string]time.Time{}

// checkRevealing (every few seconds): someone revealing where it isn't normal, with people around: one event
// for that person there (again after 20 minutes, or in another place), so the people near react in character.
func checkRevealing(s *Snapshot) {
	if s == nil {
		return
	}
	type who struct {
		id, name string
		male     bool
		x, y, z  float64
		in       int64
	}
	var list []who
	pl := s.Player
	if !pl.Veh {
		list = append(list, who{"player", playerName(), pl.Male, pl.X, pl.Y, pl.Z, pl.Interior})
	}
	for _, p := range s.Peds {
		if p.Dead || !p.Human || p.Veh || s.distToPlayer(p) > 40 {
			continue
		}
		n := npcSnapshot(p.ID)
		if n.Key == "" {
			continue
		}
		list = append(list, who{p.ID, n.Name, p.Male, p.X, p.Y, p.Z, intOf(p)})
	}
	for _, w := range list {
		lvl := revealLevelOf(w.id, w.male)
		if lvl == 0 || dressedNormallyHere(w.x, w.y, w.in) {
			continue
		}
		if lvl == 1 && workOutfitNoteFor(w.id) != "" {
			continue // (2.2.10) the job's outfit, at work: their uniform, not news
		}
		where := describeLocation(w.x, w.y, w.in)
		k := wornKey(w.id) + "|" + where
		if t, ok := revealSeen[k]; ok && time.Since(t) < 20*time.Minute {
			continue
		}
		watchers := 0
		for _, q := range s.Peds {
			if q.Human && !q.Dead && q.ID != w.id && dist(q.X, q.Y, q.Z, w.x, w.y, w.z) < 15 {
				watchers++
			}
		}
		if watchers == 0 {
			continue
		}
		revealSeen[k] = time.Now()
		what := outfitTextFor(w.id)
		if len([]rune(what)) > 140 {
			what = string([]rune(what)[:137]) + "..."
		}
		how := "dressed revealingly"
		if lvl == 2 {
			how = "naked"
		}
		addEvent(s, "revealing_outfit", "reveal-"+wornKey(w.id), 20*time.Minute, 3,
			fmt.Sprintf("%s is out %s at %s (%s), where people don't dress like that", w.name, how, where, what),
			w.x, w.y, w.z, []string{w.id}, true)
	}
}

func playerMale() bool {
	s := currentWorld()
	return s == nil || s.Player.Male
}
