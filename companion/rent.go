package main

// (2.4.4, 2.4.5) Buildings the player owns as a part of the game: the rent their tenants pay, what each is worth,
// what changed hands, and the portfolio the dashboard shows. Everything here is worked out from the World Registry
// (the one record of who owns what and who's in it): no separate tenant list, no AI.
//
// Rent: each business in a player-owned building that isn't the player's pays rent, and so does each person living
// in a residential building of the player's that the player doesn't live in. Once a game day, from Enterprises'
// daily run (businessDay). It goes into the player's bank with the same payment ViceNet uses for takings (PAYIN),
// one payment and one notice for all the buildings. A day is paid once: the day is kept on the building, and a
// payment that was under way when the game or ViceNet stopped is never paid twice.

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

const defaultRent = 250 // kept for the API: the smallest commercial rent

// tenantRef: one tenant of a building: a business (not the player's) or a person living there.
type tenantRef struct {
	Kind    string // business | resident
	Name    string
	BizID   string
	ActorID string
}

// tenantsLocked: who pays the player rent in the building (none when the player doesn't own it).
func tenantsLocked(p WRProperty) []tenantRef {
	var out []tenantRef
	for _, b := range p.Businesses {
		if b.OwnerID != "player" && b.Operator != "player" && strings.TrimSpace(b.Name) != "" {
			out = append(out, tenantRef{Kind: "business", Name: b.Name, BizID: b.ID})
		}
	}
	if !isResidenceDesignation(p.Designation) { // the player's own home: nobody pays rent to live with them
		for _, a := range p.OccupantIDs {
			if a == "" || a == "player" {
				continue
			}
			name := a
			if v, ok := actorViewLocked(a); ok {
				if v.Dead {
					continue
				}
				name = v.Name
			}
			out = append(out, tenantRef{Kind: "resident", Name: name, ActorID: a})
		}
	}
	return out
}

// districtFactor: where it is (a modest effect).
func districtFactor(d string) float64 {
	l := strings.ToLower(d)
	switch {
	case strings.Contains(l, "star island"), strings.Contains(l, "vice beach"), strings.Contains(l, "ocean"), strings.Contains(l, "keys"), strings.Contains(l, "tequesta"):
		return 1.25
	case strings.Contains(l, "county"), strings.Contains(l, "grassrivers"), strings.Contains(l, "port gellhorn"), strings.Contains(l, "ambrosia"):
		return 0.8
	}
	return 1
}

// baseValue: what the building is worth on its own: what was paid for it, or an estimate from its kind and where it
// is. propertyValue (2.4.4) is its name in the older code.
func baseValue(p WRProperty) int {
	if p.AcquiredPrice > 0 {
		return p.AcquiredPrice
	}
	t := strings.ToLower(p.Type + " " + p.Designation + " " + p.Name)
	v := 350000
	switch {
	case strings.Contains(t, "bank"), strings.Contains(t, "hotel"), strings.Contains(t, "casino"):
		v = 2500000
	case strings.Contains(t, "mansion"), strings.Contains(t, "golf"):
		v = 1600000
	case strings.Contains(t, "headquarters"), strings.Contains(t, "office"), strings.Contains(t, "nightlife"), strings.Contains(t, "club"):
		v = 900000
	case strings.Contains(t, "residen"), strings.Contains(t, "apartment"), strings.Contains(t, "house"), strings.Contains(t, "home"):
		v = 450000
	case strings.Contains(t, "warehouse"), strings.Contains(t, "industrial"), strings.Contains(t, "garage"):
		v = 420000
	case strings.Contains(t, "vacant_land"):
		v = 120000
	}
	return int(float64(v)*districtFactor(p.District)) / 1000 * 1000
}

func propertyValue(p WRProperty) int { return baseValue(p) }

// rentPerTenant: what one tenant pays a game day: the building's own figure, or worked out from what it's worth
// (a shop or office pays more than a flat).
func rentPerTenant(p WRProperty, t tenantRef) int {
	if p.RentDaily > 0 {
		return p.RentDaily
	}
	v := float64(baseValue(p))
	if t.Kind == "resident" {
		return int(math.Max(60, math.Min(900, v*0.0002)))
	}
	return int(math.Max(150, math.Min(3000, v*0.0005)))
}

