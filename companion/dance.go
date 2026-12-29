package main

// The game's own dances for two (Lucia and Jason), in the Companion menu under Anims > Fun > Dance. All of them go on until the
// player moves. They begin with the step each of them has alone, and the plugin takes it from there: the step over and over, a
// couple dance now and then, or the close hold (plugin/src/dance.h). They are a table of their own, not lines of the
// paired-animation list: a list saved in Settings would never get them. A = the partner (Lucia's half), B = the player (Jason's).
// A choice with more than one takes the next each time.
//
// The names say what is seen in the game (every part of each), not the music the files are filed under:
//   twirl:    a bouncy step face to face; he draws her in, turns her under his arm, she drops low and comes back up
//   show off: a loose step apart; she comes up to him and dances for him: arms in the air, low, facing him or with her back to him
//   embrace:  he nods along, she sways; then an embrace, each time another: from behind after a spin, round his neck, by the waist
//   slow:     a short step, then held close face to face, her arms round his neck or hands on his chest
//
// The AI can start one too, with the player only: it is offered them by name with what each is (danceOffer).

import (
	"strings"
	"sync"
)

// danceKind: one choice of the menu: its key (the menu's), its name (in the offer, the memories and the log) and what it is.
type danceKind struct{ key, name, offer string }

var danceKinds = []danceKind{
	{"dance twirl", "twirl dance", "lively and playful: they turn you under their arm and you drop low"},
	{"dance show off", "show-off dance", "loose, a step apart, and you show off your moves for them"},
	{"dance embrace", "swaying dance", "swaying together with an embrace now and then, only for a couple"},
	{"dance slow", "slow dance", "held close, face to face, only for a couple"},
}

// danceOffer: the dances for what the AI reads about PairedAnimWithPlayer. Only with the player: a dance goes on until the player moves.
func danceOffer() string {
	var l []string
	for _, k := range danceKinds {
		l = append(l, k.name+" = "+k.offer)
	}
	return "; or a dance with the player, when one of you asks and the other wants to (it goes on until the player moves): " + strings.Join(l, ", ")
}

// danceKey: which of the menu's choices this name means: its own key or name, or the AI's words for it ("slow dancing"). "" = none
// of them; a word alone ("dance", "slow") is not enough.
func danceKey(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, k := range danceKinds {
		if name == k.key || name == k.name {
			return k.key
		}
	}
	if strings.Contains(name, "sexy") || !strings.Contains(name, "danc") {
		return ""
	}
	for _, w := range [][2]string{{"slow", "dance slow"}, {"close", "dance slow"}, {"twirl", "dance twirl"}, {"show off", "dance show off"}, {"show-off", "dance show off"},
		{"sway", "dance embrace"}, {"embrac", "dance embrace"}} {
		if strings.Contains(name, w[0]) {
			return w[1]
		}
	}
	return ""
}

type coupleDance struct {
	genre string
	fwd   float64 // how far apart they do the step
	set   int     // its number in the plugin (kDanceSets, from 1); the distance is the same there
}

var coupleDances = map[string][]coupleDance{
	"dance twirl":    {{"edm", 0.99, 1}},
	"dance show off": {{"hiphop", 1.38, 2}, {"rock", 1.40, 4}},
	"dance embrace":  {{"rock", 0.95, 3}},
	"dance slow":     {{"edm", 0.67, 5}, {"rock", 0.85, 6}, {"edm", 0.55, 7}, {"rock", 0.69, 8}},
}

var (
	danceMu   sync.Mutex
	danceTurn = map[string]int{}
)

// anim: the step's first part, his and hers. The plugin plays what follows.
func (d coupleDance) anim(name string) pairedAnim {
	const his, hers = "gameplay@locomotion@male_character@jason@special@dance@", "gameplay@locomotion@female_character@lucia@special@dance@"
	a := pairedAnim{Name: name, Fwd: d.fwd, Hdg: 180, Dance: d.set,
		DictA: hers + d.genre + "@solo@standing@idle@stance_neutral@oneshot", ClipA: "idle_oneshot_a_lf",
		DictB: his + d.genre + "@solo@standing@idle@stance_neutral@oneshot", ClipB: "idle_oneshot_a_lf"}
	if d.genre == "rock" {
		a.DictA, a.ClipA = hers+"rock@paired@standing@idle@stance_neutral", "idle"
		a.DictB, a.ClipB = his+"rock@solo@headbobbing@standing@idle@stance_neutral", "idle_highvibe"
	}
	return a
}

// danceHave: the game has the steps of this dance (for the menu: it doesn't take the next turn).
func danceHave(key string) bool {
	l := coupleDances[key]
	if len(l) == 0 {
		return false
	}
	a := l[0].anim("")
	paMu.Lock()
	defer paMu.Unlock()
	return paHave[animHash(a.DictA)] && paHave[animHash(a.DictB)]
}

// nextDance: the dance whose turn it is, for one of the menu's names or the AI's words for it; ok is false for any other name.
func nextDance(name string) (pairedAnim, bool) {
	key := danceKey(name)
	l := coupleDances[key]
	if len(l) == 0 {
		return pairedAnim{}, false
	}
	danceMu.Lock()
	i := danceTurn[key]
	danceTurn[key] = i + 1
	danceMu.Unlock()
	for _, k := range danceKinds {
		if k.key == key {
			name = k.name
		}
	}
	return l[i%len(l)].anim(name), true
}
