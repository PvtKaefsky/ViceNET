package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Paired animations (2.0.21), after the Paired Anim Player mod (github.com/viper-mods/mod-paired-anim-player):
// two people line up face to face (one is moved in front of the other: forward/side offset and a heading turn) and
// each plays their half of a two-person animation on the same frame, through the game's PLAY_ENTITY_SCRIPTED_ANIM
// (the argument block that mod verified for this build). ViceNet does this itself: the mod is not needed.
//
// The list is on the Settings page, one per line: name | dict A | clip A | dict B | clip B | forward m | side m |
// heading° | loop 0/1 | ms [| then clip A | then clip B | forward | side | heading]. The last five are for one that lasts:
// the clips that go on in a loop until the player moves, and where the two stand in them. A is the one who starts it, B the other (the player in PairedAnimWithPlayer). Only the
// lines whose animation dictionaries this game actually has are offered (checked in the game at start).
// The Paired Anim Player mod is the way to find and test new pairs: what works there, add here.

// (2.1.16) the GTA VI 1.0.2.1 catalog from RageMC's PR #3 (tools/gta6_1021_paired_anims.txt, decoded from the game's
// anim.rpf): 32 two-person and social animations, dictionaries and clips as 0x hashes. The 2.0.21 list (GTA V
// dictionary names) is kept as oldPairedAnims, only to recognise an unchanged list when updating.
const defaultPairedAnims = `# GTA VI 1.0.2.1 catalog (RageMC, ViceNet PR #3). name | dict A | clip A | dict B | clip B | forward m | side m | heading | loop | ms
hug | scripted@non_interactive_events@interaction@close_goodbye@warm-embrace@generic@stand@1m_1f | action_ped_01 | scripted@non_interactive_events@interaction@close_goodbye@warm-embrace@generic@stand@1m_1f | action_ped_00 | 0.51 | 0.06 | 180 | 0 | 0
sidehug | 0x65d46c10 | 0xabb1be67 | 0x65d46c10 | 0x9f257afb | 0.65 | 0 | 0 | 0 | 4333
arm around | 0x2534f4cb | 0x728fdc11 | 0x2534f4cb | 0xcd971e5e | 0.65 | 0 | 0 | 0 | 4533
kiss | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@kissing@tender_kiss | lucia_0_intro_action | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@kissing@tender_kiss | jason_0_intro_action | 0.85 | 0 | 180 | 0 | 0
kiss on the cheek | scripted@non_interactive_events@interaction@prototype@close_goodbye@kiss-cheek@stand@1m_1f | action_ped_01 | scripted@non_interactive_events@interaction@prototype@close_goodbye@kiss-cheek@stand@1m_1f | action_ped_00 | 0.80 | 0.06 | 180 | 0 | 0
passionate kiss | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@kissing@passionate_kiss | lucia_0_intro_action | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@kissing@passionate_kiss | jason_0_intro_action | 0.96 | 0 | 180 | 0 | 0
long kiss | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@hold@kissing@passionate_kiss@var01 | lucia_0_intro_action | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@hold@kissing@passionate_kiss@var01 | jason_0_intro_action | 0.59 | 0.05 | 180 | 0 | 0 | lucia_0_action_loop | jason_0_action_loop | 0.27 | 0.07 | 188
supportive hug | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@supportive_hug@var01 | lucia_0_intro_action | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@supportive_hug@var01 | jason_0_intro_action | 0.91 | 0 | 180 | 0 | 0
fist bump | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@paired_fist_bump | lucia_0_intro_action | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@paired_fist_bump | jason_0_intro_action | 0.70 | 0 | 180 | 0 | 0
playful hug | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@playful_hugging@var01 | lucia_0_intro_action | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@playful_hugging@var01 | jason_0_intro_action | 0.55 | -0.03 | 180 | 0 | 0
holding hug | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@hold@hugging@var01 | lucia_0_intro_action | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@hold@hugging@var01 | jason_0_intro_action | 0.63 | 0 | 180 | 0 | 0 | lucia_0_action_loop | jason_0_action_loop | 0.29 | 0 | 180
long fist bump | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@paired_fist_bump@var02 | lucia_0_intro_action | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@paired_fist_bump@var02 | jason_0_intro_action | 0.74 | 0 | 180 | 0 | 0
celebrate | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@celebrate@var01 | lucia_0_intro_action | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@celebrate@var01 | jason_0_intro_action | 0.63 | 0.01 | 180 | 0 | 0
play around | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@playful@var_a | lucia_0_action | gameplay@locomotion@female_character@interactions@lucia@relationship@with_jason@playful@var_a | jason_0_action | 0.53 | 0 | 180 | 0 | 0
playful touch | gameplay@locomotion@female_character@lucia@relationship@interaction@playful_jab@var01 | lucia_0_intro_action | gameplay@locomotion@female_character@lucia@relationship@interaction@playful_jab@var01 | jason_0_intro_action | 0.72 | 0.06 | 180 | 0 | 0
slap | 0xc59f8ec2 | 0x3f3cd86f | 0xc59f8ec2 | 0xf350115d | 0.95 | 0 | 180 | 0 | 1667
headbutt | 0x07375895 | 0x94f7e7f7 | 0x07375895 | 0x5780aa31 | 0.95 | 0 | 180 | 0 | 2333
chestbump | 0x9e4b173b | 0xc6725852 | 0x9e4b173b | 0x4eef1d9b | 0.95 | 0 | 180 | 0 | 3500
flex | 0x51cce27b | 0x008efd09 | 0x51cce27b | 0x4f479051 | 1.20 | 0 | 180 | 0 | 2533
pose | 0x65d46c10 | 0x32a9e14b | 0x65d46c10 | 0xd593a781 | 1.00 | 0 | 0 | 0 | 3400
staredown | 0x2534f4cb | 0x1007524d | 0x2534f4cb | 0x6b8f2977 | 1.00 | 0 | 180 | 0 | 4500
flip off | 0x65d46c10 | 0xaaa8d181 | 0x65d46c10 | 0xd174fc16 | 1.40 | 0 | 180 | 0 | 3400
dap up | scripted@non_interactive_events@gang@greet_handshake@elaborate@stand@2_male | action_2_male_ped_01 | scripted@non_interactive_events@gang@greet_handshake@elaborate@stand@2_male | action_2_male_ped_00 | 0.46 | -1.41 | -88 | 0 | 0
thumbs up | 0x2534f4cb | 0x8c471d5b | 0x2534f4cb | 0x8c471d5b | 1.40 | 0 | 180 | 0 | 1700
peace sign | 0x2534f4cb | 0x6cf52f91 | 0x2534f4cb | 0x6cf52f91 | 1.40 | 0 | 180 | 0 | 1700
heart hands | 0x2534f4cb | 0xc19a24e5 | 0x2534f4cb | 0xc19a24e5 | 1.40 | 0 | 180 | 0 | 1700
hang ten | 0x2534f4cb | 0x24176d84 | 0x2534f4cb | 0x24176d84 | 1.40 | 0 | 180 | 0 | 1700
call me | 0x2534f4cb | 0x21814280 | 0x2534f4cb | 0x21814280 | 1.40 | 0 | 180 | 0 | 1700
wave | 0x6f5ae843 | 0xcd852836 | 0x6f5ae843 | 0xcd852836 | 1.60 | 0 | 180 | 0 | 2567
dance | 0x13dbdfb6 | 0xe2e47ff9 | 0x13dbdfb6 | 0xe2e47ff9 | 1.50 | 0 | 180 | 0 | 4867
drink | 0x007d844d | 0x888d3326 | 0x007d844d | 0x888d3326 | 1.40 | 0 | 180 | 0 | 3400
greet | 0x0121b1a3 | 0x2446f1b3 | 0x0121b1a3 | 0x2446f1b3 | 1.50 | 0 | 180 | 0 | 3000
calm down | 0x019f87c0 | 0xcfddbd84 | 0x019f87c0 | 0xcfddbd84 | 1.50 | 0 | 180 | 0 | 3900
dismiss | 0x0121b1a3 | 0x678ca090 | 0x0121b1a3 | 0x678ca090 | 1.50 | 0 | 180 | 0 | 3800
agree | 0x045baf05 | 0x7004e34e | 0x045baf05 | 0x7004e34e | 1.50 | 0 | 180 | 0 | 3000
disagree | 0x045baf05 | 0xd578b374 | 0x045baf05 | 0xd578b374 | 1.50 | 0 | 180 | 0 | 4833
pushup | 0x40725f4d | 0x767f3fde | 0x40725f4d | 0x767f3fde | 1.60 | 0 | 180 | 0 | 5267`

