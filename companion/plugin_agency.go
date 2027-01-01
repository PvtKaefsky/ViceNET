package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// (2.1.35) Agency works in the background now: its lenses ask on their own clocks and line up what they find
// (a topic for one companion, or a conversation between two people) in a queue. Nobody is cued to speak by
// Agency itself: the Game Master's ticks take from the queue (companion check-ins and NPC scenes), so a lined-up
// topic replaces the Game Master's own guess and its decision call. With the Game Master off, Agency cues on its
// own as before.
//
// Agency (Plugin Hub; after AgencyEngine for SkyrimNet): companions bring things up on their own instead of only
// reacting. Each "lens" asks one question on its own clock; the answer is usually nobody (silence by default).
// When someone has something, that companion gets a private stage direction (only in their own prompt, not an
// event others see) and a cue to raise it with the player. Proposals stay open until the conversation shows
// they happened or were refused.

type agLens struct{ ID, Name, Question string }

var agBuiltinLenses = []agLens{
	// (2.0.68) "aspiration" (their own agenda) made companions push errands: now a story from their life
	{"aspiration", "Stories", "Is there a short story from one of their own lives that what's happening right now would honestly bring to mind (something funny, wild, embarrassing or touching that happened to them or someone they know)? It has to connect to something the player can see is going on. The player wasn't there and has never heard it: it's told as new, never as something they talked about before."},
	{"observation", "Observation", "Is something actually listed under Where and when or Recent events worth a quick remark from one of them (a person, a car, the place, something that just happened)? Only what's listed: nothing they'd have to make up."},
	{"relationship", "Relationship", "Does one of them have a feeling about someone present (the player or another companion) that something recent gives them a reason to say now: thanks for something, a grudge about something, worry, attraction? Name what it's about."},
	// (2.0.68) only building on a plan the player brought up: no food runs, errands or new destinations of their own
	{"activity", "Activity", "Did the player mention a plan in the recent conversation, and does one of them have something to add to THAT plan (an idea for it, something they know about the place, how to go about it)? If the player hasn't mentioned a plan: none."},
	{"curiosity", "Curiosity", "Does one of them have a genuine question about the player (their past, what they're up to, why they did something) that something recent prompts?"},
	// (2.1.35) for the Game Master's scenes: two people talking with each other
	{"conversation", "Conversation", "Would two of them (two companions, or a companion and someone close by they know) naturally say a few lines to each other right now about something that really happened: something listed under Recent events or Recent conversation, something from a companion's \"what happened while you were with\" list, the place you're at, or (for two who work together) their work? Gossip only about something that really happened. Name both and the topic."},
}

// agLined (2.1.35): what the lenses found, waiting for the Game Master.
type agLined struct {
	ID              int
	Speaker, With   string // ids; With: another person for a conversation ("" = to the player)
	Lens, Direction string
	Proposal        bool
	At              time.Time
}

var (
	agQueue []*agLined
	agSeq   int
)

// agPrune: drops lined-up items older than 15 minutes or whose people are gone (caller holds agMu).
func agPrune(s *Snapshot) {
	keep := agQueue[:0]
	for _, q := range agQueue {
		if time.Since(q.At) > 15*time.Minute {
			continue
		}
		if s != nil {
			if p, ok := s.ped(q.Speaker); !ok || p.Dead || s.distToPlayer(p) > nearbyR()+10 {
				continue
			}
			if q.With != "" {
				if p, ok := s.ped(q.With); !ok || p.Dead {
					continue
				}
			}
		}
		keep = append(keep, q)
	}
	agQueue = keep
}

// agTakeFor (2.1.35): the Game Master's companion check-in takes the oldest lined-up item for one of these
// people (a topic to raise, or a conversation with someone here). Its private direction goes into their prompt.
func agTakeFor(ids map[string]bool, wantConv bool) *agLined {
	if !pluginEnabled("agency") {
		return nil
	}
	s := currentWorld()
	agMu.Lock()
	defer agMu.Unlock()
	agPrune(s)
	for i, q := range agQueue {
		if !ids[q.Speaker] || (wantConv && q.With == "") || (q.With != "" && !wantConv && !ids[q.With]) {
			continue
		}
		agQueue = append(agQueue[:i], agQueue[i+1:]...)
		agUseLocked(q)
		return q
	}
	return nil
}

