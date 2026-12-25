package main

// (2.2.29) Needs, invitations and favors: companions and people you know ask you to do things with them, and you
// answer in conversation.
//
// Needs (companions; deterministic, every 30 s, no model call): hunger, thirst, fatigue, boredom, stress, social
// need, wanting some fun. They rise with time (stress with fights and the police; social when you haven't talked;
// boredom when nothing new happens) and drop when a matching activity is done together (a meal, drinks, shopping,
// time together). When one is high, the companion suggests something that fits, at a real place near you (from
// ViceNet's place list), at most every N minutes (Settings; sooner the more they like you), never mid-fight or at
// speed.
//
// Asking them ("do you need anything?", "you hungry?", "want to go somewhere?", "need a ride?", "something wrong?")
// doesn't always produce a request: they answer from their needs and how well they know you, and often say they're
// fine. What they can ask for is only what ViceNet can really check: going somewhere together (food, drinks, a
// shop, the beach or a park), spending time, or a ride to where their day takes them. A stranger only asks for a
// ride; food and drinks start at "familiar"; the rest at friends.
//
// Once they've said it, your answer decides: "sure", "let's go", "yeah, I'll take you" accepts; "no", "I'm good"
// declines (no hard feelings); "maybe later", "not now" postpones. Anything unclear does nothing. An accepted one
// becomes a planned activity: the place goes on your GPS, a non-companion comes along for it (and goes their own
// way after), and it completes when you're there together for a while (a ride: when you drop them at their
// destination). The relationship reward is given once (offer:<id>), never again for the same thing by the
// activity recognition. Casual requests carry no money. Walking away from an accepted favor that mattered to
// them costs trust; a casual invitation you drop costs nothing, and backing out of several in a day is noticed.

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type needs struct {
	Hunger, Thirst, Fatigue, Boredom, Stress, Social, Fun float64
	LastSuggest                                           time.Time
	Updated                                               time.Time
}

type Offer struct {
	ID         string    `json:"id"`
	NPC        string    `json:"npc"`
	Key        string    `json:"key"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"` // dining drinks shopping beach park time ride
	Why        string    `json:"why"`
	Place      string    `json:"place,omitempty"`
	X          float64   `json:"x"`
	Y          float64   `json:"y"`
	Z          float64   `json:"z"`
	Important  bool      `json:"important"`
	Status     string    `json:"status"` // pending (not said yet) open accepted declined postponed done abandoned expired cancelled
	Voiced     bool      `json:"voiced"`
	Created    time.Time `json:"created"`
	Decided    time.Time `json:"decided,omitempty"`
	Arrived    time.Time `json:"arrived,omitempty"`
	Session    string    `json:"session,omitempty"`
	WasComp    bool      `json:"was_companion"`
	FromAsk    bool      `json:"from_ask"`
	PlayerLine string    `json:"player_line,omitempty"`
	LastSeen   time.Time `json:"last_seen,omitempty"` // (2.2.31) last time the game had them around
}

var (
	ndMu      sync.Mutex
	ndByKey   = map[string]*needs{}
	offerMu   sync.Mutex
	offers    []*Offer
	ofSeq     int
	askedAt   = map[string]time.Time{}
	ofHint    = map[string]string{} // entity -> what their next line to the player says about it (60 s)
	ofHintAt  = map[string]time.Time{}
	ofCancels = map[string][]time.Time{}
)

// ---------------------------------------------------------------- needs

