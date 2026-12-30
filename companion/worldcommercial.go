package main

// (2.5.4) Commercial tenancy: who knows whom because of who owns the building and who runs the business in it.
//
// For every canonical building: the people behind its legal owner (the person who owns it, or every active owner
// of the company that owns it), and for every business in it, its owner and its manager. Each of the landlord's
// people and each of the business's leaders know each other personally (both ways, every pair: no random pick and
// no limit). The co-owners of a company know each other. The acquaintances the ownership network made with
// officials and other investors (WRCommercialLink, persisted) are added. Ordinary employees get none of these.
//
// All of it is derived from the registry as it is now, into an index rebuilt after the registry is saved (never
// while it's read, never materializing anybody). Who knew whom before a sale or a new manager is kept apart
// (FormerCommercial): still acquaintances, no longer landlord and tenant.

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

type CommercialParty struct {
	ActorID        string `json:"actorId"`
	Name           string `json:"name"`
	Role           string `json:"role"` // property_owner, corporate_owner, business_owner, business_manager
	OrganizationID string `json:"organizationId,omitempty"`
	PropertyID     string `json:"propertyId,omitempty"`
	BusinessID     string `json:"businessId,omitempty"`
	BPS            int    `json:"ownershipBasisPoints,omitempty"`
}

type CommercialEdge struct {
	ActorA         string `json:"actorA"`
	ActorB         string `json:"actorB"`
	Kind           string `json:"kind"` // corporate_co_owner, corporate_landlord_business_owner, corporate_landlord_business_manager, commercial_landlord_tenant, political_business_contact, district_investor
	PropertyID     string `json:"propertyId,omitempty"`
	BusinessID     string `json:"businessId,omitempty"`
	OrganizationID string `json:"organizationId,omitempty"`
	District       string `json:"district,omitempty"`
}

type CommercialIndex struct {
	Edges          []CommercialEdge
	ByActor        map[string][]CommercialEdge // canonical person -> their edges
	ByProperty     map[string][]CommercialEdge
	ByBusiness     map[string][]CommercialEdge
	ByOrganization map[string][]CommercialEdge
	ByDistrict     map[string][]CommercialEdge
	Owns           map[string][]string // canonical person -> the companies they own part of now
	OrgOwners      map[string][]WROrganizationOwner
	OrgProps       map[string][]string // company -> the buildings it owns (canonical)
}

var comIdx *CommercialIndex // under wrMu; nil after every save

func invalidateCommercialIndexLocked() { comIdx = nil }

// commercialCanonLocked: one person, one key: a registry person made a character is their character.
func commercialCanonLocked(id string) string {
	id = strings.TrimPrefix(id, "vn:")
	if a := wr.Actors[id]; a != nil && a.ResolvedVN != "" {
		return a.ResolvedVN
	}
	return id
}

func sameCommercialActorLocked(a, b string) bool {
	return a != "" && b != "" && commercialCanonLocked(a) == commercialCanonLocked(b)
}

func commercialIndexLocked() *CommercialIndex {
	if comIdx == nil {
		comIdx = buildCommercialIndexLocked()
	}
	return comIdx
}

// resolvePropertyLandlordsLocked: the people behind the building's legal owner (alive, each once). A company's
// director isn't one of them unless they own part of it.
func resolvePropertyLandlordsLocked(propertyID string) []CommercialParty {
	pid := canonicalPropertyIDLocked(propertyID)
	p, ok := effectivePropLocked(pid)
	if !ok || p.OwnerID == "" || p.OwnerID == "player" {
		return nil
	}
	if o := wr.Orgs[p.OwnerID]; o != nil {
		var e WROrg
		if !effectiveLocked("organization", o.ID, &e) || !orgPrivateCommercial(e.Type) {
			return nil // a government, a party, a gang: not a landlord anyone knows through the lease
		}
		var out []CommercialParty
		for _, x := range activeOwnersOf(e) {
			v, _ := actorViewLocked(x.ActorID)
			out = append(out, CommercialParty{ActorID: x.ActorID, Name: v.Name, Role: "corporate_owner", OrganizationID: o.ID, PropertyID: pid, BPS: x.OwnershipBPS})
		}
		return out
	}
	v, ok := actorViewLocked(p.OwnerID)
	if !ok || v.Dead {
		return nil
	}
	return []CommercialParty{{ActorID: p.OwnerID, Name: v.Name, Role: "property_owner", PropertyID: pid}}
}

