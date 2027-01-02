package main

// (2.5.8) Companion Activities: Companion → Orders → Activities... holds Mingle, Sandbox, Make a Plan and Invite
// Friend. Each choice is the player asking that one companion, in words (playerSaysWithContext): they answer in
// their own voice, and only an answer that was really heard and agrees starts anything.
//
//   - Mingle and Sandbox are companion orders (companionorders.go) and AI actions of the same names: the companion
//     stays recruited throughout (no StopFollowing, no setFollowing), held by the order's own bounded "busy" and
//     ViceNet_CompanionOrderPackage. Mingle walks up to people nearby and starts real conversations
//     (companionactivities_mingle.go); Sandbox does things around them the game can really do there
//     (companionactivities_sandbox.go). Both end on Come Back to Me, when you get in a car or walk off, when the
//     time is up, in danger, or when they've done what they wanted.
//   - Make a Plan is PlanHangout: the proposal is kept, nothing starts until you agree (CreateHangoutQuest).
//   - Invite Friend is a real invitation of someone they actually know (inviteKnownFriend): never a new person in
//     their place, never "on the way" when nobody was asked.

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CompanionActivityRequest: one choice in the Activities page, for one companion, kept with the turn it is answered in.
type CompanionActivityRequest struct {
	ID               string
	NPCKey           string
	NPCUUID          string
	EntityID         string
	EntityGeneration int
	GameSession      string
	SaveChain        string

	Activity       string // the menu's words (menuMingle...)
	ExpectedAction string // the action it stands for

	CreatedAt time.Time
	ExpiresAt time.Time
}

// companionActivityActionNames: the action each choice stands for.
var companionActivityActionNames = map[string]string{
	menuMingle:   "Mingle",
	menuSandbox:  "Sandbox",
	menuMakePlan: "PlanHangout",
	menuInvite:   "BringFriend",
}

// companionActivityRequests: what the player is taken to say (the meaning of the choice, not their answer).
var companionActivityRequests = map[string]string{
	menuMingle:   "Why don't you go mingle with some people?",
	menuSandbox:  "Go do your own thing for a while, but stay nearby.",
	menuMakePlan: "What should we do next? Make a plan for us.",
	menuInvite:   "Why don't you invite one of your friends to join us?",
}

func isCompanionActivityPick(pick string) bool {
	switch pick {
	case menuMingle, menuSandbox, menuMakePlan, menuInvite:
		return true
	}
	return false
}

var (
	actReqMu      sync.Mutex
	actReqPending = map[string]CompanionActivityRequest{} // key|activity -> the request not answered yet
	actReqClaimed = map[string]time.Time{}                // request id -> when it was carried out (never twice)
	actReqHeard   = map[string]bool{}                     // request id -> their answer was really played
	actReqSeq     int
)

func newCompanionActivityRequest(n NPC, pick, action string) (CompanionActivityRequest, error) {
	s := currentWorld()
	if s == nil || n.Key == "" || n.ID == "" {
		return CompanionActivityRequest{}, errors.New("they aren't here")
	}
	p, ok := s.ped(n.ID)
	switch {
	case !ok:
		return CompanionActivityRequest{}, errors.New(n.Name + " isn't close enough to hear you")
	case p.Dead || n.Deceased:
		return CompanionActivityRequest{}, errors.New(n.Name + " is down")
	case unconscious(p):
		return CompanionActivityRequest{}, errors.New(n.Name + " is out cold")
	}
	gs, _ := gameSess.Load().(string)
	actReqMu.Lock()
	actReqSeq++
	id := fmt.Sprintf("car-%d-%d", time.Now().UnixMilli()%1e9, actReqSeq)
	actReqMu.Unlock()
	return CompanionActivityRequest{ID: id, NPCKey: n.Key, NPCUUID: n.UUID, EntityID: n.ID, EntityGeneration: entityGenOf(n.Key),
		GameSession: gs, SaveChain: chainDir(), Activity: pick, ExpectedAction: action, CreatedAt: time.Now(), ExpiresAt: time.Now().Add(90 * time.Second)}, nil
}

// requestCompanionActivity: the menu choice, said to that companion. A second click while the first is still being
// answered does nothing.
func requestCompanionActivity(n NPC, pick string) {
	action, ok := companionActivityActionNames[pick]
	if !ok {
		return
	}
	words, ok := companionActivityRequests[pick]
	if !ok {
		return
	}
	req, err := newCompanionActivityRequest(n, pick, action)
	if err != nil {
		menuSay(n, err.Error())
		return
	}
	k := n.Key + "|" + pick
	actReqMu.Lock()
	if old, ok := actReqPending[k]; ok && time.Now().Before(old.ExpiresAt) {
		actReqMu.Unlock()
		docWrite("ui", "The menu on "+n.Name+": "+pick+" again while the first is being answered: ignored")
		return
	}
	actReqPending[k] = req
	actReqMu.Unlock()
	docWrite("activity", fmt.Sprintf("[ACTIVITY] %s asked of %s (%s, request %s, entity %s gen %d)", pick, n.Name, n.Key, req.ID, req.EntityID, req.EntityGeneration))
	playerSaysWithContext(n.ID, questTextOwn(words), "menu_activity", &req)
}

// cancelCompanionActivityRequests (2.5.11): Come Back to Me: a Mingle or Sandbox still being asked is called off,
// so a "sure" that comes after it starts nothing (the request counts as used).
func cancelCompanionActivityRequests(key string) {
	actReqMu.Lock()
	defer actReqMu.Unlock()
	for k, r := range actReqPending {
		if r.NPCKey == key && (r.Activity == menuMingle || r.Activity == menuSandbox) {
			delete(actReqPending, k)
			actReqClaimed[r.ID] = time.Now()
			docWrite("activity", fmt.Sprintf("[ACTIVITY] %s asked of %s: called off (Come Back to Me, request %s)", r.Activity, npcName(r.EntityID), r.ID))
		}
	}
}

