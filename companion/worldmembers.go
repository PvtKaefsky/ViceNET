package main

// (2.2.65) Belonging, and who you know through it.
//
//  1. The people the game itself puts in a gang or a police department are members of it in the World Registry: a
//     kept membership, not only one worked out while they were alive (a dead San 4 San member's World tab was
//     empty). Added when they're kept (persistNPC) and checked every minute (syncNativeMembers); one the player or
//     a mod ended isn't put back; death ends it, being revived opens it again.
//  2. Anyone in an organization knows people in it by name and by what they do: at least 10, or everyone when
//     there are fewer. Government people know people across the government, party people their party's, police
//     officers their department's (then other departments'), a gang's members each other (and always their leader).
//     It's mutual, picked by a fixed rule (the same place in the organization first), kept (colleagues.json), and
//     knowing is all it is: no affinity, no familiarity, no memories, no AI call.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const colleaguesMin = 10 // everyone knows at least this many of their organization (all of them when it's smaller)
const colleaguesShown = 12

// ---------------------------------------------------------------- police departments

type policeDept struct{ id, name, parentKind, place string }

// policeDepts: by the area code in the game's police ped models (s_m_x_<code>_police...): the towns and counties of the
// game's own map, with the department's name where the map gives one. Any other officer is in the VCPD, which is what
// the game's COP group is.
var policeDepts = map[string]policeDept{
	"vb": {"dept_police_vice_beach", "Vice Beach Police Department", "city", "Vice Beach"},
	"ha": {"dept_police_hamlet", "Hamlet Police Department", "town", "Hamlet"},
	"lc": {"dept_police_leonard_county", "Leonard County Sheriff's Office", "county", "Leonard County"},
	"vd": {"dept_police_vice_dale_county", "Vice-Dale County Police", "county", "Vice-Dale County"},
	"ws": {"dept_police_waning_sands", "Waning Sands Police Department", "town", "Waning Sands"},
	"ab": {"dept_police_ambrosia", "Ambrosia Police Department", "town", "Ambrosia"},
	"bv": {"dept_police_belville", "Belville Police", "town", "Belville"},
	"ca": {"dept_police_capri", "Capri Police", "town", "Capri"},
	"wb": {"dept_police_watson_bay", "Watson Bay Police Department", "town", "Watson Bay"},
	"pg": {"dept_police_port_gellhorn", "Port Gellhorn Police Department", "town", "Port Gellhorn"},
	"kl": {"dept_police_key_lento", "Key Lento Police", "town", "Key Lento"},
	"kc": {"dept_police_kelly_county", "Kelly County Police", "county", "Kelly County"},
	"mc": {"dept_police_mariana_county", "Mariana County Police", "county", "Mariana County"},
	"lx": {"dept_police_lummox_county", "Lummox County Police", "county", "Lummox County"},
}

var policeModelRe = regexp.MustCompile(`^s_[mf]_[a-z]_([a-z]{2})_(police|sheriff)`)

func isPoliceOrg(id string) bool {
	return id == "dept_vc_police" || strings.HasPrefix(id, "dept_police_")
}

// npcPoliceOrg: the department an officer is in ("" not police). The game flags its paramedics as police too:
// only a police ped model counts, or, with no model known, an officer by occupation.
func npcPoliceOrg(n NPC) string {
	m := strings.ToLower(n.ModelName)
	if x := policeModelRe.FindStringSubmatch(m); x != nil {
		if d, ok := policeDepts[x[1]]; ok {
			return d.id
		}
		return "dept_vc_police"
	}
	if m == "" && n.Police && strings.Contains(strings.ToLower(n.Occupation), "police") {
		return "dept_vc_police"
	}
	return ""
}

// ensurePoliceOrgLocked: the department's organization, made the first time one of its officers is met.
func ensurePoliceOrgLocked(id string) bool {
	if wr.Orgs[id] != nil {
		return true
	}
	for _, d := range policeDepts {
		if d.id != id {
			continue
		}
		wr.Orgs[id] = &WROrg{ID: id, Name: d.name, Type: "government_department", ParentID: localGovLocked(d.parentKind, d.place), Jurisdiction: d.place,
			WealthTier: "institutional", Source: "core", Roles: map[string]string{}, Publicly: true, LeaderSource: "core", Description: d.place + "'s police"}
		return true
	}
	return false
}

