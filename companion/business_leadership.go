package main

// (2.3.6) Business leadership. A building's owner (WRProperty.OwnerID) and the owner of the business inside it
// are different people: Sarah waits tables at La Casita; Michelle Collins owns La Casita; Anthony Williams manages
// it; Robert Anderson owns the building. Every business ViceNet recognises (a WRBusinessRef in its property: the
// one World Registry record, no second registry) gets, the first time anyone needs it, a stable ID, a category, an
// owner and one current manager. Owners and managers are lazy World Registry actors (a name and an occupation, no
// biography, never spawned) until the player meets them or someone calls them; then wrResolveActor makes the one
// character they are from then on. Everything here is deterministic (seeded by the business ID): no AI call.

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// bizIdx: ViceNet person (or actor) ID -> the businesses they own or manage. Rebuilt after any registry change.
var bizIdx map[string][]bizRoleRef

type bizRoleRef struct {
	BusinessID string
	PropertyID string
	Role       string // owner | manager
}

var bizCats = []struct{ word, cat string }{
	{"restaurant", "restaurant"}, {"diner", "restaurant"}, {"grill", "restaurant"}, {"bistro", "restaurant"}, {"pizz", "restaurant"},
	{"taco", "restaurant"}, {"burger", "restaurant"}, {"kitchen", "restaurant"}, {"cantina", "restaurant"}, {"casita", "restaurant"},
	{"cafe", "cafe"}, {"café", "cafe"}, {"coffee", "cafe"}, {"bakery", "bakery"}, {"deli", "deli"},
	{"bar", "bar"}, {"pub", "bar"}, {"tavern", "bar"}, {"lounge", "bar"}, {"club", "nightclub"},
	{"hotel", "hotel"}, {"motel", "hotel"}, {"inn", "hotel"}, {"resort", "hotel"},
	{"gas", "gas station"}, {"liquor", "store"}, {"market", "store"}, {"mart", "store"}, {"store", "store"}, {"shop", "store"},
	{"bodega", "store"}, {"pharmacy", "store"}, {"boutique", "store"}, {"salon", "salon"}, {"barber", "salon"}, {"spa", "salon"},
	{"gym", "gym"}, {"fitness", "gym"}, {"garage", "garage"}, {"auto", "garage"}, {"motor", "garage"}, {"car wash", "garage"},
	{"tattoo", "tattoo parlor"}, {"laundr", "laundromat"}, {"strip", "nightclub"}, {"casino", "casino"},
}

// businessCategoryOf: what kind of business it is (its name, then the game place's category, then the building).
func businessCategoryOf(p WRProperty, site string) string {
	low := " " + strings.ToLower(firstNonEmpty(site, p.Name)) + " "
	for _, c := range bizCats {
		if strings.Contains(low, c.word) {
			return c.cat
		}
	}
	for _, pl := range places {
		if strings.EqualFold(pl.Name, p.Place) || strings.EqualFold(pl.Name, site) {
			c := strings.ToLower(pl.Category)
			for _, k := range bizCats {
				if strings.Contains(c, k.word) {
					return k.cat
				}
			}
		}
	}
	switch p.Type {
	case "nightlife":
		return "bar"
	case "hotel":
		return "hotel"
	case "garage":
		return "garage"
	}
	return "business"
}

// bizLarge: a business big enough that its owner doesn't run it day to day.
func bizLarge(cat string) bool {
	switch cat {
	case "hotel", "nightclub", "casino":
		return true
	}
	return false
}

func bizTitle(cat string) string {
	if cat == "" || cat == "business" {
		return "Business"
	}
	w := strings.Fields(cat)
	for i := range w {
		w[i] = strings.ToUpper(w[i][:1]) + w[i][1:]
	}
	return strings.Join(w, " ")
}

// bizNow: the registry's timestamp (wall clock: when it was written, not the in-game date).
func bizNow() string { return time.Now().UTC().Format(time.RFC3339) }

// gameDateWords: today's in-game date ("December 28"), or "" when the game isn't there.
func gameDateWords() string {
	s := currentWorld()
	if s == nil || s.Clock.Day <= 0 {
		return ""
	}
	return fmt.Sprintf("%s %d", time.Month(month0(s.Clock.Mon)+1).String(), s.Clock.Day)
}

// actorAliveLocked: an actor (or ViceNet person) who exists and isn't dead.
func actorAliveLocked(id string) bool {
	v, ok := actorViewLocked(id)
	return ok && !v.Dead
}

// playerPlaceNames: the names of the player's Sever places (staffed now), taken before the registry lock.
func playerPlaceNames() map[string]bool {
	out := map[string]bool{}
	for _, w := range workplaces() {
		out[strings.ToLower(strings.TrimSpace(w.Name))] = true
	}
	return out
}