func activityRequestDone(req *CompanionActivityRequest) {
	if req == nil {
		return
	}
	actReqMu.Lock()
	if cur, ok := actReqPending[req.NPCKey+"|"+req.Activity]; ok && cur.ID == req.ID {
		delete(actReqPending, req.NPCKey+"|"+req.Activity)
	}
	actReqMu.Unlock()
}

// claimCompanionActivityExecution: the one time this request is carried out (regenerated speech, a retry, a
// fallback, a second click or a scaffold can't do it again).
func claimCompanionActivityExecution(requestID string) bool {
	actReqMu.Lock()
	defer actReqMu.Unlock()
	for id, t := range actReqClaimed {
		if time.Since(t) > 30*time.Minute {
			delete(actReqClaimed, id)
			delete(actReqHeard, id)
		}
	}
	if _, done := actReqClaimed[requestID]; done || requestID == "" {
		return false
	}
	actReqClaimed[requestID] = time.Now()
	return true
}

func markActivityHeard(id string) {
	actReqMu.Lock()
	actReqHeard[id] = true
	actReqMu.Unlock()
}

func activityHeard(id string) bool {
	actReqMu.Lock()
	defer actReqMu.Unlock()
	return actReqHeard[id]
}

// activityRequestStill: the same person, body, game and save as when it was asked.
func activityRequestStill(req *CompanionActivityRequest) (NPC, error) {
	n, ok := personaByKey(req.NPCKey)
	gs, _ := gameSess.Load().(string)
	switch {
	case !ok || n.Deceased:
		return NPC{}, errors.New("they're gone")
	case req.NPCUUID != "" && n.UUID != "" && n.UUID != req.NPCUUID:
		return NPC{}, errors.New("not the same person any more")
	case n.ID != req.EntityID || entityGenOf(req.NPCKey) != req.EntityGeneration:
		return NPC{}, errors.New("their body was replaced in the game meanwhile")
	case gs != req.GameSession:
		return NPC{}, errors.New("the game restarted meanwhile")
	case chainDir() != req.SaveChain:
		return NPC{}, errors.New("another save was loaded meanwhile")
	case !(n.Following || n.Guard):
		return NPC{}, errors.New("they're no longer with you")
	}
	return n, nil
}

// ---------------------------------------------------------------- may they start one

// canStartCompanionActivity: may this companion go off on Mingle or Sandbox now; why not, in words.
func canStartCompanionActivity(s *Snapshot, n NPC, kind string) error {
	if n.Key == "" || n.Deceased {
		return errors.New("nobody like that")
	}
	if !(n.Following || n.Guard) {
		return errors.New(n.Name + " isn't with you")
	}
	if s == nil {
		return errors.New("the game isn't connected")
	}
	p, ok := s.ped(n.ID)
	switch {
	case !ok:
		return errors.New(n.Name + " isn't around you right now")
	case p.Dead || unconscious(p) || p.Ragdoll:
		return errors.New(n.Name + " is down")
	case p.Combat || p.Flee || fightingNow(s, n.ID):
		return errors.New("not with a fight or the police going on")
	case p.HP > 0 && p.HP < 110:
		return errors.New(n.Name + " is hurt")
	case p.Veh || p.Inpv || s.Player.Veh:
		return errors.New("not from a car: on foot only")
	case carFollowing(n.Key) || inRide(n.ID):
		return errors.New(n.Name + " is driving (following you in their car, or a ride)")
	case n.Waiting:
		return errors.New(n.Name + " is waiting where you told them")
	case handHeldNow() == n.ID:
		return errors.New("you're holding " + n.Name + "'s hand")
	}
	if _, af := afraidState(n.ID); af {
		return errors.New(n.Name + " is scared right now")
	}
	if inQuestStep(n.VNID) {
		return errors.New(n.Name + " is needed for a job step right now")
	}
	if bizVisitorOf(n.ID) != nil {
		return errors.New(n.Name + " is here on business")
	}
	if o, ok := getCompanionOrder(n.Key); ok {
		if o.Type == kind {
			return errors.New(n.Name + " is already doing that")
		}
		if o.Type != OrderMingle && o.Type != OrderSandbox && o.Source != "ai" {
			return errors.New(n.Name + " is on another order of yours (" + orderLabel[o.Type] + ")")
		}
	}
	return nil
}

// requestedActivityDuration: the minutes asked for (if any), never past the setting. Real time.
func requestedActivityDuration(param, kind string) time.Duration {
	c := C()
	maxMin := c.CompanionMingleDurationMin
	if kind == OrderSandbox {
		maxMin = c.CompanionSandboxDurationMin
	}
	if maxMin <= 0 {
		maxMin = map[bool]int{true: 10, false: 5}[kind == OrderSandbox]
	}
	maxMin = min(maxMin, 60)
	if m, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(param), "min"))); err == nil && m > 0 {
		return time.Duration(min(m, maxMin)) * time.Minute
	}
	return time.Duration(maxMin) * time.Minute
}

// (2.5.12) Sandbox has no time limit: they keep at it until you're this far from where it started
const sandboxNoLimit = 12 * time.Hour

// sandboxReturnM: the setting (feet) in metres, 330 ft to 2 mi
func sandboxReturnM() float64 {
	ft := C().CompanionSandboxReturnFt
	if ft <= 0 {
		ft = 1640
	}
	return float64(max(330, min(ft, 10560))) * 0.3048
}

// sandboxBusy: ViceNet.asi's "busy" (no following) for the next 25 minutes with a leash past the return distance;
// renewed while Sandbox runs (ViceNet.asi holds a busy for 30 minutes at most)
func sandboxBusy(st *CompanionActivityState, n NPC) {
	orderBusyWithin(n, time.Now().Add(25*time.Minute), int(sandboxReturnM())+60)
	st.busyAt = time.Now()
}

