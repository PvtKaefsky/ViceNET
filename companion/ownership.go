package main

// (2.4.1) Owning places from the dashboard, and selling them in the game.
//
// Enterprises → Ownership: find any building (a business, a shop, an office, a house or an apartment block) by its
// name, its street or its district, or pick from the 10 nearest to you, and set who owns the building and who owns
// the business in it: you, or anyone (someone ViceNet knows, or a World Registry person). A business you take is
// added to your Enterprises at once. The owner before is kept: "Give back" (and Delete business under Locations)
// hands it back to them, never wiping the record, unless the business was only ever yours.
//
// In the game: offer someone your business or your building, agree on a price, and they buy it (BuyFromPlayer):
// they pay you, and from then on they're its owner.
//
// The game's place list has street names and districts, not house numbers: "address" search means those.

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type ownBiz struct {
	ID          string `json:"businessId"`
	Name        string `json:"name"`
	Category    string `json:"category,omitempty"`
	OwnerID     string `json:"ownerId"`
	OwnerName   string `json:"ownerName"`
	PrevOwnerID string `json:"previousOwnerId,omitempty"`
	PrevOwner   string `json:"previousOwnerName,omitempty"`
	Manager     string `json:"managerName,omitempty"`
	Yours       bool   `json:"yours"`
}

type ownRow struct {
	PropertyID  string   `json:"propertyId,omitempty"` // "" for a game place not in the registry yet
	Name        string   `json:"name"`
	Address     string   `json:"address,omitempty"`
	District    string   `json:"district,omitempty"`
	Kind        string   `json:"kind"` // the property type, or the place's category
	Residential bool     `json:"residential"`
	X           float64  `json:"x"`
	Y           float64  `json:"y"`
	Z           float64  `json:"z"`
	Distance    float64  `json:"distance"`
	OwnerID     string   `json:"ownerId,omitempty"`
	OwnerName   string   `json:"ownerName,omitempty"`
	PrevOwnerID string   `json:"previousOwnerId,omitempty"`
	PrevOwner   string   `json:"previousOwnerName,omitempty"`
	Yours       bool     `json:"yours"`
	Businesses  []ownBiz `json:"businesses"`
}

var residentialRe = regexp.MustCompile(`(?i)\b(home|homes|house|apartment|apartments|condo|condos|residence|residential|villa|mansion|tower|lofts?|trailer|estate)\b`)

func isResidential(kind, name string) bool {
	k := strings.ToLower(kind)
	return strings.Contains(k, "residen") || strings.Contains(k, "home") || strings.Contains(k, "apartment") || residentialRe.MatchString(name) && !strings.Contains(k, "commercial")
}

func ownerNameLocked(id string) string {
	if id == "" {
		return ""
	}
	if id == "player" {
		return playerName()
	}
	if o := wr.Orgs[id]; o != nil {
		return o.Name
	}
	if v, ok := actorViewLocked(id); ok {
		return v.Name
	}
	return id
}

// ownRowLocked: what the dashboard shows of a property.
func ownRowLocked(p WRProperty, px, py float64, address string) ownRow {
	r := ownRow{PropertyID: p.ID, Name: p.Name, District: p.District, Kind: p.Type, X: p.X, Y: p.Y, Z: p.Z, Address: address,
		OwnerID: p.OwnerID, OwnerName: ownerNameLocked(p.OwnerID), PrevOwnerID: p.PrevOwnerID, PrevOwner: ownerNameLocked(p.PrevOwnerID), Yours: p.OwnerID == "player"}
	r.Residential = isResidential(p.Type, p.Name)
	if px != 0 || py != 0 {
		r.Distance = math.Round(math.Hypot(p.X-px, p.Y-py))
	}
	for _, b := range p.Businesses {
		mgr := ""
		if b.ManagerID != "" && b.ManagerID != b.OwnerID {
			mgr = ownerNameLocked(b.ManagerID)
		}
		r.Businesses = append(r.Businesses, ownBiz{ID: b.ID, Name: b.Name, Category: b.Category, OwnerID: b.OwnerID, OwnerName: ownerNameLocked(b.OwnerID),
			PrevOwnerID: b.PrevOwnerID, PrevOwner: ownerNameLocked(b.PrevOwnerID), Manager: mgr, Yours: b.OwnerID == "player" || b.Operator == "player"})
	}
	if r.Businesses == nil {
		r.Businesses = []ownBiz{}
	}
	return r
}

