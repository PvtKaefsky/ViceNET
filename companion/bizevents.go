package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"
)

// (2.1.60) IntelEngine at your operations. (2.1.61) Every game day each of your places has a chance (IntelEngine
// setting, 40% by default) that someone turns up there later that day, wherever you are. When the time comes you get
// a notice with who, why and where, and a map pin on the place, so you can go; they're brought into the world once
// you're near (200 m), and wait there up to 30 minutes for you. Missed: your staff dealt with it (their work log
// and memories say so). Someone turns up, picked to fit what goes on there (the roles and descriptions of the people you've put
// there): businessmen wanting to see a legit operation, the police asking questions, a gang after protection money,
// a rival crew sizing it up, an insurance assessor, a big delivery... A car is parked nearby, a group of 2 to 4 gets
// out and walks up; their first line is written (and voiced) the moment they're spawned, so it's said as soon as
// they're within earshot of who they came to see (one of your people there, or you). They don't attack first. You get
// a notice and a map icon, and your companions know about it.

type bizEvent struct {
	Place   string
	X, Y, Z float64
	Kind    string
	Group   string
	Purpose string
	Leader  string
	IDs     []string
	At      time.Time
}

var (
	bizMu     sync.Mutex
	bizNow    *bizEvent
	bizLastAt = map[string]time.Time{} // place -> last event there
	bizCheck  time.Time
)

var bizKinds = []string{"business_visit", "police_inquiry", "protection_racket", "rival_crew", "insurance", "delivery", "inspector", "customer_trouble"}

// bizBlips: the map icon of the event on now.
func bizBlips() [][4]string {
	bizMu.Lock()
	defer bizMu.Unlock()
	var out [][4]string
	for _, p := range bizPlans { // (2.1.61) called, waiting for you to come
		if !p.Announced.IsZero() && !p.Spawned && !p.Done {
			out = append(out, [4]string{fmt.Sprintf("%.1f", p.X), fmt.Sprintf("%.1f", p.Y), fmt.Sprintf("%.1f", p.Z), truncate(capFirst(p.Pick.Group)+" at "+p.Place+": "+p.Pick.Purpose, 90)})
		}
	}
	if bizNow != nil && time.Since(bizNow.At) < 20*time.Minute {
		out = append(out, [4]string{fmt.Sprintf("%.1f", bizNow.X), fmt.Sprintf("%.1f", bizNow.Y), fmt.Sprintf("%.1f", bizNow.Z), truncate(capFirst(bizNow.Group)+" at "+bizNow.Place+": "+bizNow.Purpose, 90)})
	}
	return out
}

// bizAnnounced: an event called for that place in the last hour (its notice already went out).
func bizAnnounced(place string) bool {
	bizMu.Lock()
	defer bizMu.Unlock()
	for _, p := range bizPlans {
		if strings.EqualFold(p.Place, place) && !p.Announced.IsZero() && time.Since(p.Announced) < time.Hour {
			return true
		}
	}
	return false
}

// bizNote: your companions know what's going on at your place.
func bizNote(n NPC) []string {
	bizMu.Lock()
	defer bizMu.Unlock()
	if !isCompanionNPC(n) {
		return nil
	}
	for _, p := range bizPlans {
		if !p.Announced.IsZero() && !p.Spawned && !p.Done {
			return []string{fmt.Sprintf("At %s, one of %s's places of business, %s turned up %s ago and is waiting there: %s. %s was told about it.", p.Place, playerName(), p.Pick.Group, humanAgo(p.Announced), p.Pick.Purpose, playerName())}
		}
	}
	if bizNow == nil || time.Since(bizNow.At) > 20*time.Minute {
		return nil
	}
	return []string{fmt.Sprintf("At %s, one of %s's places of business, %s turned up %s ago: %s.", bizNow.Place, playerName(), bizNow.Group, humanAgo(bizNow.At), bizNow.Purpose)}
}

// bizPlan: someone who'll turn up at a place later today (planned at the day's roll, announced at its hour).
type bizPlan struct {
	Place     string
	X, Y, Z   float64
	Day       string
	Hour, Min int
	Pick      bizPick
	Announced time.Time
	Spawned   bool
	Done      bool
}

type bizPick struct {
	Kind    string `json:"kind"`
	Group   string `json:"group"`
	Count   int    `json:"count"`
	Purpose string `json:"purpose"`
	TalkTo  string `json:"talk_to"`
	Mood    string `json:"mood"`
	Opener  string `json:"opener"`
}