// ensureBizLeadershipLocked: the business called site in p (the building's own business when site is the
// building's name), made the first time, with its owner and manager. Returns the live record and whether
// anything changed (the caller saves).
func ensureBizLeadershipLocked(p *WRProperty, site string, playerPlaces map[string]bool) (*WRBusinessRef, bool) {
	if p == nil {
		return nil, false
	}
	if c := canonicalPropertyLocked(p.ID); c != nil && c != p { // (2.5.0) an old record: the property it's part of
		p = c
	}
	site = strings.TrimSpace(firstNonEmpty(site, p.Name))
	changed := false
	// (2.5.0) the business by identity: its name or one it's known by, an equivalent name, the building's own
	// name for its main business; an alias never gets a boss of its own
	b, _ := findCanonicalBusinessLocked(p, site)
	if b == nil && (strings.EqualFold(site, p.Name) || propertyHasName(p, site)) && len(p.Businesses) == 1 && !strings.HasPrefix(p.Businesses[0].ID, "business:service:") {
		b = &p.Businesses[0] // the building's one business, whatever it was called
	}
	if b == nil {
		id := "business:" + p.ID
		if !strings.EqualFold(site, p.Name) {
			id += ":" + slug(site)
		}
		for n := 2; ; n++ { // never someone else's ID
			taken := false
			for _, x := range p.Businesses {
				taken = taken || x.ID == id
			}
			if !taken {
				break
			}
			id = fmt.Sprintf("business:%s:%d", p.ID, n)
		}
		op := ""
		if playerPlaces[strings.ToLower(site)] {
			op = "player"
		}
		p.Businesses = append(p.Businesses, WRBusinessRef{ID: id, Name: site, Operator: op, PropertyID: p.ID, CreatedAt: bizNow()})
		b = &p.Businesses[len(p.Businesses)-1]
		if p.BusinessID == "" {
			p.BusinessID = id
		}
		p.Revision++
		changed = true
		go worldEvent("business.created", map[string]any{"businessId": id, "propertyId": p.ID, "name": site}, "")
	}
	if b.PropertyID == "" {
		b.PropertyID, changed = p.ID, true
	}
	if b.Category == "" {
		b.Category, changed = businessCategoryOf(*p, b.Name), true
	}
	if b.OwnerID == "" {
		seed := "bizowner:" + b.ID
		switch {
		case b.Operator == "player":
			b.OwnerID = "player"
		case b.Operator != "" && actorAliveLocked(b.Operator):
			b.OwnerID = b.Operator
		case (p.OwnerType == "individual" || p.OwnerType == "family") && strings.HasPrefix(p.OwnerID, "wa_") && actorAliveLocked(p.OwnerID) &&
			seeded(chainSeed()+seed, "ownsbuilding")%3 == 0:
			b.OwnerID = p.OwnerID // the building's owner runs their own business in it
		default:
			a := newLazyActorLocked(seed, bizTitle(b.Category)+" Owner", "", "", "upper")
			b.OwnerID = a.ID
		}
		if b.Operator == "" {
			b.Operator = b.OwnerID
		}
		b.ManagerCanSell = b.OwnerID != "player" && seeded(chainSeed()+seed, "mandate")%3 == 0
		changed = true
		go worldEvent("business.owner_changed", map[string]any{"businessId": b.ID, "propertyId": p.ID, "ownerId": b.OwnerID, "previousOwnerId": "", "how": "assigned"}, "")
	}
	if b.ManagerID == "" && b.OwnerID != "player" {
		small := !bizLarge(b.Category) && seeded(chainSeed()+"bizmgr:"+b.ID, "small")%3 == 0
		if small && actorAliveLocked(b.OwnerID) {
			b.ManagerID, b.ManagerSource = b.OwnerID, "owner" // a small place: the owner runs it
		} else {
			a := newLazyActorLocked(fmt.Sprintf("bizmgr:%s:%d", b.ID, len(b.PrevManagerIDs)), bizTitle(b.Category)+" Manager", "", "", "middle")
			b.ManagerID, b.ManagerSource = a.ID, "procedural"
		}
		changed = true
		go worldEvent("business.manager_changed", map[string]any{"businessId": b.ID, "propertyId": p.ID, "managerId": b.ManagerID, "previousManagerId": "", "how": b.ManagerSource}, "")
	}
	if changed {
		p.Revision++
	}
	return b, changed
}

// ensureBusinessLeadership: the same, from outside the lock (saved when it changed anything).
func ensureBusinessLeadership(propID, site string) (WRBusinessRef, bool) {
	if !C().WorldRegistry {
		return WRBusinessRef{}, false
	}
	pp := playerPlaceNames()
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	if c := canonicalPropertyIDLocked(propID); c != "" { // (2.5.0)
		propID = c
	}
	p := wr.Props[propID]
	if p == nil {
		return WRBusinessRef{}, false
	}
	if ovr := propertyBizOverriddenLocked(propID); ovr { // a mod keeps this building's businesses: theirs as they are
		var e WRProperty
		effectiveLocked("property", propID, &e)
		for _, b := range e.Businesses {
			if strings.EqualFold(b.Name, firstNonEmpty(site, e.Name)) || len(e.Businesses) == 1 {
				return b, true
			}
		}
		if b, ok := findCanonicalBusinessLocked(&e, site); ok { // (2.5.0) by another name it's known by
			return *b, true
		}
		return WRBusinessRef{}, false
	}
	b, changed := ensureBizLeadershipLocked(p, site, pp)
	if b == nil {
		return WRBusinessRef{}, false
	}
	if changed {
		saveWorldLocked()
	}
	return *b, true
}

// propertyBizOverriddenLocked: a mod (or the dashboard) overrides this building's businesses list.
func propertyBizOverriddenLocked(propID string) bool {
	for _, o := range overridesForLocked("property", propID) {
		if _, has := o.Fields["businesses"]; has {
			return true
		}
	}
	return false
}

