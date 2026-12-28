package main

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every choice of the menu begins with the step, his and hers, and names a dance that goes on; the choices with more than one take turns.
func TestCoupleDances(t *testing.T) {
	used := map[int]bool{}
	for _, x := range menuAnims[menuDance] {
		l := coupleDances[x[1]]
		if len(l) == 0 {
			t.Fatalf("%s: nothing", x[0])
		}
		first, _ := findPaired(x[1])
		for i := 0; i < len(l); i++ {
			a := first
			if i > 0 {
				a, _ = findPaired(strings.ToUpper(x[1]))
			}
			if used[a.Dance] || a.Dance < 1 || a.Loop || a.Ms != 0 || !strings.Contains(a.DictA, "@lucia@") || !strings.Contains(a.DictB, "@jason@") ||
				strings.Contains(a.DictA+a.DictB, "relationship") || strings.Contains(a.DictA+a.DictB, "sexy") {
				t.Errorf("%s: %+v", x[0], a)
			}
			used[a.Dance] = true
		}
		if again, _ := findPaired(x[1]); again != first {
			t.Errorf("%s: not from the start again", x[0])
		}
	}
	if len(used) != 8 {
		t.Errorf("%d of the plugin's 8 dances", len(used))
	}
	for _, d := range coupleDances["dance slow"] { // never the one danced back to front
		if d.genre == "hiphop" {
			t.Error("hip-hop in the close hold")
		}
	}
}

// The plugin's table says the same distance for each number: the first part and the second would be apart otherwise.
func TestDanceDistances(t *testing.T) {
	src, err := os.ReadFile("../plugin/src/dance.h")
	if err != nil {
		t.Fatal(err)
	}
	_, tab, _ := strings.Cut(string(src), "kDanceSets[] = {")
	tab, _, _ = strings.Cut(tab, "};")
	rows := regexp.MustCompile(`VN_N\(kStep(\w+)\), .*?, ([\d.]+)f, (\d)\}`).FindAllStringSubmatch(tab, -1)
	if len(rows) != 8 {
		t.Fatalf("%d rows", len(rows))
	}
	for name, l := range coupleDances {
		for _, d := range l {
			r := rows[d.set-1]
			fwd, _ := strconv.ParseFloat(r[2], 64)
			if fwd != d.fwd || !strings.HasPrefix(d.genre, strings.ToLower(r[1])) || (r[3] != "0") != (name == "dance slow") {
				t.Errorf("%s %d: %v, the plugin has %v", name, d.set, d, r[1:])
			}
		}
	}
}

// Other names never become a couple dance, and it is no kiss: no kissing faces, no fitted heights.
func TestCoupleDanceNames(t *testing.T) {
	for _, n := range []string{"", "dance", "kiss", "dancing_sexy", "electronic", "dance rock", "slow", "long hug", "embrace", "twirl", "slow sexy dance"} {
		if a, ok := nextDance(n); ok {
			t.Errorf("%q gave %+v", n, a)
		}
	}
	a, _ := nextDance("dance embrace")
	if fit, _, _ := kissFit(a); fit != 0 || kissFaces(a.Name) != 0 {
		t.Error("treated as a kiss")
	}
	for say, want := range map[string]string{"Slow Dance": "slow dance", "slow dancing": "slow dance", "dance close": "slow dance", "twirl dance": "twirl dance",
		"dance show off": "show-off dance", "show off dance": "show-off dance", "swaying dance": "swaying dance", "dance with an embrace": "swaying dance"} {
		if a, ok := nextDance(say); !ok || a.Name != want {
			t.Errorf("%q gave %q, want %q", say, a.Name, want)
		}
	}
	if a, ok := findListed("slow dance"); ok && a.Dance != 0 {
		t.Error("a dance for two who aren't the player:", a)
	}
}

// The page of dances: in Fun when the game has them, with its own Back; asking for one doesn't take a turn.
func TestDanceMenuPage(t *testing.T) {
	all := func(string) bool { return true }
	if got := strings.Join(menuPage("Fun", true, false, all), ","); got != "Celebrate,Play Around,Playful Touch,Dance,Back" {
		t.Error(got)
	}
	if got := strings.Join(menuPage(menuDance, true, false, all), ","); got != "Twirl and Drop,Show Off,Sway and Embrace,Slow Dance,Back" {
		t.Error(got)
	}
	noDance := func(n string) bool { return danceKey(n) == "" }
	if got := strings.Join(menuPage("Fun", true, false, noDance), ","); got != "Celebrate,Play Around,Playful Touch,,Back" {
		t.Error("no dances in the game:", got)
	}
	if menuNext("Fun", menuDance) != menuDance || menuNext(menuDance, menuBack) != "Fun" || menuNext("Fun", menuBack) != menuAnim {
		t.Error("pages")
	}
	if menuPicked(menuDance, "Slow Dance") != "dance slow" || menuPicked("Fun", menuDance) != "" {
		t.Error("picks")
	}
	danceMu.Lock()
	before := danceTurn["dance slow"]
	danceMu.Unlock()
	menuAnimation("dance slow")
	danceMu.Lock()
	after := danceTurn["dance slow"]
	danceMu.Unlock()
	if before != after {
		t.Error("looking takes a turn")
	}
	for _, x := range menuAnims[menuDance] {
		if menuAskFor(x[1]) == nil {
			t.Errorf("%s: nothing to ask somebody who isn't a companion", x[0])
		}
	}
}

// Every choice of the menu is one the AI is offered with the player, and never for two who aren't the player.
func TestDancesOffered(t *testing.T) {
	regMu.Lock()
	keep, params := map[string]*ActionDef{}, map[*ActionDef]string{}
	for _, k := range []string{"pairedanimwithplayer", "pairedanimwithperson"} {
		keep[k] = registry[k]
		for _, d := range actionDefs {
			if strings.EqualFold(d.Name, k) {
				params[d] = d.Params // offerPaired changes these too, and the docs are made from them
				c := *d
				registry[k] = &c
			}
		}
	}
	regMu.Unlock()
	t.Cleanup(func() {
		regMu.Lock()
		defer regMu.Unlock()
		for d, p := range params {
			d.Params = p
		}
		for k, d := range keep {
			if d == nil {
				delete(registry, k)
			} else {
				registry[k] = d
			}
		}
	})
	offerPaired("hug, kiss, dance")
	you, other := actionByName("PairedAnimWithPlayer").Params, actionByName("PairedAnimWithPerson").Params
	if len(danceKinds) != len(menuAnims[menuDance]) {
		t.Errorf("%d kinds, %d on the menu", len(danceKinds), len(menuAnims[menuDance]))
	}
	for i, x := range menuAnims[menuDance] {
		k := danceKinds[i]
		if a, ok := nextDance(k.name); k.key != x[1] || !ok || a.Name != k.name || !strings.Contains(you, k.name+" = ") {
			t.Errorf("%s: %+v", x[0], k)
		}
		if strings.Contains(other, k.name) {
			t.Errorf("%s offered for two who aren't the player", k.name)
		}
		if couple := k.key == "dance slow" || k.key == "dance embrace"; couple != strings.Contains(k.offer, "only for a couple") {
			t.Errorf("%s: %s", k.name, k.offer)
		}
	}
}
