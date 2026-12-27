package main

// (2.2.66) Dates are hangouts: the same planner, steps, places, invitations, scheduling, rewards and dashboard. This is
// what's romantic about them: the templates, who they're for, which one fits now, and what one being over means.

import (
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// romTemplates: with Romance, what the two have to be: "date" (together, or into each other), "couple" (dating or
// more), "committed", "engaged", "trouble" (something between them, or separated), "anniversary" (today).
var romTemplates = []struct {
	T   hangoutTemplate
	For string
	R   hangoutReq
}{
	{hangoutTemplate{"romantic_coffee_date", "Coffee date", "coffee", "short", []string{"MeetGroup", "PurchaseRefreshments", "SpendTimeTogether"}, "A date over coffee, just the player and the organiser: meet at the café, get something, sit and talk."}, "date", hangoutReq{}},
	{hangoutTemplate{"romantic_dinner_date", "Dinner date", "dining", "outing", []string{"CollectParticipants", "GoToLocation", "PurchaseRefreshments", "SpendTimeTogether", "DropOffParticipants"}, "A dinner date, just the two of them: pick the organiser up, go to the restaurant, order, take their time, then take them home."}, "date", hangoutReq{}},
	{hangoutTemplate{"sunset_beach_date", "Sunset at the beach", "beach", "short", []string{"MeetGroup", "GoToLocation", "SpendTimeTogether"}, "Just the two of them at a real beach, around sunset if the time allows: meet, walk down to the water, be together a while."}, "date", hangoutReq{}},
	{hangoutTemplate{"movie_date", "Movie date", "nightlife", "outing", []string{"CollectParticipants", "GoToLocation", "SpendTimeTogether", "PurchaseRefreshments"}, "An evening at a real theater or drive-in from the places: pick the organiser up, go there, spend time together at the venue, then a drink or a bite nearby. Never say a film was watched or name one: the game doesn't show it; it's about the evening out."}, "date", hangoutReq{}},
	{hangoutTemplate{"romantic_shopping_date", "Shopping date", "shopping", "outing", []string{"MeetGroup", "VisitLocation", "SpendTimeTogether", "PurchaseRefreshments"}, "Just the two of them: meet, visit a real shop or shopping area, browse together, then get something to eat or drink. Buying clothes isn't needed."}, "date", hangoutReq{}},
	{hangoutTemplate{"romantic_double_date", "Double date with another couple", "dining", "outing", []string{"CollectParticipants", "MeetGroup", "PurchaseRefreshments", "SpendTimeTogether", "DropOffParticipants"}, "The player and the organiser meet another real couple (listed): pick the organiser up, meet them, order, spend the evening together, then home."}, "couple", hangoutReq{Partner: true}},
	{hangoutTemplate{"meet_partners_family", "Meet your partner's family", "family", "outing", []string{"CollectParticipants", "MeetGroup", "SpendTimeTogether"}, "The organiser introduces the player to their family as the person they're with (the family members listed, nobody made up): go together, meet them, spend time."}, "couple", hangoutReq{Family: true}},
	{hangoutTemplate{"meet_partners_friends", "Meet your partner's friends", "social", "outing", []string{"CollectParticipants", "MeetGroup", "SpendTimeTogether"}, "The organiser introduces the player to their friends as the person they're with (the friends listed): go together, meet them, spend time."}, "couple", hangoutReq{MinFriends: 1}},
	{hangoutTemplate{"romantic_anniversary", "Anniversary", "dining", "celebration", []string{"MeetGroup", "GoToLocation", "PurchaseRefreshments", "SpendTimeTogether"}, "Their anniversary, just the two of them: meet, go to a place that fits the occasion, order, and be together. A gift is the player's own idea: don't ask for one or say one was given."}, "anniversary", hangoutReq{}},
	{hangoutTemplate{"romantic_night_out", "Special night out", "nightlife", "extended", []string{"CollectParticipants", "GoToLocation", "PurchaseRefreshments", "SpendTimeTogether", "DropOffParticipants"}, "A special night, just the two of them: pick the organiser up, a restaurant, bar or club, drinks, stay late, then home."}, "couple", hangoutReq{}},
	{hangoutTemplate{"romantic_reconciliation", "Talk it out", "relax", "short", []string{"MeetGroup", "SpeakToNPC", "SpendTimeTogether"}, "Something is between them. Meet somewhere quiet, talk honestly about it (the SpeakToNPC step: the organiser), and only then spend some time together. It doesn't promise they make up: that's theirs to decide."}, "trouble", hangoutReq{}},
	{hangoutTemplate{"romantic_household_viewing", "Look at a place together", "relax", "outing", []string{"MeetGroup", "VisitLocation", "SpeakToNPC"}, "They're thinking about living together: meet, look at the home that's the venue from outside, and talk about living together (the SpeakToNPC step: the organiser). Nobody buys, signs or owns anything by this."}, "committed", hangoutReq{}},
	{hangoutTemplate{"engagement_celebration", "Engagement celebration", "celebration", "celebration", []string{"CollectParticipants", "MeetGroup", "GoToLocation", "SpendTimeTogether"}, "They're engaged: pick the organiser up, meet the invited friends or family (listed), go on to the place, celebrate together."}, "engaged", hangoutReq{MinFriends: 1}},
	{hangoutTemplate{"wedding_celebration", "Wedding", "celebration", "celebration", []string{"CollectParticipants", "MeetGroup", "GoToLocation", "SpeakToNPC", "SpendTimeTogether"}, "Their wedding day: go together, meet the guests (listed), go to the chosen place, say yes to each other there in their own words (the SpeakToNPC step: the organiser), then celebrate. No ceremony animation, no invented officiant."}, "engaged", hangoutReq{MinFriends: 1}},
}

var romTemplateFor = map[string]string{}

func init() {
	for _, x := range romTemplates {
		hangoutTemplates = append(hangoutTemplates, x.T)
		x.R.Romance = x.For
		hangoutReqs[x.T.ID] = x.R
		romTemplateFor[x.T.ID] = x.For
	}
	hangoutGroup["meet_partners_family"], hangoutGroup["meet_partners_friends"] = [2]int{1, 4}, [2]int{1, 4}
	hangoutGroup["engagement_celebration"], hangoutGroup["wedding_celebration"] = [2]int{2, 5}, [2]int{2, 5}
}

var cinemaRe = regexp.MustCompile(`(?i)\b(cinema|theat(er|re)|drive-in|movie)\b`)

func romCinemas() []Place {
	var out []Place
	for _, p := range places {
		if placeUsable(p) && cinemaRe.MatchString(p.Name) {
			out = append(out, p)
		}
	}
	return out
}

// romAnniversary: today is the day of the month they got together (or married) on, at least a month ago in the game.
func romAnniversary(p romPair) bool {
	g, ok := gameNowT()
	if !ok {
		return false
	}
	for _, t := range []time.Time{p.R.MarriedGame, p.R.StartedGame} {
		if !t.IsZero() && g.Sub(t) > 27*24*time.Hour && g.Day() == t.Day() {
			return true
		}
	}
	return false
}

// romTemplateOK: why a romantic outing doesn't fit the player and this organiser ("" it does).
func romTemplateOK(id string, g NPC, prop string) string {
	need := romTemplateFor[id]
	if need == "" {
		return ""
	}
	if !pluginEnabled("hearts") {
		return "Vice Hearts is off"
	}
	if err := romFits(g.Key, "player"); err != nil {
		return err.Error()
	}
	p, _ := romGet(g.Key, "player")
	st := p.Stage()
	if p.A == "" {
		st = ""
	}
	together := p.A != "" && p.Active()
	switch need {
	case "date":
		if !together && !romInterested(g.Key, "player") {
			return g.Name + " and " + playerName() + " aren't seeing each other, and " + g.Name + " isn't interested (yet)"
		}
	case "couple":
		if !together || st == "casual" {
			return g.Name + " and " + playerName() + " aren't dating"
		}
	case "committed":
		if romRank[st] < romRank["committed"] {
			return g.Name + " and " + playerName() + " aren't a couple"
		}
	case "engaged":
		if st != "engaged" {
			return g.Name + " and " + playerName() + " aren't engaged"
		}
	case "trouble":
		if st != "separated" && (!together || p.R.Concern == "") {
			return "there's nothing between " + g.Name + " and " + playerName() + " to talk out"
		}
	case "anniversary":
		if !together || !romAnniversary(p) {
			return "it isn't their anniversary today"
		}
	}
	switch id {
	case "movie_date":
		if len(romCinemas()) == 0 {
			return "there's no theater or drive-in the game knows"
		}
	case "romantic_household_viewing":
		if prop == "" && len(romHomes(g)) == 0 {
			return "no home to look at: neither of them has a registered residence (or pick one as the venue)"
		}
	}
	return ""
}

// romHomes: registered homes the two could look at: the organiser's, the player's, or one open to the public.
func romHomes(g NPC) []string {
	worldEnsure()
	mine := hostPropsOf(g)
	wrMu.Lock()
	defer wrMu.Unlock()
	var out []string
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if effectiveLocked("property", id, &p) && p.Type == "residence" && p.Place != "" && (p.OwnerID == "player" || p.Access == "public" || containsStr(mine, id)) {
			out = append(out, id)
		}
	}
	return out
}

