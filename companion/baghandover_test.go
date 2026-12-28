package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestIsBagWord(t *testing.T) {
	for s, want := range map[string]bool{"bag": true, "my bag": true, "Stash Bag": true, "the duffel with the cash": true, "backpack": true,
		"bag of weed": false, "Coke Baggie": false, "sunglasses": false, "Kozlov KZ-59": false, "bag of chips": false, "": false, "my": false} {
		if got := isBagWord(s); got != want {
			t.Errorf("isBagWord(%q) = %v, want %v", s, got, want)
		}
	}
}

func bagPerson(t *testing.T, id string) NPC {
	t.Helper()
	realNames(t) // read once for all tests: before the folder changes
	old := baseDir
	baseDir = t.TempDir()
	bagMu.Lock()
	bagsHeld = nil
	bagMu.Unlock()
	t.Cleanup(func() {
		baseDir = old
		bagMu.Lock()
		bagsHeld = nil
		bagMu.Unlock()
	})
	return menuPerson(t, id)
}

// The plugin's answers, from the first hand-over to the bag back with all that was in it: forgotten only then.
func TestHeldBag(t *testing.T) {
	id := "ab00000000000000000000000000ba01"
	n := bagPerson(t, id)
	before := len(C().PlayerItems)
	reply := func(rest string) { onBagReply([]byte(`{"t":"bag","id":"` + id + `",` + rest + `}`)) }
	fill := func(ok string) { onBagFill([]byte(`{"t":"bagfill","id":"` + id + `","ok":` + ok + `}`)) }
	reply(`"dir":"take","ok":false,"why":"the player carries no bag"`)
	if holdsBag(n) || len(npcSnapshot(id).Items) != 0 {
		t.Fatal("refused, and noted all the same")
	}
	reply(`"dir":"take","ok":true,"why":"","items":[{"h":"961ede90","q":2},{"h":"c4068de5","q":1}]`)
	bagMu.Lock()
	bagsHeld = nil // ViceNet.exe started again: read from the disk
	bagMu.Unlock()
	b, _ := bagRecord(n.Key)
	if !holdsBag(n) || len(b.Things) != 2 || b.Things[0] != (bagThing{"961ede90", 2}) || hasItem(npcSnapshot(id).Items, bagItemName) < 0 {
		t.Fatalf("%+v, items %v", b, npcSnapshot(id).Items)
	}
	fill("true") // an old answer: nothing came back
	if !holdsBag(n) {
		t.Fatal("forgotten while they hold it")
	}
	reply(`"dir":"give","ok":true,"why":""`)
	if holdsBag(n) || len(npcSnapshot(id).Items) != 0 || len(C().PlayerItems) != before+1 {
		t.Fatalf("handed back: theirs %v, the player's %v", npcSnapshot(id).Items, C().PlayerItems)
	}
	fill("false")
	if b, ok := bagRecord(n.Key); !ok || len(b.Things) != 2 {
		t.Fatal("what was missing is forgotten")
	}
	fill("true")
	if _, ok := bagRecord(n.Key); ok {
		t.Fatal("kept for good")
	}
	if b, err := os.ReadFile(bagsFile()); err != nil || strings.Contains(string(b), "961ede90") {
		t.Fatal(err, string(b))
	}
	updateConfig(func(c *Config) { c.PlayerItems = c.PlayerItems[:before] })
}

// A bag that is only a word on someone's list is not the player's: none is put on their back for it.
func TestBagInWordsOnly(t *testing.T) {
	id := "ab00000000000000000000000000ba02"
	n := bagPerson(t, id)
	withNPC(id, func(n *NPC) { n.Items = []string{"gym bag"} })
	if holdsBag(n) {
		t.Fatal("a word is not a bag")
	}
}

func TestBagSays(t *testing.T) {
	bagThingName("") // the table is read once; the test sets its own
	old := bagNames
	defer func() { bagNames = old }()
	bagNames = map[string]string{}
	if a, b, c := bagSays(nil), bagSays([]bagThing{{"961ede90", 1}}), bagSays([]bagThing{{"961ede90", 2}, {"c4068de5", 3}}); a != "it is empty" || b != "1 thing in it" || c != "5 things in it" {
		t.Error(a, b, c)
	}
	// with names: what is in it; one thing without a name and it's the count again
	bagNames = map[string]string{"961ede90": "Jewelry", "c4068de5": "Half Brick Cocaine"}
	if a, b := bagSays([]bagThing{{"961ede90", 2}, {"C4068DE5", 3}}), bagSays([]bagThing{{"961ede90", 2}, {"0badf00d", 1}}); a != "2 Jewelry, 3 Half Brick Cocaine" || b != "3 things in it" {
		t.Error(a, "|", b)
	}
	for why, want := range map[string]string{"the player carries no bag": "You carry no bag to give", "they carry no bag": "Dana carries no bag",
		"the player already carries something": "You already carry something", "they already carry something": "Dana already carries something",
		"too far apart to hand it over": "Dana is too far away", "the game says it can't be done now": "The game doesn't allow handing that over right now"} {
		if s := menuWhy("Dana", why); s != want {
			t.Errorf("%q: %q", why, s)
		}
	}
}

// The shipped item table names, in the game's English, what is commonly found in a bag.
func TestBagThingNamesFromTable(t *testing.T) {
	old, oldNames := baseDir, bagNames
	defer func() { baseDir = old; bagNames = oldNames; bagNamesOnce = sync.Once{} }()
	baseDir, _ = filepath.Abs("..")
	bagNamesOnce = sync.Once{}
	for h, want := range map[string]string{"961ede90": "Jewelry", "f0c21b48": "Precious Jewelry", "8f07f1c7": "Imitation Jewelry",
		"c4068de5": "Half Brick Cocaine", "befb879f": "Weed", "446b2ffd": "Crystal", "2344ad8c": "Purple Drank"} {
		if got := bagThingName(h); got != want {
			t.Errorf("%s: %q, want %q", h, got, want)
		}
	}
	if got := bagSays([]bagThing{{"BEFB879F", 2}, {"2344ad8c", 1}}); got != "2 Weed, 1 Purple Drank" {
		t.Error(got)
	}
}
