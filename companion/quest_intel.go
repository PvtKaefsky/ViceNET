package main

// (2.2.7) Quests, phase 3: IntelEngine writes the jobs. Now and then (Quests > Settings: at most one every
// quest_intel_minutes of real time) one of your contacts texts you a job of their own: written from who they are,
// how they stand with you, the people they know (persistent people ViceNet keeps, by their real IDs) and real
// places (theirs, yours, and named places near you). It may only use steps the game can check (phases 1 to 3),
// and it goes through the same validation as any quest: a job naming a place ViceNet can't find, a person it
// doesn't keep, or a step it can't check is sent back once with the reason, then dropped. Nothing is made up
// that the game can't do: no knocking, searching, carrying, items, phone calls.

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

var questIntelLast time.Time

func runQuestIntel() {
	time.Sleep(90 * time.Second) // the world first
	for {
		time.Sleep(time.Minute)
		c := C()
		if !c.QuestsEnabled || !c.QuestIntel || !isConnected() {
			continue
		}
		ip := pluginByID("intel")
		if ip == nil || !pluginEnabled("intel") {
			continue
		}
		gap := time.Duration(c.QuestIntelMinutes) * time.Minute
		if gap < 5*time.Minute {
			gap = 5 * time.Minute
		}
		if time.Since(questIntelLast) < gap {
			continue
		}
		s := currentWorld()
		if s == nil || s.Player.Wanted > 0 || s.Player.Combat || realFightRecent() {
			continue
		}
		if questCount(QPending) >= c.QuestMaxPending || questCount(QInProgress, QAccepted) >= c.QuestMaxActive {
			continue
		}
		if rand.Intn(3) != 0 { // not on the dot: about every 1-3 gaps
			questIntelLast = time.Now().Add(-gap / 2)
			continue
		}
		questIntelLast = time.Now()
		if id, err := intelQuest(""); err != nil {
			docWrite("quests", "IntelEngine job: none this time ("+err.Error()+")")
		} else {
			docWrite("quests", "IntelEngine job offered: "+id)
		}
	}
}

// intelGivers: contacts who'd text you a job (not enemies, alive, not with you right now), friends first.
func intelGivers() []NPC {
	var out []NPC
	for _, ct := range contacts() {
		n, ok := personaByKey(ct.Key)
		if !ok || n.Deceased || n.VNID == "" || n.Following || n.Guard {
			continue
		}
		switch ct.Level {
		case "enemy", "stranger":
			continue
		}
		busy := false
		for _, q := range allQuests() {
			if q.GiverKey == n.Key && (q.Status == QPending || q.Status == QInProgress || q.Status == QAccepted) {
				busy = true // one job at a time from the same person
			}
		}
		if !busy {
			out = append(out, n)
		}
	}
	return out
}

// intelQuest: IntelEngine writes one job from giverKey ("" = it picks a contact) and offers it. The quest id.
func intelQuest(giverKey string) (string, error) {
	chain := C().SaveChain
	givers := intelGivers()
	if len(givers) == 0 {
		return "", fmt.Errorf("no contact to give a job")
	}
	var g NPC
	if giverKey != "" {
		found := false
		for _, x := range givers {
			if x.Key == giverKey || x.VNID == giverKey {
				g, found = x, true
			}
		}
		if !found {
			return "", fmt.Errorf("%s can't give a job now (not a contact, with you, already has one out, or an enemy)", giverKey)
		}
	} else {
		g = givers[rand.Intn(len(givers))]
	}
	prompt := intelQuestPrompt(g)
	msgs := []Msg{{Role: "user", Content: prompt}}
	var lastErr error
	for try := 0; try < 2; try++ {
		out, err := chat("default", withLang(msgs), "IntelEngine")
		if err != nil {
			return "", err
		}
		if C().SaveChain != chain {
			return "", errChainSwitched
		}
		q, offer, err := parseIntelQuest(out, g)
		if err == nil {
			var c Quest
			c, err = createQuest(q, "intelengine")
			if err == nil {
				c, err = offerQuest(c.ID, offer)
				if err != nil {
					_, _ = cancelQuest(c.ID, "couldn't be offered")
					return "", err
				}
				return c.ID, nil
			}
		}
		lastErr = err
		msgs = append(msgs, Msg{Role: "assistant", Content: out}, Msg{Role: "user", Content: "That job can't be used: " + err.Error() + ". Fix exactly that and answer the whole JSON again (same format), using only the people, places and steps listed."})
	}
	return "", lastErr
}

type intelQuestJSON struct {
	Title       string                    `json:"title"`
	Why         string                    `json:"why"`
	Offer       string                    `json:"offer_text"`
	Category    string                    `json:"category"`
	Reward      int                       `json:"reward"`
	Hours       float64                   `json:"hours_to_finish"`
	Locations   map[string]*QuestLocation `json:"locations"`
	Objectives  []*QuestObjective         `json:"objectives"`
	Participant []string                  `json:"people"`
}

