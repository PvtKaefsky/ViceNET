package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

// Fight Summaries (2.1.35; after Battle Summaries for SkyrimNet): a fight is followed as one battle, from the first
// blow or shot involving your side until nobody in it has fought for a few seconds. Knocked out counts as down
// (out of the fight), like dead. Then everyone in it gets one short, factual account from their own point of view
// (who was on which side, who got hurt and how badly, who was knocked out or killed and by whom, who ran), built
// from what the game reported: no AI call.
//
// That one account stands in for the pile of fight events: in their prompts (the shots, hits, "fight started",
// "knocked down" lines of that stretch are left out for them while the summary is there) and in memory (those
// events aren't observed one by one; the summary is one entry for each person in it, and a big fight is kept as
// a memory of its own). Fewer tokens, fewer memories, and nobody remembering it wrong.

type fsPart struct {
	ID, Name   string
	Side       string // "you" (your side), "them"
	HP0, HPMin int
	Hurt       int            // times their health dropped
	HurtBy     map[string]int // by whom (ids, "player")
	Dealt      map[string]int // whom they hurt
	Down       bool
	DownBy     string
	Dead       bool
	KilledBy   string
	NearDeath  bool
	Ran        bool
	Kills      []string
	LastHP     int
	Last       time.Time // last time they were fighting
	// (2.1.37) what the game showed of them during the fight
	Car                string // the vehicle they were in (last seen), "" on foot
	Driving            bool
	InYours            bool // riding in the player's vehicle
	OnFootToo          bool // also seen on foot during it
	Weapon             string
	Shot, Swung, Aimed bool
	DistStart, DistEnd float64 // from the player
	DirStart, DirEnd   string  // compass, from the player
}

type fsBattle struct {
	ID         int
	Start, End time.Time // End zero while it's on
	LastAct    time.Time
	Where      string
	X, Y, Z    float64
	Parts      map[string]*fsPart
	Final      bool // the merge gap passed: memories written
	Witness    map[string]bool
	Clock      string // game time when it started
	Indoors    bool
}

var (
	fsMu     sync.Mutex
	fsCur    *fsBattle
	fsDone   []*fsBattle // newest last, 12 kept
	fsSeq    int
	fsCombat = map[string]bool{"gunfire": true, "gunfire_silenced": true, "fight": true, "assault": true, "downed": true, "death": true, "hurt": true, "knockdown": true,
		"threat": true, "threat_response": true, "panic": true, "weapon_out": true, "weapon_away": true, "explosion": true}
)

func init() {
	registerPlugin(&Plugin{
		ID: "fightsum", Name: "Fight Summaries", Inspired: "Battle Summaries (SkyrimNet)",
		Description: "Follows each fight as one battle (knocked out counts as down) and, when it's over, gives everyone in it one short, factual account from their side: who fought whom, who got hurt and how badly, who was knocked out, killed or ran. It replaces the fight's many events in their prompts and memories: fewer tokens, one memory instead of a dozen, and no one remembering it wrong. No AI calls.",
		Settings: []PluginSetting{
			{Key: "grace_s", Label: "A fight is over after nobody fought for (seconds)", Help: "Knocked-out, dead and fled people don't count as fighting.", Type: "number", Default: 8.0, Min: 3, Max: 60, Step: 1},
			{Key: "merge_s", Label: "Fighting again within (seconds) is the same fight", Type: "number", Default: 20.0, Min: 0, Max: 120, Step: 5},
			{Key: "track_m", Label: "Follows fighters within (m) of you", Type: "number", Default: 80.0, Min: 20, Max: 250, Step: 10},
			{Key: "witness_m", Label: "Bystanders within (m) get a shorter account", Type: "number", Default: 35.0, Min: 0, Max: 150, Step: 5},
			{Key: "summary_min", Label: "The account stays in their prompt for (real minutes)", Type: "number", Default: 30.0, Min: 2, Max: 240, Step: 2},
			{Key: "near_death_pct", Label: "Nearly killed below (% health left)", Type: "number", Default: 15.0, Min: 5, Max: 50, Step: 5},
			{Key: "fold_events", Label: "Replace the fight's events with the account", Help: "In prompts and memories: the fight's shots, hits and \"fight started\" lines are left out for the people the account covers.", Type: "bool", Default: true},
			{Key: "remember", Label: "Keep big fights as a memory of their own", Help: "One memory for each person in it, when someone on your side went down or nearly died, there were enough enemies, or it lasted long enough. Smaller fights go into their memory along with whatever else happened.", Type: "bool", Default: true},
			{Key: "min_enemies", Label: "Big fight: at least this many on the other side", Type: "number", Default: 3.0, Min: 1, Max: 10, Step: 1},
			{Key: "min_seconds", Label: "Big fight: or lasted at least (seconds)", Type: "number", Default: 30.0, Min: 5, Max: 300, Step: 5},
		},
		Tick: fsTick, Context: fsContext, Status: fsStatus,
		Command: func(p *Plugin, cmd string, args map[string]string) (any, error) {
			if cmd == "clear" {
				fsMu.Lock()
				n := len(fsDone)
				fsDone, fsCur = nil, nil
				fsMu.Unlock()
				return fmt.Sprintf("forgot %d fight(s)", n), nil
			}
			return nil, fmt.Errorf("unknown command %q", cmd)
		},
	})
}

