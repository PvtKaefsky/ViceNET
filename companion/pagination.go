package main

// (2.4.6) Paged lists for the dashboard: the World Registry's properties and people, and the NPCs page. The search,
// the filters and the sort run here, before the page is cut, on a light summary of each record (kept until a record
// changes); only the records on the page are built in full. A request without paginate=true gets exactly what it
// always got (a whole array), so mods are unaffected.

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

var pageSizes = map[int]bool{25: true, 50: true, 100: true, 200: true}

type pageReq struct {
	Page, Size int
}

// parsePagination: page (from 1) and page size (25, 50, 100 or 200; 50 when not one of those). ok: asked for.
func parsePagination(r *http.Request) (pageReq, bool) {
	q := r.URL.Query()
	if q.Get("paginate") != "true" && q.Get("paginate") != "1" {
		return pageReq{}, false
	}
	p, _ := strconv.Atoi(q.Get("page"))
	sz, _ := strconv.Atoi(q.Get("pageSize"))
	if p < 1 {
		p = 1
	}
	if !pageSizes[sz] {
		sz = 50
	}
	return pageReq{p, sz}, true
}

// paginateResults: the page of n items and what the dashboard shows about it. from, to: the slice to take.
func paginateResults(n int, pr pageReq) (from, to int, meta map[string]any) {
	pages := int(math.Max(1, math.Ceil(float64(n)/float64(pr.Size))))
	if pr.Page > pages {
		pr.Page = pages
	}
	from = (pr.Page - 1) * pr.Size
	to = from + pr.Size
	if from > n {
		from = n
	}
	if to > n {
		to = n
	}
	meta = map[string]any{"page": pr.Page, "pageSize": pr.Size, "total": n, "totalPages": pages, "hasNext": pr.Page < pages, "hasPrevious": pr.Page > 1}
	return
}

var listVer atomic.Uint64

// invalidateListCache: a registry record changed: the summaries are made again on the next paged request.
func invalidateListCache() { listVer.Add(1) }

// ---------------------------------------------------------------- properties

type propSummary struct {
	ID, Name, Type, District, Place, OwnerID, OwnerName, OwnerType, OwnershipSource, Source string
	Designation, Description, Manager                                                       string
	Businesses                                                                              []string
	BizOperating                                                                            bool
	Confirmed                                                                               bool
	Occupants                                                                               int
	X, Y                                                                                    float64
	Created, Acquired                                                                       string
	Value, Rent                                                                             int
	Interior                                                                                bool
	hay                                                                                     string
}

var (
	propSumMu  sync.Mutex
	propSumVer uint64
	propSums   []propSummary
)

// propertyListSummary: every property's summary (its effective record, overrides included), kept until a change.
func propertyListSummary() []propSummary {
	v := listVer.Load()
	propSumMu.Lock()
	if propSums != nil && propSumVer == v {
		out := propSums
		propSumMu.Unlock()
		return out
	}
	propSumMu.Unlock()
	worldEnsure()
	wrMu.Lock()
	out := make([]propSummary, 0, len(wr.Props))
	for _, id := range wrSortedPropIDsLocked() {
		var e WRProperty
		if !effectiveLocked("property", id, &e) {
			continue
		}
		s := propSummary{ID: id, Name: e.Name, Type: e.Type, District: e.District, Place: e.Place, OwnerID: e.OwnerID, OwnerName: ownerWordsLocked(e),
			OwnerType: e.OwnerType, OwnershipSource: e.OwnershipSource, Source: e.Source, Designation: e.Designation, Description: e.DesignationNote,
			Confirmed: e.OwnerConfirmed, Occupants: len(e.OccupantIDs), X: e.X, Y: e.Y, Created: e.CreatedAt, Acquired: e.AcquiredDay, Value: e.EstValue, Interior: e.InteriorID != 0}
		if e.ManagerID != "" {
			s.Manager = ownerNameLocked(e.ManagerID)
		}
		for _, b := range e.Businesses {
			s.Businesses = append(s.Businesses, b.Name)
			s.BizOperating = true
		}
		if e.OwnerID == "player" {
			for _, t := range tenantsLocked(e) {
				s.Rent += rentPerTenant(e, t)
			}
		}
		terms := append([]string{s.Name, s.ID, s.OwnerName, s.OwnerID, s.District, s.Place, s.Manager, s.Designation, s.Description}, s.Businesses...)
		terms = append(terms, e.Aliases...) // (2.5.0) every name it's known by, and its old records' IDs
		for _, b := range e.Businesses {
			terms = append(terms, b.Aliases...)
		}
		for _, a := range aliasIDsOfLocked(id) {
			terms = append(terms, a)
		}
		s.hay = strings.ToLower(strings.Join(terms, " "))
		out = append(out, s)
	}
	wrMu.Unlock()
	propSumMu.Lock()
	propSums, propSumVer = out, v
	propSumMu.Unlock()
	return out
}

