package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

// A handed-over gun keeps its parts and colours. ViceNet.asi reads what's fitted on the player's gun as it
// leaves their hands ("parts" in the weapon message: "slot.hash,slot.hash,...", the gun's model first), and once the
// receiver has the gun in the game it's asked to fit the same ("gunparts", gunparts.h). Its reply lists what is
// really on the gun then: only that is told to the person. Kept in given_parts.json beside given_weapons.json (which
// stays as it was), so the parts go on again with the gun when a persistent person is back.
// An empty file gunparts_off.txt beside ViceNet.exe switches this off at once: guns come plain, and an NPC's gun
// is dropped at the player's feet, as before.

//go:embed gunparts_data.txt
var weaponPartsData string // hash <tab> name, the game's own item names (standard parts and minor colour zones left out)

type gunParts struct {
	Want string `json:"want"`           // what the player's gun had
	Have string `json:"have,omitempty"` // what the game says is on theirs
}

var (
	partsMu    sync.Mutex
	partsDir   string
	partsOf    = map[string]map[uint32]gunParts{} // NPC key -> gun -> its parts
	partsNames = sync.OnceValue(func() map[uint32]string {
		m := map[uint32]string{}
		for _, l := range strings.Split(weaponPartsData, "\n") {
			if h, t, ok := strings.Cut(strings.TrimSpace(l), "\t"); ok {
				if v, err := strconv.ParseUint(h, 16, 32); err == nil {
					m[uint32(v)] = t
				}
			}
		}
		return m
	})
)

func partsOff() bool {
	_, err := os.Stat(filepath.Join(baseDir, "gunparts_off.txt"))
	return err == nil
}

func partsFile() string { return filepath.Join(chainDir(), "given_parts.json") }

func partsLoadLocked() {
	if partsDir == chainDir() {
		return
	}
	partsDir = chainDir()
	partsOf = map[string]map[uint32]gunParts{}
	if b, err := os.ReadFile(partsFile()); err == nil {
		if json.Unmarshal(b, &partsOf) != nil || partsOf == nil {
			partsOf = map[string]map[uint32]gunParts{}
		}
	}
}

func partsSaveLocked() {
	_ = os.MkdirAll(chainDir(), 0o755)
	b, _ := json.MarshalIndent(partsOf, "", "  ")
	tmp := partsFile() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, partsFile())
	}
}

func setParts(key string, h uint32, p gunParts) {
	if key == "" {
		return
	}
	partsMu.Lock()
	defer partsMu.Unlock()
	partsLoadLocked()
	if partsOf[key] == nil {
		if p.Want == "" {
			return
		}
		partsOf[key] = map[uint32]gunParts{}
	}
	if partsOf[key][h] == p {
		return
	}
	if p.Want == "" {
		delete(partsOf[key], h)
		if len(partsOf[key]) == 0 {
			delete(partsOf, key)
		}
	} else {
		partsOf[key][h] = p
	}
	partsSaveLocked()
}

func partsFor(key string, h uint32) gunParts {
	partsMu.Lock()
	defer partsMu.Unlock()
	partsLoadLocked()
	return partsOf[key][h]
}

func forgetAllParts(key string) {
	partsMu.Lock()
	defer partsMu.Unlock()
	partsLoadLocked()
	if _, ok := partsOf[key]; ok {
		delete(partsOf, key)
		partsSaveLocked()
	}
}

// validParts: exactly what ViceNet.asi writes, nothing else goes back to the game.
func validParts(s string) bool {
	if s == "" {
		return false
	}
	for _, x := range strings.Split(s, ",") {
		if len(x) != 17 || x[8] != '.' || strings.Trim(x[:8]+x[9:], "0123456789abcdef") != "" {
			return false
		}
	}
	return true
}

// fitParts: the receiver has the gun: the same parts and colours on it.
func fitParts(ent, key string, h uint32) {
	if partsOff() {
		return
	}
	if p := partsFor(key, h); validParts(p.Want) {
		sendCmd("ACT", "gunparts", ent, noID, fmt.Sprintf("%d|%s", h, p.Want))
	}
}