func needsTick() {
	if !C().NPCNeeds {
		return
	}
	s := currentWorld()
	if s == nil {
		return
	}
	for _, p := range s.Peds {
		if !(p.Follower || p.Guard) || p.Dead {
			continue
		}
		n := npcSnapshot(p.ID)
		if n.Key == "" {
			continue
		}
		ndMu.Lock()
		nd := ndByKey[n.Key]
		if nd == nil {
			nd = &needs{Hunger: 20 + rand.Float64()*30, Thirst: 20 + rand.Float64()*20, Boredom: 10, Social: 20, Fun: 20, Updated: time.Now(), LastSuggest: time.Now()}
			ndByKey[n.Key] = nd
		}
		m := time.Since(nd.Updated).Minutes()
		if m > 5 {
			m = 5
		}
		nd.Updated = time.Now()
		nd.Hunger = clamp01(nd.Hunger+0.25*m, 0, 100)
		nd.Thirst = clamp01(nd.Thirst+0.3*m, 0, 100)
		nd.Fatigue = clamp01(nd.Fatigue+0.12*m, 0, 100)
		nd.Fun = clamp01(nd.Fun+0.35*m, 0, 100)
		if p.Combat || s.Player.Wanted > 0 {
			nd.Stress = clamp01(nd.Stress+6*m, 0, 100)
		} else {
			nd.Stress = clamp01(nd.Stress-0.6*m, 0, 100)
		}
		if spokeWithPlayerWithin(p.ID, 10*time.Minute) {
			nd.Social = clamp01(nd.Social-3*m, 0, 100)
		} else {
			nd.Social = clamp01(nd.Social+0.5*m, 0, 100)
		}
		if s.Player.Speed < 1 && !s.Player.Veh {
			nd.Boredom = clamp01(nd.Boredom+0.6*m, 0, 100)
		} else {
			nd.Boredom = clamp01(nd.Boredom+0.15*m, 0, 100)
		}
		c := *nd
		ndMu.Unlock()
		maybeSuggest(s, p, n, c)
	}
}

// needsSatisfied: an activity done together lowers what it fits.
func needsSatisfied(key, typ string) {
	ndMu.Lock()
	defer ndMu.Unlock()
	nd := ndByKey[key]
	if nd == nil {
		return
	}
	switch typ {
	case "dining":
		nd.Hunger, nd.Thirst = 0, math.Min(nd.Thirst, 15)
		nd.Boredom = math.Max(0, nd.Boredom-25)
	case "drinks":
		nd.Thirst, nd.Stress, nd.Fun = 0, math.Max(0, nd.Stress-35), math.Max(0, nd.Fun-40)
	case "shopping":
		nd.Boredom, nd.Fun = math.Max(0, nd.Boredom-40), math.Max(0, nd.Fun-20)
	case "beach", "park":
		nd.Boredom, nd.Stress, nd.Fun = math.Max(0, nd.Boredom-40), math.Max(0, nd.Stress-25), math.Max(0, nd.Fun-30)
	case "time_together", "time":
		nd.Social = 0
	}
	nd.Social = math.Max(0, nd.Social-20)
}

func spokeWithPlayerWithin(id string, d time.Duration) bool {
	for _, l := range lastDLines(40) {
		if time.Since(l.Time) > d {
			continue
		}
		if (l.SpeakerID == id && l.TargetID == "player") || (l.SpeakerID == "player" && l.TargetID == id) {
			return true
		}
	}
	return false
}

// maybeSuggest: a high need, the cooldown passed, nothing else going on: they suggest something.
func maybeSuggest(s *Snapshot, p Ped, n NPC, nd needs) {
	c := C()
	if !c.ConversationOffers || partyStealthState() != "Normal" || p.Combat || s.Player.Combat || s.Player.Wanted > 0 || (s.Player.Veh && s.Player.Speed > 12) || s.Player.Conv {
		return
	}
	cd := float64(c.ActivitySuggestCooldownMin)
	if cd <= 0 {
		cd = 25
	}
	v := relView(n.Key)
	cd *= 1 - clamp01(v.Affinity, 0, 100)/250 // they like you: a bit more often
	if time.Since(nd.LastSuggest) < time.Duration(cd*float64(time.Minute)) || offerOpenFor(n.Key) {
		return
	}
	type cand struct {
		kind, why string
		v         float64
	}
	cs := []cand{{"dining", "you're hungry", nd.Hunger}, {"drinks", "you could use a drink", math.Max(nd.Thirst*0.8, nd.Stress)}, {"shopping", "you're bored and want to look around a shop", nd.Boredom * 0.9},
		{"beach", "you want some fun and fresh air", nd.Fun * 0.85}, {"time", "you'd like to just hang out and talk with them", nd.Social * 0.8}}
	sort.Slice(cs, func(i, j int) bool { return cs[i].v > cs[j].v })
	if cs[0].v < 60 {
		return
	}
	ndMu.Lock()
	if x := ndByKey[n.Key]; x != nil {
		x.LastSuggest = time.Now()
	}
	ndMu.Unlock()
	o := newOffer(n, cs[0].kind, cs[0].why, false, s)
	if o == nil {
		return
	}
	trigger := fmt.Sprintf("(Nothing was said to you. %s, so you suggest it to %s now, in your own words, as a question: %s.)", capFirst(cs[0].why), playerName(), offerLine(o.ID))
	go npcRespond(n.ID, "player", trigger, 0)
}

