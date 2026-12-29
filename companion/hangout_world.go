package main

// (2.2.58) Hangouts with the organiser's real life: a template is offered only when the organiser has what it
// needs (family for "Meet the family", coworkers for after-work drinks, a host with a place for a house party,
// their organization for a clubhouse, a partner for a double date, a real birthday for a birthday), the people are
// the ones they really know (friends, family, coworkers, their organization's people, people from earlier
// hangouts) before anyone new, and registered properties can be the venue when they're public or the host
// really has them (a private home only for its own people's invitation).

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"sync"
)

// hangoutReq: what a template needs of its organiser.
type hangoutReq struct {
	Family, Coworkers, Host, Org, Political, Partner, Birthday, Business bool
	MinFriends                                                           int
	Wealth                                                               bool   // a wealthier circle (upscale places)
	NewPeople                                                            bool   // may bring in someone new if nobody fits
	MinLevel                                                             string // how well the organiser must know the player (relationLevel)
	Romance                                                              string // (2.2.66) what they and the player have to be to each other (hearts_dates.go)
}

var hangoutReqs = map[string]hangoutReq{
	"meet_the_family":            {Family: true, MinLevel: "friend"},
	"house_party":                {Host: true, MinFriends: 1, NewPeople: true, MinLevel: "friend"},
	"poolside_afternoon":         {NewPeople: true, MinLevel: "friend"},
	"upscale_dinner":             {Wealth: true, MinFriends: 1, MinLevel: "acquaintance"},
	"business_networking_dinner": {Business: true, NewPeople: true, MinLevel: "acquaintance"},
	"after_work_drinks":          {Coworkers: true, MinLevel: "acquaintance"},
	"meet_my_friends":            {MinFriends: 2, MinLevel: "acquaintance"},
	"property_owner_gathering":   {Host: true, NewPeople: true, MinLevel: "friend"},
	"political_reception":        {Political: true, MinLevel: "acquaintance"},
	"clubhouse_hangout":          {Org: true, MinLevel: "friend"},
	"double_date":                {Partner: true},
	"shopping_and_lunch":         {MinLevel: "acquaintance"},
	"birthday_party":             {Birthday: true, MinFriends: 1, MinLevel: "friend"},
	"beach_with_friends":         {MinFriends: 2, MinLevel: "acquaintance"},
	"social_circle_intro":        {MinFriends: 2, NewPeople: true, MinLevel: "friend"},
}

// hangoutGroup (2.2.61): outings about meeting people (friends, connections, family, coworkers) bring several,
// not one: how many people besides the organiser, at least and at most. Kiara's networking dinner had one guest.
var hangoutGroup = map[string][2]int{
	"meet_the_family": {2, 4}, "house_party": {3, 5}, "business_networking_dinner": {2, 5}, "after_work_drinks": {2, 4},
	"meet_my_friends": {2, 5}, "property_owner_gathering": {2, 5}, "political_reception": {2, 5}, "clubhouse_hangout": {2, 5},
	"birthday_party": {2, 5}, "beach_with_friends": {2, 4}, "social_circle_intro": {2, 5}, "poolside_afternoon": {2, 4},
}

// hangoutGroupKind: what kind of people fill an outing's group when the organiser's real ones run short.
func hangoutGroupKind(id string) string {
	r := hangoutReqs[id]
	switch {
	case r.Family:
		return "family"
	case r.Coworkers:
		return "coworker"
	case r.Business, r.Political, id == "property_owner_gathering":
		return "business"
	}
	return "friend"
}

// hangoutGroupSize: how many to bring this time (mostly 2 to 4, sometimes the top of the range).
func hangoutGroupSize(id string) int {
	g, ok := hangoutGroup[id]
	if !ok {
		return 0
	}
	n := g[0] + rand.Intn(g[1]-g[0]+1)
	if n > 4 && rand.Intn(3) > 0 {
		n = 4
	}
	return n
}