func dayNum(d string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", d)
	return t, err == nil
}

// estimateValue: what it's worth now: its base, a little more with tenants (and what their rent says it's worth),
// a little less standing empty, and a modest drift with the game days since it was bought.
func estimateValue(p WRProperty, day string, tenants []tenantRef) int {
	v := float64(baseValue(p))
	if len(tenants) > 0 {
		v *= 1.06
		rent := 0
		for _, t := range tenants {
			rent += rentPerTenant(p, t)
		}
		if byRent := float64(rent) * 365 / 0.09; byRent > v {
			v = (v + byRent) / 2
		}
	} else if !isResidenceDesignation(p.Designation) && p.Designation != "" {
		v *= 0.92
	}
	if a, ok := dayNum(p.AcquiredDay); ok {
		if d, ok2 := dayNum(day); ok2 && d.After(a) {
			days := d.Sub(a).Hours() / 24
			if len(tenants) > 0 || isResidenceDesignation(p.Designation) {
				v *= 1 + math.Min(0.12, days*0.0003)
			} else {
				v *= 1 - math.Min(0.08, days*0.0002)
			}
		}
	}
	return int(v) / 1000 * 1000
}

var rentMu sync.Mutex // one rent run at a time

// rentDay: once a game day (Enterprises' daily run): each building the player owns that has tenants owes its rent
// for the day; it's all paid in at once. Values are brought up to date the same day.
func rentDay(day string) {
	if !C().WorldRegistry || day == "" {
		return
	}
	rentMu.Lock()
	defer rentMu.Unlock()
	worldEnsure()
	wrMu.Lock()
	changed := false
	for _, pid := range wrSortedPropIDsLocked() {
		var e WRProperty
		if !effectiveLocked("property", pid, &e) {
			continue
		}
		base := canonicalPropertyLocked(pid)
		if base == nil {
			continue
		}
		ts := tenantsLocked(e)
		if e.OwnerID == "player" && base.ValuedDay != day {
			base.EstValue, base.ValuedDay = estimateValue(e, day, ts), day
			changed = true
		}
		if e.OwnerID != "player" || base.RentPaidDay == day {
			continue
		}
		if base.RentInFlight > 0 { // a payment under way when ViceNet or the game stopped: never paid twice
			base.RentInFlight = 0
		}
		if len(ts) == 0 {
			continue // vacant: no rent
		}
		amt := 0
		for _, t := range ts {
			amt += rentPerTenant(e, t)
		}
		base.RentPaidDay = day
		base.RentPending += amt
		base.RentLog = append(base.RentLog, WRRentDay{Day: day, Amount: amt, Tenants: len(ts)})
		if len(base.RentLog) > 30 {
			base.RentLog = base.RentLog[len(base.RentLog)-30:]
		}
		changed = true
	}
	if changed {
		saveWorldLocked()
	}
	wrMu.Unlock()
	payRent(day)
}

