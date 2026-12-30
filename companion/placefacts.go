package main

// (2.4.4) What a building really is, from the World Registry: its designation (what the player uses it for), who
// owns and runs it, who may go in, where it is. It overrides the game's name and kind of place: Leaf Links Golf Club
// bought and made a private residence is a home, so nobody comes to sell a golf-club contract there, and Paige,
// visiting, knows it's Jason's house.

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

var designations = []string{"Private Residence", "Secondary Residence", "Corporate Headquarters", "Private Office", "Crew Headquarters",
	"Warehouse", "Investment Property", "Security Headquarters", "Commercial Property", "Entertainment Venue", "Vacant Property", "Other"}

func isResidenceDesignation(d string) bool {
	return strings.Contains(strings.ToLower(d), "residence")
}

// propertyResidential: a home now (its designation, or its access, or its type).
func propertyResidential(p WRProperty) bool {
	if p.Designation != "" {
		return isResidenceDesignation(p.Designation)
	}
	return p.Access == "private_residence" || strings.Contains(strings.ToLower(p.Type), "residen")
}

// registryFactsLocked: one plain line about the building.
func registryFactsLocked(p WRProperty) string {
	var b strings.Builder
	what := strings.ReplaceAll(firstNonEmpty(p.Type, "building"), "_", " ")
	if p.Designation != "" {
		what = strings.ToLower(p.Designation)
	}
	owner := ownerNameLocked(p.OwnerID)
	if p.OwnerID == "player" {
		owner = playerName()
	}
	fmt.Fprintf(&b, "%s is a %s", p.Name, what)
	if owner != "" {
		fmt.Fprintf(&b, ", owned by %s", owner)
		if p.OwnerType != "" && p.OwnerType != "player" && p.OwnerType != "individual" {
			fmt.Fprintf(&b, " (%s)", strings.ReplaceAll(p.OwnerType, "_", " "))
		}
	}
	if p.ManagerID != "" && p.ManagerID != p.OwnerID {
		if m := ownerNameLocked(p.ManagerID); m != "" {
			fmt.Fprintf(&b, ", run by %s", m)
		}
	}
	if p.Access != "" {
		fmt.Fprintf(&b, "; access: %s", strings.ReplaceAll(p.Access, "_", " "))
	}
	if p.District != "" {
		fmt.Fprintf(&b, "; in %s", p.District)
	}
	b.WriteString(".")
	if p.DesignationNote != "" {
		b.WriteString(" " + strings.TrimSpace(p.DesignationNote))
	}
	return b.String()
}

// propertyNamed: the registry building of a place, by name (and where it is, when known).
func propertyNamedLocked(place string, x, y float64) (WRProperty, bool) {
	k := strings.ToLower(workplaceName(place))
	var best WRProperty
	bestD := math.Inf(1)
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if !effectiveLocked("property", id, &p) {
			continue
		}
		hit := strings.EqualFold(workplaceName(p.Name), k) || strings.EqualFold(workplaceName(p.Place), k)
		for _, b := range p.Businesses {
			hit = hit || strings.EqualFold(workplaceName(b.Name), k)
		}
		if !hit {
			continue
		}
		d := 0.0
		if x != 0 || y != 0 {
			d = math.Hypot(p.X-x, p.Y-y)
		}
		if d < bestD {
			best, bestD = p, d
		}
	}
	return best, bestD < math.Inf(1) && bestD < 400
}

// registryPlaceInfo: the facts for a place by name (for IntelEngine's visits).
func registryPlaceInfo(place string) string {
	if !C().WorldRegistry || place == "" {
		return ""
	}
	x, y, _ := bizPlaceXY(place)
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	p, ok := propertyNamedLocked(place, x, y)
	if !ok {
		return ""
	}
	return registryFactsLocked(p)
}

// placeIsResidence: the place is a home now (by the registry).
func placeIsResidence(place string) bool {
	if !C().WorldRegistry || place == "" {
		return false
	}
	x, y, _ := bizPlaceXY(place)
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	p, ok := propertyNamedLocked(place, x, y)
	return ok && propertyResidential(p)
}

