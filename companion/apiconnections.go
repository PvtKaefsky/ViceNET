package main

// (2.2.61) An NPC's connections, for the dashboard's World tab and mods: who they know (relationship, family,
// friend, coworker...), from the bonds, relations, thought-up contacts and people in power they know. Edits use the
// bond API (POST/DELETE /api/v1/bonds); a thought-up contact (first name only so far) can be made a real person
// here, and new ones added.

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func actorConnections(n NPC) map[string]any {
	var bonds []map[string]any
	for _, b := range bondsOf(n.Key) {
		other, label := b.B, b.Label
		kind := b.Kind
		if b.B == n.Key { // seen from the other side
			other = b.A
			kind = bondMirrorKind(b.Kind)
			label = ""
		}
		o, ok := personaByKey(other)
		if !ok {
			continue
		}
		bonds = append(bonds, map[string]any{"key": o.Key, "vnId": o.VNID, "name": o.Name, "kind": kind, "label": label, "note": b.Note, "dead": o.Deceased, "by": b.By})
	}
	var rels []map[string]any
	for _, r := range relationsOf(n.Key, 0.2) {
		w, _ := r["with"].(string)
		if w == "" || w == "player" {
			continue
		}
		o, ok := personaByKey(w)
		if !ok {
			continue
		}
		rels = append(rels, map[string]any{"key": o.Key, "vnId": o.VNID, "name": o.Name, "level": r["level"], "affinity": r["affinity"], "familiarity": r["familiarity"], "dead": o.Deceased})
	}
	var notMet []map[string]any
	ensureFamily([]NPC{n}) // (2.2.67) everyone has one
	for _, c := range gcFor(n.Key) {
		notMet = append(notMet, map[string]any{"id": c.ID, "first": c.First, "last": c.Last, "kind": c.Kind, "relation": c.Relation, "role": c.Role, "male": c.Male, "place": c.Place})
	}
	var vips []map[string]any
	for _, v := range vipContactsOf(n) {
		// (2.3.6) whether they're a full character yet (the dashboard's Make the character / View character)
		av, _ := actorView(v.ActorID)
		vips = append(vips, map[string]any{"actorId": v.ActorID, "name": v.Name, "what": v.What, "kind": v.Kind,
			"vnId": av.VN, "materialized": av.VN != "", "dead": av.Dead})
	}
	if bonds == nil {
		bonds = []map[string]any{}
	}
	if rels == nil {
		rels = []map[string]any{}
	}
	if notMet == nil {
		notMet = []map[string]any{}
	}
	if vips == nil {
		vips = []map[string]any{}
	}
	return map[string]any{"person": personRef(n), "bonds": bonds, "relations": rels, "notMetYet": notMet, "peopleInPower": vips, "noAutoFamily": n.NoAutoFamily}
}

// bondMirrorKind: a bond seen from B's side (A is B's parent: B is A's child).
func bondMirrorKind(k string) string {
	switch k {
	case "parent":
		return "child"
	case "child":
		return "parent"
	}
	return k
}

// gcAdd: a contact added by hand (a first name and what they are to the person); made real later, or now.
func gcAdd(g NPC, first, kind, relation string, male bool) (genContact, error) {
	first = strings.TrimSpace(first)
	if first == "" {
		return genContact{}, fmt.Errorf("a first name, please")
	}
	switch kind {
	case "friend", "family", "coworker", "business":
	default:
		return genContact{}, fmt.Errorf("kind: friend, family, coworker or business")
	}
	var bonds []*Bond
	if kind == "family" {
		bonds = bondsOf(g.Key)
	}
	gcMu.Lock()
	defer gcMu.Unlock()
	gcLoadLocked()
	gcSeq++
	c := &genContact{ID: fmt.Sprintf("gc_%04d", gcSeq), Organizer: g.Key, First: first, Male: male, Kind: kind, Relation: relation, Made: time.Now()}
	switch kind {
	case "family":
		c.Relation = firstNonEmpty(strings.ToLower(strings.TrimSpace(relation)), "cousin")
		if !familyRoleAvailable(familyRoleCounts(g.Key, bonds, gcList, ""), c.Relation) {
			return genContact{}, fmt.Errorf("unknown family role or family limit reached: %s", c.Relation)
		}
		if c.Relation != "cousin" {
			c.Male = familyRels[c.Relation].Male
		}
		c.Age = familyContactAge(g, c.Relation, hashStr(c.ID))
		if !familyAgeFits(g, c.Age, c.Relation) {
			return genContact{}, fmt.Errorf("no plausible adult age for a %s of %s", c.Relation, g.Name)
		}
		if c.Relation != "cousin" {
			c.Last = gcFamilyLast(g)
		} else {
			c.Last = pickLastName(hashStr("gcadd|"+c.ID), 0, 0, "")
		}
		c.Role = g.Name + "'s " + c.Relation
	case "coworker":
		wp, _, _ := workPlaceOf(g)
		c.Place = wp
		c.Role = "works with " + g.Name + map[bool]string{true: " at " + wp, false: ""}[wp != ""]
	case "business":
		c.Role = "someone " + g.Name + " knows through business"
	default:
		c.Role = "a friend of " + g.Name + "'s"
	}
	gcList = append(gcList, c)
	gcSaveLocked()
	return *c, nil
}

