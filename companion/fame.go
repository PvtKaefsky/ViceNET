package main

// (2.4.1) Public officials are recognised. A mayor, deputy mayor, governor, commissioner, police chief or the like
// (the people with pull over the police: policesway.go) standing with the player is someone everyone around can
// see is really them: their face is on the news.
//
//   - Everyone near them knows who's standing there ([WHO'S HERE] in their prompt): never asks for ID or doubts
//     it's them, and the police treat a request from them as one from someone above them.
//   - Now and then a bystander reacts: walks up starstruck or curious, or mutters to themselves, wondering if that
//     really is them. At most one every 75 s, each person once in 20 minutes, never in a fight, a chase, a story
//     scene or while someone's talking. Settings → World Registry: "People recognise officials" (fame_reactions).

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"sync"
	"time"
)

type famousHere struct {
	ped       Ped
	n         NPC
	title     string
	companion bool
}

const famousNearM = 8.0 // with the player: within this of them

// famousNearPlayer: the officials standing with the player right now (the player's companions among them).
func famousNearPlayer(s *Snapshot) []famousHere {
	if s == nil || !C().WorldRegistry {
		return nil
	}
	var out []famousHere
	for _, p := range s.Peds {
		if !p.Human || p.Dead || s.distToPlayer(p) > famousNearM {
			continue
		}
		n := npcSnapshot(p.ID)
		if n.Key == "" || n.VNID == "" {
			continue
		}
		t := policeSwayOf(n)
		if t == "" || len(t) > 60 { // a title, not a whole job description
			continue
		}
		out = append(out, famousHere{ped: p, n: n, title: t, companion: n.Following || n.Guard || p.Follower || p.Guard})
	}
	return out
}

func titleWithCity(t string) string {
	l := strings.ToLower(t)
	if strings.Contains(l, " of ") || strings.Contains(l, "united states") || strings.Contains(l, "state ") || strings.Contains(l, "county") {
		return t
	}
	if strings.Contains(l, "mayor") || strings.Contains(l, "police") || strings.Contains(l, "chief of staff") {
		return t + " of Vice City"
	}
	return t
}

// famousNote: who's standing here, for anyone near them (not the officials themselves).
func famousNote(n NPC) string {
	s := currentWorld()
	if s == nil || n.Key == "" {
		return ""
	}
	me, ok := s.ped(n.ID)
	if !ok || s.distToPlayer(me) > 40 {
		return ""
	}
	var parts []string
	police := n.Police || groupName(uint32(me.Grp)) == "COP"
	him := playerName() // (2.4.2) by name only when they know it
	if !n.KnowsName && !n.Following {
		him = "the man with them (a stranger to you: you don't know his name or anything about him)"
	}
	for _, f := range famousNearPlayer(s) {
		if f.n.Key == n.Key {
			continue
		}
		w := fmt.Sprintf("%s, the %s", f.n.Name, titleWithCity(f.title))
		w += " (with " + him + ")"
		parts = append(parts, w)
	}
	if len(parts) == 0 {
		return ""
	}
	line := fmt.Sprintf("[WHO'S HERE] Standing right here: %s. You can see it's really them: their face is on the news and all over the city. Never ask them or the people with them for ID or proof, and never doubt it's them.", strings.Join(parts, "; "))
	if police {
		line += " To you they're above anyone in your department: a request from them (a protection detail, getting your commissioner or chief on the phone) you take seriously and act on, politely."
		for _, f := range famousNearPlayer(s) {
			if judicialTitle(f.title) && f.n.Key != n.Key {
				line += " " + f.n.Name + " is " + map[bool]string{true: "a judge", false: "a district attorney"}[strings.Contains(strings.ToLower(f.title), "judge") || strings.Contains(strings.ToLower(f.title), "justice")] + ": the police hold them in the very highest regard. Show them deep respect (\"Your Honor\" for a judge, \"sir\" or \"ma'am\"), never talk back to them, and do what they ask."
				break
			}
		}
	} else {
		line += " Seeing them in person is a big deal: you can be starstruck, curious, wary or unimpressed, as you are."
	}
	return line
}