// worldPlaceNote: for someone at (or by) a building the player owns or has designated: what it is now.
func worldPlaceNote(n NPC) []string {
	s := currentWorld()
	if s == nil || n.ID == "" || !C().WorldRegistry {
		return nil
	}
	me, ok := s.ped(n.ID)
	if !ok {
		return nil
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	var best WRProperty
	bestD := 70.0
	for _, a := range accessIndexLocked() { // the player's own places first (few)
		if d := math.Hypot(a.x-me.X, a.y-me.Y); d < bestD {
			var p WRProperty
			if effectiveLocked("property", a.propID, &p) {
				best, bestD = p, d
			}
		}
	}
	if best.ID == "" {
		return nil
	}
	line := "[THIS PLACE] " + registryFactsLocked(best) + " That's what it is now, whatever it used to be called or used for (a sign, the map or its old name don't change that)."
	if best.OwnerID == "player" && propertyResidential(best) {
		line += " It's " + playerName() + "'s home, where " + playerName() + " lives."
	}
	if best.OwnerID == "player" {
		var ts []string
		for _, t := range tenantsLocked(best) {
			ts = append(ts, t.Name)
		}
		if len(ts) > 0 {
			line += " " + playerName() + " is the landlord: " + strings.Join(ts, ", ") + " rent their space from " + playerName() + "."
		}
	}
	return []string{line}
}

// placeNoRevenue (2.4.5): the place is a building of the player's designated a home, an office or a headquarters:
// the people working there (a housekeeper, security, an assistant) bring in no takings.
func placeNoRevenue(place string) bool {
	if !C().WorldRegistry || place == "" {
		return false
	}
	x, y, _ := bizPlaceXY(place)
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	p, ok := propertyNamedLocked(place, x, y)
	if !ok || p.OwnerID != "player" {
		return false
	}
	switch p.Designation {
	case "Private Residence", "Secondary Residence", "Private Office", "Corporate Headquarters", "Crew Headquarters", "Security Headquarters":
		return true
	}
	return false
}

// propertyStaffNote (2.4.5): the property manager of a building of the player's knows the job (the owner, the staff,
// the tenants and the rent); the staff working at that building know who their manager is.
func propertyStaffNote(n NPC) []string {
	if !C().WorldRegistry || n.Key == "" {
		return nil
	}
	var staffAt []Employee
	work := ""
	for _, e := range activeEmployees() {
		staffAt = append(staffAt, e)
		if e.Key == n.Key {
			work = strings.ToLower(workplaceName(e.WorkName))
		}
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	ids := map[string]bool{}
	if n.VNID != "" {
		for _, x := range actorIDsForVNLocked(n.VNID) {
			ids[x] = true
		}
	}
	var out []string
	for _, pid := range wrSortedPropIDsLocked() {
		var p WRProperty
		if !effectiveLocked("property", pid, &p) || p.OwnerID != "player" {
			continue
		}
		names := map[string]bool{strings.ToLower(workplaceName(p.Name)): true, strings.ToLower(workplaceName(p.Place)): true}
		var crew []string
		for _, e := range staffAt {
			if names[strings.ToLower(workplaceName(e.WorkName))] && e.Key != n.Key {
				crew = append(crew, e.Name+" ("+e.Role+")")
			}
		}
		if p.ManagerID != "" && ids[p.ManagerID] {
			var b strings.Builder
			fmt.Fprintf(&b, "[YOUR JOB] You're the property manager of %s for %s: you know %s personally (they own it and you answer to them), and you can call them about the building.", p.Name, playerName(), playerName())
			if len(crew) > 0 {
				fmt.Fprintf(&b, " The staff there, who answer to you: %s.", strings.Join(crew, ", "))
			}
			rent := 0
			var ts []string
			for _, t := range tenantsLocked(p) {
				ts = append(ts, t.Name)
				rent += rentPerTenant(p, t)
			}
			if len(ts) > 0 {
				fmt.Fprintf(&b, " Tenants: %s, paying $%s a day in rent in all.", strings.Join(ts, ", "), commas(rent))
			} else {
				b.WriteString(" No tenants pay rent there now.")
			}
			out = append(out, b.String())
			continue
		}
		if work != "" && names[work] && p.ManagerID != "" {
			if m := ownerNameLocked(p.ManagerID); m != "" {
				out = append(out, fmt.Sprintf("[YOUR WORKPLACE] %s owns %s and employs you; your manager there is %s, the property manager.", playerName(), p.Name, m))
			}
		}
	}
	return out
}

// ---------------------------------------------------------------- the player's places as destinations (2.4.5)

// propertyWords: what someone calls a kind of place, and the designations (or kinds of building) it means.
var propertyWords = []struct {
	words []string
	des   []string
	types []string
}{
	{[]string{"office", "offices"}, []string{"Private Office", "Corporate Headquarters"}, []string{"office"}},
	{[]string{"house", "home", "place", "mansion", "residence", "crib", "pad", "apartment", "condo", "villa"}, []string{"Private Residence", "Secondary Residence"}, []string{"residen", "house", "apartment"}},
	{[]string{"warehouse", "storage", "garage"}, []string{"Warehouse"}, []string{"warehouse", "garage"}},
	{[]string{"crew headquarters", "crew hq", "clubhouse", "hideout"}, []string{"Crew Headquarters"}, nil},
	{[]string{"headquarters", "hq", "head office"}, []string{"Corporate Headquarters", "Crew Headquarters", "Security Headquarters"}, nil},
	{[]string{"club", "nightclub", "venue", "bar", "lounge"}, []string{"Entertainment Venue"}, []string{"nightlife", "club", "bar"}},
	{[]string{"investment", "rental"}, []string{"Investment Property"}, nil},
}

var possessiveRe = regexp.MustCompile(`(?i)^(?:the\s+)?(your|my|his|her|the player's|[a-z]+'s)\s+(other\s+)?(.+?)$`)

// playerPropertyPlace: "your office", "Jason's house", "my warehouse" (allowMy: "my" is the player's own, as in the
// player's own words), "your other property": one of the player's buildings or businesses, by its designation or
// kind, nearest the player first ("other": not the one nearest).
func playerPropertyPlace(q string, allowMy bool) (Place, WRProperty, bool) {
	if !C().WorldRegistry {
		return Place{}, WRProperty{}, false
	}
	m := possessiveRe.FindStringSubmatch(ownPlaceWords(strings.TrimSpace(q)))
	if m == nil {
		return Place{}, WRProperty{}, false
	}
	who, other, what := strings.ToLower(m[1]), m[2] != "", strings.ToLower(strings.TrimSpace(m[3]))
	pn := strings.ToLower(strings.Fields(playerName() + " x")[0])
	switch {
	case who == "your" || who == "the player's" || who == pn+"'s" || who == strings.ToLower(playerName())+"'s":
	case who == "my" && allowMy:
	default:
		return Place{}, WRProperty{}, false
	}
	var des, types []string
	anyKind := what == "property" || what == "building" || what == "properties" || what == "place of business"
	for _, w := range propertyWords {
		for _, x := range w.words {
			if what == x || strings.HasSuffix(what, " "+x) {
				des, types = w.des, w.types
			}
		}
	}
	if des == nil && !anyKind {
		return playerPropertyByName(what)
	}
	s := currentWorld()
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	type cand struct {
		p     WRProperty
		d     float64
		score int
	}
	var cs []cand
	for _, pid := range wrSortedPropIDsLocked() {
		var p WRProperty
		if !effectiveLocked("property", pid, &p) || (p.X == 0 && p.Y == 0) {
			continue
		}
		mine := p.OwnerID == "player"
		for _, b := range p.Businesses {
			mine = mine || b.OwnerID == "player" || b.Operator == "player"
		}
		if !mine {
			continue
		}
		sc := 0
		if anyKind {
			sc = 1
		}
		for i, d := range des {
			if p.Designation == d {
				sc = 10 - i
			}
		}
		if sc == 0 && p.Designation == "" {
			hay := strings.ToLower(p.Type + " " + p.Name)
			for _, t := range types {
				if strings.Contains(hay, t) {
					sc = 2
				}
			}
		}
		if sc == 0 {
			continue
		}
		d := 0.0
		if s != nil {
			d = math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y)
		}
		cs = append(cs, cand{p, d, sc})
	}
	if len(cs) == 0 {
		return Place{}, WRProperty{}, false
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].score != cs[j].score {
			return cs[i].score > cs[j].score
		}
		return cs[i].d < cs[j].d
	})
	pick := cs[0]
	if other {
		if len(cs) < 2 {
			return Place{}, WRProperty{}, false
		}
		// "the other one": not the one the player is at or nearest
		sort.SliceStable(cs, func(i, j int) bool { return cs[i].d < cs[j].d })
		pick = cs[1]
	}
	return Place{X: pick.p.X, Y: pick.p.Y, Z: pick.p.Z, Name: pick.p.Name, District: pick.p.District, Category: "property"}, pick.p, true
}

