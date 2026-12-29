package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// These removals share the staff lock with hiring, payroll and ledger writes.
func closeSeverBusiness(place string) (int, error) {
	loadStaff()
	key := strings.ToLower(strings.TrimSpace(place))
	matches := func(name string) bool { return strings.EqualFold(strings.TrimSpace(name), key) }
	worldEnsure()
	wrMu.Lock()
	registered := false
	for _, p := range wr.Props {
		if p.AliasOf != "" { // (2.5.0) an old record of a place that's one property now
			continue
		}
		for _, b := range p.Businesses {
			registered = registered || (b.Operator == "player" && matches(b.Name))
		}
	}
	wrMu.Unlock()

	staffMu.Lock()
	found := registered || staff.Ledgers[key] != nil
	var fired []Employee
	for id, e := range staff.Employees {
		if !matches(e.WorkName) {
			continue
		}
		found = true
		if e.Status == "active" {
			fired = append(fired, *e)
		}
		delete(staff.Employees, id)
	}
	if !found {
		staffMu.Unlock()
		return 0, errors.New("no such business")
	}
	if staff.Closed == nil {
		staff.Closed = map[string]time.Time{}
	}
	staff.Closed[key] = time.Now()
	delete(staff.Ledgers, key)
	delete(staff.PlaceInfo, key)
	delete(staff.PlaceInfoAt, key)
	delete(staff.Station, key)
	delete(staff.Inner, key)
	delete(staff.NoInner, key)
	staff.WorkLog = slices.DeleteFunc(staff.WorkLog, func(e WorkEntry) bool { return matches(e.Place) })
	staff.BizConseq = slices.DeleteFunc(staff.BizConseq, func(e BizConsequence) bool { return matches(e.Place) })
	saveStaffLocked()
	staffMu.Unlock()

	bizMu.Lock()
	var dropped []*bizPlan
	for _, p := range bizPlans {
		if p.Done || !matches(p.Place) {
			continue
		}
		p.Done = true
		dropped = append(dropped, p)
		if p.Ev != nil && p.Ev.removed != nil {
			p.Ev.removed.Store(true)
		}
	}
	bizMu.Unlock()
	for _, p := range dropped {
		go bizPlanDropPreps(p, "the business closed")
	}
	// A debug/manual visit can be live without ever appearing on the calendar.
	seen := map[*bizEvent]bool{}
	bizLive.Range(func(_, value any) bool {
		ev, ok := value.(*bizEvent)
		if !ok || seen[ev] || !matches(ev.Place) {
			return true
		}
		seen[ev] = true
		if ev.removed != nil {
			ev.removed.Store(true)
		}
		if ev.QuestID != "" {
			_, _ = cancelQuest(ev.QuestID, "the business closed")
		}
		return true
	})

	wrMu.Lock()
	changed := false
	var handedBack []string
	for _, p := range wr.Props {
		if p.AliasOf != "" { // (2.5.0) an old record of a place that's one property now
			continue
		}
		// (2.4.1) a business that was someone else's before (bought, or taken on the dashboard) goes back to them,
		// and so does the building when it came with it; one that was only ever the player's is removed
		for i := range p.Businesses {
			b := &p.Businesses[i]
			if b.Operator != "player" || !matches(b.Name) || b.PrevOwnerID == "" || b.PrevOwnerID == "player" || !actorAliveLocked(b.PrevOwnerID) {
				continue
			}
			prev := b.PrevOwnerID
			if b.IncludesProperty && p.OwnerID == "player" {
				back := p.PrevOwnerID
				if a := wr.Acquisitions[b.AcquisitionID]; a != nil && a.BuildingOwnerID != "" {
					back = a.BuildingOwnerID
				}
				if back != "" && back != "player" {
					p.PrevOwnerID, p.PrevOwnerType = "player", "player"
					p.OwnerID, p.OwnerType, p.OwnershipSource = back, ownerTypeFor(back), "returned"
				}
			}
			b.PrevOwnerID, b.OwnerID, b.Operator = "player", prev, ""
			b.ManagerID = prev
			for j := len(b.PrevManagerIDs) - 1; j >= 0; j-- { // their manager before, when still around
				if m := b.PrevManagerIDs[j]; m != "player" && actorAliveLocked(m) {
					b.ManagerID = m
					break
				}
			}
			b.ManagerSource = "returned"
			b.AcquisitionID, b.AcquiredTxID, b.AcquiredGameDate, b.PurchasePrice, b.IncludesProperty = "", "", "", 0, false
			p.Revision++
			changed = true
			handedBack = append(handedBack, b.Name+" → "+ownerNameLocked(prev))
		}
		for _, b := range p.Businesses {
			if b.Operator == "player" && matches(b.Name) {
				if p.BusinessID == b.ID {
					p.BusinessID = ""
				}
				if p.OwnerID == "player" && b.ManagerID != "" && p.ManagerID == b.ManagerID {
					p.ManagerID = ""
				}
			}
		}
		old := len(p.Businesses)
		p.Businesses = slices.DeleteFunc(p.Businesses, func(b WRBusinessRef) bool { return b.Operator == "player" && matches(b.Name) })
		if len(p.Businesses) != old {
			if p.BusinessID == "" && len(p.Businesses) > 0 {
				p.BusinessID = p.Businesses[0].ID
			}
			p.Revision++
			changed = true
		}
	}
	if changed {
		saveWorldLocked()
	}
	wrMu.Unlock()
	for _, h := range handedBack {
		docWrite("world", "back to its previous owner: "+h)
		worldEvent("business.owner_changed", map[string]any{"how": "returned", "business": h}, h)
	}

	for _, e := range fired {
		finishSeverRemoval(e, "the business at "+e.WorkName+" closed down")
	}
	if len(fired) > 0 {
		go syncPlayerCrew()
	}
	return len(fired), nil
}

