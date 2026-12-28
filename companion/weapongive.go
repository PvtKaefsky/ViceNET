package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// (2.1.3) Real guns for companions and NPCs. When the player hands someone their gun, it leaves the player's
// inventory (as before) and ViceNet.asi puts it into the receiver's own game inventory with the game's
// give-item task ("givewpn", see vicenet.cpp giveQueue). About 6 s after the hand-over the game is asked whether
// they really have it (HAS_PED_GOT_WEAPON); only then do they (and the dashboard's weapon fields) count it as
// theirs. A persistent person keeps it: given_weapons.json in the save chain, given back whenever they're
// spawned again. If the give doesn't work (another game build, no script program to make the task from), the
// hand-over stays on ViceNet's ledger as before.

// ---------------------------------------------------------------- weapon names

var (
	gameWeaponOnce sync.Once
	gameWeaponRe   *regexp.Regexp
)

// gameWeaponNameRe: the game's own weapon names ("Kozlov KZ-59", "Duke 556"...), whole words, any case.
func gameWeaponNameRe() *regexp.Regexp {
	gameWeaponOnce.Do(func() {
		loadRuntimeData()
		var alts []string
		seen := map[string]bool{}
		for _, n := range rtWeapons {
			l := strings.ToLower(strings.TrimSpace(n))
			if len([]rune(l)) < 4 || seen[l] || l == "desarmado" || l == "unarmed" {
				continue
			}
			seen[l] = true
			alts = append(alts, regexp.QuoteMeta(l))
		}
		if len(alts) > 0 {
			gameWeaponRe, _ = regexp.Compile(`(?i)(^|[^\pL\pN])(` + strings.Join(alts, "|") + `)($|[^\pL\pN])`)
		}
	})
	return gameWeaponRe
}

func isUnarmedHash(h uint32) bool {
	if h == 0 {
		return true
	}
	l := strings.ToLower(weaponName(h))
	return l == "desarmado" || l == "unarmed"
}

// ---------------------------------------------------------------- given_weapons.json

var (
	givenMu  sync.Mutex
	givenDir string
	given    = map[string][]uint32{} // persistent NPC key -> weapons ViceNet put into their game inventory
)

func givenFile() string { return filepath.Join(chainDir(), "given_weapons.json") }

func givenLoadLocked() {
	if givenDir == chainDir() {
		return
	}
	givenDir = chainDir()
	given = map[string][]uint32{}
	if b, err := os.ReadFile(givenFile()); err == nil {
		_ = json.Unmarshal(b, &given)
	}
}

func givenSaveLocked() {
	_ = os.MkdirAll(chainDir(), 0o755)
	b, _ := json.MarshalIndent(given, "", "  ")
	tmp := givenFile() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, givenFile())
	}
}

// rememberGiven: newest (a hand-over the player made) puts a gun they had already at the end again: the list is
// oldest first, and the newest one is the one shown on their back (backpref).
func rememberGiven(key string, h uint32, newest ...bool) {
	givenMu.Lock()
	defer givenMu.Unlock()
	givenLoadLocked()
	for i, x := range given[key] {
		if x == h {
			if len(newest) > 0 && newest[0] && i != len(given[key])-1 {
				l := append(append([]uint32(nil), given[key][:i]...), given[key][i+1:]...)
				given[key] = append(l, h)
				givenSaveLocked()
			}
			return
		}
	}
	given[key] = append(given[key], h)
	givenSaveLocked()
}

func forgetGiven(key string, h uint32) {
	setParts(key, h, gunParts{})
	givenMu.Lock()
	defer givenMu.Unlock()
	givenLoadLocked()
	l := given[key]
	for i, x := range l {
		if x == h {
			given[key] = append(l[:i], l[i+1:]...)
			if len(given[key]) == 0 {
				delete(given, key)
			}
			givenSaveLocked()
			return
		}
	}
}

// sendBackPref: which of their long guns shows on their back. The plugin is told every gun they were given, oldest
// first, and shows the newest one still on them: one taken away, the one before it.
func sendBackPref(key, ent string) {
	l := givenTo(key)
	if len(l) < 2 || ent == "" {
		return
	}
	if len(l) > 16 {
		l = l[len(l)-16:]
	}
	parts := make([]string, len(l))
	for i, x := range l {
		parts[i] = strconv.FormatUint(uint64(x), 10)
	}
	sendCmd("ACT", "backpref", ent, noID, strings.Join(parts, ","))
}

func givenTo(key string) []uint32 {
	givenMu.Lock()
	defer givenMu.Unlock()
	givenLoadLocked()
	return append([]uint32(nil), given[key]...)
}