// resolveBusinessLeadershipLocked: the business's owner and manager (one person once, with both roles when it's
// the same one). The player isn't a party here (no record is made for them).
func resolveBusinessLeadershipLocked(businessID string) []CommercialParty {
	b, p, ok := businessByIDEffLocked(businessID)
	if !ok {
		return nil
	}
	return leadershipOfRefLocked(b, p.ID)
}

// leadershipOfRefLocked: the same, for a business record already in hand (the index: no search through every
// building for each business).
func leadershipOfRefLocked(b WRBusinessRef, pid string) []CommercialParty {
	var out []CommercialParty
	add := func(id, role string) {
		if id == "" || id == "player" {
			return
		}
		v, ok := actorViewLocked(id)
		if !ok || v.Dead {
			return
		}
		for i := range out {
			if sameCommercialActorLocked(out[i].ActorID, id) {
				out[i].Role += "+" + role
				return
			}
		}
		out = append(out, CommercialParty{ActorID: id, Name: v.Name, Role: role, PropertyID: pid, BusinessID: b.ID})
	}
	add(b.OwnerID, "business_owner")
	add(b.ManagerID, "business_manager")
	return out
}

// businessLandlordContactsLocked: the landlord's people for a business (its own building, by its IDs).
func businessLandlordContactsLocked(businessID string) []CommercialParty {
	_, p, ok := businessByIDEffLocked(businessID)
	if !ok {
		return nil
	}
	return resolvePropertyLandlordsLocked(p.ID)
}

func edgeKindFor(role string) string {
	switch {
	case strings.Contains(role, "business_owner"):
		return "corporate_landlord_business_owner"
	case strings.Contains(role, "business_manager"):
		return "corporate_landlord_business_manager"
	}
	return "commercial_landlord_tenant"
}

func buildCommercialIndexLocked() *CommercialIndex {
	x := &CommercialIndex{ByActor: map[string][]CommercialEdge{}, ByProperty: map[string][]CommercialEdge{}, ByBusiness: map[string][]CommercialEdge{},
		ByOrganization: map[string][]CommercialEdge{}, ByDistrict: map[string][]CommercialEdge{}, Owns: map[string][]string{},
		OrgOwners: map[string][]WROrganizationOwner{}, OrgProps: map[string][]string{}}
	seen := map[string]bool{}
	add := func(e CommercialEdge) {
		a, b := commercialCanonLocked(e.ActorA), commercialCanonLocked(e.ActorB)
		if a == "" || b == "" || a == b || a == "player" || b == "player" {
			return
		}
		lo, hi := a, b
		if lo > hi {
			lo, hi = hi, lo
		}
		k := lo + "|" + hi + "|" + e.Kind + "|" + e.BusinessID + "|" + e.OrganizationID
		if seen[k] {
			return
		}
		seen[k] = true
		x.Edges = append(x.Edges, e)
	}
	for org, l := range orgPropertiesLocked() {
		for _, p := range l {
			x.OrgProps[org] = append(x.OrgProps[org], p.ID)
		}
	}
	// co-owners
	var orgIDs []string
	for id := range wr.Orgs {
		orgIDs = append(orgIDs, id)
	}
	sort.Strings(orgIDs)
	for _, id := range orgIDs {
		var o WROrg
		if !effectiveLocked("organization", id, &o) || len(o.Owners) == 0 {
			continue
		}
		act := activeOwnersOf(o)
		x.OrgOwners[id] = act
		d := ""
		if l := x.OrgProps[id]; len(l) > 0 {
			if p, ok := effectivePropLocked(l[0]); ok {
				d = p.District
			}
		}
		for i, a := range act {
			c := commercialCanonLocked(a.ActorID)
			x.Owns[c] = append(x.Owns[c], id)
			for _, b := range act[i+1:] {
				add(CommercialEdge{ActorA: a.ActorID, ActorB: b.ActorID, Kind: "corporate_co_owner", OrganizationID: id, District: d})
			}
		}
	}
	// landlords and their tenants' leaders
	for _, pid := range wrSortedPropIDsLocked() {
		if canonicalPropertyIDLocked(pid) != pid {
			continue
		}
		p, ok := effectivePropLocked(pid)
		if !ok || p.ProviderRemovedBy != "" || len(p.Businesses) == 0 {
			continue
		}
		landlords := resolvePropertyLandlordsLocked(pid)
		if len(landlords) == 0 {
			continue
		}
		done := map[string]bool{}
		for _, biz := range p.Businesses {
			bid := canonicalBusinessIDLocked(biz.ID)
			if bid == "" || done[bid] {
				continue
			}
			done[bid] = true
			for _, ll := range landlords {
				for _, person := range leadershipOfRefLocked(biz, pid) {
					if sameCommercialActorLocked(ll.ActorID, person.ActorID) {
						continue
					}
					add(CommercialEdge{ActorA: ll.ActorID, ActorB: person.ActorID, Kind: edgeKindFor(person.Role), PropertyID: pid,
						BusinessID: bid, OrganizationID: ll.OrganizationID, District: p.District})
				}
			}
		}
	}
	// the persisted wider circle (officials, fellow investors)
	for _, l := range wr.CommercialLinks {
		if actorAliveLocked(l.A) && actorAliveLocked(l.B) {
			add(CommercialEdge{ActorA: l.A, ActorB: l.B, Kind: l.Kind})
		}
	}
	for _, e := range x.Edges {
		for _, k := range []string{commercialCanonLocked(e.ActorA), commercialCanonLocked(e.ActorB)} {
			x.ByActor[k] = append(x.ByActor[k], e)
		}
		if e.PropertyID != "" {
			x.ByProperty[e.PropertyID] = append(x.ByProperty[e.PropertyID], e)
		}
		if e.BusinessID != "" {
			x.ByBusiness[e.BusinessID] = append(x.ByBusiness[e.BusinessID], e)
		}
		if e.OrganizationID != "" {
			x.ByOrganization[e.OrganizationID] = append(x.ByOrganization[e.OrganizationID], e)
		}
		if e.District != "" {
			x.ByDistrict[e.District] = append(x.ByDistrict[e.District], e)
		}
	}
	return x
}