// payRent: everything owed, in one payment and one notice. Not taken by the game: kept for the next try.
func payRent(day string) {
	worldEnsure()
	wrMu.Lock()
	total, buildings, tenants := 0, 0, 0
	var ids []string
	for _, pid := range wrSortedPropIDsLocked() {
		b := canonicalPropertyLocked(pid)
		var e WRProperty
		if b == nil || b.RentPending <= 0 || !effectiveLocked("property", pid, &e) {
			continue
		}
		// (sold since: what was owed while it was the player's is still theirs)
		total += b.RentPending
		b.RentInFlight, b.RentPending = b.RentPending, 0
		ids = append(ids, pid)
		buildings++
		if n := len(b.RentLog); n > 0 {
			tenants += b.RentLog[n-1].Tenants
		}
	}
	if total > 0 {
		saveWorldLocked()
	}
	wrMu.Unlock()
	if total <= 0 {
		return
	}
	r := giveToPlayer(total)
	paid := r == payDone || r == payLedger
	wrMu.Lock()
	for _, pid := range ids {
		b := canonicalPropertyLocked(pid)
		if b == nil {
			continue
		}
		if paid {
			b.RentEarned += b.RentInFlight
		} else {
			b.RentPending += b.RentInFlight
		}
		b.RentInFlight = 0
	}
	saveWorldLocked()
	wrMu.Unlock()
	if !paid {
		docWrite("staff", fmt.Sprintf("%s: rent $%d not paid in (the game didn't take it): tried again next game day", day, total))
		return
	}
	worldEvent("property.rent_paid", map[string]any{"amount": total, "buildings": buildings, "tenants": tenants, "gameDate": day, "propertyIds": ids},
		fmt.Sprintf("rent: $%s from %d tenant(s) in %d building(s)", commas(total), tenants, buildings))
	docWrite("staff", fmt.Sprintf("%s rent: $%d from %d tenant(s) in %d building(s)", day, total, tenants, buildings))
	if C().GameNotices {
		noticeInfo("money", "Rent", fmt.Sprintf("$%s rent from %d tenant%s in %d building%s.", commas(total), tenants, plural(tenants), buildings, plural(buildings)))
	}
}

// noteOwnershipTxn (2.4.5): a building or business changed hands (bought, sold, set): kept on the building.
func noteOwnershipTxnLocked(p *WRProperty, kind, what string, price int, from, to string) {
	if p == nil {
		return
	}
	day := ""
	if s := currentWorld(); s != nil {
		day = gameDayKey(s)
	}
	p.Transactions = append(p.Transactions, WRPropTxn{Kind: kind, What: what, Price: price, From: from, To: to, Day: day, At: wrNow()})
	if len(p.Transactions) > 20 {
		p.Transactions = p.Transactions[len(p.Transactions)-20:]
	}
	if to == "player" && what != "business" {
		p.AcquiredDay = day
		if price > 0 {
			p.AcquiredPrice = price
		}
		p.RentPaidDay = day // the new owner's rent starts the next game day
	}
}

// ---------------------------------------------------------------- portfolio

// PortfolioItem: one building or business the player owns, for the dashboard.
type PortfolioItem struct {
	PropertyID   string   `json:"propertyId"`
	Name         string   `json:"name"`
	District     string   `json:"district,omitempty"`
	Designation  string   `json:"designation,omitempty"`
	Kind         string   `json:"kind"` // residential | commercial | investment
	OwnsBuilding bool     `json:"ownsBuilding"`
	OwnerOcc     bool     `json:"ownerOccupied"` // the player lives or runs a business there
	Businesses   []string `json:"businesses,omitempty"`
	Tenants      []string `json:"tenants,omitempty"`
	Occupants    []string `json:"occupants,omitempty"`
	Manager      string   `json:"manager,omitempty"`
	Owner        string   `json:"owner"`
	Paid         int      `json:"paid,omitempty"`
	AcquiredAt   string   `json:"acquiredAt,omitempty"`
	Value        int      `json:"value"`
	ValueGuess   bool     `json:"valueEstimated"`
	Unrealized   int      `json:"unrealized"`
	RentDaily    int      `json:"rentDaily"`
	RentEarned   int      `json:"rentEarned"`
	RentPending  int      `json:"rentPending,omitempty"`
	Employees    []string `json:"employees,omitempty"`
	Wages        int      `json:"wagesDaily"`
	Vacant       bool     `json:"vacant"`
}

type PortfolioTotals struct {
	Properties  int `json:"properties"`
	Value       int `json:"value"`
	Cost        int `json:"cost"`
	Unrealized  int `json:"unrealized"`
	RentDaily   int `json:"rentDaily"`
	RentEarned  int `json:"rentEarned"`
	Wages       int `json:"wagesDaily"`
	Commercial  int `json:"commercial"`
	Residential int `json:"residential"`
}

func propertyKind(p WRProperty) string {
	switch {
	case propertyResidential(p):
		return "residential"
	case p.Designation == "Investment Property":
		return "investment"
	}
	return "commercial"
}

func portfolio() []PortfolioItem {
	items, _ := portfolioAll()
	return items
}