// hgCircle: the organiser's real people and places.
type hgCircle struct {
	Friends, Family, Coworkers, OrgPeople, Previous []string // keys
	Partner                                         string   // the organiser's partner (Vice Hearts), or ""
	Business                                        []string // people in business they know (keys)
	Hosts                                           map[string][]string
	Political                                       bool
	Wealthy                                         bool
	Birthday                                        string // whose birthday it is today (the organiser or a friend)
}

// hangoutCircle: who the organiser really has (never under another lock).
func hangoutCircle(g NPC) hgCircle {
	c := hgCircle{Hosts: map[string][]string{}}
	seen := map[string]bool{g.Key: true, "player": true}
	add := func(l *[]string, k string) {
		if k != "" && !seen[k+"|"+fmt.Sprint(l)] {
			seen[k+"|"+fmt.Sprint(l)] = true
			*l = append(*l, k)
		}
	}
	alive := func(k string) (NPC, bool) {
		n, ok := personaByKey(k)
		return n, ok && !n.Deceased && n.VNID != ""
	}
	for _, b := range bondsOf(g.Key) {
		if _, ok := alive(b.B); !ok {
			continue
		}
		switch b.Kind {
		case "spouse", "partner", "parent", "child", "sibling", "family":
			add(&c.Family, b.B)
		case "friend":
			add(&c.Friends, b.B)
		case "coworker":
			add(&c.Coworkers, b.B)
		}
	}
	for _, r := range allRelations() {
		other := ""
		switch {
		case r.A == g.Key:
			other = r.B
		case r.B == g.Key:
			other = r.A
		}
		if other == "" || other == "player" {
			continue
		}
		if _, ok := alive(other); !ok {
			continue
		}
		switch relationLevel(r) {
		case "friend", "close friend", "confidant", "partner":
			add(&c.Friends, other)
		}
	}
	if e, ok := employeeByKey(g.Key); ok && e.Status == "active" {
		for _, x := range activeEmployees() {
			if x.Key != g.Key && strings.EqualFold(x.WorkName, e.WorkName) {
				if _, ok := alive(x.Key); ok {
					add(&c.Coworkers, x.Key)
				}
			}
		}
	}
	for _, k := range sameWorkplace(g) { // (2.2.59) the people ViceNet keeps who work at the same place
		add(&c.Coworkers, k)
	}
	playerPartner := false
	for _, p := range romPartners(g.Key) { // (2.2.66) from the bonds
		if o := p.Other(g.Key); o == "player" {
			playerPartner = true
		} else if c.Partner == "" {
			c.Partner = o
		}
	}
	if playerPartner {
		c.Partner = "player"
	}
	// people from their earlier hangouts with the player
	for _, q := range allQuests() {
		if q.Hangout != nil && q.Hangout.Organizer == g.Key && q.Status == QCompleted {
			for _, k := range q.Hangout.Participants {
				if _, ok := alive(k); ok {
					add(&c.Previous, k)
				}
			}
		}
	}
	// their organization's people (members they'd know: the same organization, not every member of a gang)
	if g.VNID != "" {
		worldEnsure()
		wrMu.Lock()
		ids := map[string]bool{}
		for _, x := range actorIDsForVNLocked(g.VNID) {
			ids[x] = true
		}
		for _, a := range affiliationsOfLocked(ids, &g) {
			o := wr.Orgs[a.OrgID]
			if o == nil {
				continue
			}
			if o.Type == "political_party" || o.Type == "political_campaign" || (strings.HasPrefix(o.Type, "government") && !isPoliceOrg(o.ID)) {
				c.Political = true
			}
		}
		for _, id := range wrSortedPropIDsLocked() { // places the organiser or their friends really have
			var p WRProperty
			if !effectiveLocked("property", id, &p) || p.Place == "" {
				continue
			}
			for _, x := range actorIDsForVNLocked(g.VNID) {
				if p.OwnerID == x || p.ManagerID == x || containsStr(p.OccupantIDs, x) {
					c.Hosts[g.Key] = append(c.Hosts[g.Key], id)
				}
			}
		}
		wrMu.Unlock()
		for i, m := range colleaguesOf(g.VNID) { // (2.2.65) the ones they know, not whichever eight came first
			if i >= 24 || len(c.OrgPeople) >= 8 {
				break
			}
			if m.VN != "" {
				add(&c.OrgPeople, "vn:"+m.VN)
			}
		}
	}
	for _, k := range append(append([]string{}, c.Friends...), c.Family...) {
		n, ok := personaByKey(k)
		if !ok {
			continue
		}
		for _, id := range hostPropsOf(n) {
			if !containsStr(c.Hosts[k], id) {
				c.Hosts[k] = append(c.Hosts[k], id)
			}
		}
		oc := strings.ToLower(n.Occupation)
		if strings.Contains(oc, "owner") || strings.Contains(oc, "business") || strings.Contains(oc, "investor") || strings.Contains(oc, "executive") || strings.Contains(oc, "manager") || strings.Contains(oc, "entrepreneur") {
			add(&c.Business, k)
		}
	}
	if g.Bio != nil && g.Bio.Address != nil && g.Bio.Address.Wealth == "high" {
		c.Wealthy = true
	}
	for _, v := range vipContactsOf(g) { // (2.2.61) someone who knows an official can bring the player to a reception
		if v.Kind == "official" {
			c.Political = true
		}
	}
	oc := strings.ToLower(g.Occupation)
	if strings.Contains(oc, "owner") || strings.Contains(oc, "business") || strings.Contains(oc, "investor") || strings.Contains(oc, "executive") || strings.Contains(oc, "entrepreneur") {
		c.Business = append([]string{g.Key}, c.Business...)
	}
	if s := currentWorld(); s != nil && s.Clock.Mon > 0 {
		md := fmt.Sprintf("-%02d-%02d", s.Clock.Mon, s.Clock.Day)
		for _, k := range append([]string{g.Key}, c.Friends...) {
			if n, ok := personaByKey(k); ok && strings.HasSuffix(npcDOB(n), md) {
				c.Birthday = k
				break
			}
		}
	}
	return c
}