func activityRadius() float64 {
	r := C().CompanionActivityRadiusM
	if r <= 0 {
		r = 50
	}
	return float64(max(15, min(r, 150)))
}

// ---------------------------------------------------------------- the AI actions

// the player's own words for it ("go mingle", "go do your own thing"): with these, the action is theirs to choose
// even with "companions may start activities on their own" off
var (
	mingleAskRe  = regexp.MustCompile(`(?i)\b(go (and )?(mingle|socialize|socialise|meet (some )?people|make (some )?friends|talk to (some )?(people|folks|someone))|mingle|socialize|socialise|talk to some (people|folks)|meet some (new )?people|work the room|go say hi to (people|some))\b`)
	sandboxAskRe = regexp.MustCompile(`(?i)\b(do your (own )?thing|go have (some )?fun|enjoy yourself|have a look around|explore( a little| a bit| around)?|go (look|walk) around|you'?re free (for a while|to go)|take some time (for yourself|to yourself)|do whatever you want|i'?ll be around)\b`)
)

func playerAskedActivity(id, kind string) bool {
	said, at := lastPlayerLineTo(id)
	if said == "" || time.Since(at) > 2*time.Minute {
		return false
	}
	if kind == OrderMingle {
		return mingleAskRe.MatchString(said)
	}
	return sandboxAskRe.MatchString(said)
}

// activityAllowedFor: the AI may choose it now (asked for, or on its own when Settings allow; never over an order
// the player gave).
func activityAllowedFor(p Ped, n NPC, s *Snapshot, kind string) bool {
	if canStartCompanionActivity(s, n, kind) != nil {
		return false
	}
	if playerAskedActivity(n.ID, kind) {
		return true
	}
	if !C().CompanionActivityAutoInitiate {
		return false
	}
	if o, ok := getCompanionOrder(n.Key); ok && o.Source != "ai" {
		return false
	}
	return !inPlayerConvo(s, n.ID)
}

func companionActivityActions() []*ActionDef {
	mk := func(name, kind, desc, effect, started string) *ActionDef {
		return &ActionDef{Name: name, Category: "Companion", DefaultOn: true,
			Params:      `{"duration": "optional: minutes (at most the setting)"}`,
			Description: desc, Effect: effect,
			When:     "a recruited companion, on foot, calm, not needed for something else (asked for, or on their own when Settings allow it)",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return activityAllowedFor(p, n, s, kind) },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				src := "ai"
				if prm["_activity_request"] != "" {
					src = "menu"
				}
				_, err := startCompanionOrder(n.Key, kind, OrderParameters{Source: src, RequestID: prm["_activity_request"],
					ActivityDuration: requestedActivityDuration(prm["duration"], kind)})
				if err != nil {
					prm["_failed"] = err.Error()
					return ""
				}
				return n.Name + " " + started
			}}
	}
	return []*ActionDef{
		mk("Mingle", OrderMingle,
			"Spend some time on your own socialising with suitable people nearby: walk up to someone, introduce yourself if you don't know them, talk, move on to someone else. Use it when "+"{{ player.name }}"+" asks you to mingle, meet people or socialise (or, when it's allowed, when your personality and the moment make it natural). You stay their companion and come back to them after.",
			"for a while they go up to people nearby on their own and start real conversations, then come back to the player; still the player's companion",
			"is going to socialise nearby"),
		mk("Sandbox", OrderSandbox,
			"Spend some time doing your own thing nearby, as fits who you are and what's around: sit or lean somewhere, do what people around are doing, talk to someone, go up to a counter. Use it when "+"{{ player.name }}"+" gives you some freedom (\"go do your own thing\", \"explore a little\", \"enjoy yourself, I'll be around\"). You stay their companion and come back after.",
			"for a while they do things the game can really do around them (a seat, what people near are doing, a counter, a chat), never the same thing twice in a row, then come back to the player; still the player's companion",
			"is spending some time on their own nearby"),
	}
}

func init() {
	actionDefs = append(actionDefs, companionActivityActions()...)
	builtinRules["Mingle"] = "can_mingle == true" // every runtime check is in canStartCompanionActivity
	builtinRules["Sandbox"] = "can_sandbox == true"
}

// ---------------------------------------------------------------- the answer to a menu choice

// activityActs: for an Activities answer, the action it stands for and nothing else (or none: a refusal).
func activityActs(req *CompanionActivityRequest, acts []*ActionDef) []*ActionDef {
	var out []*ActionDef
	for _, a := range acts {
		switch {
		case a.Name == req.ExpectedAction:
			out = append(out, a)
		case req.Activity == menuInvite && a.Name == "InviteFriendToHangout":
			if _, on := activeHangoutOf(req.NPCKey); on {
				out = append(out, a)
			}
		}
	}
	return out
}

// hostFriends: the people this one really knows (their contacts and relations ViceNet keeps), who could come.
func hostFriends(host NPC, s *Snapshot) []NPC {
	seen := map[string]bool{}
	var out []NPC
	for _, k := range append(append([]string{}, host.Numbers...), relationKeys(host)...) {
		o, ok := personaOrNPC(k)
		if !ok || o.VNID == "" || o.Key == host.Key || seen[o.Key] {
			continue
		}
		seen[o.Key] = true
		live := npcSnapshot(o.Key)
		if live.Deceased || o.Deceased || live.Following || live.Guard {
			continue
		}
		out = append(out, live)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return getRelation(host.Key, out[i].Key).Affinity > getRelation(host.Key, out[j].Key).Affinity
	})
	return out
}

func friendLine(host NPC, o NPC) string {
	r := getRelation(host.Key, o.Key)
	l := o.Name
	if lv := relationLevel(r); lv != "" {
		l += " (" + lv + ")"
	}
	if !r.Last.IsZero() {
		l += ", last together " + humanDur(time.Since(r.Last)) + " ago"
	}
	return l
}