var (
	bizPlans  []*bizPlan
	bizRolled = map[string]string{} // place -> the game day it was rolled for
)

func gameDayKey(s *Snapshot) string {
	return fmt.Sprintf("%04d-%02d-%02d", s.Clock.Yr, s.Clock.Mon, s.Clock.Day)
}

func bizTick(s *Snapshot) {
	ip := pluginByID("intel")
	if ip == nil || !pluginEnabled("intel") || !ip.on("story_business") || s == nil || time.Since(bizCheck) < 20*time.Second {
		return
	}
	bizCheck = time.Now()
	day := gameDayKey(s)
	now := s.Clock.H*60 + s.Clock.M
	pct := ip.num("story_business_daily_pct")
	// the day's roll, per place: maybe someone comes later today
	for _, w := range workplaces() {
		k := strings.ToLower(w.Name)
		bizMu.Lock()
		rolled := bizRolled[k] == day
		bizRolled[k] = day
		bizMu.Unlock()
		if rolled {
			continue
		}
		if rand.Float64()*100 >= pct {
			docWrite("intel", fmt.Sprintf("business events: nobody turns up at %s today (rolled against %.0f%%)", w.Name, pct))
			continue
		}
		// (2.1.62) within the next 1 to 4 game hours (between 7:00 and 23:00): a game day goes by in under an
		// hour, and "some time before 22:00" often never came while you were playing. Too late tonight: tomorrow
		// morning.
		pday := day
		lo, hi := now+60, now+240
		if lo < 7*60 {
			lo, hi = 7*60, 10*60
		}
		if hi > 23*60 {
			hi = 23 * 60
		}
		if lo >= hi {
			t := time.Date(s.Clock.Yr, time.Month(s.Clock.Mon), s.Clock.Day+1, 0, 0, 0, 0, time.UTC)
			pday = t.Format("2006-01-02")
			lo, hi = 9*60, 12*60
		}
		at := lo + rand.Intn(hi-lo)
		go func(name string, x, y, z float64, at int, day string) {
			pick, err := planBiz(name, "", fmt.Sprintf("%02d:%02d", at/60, at%60))
			if err != nil {
				docWrite("intel", "business event at "+name+" not planned: "+err.Error())
				return
			}
			bizMu.Lock()
			bizPlans = append(bizPlans, &bizPlan{Place: name, X: x, Y: y, Z: z, Day: day, Hour: at / 60, Min: at % 60, Pick: pick})
			bizMu.Unlock()
			docWrite("intel", fmt.Sprintf("business event planned at %s for %s %02d:%02d: %s (%s)", name, day, at/60, at%60, pick.Group, pick.Purpose))
		}(w.Name, w.X, w.Y, w.Z, at, pday)
	}
	type step struct {
		p    *bizPlan
		what string
	}
	var steps []step
	bizMu.Lock()
	for _, p := range bizPlans {
		if p.Done {
			continue
		}
		due := p.Day < day || (p.Day == day && now >= p.Hour*60+p.Min)
		switch {
		case !due:
		case p.Announced.IsZero():
			p.Announced = time.Now()
			steps = append(steps, step{p, "announce"})
		case !p.Spawned && math.Hypot(s.Player.X-p.X, s.Player.Y-p.Y) < 200 && s.Player.Wanted == 0:
			p.Spawned = true
			steps = append(steps, step{p, "spawn"})
		case !p.Spawned && time.Since(p.Announced) > 30*time.Minute:
			p.Done = true
			steps = append(steps, step{p, "missed"})
		}
	}
	bizMu.Unlock()
	for _, st := range steps {
		p := st.p
		switch st.what {
		case "announce":
			when := fmt.Sprintf("%02d:%02d", p.Hour, p.Min)
			noticeInfo("", "At "+p.Place, fmt.Sprintf("%s turned up (%s): %s Get over there; it's on your map.", capFirst(p.Pick.Group), when, p.Pick.Purpose))
			emitEvent("business_event_called", map[string]any{"kind": p.Pick.Kind, "place": p.Place, "group": p.Pick.Group, "purpose": p.Pick.Purpose}, "", "player",
				EmitOpts{Text: fmt.Sprintf("At %s (%s's place), %s turned up: %s. %s is being told to come.", p.Place, playerName(), p.Pick.Group, p.Pick.Purpose, playerName()), Importance: 4, TTL: 40 * time.Minute})
			all, _ := staffAt(p.Place)
			for _, e := range all {
				addMemory(e.Key, fmt.Sprintf("At work at %s, %s turned up: %s. %s was told.", p.Place, p.Pick.Group, p.Pick.Purpose, playerName()))
			}
			docWrite("intel", "business event called: "+p.Place+": "+p.Pick.Group)
		case "spawn":
			go func(p *bizPlan) {
				if _, err := spawnBiz(p.Place, p.X, p.Y, p.Z, p.Pick); err != nil {
					docWrite("intel", "business event at "+p.Place+": couldn't bring them in: "+err.Error())
				}
				bizMu.Lock()
				p.Done = true
				bizMu.Unlock()
			}(p)
		case "missed":
			missedBiz(p, day)
		}
	}
	bizMu.Lock()
	keep := bizPlans[:0]
	for _, p := range bizPlans {
		if !p.Done || time.Since(p.Announced) < time.Hour {
			keep = append(keep, p)
		}
	}
	bizPlans = keep
	bizMu.Unlock()
}