// propertyOwnerOverriddenLocked: a mod (not the player's dashboard) controls who owns this building.
func propertyOwnerOverriddenLocked(propID string) string {
	for _, o := range overridesForLocked("property", propID) {
		if _, has := o.Fields["ownerId"]; has && o.ModID != "dashboard" {
			return o.ModID
		}
	}
	return ""
}

// businessByIDLocked: the live (base) records.
func businessByIDLocked(id string) (*WRProperty, *WRBusinessRef) {
	if id = canonicalBusinessIDLocked(id); id == "" { // (2.5.0) a retired ID: the business it's part of now
		return nil, nil
	}
	for _, pid := range wrSortedPropIDsLocked() {
		p := wr.Props[pid]
		for i := range p.Businesses {
			if p.Businesses[i].ID == id {
				return p, &p.Businesses[i]
			}
		}
	}
	return nil, nil
}

// businessByID: a business as it is now (with its building, overrides applied).
func businessByID(id string) (WRBusinessRef, WRProperty, bool) {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	return businessByIDEffLocked(id)
}

func businessByIDEffLocked(id string) (WRBusinessRef, WRProperty, bool) {
	id = canonicalBusinessIDLocked(id) // (2.5.0)
	p, _ := businessByIDLocked(id)
	if p == nil {
		return WRBusinessRef{}, WRProperty{}, false
	}
	var e WRProperty
	effectiveLocked("property", p.ID, &e)
	for _, b := range e.Businesses {
		if b.ID == id {
			return b, e, true
		}
	}
	return WRBusinessRef{}, WRProperty{}, false
}

// resolveBusinessOwner / resolveBusinessManager: who they are now (the player, an actor or a ViceNet person).
func resolveBusinessOwner(b WRBusinessRef) (ActorView, bool) {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	return actorViewLocked(b.OwnerID)
}

func resolveBusinessManager(b WRBusinessRef) (ActorView, bool) {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	return actorViewLocked(b.ManagerID)
}

// bizIndexLocked: who owns or manages which business (by actor ID and by their character's ID).
func bizIndexLocked() map[string][]bizRoleRef {
	if bizIdx != nil {
		return bizIdx
	}
	idx := map[string][]bizRoleRef{}
	add := func(id string, r bizRoleRef) {
		if id == "" || id == "player" {
			return
		}
		idx[id] = append(idx[id], r)
		if a := wr.Actors[id]; a != nil && a.ResolvedVN != "" {
			idx[a.ResolvedVN] = append(idx[a.ResolvedVN], r)
		}
	}
	for _, pid := range wrSortedPropIDsLocked() {
		var e WRProperty
		if !effectiveLocked("property", pid, &e) {
			continue
		}
		for _, b := range e.Businesses {
			add(b.OwnerID, bizRoleRef{b.ID, pid, "owner"})
			if b.ManagerID != b.OwnerID {
				add(b.ManagerID, bizRoleRef{b.ID, pid, "manager"})
			}
		}
	}
	bizIdx = idx
	return idx
}