// makePowerContact (2.3.6): one of the person's people in power, made a character through the World Registry
// (wrResolveActor), only if they really are one of that person's contacts.
func makePowerContact(n NPC, actorID string) (string, error) {
	known := false
	for _, c := range vipContactsOf(n) {
		known = known || c.ActorID == actorID
	}
	if !known {
		return "", fmt.Errorf("%s isn't one of %s's people in power", actorID, n.Name)
	}
	v, ok := actorView(actorID)
	if !ok {
		return "", fmt.Errorf("no person %s in the world registry", actorID)
	}
	if v.Dead {
		return "", fmt.Errorf("%s is dead", v.Name)
	}
	if v.VN != "" {
		if p, ok := personaByID(v.VN); ok && p.Key != "" {
			return v.VN, nil
		}
	}
	return wrResolveActor(actorID, "made from "+n.Name+"'s connections on the dashboard")
}

// gcMake: a thought-up contact made a real, persistent person now (a last name, an ID, the bond).
func gcMake(g NPC, id string) (string, error) {
	gcMu.Lock()
	gcLoadLocked()
	var c *genContact
	for _, x := range gcList {
		if x.ID == id && x.Organizer == g.Key {
			c = x
		}
	}
	if c == nil || c.VNID != "" {
		gcMu.Unlock()
		return "", fmt.Errorf("no such contact (or already a real person)")
	}
	cp := *c
	gcMu.Unlock()
	last := cp.Last
	if last == "" {
		last = pickLastName(hashStr("gcmake|"+cp.ID), 0, 0, "")
	}
	sex := "woman"
	if cp.Male {
		sex = "man"
	}
	vn, err := newMissionPerson(intelNewPerson{Key: cp.ID, Name: cp.First + " " + last, Gender: sex, Role: cp.Role}, "made from the dashboard")
	if err != nil {
		return "", err
	}
	if !gcRatify(&Quest{ID: "dashboard", Hangout: &HangoutInfo{Organizer: g.Key}}, vn) {
		dropMissionPeople([]string{vn})
		return "", fmt.Errorf("the contact could not be linked without conflicting with existing family or age records")
	}
	return vn, nil
}