// hostPropsOf: the registered properties a person owns, manages or lives in (with a game place).
func hostPropsOf(n NPC) []string {
	if n.VNID == "" {
		return nil
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	ids := map[string]bool{}
	for _, x := range actorIDsForVNLocked(n.VNID) {
		ids[x] = true
	}
	var out []string
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if effectiveLocked("property", id, &p) && p.Place != "" && (ids[p.OwnerID] || ids[p.ManagerID]) {
			out = append(out, id)
		}
		for _, o := range p.OccupantIDs {
			if ids[o] && !containsStr(out, id) {
				out = append(out, id)
			}
		}
	}
	return out
}

// hangoutTemplateOK: the organiser has what the template needs ("" = yes), with the reason when not.
func hangoutTemplateOK(t hangoutTemplate, g NPC, c hgCircle, host, prop string) string {
	r := hangoutReqs[t.ID]
	if why := romTemplateOK(t.ID, g, prop); why != "" { // (2.2.66)
		return why
	}
	friends := len(uniqStrings(append(append([]string{}, c.Friends...), c.Previous...)))
	if r.MinLevel != "" {
		if lv := relationLevel(getRelation(g.Key, "player")); relLevelRank(lv) < relLevelRank(r.MinLevel) {
			return fmt.Sprintf("%s and %s aren't close enough for that yet (%s; it needs %s)", g.Name, playerName(), firstNonEmpty(lv, "strangers"), r.MinLevel)
		}
	}
	switch {
	case r.Family && len(c.Family) == 0 && gcCan(g, "family") == 0:
		return g.Name + " has no family on record"
	case r.Coworkers && len(c.Coworkers) == 0 && gcCan(g, "coworker") == 0:
		return g.Name + " has no coworkers on record and no workplace (coworkers are people at the same place)"
	case r.Org && len(c.OrgPeople) == 0:
		return g.Name + " isn't in an organization with people the player could meet"
	case r.Political && !c.Political:
		return g.Name + " has no political or government connection on record"
	case r.Partner && (c.Partner != "player"):
		return g.Name + " isn't seeing " + playerName() + " (a double date needs a real couple)"
	case r.Birthday && c.Birthday == "":
		return "it's nobody's birthday today (" + g.Name + " or their friends)"
	case r.Business && len(c.Business) == 0 && gcCan(g, "business") == 0:
		return g.Name + " knows nobody in business"
	case r.Wealth && !c.Wealthy && len(c.Business) == 0:
		return g.Name + "'s circle isn't the upscale kind"
	case friends+gcCan(g, "friend") < r.MinFriends: // (2.2.59) friends they have none of on record are thought up
		return fmt.Sprintf("%s needs %d friend(s) on record (has %d)", g.Name, r.MinFriends, friends)
	}
	if r.Host {
		if host != "" && len(c.Hosts[host]) == 0 && prop == "" {
			return "the host has no registered place"
		}
		if host == "" && prop == "" {
			any := false
			for _, l := range c.Hosts {
				if len(l) > 0 {
					any = true
				}
			}
			if !any {
				return "nobody " + g.Name + " knows has a registered place to host it"
			}
		}
	}
	if prop != "" {
		if why := hangoutVenueOK(prop, g, host, c); why != "" {
			return why
		}
	}
	return ""
}