const oldPairedAnims = `hug | mp_ped_interaction | hugs_guy_a | mp_ped_interaction | hugs_guy_b | 1.0 | 0 | 180 | 0 | 0
handshake | mp_ped_interaction | handshake_guy_a | mp_ped_interaction | handshake_guy_b | 1.0 | 0 | 180 | 0 | 0
high five | mp_ped_interaction | highfive_guy_a | mp_ped_interaction | highfive_guy_b | 1.0 | 0 | 180 | 0 | 0
kiss | mp_ped_interaction | kisses_guy_a | mp_ped_interaction | kisses_guy_b | 0.9 | 0 | 180 | 0 | 0
hand something over | mp_common | givetake1_a | mp_common | givetake1_b | 1.0 | 0 | 180 | 0 | 0
headbutt | melee@unarmed@streamed_variations | plyr_takedown_front_headbutt | melee@unarmed@streamed_variations | victim_takedown_front_headbutt | 1.0 | 0 | 180 | 0 | 0
slap | melee@unarmed@streamed_variations | plyr_takedown_front_slap | melee@unarmed@streamed_variations | victim_takedown_front_slap | 1.0 | 0 | 180 | 0 | 0`

// what three lines of the 2.1.16 catalog were: "hug" and "kiss" are poses from the phone-selfie pack (two people side by
// side for a photo), "handshake" is one person's dismissive wave. fixPairedList puts the game's own pairs in their place.
var stalePaired = map[string]string{
	"hug":       "hug | 0x2534f4cb | 0x0f70aa24 | 0x2534f4cb | 0x49586478 | 0.65 | 0 | 180 | 0 | 4533",
	"kiss":      "kiss | 0x2534f4cb | 0x7fe29201 | 0x2534f4cb | 0x459f350e | 0.60 | 0 | 180 | 0 | 4533",
	"handshake": "handshake | 0x0121b1a3 | 0x2446f1b3 | 0x0121b1a3 | 0x2446f1b3 | 1.10 | 0 | 180 | 0 | 3000",
}