// ---------------------------------------------------------------- offers

func offerOpenFor(key string) bool {
	offerMu.Lock()
	defer offerMu.Unlock()
	for _, o := range offers {
		if o.Key == key && (o.Status == "pending" || o.Status == "open" || o.Status == "accepted") {
			return true
		}
	}
	return false
}

// pickPlace: a real place of the kind, near the player (150 m to 2.5 km, the nearest few, one of them).
func pickPlace(kind string, s *Snapshot) (Place, bool) {
	want := map[string][]string{"dining": {"restaurant"}, "drinks": {"bar", "nightclub"}, "shopping": {"clothing", "store"}, "beach": {"beach", "park"}, "park": {"park", "beach"}}[kind]
	if len(want) == 0 || s == nil {
		return Place{}, false
	}
	l := nearestPlaces(s.Player.X, s.Player.Y, 60, func(p Place) bool {
		if strings.Contains(p.Flags, "closed") || strings.Contains(p.Flags, "demolished") || strings.Contains(p.Flags, "may-not-exist") || strings.Contains(p.Flags, "under-construction") {
			return false
		}
		d := math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y)
		if d < 120 || d > 2500 {
			return false
		}
		cl := classifyPlace(p)
		for _, w := range want {
			if cl == w {
				return true
			}
		}
		return false
	})
	if len(l) == 0 {
		return Place{}, false
	}
	k := 3
	if len(l) < k {
		k = len(l)
	}
	return l[rand.Intn(k)], true
}

// newOffer: something they'll ask for (pending until they've said it).
func newOffer(n NPC, kind, why string, fromAsk bool, s *Snapshot) *Offer {
	o := &Offer{NPC: n.ID, Key: n.Key, Name: n.Name, Kind: kind, Why: why, Status: "pending", Created: time.Now(), FromAsk: fromAsk, WasComp: isCompanionNPC(n)}
	switch kind {
	case "ride":
		d, ok := ownDestination(n)
		if !ok || s == nil || math.Hypot(d.X-s.Player.X, d.Y-s.Player.Y) < 300 {
			return nil
		}
		o.Place, o.X, o.Y, o.Z, o.Important = d.Name, d.X, d.Y, d.Z, true
	case "time":
	default:
		p, ok := pickPlace(kind, s)
		if !ok {
			return nil
		}
		o.Place, o.X, o.Y, o.Z = p.Name, p.X, p.Y, p.Z
	}
	offerMu.Lock()
	ofSeq++
	o.ID = fmt.Sprintf("offer_%d_%d", time.Now().Unix()%100000, ofSeq)
	offers = append(offers, o)
	if len(offers) > 100 {
		offers = offers[len(offers)-100:]
	}
	ofHint[n.ID], ofHintAt[n.ID] = "Ask "+playerName()+" now, in your own words: "+offerLineLocked(o)+".", time.Now()
	offerMu.Unlock()
	docWrite("offers", n.Name+": "+offerLine(o.ID)+" ("+why+")")
	return o
}

func offerLine(id string) string {
	offerMu.Lock()
	defer offerMu.Unlock()
	for _, o := range offers {
		if o.ID == id {
			return offerLineLocked(o)
		}
	}
	return ""
}

