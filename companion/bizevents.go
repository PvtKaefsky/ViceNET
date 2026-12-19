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

// (2.1.60) IntelEngine at your operations. While you're near a place where your employees work, now and then
// someone turns up there, picked to fit what goes on there (the roles and descriptions of the people you've put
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
	if bizNow == nil || time.Since(bizNow.At) > 20*time.Minute {
		return nil
	}
	return [][4]string{{fmt.Sprintf("%.1f", bizNow.X), fmt.Sprintf("%.1f", bizNow.Y), fmt.Sprintf("%.1f", bizNow.Z), bizNow.Group + " at " + bizNow.Place}}
}

// bizNote: your companions know what's going on at your place.
func bizNote(n NPC) []string {
	bizMu.Lock()
	defer bizMu.Unlock()
	if bizNow == nil || time.Since(bizNow.At) > 20*time.Minute || !isCompanionNPC(n) {
		return nil
	}
	return []string{fmt.Sprintf("At %s, one of %s's places of business, %s turned up %s ago: %s.", bizNow.Place, playerName(), bizNow.Group, humanAgo(bizNow.At), bizNow.Purpose)}
}

func bizTick(s *Snapshot) {
	ip := pluginByID("intel")
	if ip == nil || !pluginEnabled("intel") || !ip.on("story_business") || s == nil || time.Since(bizCheck) < time.Minute {
		return
	}
	bizCheck = time.Now()
	if s.Player.Wanted > 0 || combatActive("player") || s.Player.Interior != 0 {
		return
	}
	bizMu.Lock()
	busy := bizNow != nil && time.Since(bizNow.At) < 15*time.Minute
	bizMu.Unlock()
	if busy {
		return
	}
	every := time.Duration(ip.num("story_business_every_min")) * time.Minute
	if every < 5*time.Minute {
		every = 5 * time.Minute
	}
	for _, w := range workplaces() {
		if math.Hypot(s.Player.X-w.X, s.Player.Y-w.Y) > 160 {
			continue
		}
		bizMu.Lock()
		last := bizLastAt[strings.ToLower(w.Name)]
		bizMu.Unlock()
		if time.Since(last) < every {
			continue
		}
		// about once in every "every" minutes while you're there
		if rand.Float64() > 1.0/math.Max(1, every.Minutes()) && !last.IsZero() {
			continue
		}
		bizMu.Lock()
		bizLastAt[strings.ToLower(w.Name)] = time.Now()
		bizMu.Unlock()
		go startBizEvent(w.Name, w.X, w.Y, w.Z, "")
		return
	}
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

// startBizEvent: the AI picks who turns up (kind "" = its choice), then they're brought in.
func startBizEvent(place string, x, y, z float64, kind string) (string, error) {
	all, here := staffAt(place)
	if len(all) == 0 {
		return "", fmt.Errorf("nobody works at %s", place)
	}
	var staffLines []string
	for _, e := range all {
		staffLines = append(staffLines, fmt.Sprintf("%s: %s (%s)", e.Name, e.Role, e.Desc))
	}
	s := currentWorld()
	tod := ""
	if s != nil {
		tod = fmt.Sprintf("%02d:%02d", s.Clock.H, s.Clock.M)
	}
	prompt := fmt.Sprintf(`%s runs an operation at %s (Vice City, GTA VI). The people working there:
%s
Time: %s. Pick ONE believable thing that happens now: a small group turns up there. Fit it to what the place is (from the roles and descriptions): a legit business gets businessmen, investors, inspectors, insurance, a big delivery, customers; a shady one gets the police asking questions, a gang wanting protection money, a rival crew sizing it up, a supplier. They come to TALK first, not to attack.
Kinds: %s%s.
Answer only JSON: {"kind":"...","group":"who they are, short (e.g. 'three men from a rival crew')","count":2-4,"purpose":"why they came, specific, one sentence","talk_to":"player or employee","mood":"friendly | businesslike | tense | threatening","opener":"the first thing their leader says when they walk up, in their own voice, one or two sentences"}`,
		playerName(), place, strings.Join(staffLines, "\n"), tod, strings.Join(bizKinds, ", "),
		map[bool]string{true: " (use: " + kind + ")", false: ""}[kind != ""])
	out, err := chat("decisions", withLang([]Msg{{Role: "user", Content: prompt}}), "IntelEngine")
	if err != nil {
		out, err = chat("default", withLang([]Msg{{Role: "user", Content: prompt}}), "IntelEngine")
		if err != nil {
			return "", err
		}
	}
	var pick struct {
		Kind    string `json:"kind"`
		Group   string `json:"group"`
		Count   int    `json:"count"`
		Purpose string `json:"purpose"`
		TalkTo  string `json:"talk_to"`
		Mood    string `json:"mood"`
		Opener  string `json:"opener"`
	}
	if json.Unmarshal([]byte(looseJSON(out)), &pick) != nil || pick.Group == "" || pick.Purpose == "" {
		return "", fmt.Errorf("the event couldn't be planned")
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
	noticeInfo("", "At "+place, fmt.Sprintf("%s showed up: %s", capFirst(pick.Group), pick.Purpose))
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

// bizModels: who the game can make for that kind of group, from the people ViceNet has met (cops for the police;
// the gang's own for a racket or a rival crew; people in work or business clothes otherwise).
func bizModels(kind string) []string {
	if kind == "police_inquiry" {
		return policeModels()
	}
	var out []string
	want := []string{"business", "suit", "office", "exec", "manager", "worker", "delivery"}
	gangy := kind == "protection_racket" || kind == "rival_crew"
	for _, x := range personas() {
		if x.ModelKey == "" || x.Police || x.VNID != "" {
			continue
		}
		hay := strings.ToLower(x.ModelName + " " + x.PedType + " " + x.Group)
		if gangy {
			if strings.Contains(hay, "gang") || strings.Contains(hay, "thug") || strings.Contains(hay, "street") {
				out = append(out, x.ModelKey)
			}
			continue
		}
		for _, w := range want {
			if strings.Contains(hay, w) {
				out = append(out, x.ModelKey)
				break
			}
		}
		if len(out) >= 10 {
			break
		}
	}
	if len(out) == 0 { // anyone grown-up the game has made near here
		for _, x := range personas() {
			if x.ModelKey != "" && !x.Police && x.VNID == "" {
				out = append(out, x.ModelKey)
				if len(out) >= 10 {
					break
				}
			}
		}
	}
	return out
}

func capFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// inBusinessNow: "Start a story" at the nearest workplace of yours (within 300 m).
func inBusinessNow(s *Snapshot) bool {
	best, bd := -1, 300.0
	ws := workplaces()
	for i, w := range ws {
		if d := math.Hypot(s.Player.X-w.X, s.Player.Y-w.Y); d < bd {
			best, bd = i, d
		}
	}
	if best < 0 {
		return false
	}
	w := ws[best]
	bizMu.Lock()
	bizLastAt[strings.ToLower(w.Name)] = time.Now()
	bizMu.Unlock()
	_, err := startBizEvent(w.Name, w.X, w.Y, w.Z, "")
	return err == nil
}
