package main

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
)

var workRoleEvidence = regexp.MustCompile("(?i)\\b(bartender|barista|bellhop|concierge|receptionist|cashier|shopkeeper|clerk|server|waiter|waitress|cook|chef|bouncer|security guard|doorman|front desk|housekeep\\w*|deli worker|store manager|works? at|on (?:the )?shift|on duty)\\b")
var ownerMeetingAsk = regexp.MustCompile("(?i)\\b(?:introduce|meet|see|speak (?:to|with)|talk (?:to|with)|bring|call|set up|arrange|connect)\\b.{0,65}\\b(?:owner|landlord|boss|proprietor)\\b")

type workplaceOwner struct {
	property  WRProperty
	site      string
	owner     ActorView
	statement string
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
	var out WRProperty
	best := math.Inf(1)
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if !effectiveLocked("property", id, &p) || (workplaceName(p.Name) != workplaceName(name) && workplaceName(p.Place) != workplaceName(name)) {
			continue
		}
		d := math.Hypot(p.X-x, p.Y-y)
		if (x != 0 || y != 0) && d >= 90 {
			continue
		}
		if d < best {
			best, out = d, p
		}
	}
	return out, out.ID != ""
}

func explicitWorkMarker(n NPC) (Place, bool) {
	text := n.Occupation
	if n.Bio != nil {
		text += " " + n.Bio.Occupation + " " + n.Bio.Summary + " " + n.Bio.Background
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
	if !live || ped.Dead || ped.Veh || !ped.Scen || s.distToPlayer(ped) > 35 {
		return Place{}, "", false
	}
	role := currentRole(n)
	sc := scenarioName(ped.Scnt)
	if !workRoleEvidence.MatchString(role) && !workRoleEvidence.MatchString(strings.ReplaceAll(sc, "_", " ")) {
		return Place{}, "", false
	}
	kind := lobbyBusinessKind(firstNonEmpty(role, sc))
	var best Place
	score := 65.0
	for _, p := range nearestPlaces(ped.X, ped.Y, 30, nil) {
		d := math.Hypot(p.X-ped.X, p.Y-ped.Y)
		if p.Z != 0 && math.Abs(p.Z-ped.Z) > 12 {
			continue
		}
		category := strings.ToLower(p.Category)
		if strings.Contains(category, "hotel") && (strings.Contains(strings.ToLower(role), "hotel") || kind != "") {
			d -= 16
		} else if kind != "" && strings.Contains(category, strings.ToLower(kind)) {
			d -= 12
		} else if !strings.Contains(category, "hotel") && !strings.Contains(category, "restaurant") && !strings.Contains(category, "shop") && !strings.Contains(category, "bar") && !strings.Contains(category, "business") && !strings.Contains(category, "apartments") {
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
	var name, kind string
	var x, y, z float64
	if e, ok := employeeByKey(n.Key); ok && e.Status == "active" {
		name, x, y, z = e.WorkName, e.WorkX, e.WorkY, e.WorkZ
	} else if p, ok := explicitWorkMarker(n); ok {
		name, x, y, z = p.Name, p.X, p.Y, p.Z
	} else if wp, ok := workplaceOf(n); ok && wp.LocationName != "" && (wp.LocationCoords[0] != 0 || wp.LocationCoords[1] != 0) {
		name, x, y, z = wp.LocationName, wp.LocationCoords[0], wp.LocationCoords[1], wp.LocationCoords[2]
	}
	if name == "" && n.ObservedWorkProperty != "" {
		if p, ok := propertyByID(n.ObservedWorkProperty); ok {
			return describeWorkOwner(p, n.ObservedWorkSite), true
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
	if kind != "" {
		site = workBusinessInside(p, kind)
	}
	if observed && (n.ObservedWorkProperty != p.ID || n.ObservedWorkSite != site) {
		withNPC(n.Key, func(n *NPC) {
			n.ObservedWorkProperty, n.ObservedWorkSite = p.ID, site
		})
		saveNPCStore()
	}
	return describeWorkOwner(p, site), true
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

func describeWorkOwner(p WRProperty, site string) workplaceOwner {
	wrMu.Lock()
	defer wrMu.Unlock()
	person, _ := actorViewLocked(p.OwnerID)
	owner := ownerWordsLocked(p)
	line := fmt.Sprintf("[YOUR WORKPLACE] You work at %s. The owner of %s is %s.", firstNonEmpty(site, p.Name), p.Name, owner)
	if person.ID != "" && !person.Dead && p.OwnerID != "player" {
		line += " You know " + person.Name + " through your job. If asked to invite them now, use BringFriend with that person's exact name. Say the invitation is for later if you have only offered to make the call."
	}
	return workplaceOwner{property: p, site: site, owner: person, statement: line}
}

func workplaceOwnerContact(n NPC) (vipContact, bool) {
	work, ok := npcWorkplaceOwner(n, currentWorld())
	if !ok || work.owner.ID == "" || work.owner.Dead || work.owner.ID == "player" || work.owner.VN == n.VNID && n.VNID != "" {
		return vipContact{}, false
	}
	return vipContact{ActorID: work.owner.ID, Name: work.owner.Name, What: "owns " + work.property.Name + ", the building where you work", Kind: "owner"}, true
}

func workOwnerNameMatches(input, name string) bool {
	input = strings.TrimSpace(input)
	words := strings.Fields(name)
	return strings.EqualFold(input, name) || (len(words) > 1 && strings.EqualFold(input, words[len(words)-1]))
}

var ownerInviteWords = regexp.MustCompile(`(?i)\b(ill|i'll|i will|let me|i can) (?:try to )?(?:call|text|ask|get|bring|set (?:it|something) up|put you in touch)\b|\b(i'm|i am) (?:calling|texting|asking|getting)\b`)
var ownerInviteLater = regexp.MustCompile(`(?i)\b(tomorrow|next (?:week|month)|in \d+ hours?|at \d{1,2}(?::\d\d)?|later today|after (?:work|breakfast|lunch|dinner))\b`)
var namedOwnerInviteAsk = regexp.MustCompile(`(?i)\b(ask|bring|call|get|introduce|meeting|meet|connect|speak|talk|set up)\b`)

func routeWorkOwnerReply(s *Snapshot, speaker NPC, request, speech, action string, params map[string]string) (string, map[string]string) {
	if s == nil || !C().ActionsEnabled || !actionEnabled("BringFriend") || npcRefuses(speech) ||
		ownerInviteLater.MatchString(request+" "+speech) || !namedOwnerInviteAsk.MatchString(request) {
		return action, params
	}
	a := actionByName("BringFriend")
	ped, here := s.ped(speaker.ID)
	if a == nil || !here || !a.eligible(ped, speaker, s) {
		return action, params
	}
	c, ok := workplaceOwnerContact(speaker)
	if !ok {
		return action, params
	}
	words := strings.Fields(c.Name)
	named := nameInFold(request, c.Name) || len(words) > 1 && nameInFold(request, words[len(words)-1])
	if !named && !ownerMeetingAsk.MatchString(request) {
		return action, params
	}
	if strings.EqualFold(action, "MeetPlayer") || strings.EqualFold(action, "BringFriend") ||
		(action == "" && ownerInviteWords.MatchString(strings.ReplaceAll(speech, "’", "'"))) {
		return "BringFriend", map[string]string{"name": c.Name, "who": "the owner of your workplace"}
	}
	return action, params
}

func inviteWorkplaceOwner(s *Snapshot, speaker NPC, contact vipContact) (string, error) {
	vn, err := wrResolveActor(contact.ActorID, "employee asked to introduce the building owner")
	if err != nil {
		return "", err
	}
	owner, ok := apiPerson(vn)
	if !ok || owner.Deceased {
		return "", errors.New(contact.Name + " is unavailable")
	}
	if id, here := inWorld(s, owner); here {
		p, _ := s.ped(id)
		if s.distToPlayer(p) <= 12 {
			return owner.Name + " is already nearby", nil
		}
	}
	reason := speaker.Name + " asked you to meet " + playerName() + " at their workplace"
	return startVisit(owner, speaker.ID, false, reason)
}