func offerLineLocked(o *Offer) string {
	dist := ""
	if s := currentWorld(); s != nil && o.X != 0 {
		dist = fmt.Sprintf(", about %.1f mi away", math.Hypot(o.X-s.Player.X, o.Y-s.Player.Y)/1609)
	}
	switch o.Kind {
	case "dining":
		return "going to get something to eat together at " + o.Place + dist
	case "drinks":
		return "going for drinks together at " + o.Place + dist
	case "shopping":
		return "going to " + o.Place + " to look around together" + dist
	case "beach", "park":
		return "going to " + o.Place + " together" + dist
	case "time":
		return "just hanging out together for a while"
	case "ride":
		return "a ride to " + o.Place + dist
	}
	return o.Kind
}

// offerNote: for their prompt: what to ask (once), what they've asked and are waiting on, or that they need
// nothing.
func offerNote(id string) []string {
	offerMu.Lock()
	defer offerMu.Unlock()
	if h, ok := ofHint[id]; ok && time.Since(ofHintAt[id]) < 60*time.Second {
		return []string{h}
	}
	for _, o := range offers {
		if o.NPC == id && o.Status == "accepted" {
			how := " You're going together now."
			if o.Kind != "time" && o.Kind != "ride" {
				how = " You're going together now, in " + playerName() + "'s car or on foot with them: not in your own car, not on your own."
			}
			return []string{playerName() + " agreed to your suggestion: " + offerLineLocked(o) + "." + how}
		}
		if o.NPC == id && o.Status == "open" && time.Since(o.Created) < 5*time.Minute {
			return []string{"You asked " + playerName() + " about " + offerLineLocked(o) + " and are waiting for their answer."}
		}
	}
	return nil
}

// offerVoiced: they said their line after being asked to raise it: the offer is open now.
func offerVoiced(id, speech string) {
	offerMu.Lock()
	defer offerMu.Unlock()
	if _, ok := ofHint[id]; !ok {
		return
	}
	delete(ofHint, id)
	for i := len(offers) - 1; i >= 0; i-- {
		o := offers[i]
		if o.NPC == id && o.Status == "pending" {
			if o.Kind == "none" {
				o.Status = "done"
				return
			}
			// (2.2.31) what they actually said decides: "I'm good, papi" isn't asking for anything
			if offerSaidNo(speech) {
				o.Status = "done"
				docWrite("offers", o.Name+" didn't ask after all: "+truncate(speech, 120))
				return
			}
			o.Status, o.Voiced = "open", true
			docWrite("offers", o.Name+" asked: "+truncate(speech, 120))
			return
		}
	}
}

var (
	ofAskRe      = regexp.MustCompile(`(?i)\b(do you need (help|anything|something)|need (any )?help( with anything)?|anything i can do|can i help|what (are|r) you (doing|up to) today|wan(t|na) (to )?go (somewhere|anywhere|out)|you hungry|are you hungry|hungry\?|you thirsty|need a ride|want a ride|is something (bothering|wrong)|what'?s wrong|you good\?|what do you wanna do|what do you want to do)\b`)
	ofAcceptRe   = regexp.MustCompile(`(?i)^\W*(sure|yes|yeah|yea|yep|ok(ay)?|alright|aight|bet|let'?s (go|do it|roll|ride)|i'?m down|down|sounds good|why not|of course|i'?ll (help|take you|drive you|go)|hop in|get in|come on|deal|count me in|i'?m in)\b`)
	ofDeclineRe  = regexp.MustCompile(`(?i)^\W*(no\b|nah|nope|i'?m good|not really|no thanks|pass\b|i can'?t|not interested|forget it)`)
	ofPostponeRe = regexp.MustCompile(`(?i)\b(maybe later|later\b|not now|another time|some other time|rain ?check|after this|in a bit|tomorrow)\b`)
	ofCancelRe   = regexp.MustCompile(`(?i)\b(never ?mind|change of plans?|let'?s not|forget (it|that)|we'?re not going|cancel (it|that))\b`)
	ofUnsureRe   = regexp.MustCompile(`(?i)\b(maybe|i don'?t know|idk|not sure|we'?ll see|hmm|possibly|depends)\b`)
)