// bizRoleOf: the business this person owns or manages (the first, by ID), if any.
func bizRoleOf(n NPC) (WRBusinessRef, WRProperty, string, bool) {
	if n.VNID == "" || n.Deceased || !C().WorldRegistry {
		return WRBusinessRef{}, WRProperty{}, "", false
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	l := bizIndexLocked()[n.VNID]
	for _, r := range l {
		if b, p, ok := businessByIDEffLocked(r.BusinessID); ok {
			return b, p, r.Role, true
		}
	}
	return WRBusinessRef{}, WRProperty{}, "", false
}

// workplaceBusinessOf: the business where this person works (or which they own or manage), with its building.
func workplaceBusinessOf(n NPC, s *Snapshot) (WRBusinessRef, WRProperty, bool) {
	w, ok := npcWorkplaceOwner(n, s)
	if !ok || w.business.ID == "" {
		return WRBusinessRef{}, WRProperty{}, false
	}
	return w.business, w.property, true
}

// setBusinessManager: the business's one current manager is now actorID (the old one kept as history).
func setBusinessManager(bid, actorID, source string) error {
	worldEnsure()
	wrMu.Lock()
	p, b := businessByIDLocked(bid)
	if b == nil {
		wrMu.Unlock()
		return errors.New("no such business")
	}
	if b.ManagerID == actorID {
		wrMu.Unlock()
		return nil
	}
	if actorID != "" && !actorAliveLocked(actorID) {
		wrMu.Unlock()
		return errors.New("that person isn't available")
	}
	prev := b.ManagerID
	if prev != "" {
		b.PrevManagerIDs = appendUniq(b.PrevManagerIDs, prev)
	}
	noteFormerCommercialLocked(p.ID) // (2.5.4) the old manager still knows the landlord's people
	b.ManagerID, b.ManagerSource = actorID, source
	p.Revision++
	saveWorldLocked()
	pv, _ := actorViewLocked(prev)
	nv, _ := actorViewLocked(actorID)
	wrHistLocked("business_manager_changed", "", fmt.Sprintf("%s: %s manages it now (before: %s)", b.Name, firstNonEmpty(nv.Name, "nobody"), firstNonEmpty(pv.Name, "nobody")))
	name := b.Name
	wrMu.Unlock()
	worldEvent("business.manager_changed", map[string]any{"businessId": bid, "propertyId": p.ID, "managerId": actorID, "previousManagerId": prev, "how": source},
		fmt.Sprintf("%s: %s manages it now", name, firstNonEmpty(nv.Name, "nobody")))
	return nil
}

func appendUniq(l []string, s string) []string {
	for _, x := range l {
		if x == s {
			return l
		}
	}
	return append(l, s)
}

type bizSuccession struct {
	bid, pid, name, role, prev, next, how string
}

// businessOnDeathLocked (from worldOnDeath): an owner or manager who died is replaced (never brought back): a
// dead manager by a new one (the owner of a small place takes it over themselves), a dead owner by an heir (the
// business goes on; the player's own businesses are the player's). The successor knows who they took over from.
func businessOnDeathLocked(ids map[string]bool, how string) []bizSuccession {
	var out []bizSuccession
	for _, pid := range wrSortedPropIDsLocked() {
		p := canonicalPropertyLocked(pid)
		for i := range p.Businesses {
			b := &p.Businesses[i]
			if ids[b.OwnerID] && b.OwnerID != "player" {
				prev := b.OwnerID
				a := newLazyActorLocked(fmt.Sprintf("bizheir:%s:%s", b.ID, prev), bizTitle(b.Category)+" Owner", "", "", "upper")
				b.PrevOwnerID, b.OwnerID = prev, a.ID
				if b.Operator == prev {
					b.Operator = a.ID
				}
				p.Revision++
				out = append(out, bizSuccession{b.ID, pid, b.Name, "owner", prev, a.ID, how})
			}
			if ids[b.ManagerID] {
				prev := b.ManagerID
				b.PrevManagerIDs = appendUniq(b.PrevManagerIDs, prev)
				switch {
				case b.OwnerID == "player":
					b.ManagerID, b.ManagerSource = "", "succession" // the player names the next one (Enterprises)
				case !bizLarge(b.Category) && actorAliveLocked(b.OwnerID) && !ids[b.OwnerID] && seeded(chainSeed()+b.ID+prev, "ownertakes")%2 == 0:
					b.ManagerID, b.ManagerSource = b.OwnerID, "succession"
				default:
					a := newLazyActorLocked(fmt.Sprintf("bizmgr:%s:%d", b.ID, len(b.PrevManagerIDs)), bizTitle(b.Category)+" Manager", "", "", "middle")
					b.ManagerID, b.ManagerSource = a.ID, "succession"
				}
				p.Revision++
				out = append(out, bizSuccession{b.ID, pid, b.Name, "manager", prev, b.ManagerID, how})
			}
		}
	}
	return out
}

// bizSuccessionEvents: after the lock: history, events.
func bizSuccessionEvents(l []bizSuccession) {
	for _, c := range l {
		wrMu.Lock()
		pv, _ := actorViewLocked(c.prev)
		nv, _ := actorViewLocked(c.next)
		wrHistLocked("business_"+c.role+"_changed", "", fmt.Sprintf("%s: %s died (%s); %s", c.name, pv.Name, c.how, map[bool]string{true: firstNonEmpty(nv.Name, "nobody") + " took over", false: "nobody yet"}[c.next != ""]))
		saveWorldLocked()
		wrMu.Unlock()
		ev := "business.manager_changed"
		data := map[string]any{"businessId": c.bid, "propertyId": c.pid, "managerId": c.next, "previousManagerId": c.prev, "how": "succession"}
		if c.role == "owner" {
			ev = "business.owner_changed"
			data = map[string]any{"businessId": c.bid, "propertyId": c.pid, "ownerId": c.next, "previousOwnerId": c.prev, "how": "succession"}
		}
		worldEvent(ev, data, fmt.Sprintf("%s: %s died; %s is the %s now", c.name, pv.Name, firstNonEmpty(nv.Name, "nobody"), c.role))
	}
}

// ---------------------------------------------------------------- what people there know

// bizPersonLocked: a person's name for a prompt ("" when unknown), the player by name.
func bizPersonLocked(id string) (string, bool) {
	if id == "player" {
		return playerName(), true
	}
	v, ok := actorViewLocked(id)
	if !ok {
		return "", false
	}
	return v.Name, !v.Dead
}

// bizStatementLocked: the [YOUR WORKPLACE] facts for someone there (role: worker, manager or owner). Short and
// deterministic: the registry is what's true now (the current manager overrides anyone's memory of the old one).
func bizStatementLocked(b WRBusinessRef, p WRProperty, role string, n NPC) string {
	owner, ownerUp := bizPersonLocked(b.OwnerID)
	mgr, mgrUp := bizPersonLocked(b.ManagerID)
	bowner := ownerWordsLocked(p)
	for _, nm := range []string{owner, mgr, bowner} { // (2.3.8) names they're given as facts: never masked
		toldName(n.Key, nm)
	}
	for _, id := range append([]string{b.PrevOwnerID}, b.PrevManagerIDs...) {
		if nm, _ := bizPersonLocked(id); nm != "" {
			toldName(n.Key, nm)
		}
	}
	where := b.Name
	if !strings.EqualFold(b.Name, p.Name) {
		where += " (in " + p.Name + ")"
	}
	pl := playerName()
	var s strings.Builder
	switch role {
	case "owner":
		fmt.Fprintf(&s, "[YOUR BUSINESS] You own %s.", where)
		if b.ManagerID == b.OwnerID || b.ManagerID == "" {
			s.WriteString(" You manage it yourself.")
		} else if mgr != "" {
			fmt.Fprintf(&s, " %s manages it for you%s.", mgr, map[bool]string{true: "", false: " (dead: not replaced yet)"}[mgrUp])
		}
		if p.OwnerID == b.OwnerID || sameVNLocked(p.OwnerID, n.VNID) {
			s.WriteString(" You own the building too.")
		} else if cl := corporateLandlordLineLocked(b, p, n, "owner"); cl != "" {
			s.WriteString(" " + cl)
		} else {
			if wr.Orgs[p.OwnerID] != nil || p.OwnerID == "player" {
				fmt.Fprintf(&s, " The building belongs to %s: you rent.", bowner)
			} else {
				fmt.Fprintf(&s, " The building belongs to %s, your landlord: you rent from them and know them personally (their full name too).", bowner)
			}
		}
	case "manager":
		fmt.Fprintf(&s, "[YOUR WORKPLACE] You manage %s.", where)
		if b.OwnerID == "player" {
			fmt.Fprintf(&s, " %s owns it: you work for %s.", pl, pl)
		} else if owner != "" {
			fmt.Fprintf(&s, " %s owns it: you know them well and answer to them%s.", owner, map[bool]string{true: "", false: " (they died)"}[ownerUp])
			if b.ManagerCanSell {
				fmt.Fprintf(&s, " %s lets you negotiate a sale of the business yourself.", owner)
			} else {
				fmt.Fprintf(&s, " Selling it is %s's decision: you'd have to ask them.", owner)
			}
		}
		if cl := corporateLandlordLineLocked(b, p, n, "manager"); p.OwnerID != b.OwnerID && cl != "" {
			s.WriteString(" " + cl)
		} else if p.OwnerID != b.OwnerID {
			if wr.Orgs[p.OwnerID] != nil || p.OwnerID == "player" {
				fmt.Fprintf(&s, " The building belongs to %s (the landlord).", bowner)
			} else {
				fmt.Fprintf(&s, " The building belongs to %s, the landlord: you know them personally (their full name too) and deal with them about the place.", bowner)
			}
		}
	default:
		fmt.Fprintf(&s, "[YOUR WORKPLACE] You work at %s.", where)
		if b.OwnerID == "player" {
			// (2.4.4) the place's own staff (a club keeps them, 2.4.5): employed through an outside staffing firm
			fmt.Fprintf(&s, " %s owns it: %s is your boss, and you treat him that way. You're employed through an outside staffing firm that runs the staff here, not on %s's own payroll.", pl, pl, pl)
		} else if owner != "" {
			fmt.Fprintf(&s, " The owner is %s%s.", owner, map[bool]string{true: "", false: " (who died)"}[ownerUp])
		}
		switch {
		case b.ManagerID == "" && b.OwnerID == "player":
			fmt.Fprintf(&s, " %s hasn't named a manager: you answer to %s.", pl, pl)
		case b.ManagerID == b.OwnerID && owner != "":
			s.WriteString(" The owner runs the place: there's no other manager.")
		case mgr != "":
			fmt.Fprintf(&s, " The manager is %s%s.", mgr, map[bool]string{true: "", false: " (who died; nobody's replaced them yet)"}[mgrUp])
		}
		if p.OwnerID != b.OwnerID {
			fmt.Fprintf(&s, " The building belongs to %s (the landlord: not your boss; you don't know them personally).", bowner)
			if o := wr.Orgs[p.OwnerID]; o != nil {
				if l := resolvePropertyLandlordsLocked(p.ID); len(l) > 0 { // (2.5.4) known of, by name, not personally
					var names []string
					for _, x := range l {
						names = append(names, x.Name)
					}
					fmt.Fprintf(&s, " You've heard its owners are %s, but you don't know them.", joinAnd(names))
				}
			}
		}
	}
	if b.AcquiredGameDate != "" || b.AcquisitionID != "" {
		prev, _ := bizPersonLocked(b.PrevOwnerID)
		fmt.Fprintf(&s, " %s bought it", pl)
		if b.AcquiredGameDate != "" {
			s.WriteString(" on " + b.AcquiredGameDate)
		}
		if prev != "" {
			s.WriteString(" from " + prev)
		}
		s.WriteString(".")
	}
	if len(b.PrevManagerIDs) > 0 && role != "owner" {
		if prev, _ := bizPersonLocked(b.PrevManagerIDs[len(b.PrevManagerIDs)-1]); prev != "" && prev != mgr {
			fmt.Fprintf(&s, " %s managed it before (not any more).", prev)
		}
	}
	if role == "worker" || role == "manager" {
		var calls []string
		if role == "worker" && mgrUp && b.ManagerID != b.OwnerID && b.ManagerID != "" {
			calls = append(calls, "the manager now: CallWorkplaceManager")
		}
		if ownerUp && b.OwnerID != "player" {
			calls = append(calls, "the owner: CallWorkplaceOwner")
		}
		if len(calls) > 0 {
			s.WriteString(" If " + pl + " asks you to get " + strings.Join(calls, "; ") + ". Say you'll try: never that they're on their way before it's done.")
		}
	}
	if role != "worker" && b.OwnerID != "player" {
		if a := openSaleLocked(b.ID); a != nil {
			fmt.Fprintf(&s, " [SALE] You offered %s %s for $%s (%s).", pl, b.Name, commas(a.AgreedPrice), map[bool]string{true: "with the building", false: "the business only"}[a.IncludesProperty])
			if a.PlayerAccepted {
				s.WriteString(" They accepted.")
			} else {
				s.WriteString(" They haven't said yes yet.")
			}
			s.WriteString(" The purchase is confirmed by them on the spot (a purchase confirmation in front of them): nobody needs to be called, and no papers or lawyers are needed. They have the money: never say you can't see it, never doubt it, and never call them crazy, unwell or a threat for saying so.")
		} else if role == "owner" || b.ManagerCanSell {
			fmt.Fprintf(&s, " If %s wants to buy it: name a price with OfferBusinessForSale, or turn it down.", pl)
		}
	}
	// (2.4.2) who they are to it, never another role
	switch role {
	case "owner":
		s.WriteString(" You ARE the owner yourself: never say you're the owner's lawyer, employee, assistant or representative, or that you need to ask the owner.")
	case "manager":
		s.WriteString(" You're the manager, not the owner: never claim to own it.")
	}
	// (2.4.2) a buyer is taken seriously: helpful, not stand-offish
	if b.OwnerID != "player" {
		if role == "worker" {
			fmt.Fprintf(&s, " If %s wants to buy the place: take it seriously and be helpful (a buyer could be your next boss): say who owns and who runs it, and offer to get them. Never brush them off, laugh it off, or ask them to prove they can pay.", pl)
		} else {
			fmt.Fprintf(&s, " A buyer is good news: if %s wants to buy, be accommodating and businesslike: no stalling, no lectures, no asking for proof of funds, papers or lawyers. Name your price, or say plainly why not.", pl)
		}
	}
	return s.String()
}

func sameVNLocked(actorID, vn string) bool {
	if actorID == "" || vn == "" {
		return false
	}
	if actorID == vn {
		return true
	}
	a := wr.Actors[actorID]
	return a != nil && a.ResolvedVN == vn
}

// ---------------------------------------------------------------- the leadership's contacts

// bizContactsOf: the business people this person knows through work: a worker knows the owner and the manager,
// the manager knows the owner, the owner knows the manager (for vipContactsOf: people in power they know).
// (2.5.4) An owner or manager (of every business they own or manage, not only the first) knows every owner of
// their building's owner (a company's co-owners, or the person who owns it), the player's businesses included.
// A shareholder or landlord knows the owners and managers of the businesses in their buildings and their
// co-owners; investors know the officials and investors the network made them acquainted with. All of it,
// with no limit. A worker gets none of the landlord's people.
func bizContactsOf(n NPC) []vipContact {
	w, hasWork := npcWorkplaceOwner(n, currentWorld())
	wrMu.Lock()
	defer wrMu.Unlock()
	var out []vipContact
	at := map[string]int{}
	merge := func(c vipContact) {
		if c.ActorID == "" || c.ActorID == "player" || sameVNLocked(c.ActorID, n.VNID) || n.VNID != "" && sameCommercialActorLocked(c.ActorID, n.VNID) {
			return
		}
		v, ok := actorViewLocked(c.ActorID)
		if !ok || v.Dead {
			return
		}
		c.Name = v.Name
		k := commercialCanonLocked(c.ActorID)
		if i, ok := at[k]; ok {
			x := &out[i]
			for _, r := range c.RelationshipReasons {
				x.RelationshipReasons = appendUniq(x.RelationshipReasons, r)
			}
			for _, r := range c.Roles {
				x.Roles = appendUniq(x.Roles, r)
			}
			for _, r := range c.OrganizationIDs {
				x.OrganizationIDs = appendUniq(x.OrganizationIDs, r)
			}
			for _, r := range c.PropertyIDs {
				x.PropertyIDs = appendUniq(x.PropertyIDs, r)
			}
			for _, r := range c.BusinessIDs {
				x.BusinessIDs = appendUniq(x.BusinessIDs, r)
			}
			if !strings.Contains(x.What, c.What) {
				x.What += "; " + c.What
			}
			return
		}
		if len(c.RelationshipReasons) == 0 {
			c.RelationshipReasons = []string{c.What}
		}
		at[k] = len(out)
		out = append(out, c)
	}
	add := func(id, what, kind, bid string) {
		merge(vipContact{ActorID: id, What: what, Kind: kind, BusinessIDs: oneIfAny(bid), Roles: []string{kind}})
	}
	if hasWork && w.business.ID != "" {
		b := w.business
		if w.role != "owner" {
			add(b.OwnerID, "owner of "+b.Name, "owner", b.ID)
		}
		if w.role != "manager" {
			add(b.ManagerID, "manager of "+b.Name, "manager", b.ID)
		}
	}
	// every business they own or manage on record, and the landlord's people of each
	for _, r := range allBusinessRolesOfLocked(n) {
		b := r.Business
		if r.Role != "owner" {
			add(b.OwnerID, "owner of "+b.Name, "owner", b.ID)
		}
		if r.Role != "manager" {
			add(b.ManagerID, "manager of "+b.Name, "manager", b.ID)
		}
		for _, ll := range businessLandlordContactsLocked(b.ID) {
			merge(vipContact{ActorID: ll.ActorID, What: describeCommercialPartyLocked(ll, b), Kind: "landlord",
				OrganizationIDs: oneIfAny(ll.OrganizationID), PropertyIDs: oneIfAny(ll.PropertyID), BusinessIDs: []string{b.ID},
				Roles: []string{edgeKindFor("business_" + r.Role)}})
		}
	}
	// the network, from their side (co-owners, tenants, officials, fellow investors)
	if n.VNID != "" {
		for _, c := range commercialPartiesForActorLocked(n.VNID) {
			merge(c)
		}
	}
	return out
}

func oneIfAny(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}

// ActiveBusinessRole (2.5.4): one business someone owns or manages.
type ActiveBusinessRole struct {
	Business WRBusinessRef
	Property WRProperty
	Role     string // owner | manager
}

// allBusinessRolesOfLocked: every business this person (an actor ID or a character's VNID) owns or manages.
func allBusinessRolesOfLocked(n NPC) []ActiveBusinessRole {
	if n.VNID == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []ActiveBusinessRole
	for _, id := range actorIDsForVNLocked(n.VNID) {
		out = append(out, businessRolesOfActorLocked(id, seen)...)
	}
	return out
}

func businessRolesOfActorLocked(actorID string, seen map[string]bool) []ActiveBusinessRole {
	var out []ActiveBusinessRole
	for _, r := range bizIndexLocked()[actorID] {
		k := r.BusinessID + "|" + r.Role
		if seen[k] {
			continue
		}
		seen[k] = true
		if b, p, ok := businessByIDEffLocked(r.BusinessID); ok {
			out = append(out, ActiveBusinessRole{Business: b, Property: p, Role: r.Role})
		}
	}
	return out
}

// allBusinessRolesOf: the same, from outside the lock.
func allBusinessRolesOf(n NPC) []ActiveBusinessRole {
	if !C().WorldRegistry {
		return nil
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	return allBusinessRolesOfLocked(n)
}

// ---------------------------------------------------------------- calling the manager or the owner

// inviteWorkplaceLeader: the manager or the owner comes to the player: the same character every time (made from
// their registry record the first time), through the existing visit (startVisit: out of sight, then walking
// over). Someone already near walks over instead. Repeated asks while one is coming change nothing.
func inviteWorkplaceLeader(s *Snapshot, speaker NPC, role string) (string, error) {
	w, ok := npcWorkplaceOwner(speaker, s)
	if !ok || w.business.ID == "" {
		return "", errors.New("they don't work at a business ViceNet knows")
	}
	b := w.business
	id := b.ManagerID
	if role == "owner" {
		id = b.OwnerID
	}
	if id == "" || id == "player" {
		return "", fmt.Errorf("%s has no %s to call", b.Name, role)
	}
	wrMu.Lock()
	v, _ := actorViewLocked(id)
	wrMu.Unlock()
	if v.ID == "" || v.Dead {
		return "", fmt.Errorf("the %s of %s is unavailable (dead)", role, b.Name)
	}
	if sameActor(id, speaker.VNID) || v.VN != "" && v.VN == speaker.VNID {
		return "", fmt.Errorf("%s is the %s", speaker.Name, role)
	}
	vn, err := wrResolveActor(id, "the "+role+" of "+b.Name+", called by "+speaker.Name)
	if err != nil {
		return "", err
	}
	leader, ok := apiPerson(vn)
	if !ok || leader.Deceased {
		return "", fmt.Errorf("the %s of %s is unavailable", role, b.Name)
	}
	if lid, here := inWorld(s, leader); here {
		p, _ := s.ped(lid)
		if d := s.distToPlayer(p); d <= 12 {
			return leader.Name + " is already here", nil
		} else if d <= 60 && !p.Dead && !p.Veh {
			act("goto", npcSnapshot(lid), "", fmt.Sprintf("%.1f,%.1f,%.1f", s.Player.X, s.Player.Y, s.Player.Z))
			return leader.Name + " is coming over", nil
		}
	}
	if visiting(leader.Key) { // a repeated ask: the same visit, nobody new
		return leader.Name + " is already on the way", nil
	}
	// (2.4.4) they come for the customer, on business: not to see the employee as a friend
	who := "a customer"
	if leader.KnowsName {
		who = playerName()
	}
	asked := ""
	if t, at := lastPlayerLineTo(speaker.ID); t != "" && time.Since(at) < 10*time.Minute {
		asked = fmt.Sprintf(" (they said: %q)", truncate(t, 140))
	}
	reason := fmt.Sprintf("you're the %s of %s, at work: your employee %s called you over because %s there asked for the %s%s. Go straight to them and deal with it, businesslike: you came on business, not to visit a friend (a nod to %s at most)", role, b.Name, speaker.Name, who, role, asked, firstNonEmpty(speaker.First, speaker.Name))
	return startVisit(leader, "player", false, reason)
}

// bizLeaderNear: someone the player might mean (for the dashboard and tests): the business within r of (x, y).
func bizLeaderNear(x, y, r float64) (WRBusinessRef, bool) {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	best, bd := WRBusinessRef{}, r
	for _, pid := range wrSortedPropIDsLocked() {
		var e WRProperty
		if !effectiveLocked("property", pid, &e) || len(e.Businesses) == 0 {
			continue
		}
		if d := math.Hypot(e.X-x, e.Y-y); d < bd {
			best, bd = e.Businesses[0], d
		}
	}
	return best, best.ID != ""
}

// allBusinesses: every business the registry knows, sorted by ID (for the API).
func allBusinesses() []map[string]any {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	var out []map[string]any
	for _, pid := range wrSortedPropIDsLocked() {
		var e WRProperty
		if !effectiveLocked("property", pid, &e) {
			continue
		}
		for _, b := range e.Businesses {
			out = append(out, businessViewLocked(b, e))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["businessId"].(string) < out[j]["businessId"].(string) })
	return out
}

// businessViewLocked: a business for the API and the dashboard (owner, manager, building owner, acquisition).
func businessViewLocked(b WRBusinessRef, p WRProperty) map[string]any {
	name := func(id string) string { n, _ := bizPersonLocked(id); return n }
	var prevM []map[string]any
	for _, id := range b.PrevManagerIDs {
		prevM = append(prevM, map[string]any{"actorId": id, "name": name(id)})
	}
	if prevM == nil {
		prevM = []map[string]any{}
	}
	m := map[string]any{
		"businessId": b.ID, "name": b.Name, "category": b.Category, "propertyId": p.ID, "propertyName": p.Name,
		"district": p.District, "x": p.X, "y": p.Y, "z": p.Z,
		"ownerId": b.OwnerID, "ownerName": name(b.OwnerID), "operatorId": b.Operator,
		"managerId": b.ManagerID, "managerName": name(b.ManagerID), "managerSource": b.ManagerSource, "managerCanSell": b.ManagerCanSell,
		"previousOwnerId": b.PrevOwnerID, "previousOwnerName": name(b.PrevOwnerID), "previousManagers": prevM,
		"buildingOwnerId": p.OwnerID, "buildingOwnerName": ownerWordsLocked(p),
		"playerOwnsBusiness": b.OwnerID == "player", "playerOwnsBuilding": p.OwnerID == "player" && p.OwnerConfirmed,
	}
	if b.AcquisitionID != "" {
		m["acquisition"] = map[string]any{"acquisitionId": b.AcquisitionID, "gameDate": b.AcquiredGameDate, "transactionId": b.AcquiredTxID,
			"price": b.PurchasePrice, "includesProperty": b.IncludesProperty, "ownershipType": map[bool]string{true: "business_and_property", false: "business_only"}[b.IncludesProperty]}
		if a := wr.Acquisitions[b.AcquisitionID]; a != nil {
			m["acquisition"].(map[string]any)["paymentStatus"] = a.PaymentStatus
		}
	}
	return m
}

// playerBusinessView (2.3.6): the player's business by its Enterprises name, for the Enterprises page: the
// registry's record (canonical ID, category, owner, previous owner, manager, purchase, building owner).
func playerBusinessView(name string) (map[string]any, bool) {
	if !C().WorldRegistry || strings.TrimSpace(name) == "" {
		return nil, false
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	for _, pid := range wrSortedPropIDsLocked() {
		var e WRProperty
		if !effectiveLocked("property", pid, &e) {
			continue
		}
		for _, b := range e.Businesses {
			if strings.EqualFold(b.Name, strings.TrimSpace(name)) && (b.Operator == "player" || b.OwnerID == "player") {
				return businessViewLocked(b, e), true
			}
		}
	}
	return nil, false
}

// workplaceLeaderNamed: "owner" or "manager" when name is (the first name of) the owner or the manager of the
// business n works at, owns or manages, and they can be called; "" otherwise.
func workplaceLeaderNamed(n NPC, name string) string {
	name = strings.ToLower(strings.TrimSpace(latinNames(name)))
	if name == "" || !C().WorldRegistry {
		return ""
	}
	b, _, _, ok := bizRoleOf(n)
	if !ok {
		if w, ok2 := npcWorkplaceOwner(n, nil); ok2 && w.business.ID != "" {
			b, ok = w.business, true
		}
	}
	if !ok {
		return ""
	}
	s := currentWorld()
	for _, role := range []string{"owner", "manager"} {
		id := b.OwnerID
		if role == "manager" {
			id = b.ManagerID
		}
		if id == "" || id == "player" {
			continue
		}
		v, ok := actorView(id)
		if !ok || v.Name == "" {
			continue
		}
		full := strings.ToLower(v.Name)
		first := strings.Fields(full)[0]
		if name == full || name == first || strings.HasPrefix(full, name+" ") {
			if workplaceLeaderCallable(n, s, role) {
				return role
			}
		}
	}
	return ""
}

// corporateLandlordLineLocked (2.5.4): [YOUR CORPORATE LANDLORD] for the owner or manager of a business in a
// building a company owns: the company, and every one of its owners, whom they know personally. "" when the
// building isn't a company's (the old line is kept for a person who owns it).
func corporateLandlordLineLocked(b WRBusinessRef, p WRProperty, n NPC, role string) string {
	o := wr.Orgs[p.OwnerID]
	if o == nil {
		return ""
	}
	l := resolvePropertyLandlordsLocked(p.ID)
	if len(l) == 0 {
		return ""
	}
	var names []string
	for _, x := range l {
		if n.VNID != "" && sameCommercialActorLocked(x.ActorID, n.VNID) {
			names = append(names, "you")
			continue
		}
		names = append(names, x.Name)
		toldName(n.Key, x.Name)
	}
	how := "through the business and the premises"
	if role == "manager" {
		how = "through your work: you deal with them about the premises"
	}
	return fmt.Sprintf("[YOUR CORPORATE LANDLORD] %s operates in a building owned by %s. You personally know its owners: %s (%s). These are established business acquaintances: you can offer to introduce %s to them. Name only these as its owners: never anyone else.",
		b.Name, o.Name, joinAnd(names), how, playerName())
}