// romPickTemplate: the date that fits this person now: what matters today first (something to talk out, an
// anniversary, a wedding), else any that fits, not the last ones used. "" none.
func romPickTemplate(g NPC, activity string) string {
	c := hangoutCircle(g)
	ok := func(id string) bool {
		t, found := hangoutTemplateByID(id)
		return found && hangoutTemplateOK(t, g, c, "", "") == ""
	}
	low := strings.ToLower(activity)
	for _, x := range []struct{ word, id string }{{"coffee", "romantic_coffee_date"}, {"caf", "romantic_coffee_date"}, {"dinner", "romantic_dinner_date"}, {"restaurant", "romantic_dinner_date"}, {"eat", "romantic_dinner_date"},
		{"food", "romantic_dinner_date"}, {"sunset", "sunset_beach_date"}, {"beach", "sunset_beach_date"}, {"movie", "movie_date"}, {"cinema", "movie_date"}, {"theat", "movie_date"}, {"shop", "romantic_shopping_date"},
		{"mall", "romantic_shopping_date"}, {"double", "romantic_double_date"}, {"family", "meet_partners_family"}, {"friends", "meet_partners_friends"}, {"wedding", "wedding_celebration"},
		{"club", "romantic_night_out"}, {"bar", "romantic_night_out"}, {"night out", "romantic_night_out"}, {"drinks", "romantic_night_out"}, {"anniversary", "romantic_anniversary"}} {
		if low != "" && strings.Contains(low, x.word) && ok(x.id) {
			return x.id
		}
	}
	if low != "" {
		return "" // their own idea: planned from their words
	}
	for _, id := range []string{"romantic_reconciliation", "romantic_anniversary"} {
		if ok(id) {
			return id
		}
	}
	hgTplMu.Lock()
	recent := append([]string{}, hgTplRecent...)
	hgTplMu.Unlock()
	var l []string
	for _, x := range romTemplates {
		if x.For != "trouble" && !containsStr(recent, x.T.ID) && ok(x.T.ID) {
			l = append(l, x.T.ID)
		}
	}
	if len(l) == 0 {
		return ""
	}
	id := l[rand.Intn(len(l))]
	hgTplMu.Lock()
	hgTplRecent = append(hgTplRecent, id)
	if len(hgTplRecent) > 4 {
		hgTplRecent = hgTplRecent[len(hgTplRecent)-4:]
	}
	hgTplMu.Unlock()
	return id
}