func portfolioAll() ([]PortfolioItem, PortfolioTotals) {
	out := []PortfolioItem{}
	var tot PortfolioTotals
	if !C().WorldRegistry {
		return out, tot
	}
	// the staff at each place (by name), and what they're paid a day
	emps := map[string][]Employee{}
	for _, e := range activeEmployees() {
		emps[strings.ToLower(workplaceName(e.WorkName))] = append(emps[strings.ToLower(workplaceName(e.WorkName))], e)
	}
	day := ""
	if s := currentWorld(); s != nil {
		day = gameDayKey(s)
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
			Paid: e.AcquiredPrice, AcquiredAt: firstNonEmpty(e.AcquiredAt, e.AcquiredDay), RentEarned: e.RentEarned, RentPending: e.RentPending, Kind: propertyKind(e)}
		it.Owner = ownerWordsLocked(e)
		for _, b := range e.Businesses {
			if b.OwnerID == "player" || b.Operator == "player" {
				it.Businesses = append(it.Businesses, b.Name)
				if !it.OwnsBuilding {
					it.Paid += b.PurchasePrice
				}
			}
		}
		if !it.OwnsBuilding && len(it.Businesses) == 0 {
			continue
		}
		it.OwnerOcc = len(it.Businesses) > 0 || isResidenceDesignation(e.Designation)
		for _, a := range e.OccupantIDs {
			if v, ok := actorViewLocked(a); ok {
				it.Occupants = append(it.Occupants, v.Name)
			}
		}
		if it.OwnsBuilding {
			ts := tenantsLocked(e)
			for _, t := range ts {
				it.Tenants = append(it.Tenants, t.Name)
				it.RentDaily += rentPerTenant(e, t)
			}
			it.Value = e.EstValue
			if it.Value == 0 || e.ValuedDay != day {
				it.Value = estimateValue(e, day, ts)
			}
			it.ValueGuess = e.AcquiredPrice <= 0
			it.Vacant = len(ts) == 0 && !it.OwnerOcc && len(e.OccupantIDs) == 0
			if it.Paid > 0 {
				it.Unrealized = it.Value - it.Paid
			}
		}
		if e.ManagerID != "" && e.ManagerID != "player" {
			it.Manager = ownerNameLocked(e.ManagerID)
		}
		seen := map[string]bool{}
		for _, n := range append([]string{e.Name, e.Place}, it.Businesses...) {
			k := strings.ToLower(workplaceName(n))
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			for _, em := range emps[k] {
				it.Employees = append(it.Employees, em.Name+" ("+em.Role+")")
				if em.Terms != "partner" {
					it.Wages += em.Pay
				}
			}
		}
		out = append(out, it)
		tot.Properties++
		tot.Value += it.Value
		tot.Cost += it.Paid
		tot.Unrealized += it.Unrealized
		tot.RentDaily += it.RentDaily
		tot.RentEarned += it.RentEarned
		tot.Wages += it.Wages
		if it.OwnsBuilding {
			if it.Kind == "residential" {
				tot.Residential++
			} else {
				tot.Commercial++
			}
		}
	}
	return out, tot
}

// ---------------------------------------------------------------- what people know of it

type holdStats struct {
	Buildings, Commercial, Residential, Businesses int
	Value                                          int
	at                                             time.Time
}

var (
	holdMu    sync.Mutex
	holdCache holdStats
)

// playerHoldingStats: how much the player owns (from the registry; worked out at most every 30 s).
func playerHoldingStats() holdStats {
	holdMu.Lock()
	if time.Since(holdCache.at) < 30*time.Second {
		h := holdCache
		holdMu.Unlock()
		return h
	}
	holdMu.Unlock()
	var h holdStats
	items, tot := portfolioAll()
	for _, it := range items {
		if it.OwnsBuilding {
			h.Buildings++
		}
		h.Businesses += len(it.Businesses)
	}
	h.Commercial, h.Residential, h.Value, h.at = tot.Commercial, tot.Residential, tot.Value, time.Now()
	holdMu.Lock()
	holdCache = h
	holdMu.Unlock()
	return h
}

