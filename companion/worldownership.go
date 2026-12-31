package main

// (2.5.4) Corporate ownership: the people behind the companies that own buildings.
//
// A building's legal owner (WRProperty.OwnerID) can be a company. Who owns that company is its owners
// (WROrg.Owners: people and their shares in basis points), kept apart from who leads it (LeaderID), who's in it
// (Roles, affiliations), who owns the businesses inside the building (WRBusinessRef.OwnerID) and who manages them.
// One role never implies another.
//
// Every private company that owns at least one building has at least three active owners, all real registry
// people. A procedural company gets its owners the first time it's made, from the district's own investors where
// there are some: one shareholder of another company in the district, one local investor or business owner, and
// new investors only for the rest. That makes the companies of a district overlap, with no two of them owned by the
// same three people. The choice is deterministic (the save chain and the company's ID), made once and kept: a building
// found later never redraws it. A shareholder who dies stops owning (kept as history), and their share goes to the
// others, or to a new owner when fewer than three are left. A company from a mod or the player (or one the player
// gave owners) is never changed here: an incomplete one is only reported.
//
// Locking: every *Locked function here runs under wrMu. Nothing here saves (callers do), materializes anybody,
// or takes another lock except lazyName's takenNames (npcMu, as everywhere under wrMu).

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

const corpOwnersMin = 3

// orgPrivateCommercial: a privately owned company (not a government, a party, a gang, a public institution).
func orgPrivateCommercial(t string) bool {
	switch strings.ToLower(t) {
	case "corporation", "private_organization", "business", "company", "private_company", "investment_group", "holding_company", "real_estate_company":
		return true
	}
	return false
}

// orgPropertiesLocked: the canonical properties each organization legally owns.
func orgPropertiesLocked() map[string][]*WRProperty {
	out := map[string][]*WRProperty{}
	for _, id := range wrSortedPropIDsLocked() {
		if canonicalPropertyIDLocked(id) != id {
			continue
		}
		p, ok := effectivePropLocked(id)
		if !ok || p.ProviderRemovedBy != "" || p.OwnerID == "" || wr.Orgs[p.OwnerID] == nil {
			continue
		}
		out[p.OwnerID] = append(out[p.OwnerID], p)
	}
	return out
}

// organizationRequiresOwnersLocked: a private company that owns at least one building.
func organizationRequiresOwnersLocked(orgID string) bool {
	var o WROrg
	if !effectiveLocked("organization", orgID, &o) || !orgPrivateCommercial(o.Type) {
		return false
	}
	return len(orgPropertiesLocked()[orgID]) > 0
}

// activeOrganizationOwnersLocked: its owners now (the effective record: an override counts), each person once,
// alive and still here.
func activeOrganizationOwnersLocked(orgID string) []WROrganizationOwner {
	var o WROrg
	if !effectiveLocked("organization", orgID, &o) {
		return nil
	}
	return activeOwnersOf(o)
}

func activeOwnersOf(o WROrg) []WROrganizationOwner {
	var out []WROrganizationOwner
	seen := map[string]bool{}
	for _, x := range o.Owners {
		if x.EndedAt != "" || x.ActorID == "" || x.ActorID == "player" {
			continue
		}
		v, ok := actorViewLocked(x.ActorID)
		if !ok || v.Dead {
			continue
		}
		if a := wr.Actors[x.ActorID]; a != nil && (a.Status == "left" || a.Status == "dead") {
			continue
		}
		c := commercialCanonLocked(x.ActorID)
		if seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, x)
	}
	return out
}

// ownersOverriddenLocked: the player or a mod set this company's owners (an override, or the mod's authority).
func ownersOverriddenLocked(orgID string) bool {
	for _, o := range overridesForLocked("organization", orgID) {
		if _, ok := o.Fields["owners"]; ok {
			return true
		}
	}
	return false
}

// ownersAutomaticLocked: whether ViceNet may fill in this company's owners: one it made itself (procedural), or one
// with no owners on record at all that no mod is authoritative over.
func ownersAutomaticLocked(o *WROrg) bool {
	if ownersOverriddenLocked(o.ID) || wr.Authority["organization:"+o.ID] != "" || strings.HasPrefix(o.Source, "mod:") {
		return false
	}
	if o.Source == "procedural" || o.Source == "" {
		return true
	}
	return len(o.Owners) == 0
}

// ownersTarget: how many owners a new company starts with (a small one 3, larger groups more).
func ownersTarget(orgID string, props int) int {
	r := int(seeded(chainSeed()+orgID, "owners"))
	switch {
	case props >= 7:
		return 4 + r%5 // 4-8
	case props >= 3:
		return 3 + r%3 // 3-5
	}
	return 3
}