// playerPropertyByName: a building or business of the player's by its name.
func playerPropertyByName(q string) (Place, WRProperty, bool) {
	if !C().WorldRegistry {
		return Place{}, WRProperty{}, false
	}
	k := strings.ToLower(workplaceName(ownPlaceName(strings.TrimSpace(q))))
	if k == "" {
		return Place{}, WRProperty{}, false
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	for _, pid := range wrSortedPropIDsLocked() {
		var p WRProperty
		if !effectiveLocked("property", pid, &p) || (p.X == 0 && p.Y == 0) {
			continue
		}
		hit := p.OwnerID == "player" && (strings.EqualFold(workplaceName(p.Name), k) || strings.EqualFold(workplaceName(p.Place), k))
		for _, b := range p.Businesses {
			if (b.OwnerID == "player" || b.Operator == "player") && strings.EqualFold(workplaceName(b.Name), k) {
				hit = true
			}
		}
		if hit {
			return Place{X: p.X, Y: p.Y, Z: p.Z, Name: p.Name, District: p.District, Category: "property"}, p, true
		}
	}
	return Place{}, WRProperty{}, false
}

// ArrangeMeeting (2.4.5): a meeting at one of the player's properties, with the person talking and anyone they
// bring: each goes there the way any meeting works (scheduleMeeting: the map waypoint, the walk or drive, a
// respawn there when the player comes near), and each knows whose place it is and why they're there.
func init() {
	actionDefs = append(actionDefs, &ActionDef{Name: "ArrangeMeeting", Category: "Social", DefaultOn: true,
		Params:      `{"property": "which of the player's properties: \"my office\", \"my house\", \"my warehouse\", \"my headquarters\", \"my other property\", or its name", "with": "optional: other people you bring, by name, comma-separated (people you know)", "purpose": "what the meeting is about, a few words", "time": "\"now\" or a later game time (the meeting waits there until the player comes)"}`,
		Description: "The player asked to meet at one of THEIR properties (their office, house, warehouse, headquarters) or to bring someone there: agree and go there (with anyone they asked you to bring).",
		Effect:      "a meeting at the player's property: you (and those you bring) go there and wait; the player gets a waypoint", When: "the player owns property and asked to meet at it",
		eligible: func(p Ped, n NPC, s *Snapshot) bool {
			return !n.Police && !(n.Following || p.Follower) && !p.Combat && playerOwnsSomething()
		},
		run: func(s *Snapshot, n NPC, prm map[string]string) string {
			res, err := arrangeMeeting(n, prm["property"], prm["with"], prm["purpose"])
			if err != nil {
				prm["_failed"] = err.Error()
				publish("action", n.Name, "ArrangeMeeting: "+err.Error(), nil)
				return ""
			}
			return res
		}})
}

func arrangeMeeting(n NPC, property, with, purpose string) (string, error) {
	pl, pr, ok := playerPropertyPlace(property, true)
	if !ok {
		pl, pr, ok = playerPropertyByName(property)
	}
	if !ok {
		return "", fmt.Errorf("%q isn't one of %s's properties", property, playerName())
	}
	if pr.ProviderRemovedBy != "" {
		return "", fmt.Errorf("%s isn't there any more", pr.Name)
	}
	purpose = strings.TrimSpace(purpose)
	who := []NPC{n}
	for _, w := range strings.Split(with, ",") {
		w = strings.TrimSpace(w)
		if w == "" {
			continue
		}
		k, _ := resolvePerson(n, w)
		if k == "" || k == "player" {
			continue
		}
		o, found := personaByKey(k)
		if !found || o.Deceased || o.Following || o.Guard || o.Key == n.Key {
			continue // dead, already with the player, or unknown: not brought
		}
		if v := visitOf(o.Key); v != nil && v.State != "arrived" && v.State != "failed" {
			continue // on their way somewhere already: no second trip
		}
		who = append(who, o)
	}
	what := strings.ToLower(firstNonEmpty(pr.Designation, strings.ReplaceAll(pr.Type, "_", " "), "property"))
	var names []string
	for _, o := range who {
		if old := pendingMeeting(o.Key); old != nil && strings.EqualFold(old.Place, pl.Name) {
			names = append(names, o.Name) // already meeting there: not twice
			continue
		}
		if _, err := scheduleMeeting(o, pl.Name); err != nil {
			continue
		}
		names = append(names, o.Name)
		why := ""
		if purpose != "" {
			why = " What it's about: " + purpose + "."
		}
		addMemory(o.Key, fmt.Sprintf("You're meeting %s at %s, %s's %s (it's theirs).%s", playerName(), pr.Name, playerName(), what, why))
	}
	if len(names) == 0 {
		return "", fmt.Errorf("nobody could go to %s now", pr.Name)
	}
	return strings.Join(names, " and ") + " will meet you at " + pr.Name, nil
}
