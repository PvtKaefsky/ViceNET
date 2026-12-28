package main

// Zombix and Adrenaline from the game's own menu (plugin/src/aidmenu.h does the work in the game).
//   Zombix: on the "Give..." page of a companion who is with you, when you have one: they are back to full health.
//   Adrenaline: anybody down or dead (a companion, or anyone else, as with the Interact menu) gets the option "Revive": they
//   get up again; a companion follows you as before. Without a time limit; the setting aid_revive_limit_s (dashboard, The
//   game's own UI) sets one. Zombix also on the Interact page of anybody else.
// One of yours is used up each time, only after it worked.

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	aidZombix     = "Zombix"
	aidAdrenaline = "Adrenaline"
	aidPage       = "Revive"
	aidForget     = 5 * time.Minute // a body not seen this long is out of reach anyway
)

// aidSeen: somebody who was with the player, or anybody since they went down, as long as they (or their body) are about.
type aidSeen struct {
	seen, downAt time.Time
	with, guard  bool // with: a companion of his (they follow him again once up)
	name         string
}

var (
	aidMu   sync.Mutex
	aidWith = map[string]*aidSeen{}
)

// aidTrack: with every snapshot (syncCompanionMenu): who is with the player now, and since when one of them is down.
func aidTrack(s *Snapshot) {
	if s == nil {
		return
	}
	aidSayCarried(s)
	now := time.Now()
	type one struct {
		id                string
		with, down, guard bool
		name              string
	}
	var l []one
	for _, p := range s.Peds {
		o := one{id: p.ID, down: aidOut(p)}
		if !o.down && isCompanionNow(s, p.ID) {
			n := npcSnapshot(p.ID)
			o.with, o.guard, o.name = true, n.Guard || p.Guard, n.Name
		}
		l = append(l, o)
	}
	aidMu.Lock()
	defer aidMu.Unlock()
	for _, o := range l {
		w := aidWith[o.id]
		switch {
		case o.with:
			if w == nil {
				w = &aidSeen{}
				aidWith[o.id] = w
			}
			w.with, w.guard, w.name, w.downAt = true, o.guard, o.name, time.Time{}
		case w == nil && !o.down:
			continue
		case w == nil: // anybody else, from when they are first seen down
			aidWith[o.id] = &aidSeen{downAt: now, seen: now}
			continue
		case !o.down: // up, and not with him any more: let go of
			delete(aidWith, o.id)
			continue
		case w.downAt.IsZero():
			w.downAt = now
		}
		w.seen = now
	}
	for id, w := range aidWith {
		if now.Sub(w.seen) > aidForget {
			delete(aidWith, id)
		}
	}
}

// aidOut: down by the game's own state, or knocked out cold (lying limp with health left: after a gunshot, death state 0
// and 10 of 150 health, which the game never marks as downed)
func aidOut(p Ped) bool { return p.Dead || p.Down || unconscious(p) }

// aidDownFor: how long they are down already; ok: they are down now (seen so).
func aidDownFor(id string) (time.Duration, bool) {
	aidMu.Lock()
	defer aidMu.Unlock()
	w := aidWith[id]
	if w == nil || w.downAt.IsZero() {
		return 0, false
	}
	return time.Since(w.downAt), true
}

func aidTooLate(id string) bool {
	d, ok := aidDownFor(id)
	lim := C().AidReviveLimitS
	return ok && lim > 0 && d > time.Duration(lim)*time.Second
}

func aidHas(s *Snapshot, what string) bool {
	if s == nil {
		return false
	}
	c := s.Player.Zbx
	if what == aidAdrenaline {
		c = s.Player.Adr
	}
	return c != nil && *c > 0
}

// aidDownHere: anybody down or dead within reach (not a protected character), who can still be got up, while he has Adrenaline.
func aidDownHere(s *Snapshot, p Ped) bool {
	if !aidOut(p) || p.Veh || p.Prot || !p.Human || p.PC != 0 || s.distToPlayer(p) > companionMenuRange || !aidHas(s, aidAdrenaline) {
		return false
	}
	_, ok := aidDownFor(p.ID)
	return ok && !aidTooLate(p.ID)
}

