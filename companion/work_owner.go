package main

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

var workRoleEvidence = regexp.MustCompile("(?i)\\b(bartender|barista|bellhop|concierge|receptionist|cashier|shopkeeper|clerk|server|waiter|waitress|cook|chef|baker|pastry chef|bouncer|security guard|doorman|front desk|housekeep\\w*|deli worker|store manager|shop assistant|sales ?(?:clerk|assistant|associate)|counter (?:staff|worker)|attendant|works? at|on (?:the )?shift|on duty)\\b")
var ownerMeetingAsk = regexp.MustCompile("(?i)\\b(?:introduce|meet|see|speak (?:to|with)|talk (?:to|with)|bring|call|set up|arrange|connect)\\b.{0,65}\\b(?:owner|landlord|boss|proprietor)\\b")

// (2.3.6) asking for the manager / the owner of the business ("can I speak to your manager?", "who's in charge
// here?", "I want to make the owner an offer")
var managerAsk = regexp.MustCompile(`(?i)\b(?:your|the) (?:manager|supervisor|shift lead)\b|\bwho(?:'s| is) (?:in charge|running (?:this|the) place|the manager)\b|\bwhoever (?:runs|is in charge of) (?:this|the) place\b`)
var ownerAsk = regexp.MustCompile(`(?i)\b(?:call|get|speak (?:to|with)|talk (?:to|with)|meet|see|arrange|set up|bring|tell|ask)\b.{0,60}\b(?:the|your) (?:owner|boss|proprietor)\b|\b(?:person|guy|lady|woman|man) who owns (?:this|the) (?:place|business|restaurant|bar|shop|store|club|hotel)\b|\bmake the owner an offer\b|\bbuy this (?:place|business|restaurant|bar|shop|store|club|hotel)\b`)

type workplaceOwner struct {
	property  WRProperty
	site      string
	owner     ActorView // (2.3.6) the business's owner (not the building's)
	statement string
	business  WRBusinessRef // (2.3.6)
	role      string        // worker | manager | owner
}

func workplaceName(s string) string {
	s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "the ")
	return strings.TrimSuffix(s, "s")
}