func fsPlugin() *Plugin { return pluginByID("fightsum") }

// fsYourSide: the player and their companions.
func fsYourSide(id string, s *Snapshot) bool {
	if id == "player" {
		return true
	}
	if p, ok := s.ped(id); ok && (p.Follower || p.Guard) {
		return true
	}
	return isCompanionNPC(npcSnapshot(id))
}

func fsTick(p *Plugin) {
	s := currentWorld()
	if s == nil {
		return
	}
	now := time.Now()
	track := p.num("track_m")
	fsMu.Lock()
	defer fsMu.Unlock()
	b := fsCur
	// who's fighting right now, around you
	fighting := map[string]bool{}
	if s.Player.Combat || s.Player.Shooting {
		fighting["player"] = true
	}
	for _, q := range s.Peds {
		if !q.Human || q.Dead || unconscious(q) || s.distToPlayer(q) > track {
			continue
		}
		if !(q.Combat || q.Shoot || q.Mel) {
			continue
		}
		// the game's combat flag alone, with nobody standing to fight, doesn't keep a fight going (it lingers on
		// over someone knocked out)
		if !q.Shoot && !q.Mel && !fsTargetUp(s, q.Tgt) {
			continue
		}
		// a fight that involves your side: they fight you or a companion, or they're your companion fighting,
		// or you hurt them
		if fsYourSide(q.ID, s) || q.Tgt == "player" || (q.Tgt != "" && fsYourSide(q.Tgt, s)) || q.Dmg ||
			(b != nil && (b.Parts[q.ID] != nil || (q.Tgt != "" && b.Parts[q.Tgt] != nil))) {
			fighting[q.ID] = true
		}
	}
	if len(fighting) == 1 && fighting["player"] && !s.Player.Shooting {
		delete(fighting, "player") // you alone "in combat" with nobody around fighting: nothing to follow
	}
	if b == nil && len(fighting) > 0 {
		// within the merge gap of the last one: the same fight
		if n := len(fsDone); n > 0 && !fsDone[n-1].Final && now.Sub(fsDone[n-1].End) < time.Duration(p.num("merge_s"))*time.Second {
			b = fsDone[n-1]
			fsDone = fsDone[:n-1]
			b.End = time.Time{}
		} else {
			fsSeq++
			b = &fsBattle{ID: fsSeq, Start: now, Parts: map[string]*fsPart{}, Witness: map[string]bool{},
				Where: describeLocation(s.Player.X, s.Player.Y, s.Player.Interior), X: s.Player.X, Y: s.Player.Y, Z: s.Player.Z,
				Clock: fmt.Sprintf("%02d:%02d", s.Clock.H, s.Clock.M), Indoors: s.Player.Interior != 0}
		}
		fsCur = b
	}
	if b == nil {
		fsFinalizeDue(p, now)
		return
	}
	join := func(id string) *fsPart {
		if pt := b.Parts[id]; pt != nil {
			return pt
		}
		pt := &fsPart{ID: id, HurtBy: map[string]int{}, Dealt: map[string]int{}}
		if id == "player" {
			pt.Name, pt.Side, pt.HP0, pt.LastHP, pt.HPMin = playerName(), "you", s.Player.HP, s.Player.HP, s.Player.HP
		} else if q, ok := s.ped(id); ok {
			pt.Name, pt.HP0, pt.LastHP, pt.HPMin = npcName(id), q.HP, q.HP, q.HP
			pt.Side = "them"
			if fsYourSide(id, s) {
				pt.Side = "you"
			}
		} else {
			return nil
		}
		b.Parts[id] = pt
		return pt
	}
	for id := range fighting {
		if pt := join(id); pt != nil {
			pt.Last = now
			b.LastAct = now
		}
	}
	// whoever a fighter goes for is in it too (the one being beaten up who doesn't fight back)
	for id := range fighting {
		if id == "player" {
			continue
		}
		if q, ok := s.ped(id); ok && q.Tgt != "" && q.Tgt != "car" {
			join(q.Tgt)
		}
	}
	// health, hurt by whom, down, dead, ran
	near := p.num("near_death_pct") / 100
	for id, pt := range b.Parts {
		hp, dead, down, gone := 0, false, false, false
		var q Ped
		if id == "player" {
			hp = s.Player.HP
		} else if x, ok := s.ped(id); ok {
			q = x
			hp, dead, down = x.HP, x.Dead, unconscious(x)
			if s.distToPlayer(x) > track+40 && !dead {
				gone = true
			}
		} else {
			gone = !pt.Dead && !pt.Down
		}
		fsObserve(s, id, q, pt)
		if hp > 0 && hp < pt.LastHP-1 {
			pt.Hurt++
			by := fsHurtBy(s, id, q, b)
			if by != "" {
				pt.HurtBy[by]++
				if a := b.Parts[by]; a != nil {
					a.Dealt[id]++
				}
			}
			b.LastAct = now
		}
		if hp > 0 && hp < pt.HPMin {
			pt.HPMin = hp
		}
		if hp > 0 {
			pt.LastHP = hp
		}
		if pt.HP0 > 0 && hp > 0 && float64(hp)/float64(pt.HP0) < near && !pt.NearDeath {
			pt.NearDeath = true
		}
		if dead && !pt.Dead {
			pt.Dead = true
			pt.KilledBy = fsHurtBy(s, id, q, b)
			if k := b.Parts[pt.KilledBy]; k != nil {
				k.Kills = append(k.Kills, pt.Name)
			}
			b.LastAct = now
		} else if down && !pt.Down && !pt.Dead {
			pt.Down = true
			pt.DownBy = fsHurtBy(s, id, q, b)
			b.LastAct = now
		}
		if pt.Side != "you" && fsYourSide(id, s) { // (2.1.37) a companion is always on your side
			pt.Side = "you"
		}
		if gone && !pt.Dead && !pt.Down && pt.Side == "them" {
			pt.Ran = true
		}
	}
	// witnesses: people near the fight who weren't in it
	if wr := p.num("witness_m"); wr > 0 {
		for _, q := range s.Peds {
			if q.Human && !q.Dead && b.Parts[q.ID] == nil && dist(q.X, q.Y, q.Z, b.X, b.Y, b.Z) <= wr {
				b.Witness[q.ID] = true
			}
		}
	}
	// over: nobody in it has fought for grace_s (down, dead and fled people don't count)
	if now.Sub(b.LastAct) > time.Duration(p.num("grace_s"))*time.Second {
		if len(b.Parts) >= 2 {
			b.End = b.LastAct
			fsDone = append(fsDone, b)
			if len(fsDone) > 12 {
				fsDone = fsDone[len(fsDone)-12:]
			}
			publish("gm", "Fight Summaries", fmt.Sprintf("Fight over (%s, %s): %s", fsDur(b.End.Sub(b.Start)), b.Where, fsOverview(b)), nil)
			docWrite("fight", fmt.Sprintf("fight #%d over: %s", b.ID, fsOverview(b)))
		}
		fsCur = nil
	}
	fsFinalizeDue(p, now)
}