// aidDownPeople: "!" before the id: the option is "Revive" on them.
func aidDownPeople(s *Snapshot, max int) []string {
	var l []string
	if s == nil || s.Player.Veh {
		return nil
	}
	for _, p := range s.Peds {
		if len(l) >= max {
			break
		}
		if aidDownHere(s, p) && aidMenuOn(p.ID) {
			l = append(l, "!"+p.ID)
		}
	}
	return l
}

// aidMenuOn: a companion of his with the setting companion_menu, anybody else with interact_menu.
func aidMenuOn(id string) bool {
	aidMu.Lock()
	w := aidWith[id]
	with := w != nil && w.with
	aidMu.Unlock()
	if with {
		return C().CompanionMenu
	}
	return C().InteractMenu
}

func aidIsDown(s *Snapshot, id string) bool {
	if s == nil {
		return false
	}
	p, ok := s.ped(id)
	return ok && aidDownHere(s, p)
}

// aidPageFor: the page as he sees it: Zombix in the first empty place of "Give..." (a companion) or of "Interact" (anybody
// else) while he has one.
func aidPageFor(s *Snapshot, page string, l []string) []string {
	if (page != "Give..." && page != menuOthers) || !aidHas(s, aidZombix) {
		return l
	}
	for i, x := range l {
		if x == "" && i > 0 {
			l = append([]string(nil), l...)
			l[i] = aidZombix
			return l
		}
	}
	if page == menuOthers && len(l) < 5 {
		return append(append([]string(nil), l...), aidZombix)
	}
	return l
}

// aidUse: the choice, done by the plugin; what it says becomes a notice, and success a memory.
func aidUse(id, pick string) {
	n := npcSnapshot(id)
	name := firstNonEmpty(n.Name, shortName(id))
	kind := "zombix"
	if pick == aidAdrenaline {
		kind = "adrenaline"
		if aidTooLate(id) {
			uiToast("Too late for the Adrenaline: " + name + " has been down too long")
			return
		}
	}
	req, ch := newReq()
	sendCmd("AID", req, id, kind)
	b, err := awaitReply(req, ch, 30*time.Second) // the kneel 4 s, three tries to get them up, three to take one out (the plugin gives up at 25 s)
	var r struct {
		OK    bool   `json:"ok"`
		Why   string `json:"why"`
		Dead  bool   `json:"dead"`
		Taken bool   `json:"taken"`
	}
	if err == nil && json.Unmarshal(b, &r) != nil {
		err = fmt.Errorf("bad answer from the game")
	}
	if err != nil {
		r.Why = err.Error()
	}
	if !r.OK {
		docWrite("ui", "Focus menu on "+name+": "+pick+" not done: "+r.Why)
		uiToast(aidWhy(name, pick, r.Why))
		return
	}
	if !r.Taken {
		docWrite("aid", pick+" on "+name+" worked, but the game didn't take one from the player")
	}
	if pick == aidZombix {
		if n.Key != "" {
			addMemory(n.Key, "You were hurt, and "+playerName()+" gave you a Zombix. You feel much better now.")
		}
		uiToast(name + " took the Zombix")
		emitEvent("aid_used", map[string]any{"item": "zombix", "name": name}, "player", id, EmitOpts{Text: playerName() + " gave " + name + " a Zombix", Importance: 3, ShortLived: true})
		docWrite("aid", name+" took a Zombix: full health")
		return
	}
	aidBack(id, n, name, r.Dead)
}

// aidBack: up again: no longer dead in the records, and with him as before.
func aidBack(id string, n NPC, name string, wasDead bool) {
	aidMu.Lock()
	guard, with := false, false
	if w := aidWith[id]; w != nil {
		guard, with, w.downAt = w.guard, w.with, time.Time{}
	}
	aidMu.Unlock()
	how := "were down"
	if wasDead {
		how = "were dying"
	}
	if n.Key != "" {
		if n.Deceased {
			aidNotDead(n.Key, n.Name)
		}
		addMemory(n.Key, "You "+how+", and "+playerName()+" brought you back with a shot of Adrenaline. You're on your feet again, shaky and sore.")
	}
	if n.Key != "" && with { // somebody else gets up and goes their own way
		time.Sleep(time.Second)
		setFollowing(id, true, guard)
	}
	uiToast(name + " is back on their feet")
	// recent context for whoever saw or heard it (senses build: only them), and a memory for those who were with him
	e := emitEvent("aid_used", map[string]any{"item": "adrenaline", "name": name, "was_dead": wasDead}, "player", id,
		EmitOpts{Text: playerName() + " brought " + name + " back with a shot of Adrenaline after " + name + " went down", Importance: 4, ShortLived: true})
	for _, w := range aidSawIt(e.Witnesses, id, n.Key) {
		addMemory(w, name+" went down, and "+playerName()+" brought them back with a shot of Adrenaline.")
	}
	docWrite("aid", name+" got up again with Adrenaline")
	go aidReact(id, how)
}