// ownershipSearch: the registry's buildings and the game's places, by words (name, street, district, kind, owner),
// or the nearest to (px, py). n: at most this many (10 nearest when q is empty).
func ownershipSearch(q string, px, py float64, n int) []ownRow {
	worldEnsure()
	words := strings.Fields(strings.ToLower(strings.TrimSpace(q)))
	match := func(hay string) bool {
		h := strings.ToLower(hay)
		for _, w := range words {
			if !strings.Contains(h, w) {
				return false
			}
		}
		return true
	}
	var out []ownRow
	seen := map[string]bool{}
	addrOf := func(name string, x, y float64) (string, string) { // the game place it was made from: its street and category
		for _, pl := range places {
			if strings.EqualFold(pl.Name, name) && math.Hypot(pl.X-x, pl.Y-y) < 60 {
				return pl.Area, pl.Category
			}
		}
		return "", ""
	}
	wrMu.Lock()
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if !effectiveLocked("property", id, &p) || (p.X == 0 && p.Y == 0) {
			continue
		}
		addr, cat := addrOf(firstNonEmpty(p.Place, p.Name), p.X, p.Y)
		r := ownRowLocked(p, px, py, addr)
		if cat != "" && !r.Residential {
			r.Residential = isResidential(cat, p.Name)
		}
		hay := strings.Join([]string{p.Name, p.Place, addr, p.District, p.Type, cat, r.OwnerName}, " ")
		for _, b := range r.Businesses {
			hay += " " + b.Name + " " + b.OwnerName
		}
		if len(words) > 0 && !match(hay) {
			continue
		}
		seen[strings.ToLower(firstNonEmpty(p.Place, p.Name))+fmt.Sprintf("|%.0f|%.0f", math.Round(p.X/40), math.Round(p.Y/40))] = true
		out = append(out, r)
	}
	wrMu.Unlock()
	for _, pl := range places { // the game's places nobody has registered yet
		if strings.Contains(pl.Flags, "demolished") {
			continue
		}
		k := strings.ToLower(pl.Name) + fmt.Sprintf("|%.0f|%.0f", math.Round(pl.X/40), math.Round(pl.Y/40))
		if seen[k] {
			continue
		}
		if len(words) > 0 && !match(strings.Join([]string{pl.Name, pl.Area, pl.District, pl.Region, pl.Category}, " ")) {
			continue
		}
		r := ownRow{Name: pl.Name, Address: pl.Area, District: pl.District, Kind: pl.Category, X: pl.X, Y: pl.Y, Z: pl.Z, Businesses: []ownBiz{}}
		r.Residential = isResidential(pl.Category, pl.Name)
		if px != 0 || py != 0 {
			r.Distance = math.Round(math.Hypot(pl.X-px, pl.Y-py))
		}
		out = append(out, r)
	}
	if len(words) == 0 || px != 0 || py != 0 {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Distance < out[j].Distance })
	}
	if n <= 0 {
		n = 10
	}
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// ownerIDFor: "player", a World Registry person (wa_...), or someone ViceNet knows (their vn- id or key; made
// persistent if they aren't yet).
func ownerIDFor(who string) (string, error) {
	who = strings.TrimSpace(who)
	switch {
	case who == "" || strings.EqualFold(who, "player") || strings.EqualFold(who, "me"):
		return "player", nil
	case strings.HasPrefix(who, "wa_"):
		wrMu.Lock()
		defer wrMu.Unlock()
		if !actorAliveLocked(who) {
			return "", errors.New("that person isn't in the World Registry (or is dead)")
		}
		return who, nil
	}
	vn := strings.TrimPrefix(who, "vn:")
	if n, ok := personaByID(vn); ok {
		if n.Deceased {
			return "", errors.New(n.Name + " is dead")
		}
		return n.VNID, nil
	}
	n, ok := personaOrNPC(who)
	if !ok {
		return "", errors.New("nobody by that id")
	}
	if n.Deceased {
		return "", errors.New(n.Name + " is dead")
	}
	if n.VNID == "" {
		if _, err := persistNPC(firstNonEmpty(n.ID, n.Key), "owns a place (set on the dashboard)"); err != nil {
			return "", err
		}
		n = npcSnapshot(n.Key)
	}
	if n.VNID == "" {
		return "", errors.New("couldn't make " + n.Name + " a full character")
	}
	return n.VNID, nil
}