// romInviteTemplate: a partner's own invitation is a date about half the time (always when something matters today):
// they're also just someone to do things with.
func romInviteTemplate(g NPC) string {
	p, _ := romGet(g.Key, "player")
	if p.A == "" && !romInterested(g.Key, "player") || !pluginEnabled("hearts") {
		return ""
	}
	if !(p.R.Concern != "" && !p.R.Discussed) && !romAnniversary(p) && rand.Intn(2) == 0 {
		return ""
	}
	return romPickTemplate(g, "")
}

// romPlanDate: AskForDate: an ordinary hangout plan, with the date that fits what they said.
func romPlanDate(n NPC, prm map[string]string) string {
	act := strings.TrimSpace(prm["activity"])
	p := newHangoutPlan(n, firstNonEmpty(prm["_line"], act, "a date"), act, "a date, just the two of them", nil)
	hgMu.Lock()
	p.Template = romPickTemplate(n, act)
	if t := strings.TrimSpace(prm["time"]); t != "" {
		p.When, p.StartGame = t, hangoutStartFor(t)
	}
	hgMu.Unlock()
	if pl, at := lastPlayerLineTo(n.ID); hangoutPreAgreed(n.Key) || (time.Since(at) < 2*time.Minute && romDateAskRe.MatchString(pl)) {
		go buildHangoutQuest(p.ID, true) // the player asked: it's on
		return n.Name + " is planning the date"
	}
	return "" // their idea: it's on when the player says yes (CreateHangoutQuest)
}

