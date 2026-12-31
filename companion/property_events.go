package main

// (2.4.5) Property as gameplay in IntelEngine: tenants who get in touch about their rent, buyers and investors,
// and meetings held at the player's own properties by what each is used for (its designation). Each is one of the
// World Registry event templates (worldevents_intel.go), run on the quest system (each step completes only on what
// really happens), and testable from the dashboard's World events list. What the player decides with a tenant
// moves the tenant's relationship with them (the relationship system: no separate landlord standing).

import (
	"fmt"
	"strings"
)

func init() {
	worldEventTpls = append(worldEventTpls,
		// landlord: the tenant is the one who gets in touch (they're the giver)
		worldEventTpl{"overdue_rent", "Overdue Rent", "landlord", []string{"MeetNPC", "SpeakToNPC", "MakeDecision"}, "The giver is the player's tenant at the property named below and is behind on the rent; they asked to talk. The player meets them there, talks about the rent they owe, then decides (options exactly: demand payment, accept a partial payment, give an extension, forgive it). No money changes hands in this job.", false, nil, false, "property.tenant_event_started", "property.tenant_event_completed"},
		worldEventTpl{"rental_extension", "Rental Extension Request", "landlord", []string{"MeetNPC", "SpeakToNPC", "MakeDecision"}, "The giver rents at the player's property named below and needs more time to pay this month; the player meets them, hears them out, and decides (options exactly: give the extension, refuse).", false, nil, false, "property.tenant_event_started", "property.tenant_event_completed"},
		worldEventTpl{"tenant_dispute", "Tenant Dispute", "landlord", []string{"MeetNPC", "SpeakToNPC", "MakeDecision"}, "The giver rents at the player's property named below and has a problem with another occupant there; the player meets them, hears what's going on, and decides (options exactly: side with them, side with the other occupant, stay out of it).", false, nil, false, "property.tenant_event_started", "property.tenant_event_completed"},
		worldEventTpl{"lease_renewal", "Lease Renewal", "landlord", []string{"MeetNPC", "SpeakToNPC", "MakeDecision"}, "The giver's lease at the player's property named below is up; they want to renew. The player meets them, talks it over, and decides (options exactly: renew at the same rent, renew at a higher rent, don't renew).", false, nil, false, "property.tenant_event_started", "property.tenant_event_completed"},
		worldEventTpl{"tenant_departure", "Tenant Departure", "landlord", []string{"MeetNPC", "SpeakToNPC", "MakeDecision"}, "The giver rents at the player's property named below and wants to end their tenancy; the player meets them, hears why, and decides (options exactly: let them go, ask them to stay).", false, nil, false, "property.tenant_event_started", "property.tenant_event_completed"},
		worldEventTpl{"commercial_expansion", "Commercial Expansion Request", "landlord", []string{"MeetNPC", "GoToLocation", "SpeakToNPC", "MakeDecision"}, "The giver's business rents at the first property named below (the player's) and wants to expand into the player's other property, the second one named below: the player meets them, goes to that other property with them, talks terms, and decides (options exactly: lease it to them, not interested).", false, nil, false, "property.tenant_event_started", "property.tenant_event_completed"},
		worldEventTpl{"prospective_tenant", "Prospective Tenant", "landlord", []string{"MeetNPC", "SpeakToNPC", "MakeDecision"}, "Someone new (a new person the giver knows) wants to rent the player's empty property named below: the player meets them there, shows them round and talks terms, then decides (options exactly: rent it to them, not interested).", false, nil, false, "property.tenant_event_started", "property.tenant_event_completed"},
		// buying, selling, investing
		worldEventTpl{"property_acquisition_opportunity", "Property Acquisition Opportunity", "property", []string{"MeetNPC", "GoToLocation", "SpeakToNPC", "MakeDecision"}, "The owner of the property named below (or the person they sent) has it on the market and heard the player is buying: meet them, go to the property, talk about it and the asking price given below, then decide (options exactly: interested, not interested, another meeting). Nothing is bought today: \"interested\" means at the asking price, and the sale itself would be a separate meeting.", false, nil, false, "organization.event_started", "organization.event_completed"},
		worldEventTpl{"unsolicited_purchase_offer", "Unsolicited Purchase Offer", "property", []string{"MeetNPC", "SpeakToNPC", "MakeDecision"}, "The giver, a property investor, wants to buy the player's property named below (the building only) for the offer given below: the player meets them, hears the offer out, and decides (options exactly: sell at the offer, not selling). Selling hands over the building at that price.", false, nil, false, "organization.event_started", "organization.event_completed"},
		worldEventTpl{"property_portfolio_expansion", "Property Portfolio Expansion", "property", []string{"MeetNPC", "GoToLocation", "SpeakToNPC", "MakeDecision"}, "The property investor named below knows what the player owns (given below) and has a building that would fit it, one of theirs listed for them: meet them, go and see it, talk it over, and decide (options exactly: interested, not interested).", false, nil, false, "organization.event_started", "organization.event_completed"},
		worldEventTpl{"retirement_sale", "Retirement Sale", "property", []string{"MeetNPC", "SpeakToNPC", "MakeDecision"}, "The owner of the property named below is retiring and wants it in good hands; they'd sell to the player at the asking price given below. Meet them, talk it over, and decide (options exactly: interested, not interested, another meeting). Nothing is bought today.", false, nil, false, "organization.event_started", "organization.event_completed"},
		worldEventTpl{"investment_opportunity", "Investment Opportunity", "property", []string{"MeetNPC", "SpeakToNPC", "MakeDecision"}, "The property investor named below has a deal they want partners in, and the player's holdings (given below) make them worth asking: meet them, hear it out, and decide (options exactly: in, out). No money changes hands today.", false, nil, false, "organization.event_started", "organization.event_completed"},
		// meetings at the player's own properties, by what each is used for
		worldEventTpl{"private_networking_reception", "Private Networking Reception", "meeting", []string{"GoToLocation", "MeetNPC", "SpeakToNPC", "RemainInArea"}, "The player hosts a small reception at their own property named below; the business person named below comes. The player goes there, meets them, talks business, and stays a while. What comes of it is contacts, not money.", false, nil, false, "property.meeting_started", "property.meeting_completed"},
		worldEventTpl{"corporate_meeting", "Corporate Meeting", "meeting", []string{"GoToLocation", "MeetNPC", "SpeakToNPC"}, "A business meeting at the player's own headquarters or office named below with the person named below: go there, meet them, and talk about the business between you.", false, nil, false, "property.meeting_started", "property.meeting_completed"},
		worldEventTpl{"investors_dinner", "Investors' Dinner", "meeting", []string{"GoToLocation", "MeetNPC", "SpeakToNPC", "RemainInArea"}, "The player has the property investor named below over for dinner at their property named below: go there, meet them, talk about property and money, and stay through dinner.", false, nil, false, "property.meeting_started", "property.meeting_completed"},
		worldEventTpl{"residential_gathering", "Residential Gathering", "meeting", []string{"GoToLocation", "MeetNPC", "SpeakToNPC", "RemainInArea"}, "A few friends at the player's home named below: the friend named below comes over. Go home, meet them, talk, and hang out a while.", false, nil, false, "property.meeting_started", "property.meeting_completed"},
		worldEventTpl{"crew_headquarters_meeting", "Crew Headquarters Meeting", "meeting", []string{"GoToLocation", "MeetNPC", "SpeakToNPC"}, "A sit-down at the player's crew headquarters named below with the person named below: go there, meet them, and talk about the crew's business.", false, nil, false, "property.meeting_started", "property.meeting_completed"},
		worldEventTpl{"private_consultation", "Private Consultation", "meeting", []string{"GoToLocation", "MeetNPC", "SpeakToNPC"}, "A private consultation at the player's office named below with the professional named below (their lawyer, accountant or adviser): go there, meet them, and talk through what the player needs advice on.", false, nil, false, "property.meeting_started", "property.meeting_completed"},
		worldEventTpl{"property_manager_meeting", "Property Manager Meeting", "meeting", []string{"GoToLocation", "MeetNPC", "SpeakToNPC"}, "The property manager named below runs the player's property named below and wants a word: go there, meet them, and talk about the building (its tenants, its staff, the rent, anything that needs the owner).", false, nil, false, "property.meeting_started", "property.meeting_completed"},
	)
	for k, v := range map[string]string{
		"overdue_rent": "tenant", "rental_extension": "tenant", "tenant_dispute": "tenant", "lease_renewal": "tenant", "tenant_departure": "tenant",
		"commercial_expansion": "tenant_expansion", "prospective_tenant": "prospect",
		"property_acquisition_opportunity": "commercial_owner", "retirement_sale": "commercial_owner", "unsolicited_purchase_offer": "buyer",
		"property_portfolio_expansion": "investor", "investment_opportunity": "investor_known",
		"private_networking_reception": "host:business", "corporate_meeting": "host:business", "investors_dinner": "host:investor",
		"residential_gathering": "host:friend", "crew_headquarters_meeting": "host:crew", "private_consultation": "host:professional", "property_manager_meeting": "host:manager",
	} {
		worldEventKind[k] = v
	}
}