func apiConnections(h func(string, func(http.ResponseWriter, *http.Request))) {
	person := func(w http.ResponseWriter, id string) (NPC, bool) {
		n, ok := wrPerson(id) // (2.2.65) the dead too
		if !ok {
			fail(w, 404, "no such person: "+id)
		}
		return n, ok
	}
	h("GET /api/v1/world/choices", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("light") == "1" { // (2.4.6) without the long lists: those are searched as you type
			c := cachedWorldChoices()
			out := map[string]any{}
			for k, v := range c {
				if !bigChoiceLists[k] {
					out[k] = v
				}
			}
			ok2(w, out)
			return
		}
		ok2(w, worldChoices())
	})
	// (2.4.6) a picker's search: src (people, owners, properties, businesses, nativeModels, organizations...), q
	// (a name or ID, any case), ids (the names of these), limit (30; 100 at most)
	h("GET /api/v1/world/choices/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		lim, _ := strconv.Atoi(q.Get("limit"))
		if lim <= 0 || lim > 100 {
			lim = 30
		}
		ok2(w, searchChoices(q.Get("src"), q.Get("q"), splitList(q.Get("ids")), lim))
	})
	h("GET /api/v1/actors/{id}/connections", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		ok2(w, actorConnections(n))
	})
	h("POST /api/v1/actors/{id}/contacts", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		var in struct {
			First, Kind, Relation string
			Male                  bool
			Make                  bool
		}
		if readJSON(r, &in) != nil {
			fail(w, 400, "bad JSON")
			return
		}
		c, err := gcAdd(n, in.First, strings.ToLower(in.Kind), strings.ToLower(in.Relation), in.Male)
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		if in.Make {
			vn, err := gcMake(n, c.ID)
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			ok2(w, map[string]any{"contact": c, "vnId": vn})
			return
		}
		ok2(w, map[string]any{"contact": c})
	})
	h("POST /api/v1/actors/{id}/contacts/{cid}/make", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		vn, err := gcMake(n, r.PathValue("cid"))
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok2(w, map[string]any{"vnId": vn})
	})
	// (2.3.6) a person in power they know (a World Registry person) made the full character they already are: the
	// same identity (name, sex, occupation, affiliations, every registry reference); never spawned by this; asked
	// twice: the same character; the dead are never made alive
	h("POST /api/v1/actors/{id}/power-contacts/{actorId}/make", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		vn, err := makePowerContact(n, r.PathValue("actorId"))
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		ok2(w, map[string]any{"vnId": vn, "materialized": true})
	})
	apiFamilyRemove(h, person) // (2.5.3)
	h("DELETE /api/v1/actors/{id}/contacts/{cid}", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		gcMu.Lock()
		gcLoadLocked()
		kept := gcList[:0]
		removed := false
		for _, c := range gcList {
			if c.ID == r.PathValue("cid") && c.Organizer == n.Key && c.VNID == "" {
				removed = true
				continue
			}
			kept = append(kept, c)
		}
		gcList = kept
		gcSaveLocked()
		gcMu.Unlock()
		ok2(w, map[string]any{"removed": removed})
	})
}

// worldChoices (2.2.61): the values the World Registry's forms pick from (organization type, leader, parent,
// jurisdiction, the game's relationship groups and gang models), for searchable dropdowns.
func worldChoices() map[string]any {
	worldEnsure()
	type opt struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	types := []string{"corporation", "private_organization", "community_organization", "advocacy_group", "public_institution", "government", "government_department",
		"political_party", "political_campaign", "political_committee", "street_gang", "criminal_organization", "motorcycle_club", "criminal_syndicate",
		"organized_crime_family", "cartel", "independent_crew", "prison_gang", "player_crew"}
	people := []opt{{ID: "player", Name: playerName() + " (you)"}}
	var orgs []opt
	jur := map[string]bool{"Vice City": true, "Leonida": true, "Leonida Keys": true, "Port Gellhorn": true, "Ambrosia": true, "Grassrivers": true}
	groups := map[string]bool{}
	for _, g := range nativeGangs {
		groups[g.group] = true
	}
	models := map[string]bool{}
	wrMu.Lock()
	for id := range wr.Actors {
		if v, ok := actorViewLocked(id); ok && !v.Dead && v.VN == "" {
			people = append(people, opt{ID: id, Name: v.Name + map[bool]string{true: " · " + v.Occupation, false: ""}[v.Occupation != ""]})
		}
	}
	for id := range wr.Orgs {
		var o WROrg
		if effectiveLocked("organization", id, &o) {
			orgs = append(orgs, opt{ID: id, Name: o.Name})
			if o.Jurisdiction != "" {
				jur[o.Jurisdiction] = true
			}
			for _, g := range o.NativeGroups {
				groups[g] = true
			}
			for _, m := range o.NativeModels {
				models[m] = true
			}
		}
	}
	for _, of := range wr.Offices {
		var e WROffice
		effectiveLocked("government_office", of.ID, &e)
		if e.Jurisdiction != "" {
			jur[e.Jurisdiction] = true
		}
	}
	wrMu.Unlock()
	for _, n := range personas() {
		if n.VNID != "" && !n.Deceased {
			people = append(people, opt{ID: n.VNID, Name: n.Name + map[bool]string{true: " · " + n.Occupation, false: ""}[n.Occupation != ""]})
		}
	}
	loadRuntimeData()
	for _, d := range rtDistricts {
		jur[d.Name] = true
	}
	for _, m := range pedModelNames() { // (2.4.2) every ped model the game has, not only the gang ones
		models[m] = true
	}
	keys := func(m map[string]bool) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	sort.Slice(people, func(i, j int) bool {
		return people[i].ID == "player" || (people[j].ID != "player" && people[i].Name < people[j].Name)
	})
	sort.Slice(orgs, func(i, j int) bool { return orgs[i].Name < orgs[j].Name })
	out := map[string]any{"types": types, "people": people, "organizations": orgs, "jurisdictions": keys(jur), "nativeGroups": keys(groups), "nativeModels": keys(models)}
	for k, v := range worldChoicesMore() {
		out[k] = v
	}
	return out
}