// missedBiz: you didn't show; your people there dealt with it.
func missedBiz(p *bizPlan, day string) {
	all, _ := staffAt(p.Place)
	who := "your people"
	if m, ok := placeManager(p.Place); ok {
		who = m.Name
	}
	txt := fmt.Sprintf("%s came by (%s); %s wasn't there, so %s dealt with them.", capFirst(p.Pick.Group), p.Pick.Purpose, playerName(), who)
	mgr, hasMgr := placeManager(p.Place) // (read before staffMu: it takes it)
	staffMu.Lock()
	for _, e := range all {
		if (hasMgr && mgr.Key == e.Key) || len(all) == 1 {
			staff.WorkLog = append(staff.WorkLog, WorkEntry{Day: day, Key: e.Key, Name: e.Name, Place: p.Place, Text: txt})
		}
	}
	saveStaffLocked()
	staffMu.Unlock()
	for _, e := range all {
		addMemory(e.Key, "At work: "+txt)
	}
	noticeInfo("", "At "+p.Place, "You didn't make it: "+txt)
}

// staffAt: the active employees at a workplace (and the ones in the world now).
func staffAt(place string) (all []Employee, here []string) {
	s := currentWorld()
	for _, e := range activeEmployees() {
		if !strings.EqualFold(e.WorkName, place) {
			continue
		}
		all = append(all, e)
		if s != nil {
			if p, ok := s.ped(npcSnapshot(e.Key).ID); ok && !p.Dead && math.Hypot(p.X-e.WorkX, p.Y-e.WorkY) < 40 {
				here = append(here, p.ID)
			}
		}
	}
	return
}

// startBizEvent: the AI picks who turns up (kind "" = its choice), then they're brought in now.
func startBizEvent(place string, x, y, z float64, kind string) (string, error) {
	tod := ""
	if s := currentWorld(); s != nil {
		tod = fmt.Sprintf("%02d:%02d", s.Clock.H, s.Clock.M)
	}
	pick, err := planBiz(place, kind, tod)
	if err != nil {
		return "", err
	}
	return spawnBiz(place, x, y, z, pick)
}