// wevGiverIsTarget: the person it's about is the one who gets in touch (a tenant, an investor making an offer).
var wevGiverIsTarget = map[string]bool{"overdue_rent": true, "rental_extension": true, "tenant_dispute": true, "lease_renewal": true,
	"tenant_departure": true, "commercial_expansion": true, "unsolicited_purchase_offer": true}

// hostDesignations: where each meeting can be held (the player's properties with one of these designations).
var hostDesignations = map[string][]string{
	"private_networking_reception": {"Corporate Headquarters", "Entertainment Venue", "Private Residence"},
	"corporate_meeting":            {"Corporate Headquarters", "Private Office"},
	"investors_dinner":             {"Private Residence", "Secondary Residence", "Corporate Headquarters", "Entertainment Venue"},
	"residential_gathering":        {"Private Residence", "Secondary Residence"},
	"crew_headquarters_meeting":    {"Crew Headquarters", "Warehouse", "Security Headquarters"},
	"private_consultation":         {"Private Office", "Corporate Headquarters"},
	"property_manager_meeting":     nil, // any of the player's buildings with a property manager
}

type propCand struct {
	c    wevCand
	x, y float64
}

// propertyEventCandidates: who a property event can be about, with the player's properties that go with them.
// wrMu held.
func propertyEventCandidatesLocked(t worldEventTpl, kind string) ([]propCand, *WRProperty) {
	var out []propCand
	var venue *WRProperty
	var mine []WRProperty
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if effectiveLocked("property", id, &p) && p.OwnerID == "player" && p.ProviderRemovedBy == "" {
			mine = append(mine, p)
		}
	}
	person := func(owner string) string { // who speaks for an owner: themselves, or the company's head
		if o := wr.Orgs[owner]; o != nil {
			var eo WROrg
			effectiveLocked("organization", owner, &eo)
			return eo.LeaderID
		}
		if wr.Actors[owner] != nil || strings.HasPrefix(owner, "vn-") {
			return owner
		}
		return ""
	}
	h := playerHoldingStatsLocked(mine)
	switch {
	case kind == "tenant" || kind == "tenant_expansion":
		for _, p := range mine {
			for _, tn := range tenantsLocked(p) {
				who := tn.ActorID
				about := "the player's tenant at " + p.Name
				if tn.Kind == "business" {
					for _, b := range p.Businesses {
						if b.ID == tn.BizID {
							who = firstNonEmpty(person(b.ManagerID), person(b.Operator), person(b.OwnerID))
						}
					}
					about = "runs " + tn.Name + ", the player's tenant at " + p.Name
				}
				if who == "" {
					continue
				}
				v, ok := actorViewLocked(who)
				if !ok || v.Dead {
					continue
				}
				c := wevCand{Actor: who, About: about + ": " + v.Name, Props: []string{p.ID}}
				if kind == "tenant_expansion" {
					other := ""
					for _, q := range mine {
						if q.ID != p.ID && len(tenantsLocked(q)) == 0 && !isResidenceDesignation(q.Designation) {
							other = q.ID
						}
					}
					if other == "" {
						continue
					}
					c.Props = append(c.Props, other)
				}
				out = append(out, propCand{c, p.X, p.Y})
			}
		}
	case kind == "prospect":
		for _, p := range mine {
			if len(tenantsLocked(p)) == 0 && !isResidenceDesignation(p.Designation) && len(p.OccupantIDs) == 0 {
				out = append(out, propCand{wevCand{About: "", Props: []string{p.ID}, W: 1}, p.X, p.Y})
			}
		}
	case kind == "buyer" || kind == "investor_known":
		if len(mine) == 0 {
			return nil, nil
		}
		for _, aid := range wrSortedActorIDsLocked() {
			a := wr.Actors[aid]
			if a.Occupation != "Property Investor" {
				continue
			}
			v, ok := actorViewLocked(aid)
			if !ok || v.Dead {
				continue
			}
			c := wevCand{Actor: aid, About: "property investor: " + v.Name, Extra: "What the player owns: " + holdingsWords(h)}
			if kind == "buyer" {
				// the building they want: the player's most valuable one that isn't their home
				best, bv := WRProperty{}, 0
				for _, p := range mine {
					if isResidenceDesignation(p.Designation) {
						continue
					}
					if v := estimateValue(p, "", tenantsLocked(p)); v > bv {
						best, bv = p, v
					}
				}
				if best.ID == "" {
					continue
				}
				offer := bv * (105 + int(seeded(chainSeed()+best.ID+aid, "offer")%21)) / 100 / 1000 * 1000
				c.Props, c.Price = []string{best.ID}, offer
				c.Extra = fmt.Sprintf("The offer: $%d for %s (%s), the building only. It's worth about $%d.", offer, best.Name, best.ID, bv)
			}
			out = append(out, propCand{c, 0, 0})
		}
	case strings.HasPrefix(kind, "host:"):
		role := strings.TrimPrefix(kind, "host:")
		des := hostDesignations[t.ID]
		var venues []WRProperty
		for _, p := range mine {
			if role == "manager" {
				if p.ManagerID != "" && p.ManagerID != "player" {
					venues = append(venues, p)
				}
				continue
			}
			for _, d := range des {
				if p.Designation == d {
					venues = append(venues, p)
				}
			}
		}
		if len(venues) == 0 {
			return nil, nil
		}
		v0 := venues[0]
		venue = &v0
		add := func(actor, about string) {
			if v, ok := actorViewLocked(actor); ok && !v.Dead && actor != "" {
				out = append(out, propCand{wevCand{Actor: actor, About: about + ": " + v.Name, Props: []string{v0.ID}}, v0.X, v0.Y})
			}
		}
		switch role {
		case "manager":
			for _, p := range venues {
				if v, ok := actorViewLocked(p.ManagerID); ok && !v.Dead {
					out = append(out, propCand{wevCand{Actor: p.ManagerID, About: "property manager of " + p.Name + ": " + v.Name, Props: []string{p.ID}}, p.X, p.Y})
				}
			}
		case "investor":
			for _, aid := range wrSortedActorIDsLocked() {
				if wr.Actors[aid].Occupation == "Property Investor" {
					add(aid, "property investor")
				}
			}
		case "business":
			for _, id := range wrSortedOrgIDsLocked() {
				var o WROrg
				if effectiveLocked("organization", id, &o) && (o.Type == "corporation" || o.Type == "business") && o.LeaderID != "" {
					add(o.LeaderID, "runs "+o.Name)
				}
			}
		}
	}
	return out, venue
}