func ownerTypeFor(id string) string {
	if id == "player" {
		return "player"
	}
	if wr.Orgs[id] != nil {
		return wr.Orgs[id].Type
	}
	return "individual"
}

// dropOwnerOverridesLocked: the dashboard's own owner override on a building, so the new owner shows.
func dropOwnerOverridesLocked(propID string) {
	for _, o := range overridesForLocked("property", propID) {
		if !strings.EqualFold(o.ModID, "dashboard") {
			continue
		}
		for _, k := range []string{"ownerId", "ownerType", "ownerConfirmed"} {
			delete(o.Fields, k)
		}
	}
}

// ensureOwnProperty: the registry's building at a game place (made now when it isn't registered yet).
func ensureOwnProperty(propID, name string, x, y float64) (string, error) {
	if propID != "" {
		p, ok := propertyByID(propID)
		if !ok {
			return "", errors.New("no such property")
		}
		return p.ID, nil // (2.5.0) the property it is now (an old record's ID gives the one it's part of)
	}
	if strings.TrimSpace(name) == "" || x == 0 && y == 0 {
		return "", errors.New("a place (its name and where it is) is needed")
	}
	p, ok := propertyAt(x, y, name, 40)
	if !ok {
		return "", errors.New("couldn't register " + name)
	}
	return p.ID, nil
}

// setBuildingOwner: the building is now owner's ("previous": back to whoever had it before).
func setBuildingOwner(propID, owner, how string) (string, error) {
	worldEnsure()
	wrMu.Lock()
	p := canonicalPropertyLocked(propID)
	if p == nil {
		wrMu.Unlock()
		return "", errors.New("no such property")
	}
	var eff WRProperty
	effectiveLocked("property", propID, &eff)
	cur := eff.OwnerID
	if owner == "previous" {
		if p.PrevOwnerID == "" || p.PrevOwnerID == cur {
			wrMu.Unlock()
			return "", errors.New("nobody owned it before")
		}
		owner = p.PrevOwnerID
	}
	if owner == cur {
		wrMu.Unlock()
		return ownerNameLocked(owner), nil
	}
	noteFormerCommercialLocked(p.ID) // (2.5.4) who knew whom through it: still acquaintances after the sale
	p.PrevOwnerID, p.PrevOwnerType = cur, eff.OwnerType
	p.OwnerID, p.OwnerType, p.OwnerConfirmed, p.OwnershipSource = owner, ownerTypeFor(owner), true, how
	if !strings.HasPrefix(how, "sale:") && !strings.HasPrefix(how, "purchase:") { // (2.4.5) sales note their own, with the price
		noteOwnershipTxnLocked(p, "owner_set", "building", 0, cur, owner)
	}
	if owner == "player" && p.Access == "" {
		p.Access = "private_residence"
	}
	dropOwnerOverridesLocked(propID)
	p.Revision++
	name, who, was := p.Name, ownerNameLocked(owner), ownerNameLocked(cur)
	saveWorldLocked()
	wrMu.Unlock()
	worldEvent("property.owner_changed", map[string]any{"propertyId": propID, "previousOwnerId": cur, "ownerId": owner, "how": how}, fmt.Sprintf("%s now owns %s (was %s)", who, name, firstNonEmpty(was, "nobody")))
	if owner == "player" {
		go clearTrespassNear(eff.X, eff.Y, 60)
	}
	return who, nil
}