// The gang greeting (greet_handshake@elaborate) is two slaps of the hands and a fist bump: a dap, not a handshake. Its
// line, where it is still as it came, is called "dap up" (dapUpName, at every load); a line someone changed stays.
const handshakeDap = "handshake | scripted@non_interactive_events@gang@greet_handshake@elaborate@stand@2_male | action_2_male_ped_01 | scripted@non_interactive_events@gang@greet_handshake@elaborate@stand@2_male | action_2_male_ped_00 | 0.46 | -1.41 | -88 | 0 | 0"

func dapUpName(cur string) string {
	lines := strings.Split(cur, "\n")
	for i, l := range lines {
		if strings.TrimSpace(l) == handshakeDap {
			lines[i] = "dap up" + strings.TrimPrefix(handshakeDap, "handshake")
		}
	}
	return strings.Join(lines, "\n")
}

// fixPairedList: those three lines, where they're still as they came, become the game's own hug, kiss and handshake, and
// the other real pairs are added after them. Lines you changed stay as they are.
func fixPairedList(cur string) string {
	def, have := map[string]string{}, map[string]bool{}
	for _, l := range strings.Split(defaultPairedAnims, "\n") {
		def[strings.TrimSpace(strings.Split(l, "|")[0])] = l
	}
	lines, last := strings.Split(cur, "\n"), -1
	for i, l := range lines {
		n := strings.TrimSpace(strings.Split(l, "|")[0])
		have[strings.ToLower(n)] = true
		if s := stalePaired[n]; s != "" && strings.TrimSpace(l) == s {
			if n == "handshake" {
				n = "dap up" // the game's own two-man greeting, called what it is
			}
			lines[i], last = def[n], i
		}
	}
	if last < 0 {
		return cur
	}
	var add []string
	for _, n := range []string{"kiss on the cheek", "passionate kiss", "long kiss", "supportive hug", "fist bump"} {
		if !have[n] {
			add = append(add, def[n])
		}
	}
	return strings.Join(append(lines[:last+1:last+1], append(add, lines[last+1:]...)...), "\n")
}