// nativeMembership: the organization the game itself puts someone in (org "" none), how, and as what.
func nativeMembership(n NPC) (org, kind, role string) {
	if g := npcGang(n); g != "" {
		return g, "gang", gangRoleOfModel(n.ModelName)
	}
	if d := npcPoliceOrg(n); d != "" {
		return d, "employer", policeRole(n)
	}
	return "", "", ""
}

func policeRole(n NPC) string {
	m := strings.ToLower(n.ModelName)
	switch {
	case strings.Contains(m, "dispatch"):
		return "police dispatcher"
	case strings.Contains(m, "airport"):
		return "airport police officer"
	case strings.Contains(m, "policeboat"):
		return "marine unit officer"
	case strings.Contains(m, "policebike"):
		return "motorcycle officer"
	case strings.Contains(m, "policebeach"):
		return "beach patrol officer"
	case strings.Contains(m, "sheriff"):
		return "deputy"
	}
	return "police officer"
}

// syncNativeMembers: everyone ViceNet keeps whom the game puts in a gang or a police department has their
// membership (all at once: one save, whatever the number). only: just this ViceNet person ("" everyone).
func syncNativeMembers(only string) int {
	if !C().WorldRegistry {
		return 0
	}
	worldEnsure()
	ps := personas()
	type ev struct{ org, actor, role string }
	var joined []ev
	wrMu.Lock()
	mine := map[string][]*WRAffiliation{} // person -> their memberships, ended ones too
	for _, a := range wr.Affils {
		if strings.HasPrefix(a.ActorID, "vn-") {
			mine[a.ActorID] = append(mine[a.ActorID], a)
		}
	}
	changed := false
	for _, n := range ps {
		if n.VNID == "" || n.Deceased || (only != "" && n.VNID != only) {
			continue
		}
		org, kind, role := nativeMembership(n)
		if org == "" {
			continue
		}
		if kind == "employer" && !ensurePoliceOrgLocked(org) {
			continue
		}
		if wr.Orgs[org] == nil {
			continue
		}
		var live, died, ended *WRAffiliation
		for _, a := range mine[n.VNID] {
			switch {
			case a.OrgID == org && a.Ended == "":
				live = a
			case a.OrgID == org && (a.EndedWhy == "died" || a.EndedWhy == "cleared"):
				died = a
			case a.OrgID == org && a.EndedWhy == "":
				ended = a
			case a.Ended == "" && a.Source == "native_game" && a.Kind == kind: // the game moved them to another one
				a.Ended, a.EndedWhy = wrNow(), "moved"
				changed = true
			}
		}
		switch {
		case live != nil || ended != nil: // in it, or taken out of it by hand
			continue
		case died != nil: // they were revived, or are kept again
			died.Ended, died.EndedWhy = "", ""
			changed = true
			continue
		}
		since := wrNow()
		if !n.PersistedAt.IsZero() {
			since = n.PersistedAt.UTC().Format(time.RFC3339)
		}
		id := wrNewIDLocked("aff")
		wr.Affils[id] = &WRAffiliation{ID: id, ActorID: n.VNID, OrgID: org, Kind: kind, Role: role, Since: since, Source: "native_game"}
		joined = append(joined, ev{org, n.VNID, role})
		changed = true
	}
	if changed {
		saveWorldLocked()
	}
	wrMu.Unlock()
	if len(joined) > 0 {
		docWrite("world", fmt.Sprintf("%d people the game puts in a gang or a police department are members of it in Organizations now", len(joined)))
	}
	if len(joined) <= 3 { // someone just met; a whole save's worth put in at once isn't 200 events
		for _, e := range joined {
			go worldEvent("organization.member_joined", map[string]any{"organizationId": e.org, "actorId": e.actor, "role": e.role, "source": "native_game"}, "")
		}
	}
	return len(joined)
}