// agTakePair (2.1.35): the oldest lined-up conversation whose two people pass ok (they're a pair right here).
func agTakePair(ok func(a, b string) bool) *agLined {
	if !pluginEnabled("agency") {
		return nil
	}
	agMu.Lock()
	defer agMu.Unlock()
	agPrune(currentWorld())
	for i, q := range agQueue {
		if q.With != "" && ok(q.Speaker, q.With) {
			agQueue = append(agQueue[:i], agQueue[i+1:]...)
			agUseLocked(q)
			return q
		}
	}
	return nil
}

// agUseLocked: the item is being used now: it's on their mind (prompt), buried, and proposals tracked.
func agUseLocked(q *agLined) {
	t := agTopic{NPC: q.Speaker, Name: npcName(q.Speaker), Lens: q.Lens, Direction: q.Direction, Proposal: q.Proposal, At: time.Now()}
	agCarry[q.Speaker] = t
	agBury(t.Name, t.Direction)
	if q.Proposal {
		agOpen = append(agOpen, &t)
	}
	agLastCue = time.Now()
	agNPCLast[q.Speaker] = time.Now()
}

// agQueuedLens: a lens already has something waiting (it doesn't ask again until that's used or expires).
func agQueuedLens(lens string) bool {
	for _, q := range agQueue {
		if q.Lens == lens {
			return true
		}
	}
	return false
}

type agTopic struct {
	NPC, Name, Lens, Direction string
	Proposal                   bool
	At                         time.Time
	Resolved                   string
}

var (
	agMu      sync.Mutex
	agNext    = map[string]time.Time{}
	agCool    = map[string]time.Time{}
	agLastCue time.Time
	agCarry   = map[string]agTopic{} // npc id -> what's on their mind (expires)
	agOpen    []*agTopic
	agStats   = map[string][2]int{} // lens -> carried, quiet
	agLastRes time.Time
	// (2.0.9) one ask in flight at a time (several used to finish within seconds of each other and all speak),
	// and "something to do together" kept rare
	agAsking  bool
	agLastAct time.Time // last time the activity lens actually put a suggestion in someone's mouth
	// (1.31) buried topics: everything already raised, by anyone. Never raised again by any companion.
	agBuried     []string
	agNPCLast    = map[string]time.Time{} // (2.0.16) when each companion last got a topic
	agBuriedLoad bool
)

func agFile() string { return filepath.Join(chainDir(), "plugin_agency.json") }

// agBury records a topic as done for good (caller holds agMu).
func agBury(npcName, direction string) {
	agLoadBuried()
	agBuried = append(agBuried, npcName+": "+truncate(direction, 220))
	if len(agBuried) > 60 {
		agBuried = agBuried[len(agBuried)-60:]
	}
	b, err := json.MarshalIndent(map[string]any{"Buried": agBuried}, "", " ")
	storeWrite(agFile(), b, err)
}

func agLoadBuried() {
	if agBuriedLoad {
		return
	}
	agBuriedLoad = true
	if b, err := storeRead(agFile()); err == nil {
		var st struct{ Buried []string }
		if storeDecode(agFile(), b, &st) {
			agBuried = st.Buried
		}
	}
}

func agBuriedText() string {
	agMu.Lock()
	defer agMu.Unlock()
	agLoadBuried()
	if len(agBuried) == 0 {
		return "(none yet)"
	}
	start := 0
	if len(agBuried) > 30 {
		start = len(agBuried) - 30
	}
	return "- " + strings.Join(agBuried[start:], "\n- ")
}

func agLenses(p *Plugin) []agLens {
	var out []agLens
	for _, l := range agBuiltinLenses {
		if p.on("lens_" + l.ID) {
			out = append(out, l)
		}
	}
	for i, line := range strings.Split(p.str("custom_lenses"), "\n") {
		if i >= 3 {
			break
		}
		if name, q, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(q) != "" {
			out = append(out, agLens{"custom" + fmt.Sprint(i+1), strings.TrimSpace(name), strings.TrimSpace(q)})
		}
	}
	return out
}