type pairedAnim struct {
	Name           string
	DictA, ClipA   string
	DictB, ClipB   string
	Fwd, Side, Hdg float64
	Loop           bool
	Ms             int
	ThenA, ThenB   string // 11th and 12th field: the clips that go on in a loop after these, until the player moves
	// where A stands from B in them: 13th to 15th field (forward, side, heading)
	ThenFwd, ThenSide, ThenHdg float64
	Dance                      int // a couple dance that goes on: its number in the plugin (dance.go), 0 = none
}

var (
	paMu    sync.Mutex
	paHave  = map[uint32]bool{} // dictionaries the game has
	paAsked time.Time
	paKnown bool
)

// faceOnlyClips: six gestures of the 2.1.16 catalog (cheer, laugh, flirt, shrug, cry, smoke) are clips for the face alone. With
// nothing for the body both people stood in a T-pose, back to back, until it was over. They are off the list; a saved list may
// still have them, so those lines are passed over too.
var faceOnlyClips = map[uint32]bool{0x23c53301: true, 0x1c261747: true, 0x7ffa8a3d: true, 0x228ab117: true, 0x6cb353cb: true, 0x6826b5a4: true}

func pairedAnims() []pairedAnim {
	txt := C().PairedAnims
	if strings.TrimSpace(txt) == "" {
		txt = defaultPairedAnims
	}
	return pairedList(txt)
}

func pairedList(txt string) []pairedAnim {
	var out []pairedAnim
	for _, line := range strings.Split(txt, "\n") {
		line = pairedFromCatalogLine(line)
		f := strings.Split(line, "|")
		if len(f) < 5 || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		num := func(i int, d float64) float64 {
			if i < len(f) {
				if v, err := strconv.ParseFloat(f[i], 64); err == nil {
					return v
				}
			}
			return d
		}
		a := pairedAnim{Name: strings.ToLower(f[0]), DictA: f[1], ClipA: f[2], DictB: f[3], ClipB: f[4], Fwd: num(5, 1), Side: num(6, 0), Hdg: num(7, 180), Loop: num(8, 0) != 0, Ms: int(num(9, 0))}
		if len(f) > 11 {
			a.ThenA, a.ThenB, a.ThenFwd, a.ThenSide, a.ThenHdg = f[10], f[11], num(12, a.Fwd), num(13, a.Side), num(14, a.Hdg)
		}
		if a.DictB == "" {
			a.DictB = a.DictA
		}
		if a.Name != "" && a.DictA != "" && a.ClipA != "" && a.ClipB != "" && !faceOnlyClips[animHash(a.ClipA)] && !faceOnlyClips[animHash(a.ClipB)] {
			out = append(out, a)
		}
	}
	return out
}

// animHash: a name (joaat) or 0x... hash, like the Paired Anim Player's fields.
func animHash(s string) uint32 {
	if strings.HasPrefix(strings.ToLower(s), "0x") {
		v, _ := strconv.ParseUint(s[2:], 16, 32)
		return uint32(v)
	}
	return joaat(s)
}

// pairedAvailable: the pairs whose dictionaries the game has (asks the game once a while).
func pairedAvailable() []pairedAnim {
	all := pairedAnims()
	paMu.Lock()
	every := 90 * time.Second
	if !paKnown {
		every = 2 * time.Second // no answer yet: the question may have been lost
	}
	// only a question that really goes out counts: the first one came while the game was still loading, was
	// never sent, and the next had to wait 90 s; until then every paired animation was dropped without a word
	ask := time.Since(paAsked) > every && gameActive()
	if ask {
		paAsked = time.Now()
	}
	known := paKnown
	paMu.Unlock()
	if ask {
		var hs []string
		seen := map[uint32]bool{}
		for _, a := range append(all[:len(all):len(all)], pairedList(defaultPairedAnims)...) { // the Companion menu's too
			for _, d := range []string{a.DictA, a.DictB} {
				if h := animHash(d); h != 0 && !seen[h] {
					seen[h] = true
					hs = append(hs, strconv.FormatUint(uint64(h), 10))
				}
			}
		}
		if len(hs) > 0 {
			sendCmd("ANIMDICTS", strings.Join(hs, ","))
		}
	}
	if !known {
		return nil
	}
	paMu.Lock()
	defer paMu.Unlock()
	var out []pairedAnim
	for _, a := range all {
		if paHave[animHash(a.DictA)] && paHave[animHash(a.DictB)] {
			out = append(out, a)
		}
	}
	return out
}

