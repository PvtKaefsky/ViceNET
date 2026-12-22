package main

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// The gun the player hands over need not be in their hands. "Here, take this Kozlov" was answered
// 15 s later, when the player had put it away: the gun only moved on ViceNet's ledger, so the NPC believed they had it
// and the player still did. Now the gun that was meant is named to the game, which takes it from the player's inventory.

var (
	playerHeldMu  sync.Mutex
	playerHeldGun uint32 // the last gun seen in the player's hands
	playerHeldAt  time.Time
)

const playerHeldFor = 10 * time.Minute

// noteHeldGun: with every snapshot.
func noteHeldGun(s *Snapshot) {
	if h := gunInHand(s); h != 0 {
		playerHeldMu.Lock()
		playerHeldGun, playerHeldAt = h, time.Now()
		playerHeldMu.Unlock()
	}
}

func gunInHand(s *Snapshot) uint32 {
	if s == nil || !s.Player.Armed || s.Player.Wpn == 0 || isUnarmedHash(uint32(s.Player.Wpn)) {
		return 0
	}
	return uint32(s.Player.Wpn)
}

func lastHeldGun() uint32 {
	playerHeldMu.Lock()
	defer playerHeldMu.Unlock()
	if playerHeldGun == 0 || time.Since(playerHeldAt) > playerHeldFor {
		return 0
	}
	return playerHeldGun
}

// words said around a gun's name that don't make it another thing
var gunFiller = map[string]bool{"a": true, "an": true, "the": true, "my": true, "your": true, "this": true, "that": true, "with": true,
	"gun": true, "pistol": true, "revolver": true, "rifle": true, "shotgun": true, "smg": true, "weapon": true, "handgun": true, "firearm": true, "carbine": true,
	"silenced": true, "suppressed": true, "silencer": true, "suppressor": true, "loaded": true, "spare": true, "new": true}

var (
	meleeWordRe = regexp.MustCompile(`(?i)\b(knife|machete|bat)\b`)
	// a gun without its name. "piece", "heater" and "nine" only as the whole of it ("piece of cake", "nine dollars")
	plainGunRe = regexp.MustCompile(`(?i)\b(gun|handgun|pistol|revolver|rifle|shotgun|smg|uzi|glock|9mm|ak|ar-?15|carbine|weapon|firearm)\b|^\W*(?:(?:the|a|my|your|this|that)\s+)?(?:piece|strap|heater|nine|heat)\W*$`)
)

// gunNamed: said is this gun's name, whole or a part of it ("Kozlov", "silenced Kozlov"), and nothing else.
func gunNamed(said, gun string) bool {
	if gun == "" || isUnarmedName(gun) {
		return false
	}
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	of := map[string]bool{}
	for _, w := range words(gun) {
		of[w] = true
	}
	hit := false
	for _, w := range words(said) {
		switch {
		case of[w]:
			hit = hit || len([]rune(w)) >= 4 || (len(w) >= 3 && strings.ContainsAny(w, "0123456789"))
		case !gunFiller[w]:
			return false
		}
	}
	return hit
}

// playerGuns: which guns of the player's the item may be, the likeliest first. Empty: not a gun (or no telling which).
func playerGuns(s *Snapshot, item string) []uint32 {
	loadRuntimeData()
	hand, last := gunInHand(s), lastHeldGun()
	full := strings.EqualFold
	var exact, part []uint32
	for h, name := range rtWeapons {
		switch {
		case isUnarmedHash(h):
		case full(strings.TrimSpace(item), name):
			exact = append(exact, h)
		case gunNamed(item, name):
			part = append(part, h)
		}
	}
	l := exact
	if len(l) == 0 {
		l = part
	}
	if len(l) > 0 {
		rank := func(h uint32) int {
			switch h {
			case hand:
				return 0
			case last:
				return 1
			}
			return 2
		}
		sort.Slice(l, func(i, j int) bool {
			if a, b := rank(l[i]), rank(l[j]); a != b {
				return a < b
			}
			return l[i] < l[j]
		})
		return l
	}
	gun := hand
	if gun == 0 {
		gun = last
	}
	if gun == 0 {
		return nil
	}
	name := weaponName(gun)
	if meleeWordRe.MatchString(item) && !plainGunRe.MatchString(item) && !soundsLikeGun(item, name) {
		return nil // "pocket knife" with a pistol in hand: the knife, not the pistol
	}
	if plainGunRe.MatchString(item) || (hand != 0 && (isWeaponWord(item) || soundsLikeGun(item, name))) {
		return []uint32{gun}
	}
	return nil
}

// playerGunArg: for ViceNet.asi's drop_weapon: the player's, and which ones it may be.
func playerGunArg(l []uint32) string {
	out := make([]string, len(l))
	for i, h := range l {
		out[i] = strconv.FormatUint(uint64(h), 10)
	}
	return "player:" + strings.Join(out, ",")
}

// playerHasNoGun: the game says the player has none of the guns that were meant: nothing changes hands, and the NPC
// doesn't go on believing they got one.
func playerHasNoGun(to, said string) {
	logf("handed over: your %s to %s: you don't have it in the game", said, npcName(to))
	addMemory(to, playerName()+" meant to hand you a gun ("+said+"), but didn't have it on them: you did not get it.")
	publish("item", "", "You don't have the "+said+" on you: "+shortName(to)+" didn't get it", nil)
	uiNote("people", "ViceNet", "You don't have the "+said+" on you: "+shortName(to)+" didn't get it")
}

var holdOutRe = regexp.MustCompile(`(?i)\b(?:take|grab|hold|have|use|catch|carry)\s+(?:this|my|the|a|that)\s+([\pL\pN&.' -]{3,40})`)

// gunHeldOut: "take this Kozlov, it is silenced": the gun held out by its name.
func gunHeldOut(said, gun string) bool {
	m := holdOutRe.FindStringSubmatch(said)
	if m == nil {
		return false
	}
	f := strings.Fields(m[1])
	for n := len(f); n > 0; n-- { // "Kozlov and stay close"
		if gunNamed(strings.Join(f[:n], " "), gun) {
			return true
		}
	}
	return false
}