func knownWorkProperty(name string, x, y float64) (WRProperty, bool) {
	if strings.TrimSpace(name) == "" {
		return WRProperty{}, false
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	found := ""
	best := math.Inf(1)
	for _, id := range wrSortedPropIDsLocked() {
		p, ok := effectivePropLocked(id)
		if !ok || (workplaceName(p.Name) != workplaceName(name) && workplaceName(p.Place) != workplaceName(name)) {
			continue
		}
		d := math.Hypot(p.X-x, p.Y-y)
		if (x != 0 || y != 0) && d >= 90 {
			continue
		}
		if d < best {
			best, found = d, id
		}
	}
	var out WRProperty
	if found != "" {
		effectiveLocked("property", found, &out)
	}
	return out, out.ID != ""
}

func explicitWorkMarker(n NPC) (Place, bool) {
	// (2.5.14) their occupation only: a bio's story names other people's places too ("her cousin works at Aleja's
	// Cafe"), and any place named there became their own workplace
	text := n.Occupation
	if n.Bio != nil {
		text += " " + n.Bio.Occupation
	}
	if !workRoleEvidence.MatchString(text) {
		return Place{}, false
	}
	low := strings.ToLower(text)
	var best Place
	for _, p := range places {
		name := workplaceName(p.Name)
		if len(name) < 7 || len(name) <= len(workplaceName(best.Name)) {
			continue
		}
		// This matches singular/plural map aliases such as Gemini Tower(s).
		if strings.Contains(low, " "+name) {
			best = p
		}
	}
	return best, best.Name != ""
}

func lobbyBusinessKind(role string) string {
	role = strings.ToLower(role)
	switch {
	case strings.Contains(role, "bartender"):
		return "Bar"
	case strings.Contains(role, "barista"):
		return "Coffee Shop"
	case strings.Contains(role, "deli"):
		return "Deli"
	case strings.Contains(role, "waiter"), strings.Contains(role, "waitress"), strings.Contains(role, "chef"), strings.Contains(role, "server"), strings.Contains(role, "cook"):
		return "Restaurant"
	case strings.Contains(role, "cashier"), strings.Contains(role, "shopkeeper"):
		return "Shop"
	}
	return ""
}

func observedWorkMarker(s *Snapshot, n NPC) (Place, string, bool) {
	if s == nil || n.ID == "" {
		return Place{}, "", false
	}
	ped, live := s.ped(n.ID)
	if !live || ped.Dead || ped.Veh || s.distToPlayer(ped) > 35 {
		return Place{}, "", false
	}
	role := currentRole(n)
	sc := scenarioName(ped.Scnt)
	// (2.4.2) the game's service staff at their post (REL_SERVICE, in a scenario) work there too, whatever their
	// generated job says (Felipe Moreno at a desk in Vice Vinyl was "a car salesperson": no workplace, so he made
	// himself the manager). (2.5.2) The game's service staff work there in or out of a scenario (a receptionist
	// standing behind the desk can be asked what business they work for); anyone else needs a work scenario.
	staffAtPost := groupName(uint32(ped.Grp)) == "REL_SERVICE"
	if !staffAtPost && (!ped.Scen || (!workRoleEvidence.MatchString(role) && !workRoleEvidence.MatchString(strings.ReplaceAll(sc, "_", " ")))) {
		return Place{}, "", false
	}
	kind := lobbyBusinessKind(firstNonEmpty(role, sc))
	// (2.5.2) inside an interior a registered property is known by (its interior recorded): that property
	if ped.Int != nil && *ped.Int > 0 {
		if pl, ok := propertyPlaceForInterior(*ped.Int, ped.X, ped.Y); ok {
			if kind == "" || strings.Contains(strings.ToLower(role), "bellhop") || !isLodging(pl) {
				return pl, "", true
			}
			return pl, kind, true
		}
	}
	var best Place
	score := 65.0
	// (2.3.8) the place they're standing in wins: a bartender in the bar of a hotel works at the bar, not at the
	// hotel tower down the street (the hotel bonus picked Aida Towers for Champanhe Hotel Bello's bartender)
	here, hd := nearestPlace(ped.X, ped.Y)
	for _, p := range nearestPlaces(ped.X, ped.Y, 30, nil) {
		d := math.Hypot(p.X-ped.X, p.Y-ped.Y)
		if p.Name == here.Name && hd <= 25 {
			d -= 40
		}
		if p.Z != 0 && math.Abs(p.Z-ped.Z) > 12 {
			continue
		}
		category := strings.ToLower(p.Category)
		if strings.Contains(category, "hotel") && (strings.Contains(strings.ToLower(role), "hotel") || kind != "") {
			d -= 16
		} else if kind != "" && strings.Contains(category, strings.ToLower(kind)) {
			d -= 12
		} else if !strings.Contains(category, "hotel") && !strings.Contains(category, "restaurant") && !strings.Contains(category, "shop") && !strings.Contains(category, "bar") && !strings.Contains(category, "business") && !strings.Contains(category, "apartments") &&
			!strings.Contains(category, "food") && !strings.Contains(category, "drink") && !strings.Contains(category, "gas station") && !strings.Contains(category, "services") && !strings.Contains(category, "entertainment") {
			// (2.3.6) cafés, bakeries and restaurants ("Food & Drink"), gas stations, services and venues are
			// workplaces too: a shopkeeper behind The Baker's Rack's counter wasn't recognised as working there
			continue
		}
		if d < score {
			score, best = d, p
		}
	}
	if best.Name == "" {
		return Place{}, "", false
	}
	if kind == "" || strings.Contains(strings.ToLower(role), "bellhop") || !isLodging(best) {
		return best, "", true
	}
	return best, kind, true
}

func npcWorkplaceOwner(n NPC, s *Snapshot) (workplaceOwner, bool) {
	if n.Key == "" || n.Deceased || !C().WorldRegistry {
		return workplaceOwner{}, false
	}
	if b, p, role, ok := bizRoleOf(n); ok { // (2.3.6) the owner or the manager of a business: theirs first
		return describeWorkOwner(p, b.Name, n, role), true
	}
	// (2.5.0) a workplace already established by identity: the player's employee's business or building, or the
	// business they were seen working for (not worked out again from a name each time they speak)
	if e, ok := employeeByKey(n.Key); ok && e.Status == "active" {
		if e.BusinessID != "" {
			if b, p, ok := businessByID(e.BusinessID); ok {
				return describeWorkOwner(p, b.Name, n, "worker"), true
			}
		}
		if e.PropertyID != "" {
			if p, ok := propertyByID(e.PropertyID); ok {
				return describeWorkOwner(p, firstNonEmpty(e.WorkName, p.Name), n, "worker"), true
			}
		}
	} else if n.ObservedWorkBusinessID != "" {
		// (2.5.14) where they were once seen working, only while it fits their occupation or they're there now
		if b, p, ok := businessByID(n.ObservedWorkBusinessID); ok && (workFitsJob(n, b.Name, p.X, p.Y) || seenWorkingAt(s, n, p.X, p.Y)) {
			return describeWorkOwner(p, b.Name, n, "worker"), true
		}
	}
	var name, kind string
	var x, y, z float64
	employed := false
	if e, ok := employeeByKey(n.Key); ok && e.Status == "active" {
		name, x, y, z, employed = e.WorkName, e.WorkX, e.WorkY, e.WorkZ, true
	} else if p, ok := explicitWorkMarker(n); ok {
		name, x, y, z = p.Name, p.X, p.Y, p.Z
	} else if wp, ok := workplaceOf(n); ok && wp.LocationName != "" && (wp.LocationCoords[0] != 0 || wp.LocationCoords[1] != 0) {
		name, x, y, z = wp.LocationName, wp.LocationCoords[0], wp.LocationCoords[1], wp.LocationCoords[2]
	}
	// (2.5.14) a workplace from their usual day or a marker that goes against their occupation isn't theirs (a mechanic
	// isn't told he works at a café): only the player's own hiring, or being seen at work there now, overrides that
	if name != "" && !employed && !n.WorkSet && !workFitsJob(n, name, x, y) && !seenWorkingAt(s, n, x, y) { // WorkSet: the player gave them this workplace
		name = ""
	}
	if name == "" && n.ObservedWorkProperty != "" {
		if p, ok := propertyByID(n.ObservedWorkProperty); ok && (workFitsJob(n, firstNonEmpty(n.ObservedWorkSite, p.Name), p.X, p.Y) || seenWorkingAt(s, n, p.X, p.Y)) {
			return describeWorkOwner(p, n.ObservedWorkSite, n, "worker"), true
		}
	}
	observed := false
	if name == "" {
		p, k, ok := observedWorkMarker(s, n)
		if !ok {
			return workplaceOwner{}, false
		}
		name, x, y, z, kind, observed = p.Name, p.X, p.Y, p.Z, k, true
	}
	p, ok := knownWorkProperty(name, x, y)
	if !ok {
		p, ok = propertyAtZ(x, y, z, name, 40)
		if !ok {
			return workplaceOwner{}, false
		}
	}
	site := p.Name
	if !strings.EqualFold(workplaceName(name), workplaceName(p.Name)) && !strings.EqualFold(workplaceName(name), workplaceName(p.Place)) {
		site = name // (2.3.6) a business by its own name inside a building called something else
	}
	if kind != "" {
		site = workBusinessInside(p, kind)
	}
	if observed && (n.ObservedWorkProperty != p.ID || n.ObservedWorkSite != site || n.ObservedWorkBusinessID == "") {
		bid := ""
		if b, ok := ensureBusinessLeadership(p.ID, site); ok { // (2.5.0) the business itself, by its ID
			bid = b.ID
		}
		withNPC(n.Key, func(n *NPC) {
			n.ObservedWorkProperty, n.ObservedWorkSite, n.ObservedWorkBusinessID = p.ID, site, bid
		})
		saveNPCStore()
	}
	return describeWorkOwner(p, site, n, "worker"), true
}

func workBusinessInside(p WRProperty, kind string) string {
	wrMu.Lock()
	defer wrMu.Unlock()
	for _, b := range p.Businesses {
		if strings.Contains(strings.ToLower(b.Name), strings.ToLower(kind)) {
			return b.Name
		}
	}
	live := wr.Props[p.ID]
	if live == nil {
		return p.Name
	}
	id := "business:service:" + p.ID + ":" + slug(kind)
	for _, b := range live.Businesses {
		if b.ID == id {
			return b.Name
		}
	}
	names := []string{"Palmetto", "Mariner", "Delphino", "Crown", "Coral", "Meridian", "Biscayne"}
	name := names[hashStr(id)%uint32(len(names))] + " " + kind + " inside " + p.Name
	live.Businesses = append(live.Businesses, WRBusinessRef{ID: id, Name: name})
	live.Revision++
	saveWorldLocked()
	return name
}

// describeWorkOwner: what someone at a business knows of it (2.3.6: the business's own owner and manager from its
// World Registry record, the building's owner kept apart). role: worker, manager or owner.
func describeWorkOwner(p WRProperty, site string, n NPC, role string) workplaceOwner {
	b, ok := ensureBusinessLeadership(p.ID, firstNonEmpty(site, p.Name))
	if q, ok2 := propertyByID(p.ID); ok2 {
		p = q
	}
	wrMu.Lock()
	if !ok { // no business record (another mod keeps this building's businesses): the building's owner, as before
		person, _ := actorViewLocked(p.OwnerID)
		line := fmt.Sprintf("[YOUR WORKPLACE] You work at %s. The owner of %s is %s.", firstNonEmpty(site, p.Name), p.Name, ownerWordsLocked(p))
		wrMu.Unlock()
		return workplaceOwner{property: p, site: site, owner: person, statement: line, role: role}
	}
	person, _ := actorViewLocked(b.OwnerID)
	line := bizStatementLocked(b, p, role, n)
	wrMu.Unlock()
	if role != "owner" && b.AcquisitionID != "" { // found after the purchase: the same one fact the others got
		giveAcquisitionMemory(n, b)
	}
	return workplaceOwner{property: p, site: firstNonEmpty(site, b.Name), owner: person, statement: line, business: b, role: role}
}

// workplaceOwnerContact: the owner of the business they work at (2.3.6: the business's owner, not the building's).
func workplaceOwnerContact(n NPC) (vipContact, bool) {
	work, ok := npcWorkplaceOwner(n, currentWorld())
	if !ok || work.role == "owner" || work.owner.ID == "" || work.owner.Dead || work.owner.ID == "player" || work.owner.VN == n.VNID && n.VNID != "" {
		return vipContact{}, false
	}
	what := "owns " + firstNonEmpty(work.business.Name, work.property.Name) + ", where you work"
	if work.business.ID == "" {
		what = "owns " + work.property.Name + ", the building where you work"
	}
	return vipContact{ActorID: work.owner.ID, Name: work.owner.Name, What: what, Kind: "owner"}, true
}

func workOwnerNameMatches(input, name string) bool {
	input = strings.TrimSpace(input)
	words := strings.Fields(name)
	return strings.EqualFold(input, name) || (len(words) > 1 && strings.EqualFold(input, words[len(words)-1]))
}

var ownerInviteWords = regexp.MustCompile(`(?i)\b(ill|i'll|i will|let me|i can) (?:try to )?(?:call|text|ask|get|bring|set (?:it|something) up|put you in touch)\b|\b(i'm|i am) (?:calling|texting|asking|getting)\b`)
var ownerInviteLater = regexp.MustCompile(`(?i)\b(tomorrow|next (?:week|month)|in \d+ hours?|at \d{1,2}(?::\d\d)?|later today|after (?:work|breakfast|lunch|dinner))\b`)
var namedOwnerInviteAsk = regexp.MustCompile(`(?i)\b(ask|bring|call|get|introduce|meeting|meet|connect|speak|talk|set up)\b`)

// routeWorkOwnerReply (2.3.6): asked for the manager or the owner of the business they work at, with a reply that
// agrees and no action chosen (or the generic BringFriend / MeetPlayer): the dedicated action, so the call really
// happens (its own checks: a dead or missing leader isn't "called"). Never when they refuse or put it off.
func routeWorkOwnerReply(s *Snapshot, speaker NPC, request, speech, action string, params map[string]string) (string, map[string]string) {
	if s == nil || !C().ActionsEnabled {
		return action, params
	}
	// (2.4.2) asked for their manager, someone who works there (not the manager or the owner) always gets them,
	// grumbling or not, unless they're already doing something else for the player
	if managerAsk.MatchString(request) && (action == "" || strings.EqualFold(action, "MeetPlayer") || strings.EqualFold(action, "BringFriend") || strings.EqualFold(action, "WalkAway")) {
		if _, _, _, leads := bizRoleOf(speaker); !leads {
			if ped, here := s.ped(speaker.ID); here {
				if a := actionByName("CallWorkplaceManager"); a != nil && actionEnabled("CallWorkplaceManager") && a.eligible(ped, speaker, s) {
					return "CallWorkplaceManager", map[string]string{}
				}
			}
		}
	}
	if npcRefuses(speech) || ownerInviteLater.MatchString(request+" "+speech) {
		return action, params
	}
	if action != "" && !strings.EqualFold(action, "MeetPlayer") && !strings.EqualFold(action, "BringFriend") {
		return action, params
	}
	agreed := action != "" || ownerInviteWords.MatchString(strings.ReplaceAll(speech, "’", "'"))
	if !agreed {
		return action, params
	}
	ped, here := s.ped(speaker.ID)
	if !here {
		return action, params
	}
	try := func(name string) bool {
		a := actionByName(name)
		return a != nil && actionEnabled(name) && a.eligible(ped, speaker, s)
	}
	switch {
	case managerAsk.MatchString(request) && try("CallWorkplaceManager"):
		return "CallWorkplaceManager", map[string]string{}
	case (ownerAsk.MatchString(request) || ownerMeetingAsk.MatchString(request) || ownerNamed(speaker, request)) && try("CallWorkplaceOwner"):
		return "CallWorkplaceOwner", map[string]string{}
	}
	return action, params
}

// ownerNamed: the request names the owner of their workplace ("can you call Michelle?").
func ownerNamed(speaker NPC, request string) bool {
	if !namedOwnerInviteAsk.MatchString(request) {
		return false
	}
	c, ok := workplaceOwnerContact(speaker)
	if !ok {
		return false
	}
	words := strings.Fields(c.Name)
	return nameInFold(request, c.Name) || len(words) > 1 && nameInFold(request, words[len(words)-1])
}

// inviteWorkplaceOwner: the owner of their workplace comes (2.3.6: the shared leadership call).
func inviteWorkplaceOwner(s *Snapshot, speaker NPC, contact vipContact) (string, error) {
	if contact.ActorID == "" {
		return "", errors.New("nobody to call")
	}
	return inviteWorkplaceLeader(s, speaker, "owner")
}

// propertyPlaceForInterior (2.5.2): the registered property with that interior recorded (the nearest one, if
// several), as a place: its name as the World Registry lists it.
func propertyPlaceForInterior(in int64, x, y float64) (Place, bool) {
	if !C().WorldRegistry {
		return Place{}, false
	}
	worldEnsure()
	wrMu.Lock()
	var best *WRProperty
	bd := math.Inf(1)
	for _, id := range propertyIdentityIndexLocked().ByInterior[in] {
		if p := wr.Props[id]; p != nil {
			if d := math.Hypot(p.X-x, p.Y-y); d < bd {
				best, bd = p, d
			}
		}
	}
	var pl Place
	if best != nil {
		pl = Place{Name: best.Name, X: best.X, Y: best.Y, Z: best.Z, District: best.District}
	}
	wrMu.Unlock()
	if best == nil || bd > 250 {
		return Place{}, false
	}
	_, _, cat, _ := placeEvidence(pl.Name, pl.X, pl.Y)
	pl.Category = cat
	return pl, true
}

// workFitsJob (2.5.14): could someone with their occupation work at this place? A job that names its place ("bartender
// at The Vault") works there only; otherwise the place's kind has to fit the kind of job (jobfit.go). A place ViceNet
// can't look up, or a job it can't read, isn't held against them.
func workFitsJob(n NPC, name string, x, y float64) bool {
	if name == "" {
		return true
	}
	if vp, ok := jobVenue(n, x, y); ok {
		vk, nk := venueKey(vp.Name), venueKey(workplaceName(name))
		return nk == vk || strings.HasPrefix(nk, vk) || strings.HasPrefix(vk, nk)
	}
	kind := jobKind(n)
	if kind == "" {
		return true
	}
	if strings.Contains(name, "where you were found working") {
		return true
	}
	p, ok := placeNamed(name)
	if !ok && (x != 0 || y != 0) {
		for _, q := range nearestPlaces(x, y, 6, nil) {
			if math.Hypot(q.X-x, q.Y-y) <= 60 && (strings.EqualFold(workplaceName(q.Name), workplaceName(name)) || strings.Contains(strings.ToLower(name), strings.ToLower(q.Name))) {
				p, ok = q, true
				break
			}
		}
	}
	if !ok {
		return true
	}
	return jobFits(kind, p)
}

// seenWorkingAt (2.5.14): they're at work at that spot right now (the game has them on the job there, 80 m).
func seenWorkingAt(s *Snapshot, n NPC, x, y float64) bool {
	if s == nil || (x == 0 && y == 0) {
		return false
	}
	p, ok := s.ped(n.ID)
	if !ok || p.Dead || math.Hypot(p.X-x, p.Y-y) > 80 {
		return false
	}
	_, working := foundWorking(n)
	return working
}

// workInfoOf (2.5.14): their workplace for the dashboard's Identity tab: the same one their [YOUR WORKPLACE] line names,
// else the work entry of their usual day when it fits their occupation. nil: none.
func workInfoOf(n NPC) map[string]any {
	s := currentWorld()
	if w, ok := npcWorkplaceOwner(n, s); ok {
		name := firstNonEmpty(w.business.Name, w.site, w.property.Name)
		src := "seen working there"
		if e, ok := employeeByKey(n.Key); ok && e.Status == "active" {
			src = "works for you"
		} else if w.role == "owner" || w.role == "manager" {
			src = "the " + w.role
		} else if wp, ok := workplaceOf(n); ok && strings.EqualFold(workplaceName(wp.LocationName), workplaceName(name)) {
			src = "their usual day"
		}
		addr := describeLocation(w.property.X, w.property.Y, 0)
		if w.property.Name != "" && !strings.EqualFold(w.property.Name, name) {
			addr = w.property.Name + ", " + addr
		}
		return map[string]any{"name": name, "address": addr, "role": w.role, "source": src, "x": w.property.X, "y": w.property.Y, "z": w.property.Z}
	}
	if wp, ok := workplaceOf(n); ok && (wp.LocationCoords[0] != 0 || wp.LocationCoords[1] != 0) &&
		(n.WorkSet || workFitsJob(n, wp.LocationName, wp.LocationCoords[0], wp.LocationCoords[1])) {
		return map[string]any{"name": wp.LocationName, "address": describeLocation(wp.LocationCoords[0], wp.LocationCoords[1], 0), "role": "worker", "source": map[bool]string{true: "you gave them this workplace", false: "their usual day"}[n.WorkSet],
			"x": wp.LocationCoords[0], "y": wp.LocationCoords[1], "z": wp.LocationCoords[2]}
	}
	return nil
}
