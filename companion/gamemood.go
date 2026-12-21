package main

import (
	"fmt"
	"math"
	rnd "math/rand"
	"strings"
	"sync"
	"time"
)

// (2.1.95) In-game mood. The game has no "how does this ped feel" to read (it only lets scripts push a mood onto a
// face), so it's read from what the game says is happening to them, twice a second, for people within 30 m:
// a gun pointed at them, running for their life, knocked down, writhing, hit by a car, stunned, just hurt, in a
// fight, reacting to a threat, gunshots right by them, a friend going down, a car crash. A change is:
//   - their mood (what the dashboard shows, and what their prompts say),
//   - their tone of voice while it lasts,
//   - an event ("mood_change") the trigger "vicenet_mood_reacts" makes them say something on, once per change,
//     only when nobody else has them saying something already (one line per thing that happens).
// 20 seconds of nothing: they calm down, back to the mood they had.

type gameMoodState struct {
	mood, why string
	since     time.Time
	calmSince time.Time
	lastReact time.Time
	prevMood  string // their mood from before it started
	lastEmit  string
	// (sticky flags from the game: only the moment they turn on counts) and the health they had
	hitvAt, vcAt, hurtAt time.Time
	prevHitv, prevVc     bool
	lastHP               int
	hurtByYou            bool
}

var lastPlayerShot, lastAnyShot time.Time // (2.1.96) when the player / anyone near last fired

var (
	gmoodMu  sync.Mutex
	gmoods   = map[string]*gameMoodState{}
	talkReq  sync.Map // ped id -> time something asked them to speak (any path)
	gmoodTon = map[string]string{
		"threatened": "terrified", "terrified": "terrified", "in pain": "pleading", "hurt": "pleading",
		"shocked": "surprised", "angry": "furious", "scared": "scared", "worried": "nervous",
		"shaken": "nervous", "alarmed": "nervous", "panicked": "terrified",
	}
)

// noteTalkRequest: something is making this ped speak now (a reaction, a trigger, an answer).
func noteTalkRequest(id string) {
	if id != "" && id != "player" {
		talkReq.Store(id, time.Now())
	}
}

func talkRequestedWithin(id string, d time.Duration) bool {
	if v, ok := talkReq.Load(id); ok {
		return time.Since(v.(time.Time)) < d
	}
	return false
}

// readGameMood: their mood from what's happening to them right now ("" = nothing out of the ordinary).
func readGameMood(s *Snapshot, p Ped, st *gameMoodState, shots [][2]float64, downNear map[string]string) (string, string) {
	now := time.Now()
	hitv, vc, hurt := now.Sub(st.hitvAt) < 4*time.Second, now.Sub(st.vcAt) < 4*time.Second, now.Sub(st.hurtAt) < 5*time.Second
	pn := playerName()
	aimed := s.Player.Aim == p.ID && s.Player.Armed
	switch {
	case p.Down || p.DS >= 4:
		return "in pain", "you're down on the ground, badly hurt"
	case p.Wr:
		return "in pain", "you're on the ground, hurt, trying to crawl"
	case aimed && !p.Combat:
		return "threatened", pn + " is pointing a gun at you"
	case p.Vf:
		return "panicked", "your car is on fire"
	case hitv:
		return "shocked", "a car just hit you"
	case p.Vr:
		return "shocked", "your car just rolled over"
	case p.Flee:
		return "terrified", "you're running for your life"
	case p.Stun:
		return "in pain", "you've been stunned"
	case p.Ragdoll && !p.Veh:
		return "shocked", "you just got knocked off your feet"
	case hurt && st.hurtByYou:
		return "hurt", playerName() + " just hurt you"
	case hurt:
		return "hurt", "you just got hurt"
	case aimed:
		return "angry", pn + " is pointing a gun at you in a fight"
	case p.Combat && p.Tgt == "player":
		return "angry", "you're fighting " + pn
	case p.Combat || p.Mel:
		return "angry", "you're in a fight"
	}
	for _, sh := range shots {
		if math.Hypot(sh[0]-p.X, sh[1]-p.Y) < 30 {
			if p.Follower {
				return "alarmed", "shots are being fired right by you"
			}
			return "scared", "someone is shooting right by you"
		}
	}
	if who, ok := downNear[p.ID]; ok {
		return "worried", who
	}
	if p.Thr != nil && *p.Thr {
		return "alarmed", "something threatening is going on around you"
	}
	if vc && p.Veh {
		return "shaken", "your car just hit something"
	}
	return "", ""
}

func gameMoodLoop() {
	for {
		time.Sleep(500 * time.Millisecond)
		func() {
			defer func() { recover() }() // never takes ViceNet down
			gameMoodTick()
		}()
	}
}