// fsObserve (2.1.37): what the game shows of them this second: their car and seat, weapon, shooting or
// swinging, and where they are from the player.
func fsObserve(s *Snapshot, id string, q Ped, pt *fsPart) {
	if id == "player" {
		if s.Player.Veh {
			pt.Car, pt.Driving = vehicleName(s.Player.Vmk), s.Player.Drv
		} else if pt.Car != "" {
			pt.OnFootToo = true
		}
		if s.Player.Wpn != 0 {
			if w := weaponName(uint32(s.Player.Wpn)); w != "" {
				pt.Weapon = w
			}
		}
		if s.Player.Shooting {
			pt.Shot = true
		}
		return
	}
	if q.ID == "" {
		return
	}
	if q.Veh {
		switch {
		case q.Inpv:
			pt.InYours = true
			if s.Player.Veh {
				pt.Car = vehicleName(s.Player.Vmk)
			}
		case q.Vmk != "":
			pt.Car = vehicleName(q.Vmk)
		case pt.Car == "":
			pt.Car = "a vehicle"
		}
		pt.Driving = q.Drv
	} else if pt.Car != "" {
		pt.OnFootToo = true
	}
	if q.Wpn != 0 {
		if w := weaponName(uint32(q.Wpn)); w != "" {
			pt.Weapon = w
		}
	}
	pt.Shot = pt.Shot || q.Shoot
	pt.Swung = pt.Swung || q.Mel
	pt.Aimed = pt.Aimed || q.Aimg
	d := math.Hypot(q.X-s.Player.X, q.Y-s.Player.Y)
	dir := compassDir(s.Player.X, s.Player.Y, q.X, q.Y)
	if pt.DirStart == "" {
		pt.DistStart, pt.DirStart = d, dir
	}
	pt.DistEnd, pt.DirEnd = d, dir
}