// companionActivityPromptNote: the end of their prompt for that answer: what was asked, whether it can be done,
// and that they answer in words.
func companionActivityPromptNote(req *CompanionActivityRequest, n NPC, s *Snapshot) string {
	if req == nil {
		return ""
	}
	pn := playerName()
	var b strings.Builder
	b.WriteString("## " + pn + " just asked you this (chosen in the companion menu)\n")
	unavailable := ""
	switch req.Activity {
	case menuMingle, menuSandbox:
		kind := OrderMingle
		if req.Activity == menuSandbox {
			kind = OrderSandbox
		}
		if err := canStartCompanionActivity(s, n, kind); err != nil {
			unavailable = err.Error()
		}
		if req.Activity == menuMingle {
			b.WriteString(pn + " wants you to go and mingle with people nearby for a while. ")
		} else {
			b.WriteString(pn + " is giving you some time to do your own thing nearby. ")
		}
		if unavailable == "" {
			fmt.Fprintf(&b, "Answer %s directly, in one or two natural sentences, as yourself. If you agree, say so in your own words and add ACTION: %s. You stay their companion: you're only %s nearby for a while, and you come back to them. ",
				pn, req.ExpectedAction, map[bool]string{true: "socialising on your own", false: "doing your own thing"}[kind == OrderMingle])
		}
	case menuMakePlan:
		b.WriteString(pn + " wants you to decide what you all do next. ")
		if q, on := activeHangoutOf(n.Key); on {
			unavailable = "you're already on an outing together (" + q.Title + "): talk about changing it or finishing it first, don't plan a second one"
		} else if p := latestPlan(n.Key); p != nil {
			unavailable = "you already proposed a plan (" + truncate(firstNonEmpty(p.Text, p.Activity), 120) + "): bring it up again or ask if they want to change it, don't make another"
		} else {
			fmt.Fprintf(&b, "Propose ONE specific, doable outing that fits your interests, what you've lived through lately, where you are and who's with you: what, where (a real place), when. Add ACTION: PlanHangout with those. It is only a proposal: don't talk as if it's agreed or started until %s says yes. ", pn)
		}
	case menuInvite:
		b.WriteString(pn + " wants you to invite one of your friends to join you. ")
		fr := hostFriends(n, s)
		switch {
		case bringFriendCooling(n.Key):
			unavailable = "you called someone over only a few minutes ago"
		case len(fr) == 0:
			unavailable = "there's nobody you know well enough to call right now (no contacts or friends on record): say so honestly, don't make someone up"
		default:
			var names []string
			for i, o := range fr {
				if i == 6 {
					break
				}
				names = append(names, friendLine(n, o))
			}
			fmt.Fprintf(&b, "People you really know: %s. Pick one who fits (how close you are, when you last saw them, where you are), say who you'll call, and add ACTION: BringFriend PARAMS: {\"name\": \"<their name>\"}. Don't say they're coming or on the way: they haven't answered yet. ", strings.Join(names, "; "))
			if _, on := activeHangoutOf(n.Key); on {
				b.WriteString("You're on an outing together: InviteFriendToHangout {\"person\": \"<their name>\"} adds them to it instead. ")
			}
		}
	}
	if unavailable != "" {
		fmt.Fprintf(&b, "You can't do it right now: %s. Tell %s that, in your own words; no ACTION. ", unavailable, pn)
	}
	b.WriteString("You must answer " + pn + " out loud. Never say something was done or happened that hasn't.")
	return b.String()
}

var (
	activityYesRe = regexp.MustCompile(`(?i)\b(sure|okay|ok|alright|aight|all right|yeah|yep|yes|why not|sounds good|good idea|on it|you got it|bet|i'?ll (go|see|be|catch|check|stay|hang|do|take|look)|i'?m gonna|let me|gonna (go|see|check|look)|be right back|catch you|see you|back in a (bit|few)|don'?t miss me|time to (mingle|meet)|works for me|i could use)\b`)
	activityNoRe  = regexp.MustCompile(`(?i)\b(no|nope|nah|not (now|right now|today|really|a chance|happening|in the mood)|i'?d rather (not|stay)|rather stay|i'?m good( here)?|i'?ll stay (here|with you)|not leaving you|stay with you|maybe later)\b`)
)

// activityAgreed: the answer clearly goes along with it (no "yes" needed; a "no", or doubt, is no).
func activityAgreed(speech string) bool {
	return speech != "" && !activityDeclined(speech) && activityYesRe.MatchString(speech)
}

// (2.5.12) "can't" and "won't" that say yes: "I can't resist a good eavesdrop, I'm gonna go see..." was taken for a
// no, Sandbox never started, and Imani went off talking on her own anyway
var activityYesIdiomRe = regexp.MustCompile(`(?i)\b(can'?t|cannot) (resist|wait|say no|complain|hurt|stay away|pass (that|this|it) up)\b|\bwon'?t (be long|take long|go far|be far|keep you)\b|\bwouldn'?t miss\b`)

// activityDeclined: a "no" (their words, with the "can't wait" kind of yes taken out first)
func activityDeclined(speech string) bool {
	s := activityYesIdiomRe.ReplaceAllString(speech, " ")
	return activityNoRe.MatchString(s) || soundsLikeDecline(s)
}

var friendCallRe = regexp.MustCompile(`(?i)\b(call|text|hit up|ring|invite|ask|see if|message|get .{0,12} (over|down|here))\b`)