func gameMoodTick() {
	s := currentWorld()
	if s == nil || !C().GameMoods {
		return
	}
	// gunshots: the player's and anyone's within 60 m
	var shots [][2]float64
	if s.Player.Shooting {
		lastPlayerShot, lastAnyShot = time.Now(), time.Now()
	}
	if s.Player.Shooting && !s.Player.Sil {
		shots = append(shots, [2]float64{s.Player.X, s.Player.Y})
	}
	for _, p := range s.Peds {
		if p.Shoot && math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y) < 60 {
			lastAnyShot = time.Now()
		}
		if p.Shoot && !p.Sil && math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y) < 60 {
			shots = append(shots, [2]float64{p.X, p.Y})
		}
	}
	// companions see one of their own (or you, badly hurt) go down
	downNear := map[string]string{}
	var followers []Ped
	for _, p := range s.Peds {
		if p.Follower && !p.Dead {
			followers = append(followers, p)
		}
	}
	for _, f := range followers {
		if s.Player.MaxHP > 0 && s.Player.HP > 0 && float64(s.Player.HP) < 0.25*float64(s.Player.MaxHP) {
			downNear[f.ID] = playerName() + " is badly hurt"
		}
		for _, o := range followers {
			if o.ID != f.ID && (o.Down || o.Wr || o.Dead) && math.Hypot(o.X-f.X, o.Y-f.Y) < 25 {
				downNear[f.ID] = npcName(o.ID) + " just went down"
			}
		}
	}
	now := time.Now()
	seen := map[string]bool{}
	for _, p := range s.Peds {
		if !p.Human || p.Dead || p.Conv || p.PC != 0 || math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y) > 30 {
			continue
		}
		seen[p.ID] = true
		gmoodMu.Lock()
		st := gmoods[p.ID]
		if st == nil {
			st = &gameMoodState{lastHP: p.HP, prevHitv: p.Hitv, prevVc: p.Vc}
			gmoods[p.ID] = st
		}
		if p.Hitv && !st.prevHitv {
			st.hitvAt = now
		}
		if p.Vc && !st.prevVc {
			st.vcAt = now
		}
		freshHurt := false
		if p.HP > 0 && st.lastHP > 0 && p.HP < st.lastHP-5 && !p.Wrp {
			// (2.1.96) the first hit on someone who wasn't hurt already and isn't fighting you: a line right away
			wasHurt := st.mood == "hurt" || st.mood == "in pain" || now.Sub(st.hurtAt) < 20*time.Second
			freshHurt = !wasHurt && !(p.Combat && p.Tgt == "player")
			st.hurtAt, st.hurtByYou = now, p.Dmg
		}
		st.prevHitv, st.prevVc, st.lastHP = p.Hitv, p.Vc, p.HP
		mood, why := readGameMood(s, p, st, shots, downNear)
		changed := false
		if mood != "" {
			st.calmSince = time.Time{}
			if mood != st.mood {
				if st.mood == "" {
					st.prevMood = npcSnapshot(p.ID).Mood
				}
				st.mood, st.why, st.since, changed = mood, why, now, true
			} else {
				st.why = why
			}
		} else if st.mood != "" {
			if st.calmSince.IsZero() {
				st.calmSince = now
			} else if now.Sub(st.calmSince) > 20*time.Second {
				prev := st.prevMood
				st.mood, st.why, st.lastEmit = "", "", ""
				gmoodMu.Unlock()
				if k := npcKeyFor(p.ID); k != "" {
					withNPC(k, func(x *NPC) {
						x.GameMood, x.GameMoodWhy = "", ""
						if prev != "" {
							x.Mood = prev
						}
					})
				}
				continue
			}
		}
		react := changed && now.Sub(st.lastReact) > 25*time.Second && st.lastEmit != mood
		if freshHurt { // this one says it now, on the combat model; the slower mood reaction stands aside
			react = false
			st.lastReact, st.lastEmit = now, st.mood
		}
		if react {
			st.lastReact, st.lastEmit = now, mood
		}
		gmoodMu.Unlock()
		if freshHurt && rnd.Float64() < 0.85 {
			go hurtShout(s, p, st.hurtByYou)
		}
		if changed {
			if k := npcKeyFor(p.ID); k != "" {
				withNPC(k, func(x *NPC) { x.Mood, x.GameMood, x.GameMoodWhy = mood, mood, why })
			}
			docWrite("mood", fmt.Sprintf("%s: %s (%s)", npcName(p.ID), mood, why))
		}
		if react {
			go moodReact(p.ID, mood, why)
		}
	}
	gmoodMu.Lock()
	for id, st := range gmoods { // people out of range or gone: forgotten after a minute
		if !seen[id] && now.Sub(st.since) > time.Minute {
			delete(gmoods, id)
		}
	}
	gmoodMu.Unlock()
}