// commercialRelationshipEdgesLocked: every current commercial acquaintance.
func commercialRelationshipEdgesLocked() []CommercialEdge { return commercialIndexLocked().Edges }

// districtPowerConnectionsLocked: the investors' acquaintances with officials and other investors in a district.
func districtPowerConnectionsLocked(district string) []CommercialEdge {
	var out []CommercialEdge
	owners := map[string]bool{}
	for _, id := range districtCorporateOwnersLocked(district) {
		owners[commercialCanonLocked(id)] = true
	}
	for _, e := range commercialIndexLocked().Edges {
		if (e.Kind == "political_business_contact" || e.Kind == "district_investor") && (owners[commercialCanonLocked(e.ActorA)] || owners[commercialCanonLocked(e.ActorB)]) {
			out = append(out, e)
		}
	}
	return out
}

// commercialPartiesForActorLocked: the people this person knows through ownership and tenancy, each once, with
// what they are to them (seen from this side).
func commercialPartiesForActorLocked(actorID string) []vipContact {
	x := commercialIndexLocked()
	me := commercialCanonLocked(actorID)
	var out []vipContact
	at := map[string]int{}
	for _, e := range x.ByActor[me] {
		other, mine := e.ActorB, e.ActorA
		if commercialCanonLocked(other) == me {
			other, mine = e.ActorA, e.ActorB
		}
		_ = mine
		oc := commercialCanonLocked(other)
		v, ok := actorViewLocked(other)
		if !ok || v.Dead {
			continue
		}
		reason, kind := describeEdgeLocked(e, me)
		i, has := at[oc]
		if !has {
			ref := other
			if strings.HasPrefix(oc, "vn-") && !strings.HasPrefix(other, "wa_") {
				ref = oc
			}
			out = append(out, vipContact{ActorID: ref, Name: v.Name, Kind: kind})
			i = len(out) - 1
			at[oc] = i
		}
		c := &out[i]
		c.RelationshipReasons = appendUniq(c.RelationshipReasons, reason)
		c.Roles = appendUniq(c.Roles, e.Kind)
		if e.OrganizationID != "" {
			c.OrganizationIDs = appendUniq(c.OrganizationIDs, e.OrganizationID)
		}
		if e.PropertyID != "" {
			c.PropertyIDs = appendUniq(c.PropertyIDs, e.PropertyID)
		}
		if e.BusinessID != "" {
			c.BusinessIDs = appendUniq(c.BusinessIDs, e.BusinessID)
		}
		if kind == "official" {
			c.Kind = "official"
		}
	}
	for i := range out {
		out[i].What = strings.Join(out[i].RelationshipReasons, "; ")
	}
	return out
}

