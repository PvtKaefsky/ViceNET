package main

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"
)

// (2.1.90) Crouching is stealth, and hostiles listen.
//
//   - Crouched (the game's sneak), your companions say nothing unless you speak to them yourself and they answer:
//     no Game Master scenes, no check-ins, no reactions, no chatter. A companion in a fight still shouts (the
//     fight gave you away already). Setting: "Companions go quiet while you crouch".
//   - Crouched, what you say carries less far: the people who can hear you are within "Crouched: your voice
//     carries (%)" of the usual hearing distance.
//   - Someone hostile to you who hears you or your companions talk and can't see you (out of sight, or more than
//     25 m off) comes to look: they head for where the voice came from and call out ("Who's there?", "What was
//     that?"), tense, not chatty. Hostile = the game has them disliking or hating you, a gang whose people you
//     hurt lately, the police while you're wanted, or anyone where you're trespassing. At most the two nearest
//     each time, each at most every 45 s. Setting: "Hostiles come to look when they hear voices".
//   - Trespassing: when someone in the game warns you off (the game's own "warn off a trespasser" line), the
//     area around them (60 m, 15 minutes) is somewhere you're not wanted. Everyone there knows it in their
//     prompt (tense, warn you off, no friendly chat), and counts as hostile for the above.
//   - Spotted: while you sneak, someone hostile who suddenly has you in sight reacts on the spot: they shout at
//     you and come at you (at most every 60 s each).

var groupLineAt atomic.Int64 // (2.1.90) when the player last spoke to the whole group

func crouching() bool {
	s := currentWorld()
	return s != nil && s.Player.Stealth
}

// speechRadius: how far the player's voice carries: the usual nearby distance, less when crouched.
func speechRadius() float64 {
	r := nearbyR()
	if crouching() {
		pct := C().CrouchHearPct
		if pct <= 0 || pct > 100 {
			pct = 45
		}
		r = math.Max(5, r*float64(pct)/100)
	}
	return r
}

// crouchSilenced: a companion's line while the player crouches is dropped, unless it answers the player's own
// words to them (or to the group) in the last 30 s, or they're fighting.
func crouchSilenced(speaker, target string, chain int) bool {
	if !C().CrouchSilence || !crouching() {
		return false
	}
	if !isCompanionNPC(npcSnapshot(speaker)) {
		return false
	}
	if w := currentWorld(); w != nil {
		if p, ok := w.ped(speaker); ok && p.Combat {
			return false
		}
	}
	if chain == 0 && target == "player" && time.Since(lastPlayerLineAt()) < 30*time.Second &&
		(replyTo() == speaker || time.Since(time.UnixMilli(groupLineAt.Load())) < 30*time.Second) {
		return false
	}
	return true
}

// ---------------------------------------------------------------- trespassing

type trespassZone struct {
	x, y  float64
	until time.Time
	by    string
}

var (
	tzMu  sync.Mutex
	tzone []trespassZone
)

// noteTrespass: the game had someone warn the player off (PROVOKE_TRESPASS).
func noteTrespass(id string) {
	s := currentWorld()
	if s == nil {
		return
	}
	x, y := s.Player.X, s.Player.Y
	if playerHasPropertyAccess(s.Player.X, s.Player.Y, s.Player.Z, s.Player.Interior) { // (2.3.6) their own place
		docWrite("stealth", npcName(id)+"'s warning (the game's trespass line) ignored: "+playerName()+" is in their own place")
		return
	}
	if p, ok := s.ped(id); ok {
		x, y = p.X, p.Y
	}
	tzMu.Lock()
	keep := tzone[:0]
	for _, z := range tzone {
		if time.Now().Before(z.until) && math.Hypot(z.x-x, z.y-y) > 30 {
			keep = append(keep, z)
		}
	}
	tzone = append(keep, trespassZone{x, y, time.Now().Add(15 * time.Minute), id})
	tzMu.Unlock()
	docWrite("stealth", npcName(id)+" warned "+playerName()+" off: trespassing here (60 m, 15 minutes)")
	emitEvent("trespass", map[string]any{}, id, "player", EmitOpts{Text: npcName(id) + " warned " + playerName() + " off: they're not supposed to be here", Importance: 3})
}

// trespassAt: the player is somewhere they've been warned off, near (x, y).
func trespassAt(x, y float64) bool {
	tzMu.Lock()
	hit := false
	for _, z := range tzone {
		if time.Now().Before(z.until) && math.Hypot(z.x-x, z.y-y) <= 60 {
			hit = true
			break
		}
	}
	tzMu.Unlock()
	return hit && !accessAtXY(x, y) // (2.3.6) never in the player's own building or business
}

// trespassNote: for anyone (not a companion) where the player has been warned off.
func trespassNote(n NPC) []string {
	if isCompanionNPC(n) {
		return nil
	}
	s := currentWorld()
	if s == nil {
		return nil
	}
	p, ok := s.ped(n.ID)
	if !ok || !trespassAt(s.Player.X, s.Player.Y) || !trespassAt(p.X, p.Y) {
		return nil
	}
	return []string{playerName() + " is somewhere they're not supposed to be: they were already warned off around here. You don't want them here: you're tense and suspicious, you warn them off, threaten them or call for someone; no friendly small talk."}
}