// planBiz: who turns up and why (the AI, fitted to the place).
func planBiz(place, kind, tod string) (bizPick, error) {
	all, _ := staffAt(place)
	if len(all) == 0 {
		return bizPick{}, fmt.Errorf("nobody works at %s", place)
	}
	var staffLines []string
	for _, e := range all {
		staffLines = append(staffLines, fmt.Sprintf("%s: %s (%s)", e.Name, e.Role, e.Desc))
	}
	prompt := fmt.Sprintf(`%s runs an operation at %s (Vice City, GTA VI). The people working there:
%s
Time: %s. Pick ONE believable thing that happens then: a small group turns up there. Fit it to what the place is (from the roles and descriptions): a legit business gets businessmen, investors, inspectors, insurance, a big delivery, customers; a shady one gets the police asking questions, a gang wanting protection money, a rival crew sizing it up, a supplier. They come to TALK first, not to attack.
Kinds: %s%s.
Answer only JSON: {"kind":"...","group":"who they are, short (e.g. 'three men from a rival crew')","count":2-4,"purpose":"why they came, specific, one sentence","talk_to":"player or employee","mood":"friendly | businesslike | tense | threatening","opener":"the first thing their leader says when they walk up, in their own voice, one or two sentences"}`,
		playerName(), place, strings.Join(staffLines, "\n"), tod, strings.Join(bizKinds, ", "),
		map[bool]string{true: " (use: " + kind + ")", false: ""}[kind != ""])
	// (2.1.62) the default model: the decisions one is a classifier on some setups ("choice: none") and errored
	out, err := chat("default", withLang([]Msg{{Role: "user", Content: prompt}}), "IntelEngine")
	if err != nil {
		docWrite("intel", "business event at "+place+": the AI didn't answer ("+err.Error()+"); a stock one is used")
		out = ""
	}
	var pick bizPick
	if json.Unmarshal([]byte(looseJSON(out)), &pick) != nil || pick.Group == "" || pick.Purpose == "" {
		docWrite("intel", "business event at "+place+": the AI's plan didn't come back usable; a stock one is used")
		pick = stockBiz(place, kind)
	}
	if kind != "" {
		pick.Kind = kind
	}
	if indexOf(bizKinds, pick.Kind) < 0 {
		pick.Kind = "business_visit"
	}
	if pick.Count < 2 {
		pick.Count = 2
	}
	if pick.Count > 4 {
		pick.Count = 4
	}
	return pick, nil
}

// spawnBiz: the group brought in at the place: their car parked nearby, them walking up.
func spawnBiz(place string, x, y, z float64, pick bizPick) (string, error) {
	_, here := staffAt(place)
	models := bizModels(pick.Kind)
	if len(models) == 0 {
		return "", fmt.Errorf("no people models known yet for that")
	}
	// a car parked on a road near the place, the group next to it
	cx, cy, cz, ch, ok := 0.0, 0.0, 0.0, 0.0, false
	for _, d := range []float64{35, 50, 25, 70} {
		a := rand.Float64() * 2 * math.Pi
		if rx, ry, rz, rh, good := roadNode(x+d*math.Cos(a), y+d*math.Sin(a), z); good {
			cx, cy, cz, ch, ok = rx, ry, rz, rh, true
			break
		}
	}
	if !ok {
		cx, cy, cz = x+20, y+20, z
	}
	carMK := crewCarModel(NPC{})
	if pick.Kind == "police_inquiry" {
		for _, m := range []string{"police4", "police2"} {
			if mk := modelKeyOf(m); len(rtVehicles) == 0 || rtHas(mk) {
				carMK = mk
				break
			}
		}
	}
	if carMK != "" {
		if _, err := spawnVehAt(carMK, cx, cy, cz+0.3, ch); err != nil {
			docWrite("intel", "business event: no car ("+err.Error()+")")
		}
	}
	var ids []string
	for i := 0; i < pick.Count; i++ {
		id, err := spawnPedAt(models[rand.Intn(len(models))], cx+2.5+float64(i)*0.9, cy+1.5, cz+0.5, ch)
		if err != nil {
			continue
		}
		ids = append(ids, id)
		keepAlive(id)
		getNPC(id)
		addMemory(id, fmt.Sprintf("You're one of %s. You came to %s, %s's place, because: %s. You came to talk, not to start a fight (unless someone else does).", pick.Group, place, playerName(), pick.Purpose))
	}
	if len(ids) == 0 {
		return "", fmt.Errorf("nobody could be spawned")
	}
	leader := ids[0]
	target := "player"
	if pick.TalkTo == "employee" && len(here) > 0 {
		target = here[rand.Intn(len(here))]
	}
	tname := playerName()
	if target != "player" {
		tname = npcName(target)
	}
	// their line, made now: said the moment they're close
	trig := fmt.Sprintf("(You're the one doing the talking for %s. You just walked up to %s at %s. Why you came: %s. Your mood: %s. Open with it, specifically, in your own words: something like \"%s\".)", pick.Group, tname, place, pick.Purpose, pick.Mood, pick.Opener)
	go prepArrival(leader, trig, false)
	ev := &bizEvent{Place: place, X: x, Y: y, Z: z, Kind: pick.Kind, Group: pick.Group, Purpose: pick.Purpose, Leader: leader, IDs: ids, At: time.Now()}
	bizMu.Lock()
	bizNow = ev
	bizMu.Unlock()
	if !bizAnnounced(place) {
		noticeInfo("", "At "+place, fmt.Sprintf("%s showed up: %s", capFirst(pick.Group), pick.Purpose))
	}
	emitEvent("business_event", map[string]any{"kind": pick.Kind, "place": place, "group": pick.Group, "purpose": pick.Purpose}, leader, target,
		EmitOpts{Text: fmt.Sprintf("At %s (%s's place), %s turned up: %s", place, playerName(), pick.Group, pick.Purpose), Importance: 4, TTL: 30 * time.Minute})
	storyStart("business", pick.Group, "", tname, pick.Purpose, "they came to talk first", false)
	docWrite("intel", fmt.Sprintf("business event at %s: %s (%s), %d people, to %s", place, pick.Group, pick.Kind, len(ids), tname))
	go bizWalkUp(ev, target, trig)
	return pick.Group + ": " + pick.Purpose, nil
}