func init() {
	registerPlugin(&Plugin{
		ID: "agency", Name: "Agency", Inspired: "AgencyEngine (SkyrimNet)",
		Description: "Gives your companions things to bring up on their own, so they don't only answer you. A \"lens\" is one kind of topic Agency looks for (a story from their life, something they notice, a feeling about someone, a question about you, two of them talking). Every so often each switched-on lens asks the AI: does anyone here have something like this worth saying right now? Usually the answer is no. When it's yes, the topic waits in a short queue until the Game Master gives that person a moment to say it (with the Game Master off, Agency cues it itself in a quiet moment). Nothing is said during a fight.",
		Settings: []PluginSetting{
			{Key: "lens_aspiration", Label: "Topic: a story from their life", Help: "A short story of theirs that what's happening right now brings to mind.", Type: "bool", Default: true},
			{Key: "lens_observation", Label: "Topic: something they notice", Help: "A quick remark about something that's really there or just happened (never made-up details).", Type: "bool", Default: true},
			{Key: "lens_relationship", Label: "Topic: how they feel about someone", Help: "Thanks, a grudge, worry or attraction toward you or another companion, when something recent gives a reason.", Type: "bool", Default: true},
			{Key: "lens_activity", Label: "Topic: adding to your plan", Help: "Only adds to a plan you mentioned; never a food run, errand or new destination of their own.", Type: "bool", Default: true},
			{Key: "lens_curiosity", Label: "Topic: a question about you", Help: "A real question about you that something recent prompts (never one they already asked).", Type: "bool", Default: true},
			{Key: "custom_lenses", Label: "Extra topics of your own (optional)", Help: "Add up to 3 kinds of topic of your own, one per line, as Name: the question Agency asks the AI about your companions. Example: Money: Is one of them worried about money because of something that just happened? Leave empty if you don't need any.", Type: "textarea", Default: ""},
			{Key: "interval_min", Label: "Each topic kind is looked for every (real minutes)", Type: "number", Default: 12.0, Min: 1, Max: 60, Step: 1},
			{Key: "cooldown_min", Label: "After a topic is used, that kind waits (real minutes)", Type: "number", Default: 25.0, Min: 0, Max: 120, Step: 1},
			{Key: "cue_gap_s", Label: "At least (real seconds) between cues, party-wide", Type: "number", Default: 300.0, Min: 10, Max: 1800, Step: 10},
			{Key: "npc_gap_min", Label: "One person brings something up at most every (real minutes)", Help: "The same companion doesn't start topic after topic.", Type: "number", Default: 12.0, Min: 1, Max: 120, Step: 1},
			{Key: "lull_s", Label: "Only in a lull: nobody's talked to them for (real seconds)", Help: "(2.0.16) While you're talking with someone, the conversation runs itself; Agency waits for a quiet moment.", Type: "number", Default: 75.0, Min: 0, Max: 600, Step: 5},
			{Key: "forcing", Label: "Forcing chance (0-1)", Help: "Chance that a \"nobody has anything\" answer still has someone say something short. 0 = only when there's a real reason. Never for plans or two-person conversations.", Type: "number", Default: 0.0, Min: 0, Max: 1, Step: 0.05},
			{Key: "activity_gap_min", Label: "Activity lens: at least (minutes) between suggestions", Help: "(2.0.9) \"Let's go do something\" is kept rare: a suggestion, then nothing of the kind for this long.", Type: "number", Default: 20.0, Min: 5, Max: 180, Step: 5},
			{Key: "activity_chance", Label: "Activity lens: chance it asks when it's due (0-1)", Help: "(2.0.9) Even when it's due it usually stays quiet, so plans come up now and then, not on a clock.", Type: "number", Default: 0.3, Min: 0, Max: 1, Step: 0.05},
			{Key: "lens_conversation", Label: "Topic: two of them talk", Help: "Two people (two companions, or a companion and someone close by) and what they'd say to each other, for the Game Master's scenes. Kept short (see the line limit below).", Type: "bool", Default: true},
			{Key: "queue_max", Label: "Topics waiting their turn: at most", Help: "Topics found wait here (15 minutes at most) until the Game Master gives someone a moment to say them. A kind of topic with something waiting isn't looked for again.", Type: "number", Default: 2.0, Min: 1, Max: 12, Step: 1},
			{Key: "conversation_lines", Label: "Two-person talks from Agency: at most (lines)", Help: "(2.1.40) How many lines a conversation Agency lined up runs, in all, before it ends (the Game Master's own scenes keep their own limit).", Type: "number", Default: 4.0, Min: 2, Max: 10, Step: 1},
			{Key: "include_friends", Label: "Also persistent friends nearby (not only followers)", Type: "bool", Default: true},
		},
		Tick: agTick, Context: agContext, Status: agStatus,
		Command: func(p *Plugin, cmd string, args map[string]string) (any, error) {
			if cmd == "ask_now" {
				agMu.Lock()
				for k := range agNext {
					agNext[k] = time.Now()
				}
				agLastCue = time.Time{}
				agMu.Unlock()
				return "looking for topics now", nil
			}
			if cmd == "use_now" { // (2.1.36) test: the oldest lined-up item is said now
				ids := map[string]bool{}
				for _, c := range agCompanions(p) {
					ids[c.ID] = true
				}
				q := agTakeFor(ids, false)
				if q == nil {
					q = agTakeFor(ids, true)
				}
				if q == nil {
					return "nothing lined up for anyone here", nil
				}
				agSpeakLined(q)
				return npcName(q.Speaker) + " brings it up now", nil
			}
			if cmd == "clear_queue" {
				agMu.Lock()
				n := len(agQueue)
				agQueue = nil
				agMu.Unlock()
				return fmt.Sprintf("dropped %d lined-up item(s)", n), nil
			}
			return nil, fmt.Errorf("unknown command %q", cmd)
		},
	})
}