// fsHow (2.1.37): how they took part, in a few words: car and seat, weapon, what they did, where they were.
func fsHow(pt *fsPart, pov string) string {
	var h []string
	if pt.Car != "" {
		seat := "riding in"
		if pt.Driving {
			seat = "driving"
		}
		car := pt.Car
		if pt.InYours && pt.ID != "player" {
			if pov == "player" {
				car = "your " + pt.Car
			} else {
				car = playerName() + "'s " + pt.Car
			}
		}
		w := seat + " " + car
		if pt.OnFootToo {
			w += ", then on foot"
		}
		h = append(h, w)
	} else {
		h = append(h, "on foot")
	}
	wl := strings.ToLower(pt.Weapon)
	switch {
	case pt.Shot && wl != "":
		h = append(h, "shooting a "+wl)
	case pt.Shot:
		h = append(h, "shooting")
	case pt.Swung:
		h = append(h, "fighting hand to hand")
	case wl != "" && pt.Aimed:
		h = append(h, "aiming a "+wl)
	case wl != "":
		h = append(h, "carrying a "+wl)
	}
	if pt.ID != "player" && pt.DirStart != "" {
		of := playerName()
		if pov == "player" {
			of = "you"
		}
		h = append(h, fmt.Sprintf("about %.0f m %s of %s when it started", pt.DistStart, pt.DirStart, of))
	}
	return strings.Join(h, ", ")
}

// fsTargetUp: the one they're going for is still standing (not down, dead or gone).
func fsTargetUp(s *Snapshot, tgt string) bool {
	if tgt == "" || tgt == "car" {
		return false
	}
	if tgt == "player" {
		return s.Player.HP > 0
	}
	t, ok := s.ped(tgt)
	return ok && !t.Dead && !unconscious(t)
}