// hangoutVenueOK: a registered property can be this hangout's venue: open to the public, or the host (or the
// organiser) owns, manages or lives in it. A private home is never picked just because it's near.
func hangoutVenueOK(prop string, g NPC, host string, c hgCircle) string {
	p, ok := propertyByID(prop)
	if !ok {
		return "no property " + prop
	}
	if p.Place == "" {
		return p.Name + " has no place the game knows (no meeting point)"
	}
	if p.Access == "" || p.Access == "public" {
		return ""
	}
	for _, k := range []string{host, g.Key} {
		if k != "" && containsStr(c.Hosts[k], prop) {
			return ""
		}
	}
	return p.Name + " is " + strings.ReplaceAll(p.Access, "_", " ") + ": only its own people can invite the player there"
}

var (
	hgTplMu     sync.Mutex
	hgTplRecent []string
)

// randomHangoutTemplateFor: a template that fits this organiser, not one of the last four used.
func randomHangoutTemplateFor(g NPC) (hangoutTemplate, bool) {
	c := hangoutCircle(g)
	hgTplMu.Lock()
	defer hgTplMu.Unlock()
	var ok []hangoutTemplate
	for _, t := range hangoutTemplates {
		if containsStr(hgTplRecent, t.ID) || hangoutTemplateOK(t, g, c, "", "") != "" {
			continue
		}
		ok = append(ok, t)
	}
	if len(ok) == 0 {
		return hangoutTemplate{}, false
	}
	t := ok[rand.Intn(len(ok))]
	hgTplRecent = append(hgTplRecent, t.ID)
	if len(hgTplRecent) > 4 {
		hgTplRecent = hgTplRecent[len(hgTplRecent)-4:]
	}
	return t, true
}