func agCompanions(p *Plugin) []Ped {
	return pluginNPCsNear(nearbyR(), func(x Ped) bool {
		if x.Follower || x.Guard {
			return true
		}
		if p.on("include_friends") {
			n := npcSnapshot(x.ID)
			lv := relationLevel(getRelation(n.Key, "player"))
			return n.VNID != "" && (lv == "friend" || lv == "close friend" || lv == "confidant" || lv == "partner")
		}
		return false
	})
}

func agTick(p *Plugin) {
	now := time.Now()
	agMu.Lock()
	for id, t := range agCarry {
		if now.Sub(t.At) > 4*time.Minute {
			delete(agCarry, id)
		}
	}
	agPrune(currentWorld())
	full := len(agQueue) >= int(max(1, p.num("queue_max")))
	asking := agAsking
	agMu.Unlock()
	agResolve(p)
	// (2.1.35) the Game Master off: Agency cues what's lined up itself, in a lull, as it used to
	if !gmTakesAgency() && !fightAround(currentWorld()) {
		agCueDirect(p)
	}
	// background: asking doesn't wait for a lull (nobody speaks from it); not while you're mid-conversation
	if asking || full || p0Active.Load() > 0 || holdingForReply() || fightAround(currentWorld()) { // (2.1.40) not in a fight
		return
	}
	var comps []Ped
	for _, c := range agCompanions(p) {
		n := npcSnapshot(c.ID)
		agMu.Lock()
		last := agNPCLast[c.ID]
		agMu.Unlock()
		if time.Since(last) < time.Duration(p.num("npc_gap_min")*float64(time.Minute)) {
			continue
		}
		_ = n
		if justPlacedNear(c.ID) && !(n.Following || n.Guard) { // (2.0.38) put near you: you go to them
			continue
		}
		comps = append(comps, c)
	}
	if len(comps) == 0 {
		return
	}
	iv := time.Duration(p.num("interval_min") * float64(time.Minute))
	for _, l := range agLenses(p) {
		agMu.Lock()
		due := agNext[l.ID].IsZero() || now.After(agNext[l.ID])
		cool := now.Before(agCool[l.ID])
		if due {
			agNext[l.ID] = now.Add(iv)
		}
		agMu.Unlock()
		if !due || cool {
			continue
		}
		agMu.Lock()
		queued := agQueuedLens(l.Name)
		agMu.Unlock()
		if queued {
			continue
		}
		if l.ID == "conversation" && len(comps) < 1 {
			continue
		}
		// (2.0.8) already on the way somewhere (a ride in progress, or about to be once the destination's
		// settled): don't pitch a brand new activity mid-trip. The other lenses (aspiration, relationship,
		// curiosity) are just something to bring up, not a competing plan, so they're still fine here.
		if l.ID == "activity" && !agActivityOK(p) {
			continue
		}
		agMu.Lock()
		agAsking = true
		agMu.Unlock()
		go func(l agLens) {
			defer func() { agMu.Lock(); agAsking = false; agMu.Unlock() }()
			agAsk(p, l, comps)
		}(l)
		return // one ask at a time
	}
}

