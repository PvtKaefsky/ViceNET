package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Packages (SkyrimNet's package system): short-term behaviours an actor has for a while. ViceNet keeps the
// list, the priorities and the removal timers; ViceNet.asi carries out what a package means in the game.
//
// ViceNet_TalkPackage is SkyrimNet's conversation package ([ENGAGED]): when an NPC talks to someone outside
// combat, it stops walking or running, faces its partner and briefly follows them while the conversation
// lasts. Every line refreshes it; after TalkPackageIdleS seconds without a line it is removed.

const TalkPackage = "ViceNet_TalkPackage"

// TalkToPlayerPackage (2.2.4): the same stop-face-and-follow, when it's the player they talk with. Kept on for 30
// s after they stop speaking (never fewer), so the player has time to answer; ViceNet_TalkPackage is for people
// talking with each other and keeps its own setting.
const TalkToPlayerPackage = "ViceNet_TalkToPlayerPackage"

const talkToPlayerHold = 30 * time.Second

// inTalk: in a conversation (either package).
func inTalk(actor string) bool {
	return hasPackage(actor, TalkPackage) || hasPackage(actor, TalkToPlayerPackage)
}

// dropTalk: out of a conversation (either package).
func dropTalk(actor string) {
	unregisterPackage(actor, TalkPackage)
	unregisterPackage(actor, TalkToPlayerPackage)
}

func isTalkPkg(name string) bool { return name == TalkPackage || name == TalkToPlayerPackage }

type Package struct {
	Actor      string    `json:"actor"` // entity reference
	ActorName  string    `json:"actor_name"`
	Name       string    `json:"name"`
	Priority   int       `json:"priority"`
	Flags      int       `json:"flags"`
	Persistent bool      `json:"persistent"`
	Behaviour  string    `json:"behaviour"` // talk | hold | follow | none
	Target     string    `json:"target,omitempty"`
	TargetName string    `json:"target_name,omitempty"`
	Added      time.Time `json:"added"`
	RemoveAt   time.Time `json:"remove_at,omitempty"` // zero = until removed
	Source     string    `json:"source"`
}

var (
	pkgMu    sync.Mutex
	pkgs     = map[string][]*Package{} // actor entity -> packages, highest priority first
	pkgDescs = map[string]string{
		TalkPackage:         "[ENGAGED] in a conversation: you stopped what you were doing to talk",
		TalkToPlayerPackage: "[ENGAGED] in a conversation with the player: you stopped what you were doing to talk to them",
	}
)

func pkgActor(id string) string {
	if _, n, ok := resolveActor(id); ok && n != nil {
		return n.ID
	}
	return id
}

// registerPackage adds or refreshes a package (SkyrimNet RegisterPackage).
func registerPackage(actor, name string, priority, flags int, persistent bool, behaviour, target, source string) *Package {
	actor = pkgActor(actor)
	if actor == "" || actor == "player" {
		return nil
	}
	pkgMu.Lock()
	var p *Package
	for _, x := range pkgs[actor] {
		if x.Name == name {
			p = x
		}
	}
	fresh := p == nil
	if fresh {
		p = &Package{Actor: actor, Name: name, Added: time.Now()}
		pkgs[actor] = append(pkgs[actor], p)
	}
	p.Priority, p.Flags, p.Persistent, p.Behaviour, p.Target, p.Source = priority, flags, persistent, behaviour, target, source
	sort.SliceStable(pkgs[actor], func(i, j int) bool { return pkgs[actor][i].Priority > pkgs[actor][j].Priority })
	top := pkgs[actor][0]
	pkgMu.Unlock()
	p.ActorName = npcName(actor)
	if target != "" {
		p.TargetName = npcName(target)
	}
	if top == p {
		applyBehaviour(p)
	}
	if fresh {
		emitEvent("package_apply", map[string]any{"actor": p.ActorName, "package_type": name, "package": name}, actor, target, EmitOpts{})
		publish("package", p.ActorName, p.ActorName+" + "+name, nil)
	}
	return p
}

func applyBehaviour(p *Package) {
	tgt := p.Target
	if tgt == "" || tgt == "player" {
		tgt = noID
	}
	switch p.Behaviour {
	case "talk", "hold", "follow":
		pace := "walk"
		if p.Behaviour != "hold" && talkUrgent(p.Actor) {
			pace = "run" // (1.16.2) people walk over to who they talk to; they run only when it's urgent
		}
		sendCmd("PKG", p.Actor, p.Behaviour, tgt, pace)
	}
}

// unregisterPackage removes one package now (SkyrimNet UnregisterPackage).
// unregisterPackageOwned (2.5.8): the package only if it is still the one source put on (an older order's end
// never takes a newer order's package away).
func unregisterPackageOwned(actor, name, source string) bool {
	a := pkgActor(actor)
	pkgMu.Lock()
	mine := false
	for _, x := range pkgs[a] {
		if x.Name == name {
			mine = x.Source == source
		}
	}
	pkgMu.Unlock()
	if !mine {
		return false
	}
	return unregisterPackage(actor, name)
}

func unregisterPackage(actor, name string) bool {
	actor = pkgActor(actor)
	pkgMu.Lock()
	list := pkgs[actor]
	var removed *Package
	wasTop := false
	for i, x := range list {
		if x.Name == name {
			removed = x
			wasTop = i == 0
			list = append(list[:i], list[i+1:]...)
			break
		}
	}
	if len(list) == 0 {
		delete(pkgs, actor)
	} else {
		pkgs[actor] = list
	}
	var next *Package
	if len(list) > 0 {
		next = list[0]
	}
	pkgMu.Unlock()
	if removed == nil {
		return false
	}
	if wasTop {
		if next != nil && next.Behaviour != "" && next.Behaviour != "none" {
			applyBehaviour(next)
		} else if next == nil || removed.Behaviour != "" && removed.Behaviour != "none" {
			// Also reconcile the final bookkeeping-only package. Native pkgClear
			// is a no-op when it owns no task.
			sendCmd("PKG", actor, "clear", noID)
		}
	}
	onPackageRemoved(actor, name)
	emitEvent("package_remove", map[string]any{"actor": removed.ActorName, "package_type": name, "package": name}, actor, removed.Target, EmitOpts{})
	publish("package", removed.ActorName, removed.ActorName+" − "+name, nil)
	return true
}

// scheduleRemoval (SkyrimNet ScheduleDelayedPackageRemoval): remove after delay (re-scheduling replaces it).
func scheduleRemoval(actor, name string, delay time.Duration) bool {
	actor = pkgActor(actor)
	pkgMu.Lock()
	defer pkgMu.Unlock()
	for _, x := range pkgs[actor] {
		if x.Name == name {
			x.RemoveAt = time.Now().Add(delay)
			return true
		}
	}
	return false
}

// cancelPendingTasks (SkyrimNet CancelPendingPackageTasks): keep the actor's packages, drop their timers.
func cancelPendingTasks(actor string) int {
	actor = pkgActor(actor)
	pkgMu.Lock()
	defer pkgMu.Unlock()
	n := 0
	for _, x := range pkgs[actor] {
		if !x.RemoveAt.IsZero() {
			x.RemoveAt = time.Time{}
			n++
		}
	}
	return n
}

func clearAllPackages(actor string) int {
	actor = pkgActor(actor)
	n := 0
	for _, name := range packageNames(actor) {
		if unregisterPackage(actor, name) {
			n++
		}
	}
	return n
}

func clearAllPackagesGlobally(includePersistent bool) int {
	pkgMu.Lock()
	type an struct{ a, n string }
	var all []an
	for a, l := range pkgs {
		for _, p := range l {
			if includePersistent || !p.Persistent {
				all = append(all, an{a, p.Name})
			}
		}
	}
	pkgMu.Unlock()
	for _, x := range all {
		unregisterPackage(x.a, x.n)
	}
	return len(all)
}

// packageOf (2.5.9): a copy of the actor's package of that name (nil: none).
func packageOf(actor, name string) *Package {
	actor = pkgActor(actor)
	pkgMu.Lock()
	defer pkgMu.Unlock()
	for _, x := range pkgs[actor] {
		if strings.EqualFold(x.Name, name) {
			c := *x
			return &c
		}
	}
	return nil
}

func hasPackage(actor, name string) bool {
	actor = pkgActor(actor)
	pkgMu.Lock()
	defer pkgMu.Unlock()
	for _, x := range pkgs[actor] {
		if strings.EqualFold(x.Name, name) {
			return true
		}
	}
	return false
}

func packageNames(actor string) []string {
	actor = pkgActor(actor)
	pkgMu.Lock()
	defer pkgMu.Unlock()
	var out []string
	for _, x := range pkgs[actor] {
		out = append(out, x.Name)
	}
	return out
}

func packageList(actor string) []Package {
	pkgMu.Lock()
	defer pkgMu.Unlock()
	var out []Package
	for a, l := range pkgs {
		if actor != "" && a != pkgActor(actor) {
			continue
		}
		for _, x := range l {
			out = append(out, *x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Added.After(out[j].Added) })
	return out
}

// packageText: the actor's packages for its prompt.
func packageText(actor string) string {
	var parts []string
	for _, p := range packageList(actor) {
		d := pkgDescs[p.Name]
		if d == "" {
			d = p.Name
		}
		if p.Name == TalkPackage && p.TargetName != "" {
			d += " with " + p.TargetName
		}
		parts = append(parts, d)
	}
	return strings.Join(parts, "; ")
}

// applyTalkPackage: the conversation package for one line of dialogue.
func applyTalkPackage(actor, partner string) {
	if hasPackage(actor, InteractionPackage) { return }
	if !C().TalkPackage {
		sendCmd("ACT", "headlook", actor, map[bool]string{true: noID, false: partner}[partner == "player"], "")
		return
	}
	idle := time.Duration(C().TalkPackageIdleS) * time.Second
	if idle <= 0 {
		idle = 20 * time.Second
	}
	if hasPackage(actor, InteractionPackage) {
		return // (1.27) off doing something: they talk on the way, they don't stop for it
	}
	if n := npcSnapshot(actor); n.Following || n.Guard || hasPackage(actor, BodyguardPackage) || hasPackage(actor, FollowPackage) {
		// (2.0.31) a companion talks while they follow: the talk package took the game's follow task away, and
		// when it ended they had stopped following (and lost their map icon). No facing task either.
		return
	}
	if partner == "player" || partner == noID || partner == "" {
		// (2.2.4) with the player: its own package, kept 30 s past their last word (runPackages pushes the timer
		// on while they're still speaking)
		if hasPackage(actor, TalkPackage) {
			unregisterPackage(actor, TalkPackage)
		}
		if idle < talkToPlayerHold {
			idle = talkToPlayerHold
		}
		registerPackage(actor, TalkToPlayerPackage, 50, 0, false, "talk", "player", "builtin")
		scheduleRemoval(actor, TalkToPlayerPackage, idle)
		return
	}
	if walksWith(actor, partner) {
		return // (2.2.4) out together (the same group, walking together): they talk and keep going
	}
	if hasPackage(actor, TalkToPlayerPackage) {
		unregisterPackage(actor, TalkToPlayerPackage)
	}
	registerPackage(actor, TalkPackage, 50, 0, false, "talk", partner, "builtin")
	scheduleRemoval(actor, TalkPackage, idle)
}

// runPackages removes expired packages, and conversation packages from actors who are fighting or gone.
func runPackages() {
	t := time.NewTicker(time.Second)
	for range t.C {
		s := currentWorld()
		syncCompanionPackages(s)
		dropHostileCompanions(s) // (2.1.74)
		noteCarMates(s)
		type an struct{ a, n string }
		var drop []an
		pkgMu.Lock()
		for a, l := range pkgs {
			for _, p := range l {
				if p.Name == TalkToPlayerPackage && (pedSpeakingNow(a) || respPending(a)) {
					p.RemoveAt = time.Now().Add(talkToPlayerHold) // (2.2.4) 30 s from their last word
					// (2.2.62) and while their line is still being written: the countdown starts once it's out
				} else if p.Name == TalkPackage && !p.RemoveAt.IsZero() && (pedSpeakingNow(a) || respPending(a)) {
					idle := time.Duration(C().TalkPackageIdleS) * time.Second
					if idle <= 0 {
						idle = 20 * time.Second
					}
					if r := time.Now().Add(idle); r.After(p.RemoveAt) {
						p.RemoveAt = r
					}
				}
				if !p.RemoveAt.IsZero() && time.Now().After(p.RemoveAt) {
					drop = append(drop, an{a, p.Name})
					continue
				}
				if s != nil && isTalkPkg(p.Name) {
					ped, ok := s.ped(a)
					if !ok || ped.Dead || ped.Combat || ped.Flee || (shotsNear(s) && !ped.Follower && !ped.Guard) { // (2.1.74) gunfire: let go
						drop = append(drop, an{a, p.Name})
					}
				}
			}
		}
		pkgMu.Unlock()
		for _, x := range drop {
			unregisterPackage(x.a, x.n)
		}
	}
}

func describePackageAge(p Package) string {
	if p.RemoveAt.IsZero() {
		return "until removed"
	}
	return fmt.Sprintf("%.0fs left", time.Until(p.RemoveAt).Seconds())
}

// talkUrgent: a fight, a gun out, a hostile mood, fleeing: worth running for.
func talkUrgent(actor string) bool {
	s := currentWorld()
	if s == nil {
		return false
	}
	if s.Player.Shooting || s.Player.Combat {
		return true
	}
	p, ok := s.ped(actor)
	return ok && (inRealFight(s, p) || p.Rel >= 4) // (2.2.6) leftover combat flags don't count
}

// InteractionPackage (1.27): someone off doing something on their own (a LocalInteraction): above the
// conversation package, so a line said to them doesn't pull them back to stand and look at the speaker.
const InteractionPackage = "ViceNet_InteractionPackage"

func init() {
	pkgDescs[InteractionPackage] = "[BUSY] off doing something: you talk while you go, but you don't stop for it"
}

// releaseForAction drops the conversation hold so an action can move them, for d.
func releaseForAction(actor string, d time.Duration) {
	if inTalk(actor) {
		pkgMu.Lock()
		a := pkgActor(actor)
		list := pkgs[a]
		keep := list[:0]
		for _, x := range list {
			if !isTalkPkg(x.Name) { keep = append(keep, x) }
		}
		pkgs[a] = keep
		if len(pkgs[a]) == 0 {
			delete(pkgs, a)
		}
		pkgMu.Unlock()
		sendCmd("PKG", pkgActor(actor), "clear", noID) // before the action's task, which comes right after
	}
	registerPackage(actor, InteractionPackage, 60, 0, false, "none", "", "action")
	scheduleRemoval(actor, InteractionPackage, d)
}

// shotsNear (2.1.74): someone (the player included) is shooting within 90 m of the player right now.
func shotsNear(s *Snapshot) bool {
	if s == nil {
		return false
	}
	if s.Player.Shooting {
		return true
	}
	for _, p := range s.Peds {
		if p.Shoot && !p.Dead && s.distToPlayer(p) < 90 {
			return true
		}
	}
	return false
}

var hostileDropped = map[string]bool{}

// dropHostileCompanions (2.1.74): someone who came to hurt the player and became their companion anyway (before
// 2.1.74, through FollowPlayer) is let go: they stop following and go back to being who they were.
func dropHostileCompanions(s *Snapshot) {
	if s == nil {
		return
	}
	for _, p := range s.Peds {
		if !(p.Follower || p.Guard) || p.Dead || hostileDropped[p.ID] {
			continue
		}
		if _, isAg := aggressorOf(p.ID); !isAg && !hostileVisitor(p.ID) {
			continue
		}
		hostileDropped[p.ID] = true
		n := npcSnapshot(p.ID)
		docWrite("companion", n.Name+" came to hurt "+playerName()+": not their companion, let go")
		go runAction(s, n, "StopFollowing", map[string]string{"_forced": "1"})
	}
}

// walksWith (2.2.4): a and b are out together: the game's own ped group (the same group handle), the people
// they're with, or two of the player's companions. People in the same group who talk keep doing what they were
// doing (walking on together); they don't stop and turn to face each other.
func walksWith(a, b string) bool {
	if a == "" || b == "" || b == "player" || b == noID || a == b {
		return false
	}
	if isTogether(a, b) {
		return true
	}
	pa, ok1 := currentWorldPed(a)
	pb, ok2 := currentWorldPed(b)
	if !ok1 || !ok2 {
		return false
	}
	if crewPair(pa, pb) {
		return true
	}
	g := strings.Trim(pa.Gix, "0")
	return g != "" && g != "-1" && pa.Gix == pb.Gix
}