func onAnimDicts(line []byte) {
	var r struct {
		Have []uint32 `json:"have"`
	}
	if json.Unmarshal(line, &r) != nil || len(r.Have) == 0 {
		return // none at all: the game is still loading; asked again
	}
	paMu.Lock()
	for _, h := range r.Have {
		paHave[h] = true
	}
	first := !paKnown
	paKnown = true
	paMu.Unlock()
	// the AI is offered only the ones this game has
	offerPaired(pairedNames())
	if first {
		var names []string
		for _, a := range pairedAvailable() {
			names = append(names, a.Name)
		}
		logf("paired animations this game has: %s", strings.Join(names, ", "))
	}
}

func pairedNames() string {
	var n []string
	for _, a := range pairedAvailable() {
		n = append(n, a.Name)
	}
	return strings.Join(n, ", ")
}

func findPaired(name string) (pairedAnim, bool) {
	if a, ok := nextDance(name); ok { // the menu's couple dances (dance.go); the plugin says so if the game lacks one
		return a, true
	}
	return findListed(name)
}

// findListed: the same without the dances, for two people who aren't the player: a dance ends when the player moves.
func findListed(name string) (pairedAnim, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	av := pairedAvailable()
	for i := 0; i < 25 && len(av) == 0 && gameActive(); i++ { // the game hasn't said yet which it has: up to 5 s
		time.Sleep(200 * time.Millisecond)
		av = pairedAvailable()
	}
	for _, a := range av {
		if a.Name == name {
			return a, true
		}
	}
	if a, ok := menuAnimation(name); ok { // the Companion menu's, where your own list hasn't got it
		return a, true
	}
	// other words for the same thing, then the longest name that fits ("a passionate kiss" isn't "kiss")
	want, only := pairedAlias(name)
	for _, w := range want {
		for _, a := range av {
			if a.Name == w {
				return a, true
			}
		}
	}
	if only {
		return pairedAnim{}, false
	}
	best := -1
	for i, a := range av {
		if name != "" && (strings.Contains(a.Name, name) || strings.Contains(name, a.Name)) && (best < 0 || len(a.Name) > len(av[best].Name)) {
			best = i
		}
	}
	if best >= 0 {
		return av[best], true
	}
	return pairedAnim{}, false
}

// pairedViaMenu (2.2.26): mover -> when the companion menu started their paired animation.
var pairedViaMenu sync.Map

// playPaired: mover is lined up in front of anchor; mover plays the A half (they start it), anchor the B half.
func playPaired(a pairedAnim, anchor, mover string) error {
	req, ch := newReq()
	fit, gap, side := kissFit(a)
	then := func(c string) string {
		if c == "" {
			return "0"
		}
		return strconv.FormatUint(uint64(animHash(c)), 10)
	}
	loop := "0"
	if a.Loop {
		loop = "1"
	}
	sendCmd("PAIR", req, anchor, mover,
		strconv.FormatUint(uint64(animHash(a.DictB)), 10), strconv.FormatUint(uint64(animHash(a.ClipB)), 10),
		strconv.FormatUint(uint64(animHash(a.DictA)), 10), strconv.FormatUint(uint64(animHash(a.ClipA)), 10),
		strconv.Itoa(int(math.Round(a.Fwd*100))), strconv.Itoa(int(math.Round(a.Side*100))), strconv.Itoa(int(a.Hdg)), loop, strconv.Itoa(a.Ms), then(a.ThenB), then(a.ThenA),
		strconv.Itoa(int(math.Round(a.ThenFwd*100))), strconv.Itoa(int(math.Round(a.ThenSide*100))), strconv.Itoa(int(a.ThenHdg)), strconv.Itoa(kissFaces(a.Name)),
		strconv.Itoa(fit), strconv.Itoa(gap), strconv.Itoa(side), strconv.Itoa(a.Dance)) // dance.go
	b, err := awaitReply(req, ch, 8*time.Second) // the plugin answers once it has seen both playing it
	if err != nil {
		return err
	}
	var r struct {
		OK  bool   `json:"ok"`
		Why string `json:"why"`
	}
	_ = json.Unmarshal(b, &r)
	if !r.OK {
		return fmt.Errorf("%s", r.Why)
	}
	// (2.2.26) for triggers: mover started it, anchor is the other one
	via := false
	if t, ok := pairedViaMenu.LoadAndDelete(mover); ok && time.Since(t.(time.Time)) < 30*time.Second {
		via = true
	}
	emitEvent("paired_anim", map[string]any{"anim": a.Name, "with_player": anchor == "player" || mover == "player", "via_menu": via}, mover, anchor,
		EmitOpts{Text: npcName(mover) + " and " + npcName(anchor) + ": " + a.Name, ShortLived: true, Importance: 3})
	return nil
}