// hangoutPeople: the people who fit this template, best first: the ones it needs (family, coworkers, the
// organization's people, the host, the other couple), then friends, then people from earlier hangouts.
func hangoutPeople(t hangoutTemplate, c hgCircle, host string) []string {
	var l []string
	if host != "" {
		l = append(l, host)
	}
	switch t.ID {
	case "meet_the_family", "meet_partners_family":
		l = append(l, c.Family...)
	case "engagement_celebration", "wedding_celebration":
		l = append(append(l, c.Family...), c.Friends...)
	case "romantic_coffee_date", "romantic_dinner_date", "sunset_beach_date", "movie_date", "romantic_shopping_date", "romantic_anniversary", "romantic_night_out", "romantic_reconciliation", "romantic_household_viewing":
		return nil // just the two of them
	case "after_work_drinks":
		l = append(l, c.Coworkers...)
	case "clubhouse_hangout":
		l = append(l, c.OrgPeople...)
	case "business_networking_dinner":
		l = append(l, c.Business...)
	case "political_reception":
		l = append(l, c.OrgPeople...)
	case "birthday_party":
		if c.Birthday != "" {
			l = append(l, c.Birthday)
		}
	case "double_date", "romantic_double_date": // another real couple from their friends (Vice Hearts)
		for _, k := range c.Friends {
			for _, p := range romPartners(k) {
				if o := p.Other(k); o != "player" && !containsStr(l, k) {
					l = append(l, k, o)
				}
			}
			if len(l) >= 2 {
				break
			}
		}
	}
	l = append(l, c.Friends...)
	l = append(l, c.Previous...)
	return uniqStrings(l)
}

// hangoutVenues: registered properties that can host it (the host's and organiser's own places first, then
// public ones of the right kind near), as game places for the outing's PLACES list.
func hangoutVenues(t hangoutTemplate, g NPC, c hgCircle, host, prop string) []string {
	var out []string
	if prop != "" {
		return []string{prop}
	}
	if t.ID == "romantic_household_viewing" { // (2.2.66)
		return romHomes(g)
	}
	for _, k := range []string{host, g.Key} {
		if k != "" {
			out = append(out, c.Hosts[k]...)
		}
	}
	if r := hangoutReqs[t.ID]; r.Host && host == "" {
		keys := make([]string, 0, len(c.Hosts))
		for k := range c.Hosts {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			out = append(out, c.Hosts[k]...)
		}
	}
	return uniqStrings(out)
}