// corporateTenantContactsLocked: for a shareholder or a landlord: the owners and managers of the businesses in
// their buildings (and their co-owners).
func corporateTenantContactsLocked(actorID string) []vipContact {
	var out []vipContact
	for _, c := range commercialPartiesForActorLocked(actorID) {
		for _, r := range c.Roles {
			if strings.HasPrefix(r, "corporate_landlord") || r == "commercial_landlord_tenant" || r == "corporate_co_owner" {
				out = append(out, c)
				break
			}
		}
	}
	return out
}

func orgNameLocked(id string) string {
	if o := wr.Orgs[id]; o != nil {
		return o.Name
	}
	return id
}

func bizNameLocked(id string) string {
	if b, p, ok := businessByIDEffLocked(id); ok {
		if strings.EqualFold(b.Name, p.Name) {
			return b.Name
		}
		return b.Name + " (in " + p.Name + ")"
	}
	return id
}

// describeEdgeLocked: the edge in words, seen from me's side, and the contact kind (owner / official / business).
func describeEdgeLocked(e CommercialEdge, me string) (string, string) {
	aIsMe := commercialCanonLocked(e.ActorA) == me
	switch e.Kind {
	case "corporate_co_owner":
		return "co-owner with you of " + orgNameLocked(e.OrganizationID), "owner"
	case "corporate_landlord_business_owner", "corporate_landlord_business_manager", "commercial_landlord_tenant":
		role := map[string]string{"corporate_landlord_business_owner": "owns", "corporate_landlord_business_manager": "manages", "commercial_landlord_tenant": "runs"}[e.Kind]
		if aIsMe { // I'm the landlord's side: they're my tenant's leader
			return fmt.Sprintf("%s %s, a tenant in your building", role, bizNameLocked(e.BusinessID)), "business"
		}
		if e.OrganizationID != "" {
			return fmt.Sprintf("co-owner of %s, which owns the building %s is in (your landlord)", orgNameLocked(e.OrganizationID), bizNameLocked(e.BusinessID)), "owner"
		}
		return "owns the building " + bizNameLocked(e.BusinessID) + " is in (your landlord)", "owner"
	case "political_business_contact":
		other := e.ActorB
		if !aIsMe {
			other = e.ActorA
		}
		if t := officeTitleOfLocked(other); t != "" {
			return t + ": you know each other through property and city business", "official"
		}
		return "a property investor you know through city business", "owner"
	case "district_investor":
		return "a fellow investor in the district", "owner"
	}
	return e.Kind, "owner"
}

func officeTitleOfLocked(actorID string) string {
	for _, of := range wr.Offices {
		var e WROffice
		if effectiveLocked("government_office", of.ID, &e) && e.HolderID != "" && sameCommercialActorLocked(e.HolderID, actorID) {
			return e.Title
		}
	}
	return ""
}

// describeCommercialPartyLocked: a landlord-side person as a tenant business's people know them.
func describeCommercialPartyLocked(party CommercialParty, business WRBusinessRef) string {
	switch party.Role {
	case "corporate_owner":
		return fmt.Sprintf("co-owner of %s, which owns the building %s operates in (your landlord)", orgNameLocked(party.OrganizationID), business.Name)
	case "property_owner":
		return "owns the building " + business.Name + " operates in (your landlord)"
	}
	return party.Role
}

// formerCommercialKey: one pair, either way round.
func formerCommercialKey(a, b string) string {
	if a > b {
		a, b = b, a
	}
	return a + "|" + b
}

// noteFormerCommercialLocked: before an ownership or management change of this building: who knew whom through it
// is kept (they still know each other after the sale; they just aren't landlord and tenant any more).
func noteFormerCommercialLocked(propertyID string) {
	pid := canonicalPropertyIDLocked(propertyID)
	for _, e := range commercialIndexLocked().ByProperty[pid] {
		k := formerCommercialKey(commercialCanonLocked(e.ActorA), commercialCanonLocked(e.ActorB))
		if _, ok := wr.FormerCommercial[k]; !ok {
			reason, _ := describeEdgeLocked(e, commercialCanonLocked(e.ActorB))
			wr.FormerCommercial[k] = "knew each other through " + bizNameLocked(e.BusinessID) + " (" + reason + ")"
		}
	}
}

