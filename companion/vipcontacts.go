package main

// (2.2.61) People in business know people in power. A business manager or a property investor had nobody: no
// official, no politician, no property owner to introduce the player to. Now people whose work puts them near
// money (business, property, finance, law, management, owners) personally know a few of the World Registry's
// office holders and property owners: most of them do (8 in 10), anyone else rarely (1 in 8). It's chosen once per
// person and kept. They bring it up when the talk turns to politics, property or introductions, they can bring
// them to a political reception or a property owners' gathering, and the job system can make them real people
// ("rec:<id>") when a hangout brings one in.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

type vipContact struct {
	ActorID string `json:"actorId"` // the World Registry person
	Name    string `json:"name"`
	What    string `json:"what"` // "Mayor of Vice City", "owns the Marina Lofts"
	Kind    string `json:"kind"` // official | owner | landlord | business | manager
	// (2.5.4) why they know each other, and through what (the ownership network)
	Roles               []string `json:"roles,omitempty"`
	OrganizationIDs     []string `json:"organizationIds,omitempty"`
	PropertyIDs         []string `json:"propertyIds,omitempty"`
	BusinessIDs         []string `json:"businessIds,omitempty"`
	RelationshipReasons []string `json:"relationshipReasons,omitempty"`
}

var (
	vipMu     sync.Mutex
	vipLoaded string
	vipOf     map[string][]vipContact // person key -> who they know
)

var vipWorkRe = regexp.MustCompile(`(?i)business|manager|investor|investment|executive|real estate|realtor|property|developer|lawyer|attorney|banker|broker|consult|lobby|owner|entrepreneur|financ|ceo|director|partner|accountant|insurance|politic|campaign|aide|council`)

var vipTalkRe = regexp.MustCompile(`(?i)politic|mayor|governor|senator|council|official|government|city hall|campaign|election|property|properties|landlord|real estate|building|owner|introduc|connect|know anyone|know somebody|meet (someone|people)|contacts?\b|networking|in power|who runs`)

func vipPath() string { return filepath.Join(chainDir(), "vip_contacts.json") }

func vipLoadLocked() {
	if vipLoaded == vipPath() && vipOf != nil {
		return
	}
	vipLoaded, vipOf = vipPath(), map[string][]vipContact{}
	if b, err := os.ReadFile(vipPath()); err == nil {
		_ = json.Unmarshal(b, &vipOf)
	}
}

func vipSaveLocked() {
	b, _ := json.MarshalIndent(vipOf, "", "  ")
	_ = os.MkdirAll(filepath.Dir(vipPath()), 0o755)
	_ = os.WriteFile(vipPath(), b, 0o644)
}

// vipLikely: whether this person's work puts them near people in power.
func vipLikely(n NPC) bool {
	w := n.Occupation
	if n.Bio != nil {
		w += " " + n.Bio.Occupation
	}
	if e, ok := employeeByKey(n.Key); ok && e.Status == "active" && (e.Manager || vipWorkRe.MatchString(e.Role)) {
		return true
	}
	return vipWorkRe.MatchString(w) || (n.Bio != nil && n.Bio.Address != nil && n.Bio.Address.Wealth == "high")
}

// vipContactsOf: who in power they know personally (chosen once, kept; the dead and the gone are left out).
func vipContactsOf(n NPC) []vipContact {
	if n.Key == "" || n.Deceased || !C().WorldRegistry {
		return nil
	}
	vipMu.Lock()
	vipLoadLocked()
	l, done := vipOf[n.Key]
	vipMu.Unlock()
	if !done {
		l = vipChoose(n)
		vipMu.Lock()
		vipOf[n.Key] = l
		vipSaveLocked()
		vipMu.Unlock()
	}
	worldEnsure()
	// (2.3.6) the business they work at, own or manage: its owner and its manager (whoever they are now)
	out := bizContactsOf(n) // (2.5.4) first, and all of them: the business, the landlord's people, the network
	wrMu.Lock()
	defer wrMu.Unlock()
	work := map[string]bool{}
	for _, c := range out {
		work[commercialCanonLocked(c.ActorID)] = true
	}
	for _, c := range l {
		if work[commercialCanonLocked(c.ActorID)] {
			continue
		}
		work[commercialCanonLocked(c.ActorID)] = true
		var a WRActor
		if !effectiveLocked("actor", c.ActorID, &a) || a.Status == "dead" || a.Status == "left" {
			continue
		}
		out = append(out, c)
	}
	return out
}