var romDateAskRe = regexp.MustCompile(`(?i)\b(go out (with me|tonight|sometime)|take you (out|to)|on a date|a date|dinner with me|let'?s (go|grab|get|do))\b`)

// romTemplateOfQuest: the romantic template a hangout came from ("" an ordinary one).
func romTemplateOfQuest(q Quest) string {
	if romTemplateFor[q.TemplateID] != "" {
		return q.TemplateID
	}
	if q.Hangout == nil {
		return ""
	}
	hgMu.Lock()
	defer hgMu.Unlock()
	if p := hgPlans[q.Hangout.PlanID]; p != nil && romTemplateFor[p.Template] != "" {
		return p.Template
	}
	return ""
}

// romRewardKind: a date counts as one for the person it was with: the one entry the outing gives, not another.
func romRewardKind(q Quest, key, kind string) (string, bool) {
	if q.Hangout == nil || key != q.Hangout.Organizer || kind == "hangout_partial" || !pluginEnabled("hearts") {
		return kind, false
	}
	if t := romTemplateOfQuest(q); t != "" && t != "romantic_reconciliation" && romFits(key, "player") == nil {
		return "romantic_date", true
	}
	return kind, false
}

// romHangoutDone: what an outing being over means for the two of them.
func romHangoutDone(q Quest, completed bool) {
	if q.Hangout == nil || !pluginEnabled("hearts") || !romOnce("hangout|"+q.ID) {
		return
	}
	key := q.Hangout.Organizer
	p, ok := romGet(key, "player")
	if !ok || !completed {
		return
	}
	switch romTemplateOfQuest(q) {
	case "wedding_celebration": // they said yes to each other there
		if p.Stage() == "engaged" {
			if _, err := romSet(key, "player", "married", "the wedding"); err == nil {
				uiBig("MARRIED", "You married "+hrtName(key))
			}
		}
	case "romantic_reconciliation": // it's been talked about: whether they make up is up to them (GetBackTogether, DiscussRelationship)
		romTalked(key, "player", false)
	}
}

// romStoodUp: the player never came to a date (or keeps walking out): it's between them until they talk about it.
func romStoodUp(q Quest) {
	if q.Hangout != nil && pluginEnabled("hearts") {
		romConcern(q.Hangout.Organizer, "player", q.Hangout.Organizer, "are upset that "+playerName()+" stood you up ("+q.Title+")")
	}
}

// ---------------------------------------------------------------- the dashboard and mods

func romView(p romPair) map[string]any {
	agreed := ""
	switch {
	case p.R.Exclusive:
		agreed = "exclusive"
	case p.R.Open:
		agreed = "open"
	}
	m := map[string]any{"a": p.A, "b": p.B, "aName": hrtName(p.A), "bName": hrtName(p.B), "stage": p.Stage(), "active": p.Active(), "agreed": agreed, "exclusive": p.R.Exclusive,
		"secret": p.R.Secret, "concern": p.R.Concern, "discussed": p.R.Discussed, "ended": p.R.Ended, "was": p.R.Was, "howMet": p.R.HowMet, "together": p.R.Together, "settlement": p.R.Settle}
	for k, t := range map[string]time.Time{"startedAt": p.R.StartedAt, "engagedAt": p.R.EngagedAt, "marriedAt": p.R.MarriedAt, "endedAt": p.R.EndedAt} {
		if !t.IsZero() {
			m[k] = t
		}
	}
	return m
}