// commerciallyAcquaintedLocked: two people who know each other through ownership or tenancy, now or before.
func commerciallyAcquaintedLocked(a, b string) (bool, string) {
	ca, cb := commercialCanonLocked(a), commercialCanonLocked(b)
	if ca == "" || cb == "" || ca == cb {
		return false, ""
	}
	for _, e := range commercialIndexLocked().ByActor[ca] {
		if commercialCanonLocked(e.ActorA) == cb || commercialCanonLocked(e.ActorB) == cb {
			r, _ := describeEdgeLocked(e, ca)
			return true, r
		}
	}
	if r, ok := wr.FormerCommercial[formerCommercialKey(ca, cb)]; ok {
		return true, r
	}
	return false, ""
}

// ---------------------------------------------------------------- in their own words

func bpsWords(x WROrganizationOwner) string {
	if x.Unspecified {
		return "a share"
	}
	if x.OwnershipBPS%100 == 0 {
		return fmt.Sprintf("%d%%", x.OwnershipBPS/100)
	}
	return fmt.Sprintf("%.2f%%", float64(x.OwnershipBPS)/100)
}

// corporateOwnershipNote (2.5.4): a shareholder's own companies: their stake, their co-owners, the buildings, and
// the businesses in them with their owners and managers (people they know). Short unless full.
func corporateOwnershipNote(n NPC) []string { return corporateOwnershipLines(n, false) }