// ensureOrganizationOwnersLocked: the company has at least three active owners (filled in when ViceNet may, see
// ownersAutomaticLocked). Changed: the registry changed (the caller saves). An error: owners ViceNet may not
// complete (a mod's or the player's), left as they are.
func ensureOrganizationOwnersLocked(orgID, district string) (bool, error) {
	o := wr.Orgs[orgID]
	if o == nil || !orgPrivateCommercial(o.Type) {
		return false, nil
	}
	props := orgPropertiesLocked()[orgID]
	if len(props) == 0 {
		return false, nil
	}
	return ensureOwnersLocked(o, firstNonEmpty(district, props[0].District), len(props))
}

func ensureOwnersLocked(o *WROrg, district string, props int) (bool, error) {
	active := activeOwnersOf(*o)
	if len(active) >= corpOwnersMin {
		return false, nil
	}
	if !ownersAutomaticLocked(o) {
		return false, fmt.Errorf("%s has %d active owner(s) on record and its owners are set by the player or a mod: not changed", o.Name, len(active))
	}
	initial := len(o.Owners) == 0
	need := corpOwnersMin - len(active)
	if initial {
		need = ownersTarget(o.ID, props)
	}
	exclude := map[string]bool{}
	for _, x := range o.Owners {
		exclude[commercialCanonLocked(x.ActorID)] = true
	}
	var picked []string
	// the company's own procedural director becomes one of its first owners
	if initial && o.Source == "procedural" && o.LeaderID != "" && strings.HasPrefix(o.LeaderID, "wa_") && actorAliveLocked(o.LeaderID) && !exclude[commercialCanonLocked(o.LeaderID)] {
		picked = append(picked, o.LeaderID)
		exclude[commercialCanonLocked(o.LeaderID)] = true
	}
	picked = append(picked, selectDistrictCoOwnersLocked(o.ID, district, need-len(picked), exclude)...)
	if len(picked) == 0 {
		return false, nil
	}
	now := wrNow()
	for i, id := range picked {
		role := "shareholder"
		if initial && i == 0 {
			role = "founding_partner"
		} else if !initial {
			role = "successor_shareholder"
		}
		o.Owners = append(o.Owners, WROrganizationOwner{ActorID: id, Role: role, Source: "procedural", AcquiredAt: now})
	}
	rebalanceOwnersLocked(o, picked)
	delete(wrCache, "organization:"+o.ID) // read again as it is now
	if err := validateOrganizationOwnershipLocked(o.ID); err != nil {
		return true, err
	}
	o.Revision++
	var names []string
	for _, id := range picked {
		v, _ := actorViewLocked(id)
		names = append(names, v.Name)
	}
	wrHistLocked("ownership", o.ID, fmt.Sprintf("%s: %s now own part of it", o.Name, strings.Join(names, ", ")))
	powerLinksForLocked(picked, district)
	return true, nil
}

// rebalanceOwnersLocked: the active shares total 10000 again. A new company: shares by deterministic weights
// (varied, nobody given control by default). Owners added to an existing one take what's missing; otherwise the
// missing share goes to the others in proportion.
func rebalanceOwnersLocked(o *WROrg, added []string) {
	var act []int
	for i, x := range o.Owners {
		if x.EndedAt == "" && !x.Unspecified && actorAliveLocked(x.ActorID) {
			act = append(act, i)
		}
	}
	if len(act) == 0 {
		return
	}
	isNew := map[string]bool{}
	for _, id := range added {
		isNew[id] = true
	}
	total := 0
	var old, fresh []int
	for _, i := range act {
		if isNew[o.Owners[i].ActorID] {
			fresh = append(fresh, i)
		} else {
			old = append(old, i)
			total += o.Owners[i].OwnershipBPS
		}
	}
	if len(old) == 0 { // a new company
		split(o, fresh, 10000, func(i int) int { return 20 + int(seeded(chainSeed()+o.ID+o.Owners[i].ActorID, "share")%60) })
		return
	}
	missing := 10000 - total
	if missing <= 0 && len(fresh) == 0 {
		return
	}
	if len(fresh) > 0 {
		if missing <= 0 { // nothing free: the newcomers buy in, the others give a little each
			missing = 1000 * len(fresh)
			scaleDown(o, old, 10000-missing)
		}
		split(o, fresh, missing, func(i int) int { return 20 + int(seeded(chainSeed()+o.ID+o.Owners[i].ActorID, "share")%60) })
		return
	}
	split(o, old, 10000, func(i int) int { return max(1, o.Owners[i].OwnershipBPS) }) // in proportion to what they had
}