func pairedActions() []*ActionDef {
	return []*ActionDef{
		{Name: "PairedAnimWithPlayer", Category: "Gestures", DefaultOn: true, Params: `{"anim": "which one (the list in the description)"}`,
			Description: "Do a two-person animation with the player, face to face: a hug, a dap (hand slaps and a fist bump), a high five, a kiss, handing something over, a slap or a headbutt (only the ones this game has). You step up to them and you both do it.",
			Effect:      "both play the paired animation, lined up face to face", When: "on foot, right next to the player",
			// (2.2.26) not a walk-in customer, nor the employee serving one: a customer talking with an employee did
			// one with the player instead of with the employee (run also refuses anyone not with the player). Unless the
			// player just asked for one in the menu: then it is theirs to answer (interactmenu.go)
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				return !p.Veh && !s.Player.Veh && !p.Combat && (customerOf(p.ID) == nil && customerAt(p.ID) == nil || menuAskedNow(p.ID))
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				a, ok := findPaired(prm["anim"])
				me, here := s.ped(n.ID)
				if here && prm["_forced"] == "" && !me.Follower && !me.Guard && !inPlayerConvo(s, n.ID) {
					return pairedFailed(prm, "they aren't talking with the player (PairedAnimWithPerson is for someone else)")
				}
				if !ok {
					return pairedFailed(prm, "no animation called \""+prm["anim"]+"\" in this game (or the game hasn't listed them yet)")
				}
				if !here {
					return pairedFailed(prm, "they aren't here")
				}
				if d := s.distToPlayer(me); d > 4 {
					return pairedFailed(prm, fmt.Sprintf("too far from the player (%.1f m, 4 at most)", d))
				}
				if why := pairedAgeOK(n.ID); why != "" {
					return pairedFailed(prm, a.Name+" with the player refused: "+why)
				}
				if err := playPaired(a, "player", n.ID); err != nil {
					return pairedFailed(prm, a.Name+" with the player: "+err.Error())
				}
				return n.Name + ": " + a.Name
			}},
		{Name: "PairedAnimWithPerson", Category: "Gestures", DefaultOn: true, Params: `{"anim": "which one (the list in the description)", "target": "who, someone right next to you (not the player)"}`,
			Description: "Do a two-person animation with someone else nearby (not the player), for example the person you're talking with: a hug, a dap (hand slaps and a fist bump), a high five, a kiss, handing something over, a slap or a headbutt (only the ones this game has).",
			Effect:      "both play the paired animation, lined up face to face", When: "on foot, next to that person",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return !p.Veh && !p.Combat },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				a, ok := findListed(prm["anim"])
				if !ok {
					return ""
				}
				t, ok := findPedByDescription(s, n.ID, strings.ToLower(prm["target"]))
				if !ok || t.ID == n.ID || t.Veh || t.Dead {
					return ""
				}
				me, _ := s.ped(n.ID)
				if dx, dy := me.X-t.X, me.Y-t.Y; dx*dx+dy*dy > 16 {
					return ""
				}
				for _, id := range []string{n.ID, t.ID} {
					if why := pairedAgeOK(id); why != "" {
						docWrite("paired", a.Name+" refused: "+why)
						return ""
					}
				}
				if err := playPaired(a, t.ID, n.ID); err != nil {
					docWrite("paired", a.Name+" failed: "+err.Error())
					return ""
				}
				return n.Name + " and " + npcName(t.ID) + ": " + a.Name
			}},
	}
}