// onGunParts: {"t":"gunparts","id":..,"hash":..,"parts":"..","why":".."}: what's on their gun now.
func onGunParts(line []byte) {
	var g struct {
		ID    string `json:"id"`
		Hash  int64  `json:"hash"`
		Parts string `json:"parts"`
		Want  string `json:"want"` // the player's own gun: what was asked for
		Why   string `json:"why"`
	}
	if json.Unmarshal(line, &g) != nil {
		return
	}
	if g.ID == "player" {
		want, got := partsMatch(gunParts{Want: g.Want, Have: g.Parts})
		logf("gunparts: your %s: %d of %d parts and colours fitted%s", weaponName(uint32(g.Hash)), got, want, strings.TrimSuffix(" ("+g.Why+")", " ()"))
		return
	}
	h, key := uint32(g.Hash), npcSnapshot(g.ID).Key
	p := partsFor(key, h)
	if p.Want == "" {
		return
	}
	first := p.Have == ""
	p.Have = ""
	if validParts(g.Parts) {
		p.Have = g.Parts
	}
	setParts(key, h, p)
	want, got := partsMatch(p)
	logf("gunparts: %s's %s: %d of %d parts and colours fitted%s", npcName(g.ID), weaponName(h), got, want, strings.TrimSuffix(" ("+g.Why+")", " ()"))
	if t := partsText(p.Have); first && t != "" {
		amendGunMemory(key, firstNonEmpty(weaponName(h), "the gun"), t)
	}
}

func partsMatch(p gunParts) (want, got int) {
	for _, x := range strings.Split(p.Want, ",") {
		want++
		if strings.Contains(","+p.Have+",", ","+x+",") {
			got++
		}
	}
	return
}

// partsText: the parts worth telling, by the game's names ("Aftermath Suppressor, Tactical frame, tungsten metal").
func partsText(list string) string {
	var out []string
	seen := map[string]bool{}
	for _, x := range strings.Split(list, ",") {
		_, hs, _ := strings.Cut(x, ".")
		v, err := strconv.ParseUint(hs, 16, 32)
		if t := partsNames()[uint32(v)]; err == nil && t != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return strings.Join(out, ", ")
}

func gunMemory(name string) string {
	return playerName() + " gave you their " + name + ". It's really yours now: on you, loaded, you can draw it and use it."
}

// amendGunMemory: the memory of the gift says what came on the gun, if the parts were fitted after it was written.
func amendGunMemory(key, name, text string) {
	base := gunMemory(name)
	withNPC(key, func(n *NPC) {
		for i := len(n.Memories) - 1; i >= 0; i-- {
			if strings.HasSuffix(n.Memories[i], base) {
				n.Memories[i] += " It came with: " + text + "."
				return
			}
		}
	})
}

// partsFacts: for their prompt, one sentence for each given gun they still have with something special on it.
func partsFacts(key string, has string) string {
	partsMu.Lock()
	partsLoadLocked()
	guns := map[string]string{}
	for h, p := range partsOf[key] {
		guns[weaponName(h)] = p.Have
	}
	partsMu.Unlock()
	var out string
	for _, name := range strings.Split(has, ", ") {
		if t := partsText(guns[name]); name != "" && t != "" {
			out += " On your " + name + ": " + t + "."
			if strings.Contains(t, "Suppressor") {
				out += " With the suppressor its shots are quiet."
			}
		}
	}
	return out
}

// soundsLikeGun: what was said is this gun, if not letter by letter: the player writes "Kazlov", "the Kaz" or "KZ59" for
// the Kozlov KZ-59. Only ever compared with a gun that's really there (in the player's hand, or the NPC's own).
func soundsLikeGun(said, gun string) bool {
	split := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	}
	glue := func(s string) string { return strings.Join(split(s), "") }
	if gun == "" || isUnarmedName(gun) || glue(said) == "" {
		return false
	}
	if glue(said) == glue(gun) {
		return true
	}
	has := func(s string) bool { return strings.ContainsAny(s, "0123456789") }
	for _, f := range strings.Fields(gun) { // its number: "KZ-59", "K17", "1922"
		if c := glue(f); has(c) && len(c) >= 3 && strings.Contains(glue(said), c) {
			return true
		}
	}
	vowels := strings.NewReplacer("a", "*", "e", "*", "i", "*", "o", "*", "u", "*")
	for _, w := range split(said) {
		for _, g := range split(gun) {
			if has(w) || has(g) || len(w) < 3 || len(g) < 4 || w[0] != g[0] {
				continue
			}
			if len(w) >= 5 && len(g) >= 5 && oneOff(w, g) { // one letter wrong, missing or too many
				return true
			}
			if len(w) <= len(g) && vowels.Replace(w) == vowels.Replace(g[:len(w)]) { // short for it, vowels aside
				return true
			}
		}
	}
	return false
}