// worldChoicesMore (2.4.2): the rest of the World Registry forms' lists: the kinds of property, owner, access, wealth,
// status and territory (the usual ones and every one in use), the properties (nearest first), the businesses,
// vehicle profiles and districts.
func worldChoicesMore() map[string]any {
	type opt struct {
		ID   string  `json:"id"`
		Name string  `json:"name"`
		X    float64 `json:"x,omitempty"`
		Y    float64 `json:"y,omitempty"`
		Z    float64 `json:"z,omitempty"`
		D    float64 `json:"distanceFt,omitempty"`
		Dist string  `json:"district,omitempty"`
		Aka  string  `json:"aka,omitempty"` // (2.5.0) the other names it's known by (searched too)
	}
	set := func(base ...string) map[string]bool {
		m := map[string]bool{}
		for _, b := range base {
			m[b] = true
		}
		return m
	}
	ptypes := set("commercial", "residential", "industrial", "warehouse", "office", "retail", "hotel", "restaurant", "bar", "nightclub", "gas_station",
		"bank", "hospital", "school", "church", "marina", "airport", "parking", "farm", "mixed_use", "government_office", "police_station", "fire_station",
		"courthouse", "prison", "post_office", "public_library", "public_park", "community_center", "federal_facility", "vacant_lot")
	otypes := set("individual", "family", "corporation", "business", "government", "organization", "player", "unknown")
	wealth := set("poor", "low", "working", "middle", "upper", "wealthy", "institutional")
	status := set("active", "dead", "left")
	tkinds := set("primary", "shared", "contested", "limited", "neutral")
	px, py := 0.0, 0.0
	if s := currentWorld(); s != nil {
		px, py = s.Player.X, s.Player.Y
	}
	var props, biz, vps []opt
	districts := map[string]bool{}
	worldEnsure()
	wrMu.Lock()
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if !effectiveLocked("property", id, &p) {
			continue
		}
		if p.Type != "" {
			ptypes[p.Type] = true
		}
		if p.OwnerType != "" {
			otypes[p.OwnerType] = true
		}
		if p.District != "" {
			districts[p.District] = true
		}
		o := opt{ID: id, Name: p.Name, X: p.X, Y: p.Y, Z: p.Z, Dist: p.District, Aka: strings.Join(p.Aliases, "; ")}
		if (px != 0 || py != 0) && (p.X != 0 || p.Y != 0) {
			o.D = math.Round(math.Hypot(p.X-px, p.Y-py) * 3.28084)
		}
		props = append(props, o)
		for _, b := range p.Businesses {
			biz = append(biz, opt{ID: b.ID, Name: b.Name + " (in " + p.Name + ")", Aka: strings.Join(b.Aliases, "; ")})
		}
	}
	for id := range wr.Actors {
		var a WRActor
		if effectiveLocked("actor", id, &a) {
			if a.WealthTier != "" {
				wealth[a.WealthTier] = true
			}
			if a.Status != "" {
				status[a.Status] = true
			}
		}
	}
	for id := range wr.Orgs {
		var o WROrg
		if effectiveLocked("organization", id, &o) && o.WealthTier != "" {
			wealth[o.WealthTier] = true
		}
	}
	for id, t := range wr.Terrs {
		_ = id
		if t != nil && t.Kind != "" {
			tkinds[t.Kind] = true
		}
	}
	for id, v := range wr.VehProfiles {
		if v != nil {
			vps = append(vps, opt{ID: id, Name: v.Name})
		}
	}
	wrMu.Unlock()
	loadRuntimeData()
	for _, d := range rtDistricts {
		districts[d.Name] = true
	}
	sort.SliceStable(props, func(i, j int) bool {
		di, dj := props[i].D, props[j].D
		if di == 0 {
			di = math.MaxFloat64
		}
		if dj == 0 {
			dj = math.MaxFloat64
		}
		return di < dj
	})
	sort.Slice(biz, func(i, j int) bool { return biz[i].Name < biz[j].Name })
	sort.Slice(vps, func(i, j int) bool { return vps[i].Name < vps[j].Name })
	keys := func(m map[string]bool) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	if props == nil {
		props = []opt{}
	}
	return map[string]any{"propertyTypes": keys(ptypes), "ownerTypes": keys(otypes), "access": []string{"public", "restricted", "authorized_only", "private_residence"},
		"wealthTiers": keys(wealth), "actorStatuses": keys(status), "territoryKinds": keys(tkinds), "properties": props, "businesses": biz,
		"vehicleProfiles": vps, "districts": keys(districts), "conditions": []string{"clean", "dirty", "damaged", "worn"}, "designations": designations}
}