func parseIntelQuest(out string, g NPC) (*Quest, string, error) {
	var j intelQuestJSON
	if err := json.Unmarshal([]byte(looseJSON(out)), &j); err != nil {
		return nil, "", fmt.Errorf("not valid JSON (%v)", err)
	}
	if strings.TrimSpace(j.Why) == "" {
		return nil, "", fmt.Errorf("\"why\" is empty: say why they need it done")
	}
	if strings.TrimSpace(j.Offer) == "" {
		return nil, "", fmt.Errorf("\"offer_text\" is empty")
	}
	if len(j.Objectives) == 0 || len(j.Objectives) > 6 {
		return nil, "", fmt.Errorf("1 to 6 objectives")
	}
	cash := pocketCash(g.Key)
	if j.Reward < 0 {
		j.Reward = 0
	}
	if int64(j.Reward) > cash {
		j.Reward = int(cash)
	}
	// (2.2.7) IDs never show: "Vanessa (vn-0625) hasn't shown her face" was in an offer
	j.Why, j.Offer, j.Title = stripVNIDs(j.Why), stripVNIDs(j.Offer), stripVNIDs(j.Title)
	for _, o := range j.Objectives {
		if o != nil {
			o.Description = stripVNIDs(o.Description)
		}
	}
	q := &Quest{Title: j.Title, Summary: strings.TrimSpace(j.Why), GiverID: g.VNID, Category: firstNonEmpty(j.Category, "favor"),
		Locations: j.Locations, Objectives: j.Objectives, Rewards: QuestReward{Money: j.Reward}}
	// (2.2.10) game time runs about 30 times faster than real time: "2 hours" was 4 real minutes, and jobs failed
	// with "time ran out" while you were still driving there. At least two game days (about 1.5 real hours).
	q.CompletionDurationGameMinutes = int(j.Hours * 60)
	if q.CompletionDurationGameMinutes < 2*24*60 {
		q.CompletionDurationGameMinutes = 2 * 24 * 60
	}
	// (2.2.10) a car in the story needs the step that gives it ("Drive the Sugoi to the lounge": no car came)
	if err := intelCarSteps(q); err != nil {
		return nil, "", err
	}
	// (2.2.10) a step's words and its person must match ("Meet Kavya at Rico's" had Vanessa's ID)
	if err := intelNamesMatch(q, g); err != nil {
		return nil, "", err
	}
	for _, p := range j.Participant {
		if p != "" && p != g.VNID {
			q.Participants = append(q.Participants, QuestParticipant{ActorID: p})
		}
	}
	return q, strings.TrimSpace(j.Offer), nil
}