func isUnarmedName(s string) bool {
	l := strings.ToLower(s)
	return l == "desarmado" || l == "unarmed"
}

// oneOff: the two words are the same but for one letter.
func oneOff(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return i == len(a) || a[i+1:] == b[i+1:]
	}
	return a[i:] == b[i+1:]
}

// gunTheyHave: the gun of theirs that was meant (one they were given, or that the game says they carry). 0: none.
func gunTheyHave(n NPC, said string) uint32 {
	loadRuntimeData()
	g, _ := metaGet(firstNonEmpty(n.Key, n.ID), weaponGameField)
	carried, _ := g.(string)
	has := map[uint32]bool{}
	for _, h := range givenTo(n.Key) {
		has[h] = true
	}
	for _, name := range strings.Split(carried, ", ") {
		for h, x := range rtWeapons {
			if name != "" && strings.EqualFold(x, name) {
				has[h] = true
			}
		}
	}
	best := uint32(0)
	for h := range has {
		name := rtWeapons[h]
		if strings.EqualFold(strings.TrimSpace(said), name) {
			return h
		}
		if soundsLikeGun(said, name) && (best == 0 || h < best) {
			best = h
		}
	}
	return best
}

// gunToHand: for ViceNet.asi's drop_weapon: which gun they said ("" leaves it to the one in their hand).
func gunToHand(n NPC, said string) string {
	if partsOff() {
		return "drop" // dropped at the player's feet, as before
	}
	if h := gunTheyHave(n, said); h != 0 {
		return strconv.FormatUint(uint64(h), 10)
	}
	return ""
}

// gunTaken: an NPC handed the player their gun. ok: it's in the player's inventory. Not ok: the game didn't take it and
// the NPC still has it, so nothing changes hands.
func gunTaken(from string, h uint32, ok bool, why string) {
	name, who := firstNonEmpty(weaponName(h), "the gun"), shortName(from)
	logf("handed over: %s's %s to you: ok=%v %s", npcName(from), name, ok, why)
	if ok {
		weaponHanded(from, h, true, "")
		uiNote("people", "ViceNet", who+"'s "+name+" is yours now")
		return
	}
	weapMu.Lock()
	for i, w := range weapWait {
		if w.from == from {
			weapWait = append(weapWait[:i], weapWait[i+1:]...)
			break
		}
	}
	weapMu.Unlock()
	addMemory(from, "You meant to hand "+playerName()+" your "+name+", but in the end you still have it on you.")
	publish("item", who, who+" couldn't hand you the "+name+" ("+why+"): they still have it", nil)
	uiNote("people", "ViceNet", who+" still has the "+name+": the game didn't take it")
}

// gunGone: they handed this gun over: it's no longer on their record as carried (weapon.game stayed as it was, and
// they went on saying they had it).
func gunGone(key, name string) {
	if name == "" {
		return
	}
	g, _ := metaGet(key, weaponGameField)
	s, _ := g.(string)
	var left []string
	for _, x := range strings.Split(s, ", ") {
		if x != "" && !strings.EqualFold(x, name) {
			left = append(left, x)
		}
	}
	_, _ = metaSet(key, weaponGameField, strings.Join(left, ", "), true)
	if strings.EqualFold(weaponOf(key), name) {
		_, _ = metaSet(key, weaponField, "", true)
	}
}

// itemsWithParts: what they carry, for the "You carry" line of their prompt, a given gun with its parts and colours.
// (The Carried weapons plugin says it too, but it can be off.)
func itemsWithParts(n NPC) string {
	key := firstNonEmpty(n.Key, n.ID)
	out := make([]string, len(n.Items))
	for i, it := range n.Items {
		out[i] = it
		if s := strings.TrimSpace(partsFacts(key, it)); s != "" {
			s = strings.TrimPrefix(s, "On your "+it+": ")
			out[i] += " (fitted on it, as you can see: " + strings.TrimSuffix(s, ".") + ")"
		}
	}
	return strings.Join(out, ", ")
}