// bizWalkUp: the group walks up to who they came for; the leader's line the moment they're within earshot.
func bizWalkUp(ev *bizEvent, target, trig string) {
	time.Sleep(2 * time.Second)
	for i := 0; i < 180; i++ {
		s := currentWorld()
		if s == nil {
			time.Sleep(time.Second)
			continue
		}
		lp, ok := s.ped(ev.Leader)
		if !ok || lp.Dead {
			return
		}
		tx, ty, tz := s.Player.X, s.Player.Y, s.Player.Z
		if target != "player" {
			if t, ok := s.ped(target); ok {
				tx, ty, tz = t.X, t.Y, t.Z
			} else {
				target = "player"
			}
		}
		d := math.Hypot(lp.X-tx, lp.Y-ty)
		if d <= 12 {
			for _, id := range ev.IDs {
				sendCmd("ACT", "face", id, map[bool]string{true: noID, false: target}[target == "player"], "")
			}
			for w := 0; w < 25 && !prepReady(ev.Leader) && prepBusyNow(ev.Leader); w++ {
				time.Sleep(400 * time.Millisecond)
			}
			if !speakPrepped(ev.Leader, target) {
				requestSpeak(P1Directed, "biz-arrive", trig, 0, func(t *SpeechTurn) { npcRespondT(ev.Leader, target, trig, 0, t) })
			}
			return
		}
		if i%5 == 0 { // keep them walking up (the target may move)
			for k, id := range ev.IDs {
				sendCmd("ACT", "goto", id, noID, fmt.Sprintf("%.1f,%.1f,%.1f", tx+float64(k)*0.8, ty+1, tz))
			}
		}
		time.Sleep(time.Second)
	}
}

// bizModels: who the game can make for that kind of group, from the people ViceNet has met this save (cops for the
// police; gang members for a racket or a rival crew; people in work or business clothes otherwise), then anyone
// grown-up the game has made around you now. (2.1.62) It read only the persistent characters and then skipped
// every one of them, so it never had a single model: "Start a story" always failed.
func bizModels(kind string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(mk string) {
		if mk != "" && !seen[mk] && len(out) < 12 {
			seen[mk] = true
			out = append(out, mk)
		}
	}
	all := allNPCs()
	gangy := kind == "protection_racket" || kind == "rival_crew"
	want := []string{"business", "suit", "office", "exec", "manager", "worker", "delivery"}
	for _, x := range all {
		if x.ModelKey == "" || x.Deceased || x.VNID != "" && func() bool { _, ok := employeeByKey(x.Key); return ok }() {
			continue
		}
		hay := strings.ToLower(x.ModelName + " " + x.PedType + " " + x.Group)
		switch {
		case kind == "police_inquiry":
			if x.Police {
				add(x.ModelKey)
			}
		case gangy:
			if !x.Police && (strings.Contains(hay, "gang") || strings.Contains(hay, "thug") || strings.Contains(hay, "street")) {
				add(x.ModelKey)
			}
		default:
			if x.Police {
				continue
			}
			for _, w := range want {
				if strings.Contains(hay, w) {
					add(x.ModelKey)
					break
				}
			}
		}
	}
	if kind == "police_inquiry" && len(out) > 0 {
		return out
	}
	if len(out) < 3 { // anyone grown-up the game has made: around you now, then anyone met
		if s := currentWorld(); s != nil {
			for _, p := range s.Peds {
				if p.Human && !p.Dead && p.MK != "" && p.Grp != 0xA49E591C && !p.Follower && p.ID != "player" {
					if n := npcSnapshot(p.ID); n.Key != "" && n.VNID != "" {
						continue // never a copy of someone with a name
					}
					add(p.MK)
				}
			}
		}
		for _, x := range all {
			if x.ModelKey != "" && !x.Police && x.VNID == "" && !x.Deceased {
				add(x.ModelKey)
			}
		}
	}
	return out
}