// formerAffiliations: what someone was in until they left or died (the World tab, mods). For someone who died
// before memberships were kept, the gang or department the game had them in.
func formerAffiliationsLocked(ids map[string]bool, n *NPC) []WRAffiliation {
	out := []WRAffiliation{}
	live := map[string]bool{}
	last := map[string]WRAffiliation{}
	for _, a := range wr.Affils {
		if !ids[a.ActorID] {
			continue
		}
		if a.Ended == "" {
			live[a.OrgID] = true
		} else if x, ok := last[a.OrgID]; !ok || a.Ended > x.Ended {
			last[a.OrgID] = *a
		}
	}
	if n != nil && n.Deceased {
		if org, kind, role := nativeMembership(*n); org != "" && !live[org] {
			if _, ok := last[org]; !ok {
				e := WRAffiliation{ID: "native:" + n.VNID + ":" + org, ActorID: firstNonEmpty(n.VNID, n.Key), OrgID: org, Kind: kind, Role: role, Source: "native_game", EndedWhy: "died"}
				if !n.DiedAt.IsZero() {
					e.Ended = n.DiedAt.UTC().Format(time.RFC3339)
				}
				last[org] = e
			}
		}
	}
	for org, a := range last {
		if !live[org] {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OrgID < out[j].OrgID })
	return out
}

// wrPerson: someone for the registry's own pages: as everywhere, else from their record (the dead were nobody).
func wrPerson(id string) (NPC, bool) {
	if n, ok := recordOf(id); ok {
		return n, true
	}
	return apiPerson(id)
}

// recordOf: anyone ViceNet has a record of by ViceNet ID, UUID, key or entity: the dead and the not kept too.
func recordOf(id string) (NPC, bool) {
	id = strings.TrimSpace(id)
	if id == "" || id == "player" {
		return NPC{}, false
	}
	npcMu.Lock()
	defer npcMu.Unlock()
	if n := npcs["vn:"+strings.TrimPrefix(id, "vn:")]; n != nil {
		return *n, true
	}
	for _, n := range npcs {
		if n.Key == id || (n.VNID != "" && n.VNID == id) || (n.UUID != "" && n.UUID == id) || (n.ID != "" && n.ID == id) {
			return *n, true
		}
	}
	return NPC{}, false
}

// ---------------------------------------------------------------- who knows whom

// colPerson: someone in at least one organization.
type colPerson struct {
	ID    string `json:"actorId"`
	VN    string `json:"vnId,omitempty"`
	Name  string `json:"name"`
	Title string `json:"role"`
	Org   string `json:"organization"`
	OrgID string `json:"organizationId"`
}

type colPool struct {
	id      string
	members map[string]colPerson // who's in it, as what in it
	tier    func(a, b colPerson) int
}

// colIndex: who knows whom through their organizations. Built, then only read (names are checked on every line,
// from places that hold other locks).
type colIndex struct {
	chain string
	save  string // the save chain's name
	at    time.Time
	know  map[string][]colPerson     // the living, nearest first
	edges map[string]map[string]bool // everyone, the dead too: you still know who they were
	alias map[string]string          // a registry person's wa_ ID -> their ViceNet ID
}

var (
	colNow   atomic.Pointer[colIndex]
	colMu    sync.Mutex  // one build at a time
	colDirty atomic.Bool // the registry was saved since
)

func colleaguesFile() string { return filepath.Join(chainDir(), "colleagues.json") }

// colleagueIndex: the index, rebuilt when the registry changed (not more than every 5 s). Not with wrMu or npcMu held.
func colleagueIndex() *colIndex {
	x := colNow.Load()
	if x != nil && x.chain == chainDir() && (!colDirty.Load() || time.Since(x.at) < 5*time.Second) {
		return x
	}
	return buildColleagues()
}

func pairHash(a, b string) uint32 {
	if a > b {
		a, b = b, a
	}
	return hashStr("colleagues|" + a + "|" + b)
}