// hangoutWorldText: the prompt's part about the organiser's people and venues for this template.
func hangoutWorldText(g NPC, p *hangoutPlan) string {
	if p.GuestCount > 1 {
		c := hangoutCircle(g)
		guests := uniqStrings(append(append([]string{}, c.Friends...), c.Previous...))
		var eligible []string
		for _, key := range guests {
			if n, ok := personaByKey(key); ok && n.VNID != "" && !n.Deceased && !playerHasMet(n) {
				eligible = append(eligible, fmt.Sprintf("%s (%s)", n.Name, n.VNID))
			}
		}
		out := "- Eligible friends the player has never met: " + firstNonEmpty(strings.Join(eligible, "; "), "none on record") + ". Only use these IDs as existing guests. Exclude everyone either side knows, except the organiser.\n"
		if missing := p.GuestCount - len(eligible); missing > 0 {
			out += gcText(g, gcEnsure(g, "friend", missing))
			out += "- Fill remaining guest slots with distinct new_people as new friends of the organiser, even when they already have a social circle.\n"
		}
		return out
	}
	t, ok := hangoutTemplateByID(p.Template)
	if !ok && p.PropertyID == "" && p.HostKey == "" {
		// (2.2.59) no template: someone with no friends on record still has some (a new friend in new_people is one
		// of these first names, kept for next time)
		c := hangoutCircle(g)
		if len(c.Friends)+len(c.Previous) == 0 {
			return gcText(g, gcEnsure(g, "friend", 2))
		}
		return ""
	}
	c := hangoutCircle(g)
	var b strings.Builder
	if ok {
		people := hangoutPeople(t, c, p.HostKey)
		var names []string
		for _, k := range people {
			if n, ok := personaByKey(k); ok && n.VNID != "" {
				tag := ""
				switch {
				case k == p.HostKey:
					tag = ", the host"
				case containsStr(c.Family, k):
					tag = ", family"
				case containsStr(c.Coworkers, k):
					tag = ", coworker"
				case containsStr(c.OrgPeople, k):
					tag = ", same organization"
				case containsStr(c.Previous, k):
					tag = ", was at an earlier hangout"
				}
				names = append(names, fmt.Sprintf("%s (%s%s)", n.Name, n.VNID, tag))
			}
			if len(names) >= 8 {
				break
			}
		}
		if len(names) > 0 {
			b.WriteString("- PEOPLE FOR THIS OUTING (people " + g.Name + " really knows, best first: use these before anyone new): " + strings.Join(names, "; ") + ".\n")
		}
		{ // (2.2.62) who already knows whom among them (never introduced to each other)
			ids := []string{g.VNID}
			for _, k := range people {
				if n, ok := personaByKey(k); ok && n.VNID != "" {
					ids = append(ids, n.VNID)
				}
			}
			ids = append(ids, p.Participants...)
			b.WriteString(knownPairsText(uniqStrings(ids)))
		}
		gcl := hangoutGenNeeded(t, g, c)
		size := hangoutGroupSize(t.ID)
		if size > 0 && C().HangoutGenContacts { // (2.2.61) enough people for the group: the organiser's contacts fill the rest
			if short := size - len(names) - len(gcl); short > 0 {
				have := map[string]bool{}
				for _, x := range gcl {
					have[x.ID] = true
				}
				for _, x := range gcEnsure(g, hangoutGroupKind(t.ID), len(gcFor(g.Key))+short) {
					if !have[x.ID] && short > 0 && x.Kind == hangoutGroupKind(t.ID) {
						gcl = append(gcl, x)
						have[x.ID] = true
						short--
					}
				}
			}
		}
		b.WriteString(gcText(g, gcl))
		if kind := hangoutVIPKind(t.ID); kind != "" && len(hangoutVIPs(g, kind)) > 0 {
			// (2.2.62) a political reception / owners' gathering is WITH the people in power they know: required
			l := hangoutVIPs(g, kind)
			b.WriteString("- REQUIRED: this is a " + strings.ToLower(t.Name) + " with the people in power " + g.Name + " knows personally: " + vipText(l, true) + ". At least one of them (two if you can), by their rec: id, in the MeetGroup and SpendTimeTogether participantIds; anyone else only fills out the group. " + map[bool]string{true: "The IntroduceNPCs step introduces one of them to someone in the group who has never met them. ", false: ""}[t.ID == "political_reception"] + "The title and offer_text say what it is (a reception, a gathering), not just drinks.\n")
		} else if t.ID == "political_reception" || t.ID == "property_owner_gathering" || t.ID == "business_networking_dinner" || t.ID == "upscale_dinner" {
			b.WriteString(vipHangoutText(g)) // (2.2.61) people in power they know
		}
		if size > 0 {
			b.WriteString(fmt.Sprintf("- THE GROUP: %s brings %d people for %s to meet (not one): put all %d in the steps' participants, the people above first, then the ones not met yet, then new_people.\n", g.Name, size, playerName(), size))
		}
		if hangoutReqs[t.ID].NewPeople && C().HangoutNewPeople {
			b.WriteString("- Someone new in new_people only if nobody above fits a part; " + playerName() + " learns their name when they're introduced.\n")
		} else if len(gcl) > 0 {
			b.WriteString("- No other new people: only the people above and the ones not met yet.\n")
		} else {
			b.WriteString("- No new people for this one: only the people above.\n")
		}
		if c.Birthday != "" && t.ID == "birthday_party" {
			if n, ok := personaByKey(c.Birthday); ok {
				b.WriteString("- It's " + n.Name + "'s birthday today (their real date of birth).\n")
			}
		}
	}
	var vs []string
	for _, id := range hangoutVenues(t, g, c, p.HostKey, p.PropertyID) {
		if pr, ok := propertyByID(id); ok && pr.Place != "" {
			vs = append(vs, fmt.Sprintf("%s (registered property %s, at the place \"%s\"; meet outside unless it's open to the public)", pr.Name, pr.ID, pr.Place))
		}
	}
	if len(vs) > 0 {
		if p.PropertyID != "" {
			b.WriteString("- THE VENUE (agreed: use exactly this place for the outing's main step, no other): " + vs[0] + ".\n")
		} else {
			b.WriteString("- Registered places that can host it: " + strings.Join(vs, "; ") + ".\n")
		}
	}
	return b.String()
}