// setBusinessOwner: the business (bizID; "" = the building's main one, made now) is now owner's ("previous": back
// to its owner before). Taken by the player: in Enterprises at once.
func setBusinessOwner(propID, bizID, owner, how string) (string, string, error) {
	if bizID == "" {
		p, ok := propertyByID(propID)
		if !ok {
			return "", "", errors.New("no such property")
		}
		if isResidential(p.Type, p.Name) && len(p.Businesses) == 0 {
			return "", "", errors.New(p.Name + " is a home: there's no business in it (set the building's owner)")
		}
		b, ok := ensureBusinessLeadership(propID, p.Name)
		if !ok {
			return "", "", errors.New("couldn't make the business record for " + p.Name)
		}
		bizID = b.ID
	}
	worldEnsure()
	wrMu.Lock()
	p, b := businessByIDLocked(bizID)
	if b == nil {
		wrMu.Unlock()
		return "", "", errors.New("no such business")
	}
	cur := b.OwnerID
	if b.Operator == "player" {
		cur = "player"
	}
	if owner == "previous" {
		if b.PrevOwnerID == "" || b.PrevOwnerID == cur || !actorAliveLocked(b.PrevOwnerID) && b.PrevOwnerID != "player" {
			wrMu.Unlock()
			return "", "", errors.New("nobody (alive) owned it before")
		}
		owner = b.PrevOwnerID
	}
	if owner == cur {
		n := ownerNameLocked(owner)
		wrMu.Unlock()
		return n, b.Name, nil
	}
	noteFormerCommercialLocked(p.ID) // (2.5.4)
	b.PrevOwnerID = cur
	if b.ManagerID != "" && b.ManagerID == cur { // the owner who ran it themselves goes with it
		b.PrevManagerIDs = appendUniq(b.PrevManagerIDs, cur)
		b.ManagerID = ""
	}
	b.OwnerID = owner
	b.ManagerCanSell = false
	if owner == "player" {
		b.Operator = "player"
	} else {
		b.Operator = ""
		b.AcquisitionID, b.AcquiredTxID, b.AcquiredGameDate, b.PurchasePrice, b.IncludesProperty = "", "", "", 0, false
		if b.ManagerID == "" {
			b.ManagerID = owner // a new owner runs it themselves until they name a manager
		}
	}
	b.ManagerSource = how
	p.Revision++
	biz, prop, who := *b, *p, ownerNameLocked(owner)
	saveWorldLocked()
	wrMu.Unlock()
	worldEvent("business.owner_changed", map[string]any{"businessId": biz.ID, "propertyId": prop.ID, "ownerId": owner, "previousOwnerId": cur, "how": how}, fmt.Sprintf("%s now owns %s", who, biz.Name))
	if owner == "player" {
		addEnterprise(biz, how)
		go clearTrespassNear(prop.X, prop.Y, 60)
	}
	return who, biz.Name, nil
}

// addEnterprise: the business shows under Enterprises (its books open; reopened if it was closed).
func addEnterprise(b WRBusinessRef, how string) {
	loadStaff()
	staffMu.Lock()
	k := strings.ToLower(strings.TrimSpace(b.Name))
	delete(staff.Closed, k)
	if staff.Ledgers == nil {
		staff.Ledgers = map[string]*Ledger{}
	}
	l := ledgerLocked(b.Name)
	day := ""
	if s := currentWorld(); s != nil {
		day = gameDayKey(s)
	}
	note := "added on the dashboard"
	if strings.HasPrefix(how, "sale") || strings.HasPrefix(how, "purchase") {
		note = "bought"
	}
	l.add(day, "acquired", 0, note)
	saveStaffLocked()
	staffMu.Unlock()
}

// ---------------------------------------------------------------- selling to someone in the game

// playerHoldings: the businesses and buildings the player owns (name -> what).
type holding struct {
	propID, bizID, name string
	building            bool
}

func playerHoldings() []holding {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	var out []holding
	for _, id := range wrSortedPropIDsLocked() {
		p, ok := effectivePropLocked(id)
		if !ok {
			continue
		}
		if p.OwnerID == "player" {
			out = append(out, holding{propID: id, name: p.Name, building: true})
		}
		for _, b := range p.Businesses {
			if b.OwnerID == "player" || b.Operator == "player" {
				out = append(out, holding{propID: id, bizID: b.ID, name: b.Name})
			}
		}
	}
	return out
}

func playerOwnsSomething() bool { return C().WorldRegistry && len(playerHoldings()) > 0 }

// sellToNPC: the player sells the place named (a business, or the building with includeBuilding) to n for price.
func sellToNPC(n NPC, place string, price int, includeBuilding bool) (string, error) {
	what := ""
	if includeBuilding {
		what = "both"
	}
	return sellToNPCWhat(n, place, price, what)
}