func agAsk(p *Plugin, l agLens, comps []Ped) {
	s := currentWorld()
	if s == nil {
		return
	}
	var people []string
	byName := map[string]string{}
	for _, c := range comps {
		n := npcSnapshot(c.ID)
		l := fmt.Sprintf("- %s: %s", n.Name, truncate(strings.ReplaceAll(bioText(n), "\n", " "), 400))
		if k := playerKnownText(n); k != "" {
			l += "\n  " + strings.ReplaceAll(k, "\n", "\n  ") // (2.0.16) what they already know / already asked
		}
		if tg := togetherNote(n); len(tg) > 0 { // (2.1.90) how long with the player, and what happened together
			l += "\n  " + strings.ReplaceAll(strings.Join(tg, "\n"), "\n", "\n  ")
		}
		if mv := experienceAgencyContext(n.Key); len(mv) > 0 { // (2.5.5) what their experiences make them want or worry about
			l += "\n  On their mind (from what really happened): " + strings.Join(mv, " ")
		}
		people = append(people, l)
		byName[strings.ToLower(n.Name)] = c.ID
	}
	ride, inRide := playerRideNow()
	committed := ""
	if inRide {
		what := "driving " + playerName() + " somewhere right now"
		if ride.DestName != "" {
			what = "driving " + playerName() + " to " + ride.DestName + " right now"
		}
		committed = "\nAlready in progress: " + what + ". Whatever comes up should fit that (conversation, catching up, something on their mind), not compete with it - don't propose a different activity or destination; that can wait until this trip's over."
	}
	others := ""
	if l.ID == "conversation" && s != nil { // people close by they could talk with (beyond the companions)
		var o []string
		for _, x := range s.Peds {
			if len(o) >= 4 {
				break
			}
			if x.Human && !x.Dead && !x.Follower && !x.Guard && x.PC == 0 && s.distToPlayer(x) <= 12 {
				if n := npcSnapshot(x.ID); n.Name != "" && n.Name != "someone" {
					o = append(o, "- "+n.Name+": "+truncate(describePersona(n), 160))
					byName[strings.ToLower(n.Name)] = x.ID
				}
			}
		}
		if len(o) > 0 {
			others = "\n\n## Others close by\n" + strings.Join(o, "\n")
		}
	}
	// (2.1.45) the player is right there with them: a topic that's about the player (or anyone else close by)
	// would be talking about them behind their back, in front of them
	ids := make([]string, 0, len(comps))
	for _, c := range comps {
		ids = append(ids, c.ID)
	}
	heardNow := heardAround(s.Player.X, s.Player.Y, s.Player.Z, 10, 10*time.Minute)
	playerHere := false
	if note := earshotNote(s, ids, ""); note != "" {
		committed += "\n" + note + " So a conversation between two of them is never about " + playerName() + " or anyone else within earshot; anything about " + playerName() + " is said TO " + playerName() + "."
		playerHere = true
		if l.ID == "conversation" { // (2.2.21) two people talking between themselves don't rehash what the player just said, in front of them
			heardNow = withoutPlayerTalk(heardNow)
		}
	}
	prompt := fmt.Sprintf(`%s

You decide whether one of %s's companions brings something up on their own right now.
Lens (%s): %s

## Companions
%s%s

## Where and when
%s%s

## Recent conversation
%s

## Recent events
%s

## Buried topics (already raised; by ANYONE, never again)
%s

Reply with JSON only: {"speaker": "exact name, or none", "with": "for a conversation lens: the exact name of the other person they talk with; otherwise empty", "direction": "ONE short sentence, second person, saying what they bring up and why now (for a conversation: the topic the two of you talk about)", "proposal": true if they will propose doing something}
Think like the player standing there: would this topic make sense to them right now, coming from this person? If they'd wonder "why are you bringing that up?", answer none. Silence is fine and usually right.
Something that happened while they were with %[2]s (listed under each companion) comes first, if it's notable enough to talk about (a robbery, a fight, a close call, somewhere you got to): small stuff isn't, and then the answer is none. Nothing else they did "together" with %[2]s happened: never a night out, a trip or a job together that isn't listed there.
The topic has to come from something real: the recent conversation, the recent events, the place, or the person's own life and relationships. Never invent things in the scene (a parked van, someone watching, a strange noise, a suspicious car) that aren't listed above, and never build a mystery or a stakeout out of an ordinary object.
The direction is the topic in one plain sentence (at most 25 words), not a scene description: no setting the stage, no describing light, weather or where people are leaning.
It's something to bring up in a line or two, not a whole storyline.
Things they already did lately are done (a drink they got, a stop they made): don't send them to do it again.
Being together is the point. Never their own errand, food, drinks or going somewhere else (least of all right after you got somewhere): only what builds on a plan the player brought up.
Never a question whose answer they already have (listed under each companion: what the player told them) or one they already asked: that's the most annoying thing a companion can do. A plan or suggestion right after another one is also too much: if they just made plans, answer none.
Never pick a buried topic or a reworded version of one, for any companion (another person raising the same thing is still a repeat). Pick something new or answer none.
A proposal is a question or a suggestion the player can turn down. Never assume the player agreed to anything, said yes earlier, or owes anyone: nothing is planned until they say so. Nobody feels guilty or awkward about the player waiting while they do something: friends wait for each other, no tension about it.`,
		renderPrompt("setting", nil), playerName(), l.Name, l.Question, strings.Join(people, "\n"), others, worldContext(s), committed,
		dialogueText(heardNow), eventLines(recentEvents("", 5)), agBuriedText())
	out, err := chat("default", []Msg{{Role: "user", Content: prompt}}, "Agency: "+l.Name)
	var r struct {
		Speaker, With, Direction string
		Proposal                 bool
	}
	if err == nil {
		_ = json.Unmarshal([]byte(jsonObjRe.FindString(out)), &r)
	}
	id := byName[strings.ToLower(strings.TrimSpace(r.Speaker))]
	if id == "" && l.ID != "activity" && l.ID != "conversation" && rand.Float64() < p.num("forcing") && len(comps) > 0 {
		id = comps[rand.Intn(len(comps))].ID
		r.Direction = "If something real from the last few minutes is on your mind (" + strings.ToLower(l.Name) + "), bring it up in a line; if not, a short remark about what's going on is enough."
	}
	r.Direction = truncate(strings.TrimSpace(r.Direction), 240) // (2.1.40) a topic, not a scene
	agMu.Lock()
	st := agStats[l.ID]
	if id == "" || strings.TrimSpace(r.Direction) == "" {
		st[1]++
		agStats[l.ID] = st
		agMu.Unlock()
		return
	}
	st[0]++
	agStats[l.ID] = st
	if l.ID == "activity" {
		agLastAct = time.Now()
	}
	with := ""
	if l.ID == "conversation" {
		with = byName[strings.ToLower(strings.TrimSpace(r.With))]
		if with == "" || with == id {
			agMu.Unlock()
			return // a conversation needs two people here
		}
		// (2.2.21) not someone still talking with the player (they're busy with you), and not a talk about what the
		// player just said while the player stands there
		if (!npcSnapshot(with).Following && !npcSnapshot(with).Guard && inPlayerConvo(s, with)) || (playerHere && topicFromPlayerTalk(r.Direction)) {
			st[0]--
			st[1]++
			agStats[l.ID] = st
			agMu.Unlock()
			publish("gm", "Agency", "Not lined up (about what "+playerName()+" just said, or with someone still talking to "+playerName()+"): "+truncate(r.Direction, 120), nil)
			return
		}
		// the companion starts it (the Game Master's check-ins go by companions)
		isComp := func(x string) bool {
			for _, c := range comps {
				if c.ID == x {
					return true
				}
			}
			return false
		}
		if !isComp(id) && isComp(with) {
			id, with = with, id
		}
	}
	agSeq++
	q := &agLined{ID: agSeq, Speaker: id, With: with, Lens: l.Name, Direction: strings.TrimSpace(r.Direction), Proposal: r.Proposal, At: time.Now()}
	agQueue = append(agQueue, q)
	agCool[l.ID] = time.Now().Add(time.Duration(p.num("cooldown_min") * float64(time.Minute)))
	agMu.Unlock()
	who := npcName(id)
	if with != "" {
		who += " & " + npcName(with)
	}
	publish("gm", "Agency", fmt.Sprintf("Lined up for the Game Master: %s (%s): %s", who, l.Name, q.Direction), nil)
}