// offersOnPlayerLine: the player said something: an answer to an open offer, a cancel, or a question that may
// lead to one (decided before they answer).
func offersOnPlayerLine(target, text string) {
	if !C().ConversationOffers {
		return
	}
	s := currentWorld()
	if s == nil {
		return
	}
	who := target
	if who == "" || who == groupTarget {
		who = lastPartnerOfPlayer(s)
	}
	// an answer to something they asked
	offerMu.Lock()
	var o *Offer
	for i := len(offers) - 1; i >= 0; i-- {
		x := offers[i]
		if (x.Status == "open" || x.Status == "accepted") && (who == "" || x.NPC == who) && time.Since(x.Created) < 10*time.Minute {
			o = x
			break
		}
	}
	offerMu.Unlock()
	if o != nil {
		switch {
		case o.Status == "accepted" && ofCancelRe.MatchString(text):
			offerEnd(o, "cancelled", "you called it off")
			return
		case o.Status != "open":
		case ofPostponeRe.MatchString(text):
			offerSet(o, "postponed")
			return
		case ofDeclineRe.MatchString(text):
			offerSet(o, "declined")
			return
		case ofAcceptRe.MatchString(text) && !ofUnsureRe.MatchString(text):
			offerAccept(o, text)
			return
		}
	}
	// a question: do they have something to ask?
	if who == "" || !ofAskRe.MatchString(text) {
		return
	}
	n := npcSnapshot(who)
	if n.Key == "" || n.Police || offerOpenFor(n.Key) {
		return
	}
	offerMu.Lock()
	last := askedAt[n.Key]
	askedAt[n.Key] = time.Now()
	offerMu.Unlock()
	kind, why := evaluateRequest(n, s, text, time.Since(last) < 10*time.Minute)
	if kind == "" {
		offerMu.Lock()
		ofHint[n.ID], ofHintAt[n.ID] = "Right now you don't need anything from "+playerName()+": if they ask, say so naturally (you're fine).", time.Now()
		offerMu.Unlock()
		return
	}
	newOffer(n, kind, why, true, s)
}

// lastPartnerOfPlayer: who the player has been talking with (the last 60 s), else the nearest companion.
func lastPartnerOfPlayer(s *Snapshot) string {
	ls := lastDLines(12)
	for i := len(ls) - 1; i >= 0; i-- {
		l := ls[i]
		if time.Since(l.Time) > 60*time.Second {
			break
		}
		if l.TargetID == "player" && l.SpeakerID != "player" {
			return l.SpeakerID
		}
		if l.SpeakerID == "player" && l.TargetID != "" && l.TargetID != "player" {
			return l.TargetID
		}
	}
	best, bd := "", 15.0
	for _, p := range s.Peds {
		if (p.Follower || p.Guard) && s.distToPlayer(p) < bd {
			best, bd = p.ID, s.distToPlayer(p)
		}
	}
	return best
}

// evaluateRequest: do they have a real request right now? From their needs, how well they know the player, and
// what's possible; often not.
func evaluateRequest(n NPC, s *Snapshot, line string, askedAgain bool) (string, string) {
	if askedAgain {
		return "", ""
	}
	v := relView(n.Key)
	low := strings.ToLower(partyNeedWords(line))
	ndMu.Lock()
	nd := ndByKey[n.Key]
	var c needs
	if nd != nil {
		c = *nd
	}
	ndMu.Unlock()
	tier := 0 // stranger
	switch v.Level {
	case "Acquaintance", "Familiar":
		tier = 1
	case "Friend", "Good Friend":
		tier = 2
	case "Close Friend", "Trusted Companion":
		tier = 3
	case "Hostile", "Disliked":
		return "", ""
	}
	if isCompanionNPC(n) && tier < 2 {
		tier = 2
	}
	if strings.Contains(low, "ride") && !isCompanionNPC(n) {
		if _, ok := ownDestination(n); ok {
			return "ride", "you do need to get somewhere"
		}
		return "", ""
	}
	if tier == 0 {
		if _, ok := ownDestination(n); ok && rand.Intn(100) < 30 {
			return "ride", "you could use a ride to where you're headed"
		}
		return "", ""
	}
	if strings.Contains(low, "hungry") {
		if c.Hunger >= 40 || nd == nil && rand.Intn(100) < 50 {
			return "dining", "you are hungry"
		}
		return "", ""
	}
	chance := 25 + int(v.Affinity/4) + 10*tier
	if rand.Intn(100) >= chance {
		return "", ""
	}
	opts := []string{"dining"}
	if tier >= 2 {
		opts = append(opts, "drinks", "shopping", "beach", "time")
	}
	if !isCompanionNPC(n) {
		if _, ok := ownDestination(n); ok {
			opts = append(opts, "ride")
		}
	}
	k := opts[rand.Intn(len(opts))]
	why := map[string]string{"dining": "you could eat", "drinks": "you'd like a drink with them", "shopping": "you've been meaning to go shopping", "beach": "you'd like some fresh air", "time": "you'd just like their company", "ride": "you need to get somewhere"}[k]
	return k, why
}