// hurtShout (2.1.96): someone who just got hit, out of nowhere (not already hurt, not fighting you), cries out
// at once: the quick combat model, one short line about the pain, the shock, begging. How they got hurt, from what
// the game shows that moment: shot (you or someone near fired just now), hit by a car, else punched or beaten.
// Where the hit landed isn't something ViceNet reads from the game: the line names a body part of their choosing.
func hurtShout(s *Snapshot, p Ped, byYou bool) {
	how := "hit, hard (a punch or a blow)"
	switch {
	case p.Hitv:
		how = "hit by a car"
	case time.Since(lastPlayerShot) < 1500*time.Millisecond && byYou:
		how = "SHOT, by " + playerName()
	case time.Since(lastAnyShot) < 1500*time.Millisecond:
		how = "SHOT"
	case byYou:
		how = "hit by " + playerName() + " (a punch or a blow)"
	}
	state := ""
	switch {
	case p.Down || p.DS >= 4 || p.Wr:
		state = " You're on the ground."
	case p.Ragdoll:
		state = " You've been knocked off your feet."
	}
	ev := fmt.Sprintf("You just got %s, out of nowhere: you weren't fighting anyone.%s Cry out ONE short line right now, the way someone really would the second it happens: the pain and where it hurts, the shock, begging for your life or for help. Like \"OUCH, MY LEG!\", \"MY CHEST, I'M BLEEDING, HELP ME!\", \"HE ACTUALLY SHOT ME, PLEASE DON'T KILL ME!\" (your own words, not these). Shouted, raw, a few words.", how, state)
	noteTalkRequest(p.ID)
	docWrite("mood", npcName(p.ID)+": hurt out of nowhere ("+how+"): a line right away")
	id := p.ID
	requestSpeak(P2Urgent, "hurt-"+id, ev, 0, func(t *SpeechTurn) {
		if !claim(id) {
			return
		}
		defer release(id)
		w := currentWorld()
		if w == nil {
			return
		}
		q, ok := w.ped(id)
		if !ok || q.Dead || unconscious(q) {
			return
		}
		reactAs(w, q, ev, true)
	})
}

// moodReact: the event the mood trigger fires on, unless something else already has them talking about it
// (the gun-pointed reaction, an answer to you, a hit-by-car line): one line per thing that happens.
func moodReact(id, mood, why string) {
	if talkRequestedWithin(id, 8*time.Second) {
		return
	}
	// the others start first: the gun-pointed reaction comes 1.2 s into the aim, a hit-by-car line right away
	wait := 2500 * time.Millisecond
	if mood == "threatened" {
		wait = 3500 * time.Millisecond
	}
	time.Sleep(wait)
	if talkRequestedWithin(id, 10*time.Second) || pedSpeakingNow(id) {
		return
	}
	if cur, _ := gameMoodOf(id); cur != mood {
		return // over already
	}
	name := npcName(id)
	emitEvent("mood_change", map[string]any{"mood": mood, "why": why}, id, id, EmitOpts{
		Text: name + " is suddenly " + mood + ": " + why, Importance: 3, TTL: 30 * time.Second, ShortLived: true})
}

// gameMoodOf: their in-game mood right now and why ("" when there's none).
func gameMoodOf(id string) (string, string) {
	gmoodMu.Lock()
	defer gmoodMu.Unlock()
	if st := gmoods[id]; st != nil {
		return st.mood, st.why
	}
	return "", ""
}

// gameMoodNote: for their prompt, while it lasts.
func gameMoodNote(id string) []string {
	m, why := gameMoodOf(id)
	if m == "" {
		return nil
	}
	return []string{fmt.Sprintf("RIGHT NOW you're %s: %s. It shows in everything you say and how you say it (your words, your breathing, your voice), the way a real person feeling that would sound. Don't act calm.", m, why)}
}

// gameMoodTone: the voice for a line said in that mood, when the line's own tone doesn't already carry
// something like it.
func gameMoodTone(id, tone string) string {
	m, _ := gameMoodOf(id)
	t, ok := gmoodTon[m]
	if !ok {
		return tone
	}
	switch strings.ToLower(tone) {
	case "", "neutral", "bored", "tired", "happy", "cheerful", "flirty", "amused", "confident", "flat", "sarcastic", "excited", "tipsy", "drunk":
		return t
	}
	return tone
}

// pedSpeakingNow: a line of theirs is playing.
func pedSpeakingNow(id string) bool {
	lineEndMu.Lock()
	defer lineEndMu.Unlock()
	return time.Now().Before(lineEnd[id])
}
