package main

// (2.5.0) Permanent property and business identities.
//
// One building is one property and one business is one business, whatever it's called. Before this, a building
// listed under two names (the place list's "Mezzasega Espresso", the game's "Mezzasega Espresso - Tequesta"; an
// older "Bar of Champanhe Hotel Bello" and the game's "Hotel Bello Champagne Bar") became two properties, each with
// its own owner, its own business and its own boss, and people at the same bar named different owners.
//
// The pieces:
//   - Every property keeps its ID for good. A record found to be the same place as another is kept in the save
//     (for its history) and points at the one kept (AliasOf); every lookup by its ID lands on the one kept. A
//     retired business ID points at the business it's now part of (BusinessAliases).
//   - Places are matched by evidence, in order: the property's own ID, the place list's ID, the game's source
//     record, a name already registered for it, an equivalent name ("Bar of Champanhe Hotel Bello" = "Hotel Bello
//     Champagne Bar": the same words in any order, a few known translations, the district after a dash) at much
//     the same spot (30 m, a compatible height and kind of place), and, only with no name, the nearest property.
//     Close but not certain (an equivalent name 30-80 m off): nothing is made or merged; the dashboard shows it
//     for the player to decide. Never string similarity, never AI.
//   - Records already registered twice are merged once, before anything else runs, and again if new ones turn
//     up: the one kept is the one with the strongest claim (a purchase, the player's ownership or business,
//     dashboard or mod settings, employees, quests, tenants, the place list, age, ID); its owner is the one with
//     authority, never the other's by count. Where they disagree on something that matters (two purchases, two
//     authoritative owners, rent paid on both, a mod's settings on both that clash), nothing is merged: the
//     player decides on the dashboard. Nothing is ever paid or charged again.
//   - The migration is journaled (backups first; a crash halfway resumes where it was) and idempotent.

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const propertyIdentityVersion = 1

// identity-system fields: never set through an override
var propertyIdentityField = map[string]bool{"aliasOf": true, "aliases": true, "sourceKeys": true, "discoverySource": true}

// ---------------------------------------------------------------- resolvers

// canonicalPropertyIDLocked: the property an ID is now ("" for none, or a broken chain).
func canonicalPropertyIDLocked(id string) string {
	id = strings.TrimSpace(id)
	seen := map[string]bool{}
	for id != "" {
		if seen[id] {
			logf("World Registry: property %s points at itself through other records (a broken alias): not used", id)
			return ""
		}
		seen[id] = true
		p := wr.Props[id]
		if p == nil {
			return ""
		}
		if p.AliasOf == "" {
			return id
		}
		id = p.AliasOf
	}
	return ""
}

func canonicalPropertyID(id string) string {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	return canonicalPropertyIDLocked(id)
}

// canonicalBusinessIDLocked: the business an ID is now (itself when not retired; "" for a broken chain).
func canonicalBusinessIDLocked(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	seen := map[string]bool{}
	for {
		if seen[id] {
			logf("World Registry: business %s points at itself through other IDs (a broken alias): not used", id)
			return ""
		}
		seen[id] = true
		next := wr.BusinessAliases[id]
		if next == "" {
			return id
		}
		id = next
	}
}

func canonicalBusinessID(id string) string {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	return canonicalBusinessIDLocked(id)
}

func canonicalPropertyLocked(id string) *WRProperty {
	if id = canonicalPropertyIDLocked(id); id == "" {
		return nil
	}
	return wr.Props[id]
}

func isAliasPropLocked(p *WRProperty) bool {
	return p != nil && p.AliasOf != "" && canonicalPropertyIDLocked(p.ID) != p.ID
}

// ---------------------------------------------------------------- names

var accentFold = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "å", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o", "ú", "u",
	"ù", "u", "û", "u", "ü", "u", "ç", "c", "ñ", "n", "ý", "y", "ÿ", "y")

func normalizeAccents(s string) string { return accentFold.Replace(s) }