var propKindTypes = map[string][]string{
	"residential": {"residence"}, "commercial": {"commercial"}, "government": {"government", "government_building", "police_station", "courthouse", "city_hall"},
	"industrial": {"industrial", "garage"}, "warehouse": {"warehouse"}, "hotel": {"hotel"}, "entertainment": {"nightlife", "entertainment"}, "vacant_land": {"vacant_land"},
}

// paginatedProperties: the search, filters and sort, then the page (full records only for the page).
func paginatedProperties(r *http.Request, pr pageReq) map[string]any {
	q := r.URL.Query()
	all := propertyListSummary()
	// what's outside the registry lock: who works where, and the places with the game's staff positions
	workAt := map[string]bool{}
	for _, e := range activeEmployees() {
		workAt[strings.ToLower(workplaceName(e.WorkName))] = true
	}
	nativeProps := map[string]bool{}
	premMu.Lock()
	for k, p := range premRaw {
		if len(p.Native) > 0 {
			nativeProps[p.PropertyID] = true
			nativeProps["biz:"+k] = true
		}
	}
	premMu.Unlock()
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	kinds := splitList(q.Get("kinds"))
	owner := q.Get("owner") // player | npc | organization
	has := splitList(q.Get("has"))
	designation, district, source := q.Get("designation"), q.Get("district"), q.Get("source")
	s := currentWorld()
	var keep []propSummary
	for _, p := range all {
		if text != "" && !strings.Contains(p.hay, text) {
			continue
		}
		if len(kinds) > 0 {
			hit := false
			for _, k := range kinds {
				for _, t := range append(propKindTypes[k], k) {
					if strings.EqualFold(p.Type, t) || (k == "government" && strings.HasPrefix(p.Type, "gov")) {
						hit = true
					}
				}
			}
			if !hit {
				continue
			}
		}
		switch owner {
		case "player":
			if p.OwnerID != "player" {
				continue
			}
		case "npc":
			if p.OwnerID == "player" || p.OwnerType == "corporation" || p.OwnerType == "business" || p.OwnerType == "government" || p.OwnerType == "organization" {
				continue
			}
		case "organization":
			if !(p.OwnerType == "corporation" || p.OwnerType == "business" || p.OwnerType == "government" || p.OwnerType == "organization") {
				continue
			}
		}
		ok := true
		for _, h := range has {
			switch h {
			case "confirmed":
				ok = ok && p.Confirmed
			case "procedural":
				ok = ok && p.OwnershipSource == "procedural"
			case "occupied":
				ok = ok && (p.Occupants > 0 || p.BizOperating)
			case "vacant":
				ok = ok && p.Occupants == 0 && !p.BizOperating
			case "business":
				ok = ok && p.BizOperating
			case "employees":
				e := workAt[strings.ToLower(workplaceName(p.Name))] || workAt[strings.ToLower(workplaceName(p.Place))]
				for _, b := range p.Businesses {
					e = e || workAt[strings.ToLower(workplaceName(b))]
				}
				ok = ok && e
			case "interior":
				ok = ok && p.Interior
			case "native":
				ok = ok && nativeProps[p.ID]
			}
		}
		if !ok || (designation != "" && !strings.EqualFold(p.Designation, designation)) || (district != "" && !strings.EqualFold(p.District, district)) || (source != "" && !strings.EqualFold(p.Source, source)) {
			continue
		}
		keep = append(keep, p)
	}
	desc := q.Get("dir") == "desc"
	dist := func(p propSummary) float64 {
		if s == nil {
			return 0
		}
		return math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y)
	}
	less := func(a, b propSummary) (bool, bool) { // (less, decided)
		switch q.Get("sort") {
		case "type":
			return a.Type < b.Type, a.Type != b.Type
		case "district":
			return a.District < b.District, a.District != b.District
		case "owner":
			return strings.ToLower(a.OwnerName) < strings.ToLower(b.OwnerName), !strings.EqualFold(a.OwnerName, b.OwnerName)
		case "distance":
			da, db := dist(a), dist(b)
			return da < db, da != db
		case "value":
			return a.Value < b.Value, a.Value != b.Value
		case "rent":
			return a.Rent < b.Rent, a.Rent != b.Rent
		case "acquired":
			return a.Acquired < b.Acquired, a.Acquired != b.Acquired
		case "recent":
			return a.Created < b.Created, a.Created != b.Created
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name), !strings.EqualFold(a.Name, b.Name)
	}
	sort.SliceStable(keep, func(i, j int) bool {
		l, decided := less(keep[i], keep[j])
		if !decided {
			return keep[i].ID < keep[j].ID // a stable second key: nothing jumps between pages
		}
		if desc {
			return !l
		}
		return l
	})
	from, to, meta := paginateResults(len(keep), pr)
	items := make([]map[string]any, 0, to-from)
	worldEnsure()
	wrMu.Lock()
	for _, p := range keep[from:to] {
		if m := effectiveMapLocked("property", p.ID); m != nil {
			if p.Type == "residence" {
				m["typeLabel"] = "Residential"
			}
			m["employees"] = workAt[strings.ToLower(workplaceName(p.Name))]
			m["nativePositions"] = nativeProps[p.ID]
			if s != nil {
				m["distanceFt"] = math.Round(dist(p) * 3.28084)
			}
			items = append(items, m)
		}
	}
	wrMu.Unlock()
	meta["items"] = items
	return meta
}