func init() { actionDefs = append(actionDefs, pairedActions()...) }

// --- visitors take an ordinary car's place in the traffic -----------------------------------------------------

type takenCar struct {
	X, Y, Z, H, Sp float64
	MK             string
}

// takeTrafficCar (2.0.21): asks the game for an ordinary traffic car out of sight, min-max metres away; it is taken
// out of the world and its spot (position, heading, speed) comes back for the visitor's own car.
func takeTrafficCar(minD, maxD float64) (takenCar, bool) {
	req, ch := newReq()
	sendCmd("TAKECAR", req, fmt.Sprintf("%.0f", minD), fmt.Sprintf("%.0f", maxD), "1")
	b, err := awaitReply(req, ch, 3*time.Second)
	if err != nil {
		return takenCar{}, false
	}
	var r struct {
		Cars []struct {
			X, Y, Z, H, Sp float64
			MK             string `json:"mk"`
		} `json:"cars"`
	}
	if json.Unmarshal(b, &r) != nil || len(r.Cars) == 0 {
		return takenCar{}, false
	}
	c := r.Cars[0]
	return takenCar{X: c.X, Y: c.Y, Z: c.Z, H: c.H, Sp: c.Sp, MK: c.MK}, true
}

// pairedFromCatalogLine (2.1.16): a line in the format of tools/gta6_1021_paired_anims.txt
// ("name = dict, clip A, clip B, ms, distance m, heading") turned into ViceNet's own format, so that file can be
// pasted into Settings as it is. Any other line comes back unchanged.
func pairedFromCatalogLine(line string) string {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") || strings.Contains(t, "|") {
		return line
	}
	name, rest, ok := strings.Cut(t, "=")
	if !ok {
		return line
	}
	f := strings.Split(rest, ",")
	if len(f) < 6 {
		return line
	}
	for i := range f {
		f[i] = strings.TrimSpace(f[i])
	}
	return fmt.Sprintf("%s | %s | %s | %s | %s | %s | 0 | %s | 0 | %s", strings.TrimSpace(name), f[0], f[1], f[0], f[2], f[4], f[5], f[3])
}

// mergePairedCatalog (2.1.16): the catalog added to a list you changed yourself (entries whose name is already
// there are left as you have them).
func mergePairedCatalog(cur string) string {
	have := map[string]bool{}
	for _, line := range strings.Split(cur, "\n") {
		line = pairedFromCatalogLine(line)
		if f := strings.Split(line, "|"); len(f) >= 5 && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			have[strings.ToLower(strings.TrimSpace(f[0]))] = true
		}
	}
	var add []string
	for _, line := range strings.Split(defaultPairedAnims, "\n") {
		f := strings.Split(line, "|")
		if strings.HasPrefix(strings.TrimSpace(line), "#") || len(f) < 5 || !have[strings.ToLower(strings.TrimSpace(f[0]))] {
			add = append(add, line)
		}
	}
	return strings.TrimRight(cur, "\n") + "\n" + strings.Join(add, "\n")
}

// webPairedCatalog (2.1.16): Settings > Two-person animations: put in the GTA VI 1.0.2.1 catalog (replace the list,
// or add what's missing to yours).
func webPairedCatalog(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/fw/pairedanims/catalog", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Replace bool `json:"replace"`
		}
		_ = readJSON(r, &in)
		updateConfig(func(c *Config) {
			if in.Replace || strings.TrimSpace(c.PairedAnims) == "" {
				c.PairedAnims = defaultPairedAnims
			} else {
				c.PairedAnims = mergePairedCatalog(c.PairedAnims)
			}
		})
		paMu.Lock()
		paAsked = time.Time{} // the game is asked again which dictionaries it has
		paMu.Unlock()
		ok(w, map[string]any{"paired_anims": C().PairedAnims, "count": len(pairedAnims())})
	})
}