func holdingsWords(h holdStats) string {
	if h.Buildings == 0 {
		return fmt.Sprintf("%s owns %d business%s (not the buildings they're in).", playerName(), h.Businesses, map[bool]string{true: "", false: "es"}[h.Businesses == 1])
	}
	s := fmt.Sprintf("%s owns %d propert%s", playerName(), h.Buildings, map[bool]string{true: "y", false: "ies"}[h.Buildings == 1])
	if h.Commercial > 0 && h.Buildings > 1 {
		s += fmt.Sprintf(", including %d commercial building%s", h.Commercial, plural(h.Commercial))
	}
	return s + "."
}

// holdingsNote: the player's property, for the people it matters to, in one short line: their landlord (a
// tenant, or someone working at a tenant business), a property investor, or a wealthy or political person who
// knows the player. Owning the building and owning a business in it are told apart. How they feel about it is
// theirs (their relationship, their personality): nobody is told to be impressed.
func holdingsNote(n NPC) []string {
	if !C().WorldRegistry || n.Key == "" {
		return nil
	}
	h := playerHoldingStats()
	if h.Buildings == 0 && h.Businesses == 0 {
		return nil
	}
	// a tenant of the player's: by the registry (occupant, a tenant business's owner or manager) or by working at
	// a tenant business
	landlordOf := ""
	worldEnsure()
	wrMu.Lock()
	ids := map[string]bool{}
	if n.VNID != "" {
		for _, x := range actorIDsForVNLocked(n.VNID) {
			ids[x] = true
		}
	}
	work := ""
	if e, ok := employeeByKey(n.Key); ok && e.Status == "active" {
		work = strings.ToLower(workplaceName(e.WorkName))
	}
	occ := strings.ToLower(propertyJob(n.Occupation))
	for _, pid := range wrSortedPropIDsLocked() {
		var e WRProperty
		if !effectiveLocked("property", pid, &e) || e.OwnerID != "player" {
			continue
		}
		for _, a := range e.OccupantIDs {
			if ids[a] {
				landlordOf = "you live in " + e.Name + ", which " + playerName() + " owns: " + playerName() + " is your landlord"
			}
		}
		for _, b := range e.Businesses {
			if b.OwnerID == "player" || b.Operator == "player" {
				continue
			}
			if ids[b.OwnerID] || ids[b.ManagerID] || ids[b.Operator] || (work != "" && strings.EqualFold(workplaceName(b.Name), work)) {
				landlordOf = fmt.Sprintf("%s rents its space in %s from %s: %s owns the building (not the business), and is the landlord", b.Name, e.Name, playerName(), playerName())
			}
		}
	}
	wrMu.Unlock()
	if landlordOf != "" {
		return []string{"[PROPERTY] " + holdingsWords(h) + " " + capFirst(landlordOf) + "."}
	}
	investor := strings.Contains(occ, "invest") || strings.Contains(occ, "real estate") || strings.Contains(occ, "developer") || strings.Contains(occ, "landlord") || strings.Contains(occ, "property")
	r := getRelation(n.Key, "player")
	knows := r.Familiarity >= 1 || toldOwnName(n.Key)
	if !knows || h.Buildings < 2 && !investor {
		return nil
	}
	wealthy := n.Bio != nil && n.Bio.Address != nil && n.Bio.Address.Wealth == "high"
	pro := strings.Contains(occ, "politic") || strings.Contains(occ, "mayor") || strings.Contains(occ, "council") || strings.Contains(occ, "executive") ||
		strings.Contains(occ, "ceo") || strings.Contains(occ, "business") || strings.Contains(occ, "banker") || strings.Contains(occ, "lawyer") || strings.Contains(occ, "entrepreneur")
	switch {
	case investor:
		return []string{"[PROPERTY] " + holdingsWords(h) + " You invest in property yourself: you see " + playerName() + " as a fellow investor (how much you like that is up to you)."}
	case wealthy || pro:
		return []string{"[PROPERTY] " + holdingsWords(h) + " To someone like you that says real money behind " + playerName() + ". What you make of it is yours."}
	}
	return nil
}