// romOfPerson: everything romantic about one person, from where it's kept. Reads only.
func romOfPerson(n NPC) map[string]any {
	l := []map[string]any{}
	for _, p := range romList(n.Key) {
		m := romView(p)
		o := p.Other(n.Key)
		on, _ := personaByKey(o)
		m["with"], m["withName"], m["withVnId"], m["label"] = o, hrtName(o), on.VNID, romLabel(p, o)
		l = append(l, m)
	}
	v := relView(n.Key)
	var plans []map[string]any
	for _, x := range hangoutPlansView() {
		if x.Organizer == n.Key && romTemplateFor[x.Template] != "" && (x.Status == "proposed" || x.Status == "planning" || x.Status == "active") {
			plans = append(plans, map[string]any{"id": x.ID, "template": x.Template, "status": x.Status, "when": x.When})
		}
	}
	out := map[string]any{"person": personRef(n), "enabled": pluginEnabled("hearts"), "adult": romAdult(n), "romances": l, "preferences": romPrefsOf(n), "interestInPlayer": v.Romantic,
		"affinity": v.Affinity, "trust": v.Trust, "familiarity": v.Familiarity, "level": v.Level, "plannedDates": orEmptyMaps(plans)}
	if h := householdOf(n.Key); h != nil {
		var with []string
		for _, m := range h.Members {
			if m != n.Key {
				with = append(with, hrtName(m))
			}
		}
		out["livesWith"] = with
	}
	if err := romFits(n.Key, "player"); err != nil {
		out["withPlayer"] = err.Error()
	}
	return out
}

func apiRomance(h func(string, func(http.ResponseWriter, *http.Request))) {
	person := func(w http.ResponseWriter, id string) (NPC, bool) {
		n, ok := wrPerson(id)
		if !ok {
			fail(w, 404, "no such person: "+id)
		}
		return n, ok
	}
	h("GET /api/v1/romances", func(w http.ResponseWriter, r *http.Request) {
		l := []map[string]any{}
		for _, p := range romList("") {
			l = append(l, romView(p))
		}
		ok2(w, l)
	})
	h("GET /api/v1/actors/{id}/romance", func(w http.ResponseWriter, r *http.Request) {
		if n, ok := person(w, r.PathValue("id")); ok {
			ok2(w, romOfPerson(n))
		}
	})
	// {"with": "player" or a person, "stage", "agreed": exclusive|open|none, "settled": true} and/or {"preferences": {...}}
	h("POST /api/v1/actors/{id}/romance", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		var in struct {
			With, Stage, Agreed string
			Settled             bool
			Preferences         *romPrefs
		}
		if readJSON(r, &in) != nil {
			fail(w, 400, "bad JSON")
			return
		}
		if in.Preferences != nil {
			if err := romPrefsSet(n, *in.Preferences); err != nil {
				fail(w, 400, err.Error())
				return
			}
		}
		if in.With != "" {
			o := "player"
			if in.With != "player" {
				p, ok := person(w, in.With)
				if !ok {
					return
				}
				o = p.Key
			}
			var err error
			switch in.Stage {
			case "":
			case "none":
				removeRomance(n.Key, o)
				ok2(w, romOfPerson(n))
				return
			case "former":
				_, err = romEnd(n.Key, o, "")
			default:
				_, err = romSet(n.Key, o, in.Stage, "set on the dashboard")
			}
			if p, has := romGet(n.Key, o); err == nil && has {
				switch in.Agreed {
				case "exclusive":
					romAgree(n.Key, o, p.Active(), false)
				case "open":
					romAgree(n.Key, o, false, p.Active())
				case "none":
					romAgree(n.Key, o, false, false)
				}
				if in.Settled {
					romTalked(n.Key, o, true)
				}
			}
			if err != nil {
				fail(w, 409, err.Error())
				return
			}
		}
		ok2(w, romOfPerson(n))
	})
}