// pairedAgeOK: "" when this person may take part in a two-person animation, else why not. Anyone known to be
// under 18 is refused here already; the plugin checks both bodies right before it plays (adults only, fails closed).
func pairedAgeOK(id string) string {
	if id == "" || id == "player" {
		return ""
	}
	n := getNPC(id)
	if n == nil {
		return "nobody known"
	}
	if n.Age > 0 && n.Age < 18 || n.Quick != nil && n.Quick.Age > 0 && n.Quick.Age < 18 || ageOf(*n) < 18 {
		return "adults only"
	}
	return ""
}

// offerPaired puts the animations this game has into what the AI reads about the two actions. The actions in
// use are the registry's own copies (made from the actions\*.yaml files), so changing actionDefs alone never reached
// a prompt: the AI read "which one (the list in the description)", no list, and nearly always said "kiss".
func offerPaired(names string) {
	if names == "" {
		return
	}
	one := pairedOffer(names)
	params := map[string]string{
		"PairedAnimWithPlayer": fmt.Sprintf(`{"anim": %q}`, one+danceOffer()),
		"PairedAnimWithPerson": fmt.Sprintf(`{"anim": %q, "target": "who, someone right next to you (not the player)"}`, one),
	}
	regMu.Lock()
	defer regMu.Unlock()
	for _, d := range actionDefs {
		if p := params[d.Name]; p != "" {
			d.Params = p
		}
	}
	for name, p := range params {
		if d := registry[strings.ToLower(name)]; d != nil && d.Params != p {
			c := *d // a copy: a prompt being written may hold the old one
			c.Params = p
			registry[strings.ToLower(name)] = &c
		}
	}
}

// pairedFailed: the animation didn't play. runAction then says so instead of noting it as done (which told the
// AI it had happened, and held the same animation back for 45 s).
func pairedFailed(prm map[string]string, why string) string {
	if prm != nil {
		prm["_failed"] = why
	}
	docWrite("paired", "not played: "+why)
	return ""
}

var (
	beatRe     = regexp.MustCompile(`\*[^*]+\*`)
	kissRe     = regexp.MustCompile(`(?i)\b(kiss(es|ed|ing|in)?|smooch(es|ing)?|mak(e|es|ing|in)'? out)\b`)
	deepKissRe = regexp.MustCompile(`(?i)\b(deep(ly)?|passionate(ly)?|slow(ly)?|hard|french|tongue)\b`)
	longKissRe = regexp.MustCompile(`(?i)\b(long(er)?|don'?t stop|keeps? (on )?kissin?g?|mak(e|es|ing|in)'? out)\b`)
	hugRe      = regexp.MustCompile(`(?i)\b(hug(s|ged|ging|gin)?|embrac(e|es|ed|ing))\b`)
	beatNoRe   = regexp.MustCompile(`(?i)\b(no|not|never|almost|nearly|instead|stops|blows?|blowin|blowing|push(es)?|shoves?|dodges?|ducks?|avoids?|refuses?|turns (her|his|their) (head|face|cheek)|leans away|steps (back|away)|\w+n't)\b`)
)

// pairedFromLine: the player's line kisses or hugs them (or asks for it) and their own *beat* does it too, but
// they wrote no ACTION line: the animation that fits, "" if none. Both have to say it: a turned-down one stays words.
func pairedFromLine(player, reply string) string {
	beats := strings.Join(beatRe.FindAllString(reply, -1), " ")
	if beats == "" || beatNoRe.MatchString(beats) {
		return ""
	}
	both := player + " " + beats
	switch {
	case kissRe.MatchString(player) && kissRe.MatchString(beats):
		if strings.Contains(strings.ToLower(both), "cheek") {
			return "kiss on the cheek"
		}
		if longKissRe.MatchString(both) {
			return "long kiss"
		}
		if deepKissRe.MatchString(both) {
			return "passionate kiss"
		}
		return "kiss"
	case hugRe.MatchString(player) && hugRe.MatchString(beats):
		return "hug"
	}
	return ""
}

// kissFaces: the kissing faces that go with this animation: 2 a deep kiss (the lips open and close while they
// touch), 1 a soft one (eyes shut, lips puckered), 0 none (a hug; a kiss on the cheek, where only one of them kisses).
func kissFaces(name string) int {
	name = strings.ToLower(name)
	switch {
	case !strings.Contains(name, "kiss") || strings.Contains(name, "cheek"):
		return 0
	case name == "kiss":
		return 1
	}
	return 2
}