func buildColleagues() *colIndex {
	colMu.Lock()
	defer colMu.Unlock()
	worldEnsure()
	colDirty.Store(false)
	people := map[string]NPC{}
	for _, n := range personasAll() {
		people[n.VNID] = n
	}
	x := &colIndex{chain: chainDir(), save: C().SaveChain, at: time.Now(), know: map[string][]colPerson{}, edges: map[string]map[string]bool{}, alias: map[string]string{}}
	pools := colPools(x, people)

	kept := map[string][]string{}
	if b, err := os.ReadFile(colleaguesFile()); err == nil {
		_ = json.Unmarshal(b, &kept)
	}
	link := func(a, b string) {
		for _, p := range [][2]string{{a, b}, {b, a}} {
			if x.edges[p[0]] == nil {
				x.edges[p[0]] = map[string]bool{}
			}
			x.edges[p[0]][p[1]] = true
		}
	}
	canon := func(id string) string { return firstNonEmpty(x.alias[id], id) }
	for a, l := range kept {
		for _, b := range l {
			if a, b := canon(a), canon(b); a != b {
				link(a, b)
			}
		}
	}
	for _, p := range pools {
		ids := make([]string, 0, len(p.members))
		for id := range p.members {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		want := min(colleaguesMin, len(ids)-1)
		for _, a := range ids {
			have := 0
			var c []string
			for _, b := range ids {
				if b == a {
					continue
				}
				if x.edges[a][b] {
					have++
				} else {
					c = append(c, b)
				}
			}
			if have >= want {
				continue
			}
			sortColleagues(p, a, c)
			for _, b := range c[:want-have] {
				link(a, b)
			}
		}
		for _, a := range ids { // the living ones they know here, nearest first
			var l []string
			for _, b := range ids {
				if a != b && x.edges[a][b] {
					l = append(l, b)
				}
			}
			sortColleagues(p, a, l)
			for _, b := range l {
				dup := false
				for _, y := range x.know[a] {
					dup = dup || y.ID == b
				}
				if !dup {
					x.know[a] = append(x.know[a], p.members[b])
				}
			}
		}
	}
	// (2.5.4) the ownership network: co-owners, landlords' people and their tenants' leaders, officials and fellow
	// investors. Every pair, both ways (no colleaguesMin limit), across organizations; kept in colleagues.json like
	// the rest (they still know each other after a sale), shown as current only while it is
	for _, ce := range commercialColleagueEdges() {
		a, b := canon(strings.TrimPrefix(ce.From, "vn:")), canon(firstNonEmpty(ce.Other.VN, ce.Other.ID))
		if a == "" || b == "" || a == b {
			continue
		}
		link(a, b)
		dup := false
		for _, y := range x.know[a] {
			dup = dup || canon(firstNonEmpty(y.VN, y.ID)) == b
		}
		if !dup {
			x.know[a] = append(x.know[a], ce.Other)
		}
	}
	out := map[string][]string{}
	for a, m := range x.edges {
		for b := range m {
			if a < b { // each pair once
				out[a] = append(out[a], b)
			}
		}
		sort.Strings(out[a])
	}
	if b, err := json.Marshal(out); err == nil {
		if old, _ := os.ReadFile(colleaguesFile()); string(old) != string(b) {
			_ = os.MkdirAll(chainDir(), 0o755)
			tmp := colleaguesFile() + ".tmp"
			if os.WriteFile(tmp, b, 0o644) == nil {
				_ = os.Rename(tmp, colleaguesFile())
			}
		}
	}
	colNow.Store(x)
	return x
}

func sortColleagues(p colPool, a string, l []string) {
	pa := p.members[a]
	type k struct {
		id string
		t  int
		h  uint32
	}
	ks := make([]k, len(l))
	for i, b := range l {
		ks[i] = k{b, p.tier(pa, p.members[b]), pairHash(a, b)}
	}
	sort.Slice(ks, func(i, j int) bool {
		if ks[i].t != ks[j].t {
			return ks[i].t < ks[j].t
		}
		if ks[i].h != ks[j].h {
			return ks[i].h < ks[j].h
		}
		return ks[i].id < ks[j].id
	})
	for i := range ks {
		l[i] = ks[i].id
	}
}

// colPools: the circles people know each other in: the government as a whole, the police, and every other
// organization (parties, gangs, companies, crews) on its own. Only the living.
func colPools(x *colIndex, people map[string]NPC) []colPool {
	wrMu.Lock()
	defer wrMu.Unlock()
	names := map[string]ActorView{}
	for id := range wr.Actors {
		var e WRActor
		if !effectiveLocked("actor", id, &e) || e.Status == "dead" || e.Status == "left" {
			continue
		}
		if _, kept := people[e.ResolvedVN]; kept && e.ResolvedVN != "" {
			x.alias[id] = e.ResolvedVN
			continue
		}
		names[id] = ActorView{ID: id, Name: e.Name(), Occupation: e.Occupation}
	}
	district := map[string]string{}
	for vn, n := range people {
		if n.Deceased || n.Name == "" {
			continue
		}
		names[vn] = ActorView{ID: vn, VN: vn, Name: n.Name, Occupation: n.Occupation}
	}
	orgs := map[string]WROrg{}
	for id := range wr.Orgs {
		var o WROrg
		if effectiveLocked("organization", id, &o) {
			orgs[id] = o
		}
	}
	by := map[string]*colPool{}
	add := func(pool, actor, org, title string, strong bool) {
		id := firstNonEmpty(x.alias[actor], actor)
		v, ok := names[id]
		if !ok || actor == "player" {
			return
		}
		p := by[pool]
		if p == nil {
			p = &colPool{id: pool, members: map[string]colPerson{}}
			by[pool] = p
		}
		if _, has := p.members[id]; has && !strong {
			return
		}
		p.members[id] = colPerson{ID: id, VN: v.VN, Name: v.Name, Title: title, Org: orgs[org].Name, OrgID: org}
	}
	poolOf := func(o WROrg) string {
		switch {
		case isPoliceOrg(o.ID):
			return "police"
		case govEmployerRe.MatchString(o.ID) || strings.HasPrefix(o.Type, "government"):
			return "government"
		}
		return o.ID
	}
	affIDs := make([]string, 0, len(wr.Affils))
	for id := range wr.Affils {
		affIDs = append(affIDs, id)
	}
	sort.Strings(affIDs)
	for _, id := range affIDs {
		var a WRAffiliation
		if !effectiveLocked("affiliation", id, &a) || a.Ended != "" {
			continue
		}
		if o, ok := orgs[a.OrgID]; ok {
			t := a.Role
			if t == "" {
				t = "member"
			}
			add(poolOf(o), a.ActorID, o.ID, t, false)
		}
	}
	for id, o := range orgs {
		if o.LeaderID != "" {
			add(poolOf(o), o.LeaderID, id, "leader", false)
		}
	}
	offIDs := make([]string, 0, len(wr.Offices))
	for id := range wr.Offices {
		offIDs = append(offIDs, id)
	}
	sort.Strings(offIDs)
	for _, id := range offIDs { // an office says best what they are
		var e WROffice
		if !effectiveLocked("government_office", id, &e) || e.HolderID == "" {
			continue
		}
		if o, ok := orgs[e.OrgID]; ok {
			add(poolOf(o), e.HolderID, o.ID, e.Title, true)
			if e.Kind == "party" { // a party's chair deals with the people in government
				add("government", e.HolderID, o.ID, e.Title, false)
			}
		}
	}
	parent := func(id string) string { return orgs[id].ParentID }
	leader := func(c colPerson) bool {
		return firstNonEmpty(x.alias[orgs[c.OrgID].LeaderID], orgs[c.OrgID].LeaderID) == c.ID
	}
	var out []colPool
	for _, p := range by {
		switch p.id {
		case "government":
			p.tier = func(a, b colPerson) int {
				pa, pb := parent(a.OrgID), parent(b.OrgID)
				switch {
				case a.OrgID == b.OrgID:
					return 0
				case pa == b.OrgID || pb == a.OrgID || (pa != "" && pa == pb):
					return 1
				case orgs[a.OrgID].Jurisdiction != "" && orgs[a.OrgID].Jurisdiction == orgs[b.OrgID].Jurisdiction:
					return 2
				}
				return 3
			}
		case "police":
			p.tier = func(a, b colPerson) int {
				if a.OrgID == b.OrgID {
					return 0
				}
				return 1
			}
		default:
			for id := range p.members {
				if n, ok := people[id]; ok && (n.LastPos[0] != 0 || n.LastPos[1] != 0) {
					district[id] = districtAt(n.LastPos[0], n.LastPos[1])
				}
			}
			p.tier = func(a, b colPerson) int {
				switch {
				case leader(a) || leader(b): // everyone knows who leads
					return 0
				case district[a.ID] != "" && district[a.ID] == district[b.ID]:
					return 1
				}
				return 2
			}
		}
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { // the government first, then the police, then the rest
		r := func(s string) int {
			return map[string]int{"government": 0, "police": 1}[s] + map[bool]int{true: 0, false: 2}[s == "government" || s == "police"]
		}
		if r(out[i].id) != r(out[j].id) {
			return r(out[i].id) < r(out[j].id)
		}
		return out[i].id < out[j].id
	})
	return out
}

// colleaguesOf: the living people someone knows through their organizations.
func colleaguesOf(ref string) []colPerson {
	if ref == "" || !C().WorldRegistry {
		return nil
	}
	x := colleagueIndex()
	return x.know[firstNonEmpty(x.alias[ref], ref)]
}

// knowThroughOrg: two people know each other through an organization. Takes no lock and builds nothing: it's asked
// for every name in every line.
func knowThroughOrg(a, b string) bool {
	x := colNow.Load()
	if x == nil || !strings.HasPrefix(a, "vn:") || !strings.HasPrefix(b, "vn:") {
		return false
	}
	return x.edges[a[3:]][b[3:]] && x.save == C().SaveChain
}

// ---------------------------------------------------------------- in their own words

var colleagueTopicRe = regexp.MustCompile(`(?i)\b(work(ing|ed)? (with|for|under|there|together)|(run|roll|ride|hang) with|colleagues?|co-?workers?|your (people|crew|boys|guys|homies|team|boss|department|precinct|station|office|unit|partner|captain|chief|chair|set|members?)|who else|anyone else|know (any|every|some)(one|body)|who (do|does|did|d'you) (you|you guys|y'all) (know|work|run|roll|answer)|who('s| is| are) (in|with|on) (your|the)|names?|police|cops?|officers?|precinct|dispatch\w*|sheriff|vcpd)\b`)

// colleagueNote: when the player's words turn to it, the people they know in it, by name and by what they do.
// Nothing otherwise, so an ordinary line's prompt is no longer than before.
func colleagueNote(n NPC, said string) string {
	if n.VNID == "" || said == "" {
		return ""
	}
	l := colleaguesOf(n.VNID)
	if len(l) == 0 {
		return ""
	}
	asked := colleagueTopicRe.MatchString(said) || politicsRe.MatchString(said) || gangTopicRe.MatchString(said)
	var named, rest []colPerson // someone they were just asked about comes first, and is enough by itself
	for _, c := range l {
		if nameIn(said, c.Name) || (strings.Contains(c.Name, " ") && len(strings.Fields(c.Name)[0]) > 2 && nameIn(said, strings.Fields(c.Name)[0])) {
			named = append(named, c)
		} else {
			rest = append(rest, c)
		}
	}
	if !asked && len(named) == 0 {
		return ""
	}
	if asked {
		named = append(named, rest...)
	}
	if len(named) > colleaguesShown {
		named = named[:colleaguesShown]
	}
	return "[PEOPLE YOU KNOW IN IT] " + colleagueText(named) + ". You know them by name and what they do, through it (your organization, your business or your buildings): that alone doesn't make them friends. " +
		"Name only these (or people you know otherwise) when asked who you know in it; never make a name up."
}

// colleagueText: "Tuan Park (Director, Vice City Planning Department); ..." with people of the same organization
// and role together, so a gang's ten members cost ten names.
func colleagueText(l []colPerson) string {
	var order []string
	by := map[string][]string{}
	for _, c := range l {
		k := c.Title
		if strings.EqualFold(k, "member") || k == "" {
			k = c.Org
		} else if isPoliceOrg(c.OrgID) {
			k += ", " + c.Org
		}
		if by[k] == nil {
			order = append(order, k)
		}
		by[k] = append(by[k], c.Name)
	}
	var out []string
	for _, k := range order {
		out = append(out, strings.Join(by[k], ", ")+" ("+k+")")
	}
	return strings.Join(out, "; ")
}