func romPrefsSet(n NPC, p romPrefs) error {
	cur := romPrefsOf(n)
	pick := func(v, old string, l ...string) (string, error) {
		if v == "" {
			return old, nil
		}
		if indexOf(l, v) < 0 {
			return "", errors.New("one of: " + strings.Join(l, ", "))
		}
		return v, nil
	}
	var err error
	if p.Orientation, err = pick(p.Orientation, cur.Orientation, "women", "men", "both", "none"); err != nil {
		return fmt.Errorf("orientation: %w", err)
	}
	if p.Seeks, err = pick(p.Seeks, cur.Seeks, "casual", "committed", "either"); err != nil {
		return fmt.Errorf("seeks: %w", err)
	}
	if p.Exclusivity, err = pick(p.Exclusivity, cur.Exclusivity, "exclusive", "open", "either"); err != nil {
		return fmt.Errorf("exclusivity: %w", err)
	}
	if p.Pace, err = pick(p.Pace, cur.Pace, "slow", "normal", "fast"); err != nil {
		return fmt.Errorf("pace: %w", err)
	}
	p.By = "dashboard"
	hrtMu.Lock()
	defer hrtMu.Unlock()
	hrtLoad()
	hrt.Prefs[n.Key] = p
	hrtSave()
	return nil
}

// romActor: a decorator's person: a key, "player", an ID or a UUID, from what's kept (nobody is made for it).
func romActor(v string) string {
	if v == "player" || v == "" {
		return v
	}
	if n, ok := recordOf(v); ok {
		return n.Key
	}
	return ""
}

func init() {
	deco("Romance", "get_romantic_partner", "actor", "string", "(2.2.66) The name of the closest person they're with (dating or more), or empty.", `{{ get_romantic_partner(npc.UUID) }}`, func(a []any) (any, error) {
		k := romActor(argStr(a, 0))
		for _, p := range romPartners(k) {
			if k != "" && p.Stage() != "casual" {
				return hrtName(p.Other(k)), nil
			}
		}
		return "", nil
	})
	deco("Romance", "get_romantic_relationship", "a, b", "string", "(2.2.66) casual, dating, committed, engaged, married, separated, former, or empty.", `{{ get_romantic_relationship(npc.UUID, "player") }}`, func(a []any) (any, error) {
		return romWith(romActor(argStr(a, 0)), romActor(argStr(a, 1))), nil
	})
	deco("Romance", "is_romantic_partner", "a, b", "bool", "(2.2.66) They're together (dating or more).", `{% if is_romantic_partner(npc.UUID, "player") %}`, func(a []any) (any, error) {
		return romRank[romWith(romActor(argStr(a, 0)), romActor(argStr(a, 1)))] >= romRank["dating"], nil
	})
	deco("Romance", "is_exclusive_relationship", "a, b", "bool", "(2.2.66) They've agreed to see only each other.", `{% if is_exclusive_relationship(npc.UUID, "player") %}`, func(a []any) (any, error) {
		p, ok := romGet(romActor(argStr(a, 0)), romActor(argStr(a, 1)))
		return ok && p.Active() && p.R.Exclusive, nil
	})
	deco("Romance", "get_relationship_started_at", "a, b", "string", "(2.2.66) When they got together (RFC 3339), or empty.", `{{ get_relationship_started_at(npc.UUID, "player") }}`, func(a []any) (any, error) {
		p, ok := romGet(romActor(argStr(a, 0)), romActor(argStr(a, 1)))
		if !ok || p.R.StartedAt.IsZero() {
			return "", nil
		}
		return p.R.StartedAt.Format(time.RFC3339), nil
	})
	deco("Romance", "can_plan_romantic_hangout", "a, b", "bool", "(2.2.66) A date between this person and the player fits now (one of the two is the player).", `{% if can_plan_romantic_hangout(npc.UUID, "player") %}`, func(a []any) (any, error) {
		x, y := romActor(argStr(a, 0)), romActor(argStr(a, 1))
		if x == "player" {
			x, y = y, x
		}
		n, ok := personaByKey(x)
		return ok && y == "player" && romTemplateOK("romantic_coffee_date", n, "") == "", nil
	})
	schema("relationship_confirmed", "Relationship confirmed", `(2.2.66) For mods: two people really agreed to something: data {"stage": "casual|dating|committed|engaged|married|separated|former", "participantIds": [a, b], "eventId": "..."}. Checked by Vice Hearts and applied once per eventId.`, false, 10*time.Minute, "{{ text }}")
}