// activityDecide: from their answer, the action that carries it out ("" none), with its parameters. The model's
// own parameters never carry a trusted ("_") one.
func activityDecide(req *CompanionActivityRequest, n NPC, speech, action string, params map[string]string) (string, map[string]string) {
	clean := map[string]string{}
	for k, v := range params {
		if !strings.HasPrefix(k, "_") {
			clean[k] = v
		}
	}
	none := action == "" || strings.EqualFold(action, "NONE")
	say := func(what string) {
		docWrite("activity", fmt.Sprintf("[ACTIVITY] %s: %s (request %s)", n.Name, what, req.ID))
	}
	switch req.Activity {
	case menuMingle, menuSandbox:
		if !none && !strings.EqualFold(action, req.ExpectedAction) {
			say("answered with " + action + ", not " + req.ExpectedAction + ": nothing else is done for this request")
			action, none = "", true
		}
		if activityDeclined(speech) {
			if !none {
				say("chose " + req.ExpectedAction + " but said no: not started")
			}
			return "", nil
		}
		if none && !activityAgreed(speech) {
			say("didn't clearly agree: not started")
			return "", nil
		}
		return req.ExpectedAction, clean
	case menuMakePlan:
		if soundsLikeDecline(speech) {
			return "", nil
		}
		if strings.EqualFold(action, "PlanHangout") && (strings.TrimSpace(clean["activity"]) != "" || strings.TrimSpace(clean["place"]) != "") {
			return "PlanHangout", clean
		}
		if none && planProposalRe.MatchString(speech) {
			clean["activity"] = speech // the proposal in their own words; no place is made up for it
			return "PlanHangout", clean
		}
		say("no proposal to keep (" + firstNonEmpty(action, "no ACTION") + ")")
		return "", nil
	case menuInvite:
		if soundsLikeDecline(speech) && !friendCallRe.MatchString(speech) {
			return "", nil
		}
		name := strings.TrimSpace(firstNonEmpty(clean["name"], clean["person"]))
		if name == "" {
			// no ACTION: the friend they name in the line, only someone they really know
			for _, o := range hostFriends(n, currentWorld()) {
				first := firstNonEmpty(o.First, strings.Fields(o.Name + " x")[0])
				said := ruNamesSaid(speech, map[string]string{strings.ToLower(first): first})
				if len(first) > 1 && regexp.MustCompile(`(?i)\b`+regexp.QuoteMeta(first)+`\b`).MatchString(said) && friendCallRe.MatchString(speech) {
					name = o.Name
					if said != speech {
						name = first
					}
					break
				}
			}
		}
		if name == "" {
			say("named nobody they know to invite")
			return "", nil
		}
		return "BringFriend", map[string]string{"name": name}
	}
	return "", nil
}

var planProposalRe = regexp.MustCompile(`(?i)\b(let'?s|we should|we could|how about|what about|why don'?t we|wanna|want to|down to|feel like) .{0,80}\b(go|grab|hit|get|head|check out|see|eat|drink|swim|walk|play|watch|ride)\b`)

// waitActivityAcknowledgment: their answer started playing (or showing, with no voice) before deadline.
func waitActivityAcknowledgment(u *utterance, deadline time.Time) bool {
	if u == nil || u.dropped.Load() {
		return false
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return false
	}
	timer := time.NewTimer(remaining)
	defer timer.Stop()
	select {
	case <-u.started:
		return !u.dropped.Load()
	case <-timer.C:
		return false
	}
}

// companionActivityExecute: after their answer: once it was really heard, what it agreed to, once.
func companionActivityExecute(req *CompanionActivityRequest, u *utterance, speaker, action string, params map[string]string, speech string) {
	defer activityRequestDone(req)
	if !waitActivityAcknowledgment(u, time.Now().Add(25*time.Second)) {
		docWrite("activity", fmt.Sprintf("[ACTIVITY] %s's answer to %s wasn't heard: nothing started (request %s)", npcName(speaker), req.Activity, req.ID))
		return
	}
	markActivityHeard(req.ID)
	if action == "" {
		return // they turned it down (or couldn't), in words: that was the answer
	}
	if !claimCompanionActivityExecution(req.ID) {
		docWrite("activity", "[ACTIVITY] request "+req.ID+" was carried out already: not again")
		return
	}
	if req.Activity == menuMingle || req.Activity == menuSandbox {
		select { // they finish saying it before they walk off (unless something cuts the line)
		case <-u.done:
		case <-time.After(30 * time.Second):
		}
	}
	n, err := activityRequestStill(req)
	if err != nil {
		docWrite("activity", "[ACTIVITY] "+req.Activity+" for "+npcName(speaker)+" not started: "+err.Error())
		return
	}
	s := currentWorld()
	if params == nil {
		params = map[string]string{}
	}
	switch req.Activity {
	case menuMingle, menuSandbox:
		params["_activity_request"] = req.ID
		docWrite("activity", fmt.Sprintf("[ACTIVITY] %s accepted %s (request %s)", n.Name, req.Activity, req.ID))
		runAction(s, n, req.ExpectedAction, params)
		if why := params["_failed"]; why != "" {
			menuSay(n, why)
		}
	case menuMakePlan:
		if a := actionByName("PlanHangout"); a == nil || s == nil || !planHangoutEligible(a, s, n) {
			docWrite("activity", "[ACTIVITY] "+n.Name+": PlanHangout isn't available now: no plan kept")
			return
		}
		params["_menu_make_plan"] = "1"
		params["_line"] = speech
		runAction(s, n, "PlanHangout", params)
		if why := params["_failed"]; why != "" {
			docWrite("activity", "[ACTIVITY] "+n.Name+"'s plan wasn't kept: "+why)
		} else {
			emitEvent("activity_plan_proposed", map[string]any{"vn_id": n.VNID}, n.ID, "player", EmitOpts{Text: n.Name + " proposed an outing", ShortLived: true, Importance: 1})
		}
	case menuInvite:
		msg, err := inviteKnownFriend(s, n, params["name"], req.ID)
		if err != nil {
			docWrite("activity", "[ACTIVITY] "+n.Name+"'s invitation: "+err.Error())
			menuSay(n, "nobody was invited: "+err.Error())
			return
		}
		uiToast(msg)
	}
}