func normalizePlaceName(s string) string {
	s = normalizeAccents(strings.ToLower(strings.TrimSpace(s)))
	s = strings.NewReplacer("'", "", "’", "", "`", "", "-", " ", "–", " ", ".", " ", ",", " ", "&", " and ", "(", " ", ")", " ", "/", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// placeTokenAliases: the few translations of place words seen in ViceNet's sources (a short, reviewed list).
var placeTokenAliases = map[string]string{
	"champanhe": "champagne", "champana": "champagne", "apartamentos": "apartments", "apartamento": "apartment",
	"restaurante": "restaurant", "cafeteria": "cafe", "hotels": "hotel",
}

// placeNameTokens: the name's words, normalized, translated where known, without "of/the/de/do/da", sorted.
func placeNameTokens(name string) string {
	var out []string
	for _, t := range strings.Fields(normalizePlaceName(name)) {
		switch t {
		case "of", "the", "de", "do", "da", "del", "la", "el", "and":
			continue
		}
		if r, ok := placeTokenAliases[t]; ok {
			t = r
		}
		out = append(out, t)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// equivalentPlaceName: the same name, the same name with " - <district>", or the same words (two or more) in any
// order and known translations. Names only: a match needs the place to agree too.
func equivalentPlaceName(a, b, district string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" || b == "" {
		return false
	}
	if strings.EqualFold(a, b) || samePlaceNames(a, b, district) {
		return true
	}
	ta, tb := placeNameTokens(a), placeNameTokens(b)
	return ta != "" && ta == tb && strings.Count(ta, " ") >= 1
}

func propertyNamesOf(p *WRProperty) []string {
	l := []string{p.Name}
	if p.Place != "" && !strings.EqualFold(p.Place, p.Name) {
		l = append(l, p.Place)
	}
	return append(l, p.Aliases...)
}

// propertyNamesLocked: propertyNamesOf, and the name the player gave it in the dashboard (kept as a change on
// top of the record).
func propertyNamesLocked(p *WRProperty) []string {
	l := propertyNamesOf(p)
	if o := wr.Overrides["dashboard|property|"+p.ID]; o != nil {
		if n, _ := o.Fields["name"].(string); strings.TrimSpace(n) != "" {
			l = append(l, n)
		}
	}
	return l
}

func propertyHasName(p *WRProperty, name string) bool {
	for _, n := range propertyNamesOf(p) {
		if strings.EqualFold(strings.TrimSpace(n), strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

func propertyEquivalentName(p *WRProperty, name string) bool {
	return anyEquivalentName(propertyNamesOf(p), name, p.District)
}

func anyEquivalentName(names []string, name, district string) bool {
	for _, n := range names {
		if equivalentPlaceName(n, name, district) {
			return true
		}
	}
	return false
}

// placeKindGroup: the broad kind of a place category or property type ("" when it says nothing).
func placeKindGroup(s string) string {
	s = strings.ToLower(s)
	switch {
	case s == "", strings.Contains(s, "other"), strings.Contains(s, "commercial"), strings.Contains(s, "business"):
		return ""
	case strings.Contains(s, "home"), strings.Contains(s, "residen"), strings.Contains(s, "apartment"), strings.Contains(s, "house"):
		return "home"
	case strings.Contains(s, "transport"), strings.Contains(s, "metro"), strings.Contains(s, "airport"), strings.Contains(s, "parking"):
		return "transport"
	case strings.Contains(s, "government"), strings.Contains(s, "police"), strings.Contains(s, "courthouse"), strings.Contains(s, "fire"), strings.Contains(s, "hospital"):
		return "public"
	}
	return "venue" // shops, food & drink, services, entertainment, hotels, gas stations...
}

// compatiblePlaceCategories: the two kinds of place could be the same building.
func compatiblePlaceCategories(a, b string) bool {
	ga, gb := placeKindGroup(a), placeKindGroup(b)
	return ga == "" || gb == "" || ga == gb
}

func heightsCompatible(a, b float64) bool { return a == 0 || b == 0 || math.Abs(a-b) <= 8 }

// ---------------------------------------------------------------- places (the location lists)

var (
	plIdxMu  sync.Mutex
	plByName map[string][]int
	plByCat  map[string]int
	plIdxLen int
)

func placeIndexReset() {
	plIdxMu.Lock()
	plByName, plByCat, plIdxLen = nil, nil, 0
	plIdxMu.Unlock()
}

func placeIndex() (map[string][]int, map[string]int) {
	plIdxMu.Lock()
	defer plIdxMu.Unlock()
	if plByName == nil || plIdxLen != len(places) {
		plByName, plByCat = map[string][]int{}, map[string]int{}
		for i, p := range places {
			k := strings.ToLower(strings.TrimSpace(p.Name))
			plByName[k] = append(plByName[k], i)
			if t := placeNameTokens(p.Name); t != "" && t != k {
				plByName["~"+t] = append(plByName["~"+t], i)
			}
			if p.CatalogueID != "" {
				plByCat[p.CatalogueID] = i
			}
		}
		plIdxLen = len(places)
	}
	return plByName, plByCat
}

// placeRef: how a place is pointed at ("catalogue:L4868"; a runtime place by its source key).
func placeRef(p Place) string {
	if p.CatalogueID != "" {
		return "catalogue:" + p.CatalogueID
	}
	if len(p.SourceKeys) > 0 {
		return p.SourceKeys[0]
	}
	return "name:" + strings.ToLower(p.Name)
}

// matchLocationIdentity: a place being added (from the game's tables) against the places already listed: "same"
// (the same name within 60 m: the same record twice), "alias" (an equivalent name within 30 m, a compatible kind
// of place and height: another name of it), or "" (a place of its own: another branch, or another business).
func matchLocationIdentity(p Place) (int, string) {
	best, bestHow, bd := -1, "", math.Inf(1)
	for i := range places {
		q := &places[i]
		if q.AliasOf != "" || math.Abs(q.X-p.X) > 60 || math.Abs(q.Y-p.Y) > 60 {
			continue
		}
		d := math.Hypot(q.X-p.X, q.Y-p.Y)
		if strings.EqualFold(q.Name, p.Name) && d <= 60 && heightsCompatible(q.Z, p.Z) {
			if d < bd || bestHow != "same" {
				best, bestHow, bd = i, "same", d
			}
			continue
		}
		if bestHow == "same" || d > 30 || !heightsCompatible(q.Z, p.Z) || !compatiblePlaceCategories(q.Category, p.Category) {
			continue
		}
		if equivalentPlaceName(q.Name, p.Name, firstNonEmpty(q.District, p.District)) && d < bd {
			best, bestHow, bd = i, "alias", d
		}
	}
	return best, bestHow
}

// placeEvidence: what the location lists know of a place by that name there: its place-list ID, its source keys,
// its kind, its other names (an entry that's another name of a listed place gives that place's).
func placeEvidence(name string, x, y float64) (cat string, keys []string, category string, aliases []string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	byName, byCat := placeIndex()
	bi, bd := -1, 40.0
	for _, i := range byName[strings.ToLower(name)] {
		if i >= len(places) {
			continue
		}
		p := places[i]
		d := 0.0
		if x != 0 || y != 0 {
			d = math.Hypot(p.X-x, p.Y-y)
		}
		if d <= bd {
			bi, bd = i, d
		}
	}
	if bi < 0 {
		return
	}
	p := places[bi]
	keys = append(keys, p.SourceKeys...)
	if p.AliasOf != "" { // another name of a listed place: that place's identity
		var c *Place
		if strings.HasPrefix(p.AliasOf, "catalogue:") {
			if i, ok := byCat[strings.TrimPrefix(p.AliasOf, "catalogue:")]; ok && i < len(places) {
				c = &places[i]
			}
		}
		if c == nil {
			for i := range places {
				for _, k := range places[i].SourceKeys {
					if k == p.AliasOf {
						c = &places[i]
					}
				}
			}
		}
		if c != nil {
			p2 := *c
			aliases = append(aliases, p.Name, p2.Name)
			for _, k := range p2.SourceKeys {
				keys = appendUniq(keys, k)
			}
			return p2.CatalogueID, keys, firstNonEmpty(p2.Category, p.Category), aliases
		}
	}
	aliases = append(aliases, p.Aliases...)
	return p.CatalogueID, keys, p.Category, aliases
}

// ---------------------------------------------------------------- the registry's identity index

const propertyCellSize = 50.0

type PropertyIdentityIndex struct {
	BySourceKey      map[string]string
	ByCatalogueID    map[string]string
	ByName           map[string][]string // a lowercase name or alias, or "~"+its word signature
	ByInterior       map[int64][]string
	BySpatialCell    map[string][]string
	BusinessProperty map[string]string
}

var propIdx *PropertyIdentityIndex // wrMu; cleared on every save

func propertyCell(x, y float64) string {
	return fmt.Sprintf("%d,%d", int(math.Floor(x/propertyCellSize)), int(math.Floor(y/propertyCellSize)))
}

func propertyIdentityIndexLocked() *PropertyIdentityIndex {
	if propIdx != nil {
		return propIdx
	}
	ix := &PropertyIdentityIndex{BySourceKey: map[string]string{}, ByCatalogueID: map[string]string{}, ByName: map[string][]string{},
		ByInterior: map[int64][]string{}, BySpatialCell: map[string][]string{}, BusinessProperty: map[string]string{}}
	ids := make([]string, 0, len(wr.Props))
	for id := range wr.Props {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := wr.Props[id]
		if p == nil {
			continue
		}
		cid := canonicalPropertyIDLocked(id)
		if cid == "" {
			continue
		}
		// an old record's keys and names lead to the one kept
		for _, k := range p.SourceKeys {
			if _, ok := ix.BySourceKey[k]; !ok || cid == id {
				ix.BySourceKey[k] = cid
			}
		}
		if p.CatalogueID != "" {
			if _, ok := ix.ByCatalogueID[p.CatalogueID]; !ok || cid == id {
				ix.ByCatalogueID[p.CatalogueID] = cid
			}
		}
		for _, b := range p.Businesses {
			if _, ok := ix.BusinessProperty[b.ID]; !ok || cid == id {
				ix.BusinessProperty[b.ID] = cid
			}
		}
		if cid != id {
			continue
		}
		for _, n := range propertyNamesLocked(p) {
			k := strings.ToLower(strings.TrimSpace(n))
			if k != "" {
				ix.ByName[k] = appendUniq(ix.ByName[k], id)
			}
			if t := placeNameTokens(n); t != "" {
				ix.ByName["~"+t] = appendUniq(ix.ByName["~"+t], id)
			}
		}
		if p.InteriorID > 0 {
			ix.ByInterior[p.InteriorID] = append(ix.ByInterior[p.InteriorID], id)
		}
		if p.X != 0 || p.Y != 0 {
			c := propertyCell(p.X, p.Y)
			ix.BySpatialCell[c] = append(ix.BySpatialCell[c], id)
		}
	}
	propIdx = ix
	return ix
}

// propsNearLocked: the kept properties within r of (x, y), by the index's cells.
func propsNearLocked(x, y, r float64) []*WRProperty {
	ix := propertyIdentityIndexLocked()
	var out []*WRProperty
	n := int(math.Ceil(r / propertyCellSize))
	cx, cy := int(math.Floor(x/propertyCellSize)), int(math.Floor(y/propertyCellSize))
	for i := cx - n; i <= cx+n; i++ {
		for j := cy - n; j <= cy+n; j++ {
			for _, id := range ix.BySpatialCell[fmt.Sprintf("%d,%d", i, j)] {
				if p := wr.Props[id]; p != nil && wrDist(p.X, p.Y, x, y) <= r {
					out = append(out, p)
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ---------------------------------------------------------------- lookup

type PlaceMatchConfidence int

const (
	PlaceMatchNone PlaceMatchConfidence = iota
	PlaceMatchPossible
	PlaceMatchVerified
)

type PlaceIdentityMatch struct {
	Confidence PlaceMatchConfidence
	PropertyID string
	BusinessID string
	Reason     string
}

type PropertyLookup struct {
	PropertyID  string
	CatalogueID string
	SourceKey   string
	SourceKeys  []string
	Name        string
	X, Y, Z     float64
	InteriorID  int64
	Category    string
	Discovery   string // for a new record: how it was found
	Near        float64
}

// resolvePropertyLocked: the property a lookup is, by evidence (see the top of this file).
func resolvePropertyLocked(q PropertyLookup) PlaceIdentityMatch {
	verified := func(id, why string) PlaceIdentityMatch {
		return PlaceIdentityMatch{Confidence: PlaceMatchVerified, PropertyID: id, Reason: why}
	}
	if q.PropertyID != "" {
		if id := canonicalPropertyIDLocked(q.PropertyID); id != "" {
			return verified(id, "property ID")
		}
	}
	if q.Name != "" && q.CatalogueID == "" && len(q.SourceKeys) == 0 && q.SourceKey == "" {
		cat, keys, category, _ := placeEvidence(q.Name, q.X, q.Y)
		q.CatalogueID, q.SourceKeys = cat, keys
		if q.Category == "" {
			q.Category = category
		}
	}
	ix := propertyIdentityIndexLocked()
	if q.CatalogueID != "" {
		if id := ix.ByCatalogueID[q.CatalogueID]; id != "" && canonicalPropertyIDLocked(id) != "" {
			return verified(canonicalPropertyIDLocked(id), "place list ID "+q.CatalogueID)
		}
	}
	for _, k := range append([]string{q.SourceKey}, q.SourceKeys...) {
		if k == "" {
			continue
		}
		if id := ix.BySourceKey[k]; id != "" && canonicalPropertyIDLocked(id) != "" {
			return verified(canonicalPropertyIDLocked(id), "source record "+k)
		}
	}
	heightOK := func(p *WRProperty) bool { return q.Z == 0 || p.Z == 0 || math.Abs(p.Z-q.Z) <= 8 }
	if q.Name != "" {
		// a name already registered for it (its own, or one it's known by), within 80 m (as before 2.5.0)
		var best *WRProperty
		bd := 80.0
		for _, id := range ix.ByName[strings.ToLower(strings.TrimSpace(q.Name))] {
			p := wr.Props[id]
			if p == nil || (p.X == 0 && p.Y == 0) || !heightOK(p) {
				continue
			}
			if d := wrDist(p.X, p.Y, q.X, q.Y); d < bd || (d == bd && best != nil && p.ID < best.ID) {
				best, bd = p, d
			}
		}
		if best != nil {
			return verified(best.ID, "registered name")
		}
		// an equivalent name at much the same spot
		var poss *WRProperty
		bd = math.Inf(1)
		for _, p := range propsNearLocked(q.X, q.Y, 80) {
			if !anyEquivalentName(propertyNamesLocked(p), q.Name, p.District) {
				continue
			}
			d := wrDist(p.X, p.Y, q.X, q.Y)
			if d <= 30 && heightOK(p) && compatiblePlaceCategories(p.Type, q.Category) {
				if best == nil || d < bd {
					best, bd = p, d
				}
			} else if poss == nil {
				poss = p
			}
		}
		if best != nil {
			return verified(best.ID, "equivalent name at the same spot")
		}
		if poss != nil {
			return PlaceIdentityMatch{Confidence: PlaceMatchPossible, PropertyID: poss.ID, Reason: "an equivalent name close by, not certain"}
		}
		return PlaceIdentityMatch{}
	}
	// no name: the nearest property within `near` whose height fits (as before)
	near := q.Near
	if near <= 0 {
		return PlaceIdentityMatch{}
	}
	var best *WRProperty
	bd := near
	for _, p := range propsNearLocked(q.X, q.Y, near) {
		if !heightOK(p) {
			continue
		}
		if d := wrDist(p.X, p.Y, q.X, q.Y); d < bd || (d == bd && best != nil && p.ID < best.ID) {
			best, bd = p, d
		}
	}
	if best != nil {
		return verified(best.ID, "nearest")
	}
	return PlaceIdentityMatch{}
}

// createCanonicalPropertyLocked: a new property, after a last check that it isn't one already; everything known
// about it (height, place-list ID, source records, other names) is in it before it's first saved.
func createCanonicalPropertyLocked(q PropertyLookup) *WRProperty {
	if q.Name == "" {
		return nil
	}
	if m := resolvePropertyLocked(q); m.Confidence == PlaceMatchVerified {
		return wr.Props[m.PropertyID]
	} else if m.Confidence == PlaceMatchPossible {
		return nil
	}
	cat, keys, category, aliases := placeEvidence(q.Name, q.X, q.Y)
	if q.CatalogueID == "" {
		q.CatalogueID = cat
	}
	for _, k := range append([]string{q.SourceKey}, q.SourceKeys...) {
		if k != "" {
			keys = appendUniq(keys, k)
		}
	}
	id := wrNewIDLocked("prop")
	district := districtAt(q.X, q.Y)
	typ := propertyTypeOf(q.Name)
	p := &WRProperty{ID: id, Name: q.Name, Type: typ, Access: "public", X: q.X, Y: q.Y, Z: q.Z, District: district, Place: q.Name,
		Source: "procedural", Persistent: true, CreatedAt: wrNow(), OwnershipSource: "procedural", CatalogueID: q.CatalogueID, SourceKeys: keys,
		InteriorID: q.InteriorID}
	for _, a := range aliases {
		if a != "" && !strings.EqualFold(a, q.Name) {
			p.Aliases = appendUniq(p.Aliases, a)
		}
	}
	p.DiscoverySource = q.Discovery
	if p.DiscoverySource == "" {
		switch {
		case q.CatalogueID != "":
			p.DiscoverySource = "catalogue"
		case len(keys) > 0:
			p.DiscoverySource = "native_runtime"
		}
	}
	if q.CatalogueID != "" {
		if _, byCat := placeIndex(); true {
			if i, ok := byCat[q.CatalogueID]; ok && i < len(places) {
				p.CatalogueFlags = places[i].Flags
			}
		}
	}
	_ = category
	if typ == "residence" {
		p.Access = "private_residence"
	}
	proceduralOwnerLocked(p)
	wr.Props[id] = p
	saveWorldLocked()
	go worldEvent("property.registered", map[string]any{"propertyId": id, "name": q.Name, "ownerType": p.OwnerType, "source": firstNonEmpty(p.DiscoverySource, "procedural")}, "")
	return p
}

// ---------------------------------------------------------------- businesses

func businessNamesOf(b *WRBusinessRef) []string { return append([]string{b.Name}, b.Aliases...) }

// findCanonicalBusinessLocked: the business in this property a name is (its own name or one it's known by, then an
// equivalent name; the building's own name is its main business when it has one). Never another business of the
// same building by a loose match: a hotel's bar isn't its restaurant.
func findCanonicalBusinessLocked(p *WRProperty, site string) (*WRBusinessRef, bool) {
	if p == nil {
		return nil, false
	}
	site = strings.TrimSpace(firstNonEmpty(site, p.Name))
	if strings.HasPrefix(site, "business:") {
		id := canonicalBusinessIDLocked(site)
		for i := range p.Businesses {
			if p.Businesses[i].ID == id {
				return &p.Businesses[i], true
			}
		}
	}
	for i := range p.Businesses {
		for _, n := range businessNamesOf(&p.Businesses[i]) {
			if strings.EqualFold(strings.TrimSpace(n), site) {
				return &p.Businesses[i], true
			}
		}
	}
	var hit *WRBusinessRef
	for i := range p.Businesses {
		for _, n := range businessNamesOf(&p.Businesses[i]) {
			if equivalentPlaceName(n, site, p.District) {
				if hit != nil && hit != &p.Businesses[i] {
					return nil, false // two could be it: neither
				}
				hit = &p.Businesses[i]
			}
		}
	}
	if hit != nil {
		return hit, true
	}
	// the building's own name (or one it's known by): its main business
	if propertyHasName(p, site) || propertyEquivalentName(p, site) {
		for i := range p.Businesses {
			b := &p.Businesses[i]
			if b.ID == "business:"+p.ID || propertyHasName(p, b.Name) || propertyEquivalentName(p, b.Name) {
				return b, true
			}
		}
	}
	return nil, false
}

// ---------------------------------------------------------------- reconciling records registered twice

type PropertyMergePlan struct {
	KeepID            string            `json:"keepId"`
	RetireID          string            `json:"retireId"`
	Reason            string            `json:"reason"`
	BusinessRedirects map[string]string `json:"businessRedirects,omitempty"`
	BusinessMoves     []string          `json:"businessMoves,omitempty"`
	Conflicts         []string          `json:"conflicts,omitempty"`
}

// PropertyConflict: two records of one place that disagree: the player decides.
type PropertyConflict struct {
	A         string   `json:"a"`
	B         string   `json:"b"`
	Reason    string   `json:"reason"`
	Conflicts []string `json:"conflicts"`
	FoundAt   string   `json:"foundAt"`
}

func propPairKey(a, b string) string {
	if b < a {
		a, b = b, a
	}
	return a + "|" + b
}

// identityEvidence: what points at properties from outside the registry's properties (read from the save files,
// so no other lock is needed): staff (workplaces, premises), quests, and the registry's other records.
type identityEvidence struct {
	staff, quests, rest string
}

func readIdentityEvidenceLocked() identityEvidence {
	var ev identityEvidence
	if b, err := os.ReadFile(filepath.Join(chainDir(), "employees.json")); err == nil {
		ev.staff = string(b)
	}
	if b, err := os.ReadFile(filepath.Join(chainDir(), "quests", "quests.json")); err == nil {
		ev.quests = string(b)
	}
	var rest map[string]json.RawMessage
	if b, err := json.Marshal(wr); err == nil && json.Unmarshal(b, &rest) == nil {
		delete(rest, "properties")
		delete(rest, "history")
		b, _ := json.Marshal(rest)
		ev.rest = string(b)
	}
	return ev
}

func refCount(hay, id string) int {
	if hay == "" || id == "" {
		return 0
	}
	return strings.Count(hay, `"`+id+`"`) + strings.Count(hay, `business:`+id+`"`)
}

func propBought(p *WRProperty) bool {
	if p.AcquiredAt != "" {
		return true
	}
	for _, t := range p.Transactions {
		if t.Kind == "bought" {
			return true
		}
	}
	for _, b := range p.Businesses {
		if b.AcquisitionID != "" {
			return true
		}
	}
	return false
}

func propPlayerBusiness(p *WRProperty) bool {
	for _, b := range p.Businesses {
		if b.OwnerID == "player" || b.Operator == "player" {
			return true
		}
	}
	return false
}

func propAuthoritativeLocked(p *WRProperty) bool {
	if p.OwnerConfirmed || (p.OwnershipSource != "" && p.OwnershipSource != "procedural") {
		return true
	}
	for _, o := range wr.Overrides {
		if o.RecordType == "property" && o.RecordID == p.ID {
			return true
		}
	}
	return false
}

// propOwnerSetLocked: the owner somebody set on purpose (a purchase, the player, the dashboard, a mod), or "".
// A change that leaves the owner blank sets nobody.
func propOwnerSetLocked(p *WRProperty) string {
	own := ""
	if p.OwnerConfirmed || (p.OwnershipSource != "" && p.OwnershipSource != "procedural") {
		own = p.OwnerID
	}
	for _, o := range overridesForLocked("property", p.ID) {
		if v, _ := o.Fields["ownerId"].(string); v != "" {
			own = v
		}
	}
	return own
}

// survivorRank: the claim a record has to be the one kept (plan order: purchase, player ownership, the player's
// business, dashboard/mod settings, employees, quests, manager/tenants, the place list, age, ID).
func survivorRankLocked(p *WRProperty, ev identityEvidence) []int {
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	age := 0
	if t, err := time.Parse(time.RFC3339, p.CreatedAt); err == nil {
		age = -int(t.Unix() / 60)
	}
	return []int{b2i(propBought(p)), b2i(p.OwnerID == "player"), b2i(propPlayerBusiness(p)), b2i(propAuthoritativeLocked(p)),
		refCount(ev.staff, p.ID), refCount(ev.quests, p.ID) + refCount(ev.rest, p.ID), b2i(p.ManagerID != "" || len(p.OccupantIDs) > 0),
		b2i(p.CatalogueID != ""), age}
}

func rankLess(a, b []int) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] > b[i] {
				return 1
			}
			return -1
		}
	}
	return 0
}

// verifiedSamePlaceLocked: two kept records are one place, certainly (and why), or possibly.
func verifiedSamePlaceLocked(a, b *WRProperty) (PlaceMatchConfidence, string) {
	if wr.RejectedPropertyMatches[propPairKey(a.ID, b.ID)] {
		return PlaceMatchNone, ""
	}
	if a.CatalogueID != "" && b.CatalogueID != "" && a.CatalogueID != b.CatalogueID {
		return PlaceMatchNone, "" // two entries of the place list: two places
	}
	for _, k := range a.SourceKeys {
		for _, k2 := range b.SourceKeys {
			if k == k2 {
				return PlaceMatchVerified, "the same source record (" + k + ")"
			}
		}
	}
	if a.CatalogueID != "" && a.CatalogueID == b.CatalogueID {
		return PlaceMatchVerified, "the same place-list entry (" + a.CatalogueID + ")"
	}
	equiv := false
	for _, n := range propertyNamesLocked(a) {
		if anyEquivalentName(propertyNamesLocked(b), n, b.District) {
			equiv = true
			break
		}
	}
	if !equiv {
		return PlaceMatchNone, ""
	}
	d := wrDist(a.X, a.Y, b.X, b.Y)
	if d <= 30 && heightsCompatible(a.Z, b.Z) && compatiblePlaceCategories(a.Type, b.Type) {
		return PlaceMatchVerified, fmt.Sprintf("%q and %q: the same name at the same spot (%.0f m apart)", a.Name, b.Name, d)
	}
	if d <= 80 {
		return PlaceMatchPossible, fmt.Sprintf("%q and %q: equivalent names %.0f m apart", a.Name, b.Name, d)
	}
	return PlaceMatchNone, ""
}

// planMergeLocked: which one is kept, what their businesses become, and what they disagree on. No change made.
func planMergeLocked(a, b *WRProperty, why string, ev identityEvidence) PropertyMergePlan {
	keep, drop := a, b
	if r := rankLess(survivorRankLocked(a, ev), survivorRankLocked(b, ev)); r < 0 || (r == 0 && b.ID < a.ID) {
		keep, drop = b, a
	}
	return planMergeRolesLocked(keep, drop, why)
}

// propOwnerFields: the changes on a record that say whose it is.
var propOwnerFields = map[string]bool{"ownerId": true, "ownerType": true, "ownerConfirmed": true}

// planMergeRolesLocked: the plan with the record kept already chosen.
func planMergeRolesLocked(keep, drop *WRProperty, why string) PropertyMergePlan {
	plan := PropertyMergePlan{KeepID: keep.ID, RetireID: drop.ID, Reason: why, BusinessRedirects: map[string]string{}}
	// ownership: the one with authority (a purchase, the player, the dashboard, a mod); both with it, and different
	if propBought(keep) && propBought(drop) {
		plan.Conflicts = append(plan.Conflicts, "both were bought (two purchases)")
	}
	if ko, do := propOwnerSetLocked(keep), propOwnerSetLocked(drop); ko != "" && do != "" && ko != do {
		plan.Conflicts = append(plan.Conflicts, fmt.Sprintf("two owners were set on purpose (%s, %s)", ko, do))
	}
	if keep.RentEarned > 0 && drop.RentEarned > 0 {
		plan.Conflicts = append(plan.Conflicts, "rent was paid on both")
	}
	if (keep.RentInFlight > 0) || (drop.RentInFlight > 0) {
		plan.Conflicts = append(plan.Conflicts, "a rent payment is under way")
	}
	// a mod's settings on both, clashing
	for _, o := range wr.Overrides {
		if o.RecordType != "property" || o.RecordID != drop.ID {
			continue
		}
		if k := wr.Overrides[strings.ToLower(o.ModID)+"|property|"+keep.ID]; k != nil {
			for f, v := range o.Fields {
				if propOwnerFields[f] { // compared above, blank ones left out
					continue
				}
				if kv, ok := k.Fields[f]; ok && fmt.Sprint(kv) != fmt.Sprint(v) {
					plan.Conflicts = append(plan.Conflicts, fmt.Sprintf("%s set %s differently on each", o.ModID, f))
				}
			}
		}
	}
	// businesses: the same business on both becomes one; one only in the old record moves over
	for i := range drop.Businesses {
		db := &drop.Businesses[i]
		if canonicalBusinessIDLocked(db.ID) != db.ID {
			continue
		}
		kb, ok := findCanonicalBusinessLocked(keep, db.Name)
		if !ok && (db.ID == "business:"+drop.ID || propertyHasName(drop, db.Name)) { // the old record's main business
			kb, ok = findCanonicalBusinessLocked(keep, keep.Name)
		}
		if !ok {
			plan.BusinessMoves = append(plan.BusinessMoves, db.ID)
			continue
		}
		if kb.ID == db.ID {
			continue
		}
		plan.BusinessRedirects[db.ID] = kb.ID
		dAuth := db.OwnerID == "player" || db.Operator == "player" || db.AcquisitionID != "" || (db.ManagerSource != "" && db.ManagerSource != "procedural" && db.ManagerSource != "owner")
		kAuth := kb.OwnerID == "player" || kb.Operator == "player" || kb.AcquisitionID != "" || (kb.ManagerSource != "" && kb.ManagerSource != "procedural" && kb.ManagerSource != "owner")
		if dAuth && kAuth && (db.OwnerID != kb.OwnerID || db.ManagerID != kb.ManagerID) {
			plan.Conflicts = append(plan.Conflicts, fmt.Sprintf("the business %q has a set owner or manager on both records", kb.Name))
		}
	}
	return plan
}

// mergePropertyRecordsLocked: the plan carried out. The old record stays (for its history), pointing at the one
// kept; nothing is paid, charged or added up twice.
func mergePropertyRecordsLocked(plan PropertyMergePlan) error {
	keep, drop := wr.Props[plan.KeepID], wr.Props[plan.RetireID]
	if keep == nil || drop == nil {
		return fmt.Errorf("no such property")
	}
	if canonicalPropertyIDLocked(drop.ID) == keep.ID && drop.AliasOf != "" {
		return nil // done already
	}
	if len(plan.Conflicts) > 0 {
		return fmt.Errorf("conflicts: %s", strings.Join(plan.Conflicts, "; "))
	}
	if drop.AliasOf != "" || keep.AliasOf != "" {
		return fmt.Errorf("not kept records")
	}
	keepSet, dropSet := propOwnerSetLocked(keep), propOwnerSetLocked(drop)
	keepNames := propertyNamesLocked(keep)
	// names, sources, place-list ID, height, interior
	for _, n := range propertyNamesLocked(drop) {
		if n != "" && !propertyHasName(keep, n) {
			keep.Aliases = append(keep.Aliases, n)
		}
	}
	for _, k := range drop.SourceKeys {
		keep.SourceKeys = appendUniq(keep.SourceKeys, k)
	}
	if keep.CatalogueID == "" && drop.CatalogueID != "" {
		keep.CatalogueID, keep.CatalogueFlags = drop.CatalogueID, drop.CatalogueFlags
	}
	if keep.Z == 0 && drop.Z != 0 {
		keep.Z = drop.Z
	}
	if keep.InteriorID == 0 && drop.InteriorID != 0 {
		keep.InteriorID = drop.InteriorID
	}
	if keep.DiscoverySource == "" {
		keep.DiscoverySource = firstNonEmpty(drop.DiscoverySource, "existing_legacy")
	}
	// ownership: the old record's only where it has authority and the kept one has none
	if keepSet == "" && !propBought(keep) && (dropSet != "" || propBought(drop)) {
		for _, o := range overridesForLocked("property", keep.ID) { // its blank owner would hide this one
			for f := range propOwnerFields {
				delete(o.Fields, f)
				delete(o.Original, f)
			}
			if len(o.Fields) == 0 {
				delete(wr.Overrides, o.ID)
			}
		}
		keep.OwnerID, keep.OwnerType, keep.OwnershipSource, keep.OwnerConfirmed = drop.OwnerID, drop.OwnerType, drop.OwnershipSource, drop.OwnerConfirmed
		keep.PrevOwnerID, keep.PrevOwnerType = drop.PrevOwnerID, drop.PrevOwnerType
		keep.PublicKnownOwner = drop.PublicKnownOwner
	}
	if keep.AcquiredAt == "" && drop.AcquiredAt != "" {
		keep.AcquiredAt, keep.AcquiredPrice, keep.AcquiredDay = drop.AcquiredAt, drop.AcquiredPrice, drop.AcquiredDay
	}
	if keep.ManagerID == "" {
		keep.ManagerID = drop.ManagerID
	}
	for _, o := range drop.OccupantIDs {
		keep.OccupantIDs = appendUniq(keep.OccupantIDs, o)
	}
	if keep.Designation == "" {
		keep.Designation, keep.DesignationNote = drop.Designation, drop.DesignationNote
	}
	if keep.RentEarned == 0 && drop.RentEarned > 0 { // never both added up
		keep.RentDaily, keep.RentEarned, keep.RentPaidDay, keep.RentPending, keep.RentLog = drop.RentDaily, drop.RentEarned, drop.RentPaidDay, drop.RentPending, drop.RentLog
	}
	for _, t := range drop.Transactions { // the same sale once
		dup := false
		for _, k := range keep.Transactions {
			if k.Kind == t.Kind && k.What == t.What && k.At == t.At && k.Price == t.Price {
				dup = true
				break
			}
		}
		if !dup {
			keep.Transactions = append(keep.Transactions, t)
		}
	}
	if keep.EstValue == 0 {
		keep.EstValue, keep.ValuedDay = drop.EstValue, drop.ValuedDay
	}
	// businesses
	for from, to := range plan.BusinessRedirects {
		var db, kb *WRBusinessRef
		for i := range drop.Businesses {
			if drop.Businesses[i].ID == from {
				db = &drop.Businesses[i]
			}
		}
		for i := range keep.Businesses {
			if keep.Businesses[i].ID == to {
				kb = &keep.Businesses[i]
			}
		}
		if db == nil || kb == nil {
			continue
		}
		for _, n := range businessNamesOf(db) {
			if n != "" && !strings.EqualFold(n, kb.Name) {
				kb.Aliases = appendUniq(kb.Aliases, n)
			}
		}
		for _, k := range db.SourceKeys {
			kb.SourceKeys = appendUniq(kb.SourceKeys, k)
		}
		dAuth := db.OwnerID == "player" || db.Operator == "player" || db.AcquisitionID != "" || (db.ManagerSource != "" && db.ManagerSource != "procedural" && db.ManagerSource != "owner")
		kAuth := kb.OwnerID == "player" || kb.Operator == "player" || kb.AcquisitionID != "" || (kb.ManagerSource != "" && kb.ManagerSource != "procedural" && kb.ManagerSource != "owner")
		if dAuth && !kAuth { // the old record's set leadership (the player's, a sale, the dashboard) is the business's
			kb.OwnerID, kb.Operator, kb.ManagerID, kb.ManagerSource, kb.ManagerCanSell = db.OwnerID, db.Operator, db.ManagerID, db.ManagerSource, db.ManagerCanSell
			kb.AcquisitionID, kb.AcquiredGameDate, kb.AcquiredTxID, kb.PurchasePrice, kb.IncludesProperty = db.AcquisitionID, db.AcquiredGameDate, db.AcquiredTxID, db.PurchasePrice, db.IncludesProperty
			kb.PrevOwnerID = firstNonEmpty(kb.PrevOwnerID, db.PrevOwnerID)
		}
		for _, m := range db.PrevManagerIDs {
			kb.PrevManagerIDs = appendUniq(kb.PrevManagerIDs, m)
		}
		wr.BusinessAliases[from] = to
	}
	for _, id := range plan.BusinessMoves {
		for _, b := range drop.Businesses {
			if b.ID != id {
				continue
			}
			have := false
			for _, k := range keep.Businesses {
				have = have || k.ID == b.ID
			}
			if !have {
				b.PropertyID = keep.ID
				keep.Businesses = append(keep.Businesses, b)
			}
		}
	}
	// a mod's or the dashboard's settings on the old record: on the kept one (each kept as it was: who, priority,
	// persistence, original values), except what would undo the kept one: a blank owner, an owner where it has one
	// set already, and a name for it that it goes by already
	for oid, o := range wr.Overrides {
		if o.RecordType != "property" || o.RecordID != drop.ID {
			continue
		}
		own, _ := o.Fields["ownerId"].(string)
		if own == "" || keepSet != "" {
			for f := range propOwnerFields {
				delete(o.Fields, f)
				delete(o.Original, f)
			}
		}
		if n, _ := o.Fields["name"].(string); n != "" && anyEquivalentName(keepNames, n, keep.District) {
			delete(o.Fields, "name")
			delete(o.Original, "name")
		}
		if len(o.Fields) == 0 {
			delete(wr.Overrides, oid)
			continue
		}
		nid := strings.ToLower(o.ModID) + "|property|" + keep.ID
		if k := wr.Overrides[nid]; k != nil {
			for f, v := range o.Fields {
				if _, has := k.Fields[f]; !has {
					k.Fields[f] = v
					if ov, ok := o.Original[f]; ok {
						k.Original[f] = ov
					}
				}
			}
		} else {
			c := *o
			c.ID, c.RecordID = nid, keep.ID
			wr.Overrides[nid] = &c
		}
		delete(wr.Overrides, oid)
	}
	if a, ok := wr.Authority["property:"+drop.ID]; ok {
		if _, has := wr.Authority["property:"+keep.ID]; !has {
			wr.Authority["property:"+keep.ID] = a
		}
		delete(wr.Authority, "property:"+drop.ID)
	}
	// acquisitions under way or finished: the kept record and business (never paid again)
	for _, a := range wr.Acquisitions {
		if a.PropertyID == drop.ID {
			a.PropertyID = keep.ID
		}
		if to := wr.BusinessAliases[a.BusinessID]; to != "" {
			a.BusinessID = canonicalBusinessIDLocked(to)
		}
	}
	drop.AliasOf = keep.ID
	keep.Revision++
	drop.Revision++
	delete(wr.PropertyConflicts, propPairKey(keep.ID, drop.ID))
	logf("World Registry: %s (%s) is the same place as %s (%s): one property now (%s)", drop.Name, drop.ID, keep.Name, keep.ID, plan.Reason)
	return nil
}

// buildMergePlansLocked: every pair of kept records that's certainly one place (plans, best claim first), and the
// ones that need the player (conflicts or uncertain).
func buildMergePlansLocked(ev identityEvidence) (plans []PropertyMergePlan, review []PropertyConflict) {
	propIdx = nil
	ids := wrSortedPropIDsLocked()
	used := map[string]bool{}
	for _, ida := range ids {
		a := wr.Props[ida]
		if a == nil || (a.X == 0 && a.Y == 0) || used[ida] {
			continue
		}
		for _, b := range propsNearLocked(a.X, a.Y, 80) {
			if b.ID <= ida || used[b.ID] {
				continue
			}
			conf, why := verifiedSamePlaceLocked(a, b)
			switch conf {
			case PlaceMatchVerified:
				plan := planMergeLocked(a, b, why, ev)
				if len(plan.Conflicts) > 0 {
					review = append(review, PropertyConflict{A: a.ID, B: b.ID, Reason: why, Conflicts: plan.Conflicts, FoundAt: wrNow()})
					continue
				}
				plans = append(plans, plan)
				used[plan.RetireID] = true
				if plan.RetireID == ida {
					break
				}
			case PlaceMatchPossible:
				review = append(review, PropertyConflict{A: a.ID, B: b.ID, Reason: why, Conflicts: []string{"not certain they're one place"}, FoundAt: wrNow()})
			}
			if used[ida] {
				break
			}
		}
	}
	return plans, review
}

// ---------------------------------------------------------------- the migration (journaled)

type identityJournal struct {
	Stage   string              `json:"stage"` // PREPARED, REGISTRY_WRITTEN, REFERENCES_WRITTEN, VERIFIED
	Started string              `json:"started"`
	Backup  string              `json:"backup"`
	Plans   []PropertyMergePlan `json:"plans"`
}

var (
	identityStarted atomic.Bool // main started the identity system (a save-chain switch then runs it in the background)
	idStaffMu       sync.Mutex
	idStaffDone     = map[string]bool{} // chain dir -> the staff's references done this run
	idReady         = make(chan struct{})
	idReadyOnce     sync.Once
)

func identityJournalPath() string { return filepath.Join(chainDir(), "identity_migration.json") }

func readIdentityJournal() *identityJournal {
	b, err := os.ReadFile(identityJournalPath())
	if err != nil {
		return nil
	}
	var j identityJournal
	if json.Unmarshal(b, &j) != nil {
		return nil
	}
	return &j
}

func writeIdentityJournal(j *identityJournal) {
	b, _ := json.MarshalIndent(j, "", " ")
	_ = writeSave(identityJournalPath(), b)
}

// identityBackup: the files the migration touches, copied once before it changes anything.
func identityBackup() string {
	dir := filepath.Join(chainDir(), "backups", "identity-"+time.Now().Format("20060102-150405"))
	_ = os.MkdirAll(dir, 0o755)
	for _, f := range []string{"world_registry.json", "employees.json", "npcs.json", filepath.Join("quests", "quests.json")} {
		if b, err := os.ReadFile(filepath.Join(chainDir(), f)); err == nil {
			_ = os.WriteFile(filepath.Join(dir, filepath.Base(f)), b, 0o644)
		}
	}
	return dir
}

// identityRegistryPassLocked: from loadWorld (wrMu held, nothing else): records registered twice merged, before
// anything else uses the registry. A journal from a run cut off is carried on first.
func identityRegistryPassLocked() {
	if wrPath == "" || !C().WorldRegistry {
		return
	}
	j := readIdentityJournal()
	if j != nil && j.Stage == "PREPARED" { // cut off while writing the registry: the same plans again (idempotent)
		for _, p := range j.Plans {
			if err := mergePropertyRecordsLocked(p); err != nil {
				logf("World Registry: identity migration (resumed): %s / %s: %v", p.KeepID, p.RetireID, err)
			}
		}
		saveWorldLocked()
		j.Stage = "REGISTRY_WRITTEN"
		writeIdentityJournal(j)
	}
	if j != nil {
		return // the staff's references are done next (identityStaffPass)
	}
	backfillIdentityLocked()
	if reconcileAliasBusinessesLocked() > 0 {
		saveWorldLocked()
	}
	ev := readIdentityEvidenceLocked()
	plans, review := buildMergePlansLocked(ev)
	for _, r := range review {
		k := propPairKey(r.A, r.B)
		if wr.PropertyConflicts[k] == nil {
			c := r
			wr.PropertyConflicts[k] = &c
		}
	}
	if len(plans) == 0 { // nothing to merge: no journal (the staff's IDs are still bound by identityStaffPass)
		if len(review) > 0 || wr.PropertyIdentityVersion < propertyIdentityVersion {
			wr.PropertyIdentityVersion = propertyIdentityVersion
			saveWorldLocked()
		}
		return
	}
	j = &identityJournal{Stage: "PREPARED", Started: wrNow(), Plans: plans, Backup: identityBackup()}
	writeIdentityJournal(j)
	for _, p := range plans {
		if err := mergePropertyRecordsLocked(p); err != nil {
			logf("World Registry: identity migration: %s / %s: %v", p.KeepID, p.RetireID, err)
		}
	}
	saveWorldLocked()
	j.Stage = "REGISTRY_WRITTEN"
	writeIdentityJournal(j)
	logf("World Registry: %d place(s) registered twice are one property each now (backup: %s)", len(plans), j.Backup)
}

// reconcileAliasBusinessesLocked: records joined before their businesses were (2.4.9 joined properties only):
// each old record's business points at the kept one's (or moves to it), as a merge does now. Idempotent.
func reconcileAliasBusinessesLocked() int {
	n := 0
	ids := make([]string, 0)
	for id, p := range wr.Props {
		if p != nil && p.AliasOf != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		drop := wr.Props[id]
		keep := canonicalPropertyLocked(id)
		if keep == nil || keep == drop {
			continue
		}
		plan := planMergeRolesLocked(keep, drop, "")
		for from, to := range plan.BusinessRedirects {
			if wr.BusinessAliases[from] != "" {
				continue
			}
			var db, kb *WRBusinessRef
			for i := range drop.Businesses {
				if drop.Businesses[i].ID == from {
					db = &drop.Businesses[i]
				}
			}
			for i := range keep.Businesses {
				if keep.Businesses[i].ID == to {
					kb = &keep.Businesses[i]
				}
			}
			if db == nil || kb == nil {
				continue
			}
			for _, nm := range businessNamesOf(db) {
				if nm != "" && !strings.EqualFold(nm, kb.Name) {
					kb.Aliases = appendUniq(kb.Aliases, nm)
				}
			}
			wr.BusinessAliases[from] = to
			n++
		}
		for _, bid := range plan.BusinessMoves {
			for _, b := range drop.Businesses {
				if b.ID != bid {
					continue
				}
				have := false
				for _, k := range keep.Businesses {
					have = have || k.ID == b.ID
				}
				if !have && b.OwnerID != "player" && b.Operator != "player" {
					b.PropertyID = keep.ID
					keep.Businesses = append(keep.Businesses, b)
					n++
				}
			}
		}
	}
	return n
}

// backfillIdentityLocked: each kept record's place-list ID and source records, from the place lists (the place of
// that name, a few metres from it), so later lookups find it by them.
func backfillIdentityLocked() {
	n := 0
	for _, id := range wrSortedPropIDsLocked() {
		p := wr.Props[id]
		if p == nil || (p.X == 0 && p.Y == 0) {
			continue
		}
		cat, keys, _, aliases := placeEvidence(firstNonEmpty(p.Place, p.Name), p.X, p.Y)
		changed := false
		if p.CatalogueID == "" && cat != "" {
			if _, byCat := placeIndex(); true {
				if i, ok := byCat[cat]; ok && i < len(places) && math.Hypot(places[i].X-p.X, places[i].Y-p.Y) <= 40 {
					p.CatalogueID, p.CatalogueFlags, changed = cat, places[i].Flags, true
				}
			}
		}
		for _, k := range keys {
			if !strings.HasPrefix(k, "catalogue:") || strings.TrimPrefix(k, "catalogue:") == p.CatalogueID {
				before := len(p.SourceKeys)
				p.SourceKeys = appendUniq(p.SourceKeys, k)
				changed = changed || len(p.SourceKeys) != before
			}
		}
		for _, a := range aliases {
			if a != "" && !propertyHasName(p, a) {
				p.Aliases, changed = append(p.Aliases, a), true
			}
		}
		if p.DiscoverySource == "" {
			p.DiscoverySource, changed = "existing_legacy", true
		}
		if changed {
			n++
		}
	}
	if n > 0 {
		propIdx = nil
	}
}

// identityStaffPass: the staff's references to the registry (premises recorded under a business that's part of
// another now, employees' workplace IDs), then the migration marked done. Once per save chain per run; from main
// at start, and in the background after a save-chain switch.
func identityStaffPass() {
	idStaffMu.Lock()
	defer idStaffMu.Unlock()
	defer idReadyOnce.Do(func() { close(idReady) })
	if !C().WorldRegistry {
		return
	}
	worldEnsure()
	dir := chainDir()
	j := readIdentityJournal()
	if idStaffDone[dir] && j == nil {
		return
	}
	loadStaff()
	migratePremisesRefs()
	migrateEmployeePropertyRefs()
	if j != nil {
		j.Stage = "REFERENCES_WRITTEN"
		writeIdentityJournal(j)
		unresolved := verifyIdentityRefs()
		j.Stage = "VERIFIED"
		writeIdentityJournal(j)
		wrMu.Lock()
		wr.PropertyIdentityVersion = propertyIdentityVersion
		saveWorldLocked()
		wrMu.Unlock()
		_ = os.Remove(identityJournalPath())
		if unresolved > 0 {
			logf("World Registry: %d employee workplace(s) couldn't be matched to one property for certain: kept as they were (dashboard: World Registry > Duplicate properties)", unresolved)
		}
	}
	idStaffDone[dir] = true
}

// waitIdentity: until the identity migration's first run is done (a minute at most: never stuck).
func waitIdentity() {
	select {
	case <-idReady:
	case <-time.After(time.Minute):
	}
}

// initializePropertyIdentity: at start, after the stores are loaded and before the game-facing loops run.
func initializePropertyIdentity() error {
	if !C().WorldRegistry {
		idReadyOnce.Do(func() { close(idReady) })
		return nil
	}
	identityStarted.Store(true)
	worldEnsure() // the registry pass runs inside loadWorld
	identityStaffPass()
	return nil
}

// migratePremisesRefs: premises recorded under a business that's part of another now go to that business (both
// recorded: the positions joined, floor by floor, without doubles; the kept one's own outline kept).
func migratePremisesRefs() {
	worldEnsure()
	wrMu.Lock()
	redirect := map[string]string{}
	for from := range wr.BusinessAliases {
		if to := canonicalBusinessIDLocked(from); to != "" && to != from {
			redirect[from] = to
		}
	}
	propOf := map[string]string{}
	for _, to := range redirect {
		if p, _ := businessByIDLocked(to); p != nil {
			propOf[to] = p.ID
		}
	}
	wrMu.Unlock()
	if len(redirect) == 0 {
		return
	}
	staffMu.Lock()
	changed := false
	for from, to := range redirect {
		old := staff.Premises[from]
		if old == nil {
			continue
		}
		cur := staff.Premises[to]
		if cur == nil {
			c := *old
			c.BusinessID, c.PropertyID = to, firstNonEmpty(propOf[to], c.PropertyID)
			staff.Premises[to] = &c
		} else {
			for _, a := range old.Native {
				dup := false
				for _, b := range cur.Native {
					if math.Hypot(a.X-b.X, a.Y-b.Y) < 1 && math.Abs(a.Z-b.Z) < 1 {
						dup = true
						break
					}
				}
				if !dup && len(cur.Native) < nativeAnchorMax() {
					cur.Native = append(cur.Native, a)
				}
			}
			cur.Native = dedupeNative(cur.Native)
			if len(cur.Regions) == 0 && len(old.Regions) > 0 {
				cur.Regions = old.Regions
				if cur.Placement == "" {
					cur.Placement = old.Placement
				}
			}
			cur.NativeRev++
		}
		delete(staff.Premises, from)
		changed = true
		logf("staff: the premises recorded for %s are %s's now (one business)", from, to)
	}
	if changed {
		premisesCacheLocked()
		saveStaffLocked()
	}
	staffMu.Unlock()
}

// WorkplaceRef: where an employee works, by identity.
type WorkplaceRef struct {
	PropertyID string
	BusinessID string
	Name       string
	X, Y, Z    float64
}

// workplaceRefKey: a workplace's permanent key ("business:<id>" / "property:<id>"; "" when not known).
func workplaceRefKey(w WorkplaceRef) string {
	if w.BusinessID != "" {
		return w.BusinessID // business IDs start with "business:"
	}
	if w.PropertyID != "" {
		return "property:" + w.PropertyID
	}
	return ""
}

// resolveWorkplaceRef: the property (and business) a workplace is, certainly, or nothing. Never makes a record.
func resolveWorkplaceRef(name string, x, y, z float64) WorkplaceRef {
	ref := WorkplaceRef{Name: name, X: x, Y: y, Z: z}
	if !C().WorldRegistry || strings.TrimSpace(name) == "" {
		return ref
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	m := resolvePropertyLocked(PropertyLookup{Name: name, X: x, Y: y, Z: z})
	if m.Confidence != PlaceMatchVerified {
		return ref
	}
	p := wr.Props[m.PropertyID]
	if p == nil {
		return ref
	}
	ref.PropertyID = p.ID
	if b, ok := findCanonicalBusinessLocked(p, name); ok {
		ref.BusinessID = b.ID
	}
	return ref
}

// employeeWorkplaceRef: an employee's workplace, by their stored IDs (made current), else by its name and spot.
func employeeWorkplaceRef(e Employee) WorkplaceRef {
	ref := WorkplaceRef{PropertyID: e.PropertyID, BusinessID: e.BusinessID, Name: e.WorkName, X: e.WorkX, Y: e.WorkY, Z: e.WorkZ}
	if !C().WorldRegistry {
		return ref
	}
	if ref.BusinessID != "" || ref.PropertyID != "" {
		worldEnsure()
		wrMu.Lock()
		if ref.BusinessID != "" {
			ref.BusinessID = canonicalBusinessIDLocked(ref.BusinessID)
			if p, _ := businessByIDLocked(ref.BusinessID); p != nil {
				ref.PropertyID = p.ID
			} else {
				ref.BusinessID = ""
			}
		}
		if ref.PropertyID != "" {
			ref.PropertyID = canonicalPropertyIDLocked(ref.PropertyID)
		}
		wrMu.Unlock()
		if ref.BusinessID != "" || ref.PropertyID != "" {
			return ref
		}
	}
	return resolveWorkplaceRef(e.WorkName, e.WorkX, e.WorkY, e.WorkZ)
}

// identitySnapshot: the alias maps, readable with no lock (rebuilt whenever the registry is saved or loaded), for
// code that may run with the registry's lock held.
type identitySnapshot struct {
	prop map[string]string // a property ID -> the one it is now
	biz  map[string]string // a retired business ID -> the business it is now
}

var idSnap atomic.Pointer[identitySnapshot]

func rebuildIdentitySnapshotLocked() {
	sn := &identitySnapshot{prop: map[string]string{}, biz: map[string]string{}}
	for id, p := range wr.Props {
		if p != nil && p.AliasOf != "" {
			if c := canonicalPropertyIDLocked(id); c != "" {
				sn.prop[id] = c
			}
		}
	}
	for from := range wr.BusinessAliases {
		if c := canonicalBusinessIDLocked(from); c != "" && c != from {
			sn.biz[from] = c
		}
	}
	idSnap.Store(sn)
}

// aliasIDsOfLocked: the old records that are this property now.
func aliasIDsOfLocked(id string) []string {
	var out []string
	if sn := idSnap.Load(); sn != nil {
		for a, c := range sn.prop {
			if c == id {
				out = append(out, a)
			}
		}
	}
	sort.Strings(out)
	return out
}

// canonicalPropertyIDFast: the property an ID is now, from the snapshot (no lock; the ID itself when not an alias).
func canonicalPropertyIDFast(id string) string {
	if sn := idSnap.Load(); sn != nil && sn.prop[id] != "" {
		return sn.prop[id]
	}
	return id
}

// employeeWorkKey: the key two employees share when they work at the same place (its identity by their stored
// IDs; its name when they have none). Takes no lock.
func employeeWorkKey(e Employee) string {
	sn := idSnap.Load()
	if e.BusinessID != "" {
		id := e.BusinessID
		if sn != nil && sn.biz[id] != "" {
			id = sn.biz[id]
		}
		return id
	}
	if e.PropertyID != "" {
		id := e.PropertyID
		if sn != nil && sn.prop[id] != "" {
			id = sn.prop[id]
		}
		return "property:" + id
	}
	return "name:" + strings.ToLower(strings.TrimSpace(e.WorkName))
}

// employeePremisesKey: the premises an employee's workplace positions are recorded under: their business's (when
// it has premises or is a business of the registry), else by their workplace's name (as before).
func employeePremisesKey(e Employee) string {
	if e.BusinessID != "" && C().WorldRegistry {
		id := canonicalBusinessID(e.BusinessID)
		if id != "" {
			if _, ok := premisesRawByKey(id); ok {
				return id
			}
			if _, _, ok := businessByID(id); ok {
				return id
			}
		}
	}
	return premisesKey(e.WorkName)
}

var idUnresolved = map[string]string{} // employee key -> workplace name (no certain match), idStaffMu

// migrateEmployeePropertyRefs: every employee's workplace IDs, made current (a retired business: the one it's part
// of now) or found (their workplace's name and spot, certainly matched). Not matched for certain: left as it was,
// and listed on the dashboard; never a new property made for it.
func migrateEmployeePropertyRefs() {
	staffMu.Lock()
	var emps []Employee
	for _, e := range staff.Employees {
		if e != nil {
			emps = append(emps, *e)
		}
	}
	staffMu.Unlock()
	refs := map[string]WorkplaceRef{}
	unres := map[string]string{}
	for _, e := range emps {
		if e.WorkName == "" && e.BusinessID == "" {
			continue
		}
		r := employeeWorkplaceRef(e)
		if r.PropertyID == "" && r.BusinessID == "" {
			if e.Status == "active" {
				unres[e.Key] = e.WorkName
			}
			continue
		}
		refs[e.Key] = r
	}
	staffMu.Lock()
	changed := false
	for k, r := range refs {
		e := staff.Employees[k]
		if e == nil {
			continue
		}
		if e.BusinessID != r.BusinessID && r.BusinessID != "" {
			if e.BusinessID != "" && e.WorkRegionID != "" { // another business's floor doesn't carry over
				if p := staff.Premises[r.BusinessID]; p == nil || p.region(e.WorkRegionID) == nil {
					e.WorkRegionID = ""
				}
			}
			e.BusinessID, changed = r.BusinessID, true
		}
		if e.PropertyID != r.PropertyID && r.PropertyID != "" {
			e.PropertyID, changed = r.PropertyID, true
		}
	}
	if changed {
		saveStaffLocked()
	}
	staffMu.Unlock()
	idUnresolved = unres
}

// verifyIdentityRefs: every employee's IDs lead to a kept record (how many workplaces aren't matched for certain).
func verifyIdentityRefs() int {
	staffMu.Lock()
	var emps []Employee
	for _, e := range staff.Employees {
		if e != nil {
			emps = append(emps, *e)
		}
	}
	staffMu.Unlock()
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	for _, e := range emps {
		if e.BusinessID != "" {
			if p, _ := businessByIDLocked(canonicalBusinessIDLocked(e.BusinessID)); p == nil {
				logf("World Registry: %s's business %s isn't in the registry (kept as it was)", e.Name, e.BusinessID)
			}
		}
	}
	return len(idUnresolved)
}

// identityRecheck: new records registered twice since (shouldn't happen: lookups find the one registered), every
// 30 minutes; cheap (the index's cells, not every pair).
func identityRecheckLoop() {
	for {
		time.Sleep(30 * time.Minute)
		func() {
			defer func() { recover() }()
			if !C().WorldRegistry {
				return
			}
			worldEnsure()
			wrMu.Lock()
			identityRegistryPassLocked()
			wrMu.Unlock()
			identityStaffPass()
		}()
	}
}

// bindEmployeeWorkplace: an employee's workplace IDs from where they were put to work (at hiring, a transfer).
func bindEmployeeWorkplace(e *Employee, ref WorkplaceRef) {
	if e == nil {
		return
	}
	if e.BusinessID != ref.BusinessID && e.WorkRegionID != "" {
		e.WorkRegionID = "" // another business's floor doesn't carry over
	}
	e.BusinessID, e.PropertyID = ref.BusinessID, ref.PropertyID
}

// ---------------------------------------------------------------- the dashboard's duplicate review

func propertyCardLocked(id string) map[string]any {
	p := wr.Props[id]
	if p == nil {
		return map[string]any{"propertyId": id, "missing": true}
	}
	var e WRProperty
	effectiveLocked("property", canonicalPropertyIDLocked(id), &e)
	if p.AliasOf != "" { // an old record: as it was, not the one it's part of
		e = *p
	}
	var biz []map[string]any
	for _, b := range e.Businesses {
		ow, _ := actorViewLocked(b.OwnerID)
		mg, _ := actorViewLocked(b.ManagerID)
		biz = append(biz, map[string]any{"businessId": b.ID, "name": b.Name, "aliases": b.Aliases, "owner": firstNonEmpty(ow.Name, b.OwnerID),
			"manager": firstNonEmpty(mg.Name, b.ManagerID), "acquired": b.AcquisitionID != ""})
	}
	return map[string]any{"propertyId": p.ID, "name": e.Name, "aliases": e.Aliases, "sourceKeys": e.SourceKeys, "catalogueId": e.CatalogueID,
		"x": e.X, "y": e.Y, "z": e.Z, "owner": ownerWordsLocked(e), "ownerId": e.OwnerID, "ownershipSource": e.OwnershipSource,
		"businesses": biz, "bought": propBought(&e), "transactions": e.Transactions, "aliasOf": p.AliasOf, "discoverySource": e.DiscoverySource,
		"createdAt": e.CreatedAt}
}

// propertyIdentityStatus: what the dashboard shows: pairs waiting for the player, records already joined, and
// employees whose workplace isn't matched for certain.
func propertyIdentityStatus() map[string]any {
	worldEnsure()
	wrMu.Lock()
	var review []map[string]any
	keys := make([]string, 0, len(wr.PropertyConflicts))
	for k := range wr.PropertyConflicts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		c := wr.PropertyConflicts[k]
		a, b := wr.Props[c.A], wr.Props[c.B]
		if a == nil || b == nil || wr.RejectedPropertyMatches[k] || canonicalPropertyIDLocked(c.A) == canonicalPropertyIDLocked(c.B) {
			continue
		}
		ev := identityEvidence{}
		review = append(review, map[string]any{"pair": k, "a": propertyCardLocked(c.A), "b": propertyCardLocked(c.B), "reason": c.Reason,
			"conflicts": c.Conflicts, "distanceM": math.Round(wrDist(a.X, a.Y, b.X, b.Y)), "keepSuggested": planMergeLocked(a, b, c.Reason, ev).KeepID})
	}
	var archived []map[string]any
	ids := make([]string, 0)
	for id, p := range wr.Props {
		if p.AliasOf != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		archived = append(archived, map[string]any{"record": propertyCardLocked(id), "now": canonicalPropertyIDLocked(id), "nowName": func() string {
			if c := canonicalPropertyLocked(id); c != nil {
				return c.Name
			}
			return ""
		}()})
	}
	wrMu.Unlock()
	idStaffMu.Lock()
	var unres []map[string]any
	for k, n := range idUnresolved {
		unres = append(unres, map[string]any{"employee": k, "name": npcSnapshot(k).Name, "workplace": n})
	}
	idStaffMu.Unlock()
	return map[string]any{"review": review, "archived": archived, "unresolvedEmployees": unres}
}

// resolvePropertyPair: the player's decision on a pair: "same" (one property; keep: whose ownership stands) or
// "separate" (never suggested again).
func resolvePropertyPair(a, b, action, keep string) error {
	worldEnsure()
	wrMu.Lock()
	k := propPairKey(a, b)
	pa, pb := canonicalPropertyLocked(a), canonicalPropertyLocked(b)
	if pa == nil || pb == nil {
		wrMu.Unlock()
		return fmt.Errorf("no such property")
	}
	switch action {
	case "separate":
		wr.RejectedPropertyMatches[k] = true
		delete(wr.PropertyConflicts, k)
		saveWorldLocked()
		wrMu.Unlock()
		return nil
	case "same":
		if pa == pb {
			delete(wr.PropertyConflicts, k)
			saveWorldLocked()
			wrMu.Unlock()
			return nil
		}
		why := "the player said they're one place"
		plan := planMergeLocked(pa, pb, why, readIdentityEvidenceLocked())
		switch canonicalPropertyIDLocked(keep) { // the player's choice of whose record (and ownership) stands
		case pa.ID:
			plan = planMergeRolesLocked(pa, pb, why)
		case pb.ID:
			plan = planMergeRolesLocked(pb, pa, why)
		}
		plan.Conflicts = nil // decided by the player: the kept record's ownership stands; the other's stays in its archived record
		err := mergePropertyRecordsLocked(plan)
		if err == nil {
			saveWorldLocked()
		}
		wrMu.Unlock()
		if err == nil {
			go identityStaffPassForce()
		}
		return err
	}
	wrMu.Unlock()
	return fmt.Errorf("action is same or separate")
}

// identityStaffPassForce: the staff's references again (after the player joined two records).
func identityStaffPassForce() {
	idStaffMu.Lock()
	delete(idStaffDone, chainDir())
	idStaffMu.Unlock()
	identityStaffPass()
}

func apiPropertyIdentity(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/v1/world/property-identity", func(w http.ResponseWriter, r *http.Request) {
		ok(w, propertyIdentityStatus())
	})
	h("POST /api/v1/world/property-identity/resolve", func(w http.ResponseWriter, r *http.Request) {
		body, err := readMap(r)
		if err != nil {
			fail(w, 400, "bad JSON")
			return
		}
		str := func(k string) string { s, _ := body[k].(string); return strings.TrimSpace(s) }
		if err := resolvePropertyPair(str("a"), str("b"), str("action"), str("keep")); err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok(w, propertyIdentityStatus())
	})
}