// gmTakesAgency: the Game Master is on and takes what Agency lines up (else Agency cues by itself).
func gmTakesAgency() bool { c := C(); return c.GameMaster && c.GMFollowers }

// agCueDirect (2.1.35): the Game Master off: the oldest lined-up topic is cued here, in a lull, with the old gaps.
func agCueDirect(p *Plugin) {
	agMu.Lock()
	gapOK := time.Since(agLastCue) >= time.Duration(p.num("cue_gap_s"))*time.Second
	agMu.Unlock()
	if !gapOK || speechBusy() || p0Active.Load() > 0 || storyTalking() || holdingForReply() ||
		time.Since(lastPlayerLineAt()) < time.Duration(p.num("lull_s"))*time.Second {
		return
	}
	ids := map[string]bool{}
	for _, c := range agCompanions(p) {
		ids[c.ID] = true
	}
	q := agTakeFor(ids, false)
	if q == nil {
		if q = agTakeFor(ids, true); q == nil {
			return
		}
	}
	agSpeakLined(q)
}

// agSpeakLined: the lined-up item is said now (by the Game Master's check-in, or Agency itself).
func agSpeakLined(q *agLined) {
	publish("gm", "Game Master", fmt.Sprintf("%s brings up what's on their mind (Agency: %s)", npcName(q.Speaker), q.Lens), nil)
	id, to := q.Speaker, "player"
	trig := "(Something's on your mind and you bring it up now, in your own words, to " + playerName() + ". Don't announce it; just start talking. If it's a suggestion, ask: they haven't agreed to anything yet.)"
	if q.Lens == "Stories" { // (2.1.75) "you remember the Robinson file?": a story they've never heard, told as new
		trig = "(A story from your own life comes to mind and you tell it to " + playerName() + " now, in your own words. " + playerName() + " wasn't there and has never heard it: tell it as new (\"I had this client once…\"), never \"you remember…\" or as if you talked about it before. Don't announce it; just start talking.)"
	}
	if q.With != "" {
		to = q.With
		trig = "(You start talking with " + npcName(q.With) + " about what's on your mind (it's in your notes), naturally, in your own words. Don't announce it. Anyone within earshot hears it: don't talk about them as if they weren't there.)"
	}
	requestSpeak(P1Directed, "agency", trig, 0, func(ts *SpeechTurn) { npcRespondT(id, to, trig, 1, ts) })
}