// intelQuestPrompt: who the giver is, the people and places that exist, and the steps the game can check.
func intelQuestPrompt(g NPC) string {
	r := getRelation(g.Key, "player")
	var b strings.Builder
	fmt.Fprintf(&b, "You write ONE job (a favour or paid work) that %s (ViceNet ID %s) texts %s, in Vice City (GTA VI). It has to be something that person would really need, and something %s can actually do with the steps below, nothing else.\n\n", g.Name, g.VNID, playerName(), playerName())
	fmt.Fprintf(&b, "WHO %s IS:\n%s\nHow they stand with %s: %s.\nCash they have for a reward: $%d.\n", strings.ToUpper(g.Name), truncate(bioText(g), 1400), playerName(), relationLevel(r), pocketCash(g.Key))
	if a := homeOf(g); a != nil && !a.Homeless && (a.X != 0 || a.Y != 0) {
		fmt.Fprintf(&b, "Their home is known (locationType \"home\", actorId %s).\n", g.VNID)
	}
	if e, ok := employeeByKey(g.Key); ok && e.Status == "active" {
		// (2.2.10) they work for the player now: any other job in their bio is an old one
		fmt.Fprintf(&b, "THEIR JOB NOW: they work for %s, as %s at %s. Any other job in their bio is in the past: never write the job around it.\n", playerName(), firstNonEmpty(e.Role, "staff"), e.WorkName)
		if e.Desc != "" {
			fmt.Fprintf(&b, "The job, as %s described it: %s.\n", playerName(), e.Desc)
		}
		mgr := ""
		if e.Manager {
			mgr = " As the manager, it's about running the place (staff, customers, takings, trouble at the door)."
			if e.ManagerNotes != "" {
				mgr += " " + playerName() + "'s notes for them as manager: " + e.ManagerNotes + "."
			}
		}
		fmt.Fprintf(&b, "So the job they ask %s for comes from that work: something the place, the role or the people there need, said the way someone in that job talks to their boss.%s\n", playerName(), mgr)
	} else if wp, ok := workplaceOf(g); ok && (wp.LocationCoords[0] != 0 || wp.LocationCoords[1] != 0) {
		fmt.Fprintf(&b, "Their work: %s (locationType \"work\", actorId %s).\n", wp.LocationName, g.VNID)
	}
	// people: the giver's own circle first (they know them), then other people ViceNet keeps
	type who struct {
		n     NPC
		known float64
	}
	var people []who
	for _, n := range personas() {
		if n.VNID == "" || n.Deceased || n.Key == g.Key {
			continue
		}
		people = append(people, who{n, math.Max(familiarity(g.ID, n.ID), familiarityKeys(g.Key, n.Key))})
	}
	sort.SliceStable(people, func(i, j int) bool { return people[i].known > people[j].known })
	if len(people) > 14 {
		people = people[:14]
	}
	b.WriteString("\nPEOPLE WHO EXIST (use only these, by their exact ID; anyone else doesn't exist):\n")
	for _, p := range people {
		extra := ""
		if a := homeOf(p.n); a != nil && !a.Homeless && (a.X != 0 || a.Y != 0) {
			extra += ", home known"
		}
		if e, ok := employeeByKey(p.n.Key); ok && e.Status == "active" {
			extra += ", works for " + playerName() + " at " + e.WorkName + " (" + firstNonEmpty(e.Role, "staff") + ")"
		} else if wp, ok := workplaceOf(p.n); ok && (wp.LocationCoords[0] != 0 || wp.LocationCoords[1] != 0) {
			extra += ", works at " + wp.LocationName
		}
		rel := "a stranger to " + strings.Fields(g.Name + " x")[0]
		if p.known >= 0.5 {
			rel = "someone " + strings.Fields(g.Name + " x")[0] + " knows well"
		} else if p.known > 0.05 {
			rel = "someone " + strings.Fields(g.Name + " x")[0] + " knows"
		}
		fmt.Fprintf(&b, "- %s: %s (%s%s)\n", p.n.VNID, p.n.Name, rel, extra)
	}
	if spots := meetSpotsText(); spots != "" {
		b.WriteString("\nPLACES: " + spots + "\n")
	}
	var places []string
	for _, wp := range workplaceBlipSpots() {
		places = append(places, wp)
	}
	if len(places) > 0 {
		b.WriteString(playerName() + "'s own places: " + strings.Join(places, "; ") + ".\n")
	}
	b.WriteString("\nSTEPS THE GAME CAN CHECK (the only things a job can ask for):\n")
	for _, name := range sortedKeys(objHandlers) {
		h := objHandlers[name]
		if !h.supported() {
			continue
		}
		var ps []string
		for _, p := range h.Params {
			req := ""
			if p.Required {
				req = ", required"
			}
			ps = append(ps, fmt.Sprintf("%s (%s%s): %s", p.Name, p.Type, req, p.Desc))
		}
		fmt.Fprintf(&b, "- %s: %s Params: %s\n", name, h.Desc, strings.Join(ps, "; "))
	}
	fmt.Fprintf(&b, `
RULES:
- Grounded in who %s is and what's going on in their life (their bio, their work, the people they know). Ordinary, believable Vice City: a ride, a word with someone, getting someone to agree to something, finding something out, bringing two people together, showing up somewhere, checking on someone. Gritty is fine.
- Every step must be doable with the steps above, in order. Nothing outside them: no knocking on doors, searching, carrying or handing over items, picking locks, phone calls, photos, fights, cars to steal. If the job's story needs one of those, pick a different job.
- Someone's car in the story (taking it, moving it, bringing it back): an AcquireVehicle step (ownerId: whose car; the game parks it at the place) and then DeliverVehicle / ProtectVehicle. Never a GoToLocation that just says "drive the car": nothing would give you the car.
- A step about a person (meet, talk, convince, find out, introduce, report in person) gets a "locationKey": where that person is for it (their home, their work, or the place of the step before). The game brings them there.
- Only public places a person can walk into or stand outside without trespassing. Never a police station, prison, military or radar base, airport airside (runway, hangar, tower), power plant, substation, industrial yard, gated or secured site, or gang ground: ViceNet refuses those.
- %s
- IDs (vn-...) go ONLY in params and "people": never in "why", "offer_text" or a step's "description" (people don't talk in IDs).
- People by their exact ID from the list (actorId / otherId). Places in "locations": {"key": {"place": "exact name from PLACES"}} or {"key": {"locationType": "home" or "work", "actorId": "vn-..."}}. Steps use those keys.
- "why" says why %s needs this, plainly (it's shown to %s before they accept). "offer_text" is the text %s sends, in their own voice, saying what and why.
- Reward: $0 for a favour between friends, otherwise fair for the work and within their cash. 2 to 4 steps is usual.

Answer only JSON:
{"title":"short","why":"why they need it, one or two sentences","offer_text":"their text to %s","category":"favor | work | personal | business","reward":0,"hours_to_finish":0,"people":["vn-..."],"locations":{"key":{"place":"..."}},"objectives":[{"type":"...","params":{...},"description":"the step in a few words"}]}`,
		g.Name, mealRule, g.Name, playerName(), g.Name, playerName())
	return b.String()
}