func offerSet(o *Offer, st string) {
	offerMu.Lock()
	o.Status, o.Decided = st, time.Now()
	offerMu.Unlock()
	docWrite("offers", o.Name+": "+offerLine(o.ID)+" → "+st)
	if st == "postponed" {
		ndMu.Lock()
		if nd := ndByKey[o.Key]; nd != nil {
			nd.LastSuggest = time.Now().Add(-time.Duration(C().ActivitySuggestCooldownMin/2) * time.Minute)
		}
		ndMu.Unlock()
	}
}

// offerAccept: a planned activity starts: GPS, them coming along, a session.
func offerAccept(o *Offer, line string) {
	offerMu.Lock()
	o.Status, o.Decided, o.PlayerLine = "accepted", time.Now(), truncate(line, 120)
	offerMu.Unlock()
	n := npcSnapshot(o.NPC)
	if o.X != 0 || o.Y != 0 {
		_ = setWaypoint(o.X, o.Y, o.Z)
	}
	s := currentWorld()
	if !o.WasComp && o.Kind != "time" {
		if o.Kind == "ride" && s != nil && s.Player.Veh {
			act("enter_vehicle", n, "", "")
		} else {
			runAction(s, n, "FollowPlayer", map[string]string{"_forced": "1"})
		}
	}
	typ := map[string]string{"dining": "dining", "drinks": "drinks", "shopping": "shopping", "beach": "outing", "park": "outing", "time": "time_together", "ride": "transport"}[o.Kind]
	actsMu.Lock()
	a := actGetLocked(typ, "planned:"+o.ID, "", o.X, o.Y)
	a.Place = firstNonEmpty(o.Place, "")
	a.OfferID, a.Initiator = o.ID, o.NPC
	a.Involvement[o.NPC], a.Names[o.NPC] = "participant", o.Name
	a.addEv("agreed:"+o.ID, playerName()+" agreed to "+offerLineLocked(o), "offer", 0.7, []string{o.NPC})
	a.restatus()
	sid := a.ID
	actsMu.Unlock()
	offerMu.Lock()
	o.Session = sid
	offerMu.Unlock()
	emitEvent("activity_started", map[string]any{"activity_id": sid, "activity": typ, "offer_id": o.ID, "place": o.Place}, o.NPC, "player",
		EmitOpts{Text: playerName() + " agreed to " + offerLine(o.ID) + " with " + o.Name, ShortLived: true, Importance: 2})
	docWrite("offers", o.Name+": accepted ("+truncate(line, 60)+"); "+typ+" "+sid)
}