// fsHurtBy: who most likely hurt id this second: someone in the fight going for them (shooting or swinging), else
// the player when the game says the player damaged them, else whoever they were fighting.
func fsHurtBy(s *Snapshot, id string, q Ped, b *fsBattle) string {
	best := ""
	bd := math.MaxFloat64
	var tx, ty, tz float64
	if id == "player" {
		tx, ty, tz = s.Player.X, s.Player.Y, s.Player.Z
	} else {
		tx, ty, tz = q.X, q.Y, q.Z
	}
	for pid := range b.Parts {
		if pid == id || pid == "player" {
			continue
		}
		a, ok := s.ped(pid)
		if !ok || a.Dead || a.Tgt != id || !(a.Shoot || a.Mel || a.Combat) {
			continue
		}
		if d := dist(a.X, a.Y, a.Z, tx, ty, tz); d < bd {
			best, bd = pid, d
		}
	}
	if best != "" {
		return best
	}
	if id != "player" && (q.Dmg || s.Player.Shooting) && b.Parts["player"] != nil {
		return "player"
	}
	if id != "player" && q.Tgt != "" && b.Parts[q.Tgt] != nil {
		return q.Tgt
	}
	return ""
}

func fsDur(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(d.Seconds()+0.5))
	}
	return fmt.Sprintf("%d min %d s", int(d.Minutes()), int(d.Seconds())%60)
}

// fsHurtWord: how badly, in words (numbers get repeated by the AI).
func fsHurtWord(pt *fsPart) string {
	switch {
	case pt.Dead:
		return "killed"
	case pt.Down:
		return "knocked out"
	case pt.NearDeath:
		return "nearly killed"
	}
	if pt.HP0 <= 0 || pt.Hurt == 0 {
		return "not hurt"
	}
	lost := 1 - float64(pt.HPMin)/float64(pt.HP0)
	switch {
	case lost > 0.5:
		return "badly hurt"
	case lost > 0.2:
		return "hurt"
	default:
		return "barely hurt"
	}
}

func fsName(b *fsBattle, id, pov string) string {
	if id == pov {
		return "you"
	}
	if id == "player" {
		return playerName()
	}
	if pt := b.Parts[id]; pt != nil && pt.Name != "" {
		return pt.Name
	}
	return npcName(id)
}

func fsOverview(b *fsBattle) string {
	var yours, theirs []string
	for _, pt := range fsSorted(b) {
		w := pt.Name + " (" + fsHurtWord(pt) + ")"
		if pt.Side == "you" {
			yours = append(yours, w)
		} else {
			theirs = append(theirs, w)
		}
	}
	return "your side: " + strings.Join(yours, ", ") + "; the other side: " + strings.Join(theirs, ", ")
}

func fsSorted(b *fsBattle) []*fsPart {
	var l []*fsPart
	for _, pt := range b.Parts {
		l = append(l, pt)
	}
	sort.Slice(l, func(i, j int) bool {
		if l[i].Side != l[j].Side {
			return l[i].Side == "you"
		}
		return l[i].Name < l[j].Name
	})
	return l
}