// agActivityOK (2.0.9): "something to do together" only now and then, and never over the top of something
// already going on: not within activity_gap_min of the last one, only activity_chance of the times it's due,
// not while an earlier suggestion is still open, not mid-ride or with a visit on its way, not with a plan
// already made for the next couple of hours, not while the player's wanted or fighting.
func agActivityOK(p *Plugin) bool {
	agMu.Lock()
	recent := time.Since(agLastAct) < time.Duration(p.num("activity_gap_min")*float64(time.Minute))
	open := false
	for _, t := range agOpen {
		if t.Resolved == "" {
			open = true
		}
	}
	agMu.Unlock()
	if recent || open || rand.Float64() >= p.num("activity_chance") {
		return false
	}
	if _, inRide := playerRideNow(); inRide {
		return false
	}
	if anyCompanionActivity() { // (2.5.8) a companion is on Mingle or Sandbox: nothing suggested over it
		return false
	}
	if s := currentWorld(); s != nil && (s.Player.Wanted > 0 || s.Player.Combat) {
		return false
	}
	visitMu.Lock()
	for _, v := range visits {
		if v.State != "arrived" && v.State != "failed" && time.Since(v.Started) < 10*time.Minute {
			visitMu.Unlock()
			return false
		}
	}
	visitMu.Unlock()
	if now, ok := gameNowT(); ok {
		phoneMu.Lock()
		for _, m := range phoneData.Meetings {
			if m.State == "scheduled" && m.At.After(now) && m.At.Sub(now) < 2*time.Hour {
				phoneMu.Unlock()
				return false
			}
		}
		phoneMu.Unlock()
	}
	return true
}