// offersTick: planned activities: arrival, time spent, done; and the ones left behind.
func offersTick() {
	s := currentWorld()
	if s == nil {
		return
	}
	offerMu.Lock()
	var acc []*Offer
	for _, o := range offers {
		switch {
		case o.Status == "accepted":
			acc = append(acc, o)
		case (o.Status == "open" || o.Status == "pending") && time.Since(o.Created) > 10*time.Minute:
			o.Status = "expired"
		}
	}
	offerMu.Unlock()
	for _, o := range acc {
		p, here := s.ped(o.NPC)
		if here && !p.Dead {
			offerMu.Lock()
			o.LastSeen = time.Now()
			offerMu.Unlock()
		}
		if !here || p.Dead {
			// (2.2.31) gone for good, not missing from one snapshot: Jalen's dinner was dropped while he sat in your
			// car, 2 minutes after you said yes
			offerMu.Lock()
			last := o.LastSeen
			if last.IsZero() {
				last = o.Decided
			}
			offerMu.Unlock()
			if p.Dead || time.Since(last) > 90*time.Second {
				offerEnd(o, "abandoned", "they aren't around any more") // not your doing: no penalty
			}
			continue
		}
		pd := s.distToPlayer(p)
		switch o.Kind {
		case "ride":
			if math.Hypot(s.Player.X-o.X, s.Player.Y-o.Y) < 70 && s.Player.Speed < 1 && p.Inpv {
				act("leave_vehicle", npcSnapshot(o.NPC), "", "")
				offerEnd(o, "done", "dropped them at "+o.Place)
				continue
			}
		case "time":
			if pd < 40 && time.Since(o.Decided) >= 10*time.Minute {
				offerEnd(o, "done", "spent time together")
				continue
			}
		default:
			at := math.Hypot(s.Player.X-o.X, s.Player.Y-o.Y) < 50 && !s.Player.Veh && pd < 25
			offerMu.Lock()
			if at && o.Arrived.IsZero() {
				o.Arrived = time.Now()
			}
			arrived := o.Arrived
			offerMu.Unlock()
			need := map[string]time.Duration{"dining": 5 * time.Minute, "drinks": 5 * time.Minute, "shopping": 3 * time.Minute}[o.Kind]
			if need == 0 {
				need = 4 * time.Minute
			}
			if !arrived.IsZero() && time.Since(arrived) >= need && at {
				offerEnd(o, "done", "went to "+o.Place+" together")
				continue
			}
		}
		if time.Since(o.Decided) > 45*time.Minute {
			offerEnd(o, "abandoned", "never went")
		}
	}
}

// offerEnd: the planned activity is over: reward (once), memory, needs, them going their own way.
func offerEnd(o *Offer, st, why string) {
	offerMu.Lock()
	if o.Status != "accepted" {
		offerMu.Unlock()
		return
	}
	o.Status = st
	offerMu.Unlock()
	docWrite("offers", o.Name+": "+offerLine(o.ID)+" → "+st+" ("+why+")")
	actsMu.Lock()
	var sess *ActivitySession
	for _, a := range actsLive {
		if a.OfferID == o.ID {
			sess = a
		}
	}
	if sess != nil {
		sess.Ended = time.Now()
		sess.Outcome = why
		if st == "done" {
			sess.Confidence = math.Max(sess.Confidence, 0.9)
			actEndLocked(sess, "completed")
		} else {
			actEndLocked(sess, "abandoned")
		}
	}
	actsMu.Unlock()
	switch st {
	case "done":
		kind := map[string]string{"dining": "meal_together", "drinks": "drinks_together", "shopping": "shopping_together", "beach": "time_together", "park": "time_together", "time": "time_together", "ride": "ride_given"}[o.Kind]
		if o.Kind == "dining" && !sessHasAte(sess) {
			kind = "time_together" // nothing showed they ate: not called a meal
		}
		if C().RelProgression {
			applyRel(o.Key, "offer:"+o.ID+":"+o.Key, kind, "offer", "you followed through: "+offerLine(o.ID), nil, RewardCtx{Requested: true})
		}
		needsSatisfied(o.Key, map[string]string{"dining": "dining", "drinks": "drinks", "shopping": "shopping", "beach": "beach", "park": "park", "time": "time_together", "ride": ""}[o.Kind])
	case "abandoned":
		if why == "never went" && o.Important && C().RelProgression {
			applyRel(o.Key, "offer-abandoned:"+o.ID+":"+o.Key, "abandoned_request", "penalty", "you said you'd help and never did: "+offerLine(o.ID), nil, RewardCtx{})
		}
	case "cancelled":
		offerMu.Lock()
		l := append(ofCancels[o.Key], time.Now())
		var keep []time.Time
		for _, t := range l {
			if time.Since(t) < 24*time.Hour {
				keep = append(keep, t)
			}
		}
		ofCancels[o.Key] = keep
		offerMu.Unlock()
		if len(keep) >= 2 && C().RelProgression {
			applyRel(o.Key, fmt.Sprintf("offer-cancels:%s:%d", o.Key, len(keep)), "wasted_time", "penalty", "you keep calling off plans you agreed to", nil, RewardCtx{})
		}
		addMemory(o.NPC, playerName()+" agreed to "+offerLine(o.ID)+", then called it off.")
	}
	if !o.WasComp && o.Kind != "time" {
		if f := npcSnapshot(o.NPC); f.Following {
			go runAction(currentWorld(), f, "StopFollowing", map[string]string{"_forced": "1"})
		}
	}
}