// rearmGiven (with every snapshot, looks every 4 s): someone with a given gun who is now a different game ped
// than the one that last got it (spawned again, a new session, a visit, met in the street) gets it again, once
// they've been around for 5 s.
var (
	armedPed    = map[string]string{}    // key -> the ped that last got their guns
	armedSeenAt = map[string]time.Time{} // key|ped -> first seen
	rearmLast   time.Time
)

func rearmGiven(s *Snapshot) {
	if s == nil || time.Since(rearmLast) < 4*time.Second {
		return
	}
	rearmLast = time.Now()
	givenMu.Lock()
	givenLoadLocked()
	if len(given) == 0 {
		givenMu.Unlock()
		return
	}
	type job struct {
		id, key string
		hs      []uint32
	}
	var jobs []job
	now := time.Now()
	for _, p := range s.Peds {
		if p.Dead || !p.Human {
			continue
		}
		nk := npcKeyFor(p.ID) // (2.1.12) cheap
		hs := given[nk]
		if nk == "" || len(hs) == 0 || armedPed[nk] == p.ID {
			continue
		}
		k := nk + "|" + p.ID
		if armedSeenAt[k].IsZero() {
			armedSeenAt[k] = now
			continue
		}
		if now.Sub(armedSeenAt[k]) < 5*time.Second {
			continue
		}
		armedPed[nk] = p.ID
		delete(armedSeenAt, k)
		jobs = append(jobs, job{p.ID, nk, append([]uint32(nil), hs...)})
	}
	givenMu.Unlock()
	for _, j := range jobs {
		for _, h := range j.hs {
			giveWait(j.id, h, j.key, false)
			sendCmd("ACT", "givewpn", j.id, noID, strconv.FormatUint(uint64(h), 10))
		}
		logf("givewpn: %s is back: their given gun(s) again", npcName(j.id))
	}
}

// forgetGivenAll: they don't have the guns they were given any more (dropped them).
func forgetGivenAll(key string) {
	forgetAllParts(key)
	givenMu.Lock()
	defer givenMu.Unlock()
	givenLoadLocked()
	if _, ok := given[key]; ok {
		delete(given, key)
		delete(armedPed, key)
		givenSaveLocked()
	}
}

// ---------------------------------------------------------------- the hand-over

type giveWaiting struct {
	key      string
	handed   time.Time
	announce bool // a hand-over from the player (a notice when it's confirmed); false: given back after a spawn
	group    bool // (2.1.88) Give All Gun: one notice for everyone (from the option), none per person
}

var (
	giveWMu sync.Mutex
	giveW   = map[string]giveWaiting{} // ent|hash
)

func giveWait(ent string, h uint32, key string, announce bool) {
	giveWMu.Lock()
	giveW[ent+"|"+strconv.FormatUint(uint64(h), 10)] = giveWaiting{key: key, handed: time.Now(), announce: announce}
	giveWMu.Unlock()
}

// giveRealWeapon: the player's gun h goes into to's game inventory (true: asked; the reply comes later).
func giveRealWeapon(to string, h uint32) bool {
	if to == "" || to == "player" || isUnarmedHash(h) || !gameConnected() {
		return false
	}
	n := npcSnapshot(to)
	giveWait(to, h, n.Key, true)
	sendCmd("ACT", "givewpn", to, noID, strconv.FormatUint(uint64(h), 10))
	return true
}

// giveAllGun (2.1.88): My Group's Give All Gun: every companion gets the gun in your hand (one each, into their
// own game inventory, with ammo, confirmed by the game as any hand-over is). You keep yours.
func giveAllGun(ids []string) string {
	s := currentWorld()
	if s == nil || !s.Player.Armed || s.Player.Wpn == 0 || isUnarmedHash(uint32(s.Player.Wpn)) || !isGunHash(uint32(s.Player.Wpn)) {
		return "You don't have a gun in your hand"
	}
	if !gameConnected() {
		return "The game isn't connected"
	}
	h := uint32(s.Player.Wpn)
	name := firstNonEmpty(weaponName(h), "gun")
	n := 0
	for _, id := range ids {
		x := npcSnapshot(id)
		giveWMu.Lock()
		giveW[id+"|"+strconv.FormatUint(uint64(h), 10)] = giveWaiting{key: x.Key, handed: time.Now(), announce: true, group: true}
		giveWMu.Unlock()
		sendCmd("ACT", "givewpn", id, noID, strconv.FormatUint(uint64(h), 10))
		n++
	}
	if n == 0 {
		return "No companions to give it to"
	}
	return fmt.Sprintf("%d companion%s get a %s like yours", n, plural(n), name)
}