// vipChoose: the first time: whether they know anyone, and who (by their key, so the same each time).
func vipChoose(n NPC) []vipContact {
	r := hashStr("vip|" + n.Key)
	if vipLikely(n) {
		if r%10 >= 8 {
			return []vipContact{}
		}
	} else if r%8 != 0 {
		return []vipContact{}
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	self := map[string]bool{}
	if n.VNID != "" {
		for _, x := range actorIDsForVNLocked(n.VNID) {
			self[x] = true
		}
	}
	var pool []vipContact
	for _, o := range wr.Offices {
		var e WROffice
		effectiveLocked("government_office", o.ID, &e)
		if e.HolderID == "" || self[e.HolderID] || !strings.HasPrefix(e.HolderID, "wa_") {
			continue
		}
		v, ok := actorViewLocked(e.HolderID)
		if !ok || v.Dead {
			continue
		}
		pool = append(pool, vipContact{ActorID: e.HolderID, Name: v.Name, What: e.Title, Kind: "official"})
	}
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if !effectiveLocked("property", id, &p) || p.OwnerID == "" || self[p.OwnerID] || !strings.HasPrefix(p.OwnerID, "wa_") {
			continue
		}
		if p.OwnerType != "individual" && p.OwnerType != "family" && p.OwnerType != "" {
			continue
		}
		v, ok := actorViewLocked(p.OwnerID)
		if !ok || v.Dead {
			continue
		}
		pool = append(pool, vipContact{ActorID: p.OwnerID, Name: v.Name, What: "owns " + firstNonEmpty(p.Name, p.Place), Kind: "owner"})
	}
	// (2.5.4) the owners of the companies that own buildings are property owners too
	x := commercialIndexLocked()
	var orgs []string
	for id := range x.OrgOwners {
		orgs = append(orgs, id)
	}
	sort.Strings(orgs)
	for _, org := range orgs {
		if len(x.OrgProps[org]) == 0 {
			continue
		}
		for _, o := range x.OrgOwners[org] {
			if self[o.ActorID] || !strings.HasPrefix(o.ActorID, "wa_") {
				continue
			}
			v, ok := actorViewLocked(o.ActorID)
			if !ok || v.Dead {
				continue
			}
			pool = append(pool, vipContact{ActorID: o.ActorID, Name: v.Name, What: fmt.Sprintf("co-owner of %s (%d building%s)", orgNameLocked(org), len(x.OrgProps[org]), map[bool]string{true: "", false: "s"}[len(x.OrgProps[org]) == 1]), Kind: "owner"})
		}
	}
	// (2.5.4) one entry per person: someone who owns fifty buildings is one person to know, not fifty
	{
		uniq := pool[:0]
		at := map[string]bool{}
		for _, c := range pool {
			k := commercialCanonLocked(c.ActorID)
			if !at[k] {
				at[k] = true
				uniq = append(uniq, c)
			}
		}
		pool = uniq
	}
	if len(pool) == 0 {
		return []vipContact{}
	}
	want := 1 + int(r>>4)%3 // 1 to 3
	out := []vipContact{}
	seen := map[string]bool{}
	for i := 0; i < len(pool) && len(out) < want; i++ {
		c := pool[int((r>>8)+uint32(i)*2654435761)%len(pool)]
		if seen[c.ActorID] {
			continue
		}
		seen[c.ActorID] = true
		out = append(out, c)
	}
	return out
}

// vipText: the list for a prompt ("Mayor of Vice City Ana Ruiz (rec:wa_12)").
func vipText(l []vipContact, withIDs bool) string {
	var parts []string
	for _, c := range l {
		s := c.Name + ", " + c.What
		if withIDs {
			s += " (rec:" + c.ActorID + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; ")
}

// vipNote: their own prompt, when the player's words turn to politics, property or introductions.
func vipNote(n NPC, said string) []string {
	if said == "" || !vipTalkRe.MatchString(said) {
		return nil
	}
	l := vipContactsOf(n)
	if len(l) == 0 {
		return nil
	}
	only := "Only these: nobody else in power knows you."
	if len(colleaguesOf(n.VNID)) > 0 { // (2.2.65)
		only = "Apart from the people you know in your own organization, only these."
	}
	return []string{fmt.Sprintf("[PEOPLE IN POWER YOU KNOW PERSONALLY] %s. You know them through your work; you can say so, offer to introduce %s (an outing: a political reception, a property owners' gathering, a dinner), or keep it to yourself. %s", vipText(l, false), playerName(), only)}
}

// vipHangoutText: for a hangout's prompt: the people in power the organiser can bring (as rec: references).
func vipHangoutText(g NPC) string {
	l := vipContactsOf(g)
	if len(l) == 0 {
		return ""
	}
	return "- PEOPLE IN POWER " + strings.ToUpper(g.Name) + " KNOWS PERSONALLY (bring one or two in with their rec: id as a participant): " + vipText(l, true) + ".\n"
}