func severClosedLocked(place string) bool {
	return !staff.Closed[strings.ToLower(strings.TrimSpace(place))].IsZero()
}

func finishSeverRemoval(e Employee, reason string) {
	addMemory(e.Key, "You were fired from your job as "+e.Role+" at "+e.WorkName+" because "+reason+".")
	if n := npcSnapshot(e.Key); n.ID != "" {
		sendCmd("STAFF", n.ID, "0", "0", "0,0,0", "0")
	}
	_, _ = metaSet(e.Key, "employment.status", "fired", true)
	_, _ = metaSet(e.Key, "employment.employer", "", true)
	_, _ = metaSet(e.Key, "employment.pay", float64(0), true)
	_, _ = metaSet(e.Key, "employment.terms", "", true)
	afterJob(e)
	emitEvent("employee_fired", map[string]any{"role": e.Role, "reason": reason}, npcSnapshot(e.Key).ID, "player", EmitOpts{Text: e.Name + " was fired because " + reason, Importance: 3})
}

// Changing a display name moves the keyed definition and every referencing job together.
func editSeverRole(role, name, description string) ([]string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 || len(description) > 2000 {
		return nil, errors.New("enter a role name up to 100 characters and a description up to 2,000 characters")
	}
	rk, nk := strings.ToLower(strings.TrimSpace(role)), strings.ToLower(name)
	staffMu.Lock()
	defer staffMu.Unlock()
	r := staff.Roles[rk]
	if r == nil {
		return nil, errors.New("no such role")
	}
	if nk != rk && staff.Roles[nk] != nil {
		return nil, errors.New("a role with that name already exists")
	}
	oldName, oldDesc := r.Name, r.Desc
	r.Name, r.Desc = name, strings.TrimSpace(description)
	delete(staff.Roles, rk)
	if rk != nk {
		if staff.RemovedRoles == nil {
			staff.RemovedRoles = map[string]bool{}
		}
		staff.RemovedRoles[rk] = true
	}
	delete(staff.RemovedRoles, nk)
	staff.Roles[nk] = r
	var keys []string
	for _, e := range staff.Employees {
		if !strings.EqualFold(e.Role, oldName) || e.Status != "active" {
			continue
		}
		e.Role = name
		if e.Desc == "" || e.Desc == oldDesc {
			e.Desc = r.Desc
		}
		keys = append(keys, e.Key)
	}
	saveStaffLocked()
	return keys, nil
}

func deleteSeverRole(role string) (int, error) {
	rk := strings.ToLower(strings.TrimSpace(role))
	staffMu.Lock()
	r := staff.Roles[rk]
	if r == nil {
		staffMu.Unlock()
		return 0, errors.New("no such role")
	}
	delete(staff.Roles, rk)
	if staff.RemovedRoles == nil {
		staff.RemovedRoles = map[string]bool{}
	}
	staff.RemovedRoles[rk] = true
	var fired []Employee
	for key, e := range staff.Employees {
		if !strings.EqualFold(e.Role, r.Name) {
			continue
		}
		if e.Status == "active" {
			fired = append(fired, *e)
		}
		delete(staff.Employees, key)
	}
	saveStaffLocked()
	staffMu.Unlock()
	for _, e := range fired {
		finishSeverRemoval(e, fmt.Sprintf("the %s role was removed", r.Name))
	}
	if len(fired) > 0 {
		go syncPlayerCrew()
	}
	return len(fired), nil
}

type severBusinessLocation struct {
	name   string
	coords [3]float64
}

func registeredSeverBusinesses() []severBusinessLocation {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	var out []severBusinessLocation
	for _, id := range wrSortedPropIDsLocked() {
		p := canonicalPropertyLocked(id)
		for _, b := range p.Businesses {
			if b.Operator == "player" {
				out = append(out, severBusinessLocation{b.Name, [3]float64{p.X, p.Y, p.Z}})
			}
		}
	}
	return out
}

func severWorkCoords(name string, registered []severBusinessLocation) *[3]float64 {
	for _, e := range workplaces() {
		if strings.EqualFold(e.Name, name) {
			return &[3]float64{e.X, e.Y, e.Z}
		}
	}
	for _, b := range registered {
		if strings.EqualFold(b.name, name) && (b.coords[0] != 0 || b.coords[1] != 0) {
			return &b.coords
		}
	}
	if pl, ok := resolvePlace(name, ""); ok && strings.EqualFold(pl.Name, name) {
		return &[3]float64{pl.X, pl.Y, pl.Z}
	}
	return nil
}