// ---------------------------------------------------------------- hostiles hear voices

func hostileNow(s *Snapshot, p Ped) bool {
	if p.Dead || !p.Human || p.Follower || p.Guard || p.Prot || isEmployee(p.ID) {
		return false
	}
	if p.Rel == 4 || p.Rel == 5 {
		return true
	}
	if n := npcSnapshot(p.ID); n.Key != "" && hostileToPlayer(n) { // ViceNet's own record: an enemy of yours
		return true
	}
	if isCopGroup(p.Grp) && s.Player.Wanted > 0 {
		return true
	}
	if g := gangOf(p); g != "" && storyHostileOK(npcSnapshot(p.ID)) && playerCrossedGang(s, g) != "" {
		return true
	}
	return trespassAt(p.X, p.Y) && trespassAt(s.Player.X, s.Player.Y)
}

var heardVoiceAt sync.Map // ped id -> time.Time

// hostilesHear: a line from the player or a companion at (x, y, z), carrying r metres.
func hostilesHear(from string, x, y, z, r float64) {
	if !C().HostilesInvestigate {
		return
	}
	s := currentWorld()
	if s == nil {
		return
	}
	type cand struct {
		p Ped
		d float64
	}
	var cs []cand
	for _, p := range s.Peds {
		if p.Combat || p.Tgt != "" || p.Veh || p.Flee || !hostileNow(s, p) {
			continue
		}
		d := dist3(p.X, p.Y, p.Z, x, y, z)
		if d > r || d < 2 {
			continue
		}
		// they can see you: not a voice from nowhere (the conversation itself handles it)
		dp := s.distToPlayer(p)
		if p.Los != nil && *p.Los && dp < 25 {
			continue
		}
		if v, ok := heardVoiceAt.Load(p.ID); ok && time.Since(v.(time.Time)) < 45*time.Second {
			continue
		}
		cs = append(cs, cand{p, d})
	}
	for i := 0; i < len(cs); i++ { // nearest first
		for j := i + 1; j < len(cs); j++ {
			if cs[j].d < cs[i].d {
				cs[i], cs[j] = cs[j], cs[i]
			}
		}
	}
	if len(cs) > 2 {
		cs = cs[:2]
	}
	who := "voices"
	if from != "player" {
		who = "someone talking"
	}
	for i, c := range cs {
		id := c.p.ID
		heardVoiceAt.Store(id, time.Now())
		a := rand.Float64() * 2 * math.Pi
		sendCmd("ACT", "goto", id, noID, fmt.Sprintf("%.1f,%.1f,%.1f", x+2*math.Cos(a), y+2*math.Sin(a), z))
		docWrite("stealth", fmt.Sprintf("%s heard %s %.0f m off, out of sight: coming to look", npcName(id), who, c.d))
		if i > 0 {
			continue // one of them calls out; the other just comes
		}
		trig := fmt.Sprintf("(You hear %s nearby, somewhere out of sight, about %.0f m away. You don't know who it is and you don't like it. You're tense and alert, not chatty: call out something like \"Who's there?\", \"Hello?\" or \"What was that?\" and go and check it out. One short line.)", who, c.d)
		requestSpeak(P2Urgent, "heard-voices", trig, 0, func(t *SpeechTurn) { npcRespondT(id, "self", trig, 1, t) })
	}
}

// ---------------------------------------------------------------- spotted while sneaking

var spottedAt sync.Map // ped id -> time.Time

// noteSpotted: called for each ped who has the sneaking player in sight right now.
func noteSpotted(p Ped, before time.Time) {
	if !C().HostilesInvestigate || time.Since(before) < 30*time.Second {
		return // they already had you in sight a moment ago: nothing new
	}
	s := currentWorld()
	if s == nil || p.Combat || !hostileNow(s, p) {
		return
	}
	if v, ok := spottedAt.Load(p.ID); ok && time.Since(v.(time.Time)) < time.Minute {
		return
	}
	spottedAt.Store(p.ID, time.Now())
	id := p.ID
	sendCmd("ACT", "face", id, noID, "")
	sendCmd("ACT", "approach", id, noID, "")
	trig := "(You just caught someone sneaking around here: " + playerName() + ", creeping up where they shouldn't be. You're not having it: shout at them right now (\"Hey! Who the fuck are you?\", \"You're not supposed to be here!\") and go at them. One short line.)"
	if trespassAt(s.Player.X, s.Player.Y) {
		trig = "(You just caught " + playerName() + " sneaking around after they were already warned off. Shout at them right now and go at them. One short line.)"
	}
	docWrite("stealth", npcName(id)+" spotted "+playerName()+" sneaking: reacting")
	requestSpeak(P2Urgent, "spotted", trig, 0, func(t *SpeechTurn) { npcRespondT(id, "player", trig, 1, t) })
}