// fsAccount: the battle from pov's side (a fighter's full account; a witness gets the short one).
func fsAccount(b *fsBattle, pov string, witness bool) string {
	mask := func(t string) string { return t }
	if s := currentWorld(); s != nil {
		var ids []string
		for id := range b.Parts {
			ids = append(ids, id)
		}
		mask = npcNameMasker(s, pov, ids...)
	}
	when := "going on right now"
	if !b.End.IsZero() {
		ago := humanAgo(b.End)
		if !strings.Contains(ago, "just") && !strings.HasSuffix(ago, "ago") {
			ago += " ago"
		}
		when = "over, " + ago + ", after " + fsDur(b.End.Sub(b.Start))
	}
	var yours, theirs []string
	for _, pt := range fsSorted(b) {
		n := fsName(b, pt.ID, pov)
		if !witness {
			n += " (" + fsHow(pt, pov) + ")"
		} else if pt.Car != "" {
			n += " (in " + pt.Car + ")"
		}
		if pt.Side == "you" {
			yours = append(yours, n)
		} else {
			theirs = append(theirs, n)
		}
	}
	me := b.Parts[pov]
	var out []string
	if witness {
		out = append(out, fmt.Sprintf("You saw a fight near %s (%s): %s against %s.", b.Where, when, strings.Join(yours, "; "), strings.Join(theirs, "; ")))
	} else {
		mySide := "on " + playerName() + "'s side"
		if me != nil && me.Side == "them" {
			mySide = "against " + playerName() + "'s side"
		}
		pn := playerName()
		set := ""
		if b.Clock != "" {
			set = " at " + b.Clock
		}
		if b.Indoors {
			set += ", indoors"
		}
		out = append(out, fmt.Sprintf("The fight near %s%s (%s). You were in it, %s. %s's side: %s. The other side: %s.",
			b.Where, set, when, mySide, strings.ToUpper(pn[:1])+pn[1:], strings.Join(yours, "; "), strings.Join(theirs, "; ")))
	}
	for _, pt := range fsSorted(b) {
		n := fsName(b, pt.ID, pov)
		w := fsHurtWord(pt)
		line := ""
		switch {
		case pt.Dead:
			line = n + " " + map[bool]string{true: "were", false: "was"}[pt.ID == pov] + " killed"
			if pt.KilledBy != "" {
				line += " by " + fsName(b, pt.KilledBy, pov)
			}
		case pt.Down:
			line = n + " " + map[bool]string{true: "were", false: "was"}[pt.ID == pov] + " knocked out"
			if pt.DownBy != "" {
				line += " by " + fsName(b, pt.DownBy, pov)
			}
		case pt.Ran:
			line = n + " ran off"
		case w == "not hurt":
			if witness {
				continue
			}
			line = n + map[bool]string{true: " weren't", false: " wasn't"}[pt.ID == pov] + " hurt"
		default:
			line = n + " " + map[bool]string{true: "were", false: "was"}[pt.ID == pov] + " " + w
			if by := fsTop(pt.HurtBy); by != "" {
				line += " (by " + fsName(b, by, pov) + ")"
			}
		}
		if !witness && len(pt.Kills) > 0 && !(pt.Dead || pt.Down) {
			line += fmt.Sprintf("; %d down for good by %s hand", len(pt.Kills), map[bool]string{true: "your", false: "their"}[pt.ID == pov])
		}
		out = append(out, strings.ToUpper(line[:1])+line[1:]+".")
	}
	if !witness {
		out = append(out, "That's what happened: react to it in character as you feel, but don't deny or change it, and don't claim things you didn't do.")
	}
	return mask(strings.Join(out, " "))
}

func fsTop(m map[string]int) string {
	best, n := "", 0
	for k, v := range m {
		if v > n || (v == n && k < best) {
			best, n = k, v
		}
	}
	return best
}

// fsBig: worth a memory of its own.
func fsBig(p *Plugin, b *fsBattle) bool {
	them := 0
	for _, pt := range b.Parts {
		if pt.Side == "them" {
			them++
		} else if pt.Down || pt.Dead || pt.NearDeath {
			return true
		}
	}
	return them >= int(p.num("min_enemies")) || b.End.Sub(b.Start) >= time.Duration(p.num("min_seconds"))*time.Second
}

// fsFinalizeDue: battles past their merge gap get written down: one entry per person in it (caller holds fsMu).
func fsFinalizeDue(p *Plugin, now time.Time) {
	for _, b := range fsDone {
		if b.Final || now.Sub(b.End) < time.Duration(p.num("merge_s"))*time.Second {
			continue
		}
		b.Final = true
		big := p.on("remember") && fsBig(p, b)
		where := b.Where
		for id, pt := range b.Parts {
			if id == "player" {
				continue
			}
			acc := fsAccount(b, id, false)
			go fsRemember(id, pt.Name, acc, big, where)
		}
		for id := range b.Witness {
			acc := fsAccount(b, id, true)
			go fsRemember(id, npcName(id), acc, false, where)
		}
	}
}