// hangoutVenueCheck: the venue agreed is the one used (never quietly another), and the property IDs go on the
// quest's locations and its world context.
func hangoutVenueCheck(p *hangoutPlan, q *Quest) error {
	var props []string
	if p.PropertyID != "" {
		props = []string{p.PropertyID}
	} else if t, ok := hangoutTemplateByID(p.Template); ok {
		if g, ok := personaByKey(p.Organizer); ok {
			props = hangoutVenues(t, g, hangoutCircle(g), p.HostKey, "")
		}
	}
	used := false
	var bound []string
	for _, id := range props {
		pr, ok := propertyByID(id)
		if !ok || pr.Place == "" {
			continue
		}
		for _, l := range q.Locations {
			if l != nil && strings.EqualFold(l.Place, pr.Place) {
				l.PropertyID = id
				if id == p.PropertyID {
					used = true
				}
				bound = append(bound, id)
			}
		}
	}
	if p.PropertyID != "" && !used {
		pr, _ := propertyByID(p.PropertyID)
		return fmt.Errorf("the agreed venue is %s (the place \"%s\"): use it, not another place", pr.Name, pr.Place)
	}
	if len(bound) > 0 || p.HostKey != "" {
		if q.WorldCtx == nil {
			q.WorldCtx = &QuestWorldCtx{Category: "hangout"}
		}
		q.WorldCtx.PropertyIDs = uniqStrings(append(q.WorldCtx.PropertyIDs, bound...))
		if h, ok := personaByKey(p.HostKey); ok && h.VNID != "" {
			q.WorldCtx.ActorIDs = uniqStrings(append(q.WorldCtx.ActorIDs, h.VNID))
		}
	}
	if p.Template != "" {
		q.TemplateID = p.Template
	}
	return nil
}

// hangoutPreview: what a hangout would be, without IntelEngine or anyone spawned (the dashboard's preview).
func hangoutPreview(orgID, tpl, host, prop string) (map[string]any, error) {
	g, ok := apiPerson(orgID)
	if !ok || g.Key == "" {
		return nil, fmt.Errorf("no such person")
	}
	hk := ""
	if host != "" {
		h, ok := apiPerson(host)
		if !ok {
			return nil, fmt.Errorf("no such host")
		}
		hk = h.Key
	}
	c := hangoutCircle(g)
	out := map[string]any{"organizer": g.Name}
	var t hangoutTemplate
	if tpl == "random" || tpl == "" {
		var ok2 bool
		if t, ok2 = randomHangoutTemplateFor(g); !ok2 {
			return nil, fmt.Errorf("no template fits %s now", g.Name)
		}
	} else if t, ok = hangoutTemplateByID(tpl); !ok {
		return nil, fmt.Errorf("no such template")
	}
	why := hangoutTemplateOK(t, g, c, hk, prop)
	names := func(l []string) []string {
		out := []string{}
		for _, k := range l {
			if n, ok := personaByKey(k); ok {
				out = append(out, n.Name)
			}
		}
		return out
	}
	var venues []map[string]any
	for _, id := range hangoutVenues(t, g, c, hk, prop) {
		if pr, ok := propertyByID(id); ok {
			venues = append(venues, map[string]any{"propertyId": id, "name": pr.Name, "place": pr.Place, "access": pr.Access, "ok": hangoutVenueOK(id, g, hk, c) == ""})
		}
	}
	if venues == nil {
		venues = []map[string]any{}
	}
	people := hangoutPeople(t, c, hk)
	if len(people) > 8 {
		people = people[:8]
	}
	out["template"], out["name"], out["steps"], out["activity"], out["tier"] = t.ID, t.Name, t.Steps, t.Activity, t.Tier
	out["eligible"], out["reason"] = why == "", why
	out["participants"], out["venues"] = names(people), venues
	out["circle"] = map[string]any{"friends": names(c.Friends), "family": names(c.Family), "coworkers": names(c.Coworkers), "organization": names(c.OrgPeople),
		"previous": names(c.Previous), "business": names(c.Business), "partner": c.Partner, "birthday": names([]string{c.Birthday}), "political": c.Political}
	out["newPeopleAllowed"] = hangoutReqs[t.ID].NewPeople && C().HangoutNewPeople
	nm := []string{} // (2.2.59) the people they know whom you haven't met, thought up so far (first names)
	for _, x := range gcFor(g.Key) {
		switch x.Kind {
		case "family":
			nm = append(nm, strings.TrimSpace(x.First+" "+x.Last)+" ("+x.Relation+")")
		case "coworker":
			nm = append(nm, x.First+" (coworker at "+x.Place+")")
		default:
			nm = append(nm, x.First+" ("+x.Kind+")")
		}
	}
	out["notMetYet"] = nm
	return out, nil
}