// propertyEventPeople: the player's own people for a meeting at their property (friends for a gathering, the crew,
// the professionals they know, business contacts). No registry lock held.
func propertyEventPeople(kind string, v0 WRProperty) []propCand {
	var out []propCand
	role := strings.TrimPrefix(kind, "host:")
	// the player's own people: friends for a gathering, the crew, the professionals they know
	for _, n := range personas() {
		if n.VNID == "" || n.Deceased || n.Following || n.Guard {
			continue
		}
		r := getRelation(n.Key, "player")
		if !r.Contact {
			continue
		}
		oc := strings.ToLower(propertyJob(n.Occupation))
		fit := false
		switch role {
		case "friend":
			fit = r.Affinity >= 30
		case "crew":
			fit = r.Affinity >= 20 && (strings.Contains(oc, "gang") || strings.Contains(oc, "dealer") || strings.Contains(oc, "hustler") || strings.Contains(oc, "criminal"))
		case "professional":
			fit = strings.Contains(oc, "lawyer") || strings.Contains(oc, "accountant") || strings.Contains(oc, "advis") || strings.Contains(oc, "consult") || strings.Contains(oc, "attorney")
		case "business":
			fit = strings.Contains(oc, "owner") || strings.Contains(oc, "business") || strings.Contains(oc, "executive") || strings.Contains(oc, "entrepreneur")
		}
		if fit {
			out = append(out, propCand{wevCand{Actor: n.VNID, About: firstNonEmpty(n.Occupation, "someone the player knows") + ": " + n.Name, Props: []string{v0.ID}}, v0.X, v0.Y})
		}
	}
	return out
}