// inviteKnownFriend: someone the host really knows is asked to come (here already: the host goes to get them; on
// an outing: added to it; else a real visit). Never a new person in their place.
func inviteKnownFriend(s *Snapshot, host NPC, name, requestID string) (string, error) {
	if s == nil {
		return "", errors.New("the game isn't connected")
	}
	if bringFriendCooling(host.Key) {
		return "", errors.New(host.Name + " called someone over only a few minutes ago")
	}
	name = strings.TrimSpace(strings.Trim(name, `"'`))
	if name == "" {
		return "", errors.New("no friend named")
	}
	name = questWordFriend(host.Key, name)
	low := strings.ToLower(name)
	var hits []NPC
	for _, o := range hostFriends(host, s) {
		first := strings.ToLower(firstNonEmpty(o.First, strings.Fields(o.Name + " x")[0]))
		if strings.EqualFold(o.Name, name) || o.VNID == name {
			hits = []NPC{o}
			break
		}
		if first != "" && (low == first || strings.HasPrefix(low, first+" ")) {
			hits = append(hits, o)
		}
	}
	switch len(hits) {
	case 0:
		return "", errors.New(host.Name + " doesn't know anyone called " + name + " that ViceNet has on record")
	case 1:
	default:
		return "", errors.New(host.Name + " knows more than one " + name + ": nobody was called")
	}
	f := hits[0]
	docWrite("activity", fmt.Sprintf("[ACTIVITY] %s invites %s (%s, request %s)", host.Name, f.Name, f.Key, requestID))
	if _, on := activeHangoutOf(host.Key); on && actionEnabled("InviteFriendToHangout") {
		prm := map[string]string{"person": f.Name, "_forced": "1"}
		runAction(s, host, "InviteFriendToHangout", prm)
		if why := prm["_failed"]; why != "" {
			return "", errors.New(why)
		}
		noteBringFriend(host.Key)
		return f.Name + " is invited to your outing", nil
	}
	if q, ok := s.ped(f.ID); ok && f.ID != "" && !q.Dead && s.distToPlayer(q) < 70 {
		phoneCallEmote(host)
		go simpleFetch(host, f.ID)
		noteBringFriend(host.Key)
		return host.Name + " goes to get " + f.Name, nil
	}
	if kf, err := knownFriend(host, f.Name); err != nil {
		return "", err // dead, busy, on their way somewhere already
	} else if kf == nil {
		return "", errors.New("couldn't tell which " + f.Name + " is meant")
	}
	phoneCallEmote(host)
	msg, err := startVisit(f, host.ID, false, host.Name+" asked you to come over and join them and "+playerName())
	if err != nil {
		return "", errors.New(f.Name + " can't come right now (" + err.Error() + ")")
	}
	go friendArrives(firstNonEmpty(npcSnapshot(f.Key).ID, f.Key), host.ID)
	go followWhenHere(f.Key, host.ID)
	noteBringFriend(host.Key)
	addMemory(host.Key, "You called "+f.Name+" and asked them to come and join you and "+playerName()+".")
	return f.Name + " is on the way (" + msg + ")", nil
}

// ---------------------------------------------------------------- the running activity (Mingle, Sandbox)

// CompanionActivityState: what one running Mingle or Sandbox is at. Kept by order ID while the order runs; the
// order registry says whether it runs (never a flag of its own that could outlive the order).
type CompanionActivityState struct {
	busyAt       time.Time // (2.5.12) Sandbox: when ViceNet.asi's busy was last renewed
	OrderID      string
	CompanionKey string
	EntityID     string
	EntityGen    int
	GameSession  string
	SaveChain    string

	Mode  string // Mingle | Sandbox
	Phase string

	AnchorX, AnchorY, AnchorZ float64

	CurrentTarget string
	CurrentKind   string

	StartedAt    time.Time
	Deadline     time.Time
	NextDecision time.Time
	LastProgress time.Time

	Completed int
	Failures  int

	RecentTargets map[string]time.Time
	RecentActions map[string]time.Time

	stop chan struct{} // closed when the activity is released (every wait ends at once)
	done []string      // what they really did, for their note and the end
}

var (
	actStMu    sync.Mutex
	actStates  = map[string]*CompanionActivityState{} // order id -> state
	actTargets = map[string]string{}                  // a person being approached / talked to -> order id (one companion at a time)
)

// beginCompanionActivity: the state for a starting order (one executor per companion: an older one of theirs ends).
func beginCompanionActivity(id, key, mode string) (*CompanionActivityState, error) {
	n, o, ok := orderAlive(id, key)
	if !ok {
		return nil, errors.New("the order isn't running")
	}
	s := currentWorld()
	if s == nil {
		return nil, errors.New("the game isn't connected")
	}
	p, here := s.ped(n.ID)
	if !here {
		return nil, errors.New(n.Name + " isn't around you right now")
	}
	ax, ay, az := p.X, p.Y, p.Z
	if mode == "Sandbox" {
		ax, ay, az = s.Player.X, s.Player.Y, s.Player.Z // (2.5.12) around where you were, not where they stood
	}
	gs, _ := gameSess.Load().(string)
	st := &CompanionActivityState{OrderID: id, CompanionKey: key, EntityID: n.ID, EntityGen: o.EntityGeneration, GameSession: gs, SaveChain: o.SaveChain,
		Mode: mode, AnchorX: ax, AnchorY: ay, AnchorZ: az, StartedAt: time.Now(), Deadline: o.ActivityUntil, LastProgress: time.Now(),
		RecentTargets: map[string]time.Time{}, RecentActions: map[string]time.Time{}, stop: make(chan struct{})}
	actStMu.Lock()
	for oid, other := range actStates {
		if other.CompanionKey == key && oid != id {
			other.close()
			delete(actStates, oid)
		}
	}
	actStates[id] = st
	actStMu.Unlock()
	// let them finish what they're saying before they walk off
	for i := 0; i < 12 && pedSpeakingNow(n.ID); i++ {
		if !activitySleep(st, time.Second) {
			break
		}
	}
	if mode == "Sandbox" {
		sandboxBusy(st, n)
		docWrite("activity", fmt.Sprintf("[ACTIVITY] %s started Sandbox (order %s, %s, entity %s gen %d, until you're %.0f ft from here)", n.Name, id, key, n.ID, st.EntityGen, sandboxReturnM()/0.3048))
		return st, nil
	}
	orderBusyWithin(n, o.ActivityUntil.Add(30*time.Second), int(activityRadius()))
	docWrite("activity", fmt.Sprintf("[ACTIVITY] %s started %s (order %s, %s, entity %s gen %d, until %s)", n.Name, mode, id, key, n.ID, st.EntityGen, o.ActivityUntil.Format("15:04:05")))
	return st, nil
}