// hangoutCategory: the dashboard's filter for a template.
func hangoutCategory(t hangoutTemplate) string {
	if romTemplateFor[t.ID] != "" { // (2.2.66)
		return "Romantic activities"
	}
	switch t.Activity {
	case "family":
		return "Family activities"
	case "private_party", "private_relaxation", "private_social":
		return "Private gatherings"
	case "professional_social":
		if t.ID == "political_reception" {
			return "Political social events"
		}
		return "Professional networking"
	case "organization_social":
		return "Organization gatherings"
	case "celebration":
		return "Celebrations"
	}
	switch t.ID {
	case "double_date":
		return "Romantic activities"
	case "upscale_dinner":
		return "Wealth-based activities"
	case "meet_the_crew", "meet_my_friends", "beach_with_friends", "social_circle_intro", "night_out":
		return "Group hangouts"
	}
	return "Casual outings"
}

// hangoutVenuePlaces: the game places of the registered venues that can host this hangout (usable ones only:
// the same off-limits and closed checks as every outing place).
func hangoutVenuePlaces(g NPC, p *hangoutPlan) []Place {
	t, ok := hangoutTemplateByID(p.Template)
	if !ok && p.PropertyID == "" && p.HostKey == "" {
		return nil
	}
	c := hangoutCircle(g)
	var out []Place
	for _, id := range hangoutVenues(t, g, c, p.HostKey, p.PropertyID) {
		pr, ok := propertyByID(id)
		if !ok || pr.Place == "" || hangoutVenueOK(id, g, p.HostKey, c) != "" {
			continue
		}
		for _, pl := range places {
			if strings.EqualFold(pl.Name, pr.Place) && placeUsable(pl) {
				out = append(out, pl)
				break
			}
		}
	}
	return out
}

// hangoutGenNeeded (2.2.59): the thought-up contacts this template needs because the organiser has too few real
// ones (friends for "Meet my friends", someone in business for a networking dinner, family for "Meet the
// family", coworkers from the same workplace for after-work drinks).
func hangoutGenNeeded(t hangoutTemplate, g NPC, c hgCircle) []genContact {
	r := hangoutReqs[t.ID]
	var out []genContact
	friends := len(uniqStrings(append(append([]string{}, c.Friends...), c.Previous...)))
	if r.MinFriends > friends {
		out = append(out, gcEnsure(g, "friend", r.MinFriends-friends)...)
	}
	if r.Business && len(c.Business) == 0 {
		out = append(out, gcEnsure(g, "business", 1)...)
	}
	if r.Family && len(c.Family) == 0 { // everyone has family
		out = append(out, gcEnsure(g, "family", 2)...)
	}
	if r.Coworkers && len(c.Coworkers) == 0 { // people at the same workplace
		out = append(out, gcEnsure(g, "coworker", 2)...)
	}
	return out
}