// agResolve: open proposals are checked against the conversation every few minutes (happened / refused / open).
func agResolve(p *Plugin) {
	agMu.Lock()
	if len(agOpen) == 0 || time.Since(agLastRes) < 4*time.Minute {
		agMu.Unlock()
		return
	}
	agLastRes = time.Now()
	open := append([]*agTopic(nil), agOpen...)
	agMu.Unlock()
	go func() {
		var list []string
		for i, t := range open {
			list = append(list, fmt.Sprintf("%d. %s proposed: %s", i+1, t.Name, t.Direction))
		}
		out, err := chatMin("meta", []Msg{{Role: "user", Content: "Recent conversation:\n" + strings.Join(recentDialogueState(30), "\n") +
			"\n\nOpen proposals:\n" + strings.Join(list, "\n") + "\n\nFor each, did it happen, was it refused, or is it still open? Reply JSON only: {\"1\": \"happened|refused|open\", ...}"}}, "Agency resolve", 400)
		if err != nil {
			return
		}
		var m map[string]string
		_ = json.Unmarshal([]byte(jsonObjRe.FindString(out)), &m)
		agMu.Lock()
		defer agMu.Unlock()
		for i, t := range open {
			v := m[fmt.Sprint(i+1)]
			if v == "happened" || v == "refused" || time.Since(t.At) > time.Hour {
				t.Resolved = firstNonEmpty(v, "expired")
			}
		}
		agOpen = slices.DeleteFunc(agOpen, func(t *agTopic) bool { return t.Resolved != "" })
	}()
}

func agContext(p *Plugin, id string) []string {
	agMu.Lock()
	defer agMu.Unlock()
	var out []string
	if t, ok := agCarry[id]; ok {
		out = append(out, "(private, only you know) "+t.Direction)
	}
	for _, t := range agOpen {
		if t.NPC == id {
			out = append(out, "You suggested this earlier and "+playerName()+" has NOT agreed to it: "+truncate(t.Direction, 200)+". Don't act as if they did, and don't bring it up again unless they do.")
		}
	}
	// (2.5.5) what their experiences give them reason to want (concerns, commitments): motivation, never an action
	if k := memKey(id); k != "" {
		for _, l := range experienceAgencyContext(k) {
			out = append(out, "(your own concern, from what really happened) "+l)
		}
	}
	return out
}

func agStatus(p *Plugin) map[string]any {
	agMu.Lock()
	defer agMu.Unlock()
	lenses := []map[string]any{}
	for _, l := range agLenses(p) {
		st := agStats[l.ID]
		next := "now"
		if t := agNext[l.ID]; time.Until(t) > 0 {
			next = time.Until(t).Round(time.Second).String()
		}
		lenses = append(lenses, map[string]any{"kind of topic": l.Name, "found something": st[0], "found nothing": st[1], "looks again in": next,
			"resting after use": func() string {
				if d := time.Until(agCool[l.ID]); d > 0 {
					return d.Round(time.Second).String()
				}
				return ""
			}()})
	}
	var open []map[string]any
	for _, t := range agOpen {
		open = append(open, map[string]any{"who": t.Name, "suggestion": t.Direction, "age": time.Since(t.At).Round(time.Second).String()})
	}
	var carry []map[string]any
	for _, t := range agCarry {
		carry = append(carry, map[string]any{"who": t.Name, "kind": t.Lens, "topic": t.Direction})
	}
	var lined []map[string]any
	for _, q := range agQueue {
		m := map[string]any{"who": npcName(q.Speaker), "kind": q.Lens, "topic": q.Direction, "waiting": time.Since(q.At).Round(time.Second).String()}
		if q.With != "" {
			m["with"] = npcName(q.With)
		}
		lined = append(lined, m)
	}
	agLoadBuried()
	return map[string]any{"topics_waiting_their_turn": lined, "kinds_of_topic": lenses, "suggestions_you_havent_answered": open, "on_their_minds_now": carry, "topics_already_used_never_repeated": len(agBuried)}
}