var (
	fameMu    sync.Mutex
	fameLast  time.Time
	fameAsked = map[string]time.Time{}
)

func fameLoop() {
	t := time.NewTicker(5 * time.Second)
	for range t.C {
		func() {
			defer func() { _ = recover() }()
			fameTick(currentWorld())
		}()
	}
}

func fameTick(s *Snapshot) {
	c := C()
	if s == nil || !c.FameReactions || !c.GameMaster || !gameActive() || speechBusy() || p0Active.Load() > 0 || storyTalking() || s.Player.Combat || s.Player.Wanted > 0 {
		return
	}
	fameMu.Lock()
	recent := time.Since(fameLast) < 75*time.Second
	fameMu.Unlock()
	if recent || time.Since(lastPlayerLineAt()) < 8*time.Second {
		return
	}
	fs := famousNearPlayer(s)
	if len(fs) == 0 {
		return
	}
	f := fs[rand.Intn(len(fs))]
	type cand struct {
		p Ped
		d float64
	}
	var cs []cand
	for _, p := range s.Peds {
		if p.Dead || !p.Human || p.Prot || p.Combat || p.Flee || p.Ragdoll || p.Conv || p.Follower || p.Guard || p.Veh && !(p.Open != nil && *p.Open) || p.ID == f.ped.ID {
			continue
		}
		g := groupName(uint32(p.Grp))
		if g == "COP" || g == "REL_PLAYER_COP" { // the police have their own business with them
			continue
		}
		if _, af := afraidState(p.ID); af {
			continue
		}
		d := pedDist(p, f.ped)
		if d < 3 || d > 18 {
			continue
		}
		n := npcSnapshot(p.ID)
		if n.Following || n.Guard || isCompanionID(p.ID) || n.Key != "" && policeSwayOf(n) != "" {
			continue
		}
		fameMu.Lock()
		at, asked := fameAsked[firstNonEmpty(n.Key, p.ID)]
		fameMu.Unlock()
		if asked && time.Since(at) < 20*time.Minute {
			continue
		}
		cs = append(cs, cand{p, d})
	}
	if len(cs) == 0 {
		return
	}
	pick := cs[rand.Intn(len(cs))].p
	id := pick.ID
	who := firstNonEmpty(f.n.Name, "them")
	title := titleWithCity(f.title)
	fameMu.Lock()
	fameLast = time.Now()
	fameAsked[firstNonEmpty(npcSnapshot(id).Key, id)] = time.Now()
	fameMu.Unlock()
	walkUp := rand.Float64() < 0.55 && !pick.Veh && math.Abs(pick.Z-f.ped.Z) < 3
	// (2.4.2) the man with them is a stranger to the bystander (unless they really know him): no name, nothing
	// assumed about him or what they're doing together
	with := "a man you don't know"
	if bn := npcSnapshot(id); bn.KnowsName || bn.Following {
		with = playerName()
	}
	stranger := " You know nothing about the man with them: don't guess who he is or what they're doing together."
	if with == playerName() {
		stranger = ""
	}
	var trig, to string
	if walkUp {
		trig = fmt.Sprintf("(You've just recognised %s, the %s, standing right there with %s. Seeing them in person is a big deal: go up and say something to them (to the official, not to him), the way you would: starstruck, a fan, nervous, asking for a photo, a complaint about the city, or a question.%s)", who, title, with, stranger)
		to = f.ped.ID
		getNPC(id)
		act("approach", npcSnapshot(id), f.ped.ID, "")
	} else {
		trig = fmt.Sprintf("(You think you've just spotted %s, the %s, over there with %s. Mutter to yourself about it: is that really them? What are they doing around here?%s)", who, title, with, stranger)
		to = "self"
	}
	docWrite("fame", fmt.Sprintf("%s recognised %s (%s)", npcName(id), who, map[bool]string{true: "walks up", false: "mutters"}[walkUp]))
	delay := time.Duration(0)
	if walkUp {
		delay = 3 * time.Second
	}
	go func() {
		time.Sleep(delay)
		requestSpeak(P4Continuation, "", trig, 0, func(t *SpeechTurn) { getNPC(id); npcRespondT(id, to, trig, 1, t) })
	}()
}