// sellToNPCWhat (2.4.5): what is sold is said, not guessed from the name (a business and its building often share
// one): "building" (the building alone: a business in it stays whoever's it is), "business" (the business alone:
// the building stays the player's), "both" (the business and its building), "" (as before: the business when one
// matches, else the building).
func sellToNPCWhat(n NPC, place string, price int, what string) (string, error) {
	if price <= 0 {
		return "", errors.New("no price agreed")
	}
	hs := playerHoldings()
	switch what {
	case "building":
		var keep []holding
		for _, h := range hs {
			if h.building {
				keep = append(keep, h)
			}
		}
		hs = keep
	case "business", "both":
		var keep []holding
		for _, h := range hs {
			if !h.building {
				keep = append(keep, h)
			}
		}
		hs = keep
	}
	includeBuilding := what == "both"
	if len(hs) == 0 {
		return "", errors.New(playerName() + " owns nothing to sell")
	}
	pick := -1
	pl := strings.ToLower(workplaceName(soldPlace(place, hs)))
	for i, h := range hs {
		hn := strings.ToLower(workplaceName(h.name))
		if pl != "" && (strings.Contains(hn, pl) || strings.Contains(pl, hn)) {
			if pick < 0 || hs[pick].building && !h.building {
				pick = i
			}
		}
	}
	if pick < 0 && len(hs) == 1 {
		pick = 0
	}
	if pick < 0 {
		return "", fmt.Errorf("which place? %s owns %d", playerName(), len(hs))
	}
	h := hs[pick]
	buyer, err := ownerIDFor(firstNonEmpty(n.VNID, n.Key))
	if err != nil {
		return "", err
	}
	switch giveToPlayer(price) {
	case payFailed:
		return "", errors.New("the money didn't reach " + playerName() + " (the game didn't take it)")
	case payShort:
		return "", errors.New("the money didn't reach " + playerName())
	}
	how := "sale:" + n.VNID
	sold := h.name
	if h.bizID != "" {
		if _, _, err := setBusinessOwner(h.propID, h.bizID, buyer, how); err != nil {
			return "", err
		}
		closeSeverBooks(h.name)
	}
	if h.building || includeBuilding {
		if p, ok := propertyByID(h.propID); ok && p.OwnerID == "player" {
			if _, err := setBuildingOwner(h.propID, buyer, how); err == nil && h.bizID != "" {
				sold += " and the building"
			}
		}
	}
	addMemory(n.Key, fmt.Sprintf("You bought %s from %s for $%s: it's yours now.", sold, playerName(), commas(price)))
	wrMu.Lock() // (2.4.5) the sale on the building's record (what was sold, to whom, for how much)
	if b := canonicalPropertyLocked(h.propID); b != nil {
		kind := "business"
		if h.bizID == "" {
			kind = "building"
		} else if strings.HasSuffix(sold, " and the building") {
			kind = "business+building"
		}
		noteOwnershipTxnLocked(b, "sold", kind, price, "player", buyer)
		saveWorldLocked()
	}
	wrMu.Unlock()
	return sold, nil
}

// closeSeverBooks: a place the player sold is out of Enterprises (its staff are let go; nothing else changes).
func closeSeverBooks(place string) {
	key := strings.ToLower(strings.TrimSpace(place))
	loadStaff()
	staffMu.Lock()
	var fired []Employee
	for id, e := range staff.Employees {
		if strings.EqualFold(strings.TrimSpace(e.WorkName), key) {
			if e.Status == "active" {
				fired = append(fired, *e)
			}
			delete(staff.Employees, id)
		}
	}
	if staff.Closed == nil {
		staff.Closed = map[string]time.Time{}
	}
	staff.Closed[key] = time.Now()
	delete(staff.Ledgers, key)
	saveStaffLocked()
	staffMu.Unlock()
	for _, e := range fired {
		finishSeverRemoval(e, "the business at "+e.WorkName+" was sold")
	}
}

var buyPriceRe = regexp.MustCompile(`[0-9][0-9,.]*`)

func init() {
	actionDefs = append(actionDefs, &ActionDef{Name: "BuyFromPlayer", Category: "Work", DefaultOn: true,
		Params:      `{"place": "the business or building the player is selling you, by name", "price": "the price you agreed, in dollars, e.g. 250000", "what": "exactly what you're buying: \"building\" (the building alone), \"business\" (the business alone, not the building) or \"both\" (the business and its building)", "includesBuilding": "true if the building goes with the business (older; \"what\" decides)"}`,
		Description: "The player offered to sell you a business or a building they own and you agreed on a price: buy it. You pay them and it's yours from then on.",
		Effect:      "the agreed price goes to the player; the place's owner becomes you", When: "the player owns a business or building and you agreed to buy it",
		eligible: func(p Ped, n NPC, s *Snapshot) bool {
			return !p.Combat && !n.Police && playerOwnsSomething()
		},
		run: func(s *Snapshot, n NPC, prm map[string]string) string {
			price := parsePrice(prm["price"])
			if price <= 0 {
				if m := buyPriceRe.FindString(prm["price"]); m != "" {
					price, _ = strconv.Atoi(strings.NewReplacer(",", "", ".", "").Replace(m))
				}
			}
			mode := soldWhat(strings.ToLower(strings.TrimSpace(prm["what"])))
			if mode != "building" && mode != "business" && mode != "both" {
				mode = ""
				if parseBoolWord(prm["includesBuilding"]) {
					mode = "both"
				}
			}
			what, err := sellToNPCWhat(n, prm["place"], price, mode)
			if err != nil {
				prm["_failed"] = err.Error()
				uiToast("Sale: " + err.Error())
				return ""
			}
			uiToast(fmt.Sprintf("Sold: %s to %s for $%s. It's theirs now.", what, n.Name, commas(price)))
			return ""
		}})
}