func splitList(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(strings.ToLower(x)); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// ---------------------------------------------------------------- the registry's people

type actorSummary struct {
	ID, Name, Occupation, Status, Source, Org, VN string
	hay                                           string
}

var (
	actSumMu  sync.Mutex
	actSumVer uint64
	actSums   []actorSummary
)

func worldActorListSummary() []actorSummary {
	v := listVer.Load()
	actSumMu.Lock()
	if actSums != nil && actSumVer == v {
		out := actSums
		actSumMu.Unlock()
		return out
	}
	actSumMu.Unlock()
	worldEnsure()
	wrMu.Lock()
	ids := wrSortedActorIDsLocked()
	out := make([]actorSummary, 0, len(ids))
	for _, id := range ids {
		var e WRActor
		if !effectiveLocked("actor", id, &e) {
			continue
		}
		org := ""
		if o := wr.Orgs[e.OrgID]; o != nil {
			org = o.Name
		}
		s := actorSummary{ID: id, Name: e.Name(), Occupation: e.Occupation, Status: e.Status, Source: e.Source, Org: org, VN: e.ResolvedVN}
		s.hay = strings.ToLower(strings.Join([]string{s.Name, s.ID, s.Occupation, s.Org, s.VN}, " "))
		out = append(out, s)
	}
	wrMu.Unlock()
	actSumMu.Lock()
	actSums, actSumVer = out, v
	actSumMu.Unlock()
	return out
}

func paginatedActors(r *http.Request, pr pageReq) map[string]any {
	q := r.URL.Query()
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	status, source := q.Get("status"), q.Get("source")
	var keep []actorSummary
	for _, a := range worldActorListSummary() {
		if text != "" && !strings.Contains(a.hay, text) {
			continue
		}
		if (status != "" && !strings.EqualFold(a.Status, status)) || (source != "" && !strings.EqualFold(a.Source, source)) {
			continue
		}
		if q.Get("has") == "character" && a.VN == "" {
			continue
		}
		keep = append(keep, a)
	}
	sort.SliceStable(keep, func(i, j int) bool {
		switch q.Get("sort") {
		case "occupation":
			if keep[i].Occupation != keep[j].Occupation {
				return keep[i].Occupation < keep[j].Occupation
			}
		default:
			if !strings.EqualFold(keep[i].Name, keep[j].Name) {
				return strings.ToLower(keep[i].Name) < strings.ToLower(keep[j].Name)
			}
		}
		return keep[i].ID < keep[j].ID
	})
	from, to, meta := paginateResults(len(keep), pr)
	items := make([]map[string]any, 0, to-from)
	worldEnsure()
	wrMu.Lock()
	for _, a := range keep[from:to] {
		if m := effectiveMapLocked("actor", a.ID); m != nil {
			items = append(items, m)
		}
	}
	wrMu.Unlock()
	meta["items"] = items
	return meta
}

// ---------------------------------------------------------------- NPCs

// npcListSummary: the compact rows the NPC list shows (no bios, memories or conversations), with what the filters
// need.
func npcListSummary() []map[string]any {
	s := currentWorld()
	emp, mgr := map[string]bool{}, map[string]bool{}
	for _, e := range activeEmployees() {
		emp[e.Key] = true
		if e.Manager {
			mgr[e.Key] = true
		}
	}
	// owners and officials by ViceNet ID (from the registry)
	bizOwn, propOwn, officials, gang := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	worldEnsure()
	wrMu.Lock()
	vnOf := func(id string) string {
		if strings.HasPrefix(id, "vn-") {
			return id
		}
		if a := wr.Actors[id]; a != nil {
			return a.ResolvedVN
		}
		return ""
	}
	for _, p := range wr.Props {
		if p.AliasOf != "" { // (2.5.0) an old record of a place that's one property now
			continue
		}
		if vn := vnOf(p.OwnerID); vn != "" {
			propOwn[vn] = true
		}
		for _, b := range p.Businesses {
			if vn := vnOf(b.OwnerID); vn != "" {
				bizOwn[vn] = true
			}
		}
	}
	for _, o := range wr.Offices {
		if vn := vnOf(o.HolderID); vn != "" {
			officials[vn] = true
		}
	}
	for _, a := range wr.Affils {
		if a.Kind == "gang" && a.Ended == "" {
			if vn := vnOf(a.ActorID); vn != "" {
				gang[vn] = true
			}
		}
	}
	wrMu.Unlock()
	var out []map[string]any
	for _, n := range allNPCs() {
		if isAnimalModel(n.ModelName) {
			continue
		}
		rel := getRelation(n.Key, "player")
		e, isEmp := employeeByKey(n.Key)
		work := ""
		if isEmp && e.Status == "active" {
			work = e.WorkName
		}
		row := map[string]any{"uuid": n.UUID, "key": n.Key, "name": n.Name, "occupation": n.Occupation, "ped_type": n.PedType,
			"persistent": n.VNID != "", "vn_id": n.VNID, "id": n.ID, "following": n.Following, "guard": n.Guard, "police": n.Police,
			"bio": n.Bio != nil, "male": n.Male, "memories": len(n.Memories), "last_seen": n.LastSeen, "portrait": n.Appearance.Portrait,
			"contact": rel.Contact, "deceased": n.Deceased, "first_seen": n.FirstSeen, "last_talk": n.LastTalk, "affinity": rel.Affinity,
			"workplace": work, "model": n.ModelName,
			"employee": emp[n.Key], "manager": mgr[n.Key], "business_owner": bizOwn[n.VNID], "property_owner": propOwn[n.VNID],
			"official": officials[n.VNID], "gang": gang[n.VNID]}
		if s != nil && n.ID != "" {
			if p, ok := s.ped(n.ID); ok {
				row["distance"], row["state"] = s.distToPlayer(p), pedState(p)
			}
		}
		out = append(out, row)
	}
	return out
}

func rowStr(m map[string]any, k string) string {
	switch v := m[k].(type) {
	case string:
		return v
	case nil:
		return ""
	}
	return ""
}

func rowBool(m map[string]any, k string) bool { b, _ := m[k].(bool); return b }

// npcFilterOK: one of the NPC list's filters.
func npcFilterOK(m map[string]any, f string) bool {
	_, near := m["distance"]
	switch f {
	case "", "all":
		return true
	case "alive":
		return !rowBool(m, "deceased")
	case "deceased":
		return rowBool(m, "deceased")
	case "persistent":
		return rowBool(m, "persistent")
	case "nonpersistent":
		return !rowBool(m, "persistent")
	case "alive_persistent":
		return !rowBool(m, "deceased") && rowBool(m, "persistent")
	case "nearby":
		return near
	case "following", "companions":
		return rowBool(m, "following") || rowBool(m, "guard")
	case "bodyguards":
		return rowBool(m, "guard")
	case "contacts":
		return rowBool(m, "contact")
	case "employees":
		return rowBool(m, "employee")
	case "managers":
		return rowBool(m, "manager")
	case "business_owners":
		return rowBool(m, "business_owner")
	case "property_owners":
		return rowBool(m, "property_owner")
	case "officials":
		return rowBool(m, "official")
	case "police":
		return rowBool(m, "police")
	case "gang":
		return rowBool(m, "gang")
	case "male":
		return rowBool(m, "male")
	case "female":
		return !rowBool(m, "male")
	case "bio":
		return rowBool(m, "bio")
	case "memories":
		n, _ := m["memories"].(int)
		return n > 0
	}
	return true
}

// paginatedNPCs: the NPC list's search (name, first or last name, job, IDs, model, workplace), filters (all of
// them at once), sort, then the page. keysOnly: every match's key (select all matching).
func paginatedNPCs(r *http.Request, pr pageReq) map[string]any {
	q := r.URL.Query()
	text := strings.ToLower(strings.TrimSpace(q.Get("q")))
	filters := splitList(q.Get("f"))
	var keep []map[string]any
	for _, m := range npcListSummary() {
		if text != "" {
			hay := strings.ToLower(strings.Join([]string{rowStr(m, "name"), rowStr(m, "occupation"), rowStr(m, "ped_type"), rowStr(m, "uuid"), rowStr(m, "key"), rowStr(m, "vn_id"), rowStr(m, "id"), rowStr(m, "model"), rowStr(m, "workplace")}, " "))
			if !strings.Contains(hay, text) {
				continue
			}
		}
		ok := true
		for _, f := range filters {
			ok = ok && npcFilterOK(m, f)
		}
		if ok {
			keep = append(keep, m)
		}
	}
	str := func(m map[string]any, k string) string {
		switch v := m[k].(type) {
		case string:
			return v
		}
		if m[k] == nil {
			return ""
		}
		return fmt.Sprint(m[k])
	}
	num := func(m map[string]any, k string) float64 {
		switch v := m[k].(type) {
		case float64:
			return v
		case int:
			return float64(v)
		}
		return 1e18
	}
	desc := q.Get("dir") == "desc"
	sortKey := q.Get("sort")
	sort.SliceStable(keep, func(i, j int) bool {
		a, b := keep[i], keep[j]
		var l, d bool
		switch sortKey {
		case "name":
			l, d = strings.ToLower(str(a, "name")) < strings.ToLower(str(b, "name")), !strings.EqualFold(str(a, "name"), str(b, "name"))
		case "last_seen", "first_met", "last_talk":
			k := map[string]string{"last_seen": "last_seen", "first_met": "first_seen", "last_talk": "last_talk"}[sortKey]
			l, d = str(a, k) > str(b, k), str(a, k) != str(b, k) // newest first
		case "relationship":
			l, d = num(a, "affinity") > num(b, "affinity"), num(a, "affinity") != num(b, "affinity")
		case "occupation":
			l, d = str(a, "occupation") < str(b, "occupation"), str(a, "occupation") != str(b, "occupation")
		case "memories":
			l, d = num(a, "memories") > num(b, "memories"), num(a, "memories") != num(b, "memories")
		default: // distance (nearest first), then persistent, then last seen
			da, db := num(a, "distance"), num(b, "distance")
			if da != db {
				l, d = da < db, true
			} else if rowBool(a, "persistent") != rowBool(b, "persistent") {
				l, d = rowBool(a, "persistent"), true
			} else {
				l, d = str(a, "last_seen") > str(b, "last_seen"), str(a, "last_seen") != str(b, "last_seen")
			}
		}
		if !d {
			return str(a, "key") < str(b, "key")
		}
		if desc {
			return !l
		}
		return l
	})
	if q.Get("keysOnly") == "true" {
		keys := make([]string, 0, len(keep))
		for _, m := range keep {
			keys = append(keys, str(m, "key"))
		}
		return map[string]any{"keys": keys, "total": len(keys)}
	}
	from, to, meta := paginateResults(len(keep), pr)
	meta["items"] = keep[from:to]
	return meta
}