// aidSawIt: the witnesses who are with him (or were, a moment ago): they remember it. Not the one it happened to.
func aidSawIt(witnesses []string, id, key string) []string {
	s := currentWorld()
	var l []string
	for _, w := range witnesses {
		if w == "" || w == "player" || strings.EqualFold(w, id) || strings.EqualFold(w, key) {
			continue
		}
		if s != nil && isCompanionNow(s, w) {
			l = append(l, w)
		}
	}
	return l
}

// aidReact: once they stand again, a line of their own about it.
func aidReact(id, how string) {
	time.Sleep(2 * time.Second) // on their feet first
	s := currentWorld()
	if s == nil {
		return
	}
	p, ok := s.ped(id)
	if !ok || p.Dead || p.Down || !claim(id) {
		return
	}
	defer release(id)
	reactAs(s, p, "You just came to. You "+how+", and "+playerName()+" got you back on your feet with a shot of Adrenaline. "+
		"React to it right now, the way you would, in one short line: what you feel, what you remember of going down.", false)
}

// aidNotDead: their death leaves their record and the records of those who knew of it.
func aidNotDead(key, name string) {
	withNPC(key, func(m *NPC) { m.Deceased, m.DiedAt, m.DiedHow, m.Despawned = false, time.Time{}, "", false })
	romRevived(key) // (2.2.66)
	if name == "" {
		saveNPCStore()
		return
	}
	for _, o := range allNPCs() {
		had := false
		for _, e := range o.KnownDeaths {
			had = had || strings.HasPrefix(e, name+":")
		}
		if !had {
			continue
		}
		withNPC(o.Key, func(m *NPC) {
			var keep []string
			for _, e := range m.KnownDeaths {
				if !strings.HasPrefix(e, name+":") {
					keep = append(keep, e)
				}
			}
			m.KnownDeaths = keep
		})
	}
	saveNPCStore()
}

func aidWhy(name, pick, why string) string {
	switch {
	case strings.Contains(why, "has no Zombix"):
		return "You have no Zombix"
	case strings.Contains(why, "has no Adrenaline"):
		return "You have no Adrenaline"
	case why == "they aren't hurt":
		return name + " isn't hurt"
	case strings.Contains(why, "it takes Adrenaline"):
		return name + " is down: it takes Adrenaline"
	case why == "they aren't down":
		return name + " isn't down"
	case strings.Contains(why, "doesn't get them up"):
		return "The Adrenaline didn't get " + name + " up; you still have it"
	case strings.Contains(why, "build is not known"):
		return "Zombix and Adrenaline work only on game build 1.0.2.1"
	case strings.Contains(why, "moved away"):
		return "You moved away from " + name
	}
	return menuWhy(name, why)
}

var aidSaid string

// aidSayCarried (2.3.2): what the menu goes by, in the session log whenever it changes (Zombix and Revive only show
// with one carried, and nothing said why when they didn't).
func aidSayCarried(s *Snapshot) {
	t := "the game doesn't report the carried count (old ViceNet.asi, or the count isn't available): Zombix and Revive aren't offered"
	if s.Player.Zbx != nil && s.Player.Adr != nil {
		t = fmt.Sprintf("you carry %d Zombix and %d Adrenaline (Zombix shows on Give... / Interact with one or more; Revive on somebody down with an Adrenaline)", *s.Player.Zbx, *s.Player.Adr)
	}
	if t != aidSaid {
		aidSaid = t
		docWrite("aid", t)
	}
}