func (st *CompanionActivityState) close() {
	actStMu.Lock()
	defer actStMu.Unlock()
	select {
	case <-st.stop:
	default:
		close(st.stop)
	}
	for t, oid := range actTargets {
		if oid == st.OrderID {
			delete(actTargets, t)
		}
	}
}

// activitySleep: wait d, or less if the activity is released; false: released.
func activitySleep(st *CompanionActivityState, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-st.stop:
		return false
	case <-t.C:
		return true
	}
}

// activityLive: the order still runs, for the same person, body, game and save; and the state wasn't released.
func activityLive(st *CompanionActivityState) (NPC, CompanionOrder, bool) {
	select {
	case <-st.stop:
		return NPC{}, CompanionOrder{}, false
	default:
	}
	n, o, ok := orderAlive(st.OrderID, st.CompanionKey)
	if !ok {
		return NPC{}, o, false
	}
	gs, _ := gameSess.Load().(string)
	if n.ID != st.EntityID || entityGenOf(st.CompanionKey) != st.EntityGen || gs != st.GameSession || chainDir() != st.SaveChain {
		completeCompanionOrder(st.OrderID, st.CompanionKey, false, "the game or their body changed meanwhile")
		return NPC{}, o, false
	}
	return n, o, true
}

func activityPhase(st *CompanionActivityState, phase string) {
	actStMu.Lock()
	st.Phase = phase
	actStMu.Unlock()
	orderPhase(st.OrderID, st.CompanionKey, OrdExecuting, phase)
}

// reserveActivityTarget: one companion at a time goes up to a person.
func reserveActivityTarget(st *CompanionActivityState, target string) bool {
	actStMu.Lock()
	defer actStMu.Unlock()
	if oid, ok := actTargets[target]; ok && oid != st.OrderID {
		if other := actStates[oid]; other != nil {
			select {
			case <-other.stop:
			default:
				return false
			}
		}
	}
	for t, oid := range actTargets {
		if oid == st.OrderID {
			delete(actTargets, t)
		}
	}
	actTargets[target] = st.OrderID
	st.CurrentTarget = target
	return true
}

func releaseActivityTarget(st *CompanionActivityState) {
	actStMu.Lock()
	defer actStMu.Unlock()
	for t, oid := range actTargets {
		if oid == st.OrderID {
			delete(actTargets, t)
		}
	}
	st.CurrentTarget = ""
}

// activityTargetTaken: someone a companion's activity is going up to or talking with (not to be pulled into
// another scene meanwhile).
func activityTargetTaken(id string) bool {
	actStMu.Lock()
	defer actStMu.Unlock()
	_, ok := actTargets[id]
	return ok
}

// activityEngaged: this companion is walking up to or talking with someone on an activity (the Game Master leaves
// them be), or is the person such a companion is with.
func activityEngaged(id string) bool {
	if activityTargetTaken(id) {
		return true
	}
	n := npcSnapshot(id)
	actStMu.Lock()
	defer actStMu.Unlock()
	for _, st := range actStates {
		if st.CompanionKey == n.Key && n.Key != "" && (st.Phase == phApproaching || st.Phase == phConversing || st.CurrentTarget != "") {
			return true
		}
	}
	return false
}

// anyCompanionActivity: a companion is on Mingle or Sandbox (Agency doesn't suggest something over it).
func anyCompanionActivity() bool {
	actStMu.Lock()
	defer actStMu.Unlock()
	for _, st := range actStates {
		select {
		case <-st.stop:
		default:
			return true
		}
	}
	return false
}

const (
	phPreparing   = "getting ready to go off on their own"
	phSeeking     = "looking for someone to talk to"
	phApproaching = "walking toward a person"
	phConversing  = "talking with someone nearby"
	phEvaluating  = "deciding what to do next"
	phRelaxing    = "at something nearby"
	phLooking     = "looking for another activity"
	phReturning   = "returning to you"
	phDanger      = "interrupted by danger"
)