func sessHasAte(a *ActivitySession) bool {
	if a == nil {
		return false
	}
	actsMu.Lock()
	defer actsMu.Unlock()
	for _, e := range a.Evidence {
		if strings.HasPrefix(e.Key, "ate:") {
			return true
		}
	}
	// the place's own recognition may have seen it
	for _, x := range actsDone {
		if x.Place == a.Place && x.Ended.After(a.Started) {
			for _, e := range x.Evidence {
				if strings.HasPrefix(e.Key, "ate:") {
					return true
				}
			}
		}
	}
	return false
}

func webOffers(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/offers", func(w http.ResponseWriter, r *http.Request) {
		offerMu.Lock()
		out := make([]Offer, 0, len(offers))
		for i := len(offers) - 1; i >= 0; i-- {
			out = append(out, *offers[i])
		}
		offerMu.Unlock()
		writeJSON(w, map[string]any{"offers": out})
	})
	mux.HandleFunc("GET /api/v1/needs", func(w http.ResponseWriter, r *http.Request) {
		ndMu.Lock()
		out := map[string]any{}
		for k, v := range ndByKey {
			out[k] = map[string]any{"name": socialKeyName(k), "hunger": math.Round(v.Hunger), "thirst": math.Round(v.Thirst), "fatigue": math.Round(v.Fatigue), "boredom": math.Round(v.Boredom),
				"stress": math.Round(v.Stress), "social": math.Round(v.Social), "fun": math.Round(v.Fun), "last_suggest": v.LastSuggest}
		}
		ndMu.Unlock()
		writeJSON(w, map[string]any{"needs": out})
	})
	// a companion activity or favor for someone, on request (the same checks: a real place near you)
	mux.HandleFunc("POST /api/v1/offers/generate", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ ID, Kind, Why string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(w, 400, "bad json")
			return
		}
		n := npcSnapshot(resolveWho(in.ID))
		if n.Key == "" {
			fail(w, 404, "no such person")
			return
		}
		if in.Kind == "" {
			k, why := evaluateRequest(n, currentWorld(), "", false)
			in.Kind, in.Why = k, firstNonEmpty(in.Why, why)
		}
		if in.Kind == "" {
			writeJSON(w, map[string]any{"ok": false, "why": "they have nothing to ask right now"})
			return
		}
		o := newOffer(n, in.Kind, firstNonEmpty(in.Why, "you'd like to"), false, currentWorld())
		if o == nil {
			writeJSON(w, map[string]any{"ok": false, "why": "no fitting place or destination near you"})
			return
		}
		go npcRespond(n.ID, "player", "(Nothing was said to you. You bring it up with "+playerName()+" now, as a question: "+offerLine(o.ID)+".)", 0)
		writeJSON(w, map[string]any{"ok": true, "offer": o})
	})
}

func needsLoop() {
	for range time.Tick(30 * time.Second) {
		needsTick()
	}
}

func offersLoop() {
	for range time.Tick(3 * time.Second) {
		offersTick()
	}
}

var (
	offerNoRe  = regexp.MustCompile(`(?i)\b(i'?m good|i'?m fine|i'?m straight|nah\b|no thanks|nothing,? (really|thanks)|don'?t need (anything|nothin)|all good|i'?m cool)`)
	offerYesRe = regexp.MustCompile(`(?i)\b(yeah|yes|hell yeah|let'?s|sure|i'?m down|bet\b|wanna|want to|could you|can you|would you|you down|you wanna)`)
)

// offerSaidNo (2.2.31): their line turns it down instead of asking.
func offerSaidNo(speech string) bool {
	sp := spokenPart(speech)
	return offerNoRe.MatchString(sp) && !offerYesRe.MatchString(sp)
}