// onGiveWpn: {"t":"givewpn","id":..,"hash":..,"ok":..,"why":".."} from ViceNet.asi.
func onGiveWpn(line []byte) {
	var g struct {
		ID   string `json:"id"`
		Hash int64  `json:"hash"`
		OK   bool   `json:"ok"`
		Why  string `json:"why"`
	}
	if json.Unmarshal(line, &g) != nil {
		return
	}
	h := uint32(g.Hash)
	k := g.ID + "|" + strconv.FormatUint(uint64(h), 10)
	giveWMu.Lock()
	w, ok := giveW[k]
	delete(giveW, k)
	giveWMu.Unlock()
	if !ok {
		w = giveWaiting{key: npcSnapshot(g.ID).Key, handed: time.Now()}
	}
	name := firstNonEmpty(weaponName(h), "the gun")
	who := shortName(g.ID)
	if !g.OK {
		logf("givewpn: %s not given %s (%s): ViceNet's ledger only", who, name, g.Why)
		publish("item", who, fmt.Sprintf("%s couldn't be given the %s in the game (%s): it's on ViceNet's ledger only", who, name, g.Why), nil)
		if w.announce && w.key != "" {
			addMemory(w.key, "You took "+name+" from "+playerName()+" and keep it tucked away; you can't actually draw or fire it.")
		}
		return
	}
	fitParts(g.ID, w.key, h) // the parts and colours it had
	go confirmGiven(g.ID, h, w)
}

// confirmGiven: about 6 s after the hand-over, does the game say they have it?
func confirmGiven(ent string, h uint32, w giveWaiting) {
	if d := 6*time.Second - time.Since(w.handed); d > 0 {
		time.Sleep(d)
	}
	name := firstNonEmpty(weaponName(h), "the gun")
	who := shortName(ent)
	req, ch := newReq()
	sendCmd("HASWPN", req, ent, strconv.FormatUint(uint64(h), 10))
	b, err := awaitReply(req, ch, 4*time.Second)
	var out struct {
		OK   bool     `json:"ok"`
		Have []uint64 `json:"have"`
	}
	if err != nil || json.Unmarshal(b, &out) != nil || !out.OK {
		logf("givewpn: %s's inventory couldn't be read to confirm the %s", who, name)
		return
	}
	has := false
	for _, x := range out.Have {
		if uint32(x) == h {
			has = true
		}
	}
	key := w.key
	if key == "" {
		key = npcSnapshot(ent).Key
	}
	if !has {
		logf("givewpn: the game says %s doesn't have the %s after all", who, name)
		publish("item", who, who+" doesn't have the "+name+" in the game after all: ViceNet's ledger only", nil)
		if w.announce && key != "" {
			addMemory(key, "You took "+name+" from "+playerName()+" and keep it tucked away; you can't actually draw or fire it.")
		}
		return
	}
	if key != "" {
		if n := npcSnapshot(key); n.Persistent || isCompanionNPC(n) {
			rememberGiven(key, h, w.announce)
		}
		withNPC(key, func(x *NPC) {
			for i, it := range x.Items {
				if strings.EqualFold(it, name) {
					return
				}
				if soundsLikeGun(it, name) { // written down earlier under a misspelt name: the same gun
					x.Items[i] = name
					return
				}
			}
			x.Items = append(x.Items, name)
		})
		// the dashboard's weapon fields: what the game says they have
		g, _ := metaGet(key, weaponGameField)
		cur, _ := g.(string)
		if !strings.Contains(strings.ToLower(cur), strings.ToLower(name)) {
			cur = strings.TrimPrefix(cur+", "+name, ", ")
		}
		_, _ = metaSet(key, weaponGameField, cur, true)
		_, _ = metaSet(key, weaponConfField, "yes", true)
		if w.group {
			addMemory(key, playerName()+" gave you a "+name+", the same as the one they carry. It's really yours: on you, loaded, you can draw it and use it.")
		} else if w.announce {
			m := gunMemory(name)
			if t := partsText(partsFor(key, h).Have); t != "" { // already fitted; else amendGunMemory adds it
				m += " It came with: " + t + "."
			}
			addMemory(key, m)
		}
	}
	sendCmd("ACT", "wpnammo", ent, noID, strconv.FormatUint(uint64(h), 10)) // ammo for it
	givenMu.Lock()
	if key != "" {
		armedPed[key] = ent
	}
	givenMu.Unlock()
	logf("givewpn: %s has the %s (confirmed)", who, name)
	if key != "" {
		sendBackPref(key, ent)
	}
	if w.announce && !w.group {
		uiNote("people", "ViceNet", who+" has your "+name+" now")
	}
}

// hasGameWeapon: the game says they have a gun on them (given by ViceNet, or read when they became a companion).
func hasGameWeapon(n NPC) bool {
	if n.Key != "" && len(givenTo(n.Key)) > 0 {
		return true
	}
	if _, back := gunsSeenOn(n.ID); back != 0 { // a long gun on their back that is on no record
		return true
	}
	g, _ := metaGet(firstNonEmpty(n.Key, n.ID), weaponGameField)
	s, _ := g.(string)
	return strings.TrimSpace(s) != ""
}
