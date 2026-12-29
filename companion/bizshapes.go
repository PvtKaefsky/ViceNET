package main

// (2.2.70) The usual follow-ups of a business visit are built straight away, without IntelEngine: a police raid on
// your place, a crew coming back to hit it, an inspector or official dropping by, a meeting with someone they name.
// Each is a real mission the quest system checks like any other (its steps, people, places), made in a moment
// instead of minutes. Anything else is written by IntelEngine as before, and if that fails too it becomes a meeting
// with the one who set it up.

import (
	"fmt"
	"math/rand"
	"regexp"
	"strings"
)

var (
	shapePoliceRe  = regexp.MustCompile(`(?i)\b(police|cops?|sheriff|swat|vcpd|department of public safety|detectives?|officers?|feds?|task force)\b`)
	shapeRaidRe    = regexp.MustCompile(`(?i)\b(raid(s|ed)?|bust(s|ed)?|storm(s|ed)?|kick (in|down) the door|search warrant|shut (it|the place|you) down|crack ?down)\b`)
	shapeAttackRe  = regexp.MustCompile(`(?i)\b(attack(s|ed)?|hit (the|your|his) (place|station|shop|store|business)|shoot (up|the place)|torch(es|ed)?|burn (it|the place) down|come back (with|for|to settle)|retaliat\w*|payback|ambush\w*|jump (you|him)|beat ?down|smash (up|the place)|send (some|a few) (guys|men|people)|muscle)\b`)
	shapeInspectRe = regexp.MustCompile(`(?i)\b(inspect(or|ors|ion|ions)?|audit(or)?|assessor|adjuster|verif(y|ies|ication)|check (on|up on|the)|drop(s)? by|come(s)? by|stop(s)? by|swing(s)? by|visit(s)? the)\b`)
	shapeMeetRe    = regexp.MustCompile(`(?i)\b(meet(s|ing)?|sit down with|sit-down|talk (to|with)|see (you|him|jason)|hear it from)\b`)
	shapeRoleRe    = regexp.MustCompile(`(?i)\b(?:their|the|a|an|his|her|our)\s+((?:[a-z]+\s+){0,3}?(?:marketing director|director|manager|boss|inspector|accountant|lawyer|attorney|agent|adjuster|detective|supervisor|owner|partner|investor|representative|rep|foreman|contractor|official|councilman|councilwoman|consultant|broker|buyer|supplier|chief|captain|sergeant|lieutenant|assessor|auditor))\b`)
)

// shapePlace: the place a follow-up names (a real one), or the visit's.
func shapePlace(plan, visitPlace string) string {
	low := strings.ToLower(plan)
	best := ""
	for _, p := range places {
		nm := strings.TrimSpace(p.Name)
		if len(nm) >= 5 && len(nm) > len(best) && strings.Contains(low, strings.ToLower(nm)) {
			best = nm
		}
	}
	return firstNonEmpty(best, visitPlace)
}

// shapePerson: someone made for the follow-up, with the role the plan gives them ("the senior health inspector").
func shapePerson(role, why string, x, y float64) (string, string, error) {
	first := rand.Intn(2) == 0
	vn, name, err := shapePersonSex(role, why, x, y, first)
	if err != nil && strings.Contains(err.Error(), "no ordinary look") { // only the other sex seen so far
		return shapePersonSex(role, why, x, y, !first)
	}
	return vn, name, err
}

func shapePersonSex(role, why string, x, y float64, male bool) (string, string, error) {
	r := rand.Uint32()
	name := ""
	taken := takenNames()
	for i := 0; i < 8; i++ {
		nm := pickFirstName(r+uint32(i)*7919, male, x, y, "") + " " + pickLastName(r+uint32(i)*104729, x, y, "")
		if !taken[strings.ToLower(nm)] {
			name = nm
			break
		}
	}
	if name == "" {
		return "", "", fmt.Errorf("no free name for the %s", role)
	}
	vn, err := newMissionPerson(intelNewPerson{Key: "shape", Name: name, Gender: map[bool]string{true: "man", false: "woman"}[male], Role: role}, why)
	return vn, name, err
}