// activityShouldReturn: why the activity is over now ("" it isn't).
func activityShouldReturn(s *Snapshot, n NPC, st *CompanionActivityState) string {
	if s == nil {
		return ""
	}
	p, ok := s.ped(n.ID)
	if st.Mode == "Sandbox" {
		// (2.5.12) Sandbox goes on until you're far from where it started (your car doesn't end it: driving off does,
		// once you're that far), they're down, or there's danger
		ret := sandboxReturnM()
		far := math.Hypot(s.Player.X-st.AnchorX, s.Player.Y-st.AnchorY) > ret
		switch {
		case !ok && far:
			return fmt.Sprintf("you're more than %.0f ft away", ret/0.3048)
		case !ok:
			return "" // past what the snapshot covers (it sends people within about 300 m), still within the distance
		case p.Dead || unconscious(p):
			return "down"
		case p.Veh:
			return "they got in a car"
		case time.Now().After(st.Deadline):
			return "the time was up"
		case s.Player.Combat || s.Player.Wanted > 0 || p.Combat || p.Flee:
			return phDanger
		case handHeldNow() == n.ID:
			return "you took their hand"
		case far:
			return fmt.Sprintf("you're more than %.0f ft away", ret/0.3048)
		}
		if _, af := afraidState(n.ID); af {
			return phDanger
		}
		return ""
	}
	switch {
	case !ok:
		return "out of sight"
	case p.Dead || unconscious(p):
		return "down"
	case s.Player.Veh:
		return "you got in a car"
	case p.Veh:
		return "they got in a car"
	case time.Now().After(st.Deadline):
		return "the time was up"
	case s.Player.Combat || s.Player.Wanted > 0 || p.Combat || p.Flee:
		return phDanger
	case handHeldNow() == n.ID:
		return "you took their hand"
	}
	r := activityRadius()
	if s.distToPlayer(p) > r+10 {
		return fmt.Sprintf("you walked off (more than %.0f m)", r)
	}
	if _, af := afraidState(n.ID); af {
		return phDanger
	}
	return ""
}

// releaseCompanionActivity: the activity's movement, talk and target stop; their following comes back (by the
// companion loop and come_along: never a teleport, never a second body). Safe to call more than once.
func releaseCompanionActivity(n NPC, o CompanionOrder) {
	actStMu.Lock()
	st := actStates[o.ID]
	delete(actStates, o.ID)
	actStMu.Unlock()
	if st != nil {
		st.close()
	}
	if ci, ok := openIntent(firstNonEmpty(n.ID, n.Key)); ok && ci.Source == "mingle:"+o.ID {
		endIntent(firstNonEmpty(n.ID, n.Key), "cancelled", "their Mingle ended")
	}
	if n.ID == "" {
		return
	}
	sendCmd("ACT", "approach_cancel", n.ID, noID, "") // (2.5.11) a walk over to someone it started ends with it,
	sendCmd("ACT", "talk_hold", n.ID, noID, "0")      // and so does the wait it put on their follow
	if cur, ok := personaByKey(n.Key); ok && (cur.Following || cur.Guard) && !hasNewerOrder(n.Key, o.ID) {
		sendCmd("ACT", "unbusy", n.ID, noID, "")
		sendCmd("ACT", "come_along", n.ID, noID, "")
	}
	if st != nil {
		docWrite("activity", fmt.Sprintf("[ACTIVITY] %s's %s ended (order %s): %d done, %d didn't work out", n.Name, o.Type, o.ID, st.Completed, st.Failures))
	}
}

func hasNewerOrder(key, id string) bool {
	ordMu.Lock()
	defer ordMu.Unlock()
	o := ordActive[key]
	return o != nil && o.ID != id
}

// returnCompanionActivity: done (time up, finished, you left, danger): it ends as done, they come back.
func returnCompanionActivity(st *CompanionActivityState, why string) {
	activityPhase(st, phReturning)
	res := "back with you (" + why + ")"
	if len(st.done) > 0 {
		res += ": " + strings.Join(lastN(st.done, 3), "; ")
	}
	docWrite("activity", "[ACTIVITY] "+npcName(st.EntityID)+" returning: "+why)
	completeCompanionOrder(st.OrderID, st.CompanionKey, true, res)
}

// recordVerifiedActivity: something they really did (seen in the game): their memory and an event, once.
func recordVerifiedActivity(st *CompanionActivityState, what, mem string, refs ...string) {
	actStMu.Lock()
	st.Completed++
	st.LastProgress = time.Now()
	st.done = append(st.done, what)
	actStMu.Unlock()
	orderSet(st.OrderID, st.CompanionKey, func(o *CompanionOrder) { o.ActivityCount++; o.ActivityKind = what })
	if mem != "" {
		addMemory(st.CompanionKey, mem)
	}
	target := ""
	if len(refs) > 0 {
		target = refs[0]
	}
	emitEvent("companion_activity_done", map[string]any{"activity": st.Mode, "order_id": st.OrderID, "what": what}, st.EntityID, target,
		EmitOpts{Text: npcName(st.EntityID) + ": " + what, ShortLived: true, Importance: 1})
}

// companionActivityNote: for their prompt while it runs.
func companionActivityNote(o CompanionOrder) []string {
	pn := playerName()
	var l string
	if o.Type == OrderMingle {
		l = "CURRENT ACTIVITY: Mingle. You're spending some time socialising on your own nearby. You're still part of " + pn + "'s group: you go back to them when they call you back or this ends."
	} else {
		l = "CURRENT ACTIVITY: Sandbox. You have " + pn + "'s permission to do your own thing nearby, as fits who you are, how you feel and what's really around. You're still part of their group."
	}
	actStMu.Lock()
	st := actStates[o.ID]
	var phase, with string
	var done []string
	if st != nil {
		phase, with, done = st.Phase, st.CurrentTarget, lastN(st.done, 3)
	}
	actStMu.Unlock()
	out := []string{l}
	if phase != "" {
		out = append(out, "Right now: "+phase+map[bool]string{true: " (" + npcName(with) + ")", false: ""}[with != ""]+".")
	}
	if len(done) > 0 {
		out = append(out, "Done so far: "+strings.Join(done, "; ")+".")
	}
	return out
}

// activityStateOf: a copy of the state of a running order (F3, the API).
func activityStateOf(orderID string) (CompanionActivityState, bool) {
	actStMu.Lock()
	defer actStMu.Unlock()
	st := actStates[orderID]
	if st == nil {
		return CompanionActivityState{}, false
	}
	c := *st
	c.done = append([]string(nil), st.done...)
	return c, true
}

func planHangoutEligible(a *ActionDef, s *Snapshot, n NPC) bool {
	p, ok := s.ped(n.ID)
	return ok && (a.eligible == nil || a.eligible(p, n, s))
}