// ---------------------------------------------------------------- the dashboard

func webOwnership(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/ownership/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		n, _ := strconv.Atoi(r.URL.Query().Get("n"))
		px, py := 0.0, 0.0
		if s := currentWorld(); s != nil {
			px, py = s.Player.X, s.Player.Y
		}
		if q == "" && n <= 0 {
			n = 10
		}
		if n <= 0 {
			n = 40
		}
		writeJSON(w, ownershipSearch(q, px, py, n))
	})
	mux.HandleFunc("GET /api/v1/ownership/portfolio", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, portfolio()) }) // (2.4.4)
	mux.HandleFunc("GET /api/v1/ownership/portfolio/summary", func(w http.ResponseWriter, r *http.Request) {                      // (2.4.5)
		items, tot := portfolioAll()
		writeJSON(w, map[string]any{"items": items, "totals": tot})
	})
	mux.HandleFunc("GET /api/v1/ownership/mine", func(w http.ResponseWriter, r *http.Request) {
		px, py := 0.0, 0.0
		if s := currentWorld(); s != nil {
			px, py = s.Player.X, s.Player.Y
		}
		worldEnsure()
		wrMu.Lock()
		var out []ownRow
		for _, id := range wrSortedPropIDsLocked() {
			var p WRProperty
			if !effectiveLocked("property", id, &p) {
				continue
			}
			row := ownRowLocked(p, px, py, "")
			yours := row.Yours
			for _, b := range row.Businesses {
				yours = yours || b.Yours
			}
			if yours {
				out = append(out, row)
			}
		}
		wrMu.Unlock()
		if out == nil {
			out = []ownRow{}
		}
		writeJSON(w, out)
	})
	mux.HandleFunc("POST /api/v1/ownership/set", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			PropertyID string  `json:"propertyId"`
			Name       string  `json:"name"` // a game place not registered yet
			X          float64 `json:"x"`
			Y          float64 `json:"y"`
			What       string  `json:"what"` // building | business
			BusinessID string  `json:"businessId"`
			Owner      string  `json:"owner"` // player | previous | wa_... | vn-... | an NPC key
		}
		if readJSON(r, &in) != nil {
			fail(w, 400, "bad request")
			return
		}
		if !C().WorldRegistry {
			fail(w, 400, "the World Registry is off (Settings → World Registry)")
			return
		}
		pid, err := ensureOwnProperty(in.PropertyID, in.Name, in.X, in.Y)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		owner := strings.TrimSpace(in.Owner)
		if owner != "previous" {
			if owner, err = ownerIDFor(owner); err != nil {
				fail(w, 400, err.Error())
				return
			}
		}
		var msg string
		if in.What == "business" {
			who, name, e := setBusinessOwner(pid, in.BusinessID, owner, "dashboard")
			err, msg = e, fmt.Sprintf("%s now owns %s", who, name)
			if e == nil && who != playerName() {
				closeSeverBooksIfNotYours(name)
			}
		} else {
			who, e := setBuildingOwner(pid, owner, "dashboard")
			p, _ := propertyByID(pid)
			err, msg = e, fmt.Sprintf("%s now owns the building %s", who, p.Name)
		}
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "message": msg, "propertyId": pid})
	})
}

// closeSeverBooksIfNotYours: a business handed to someone else on the dashboard leaves Enterprises.
func closeSeverBooksIfNotYours(name string) {
	worldEnsure()
	wrMu.Lock()
	still := false
	for _, p := range wr.Props {
		if p.AliasOf != "" { // (2.5.0) an old record of a place that's one property now
			continue
		}
		for _, b := range p.Businesses {
			still = still || b.Operator == "player" && strings.EqualFold(b.Name, name)
		}
	}
	wrMu.Unlock()
	if !still {
		closeSeverBooks(name)
	}
}