// (2.4.6) The World Registry forms' long lists, searched as the player types instead of sent whole.
var bigChoiceLists = map[string]bool{"people": true, "properties": true, "businesses": true, "nativeModels": true}

var (
	choicesMu sync.Mutex
	choicesAt time.Time
	choicesV  map[string]any
	choicesVr uint64
)

func cachedWorldChoices() map[string]any {
	v := listVer.Load()
	choicesMu.Lock()
	if choicesV != nil && time.Since(choicesAt) < 15*time.Second && choicesVr == v {
		c := choicesV
		choicesMu.Unlock()
		return c
	}
	choicesMu.Unlock()
	c := worldChoices()
	choicesMu.Lock()
	choicesV, choicesAt, choicesVr = c, time.Now(), v
	choicesMu.Unlock()
	return c
}

type choiceItem struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	DistF float64 `json:"distanceFt,omitempty"`
	Aka   string  `json:"aka,omitempty"` // (2.5.0)
}

func choiceItems(v any) []choiceItem {
	b, _ := json.Marshal(v)
	var out []choiceItem
	if json.Unmarshal(b, &out) == nil && (len(out) == 0 || out[0].ID != "") {
		return out
	}
	var ss []string
	if json.Unmarshal(b, &ss) == nil {
		out = out[:0]
		for _, x := range ss {
			out = append(out, choiceItem{ID: x, Name: x})
		}
	}
	return out
}

func searchChoices(src, q string, ids []string, limit int) []choiceItem {
	c := cachedWorldChoices()
	var l []choiceItem
	if src == "owners" {
		l = append(l, choiceItem{ID: "player", Name: "You"})
		for _, x := range choiceItems(c["people"]) {
			if x.ID != "player" {
				l = append(l, x)
			}
		}
		for _, o := range choiceItems(c["organizations"]) {
			l = append(l, choiceItem{ID: o.ID, Name: o.Name + " (organization)"})
		}
	} else {
		l = choiceItems(c[src])
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
		if c := canonicalPropertyIDFast(id); c != id { // (2.5.0) an old record's ID: the property it is now
			want[strings.ToLower(c)] = true
		}
	}
	q = strings.ToLower(strings.TrimSpace(q))
	out := []choiceItem{}
	for _, x := range l {
		hit := false
		switch {
		case len(want) > 0:
			hit = want[strings.ToLower(x.ID)]
		case q == "":
			hit = true
		default:
			hit = strings.Contains(strings.ToLower(x.Name), q) || strings.Contains(strings.ToLower(x.ID), q) || strings.Contains(strings.ToLower(x.Aka), q)
		}
		if hit {
			out = append(out, x)
			if len(out) >= limit && len(want) == 0 {
				break
			}
		}
	}
	return out
}