// stockBiz: a plan without the AI (it didn't answer): fitted to the kind asked for, else a business visit.
func stockBiz(place, kind string) bizPick {
	stock := map[string]bizPick{
		"business_visit":    {Group: "two people in business clothes", Purpose: "they heard about " + place + " and want to talk about working together", TalkTo: "player", Mood: "businesslike", Opener: "You the one who runs this place? We'd like a minute."},
		"police_inquiry":    {Group: "two plainclothes detectives", Purpose: "they got a tip about what goes on at " + place + " and want to ask some questions", TalkTo: "employee", Mood: "tense", Opener: "Vice City PD. Who's in charge here?"},
		"protection_racket": {Group: "three men from a local crew", Purpose: "they want a weekly payment to keep " + place + " safe", TalkTo: "player", Mood: "threatening", Opener: "Nice spot. Be a shame if something happened to it."},
		"rival_crew":        {Group: "a rival crew", Purpose: "they're sizing up " + place + " and want to know who's backing it", TalkTo: "employee", Mood: "tense", Opener: "Who you working for? Somebody better start talking."},
		"insurance":         {Group: "an insurance assessor and an assistant", Purpose: "they're checking " + place + " for the policy", TalkTo: "employee", Mood: "businesslike", Opener: "Morning. We're here about the policy on this property."},
		"delivery":          {Group: "a delivery crew", Purpose: "they've got a big delivery for " + place + " and need someone to sign", TalkTo: "employee", Mood: "friendly", Opener: "Got a load for you. Who's signing?"},
		"inspector":         {Group: "a city inspector", Purpose: "a routine inspection of " + place, TalkTo: "employee", Mood: "businesslike", Opener: "City inspection. I'll need to look around."},
		"customer_trouble":  {Group: "two unhappy customers", Purpose: "they say they got ripped off at " + place + " and want it made right", TalkTo: "employee", Mood: "tense", Opener: "Hey! We need to talk about what happened last time."},
	}
	if kind == "" || stock[kind].Group == "" {
		kind = bizKinds[rand.Intn(len(bizKinds))]
	}
	p := stock[kind]
	p.Kind, p.Count = kind, 2+rand.Intn(2)
	return p
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// inBusinessNow: "Start a story": at the nearest of your workplaces, wherever you are. (2.1.62) Within 200 m they're
// brought in now; further away it's called like the daily ones (a notice with who and why, a pin on the place) and
// they're brought in once you get there.
func inBusinessNow(s *Snapshot) bool {
	ws := workplaces()
	if len(ws) == 0 {
		docWrite("intel", "business story: nobody works for you anywhere yet (hire someone first)")
		return false
	}
	best, bd := 0, math.MaxFloat64
	for i, w := range ws {
		if d := math.Hypot(s.Player.X-w.X, s.Player.Y-w.Y); d < bd {
			best, bd = i, d
		}
	}
	w := ws[best]
	bizMu.Lock()
	bizLastAt[strings.ToLower(w.Name)] = time.Now()
	bizMu.Unlock()
	if bd < 200 {
		if _, err := startBizEvent(w.Name, w.X, w.Y, w.Z, ""); err != nil {
			docWrite("intel", "business story at "+w.Name+": "+err.Error())
			noticeInfo("", "At "+w.Name, "Couldn't bring them in: "+err.Error())
			return false
		}
		return true
	}
	tod := fmt.Sprintf("%02d:%02d", s.Clock.H, s.Clock.M)
	pick, err := planBiz(w.Name, "", tod)
	if err != nil {
		docWrite("intel", "business story at "+w.Name+": "+err.Error())
		return false
	}
	bizMu.Lock()
	bizPlans = append(bizPlans, &bizPlan{Place: w.Name, X: w.X, Y: w.Y, Z: w.Z, Day: gameDayKey(s), Hour: s.Clock.H, Min: s.Clock.M, Pick: pick})
	bizMu.Unlock()
	bizCheck = time.Time{}
	staffNudge()
	return true
}