// playerHoldingStatsLocked: the counts, from the player's buildings (wrMu held).
func playerHoldingStatsLocked(mine []WRProperty) holdStats {
	var h holdStats
	for _, p := range mine {
		h.Buildings++
		if propertyResidential(p) {
			h.Residential++
		} else {
			h.Commercial++
		}
	}
	return h
}

// landlordOutcome: what the player decided with a tenant (or an offer, or a prospect) happens: the tenant's
// relationship with the player moves (more for kindness, against for pressure, more against for pressure again),
// a prospect who's taken becomes an occupant paying rent, a tenant let go leaves, and a building the player agreed
// to sell is sold at the offer.
func landlordOutcome(q Quest, chosen string) {
	c := strings.ToLower(strings.TrimSpace(chosen))
	if c == "" || q.WorldCtx == nil {
		return
	}
	tid := q.TemplateID
	var d *RelDelta
	why := ""
	switch {
	case strings.HasPrefix(c, "forgive"):
		d, why = &RelDelta{Affinity: 12, Trust: 10, Loyalty: 6}, "you forgave the rent they owed"
	case strings.Contains(c, "extension") && !strings.HasPrefix(c, "refuse"), strings.HasPrefix(c, "renew at the same"), strings.HasPrefix(c, "ask them to stay"), strings.HasPrefix(c, "side with them"), strings.HasPrefix(c, "lease it"), strings.HasPrefix(c, "rent it"):
		d, why = &RelDelta{Affinity: 6, Trust: 5}, "you met them halfway as their landlord ("+chosen+")"
	case strings.Contains(c, "partial"):
		d, why = &RelDelta{Affinity: 3, Trust: 2}, "you took part of the rent they owed"
	case strings.HasPrefix(c, "demand"), strings.HasPrefix(c, "renew at a higher"), strings.HasPrefix(c, "refuse"), strings.HasPrefix(c, "don't renew"), strings.HasPrefix(c, "side with the other"):
		d, why = &RelDelta{Affinity: -6, Respect: 2}, "you pressed them as their landlord ("+chosen+")"
		// pressing the same tenant again: it costs more
		n := 0
		for _, o := range allQuests() {
			if o.ID != q.ID && o.GiverKey == q.GiverKey && o.WorldCtx != nil && strings.Contains(strings.ToLower(o.WorldCtx.Outcome), "decided: demand") {
				n++
			}
		}
		if n > 0 {
			d.Affinity -= 6 * float64(min(n, 3))
			why += ", again"
		}
	}
	if d != nil && q.GiverKey != "" && wevGiverIsTarget[tid] {
		applyRel(q.GiverKey, "landlord:"+q.ID, "custom", "landlord", why, d, RewardCtx{})
	}
	pid := ""
	if len(q.WorldCtx.PropertyIDs) > 0 {
		pid = q.WorldCtx.PropertyIDs[0]
	}
	switch {
	case tid == "unsolicited_purchase_offer" && strings.HasPrefix(c, "sell") && pid != "" && q.WorldCtx.AgreedPrice > 0:
		n, ok := personaByKey(q.GiverKey)
		pr, okp := propertyByID(pid)
		if !ok || !okp || pr.OwnerID != "player" {
			return
		}
		if what, err := sellToNPCWhat(n, pr.Name, q.WorldCtx.AgreedPrice, "building"); err != nil {
			docWrite("world", "the sale of "+pr.Name+" didn't go through: "+err.Error())
		} else {
			docWrite("world", fmt.Sprintf("%s sold %s to %s for $%d", playerName(), what, n.Name, q.WorldCtx.AgreedPrice))
		}
	case tid == "prospective_tenant" && strings.HasPrefix(c, "rent it") && pid != "":
		// the new tenant moves in: an occupant of the building, paying rent from the next game day
		who := ""
		for p := range questActorSet(&q) {
			if strings.HasPrefix(p, "vn-") && p != q.GiverID {
				who = p
			}
		}
		if who == "" {
			return
		}
		worldEnsure()
		wrMu.Lock()
		if b := canonicalPropertyLocked(pid); b != nil && b.OwnerID == "player" && !containsStr(b.OccupantIDs, who) {
			b.OccupantIDs = append(b.OccupantIDs, who)
			b.Revision++
			saveWorldLocked()
		}
		wrMu.Unlock()
		docWrite("world", "a new tenant moved into "+pid+": "+who)
	case tid == "tenant_departure" && strings.HasPrefix(c, "let them go") && pid != "":
		vn := q.GiverID
		worldEnsure()
		wrMu.Lock()
		if b := canonicalPropertyLocked(pid); b != nil {
			var keep []string
			for _, o := range b.OccupantIDs {
				if o != vn && !containsStr(actorIDsForVNLocked(vn), o) {
					keep = append(keep, o)
				}
			}
			if len(keep) != len(b.OccupantIDs) {
				b.OccupantIDs = keep
				b.Revision++
				saveWorldLocked()
			}
		}
		wrMu.Unlock()
	}
}