// familiarityKeys: how well two persistent people know each other by their keys (0 when unknown).
func familiarityKeys(a, b string) float64 {
	r := getRelation(a, b)
	switch relationLevel(r) {
	case "confidant", "close friend":
		return 1
	case "friend":
		return 0.7
	case "acquaintance":
		return 0.4
	case "met once":
		return 0.15
	}
	return 0
}

// workplaceBlipSpots: the player's places, by name (for the job writer).
func workplaceBlipSpots() []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range activeEmployees() {
		k := strings.ToLower(e.WorkName)
		if e.WorkName == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, e.WorkName)
	}
	return out
}

var vnIDText = regexp.MustCompile(`\s*[\(\[]?\b[vV][nN]-\d+\b[\)\]]?`)

// stripVNIDs (2.2.7): ViceNet IDs out of words people read ("Vanessa (vn-0625)" -> "Vanessa").
func stripVNIDs(t string) string {
	t = vnIDText.ReplaceAllString(t, "")
	return strings.TrimSpace(strings.ReplaceAll(t, "  ", " "))
}

// intelNamesMatch (2.2.10): a person step whose words name someone else than its actorId/otherId is refused.
func intelNamesMatch(q *Quest, g NPC) error {
	type nm struct{ first, id, name string }
	var known []nm
	add := func(n NPC) {
		if f := strings.Fields(n.Name); len(f) > 0 && len(f[0]) > 2 && n.VNID != "" {
			known = append(known, nm{strings.ToLower(f[0]), n.VNID, n.Name})
		}
	}
	add(g)
	for _, n := range personas() {
		if n.VNID != "" && !n.Deceased {
			add(n)
		}
	}
	for i, o := range q.Objectives {
		if o == nil || personSteps[o.Type] == nil || o.Description == "" {
			continue
		}
		ids := map[string]bool{}
		for _, k := range personSteps[o.Type] {
			if v := pStr(o, k); v != "" {
				ids[v] = true
			}
		}
		if len(ids) == 0 {
			ids[g.VNID] = true
		}
		words := strings.Fields((strings.Map(func(r rune) rune {
			if r == '\'' || r == '.' || r == ',' || r == '!' || r == '?' {
				return ' '
			}
			return r
		}, o.Description)))
		// the first person the words name has to be one of the step's people ("Text Vy that Flor agreed": Vy)
	scan:
		for _, w0 := range words {
			if w0 == "" || !unicode.IsUpper([]rune(w0)[0]) {
				continue // a name is capitalised ("will" isn't Will)
			}
			w := questWordName(w0, o.Description, ids)
			for _, k := range known {
				if w != k.first && strings.TrimSuffix(w, "s") != k.first {
					continue
				}
				if ids[k.id] {
					break scan
				}
				for id := range ids {
					if n, ok := apiPerson(id); ok && strings.EqualFold(strings.Fields(n.Name + " x")[0], k.first) {
						break scan // someone else with the same first name: fine
					}
				}
				return fmt.Errorf("objective %d (%s) says %q but its person (actorId) is someone else: give it %s's ID (%s), or change the words", i+1, o.Type, k.name, k.name, k.id)
			}
		}
	}
	return nil
}

var carWordsRe = regexp.MustCompile(`(?i)\b(the|her|his|their) (car|ride|truck|van|suv|sedan|coupe|bike|motorcycle|wheels)\b|\bpark (it|the car)\b|\bthe (sugoi|stanier|granger|tailgater|landstalker|[a-z]+ (car|truck|suv))\b`)

// intelCarSteps (2.2.10): a step whose words drive or move someone's car needs an AcquireVehicle step at or
// before it.
func intelCarSteps(q *Quest) error {
	have := false
	for i, o := range q.Objectives {
		if o == nil {
			continue
		}
		switch o.Type {
		case "AcquireVehicle":
			have = true
			continue
		case "DeliverVehicle", "ProtectVehicle", "KeepVehicleIntact":
			continue
		}
		if !have && carWordsRe.MatchString(o.Description) {
			return fmt.Errorf("objective %d (%q) is about a car, but nothing gives you that car: add an AcquireVehicle step before it (ownerId: whose car, locationKey: where it's parked) and use DeliverVehicle to take it somewhere", i+1, o.Description)
		}
	}
	return nil
}