func corporateOwnershipLines(n NPC, full bool) []string {
	if n.VNID == "" || !C().WorldRegistry {
		return nil
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	x := commercialIndexLocked()
	me := commercialCanonLocked(n.VNID)
	orgs := x.Owns[me]
	if len(orgs) == 0 {
		return nil
	}
	var out []string
	maxProps, maxBiz := 3, 4
	if full {
		maxProps, maxBiz = 12, 16
	}
	for _, org := range orgs {
		var mine string
		var others []string
		for _, o := range x.OrgOwners[org] {
			if commercialCanonLocked(o.ActorID) == me {
				mine = bpsWords(o)
				continue
			}
			v, _ := actorViewLocked(o.ActorID)
			others = append(others, v.Name+" "+bpsWords(o))
			toldName(n.Key, v.Name)
		}
		var line strings.Builder
		fmt.Fprintf(&line, "[YOUR COMPANY] You own %s of %s", firstNonEmpty(mine, "a share"), orgNameLocked(org))
		if len(others) > 0 {
			fmt.Fprintf(&line, ", with %s: your fellow shareholders, whom you know well", joinAnd(others))
		}
		props := x.OrgProps[org]
		if len(props) > 0 {
			var names []string
			for i, pid := range props {
				if i >= maxProps {
					names = append(names, fmt.Sprintf("%d more", len(props)-maxProps))
					break
				}
				if p, ok := effectivePropLocked(pid); ok {
					names = append(names, p.Name)
				}
			}
			fmt.Fprintf(&line, ". It owns %d building%s: %s", len(props), map[bool]string{true: "", false: "s"}[len(props) == 1], strings.Join(names, ", "))
		}
		line.WriteString(".")
		var tenants []string
		count := 0
		for _, pid := range props {
			p, ok := effectivePropLocked(pid)
			if !ok {
				continue
			}
			for _, b := range p.Businesses {
				lead := leadershipOfRefLocked(b, pid)
				if len(lead) == 0 {
					continue
				}
				count++
				if count > maxBiz {
					continue
				}
				var who []string
				for _, l := range lead {
					if commercialCanonLocked(l.ActorID) == me {
						continue
					}
					r := map[string]string{"business_owner": "owns it", "business_manager": "manages it", "business_owner+business_manager": "owns and runs it"}[l.Role]
					who = append(who, l.Name+" "+firstNonEmpty(r, l.Role))
					toldName(n.Key, l.Name)
				}
				if len(who) > 0 {
					tenants = append(tenants, b.Name+" ("+strings.Join(who, ", ")+")")
				}
			}
		}
		if len(tenants) > 0 {
			more := ""
			if count > maxBiz {
				more = fmt.Sprintf(" and %d more", count-maxBiz)
			}
			fmt.Fprintf(&line, " [BUSINESSES IN YOUR PROPERTIES] %s%s operate in your company's buildings: you know their owners and managers personally. Your company owns the buildings, not those businesses.", strings.Join(tenants, "; "), more)
		}
		out = append(out, line.String())
	}
	return out
}

var commercialTalkRe = regexp.MustCompile(`(?i)\b(own(s|er|ers|ed)?|landlord|building|propert(y|ies)|compan(y|ies)|partners?|shareholders?|investors?|invest(ment|ments|ing)?|portfolio|manag(er|es|ement)|tenants?|lease|rent|introduc\w*|connect\w*|network\w*|politic\w*|who (do|does) you know)\b`)

// commercialContactsNote (2.5.4): when the talk turns to ownership, landlords, partners, introductions: the whole
// network they know, from the registry (names only from there).
func commercialContactsNote(n NPC, said string) []string {
	if said == "" || !commercialTalkRe.MatchString(said) || n.VNID == "" || !C().WorldRegistry {
		return nil
	}
	out := corporateOwnershipLines(n, true)
	l := bizContactsOf(n)
	if len(l) == 0 {
		return out
	}
	var parts []string
	for i, c := range l {
		if i >= 14 {
			parts = append(parts, fmt.Sprintf("%d more", len(l)-14))
			break
		}
		parts = append(parts, c.Name+" ("+c.What+")")
	}
	out = append(out, "[YOUR BUSINESS NETWORK] People you know personally through ownership, your business and your buildings: "+strings.Join(parts, "; ")+". These come from the record: never add owners, partners or contacts who aren't on it, and never swap one for another. You can offer to introduce "+playerName()+" to any of them.")
	return out
}

// commercialColleagueEdge: one direction of an acquaintance, for the colleague index (who knows whom).
type commercialColleagueEdge struct {
	From  string    // the knower (raw ID: a VNID or wa_)
	Other colPerson // who they know, and as what
}

// commercialColleagueEdges: every current commercial acquaintance both ways, worked out under wrMu and handed out
// (buildColleagues takes no lock while it links them).
func commercialColleagueEdges() []commercialColleagueEdge {
	if !C().WorldRegistry {
		return nil
	}
	wrMu.Lock()
	defer wrMu.Unlock()
	var out []commercialColleagueEdge
	person := func(id string) (colPerson, bool) {
		v, ok := actorViewLocked(id)
		if !ok || v.Dead {
			return colPerson{}, false
		}
		vn := v.VN
		if a := wr.Actors[id]; a != nil && a.ResolvedVN != "" {
			vn = a.ResolvedVN
		}
		return colPerson{ID: id, VN: vn, Name: v.Name}, true
	}
	for _, e := range commercialIndexLocked().Edges {
		for _, d := range [][2]string{{e.ActorA, e.ActorB}, {e.ActorB, e.ActorA}} {
			p, ok := person(d[1])
			if !ok {
				continue
			}
			reason, _ := describeEdgeLocked(e, commercialCanonLocked(d[0]))
			p.Title = reason
			if e.OrganizationID != "" {
				p.Org, p.OrgID = orgNameLocked(e.OrganizationID), e.OrganizationID
			}
			out = append(out, commercialColleagueEdge{From: d[0], Other: p})
		}
	}
	return out
}

// commercialAcquainted: for introductions: two people (keys, VNIDs, "rec:<actorId>" or actor IDs, made characters
// or not yet) who already know each other through ownership or tenancy, now or before.
func commercialAcquainted(a, b string) (bool, string) {
	if !C().WorldRegistry {
		return false, ""
	}
	ref := func(id string) string {
		id = strings.TrimPrefix(strings.TrimPrefix(id, "rec:"), "vn:")
		if !strings.HasPrefix(id, "wa_") && !strings.HasPrefix(id, "vn-") {
			if n, ok := personaByKey(id); ok && n.VNID != "" {
				return n.VNID
			}
		}
		return id
	}
	ra, rb := ref(a), ref(b)
	if ra == "" || rb == "" || ra == "player" || rb == "player" {
		return false, ""
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	return commerciallyAcquaintedLocked(ra, rb)
}