// fsRemember: the account is one entry in their memory: a memory of its own for a big fight, else it joins their
// open stretch of observations (the next memory written for them includes it).
func fsRemember(id, name, acc string, big bool, where string) {
	n := npcSnapshot(id)
	if n.Key == "" || (len(n.History) == 0 && !n.Following && !n.Persistent && !big) {
		return // like other memories: only people you've dealt with (or anyone in a big fight)
	}
	if big || !C().MemorySummaries || !roleUsable("memory") {
		storeMemory(id, acc, MemoryOpts{Importance: map[bool]float64{true: 0.75, false: 0.45}[big], Tags: []string{"fight"}, Source: "Fight Summaries"})
		return
	}
	key := memKey(id)
	if key == "" {
		return
	}
	memMu.Lock()
	pending[key] = append(pending[key], Observation{Time: time.Now(), Text: acc, Type: "fight_summary", Where: where})
	memMu.Unlock()
}

// fsCovers (memoryObserve, prompts): this fight event is in a battle that id has an account of, so it's left out.
func fsCovers(e Event, id string) bool {
	if !fsCombat[e.Type] || !pluginEnabled("fightsum") {
		return false
	}
	p := fsPlugin()
	if p == nil || !p.on("fold_events") {
		return false
	}
	fsMu.Lock()
	defer fsMu.Unlock()
	check := func(b *fsBattle) bool {
		if b == nil {
			return false
		}
		end := b.End
		if end.IsZero() {
			end = time.Now()
		}
		if e.Time.Before(b.Start.Add(-5*time.Second)) || e.Time.After(end.Add(10*time.Second)) {
			return false
		}
		return b.Parts[id] != nil || b.Witness[id]
	}
	if check(fsCur) {
		return true
	}
	for _, b := range fsDone {
		if check(b) {
			return true
		}
	}
	return false
}

// fsFoldEvents: the events for id's prompt, without the fight events their account covers.
func fsFoldEvents(id string, evs []Event) []Event {
	out := evs[:0:0]
	for _, e := range evs {
		if !fsCovers(e, id) {
			out = append(out, e)
		}
	}
	return out
}

func fsContext(p *Plugin, id string) []string {
	fsMu.Lock()
	defer fsMu.Unlock()
	keep := time.Duration(p.num("summary_min") * float64(time.Minute))
	var out []string
	if b := fsCur; b != nil && b.Parts[id] != nil && len(b.Parts) >= 2 {
		out = append(out, "The fight so far (facts): "+fsAccount(b, id, false))
	}
	for i := len(fsDone) - 1; i >= 0 && len(out) < 2; i-- {
		b := fsDone[i]
		if time.Since(b.End) > keep {
			break
		}
		if b.Parts[id] != nil {
			out = append(out, "Fight summary (what really happened): "+fsAccount(b, id, false))
		} else if b.Witness[id] {
			out = append(out, fsAccount(b, id, true))
		}
	}
	return out
}

func fsStatus(p *Plugin) map[string]any {
	fsMu.Lock()
	defer fsMu.Unlock()
	view := func(b *fsBattle) map[string]any {
		var parts []map[string]any
		for _, pt := range fsSorted(b) {
			parts = append(parts, map[string]any{"name": pt.Name, "side": map[string]string{"you": "your side", "them": "other side"}[pt.Side],
				"state": fsHurtWord(pt), "hurt_times": pt.Hurt, "kills": len(pt.Kills), "ran": pt.Ran, "how": fsHow(pt, "player")})
		}
		m := map[string]any{"fight": b.ID, "where": b.Where, "started": humanAgo(b.Start) + " ago", "people": parts, "witnesses": len(b.Witness)}
		if b.End.IsZero() {
			m["state"] = "going on"
		} else {
			m["state"] = "over (" + fsDur(b.End.Sub(b.Start)) + ")"
			m["written_down"] = b.Final
			m["big"] = fsBig(p, b)
			m["your_account"] = fsAccount(b, "player", false)
		}
		return m
	}
	var recent []map[string]any
	for i := len(fsDone) - 1; i >= 0; i-- {
		recent = append(recent, view(fsDone[i]))
	}
	st := map[string]any{"recent_fights": recent}
	if fsCur != nil {
		st["fight_now"] = view(fsCur)
	}
	return st
}
