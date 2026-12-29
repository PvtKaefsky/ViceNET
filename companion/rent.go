package main

// (2.4.4) Buildings the player owns: the rent their tenant businesses pay each game day, what each is worth, and the
// portfolio the dashboard shows. GTA VI 1.0.2.1's cash can't be changed from a script, so rent is kept on the books
// (the building's record and the history), like the takings of the businesses.

import (
	"fmt"
	"strings"
)

const defaultRent = 250 // a tenant business's rent a game day when none is set

// tenantsLocked: the businesses in the building that aren't the player's (they pay him rent).
func tenantsLocked(p WRProperty) []WRBusinessRef {
	var out []WRBusinessRef
	for _, b := range p.Businesses {
		if b.OwnerID != "player" && b.Operator != "player" && strings.TrimSpace(b.Name) != "" {
			out = append(out, b)
		}
	}
	return out
}

// rentDay: once a game day, each building the player owns collects its tenants' rent.
func rentDay(day string) {
	if !C().WorldRegistry || day == "" {
		return
	}
	type paid struct {
		name    string
		amt     int
		tenants int
		id      string
	}
	var got []paid
	worldEnsure()
	wrMu.Lock()
	for _, pid := range wrSortedPropIDsLocked() {
		var e WRProperty
		if !effectiveLocked("property", pid, &e) || e.OwnerID != "player" {
			continue
		}
		base := wr.Props[pid]
		if base == nil || base.RentPaidDay == day {
			continue
		}
		ts := tenantsLocked(e)
		if len(ts) == 0 {
			continue
		}
		per := e.RentDaily
		if per <= 0 {
			per = defaultRent
		}
		amt := per * len(ts)
		base.RentPaidDay = day
		base.RentEarned += amt
		got = append(got, paid{e.Name, amt, len(ts), pid})
	}
	if len(got) > 0 {
		saveWorldLocked()
	}
	wrMu.Unlock()
	for _, g := range got {
		worldEvent("property.rent_paid", map[string]any{"propertyId": g.id, "amount": g.amt, "tenants": g.tenants, "gameDate": day},
			fmt.Sprintf("%s: %d tenant(s) paid $%s rent", g.name, g.tenants, commas(g.amt)))
		docWrite("staff", fmt.Sprintf("%s %s: rent $%d from %d tenant(s)", day, g.name, g.amt, g.tenants))
	}
}

// propertyValue: what the building's worth now: what was paid for it, or an estimate from its kind.
func propertyValue(p WRProperty) int {
	if p.AcquiredPrice > 0 {
		return p.AcquiredPrice
	}
	t := strings.ToLower(p.Type + " " + p.Designation)
	switch {
	case strings.Contains(t, "bank"), strings.Contains(t, "hotel"), strings.Contains(t, "casino"):
		return 2500000
	case strings.Contains(t, "residen"), strings.Contains(t, "mansion"):
		return 1200000
	case strings.Contains(t, "office"), strings.Contains(t, "headquarters"), strings.Contains(t, "golf"), strings.Contains(t, "club"):
		return 900000
	case strings.Contains(t, "warehouse"), strings.Contains(t, "industrial"):
		return 450000
	}
	return 350000
}

// PortfolioItem: one building or business the player owns, for the dashboard.
type PortfolioItem struct {
	PropertyID   string   `json:"propertyId"`
	Name         string   `json:"name"`
	District     string   `json:"district,omitempty"`
	Designation  string   `json:"designation,omitempty"`
	OwnsBuilding bool     `json:"ownsBuilding"`
	Businesses   []string `json:"businesses,omitempty"` // the player's businesses in it
	Tenants      []string `json:"tenants,omitempty"`
	Manager      string   `json:"manager,omitempty"`
	Paid         int      `json:"paid,omitempty"`
	AcquiredAt   string   `json:"acquiredAt,omitempty"`
	Value        int      `json:"value"`
	ValueGuess   bool     `json:"valueEstimated"`
	RentDaily    int      `json:"rentDaily"`
	RentEarned   int      `json:"rentEarned"`
}

func portfolio() []PortfolioItem {
	out := []PortfolioItem{}
	if !C().WorldRegistry {
		return out
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	for _, pid := range wrSortedPropIDsLocked() {
		var e WRProperty
		if !effectiveLocked("property", pid, &e) {
			continue
		}
		it := PortfolioItem{PropertyID: pid, Name: e.Name, District: e.District, Designation: e.Designation, OwnsBuilding: e.OwnerID == "player",
			Paid: e.AcquiredPrice, AcquiredAt: e.AcquiredAt, RentEarned: e.RentEarned}
		for _, b := range e.Businesses {
			if b.OwnerID == "player" || b.Operator == "player" {
				it.Businesses = append(it.Businesses, b.Name)
				if it.Paid == 0 && !it.OwnsBuilding {
					it.Paid += b.PurchasePrice
				}
			}
		}
		if !it.OwnsBuilding && len(it.Businesses) == 0 {
			continue
		}
		if it.OwnsBuilding {
			for _, t := range tenantsLocked(e) {
				it.Tenants = append(it.Tenants, t.Name)
			}
			it.Value, it.ValueGuess = propertyValue(e), e.AcquiredPrice <= 0
			if len(it.Tenants) > 0 {
				it.RentDaily = firstPositive(e.RentDaily, defaultRent) * len(it.Tenants)
			}
		}
		if e.ManagerID != "" && e.ManagerID != "player" {
			it.Manager = ownerNameLocked(e.ManagerID)
		}
		out = append(out, it)
	}
	return out
}

func firstPositive(v ...int) int {
	for _, x := range v {
		if x > 0 {
			return x
		}
	}
	return 0
}
