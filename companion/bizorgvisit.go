package main

// (2.2.70) A business visit IntelEngine invents can come from an organization, and always gets made.
//   - The dashboard's Organization (and Visitor) now go with an IntelEngine visit too: they were only sent for the
//     scenarios, so "Leonida Municipal Government" came out as "a crew of three from Metro Insurance". The
//     organization's own person leads it (the visitor you picked, else its leader, else one of its members: made a
//     real person for it when they're only on record), the plan is told who they are and what the organization is,
//     and the group is named for it.
//   - Visitors made up for a visit weren't anyone ViceNet had seen yet when the visit's quest and follow-ups were
//     made a moment after they spawned ("isn't a person ViceNet keeps", "no such NPC"): both wait for them now.
//   - A follow-up mission IntelEngine can't write (twice) is still made: a meeting with the one who'd set it up, at
//     the place the follow-up names (or the visit's place), with the follow-up as its purpose.

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// bizOrgLead: who leads a visit from an organization: the visitor asked for, its leader, or a member (a real
// person, made for it when only on record). "" = nobody (the visit still comes, named for the organization).
func bizOrgLead(orgID, visitor string) (key, name, orgName, orgType string) {
	if visitor != "" {
		if n, ok := apiPerson(visitor); ok && !n.Deceased {
			key, name = n.Key, n.Name
		} else if n, err := bizRecPerson(visitor, "a business visit"); err == nil {
			key, name = n.Key, n.Name
		}
	}
	if orgID == "" {
		return
	}
	worldEnsure()
	wrMu.Lock()
	o := wr.Orgs[orgID]
	if o == nil {
		wrMu.Unlock()
		return
	}
	orgName, orgType = o.Name, o.Type
	lead := o.LeaderID
	members := orgMembersLocked(orgID, 12)
	wrMu.Unlock()
	if key != "" {
		return
	}
	var cands []string
	if lead != "" {
		cands = append(cands, lead)
	}
	sort.SliceStable(members, func(i, j int) bool { return !members[i].Lazy && members[j].Lazy })
	for _, m := range members {
		if !m.Dead {
			cands = append(cands, firstNonEmpty(m.VN, m.ID))
		}
	}
	for _, c := range cands {
		if strings.HasPrefix(c, "vn-") || strings.HasPrefix(c, "vn:") {
			if n, ok := apiPerson(c); ok && !n.Deceased && !pedProtected(n.ID) {
				return n.Key, n.Name, orgName, orgType
			}
			continue
		}
		if n, err := bizRecPerson(c, "a business visit from "+orgName); err == nil && !n.Deceased {
			return n.Key, n.Name, orgName, orgType
		}
	}
	return
}

// startBizEventOrg: an IntelEngine visit now, from an organization and/or led by someone in particular.
func startBizEventOrg(place string, x, y, z float64, kind, orgID, visitor string) (string, error) {
	if orgID == "" && visitor == "" {
		return startBizEvent(place, x, y, z, kind)
	}
	key, name, orgName, orgType := bizOrgLead(orgID, visitor)
	seed := ""
	if orgName != "" {
		seed = fmt.Sprintf("The visitors come from %s (%s): the group is that organization's people and the purpose is that organization's business with the place.", orgName, strings.ReplaceAll(orgType, "_", " "))
	}
	if name != "" {
		n, _ := personaByKey(key)
		seed += fmt.Sprintf(" The one leading them is a real person, %s (%s): in the group, purpose and opener use no personal names; they introduce themselves by name when they arrive.", name, firstNonEmpty(currentRole(n), n.Occupation, "one of them"))
	}
	tod := ""
	if s := currentWorld(); s != nil {
		tod = fmt.Sprintf("%02d:%02d", s.Clock.H, s.Clock.M)
	}
	pick, err := planBizSeeded(place, kind, tod, strings.TrimSpace(seed))
	if err != nil {
		return "", err
	}
	pick.OrgID = orgID
	if key != "" {
		pick.VisitorKeys = []string{key}
		if pick.Count < 1 {
			pick.Count = 1
		}
		if n, ok := personaByKey(key); ok && n.Car != nil && n.Car.MK != "" {
			pick.CarMK = n.Car.MK
		}
	}
	if orgName != "" && !strings.Contains(strings.ToLower(pick.Group), strings.ToLower(orgName)) {
		pick.Group = strings.TrimSpace(pick.Group) + " from " + orgName
	}
	ev, err := spawnBizStage(place, x, y, z, pick, "")
	if err != nil {
		return "", err
	}
	return pick.Group + ": " + pick.Purpose + " (" + ev.Stage + ")", nil
}

// waitNPCRecord: someone just brought into the game, once ViceNet has seen them (up to max).
func waitNPCRecord(id string, max time.Duration) (NPC, bool) {
	for t0 := time.Now(); ; time.Sleep(250 * time.Millisecond) {
		if n := npcSnapshot(id); n.Key != "" {
			return n, true
		}
		if time.Since(t0) > max {
			return NPC{}, false
		}
	}
}

// fallbackFollowUp: the follow-up as a plain meeting with its giver when IntelEngine couldn't write it.
func fallbackFollowUp(cx followCtx, g NPC, plan string) (string, error) {
	if g.VNID == "" {
		return "", errors.New(g.Name + " can't give it")
	}
	place := cx.Place
	low := strings.ToLower(plan)
	best := ""
	for _, p := range places {
		nm := strings.TrimSpace(p.Name)
		if len(nm) >= 5 && len(nm) > len(best) && strings.Contains(low, strings.ToLower(nm)) {
			best = nm
		}
	}
	if best != "" {
		place = best
	}
	q := &Quest{Title: "Meet " + firstNonEmpty(g.First, g.Name), Category: "business", Summary: plan,
		GiverID: g.VNID, GiverKey: g.Key, GiverName: g.Name, Source: "business:followup", OfferText: plan,
		Locations:  map[string]*QuestLocation{"meet": {Place: place}},
		Objectives: []*QuestObjective{{ID: "o1", Type: "MeetNPC", Description: "Meet " + g.Name + " at " + place + ": " + truncate(plan, 120), Params: map[string]any{"actorId": g.VNID, "locationKey": "meet"}}}}
	c, err := createQuest(q, q.Source)
	if err != nil { // the place couldn't be used: where they are
		q.Locations = nil
		q.Objectives[0].Description = "Meet " + g.Name + ": " + truncate(plan, 120)
		delete(q.Objectives[0].Params, "locationKey")
		c, err = createQuest(q, q.Source)
	}
	if err != nil {
		return "", err
	}
	return c.ID, nil
}

// playerOwnPlace (2.2.70): one of the player's own places (a workplace of theirs, by name or within 60 m): never
// off limits for a job (Gas Station Xero on gang ground was refused for the visit's own follow-up there).
func playerOwnPlace(x, y float64, name string) bool {
	if playerPlaceNamed(name) || ((x != 0 || y != 0) && playerHasPropertyAccess(x, y, 0, 0)) { // (2.3.6) bought or confirmed
		return true
	}
	for _, wp := range workplaces() {
		if (name != "" && strings.EqualFold(strings.TrimSpace(wp.Name), strings.TrimSpace(name))) || ((x != 0 || y != 0) && math.Hypot(wp.X-x, wp.Y-y) < 60) {
			return true
		}
	}
	return false
}