// split: total basis points over these owners by weight (largest remainder, exact total).
func split(o *WROrg, idx []int, total int, w func(int) int) {
	sum := 0
	for _, i := range idx {
		sum += w(i)
	}
	if sum == 0 {
		return
	}
	given := 0
	type rem struct{ i, r int }
	var rs []rem
	for _, i := range idx {
		v := total * w(i) / sum
		o.Owners[i].OwnershipBPS = v
		given += v
		rs = append(rs, rem{i, total * w(i) % sum})
	}
	sort.SliceStable(rs, func(a, b int) bool { return rs[a].r > rs[b].r })
	for k := 0; given < total; k++ {
		o.Owners[rs[k%len(rs)].i].OwnershipBPS++
		given++
	}
}

func scaleDown(o *WROrg, idx []int, to int) {
	split(o, idx, to, func(i int) int { return max(1, o.Owners[i].OwnershipBPS) })
}

// validateOrganizationOwnershipLocked: real people, each once, shares 0-10000, and a procedural company's active
// shares total exactly 10000.
func validateOrganizationOwnershipLocked(orgID string) error {
	var o WROrg
	if !effectiveLocked("organization", orgID, &o) {
		return errors.New("no such organization")
	}
	seen := map[string]bool{}
	total, specified := 0, 0
	for _, x := range o.Owners {
		if x.ActorID == "" || x.ActorID == "player" {
			return errors.New("an owner without a person (the player owns companies through their own records)")
		}
		if !actorExistsLocked(x.ActorID) {
			return fmt.Errorf("owner %q doesn't exist", x.ActorID)
		}
		if x.EndedAt != "" {
			continue
		}
		c := commercialCanonLocked(x.ActorID)
		if seen[c] {
			return fmt.Errorf("%s is listed as an owner twice", x.ActorID)
		}
		seen[c] = true
		if x.OwnershipBPS < 0 || x.OwnershipBPS > 10000 {
			return fmt.Errorf("a share of %d basis points isn't possible", x.OwnershipBPS)
		}
		if !x.Unspecified {
			total += x.OwnershipBPS
			specified++
		}
	}
	if total > 10000 {
		return fmt.Errorf("the shares add up to %d basis points (more than 100%%)", total)
	}
	if o.Source == "procedural" && specified > 0 && total != 10000 {
		return fmt.Errorf("the shares add up to %d basis points, not 10000", total)
	}
	return nil
}

// validateOwnersFieldLocked: an "owners" override (the dashboard, a mod) before it's stored.
func validateOwnersFieldLocked(v any) error {
	if v == nil {
		return nil
	}
	l, ok := v.([]any)
	if !ok {
		return errors.New("owners must be a list")
	}
	seen := map[string]bool{}
	total := 0
	for _, x := range l {
		m, ok := x.(map[string]any)
		if !ok {
			return errors.New("each owner must be an object")
		}
		id, _ := m["actorId"].(string)
		if id == "" || !actorExistsLocked(id) {
			return fmt.Errorf("owner %q doesn't exist", id)
		}
		if e, _ := m["endedAt"].(string); e != "" {
			continue
		}
		if seen[commercialCanonLocked(id)] {
			return fmt.Errorf("%s is listed as an owner twice", id)
		}
		seen[commercialCanonLocked(id)] = true
		bps, _ := m["ownershipBasisPoints"].(float64)
		if bps < 0 || bps > 10000 {
			return fmt.Errorf("a share of %.0f basis points isn't possible", bps)
		}
		if u, _ := m["percentageUnspecified"].(bool); !u {
			total += int(bps)
		}
	}
	if total > 10000 {
		return fmt.Errorf("the shares add up to %d basis points (more than 100%%)", total)
	}
	return nil
}

// ---------------------------------------------------------------- the district's investors

// districtPropertyOrganizationsLocked: the private companies owning buildings in the district.
func districtPropertyOrganizationsLocked(district string) []string {
	seen := map[string]bool{}
	var out []string
	for org, l := range orgPropertiesLocked() {
		o := wr.Orgs[org]
		if o == nil || !orgPrivateCommercial(o.Type) {
			continue
		}
		for _, p := range l {
			if strings.EqualFold(p.District, district) && !seen[org] {
				seen[org] = true
				out = append(out, org)
			}
		}
	}
	sort.Strings(out)
	return out
}

// districtCorporateOwnersLocked: the active shareholders of those companies, each once.
func districtCorporateOwnersLocked(district string) []string {
	seen := map[string]bool{}
	var out []string
	for _, org := range districtPropertyOrganizationsLocked(district) {
		for _, x := range activeOrganizationOwnersLocked(org) {
			if c := commercialCanonLocked(x.ActorID); !seen[c] {
				seen[c] = true
				out = append(out, x.ActorID)
			}
		}
	}
	return out
}