// shapedFollowUp: the follow-up as one of the usual missions (id, true), or ("", false) when it's none of them.
func shapedFollowUp(cx followCtx, g NPC, plan string) (string, bool) {
	if strings.TrimSpace(plan) == "" || g.VNID == "" {
		return "", false
	}
	place := shapePlace(plan, cx.Place)
	var px, py float64
	for _, p := range places {
		if strings.EqualFold(p.Name, place) {
			px, py = p.X, p.Y
		}
	}
	q := &Quest{Category: "business", Summary: plan, OfferText: plan, GiverID: g.VNID, GiverKey: g.Key, GiverName: g.Name,
		Source: "business:followup", Locations: map[string]*QuestLocation{"place": {Place: place}}}
	who := func(def string) string {
		if m := shapeRoleRe.FindStringSubmatch(plan); m != nil && shapePoliceRe.MatchString(m[1]) {
			return "officers (" + strings.TrimSpace(m[1]) + ")"
		}
		return def
	}
	kind := ""
	switch {
	case shapeRaidRe.MatchString(plan) || (shapePoliceRe.MatchString(plan) && shapeAttackRe.MatchString(plan)):
		kind = "police raid"
		dept := "the police"
		if m := regexp.MustCompile(`(?i)\b(vcpd|vice city (police|department of public safety)|department of public safety|sheriff'?s? (office|department)|the feds|task force)\b`).FindString(plan); m != "" {
			dept = m
		}
		q.Title = "Raid at " + place
		q.Objectives = []*QuestObjective{
			{ID: "o1", Type: "GoToLocation", Description: "Get to " + place + " before " + dept + " do", Params: map[string]any{"locationKey": "place"}},
			{ID: "o2", Type: "SurviveEncounter", Description: "Hold out when " + dept + " raid " + place, Params: map[string]any{"locationKey": "place", "kind": "police_inquiry", "who": who("officers from " + dept), "count": 3, "style": "gun", "seconds": 120}},
			{ID: "o3", Type: "LoseWantedLevel", Description: "Lose the cops", Params: map[string]any{}},
		}
	case shapeAttackRe.MatchString(plan):
		kind = "attack"
		crew := firstNonEmpty(cx.Group, "the crew")
		q.Title = "Trouble at " + place
		q.Objectives = []*QuestObjective{
			{ID: "o1", Type: "GoToLocation", Description: "Get to " + place, Params: map[string]any{"locationKey": "place"}},
			{ID: "o2", Type: "DefeatHostiles", Description: "Deal with " + crew + " when they hit " + place, Params: map[string]any{"locationKey": "place", "kind": "rival_crew", "who": crew, "count": 3, "style": "gun"}},
		}
	case shapeInspectRe.MatchString(plan):
		kind = "visit"
		role := "inspector"
		if m := shapeRoleRe.FindStringSubmatch(plan); m != nil {
			role = strings.TrimSpace(m[1])
		}
		vn, name, err := shapePerson(role, "a business visit's follow-up", px, py)
		if err != nil {
			docWrite("intel", cx.UID+": the "+role+" for the follow-up couldn't be made ("+err.Error()+")")
			return "", false
		}
		q.NewPeople = []string{vn}
		q.Title = capFirst(role) + " at " + place
		q.Objectives = []*QuestObjective{
			{ID: "o1", Type: "VisitPlayer", Description: name + " (" + role + ") comes to " + place, Params: map[string]any{"actorId": vn, "destinationMode": "location", "locationKey": "place", "purpose": truncate(plan, 200)}},
		}
	case shapeMeetRe.MatchString(plan):
		kind = "meeting"
		actor, name := g.VNID, g.Name
		if m := shapeRoleRe.FindStringSubmatch(plan); m != nil {
			role := strings.TrimSpace(m[1])
			vn, nm, err := shapePerson(role, "a business visit's follow-up", px, py)
			if err != nil {
				return "", false
			}
			actor, name = vn, nm+" ("+role+")"
			q.NewPeople = []string{vn}
		}
		q.Title = "Meeting at " + place
		q.Objectives = []*QuestObjective{
			{ID: "o1", Type: "MeetNPC", Description: "Meet " + name + " at " + place, Params: map[string]any{"actorId": actor, "locationKey": "place"}},
		}
	default:
		return "", false
	}
	c, err := createQuest(q, q.Source)
	if err != nil {
		docWrite("intel", fmt.Sprintf("%s: the %s follow-up couldn't be built (%v): IntelEngine writes it", cx.UID, kind, err))
		dropMissionPeople(q.NewPeople)
		return "", false
	}
	docWrite("intel", fmt.Sprintf("%s: the follow-up is a %s at %s (%s), built at once", cx.UID, kind, place, c.ID))
	return c.ID, true
}