// districtLocalInvestorsLocked: people who already own buildings (individually) or businesses in the district.
func districtLocalInvestorsLocked(district string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(id string) {
		if !strings.HasPrefix(id, "wa_") || seen[id] || !actorAliveLocked(id) {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	for _, a := range wr.Actors {
		if a.Occupation == "Property Investor" && a.OrgID == "district:"+district {
			add(a.ID)
		}
	}
	for _, id := range wrSortedPropIDsLocked() {
		p, ok := effectivePropLocked(id)
		if !ok || !strings.EqualFold(p.District, district) || canonicalPropertyIDLocked(id) != id {
			continue
		}
		if p.OwnerType == "individual" || p.OwnerType == "family" {
			add(p.OwnerID)
		}
		for _, b := range p.Businesses {
			add(b.OwnerID)
		}
	}
	sort.Strings(out)
	return out
}

// selectDistrictCoOwnersLocked: required people to own part of orgID: one shareholder of another company in the
// district (the companies overlap), one local investor or business owner, the rest new investors. Bigger groups
// take one more of each where there are. Deterministic for the save chain and the company.
func selectDistrictCoOwnersLocked(orgID, district string, required int, exclude map[string]bool) []string {
	if required <= 0 {
		return nil
	}
	order := func(l []string) []string {
		sort.SliceStable(l, func(i, j int) bool {
			return seeded(chainSeed()+orgID+l[i], "coowner") < seeded(chainSeed()+orgID+l[j], "coowner")
		})
		return l
	}
	var out []string
	take := func(l []string, n int) {
		for _, id := range order(l) {
			if len(out) >= required || n <= 0 {
				return
			}
			c := commercialCanonLocked(id)
			if exclude[c] || !actorAliveLocked(id) {
				continue
			}
			exclude[c] = true
			out = append(out, id)
			n--
		}
	}
	share := 1 + required/4
	var others []string
	for _, id := range districtCorporateOwnersLocked(district) {
		// not one of this company's own: someone from another company
		mine := false
		if o := wr.Orgs[orgID]; o != nil {
			for _, x := range o.Owners {
				mine = mine || commercialCanonLocked(x.ActorID) == commercialCanonLocked(id)
			}
		}
		if !mine {
			others = append(others, id)
		}
	}
	take(others, share)
	take(districtLocalInvestorsLocked(district), share)
	for i := 0; len(out) < required && i < 40; i++ {
		a := newLazyActorLocked(fmt.Sprintf("coowner:%s:%d", orgID, i), "Property Investor", "", "", "wealthy")
		exclude[a.ID] = true
		out = append(out, a.ID)
	}
	return out
}

// organizationsOwnedByActorLocked: the companies this person owns part of now.
func organizationsOwnedByActorLocked(actorID string) []string {
	c := commercialCanonLocked(actorID)
	var out []string
	for id := range wr.Orgs {
		for _, x := range activeOrganizationOwnersLocked(id) {
			if commercialCanonLocked(x.ActorID) == c {
				out = append(out, id)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// repairCorporateOwnershipLocked: every company that owns a building and may be filled in has its owners.
// Returns how many changed (the caller saves).
func repairCorporateOwnershipLocked() int {
	props := orgPropertiesLocked()
	var ids []string
	for id := range props {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	n := 0
	for _, id := range ids {
		o := wr.Orgs[id]
		if o == nil || !orgPrivateCommercial(o.Type) {
			continue
		}
		changed, err := ensureOwnersLocked(o, props[id][0].District, len(props[id]))
		if changed {
			n++
		}
		if err != nil {
			docWrite("world", "ownership: "+err.Error())
		}
	}
	return n
}

// corporateOwnershipMigrationLocked: at load. The first time (an older save): the registry is backed up, then
// every company that owns a building gets its owners. Every load after: only what's missing (idempotent).
func corporateOwnershipMigrationLocked() {
	if !C().WorldRegistry || wr.Seeded == 0 {
		return
	}
	first := wr.CorporateOwnershipVersion < 1
	if first && wrPath != "" {
		if b, err := os.ReadFile(wrPath); err == nil {
			_ = os.WriteFile(wrPath+".before-2.5.4.bak", b, 0o644)
		}
	}
	n := repairCorporateOwnershipLocked()
	if first || n > 0 {
		wr.CorporateOwnershipVersion = 1
		if first {
			docWrite("world", fmt.Sprintf("corporate ownership: %d companies given their owners (the registry was backed up first)", n))
		}
		saveWorldLocked()
	}
}

// corporateOwnersOnDeathLocked: a shareholder who died stops owning (kept as history); their company is made
// whole again when ViceNet may. Returns whether anything changed.
func corporateOwnersOnDeathLocked(ids map[string]bool) bool {
	changed := false
	props := orgPropertiesLocked()
	for _, o := range wr.Orgs {
		hit := false
		for i := range o.Owners {
			if o.Owners[i].EndedAt == "" && ids[o.Owners[i].ActorID] {
				o.Owners[i].EndedAt, o.Owners[i].EndedWhy = wrNow(), "died"
				hit = true
			}
		}
		if !hit {
			continue
		}
		changed = true
		o.Revision++
		if ownersAutomaticLocked(o) {
			if l := props[o.ID]; len(l) > 0 && len(activeOwnersOf(*o)) < corpOwnersMin {
				_, _ = ensureOwnersLocked(o, l[0].District, len(l))
			} else {
				rebalanceOwnersLocked(o, nil)
			}
		}
	}
	return changed
}

// ---------------------------------------------------------------- the investors' wider circle

// powerLinksForLocked: each new owner is acquainted with one or two officials and one other investor or business
// owner of the district (persisted, once each).
func powerLinksForLocked(owners []string, district string) {
	for _, id := range owners {
		for _, c := range investorPoliticalCandidatesLocked(id, district) {
			addCommercialLinkLocked(id, c, "political_business_contact", "know each other through property and city business")
		}
		for _, c := range investorBusinessCandidatesLocked(id, district) {
			addCommercialLinkLocked(id, c, "district_investor", "fellow investors in "+district)
		}
	}
}

func addCommercialLinkLocked(a, b, kind, reason string) {
	if a == "" || b == "" || commercialCanonLocked(a) == commercialCanonLocked(b) {
		return
	}
	for _, l := range wr.CommercialLinks {
		if (l.A == a && l.B == b || l.A == b && l.B == a) && l.Kind == kind {
			return
		}
	}
	wr.CommercialLinks = append(wr.CommercialLinks, WRCommercialLink{A: a, B: b, Kind: kind, Reason: reason, Since: wrNow()})
}

var powerOfficeRe = []string{"planning", "housing", "council", "commission", "mayor", "zoning", "development", "representative", "senator", "governor", "party"}

// investorPoliticalCandidatesLocked: one or two office holders, the city's and the district's first (planning,
// housing, council, the mayor's office), then the state's.
func investorPoliticalCandidatesLocked(investorID, district string) []string {
	type cand struct {
		id    string
		score int
	}
	var l []cand
	for _, of := range wr.Offices {
		var e WROffice
		if !effectiveLocked("government_office", of.ID, &e) || e.HolderID == "" || !strings.HasPrefix(e.HolderID, "wa_") || !actorAliveLocked(e.HolderID) {
			continue
		}
		if commercialCanonLocked(e.HolderID) == commercialCanonLocked(investorID) {
			continue
		}
		t := strings.ToLower(e.Title + " " + e.Jurisdiction + " " + e.Seat)
		sc := 0
		for _, w := range powerOfficeRe {
			if strings.Contains(t, w) {
				sc += 2
			}
		}
		if district != "" && strings.Contains(t, strings.ToLower(district)) {
			sc += 3
		}
		if sc == 0 {
			continue
		}
		l = append(l, cand{e.HolderID, sc*1000 + int(seeded(chainSeed()+investorID+e.HolderID, "pol")%1000)})
	}
	sort.Slice(l, func(i, j int) bool { return l[i].score > l[j].score || l[i].score == l[j].score && l[i].id < l[j].id })
	want := 1 + int(seeded(chainSeed()+investorID, "polN")%2)
	var out []string
	seen := map[string]bool{}
	for _, c := range l {
		if len(out) >= want {
			break
		}
		if !seen[c.id] {
			seen[c.id] = true
			out = append(out, c.id)
		}
	}
	return out
}

// investorBusinessCandidatesLocked: another investor or business owner of the district.
func investorBusinessCandidatesLocked(investorID, district string) []string {
	c := commercialCanonLocked(investorID)
	var l []string
	for _, id := range districtLocalInvestorsLocked(district) {
		if commercialCanonLocked(id) != c {
			l = append(l, id)
		}
	}
	if len(l) == 0 {
		return nil
	}
	sort.SliceStable(l, func(i, j int) bool {
		return seeded(chainSeed()+investorID+l[i], "biz") < seeded(chainSeed()+investorID+l[j], "biz")
	})
	return l[:1]
}
