package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Every page leads somewhere, holds at most five buttons, fits the plugin's limits, and every animation in it exists.
func TestCompanionMenuPages(t *testing.T) {
	have := map[string]bool{}
	for _, a := range pairedList(defaultPairedAnims) {
		have[a.Name] = true
	}
	for k := range coupleDances { // dance.go: a table of their own
		have[k] = true
	}
	all := func(string) bool { return true }
	seen, played := map[string]bool{}, 0
	var walk func(page string)
	walk = func(page string) {
		if seen[page] {
			return
		}
		seen[page] = true
		l := menuPage(page, true, false, all)
		if len(l) != 5 || len(page) > 23 {
			t.Fatalf("page %q: %v", page, l)
		}
		for _, o := range l {
			if len(o) > 39 {
				t.Errorf("%q is too long", o)
			}
			if next := menuNext(page, o); next != "" {
				walk(next)
			} else if o != "" && menuAnims[page] != nil {
				if a := menuPicked(page, o); !have[a] {
					t.Errorf("%s / %s plays %q, which isn't in the list", page, o, a)
				}
				played++
			}
		}
	}
	walk(menuNext("", "Companion"))
	walk(menuNext("", menuOthers))
	if len(seen) != 15 || played != 18 { // with the page of dances; (2.5.3) Orders (4 pages) and Social
		t.Errorf("%d pages, %d animations", len(seen), played)
	}
	if got := strings.Join(menuPage("Companion", true, false, all), ","); got != "Give Item,Give...,Take...,Orders,Social..." {
		t.Error(got)
	}
	if got := strings.Join(menuPage(menuSocial, true, false, all), ","); got != "Handhold,Animations,,,Back" {
		t.Error(got)
	}
	if menuPage(menuSocial, true, true, all)[0] != "Let Go" {
		t.Error("no way to let go")
	}
	for page, want := range map[string]string{
		menuOrders:     "Activities...,Vehicles,Driving,Come Back to Me,Back", // (2.5.8) Activities... in place of Loot & Bags
		menuActivities: "Mingle,Sandbox,Make a Plan,Invite Friend,Back",
		menuVehicles:   "Bring My Car,Order My Car,Car to Sell,,Back",
		menuDriving:    "Follow Me by Car,Take the Wheel,,,Back",
	} {
		if got := strings.Join(menuPage(page, true, false, all), ","); got != want {
			t.Errorf("%s: %s", page, got)
		}
		if got := strings.Join(menuPage(page, false, false, all), ","); got != want {
			t.Errorf("%s in a fight / not an adult: %s", page, got) // orders aren't paired animations
		}
	}
	if menuNext(menuSocial, menuAnimations) != menuAnim || menuNext(menuSocial, menuBack) != menuTop || menuNext(menuActivities, menuBack) != menuOrders || menuNext(menuOrders, menuActivities) != menuActivities ||
		menuNext(menuOrders, menuBack) != menuTop || menuNext(menuOrders, "Come Back to Me") != "" || menuOrderOf(menuOrders, "Come Back to Me") != OrderComeBack ||
		menuOrderOf(menuVehicles, "Car to Sell") != OrderSellCar || menuOrderOf(menuDriving, "Bring My Car") != "" {
		t.Error("the Orders and Social pages lead the wrong way")
	}
	if strings.Join(menuPage("Give...", false, false, all), ",") != "Give Weapon,Give Bag,,,Back" || strings.Join(menuPage("Take...", false, false, all), ",") != "Take Weapon,Take Bag,,,Back" {
		t.Error("the weapon and the bag, in a fight too")
	}
	if menuNext(menuTake, "Back") != menuTakes || menuNext(menuGive, "Back") != menuGives || menuNext(menuGives, "Back") != menuTop || menuNext(menuGives, "Give Bag") != "" || menuNext(menuTake, "Klose K17 MCD") != "" {
		t.Error("Back leads to the page before, a gun is something to do")
	}
	// only what this game has
	kiss := func(a string) bool { return a == "kiss" }
	if got := strings.Join(menuPage("Anims", true, false, kiss), ","); got != "Kisses,,,,Back" {
		t.Error(got)
	}
}

// Nobody who isn't an adult gets hands or animations, on any page (a fight asks the same way).
func TestCompanionMenuAdultsOnly(t *testing.T) {
	all := func(string) bool { return true }
	if got := strings.Join(menuPage("Companion", false, true, all), ","); got != "Give Item,Give...,Take...,Orders" {
		t.Error(got)
	}
	for _, p := range []string{"Anims", "Hugs", "Kisses", "Greetings", "Fun", menuSocial} {
		if l := menuPage(p, false, false, all); l != nil {
			t.Errorf("%s: %v", p, l)
		}
	}
}

func TestCompanionMenuPeople(t *testing.T) {
	s := &Snapshot{Peds: []Ped{{ID: "a", Human: true, Follower: true}, {ID: "b", Human: true, Follower: true, Combat: true},
		{ID: "stranger", Human: true}, {ID: "far", Human: true, Follower: true, X: 30}, {ID: "story", Human: true, Follower: true, PC: 5}}}
	s.Player.Combat = true
	if got := strings.Join(companionMenuPeople(s), ","); got != "a,b" { // in a fight too: the hand-overs
		t.Error(got)
	}
	s.Player.Veh = true // (2.5.7) in a car too: then only what works through a car (menuCarPageFor)
	if got := strings.Join(companionMenuPeople(s), ","); got != "a,b" {
		t.Error("in a car", got)
	}
}

// MANAGE and this menu share a corner and its keys: never both.
func TestCompanionMenuAndManage(t *testing.T) {
	defer companionMenuReset()
	onCompanionMenuUp([]byte(`{"t":"pmenu_on","on":true}`))
	if !companionMenuUp() {
		t.Fatal("not noticed")
	}
	onCompanionMenuUp([]byte(`{"t":"pmenu_on","on":false}`))
	if companionMenuUp() {
		t.Fatal("MANAGE stays away for good")
	}
	onCompanionMenuUp([]byte(`{"t":"pmenu_on","on":true}`))
	companionMenuReset() // the game restarted with the menu up
	if companionMenuUp() {
		t.Fatal("MANAGE stays away after a restart")
	}
}

func TestMenuGuns(t *testing.T) {
	realNames(t)
	const k17, kz, vatra, es9 = "1487329954", "1574299245", "1587996968", "908866430"
	l := parseMenuGuns(k17 + ":1," + kz + ":0")
	if len(l) != 2 || l[0].Name != "Kozlov KZ-59" || l[0].Only || l[1].Name != "Klose K17 MCD" || !l[1].Only {
		t.Fatalf("what can be handed over comes first: %+v", l)
	}
	if got := strings.Join(menuGunsPage(l), "|"); got != "Kozlov KZ-59|Klose K17 MCD|||Back" {
		t.Error(got)
	}
	if l = parseMenuGuns(strings.Join([]string{k17 + ":0", es9 + ":0", kz + ":0", vatra + ":0", kz + ":0"}, ",")); len(l) != 4 {
		t.Errorf("four buttons and Back: %+v", l)
	}
	for _, x := range []string{"", ":", "0:1", "x:0"} {
		if l = parseMenuGuns(x); len(l) != 0 {
			t.Errorf("%q: %+v", x, l)
		}
	}
	if l = parseMenuGuns("5:0,6:0"); len(l) != 2 || l[0].Name == l[1].Name {
		t.Errorf("two buttons with one name: %+v", l)
	}
	cmMu.Lock()
	menuGunsShown[menuTake+"guntest"] = parseMenuGuns(k17 + ":0," + es9 + ":0")
	cmMu.Unlock()
	if g := menuGunPicked("guntest", menuTake, "Klose K17 MCD"); g.Hash != 1487329954 {
		t.Errorf("%+v", g)
	}
	if g := menuGunPicked("guntest", menuGive, "Klose K17 MCD"); g.Hash != 0 {
		t.Errorf("theirs isn't the player's to give: %+v", g)
	}
	for why, want := range map[string]string{
		onlyPistolWhy + ": Klose K17 MCD": "The game doesn't let anyone hand over their only pistol",
		sameGunWhy + ": Klose K17 MCD":    "Dana already carries a Klose K17 MCD",
		sameGunYouWhy + ": Klose K17 MCD": "You already carry a Klose K17 MCD",
		"you have no gun":                 "You have no gun to give",
		"they have no gun":                "Dana has no gun to give you",
	} {
		if s := menuWhy("Dana", why); s != want {
			t.Errorf("%q: %q", why, s)
		}
	}
}

// realNames: weapon and food names from the real files (they're read once for all tests).
func realNames(t *testing.T) {
	t.Helper()
	old := baseDir
	baseDir, _ = filepath.Abs("..")
	loadRuntimeData()
	baseDir = old
	if weaponName(0x5DD5E66D) == "" {
		t.Skip("the runtime data was looked for before this test, and not found")
	}
}

func menuPerson(t *testing.T, id string) NPC {
	t.Helper()
	s := snap(Ped{ID: id, Human: true, Follower: true, HP: 200, X: 1})
	setWorld(s)
	observeNPCs(s)
	withNPC(id, func(n *NPC) { n.Name, n.Items, n.Following = "Gunny", nil, true })
	return npcSnapshot(id)
}

// The game's own hand-over moves the very gun: ViceNet's records follow it, both ways.
func TestGunMoved(t *testing.T) {
	realNames(t)
	const h, other = uint32(0x58A6DAA2), uint32(1587995944)
	const parts = "7e3a4ebe.0eb9aede"
	id := "ab00000000000000000000000000cd02"
	n := menuPerson(t, id)
	key := n.Key
	defer forgetGivenAll(key)
	field := func() string { g, _ := metaGet(key, weaponGameField); x, _ := g.(string); return x }
	mem := func() string { return strings.Join(npcSnapshot(id).Memories, "\n") }

	gunMoved(n, h, true, parts)
	n = npcSnapshot(id)
	if hasItem(n.Items, "Klose K17 MCD") < 0 || len(givenTo(key)) != 1 || hasItem(C().PlayerItems, "Klose K17 MCD") >= 0 {
		t.Fatalf("give: items %v, given %v, player %v", n.Items, givenTo(key), C().PlayerItems)
	}
	if p := partsFor(key, h); field() != "Klose K17 MCD" || p.Have != parts || p.Want != parts || armedPed[key] != id {
		t.Fatalf("give: field %q, parts %+v, armed %q", field(), p, armedPed[key])
	}
	if !strings.Contains(mem(), gunMemory("Klose K17 MCD")) {
		t.Fatalf("give: memories %q", mem())
	}
	gunMoved(n, other, true, "")
	gunMoved(npcSnapshot(id), h, false, parts)
	n = npcSnapshot(id)
	if hasItem(n.Items, "Klose K17 MCD") >= 0 || hasItem(C().PlayerItems, "Klose K17 MCD") < 0 {
		t.Fatalf("take: items %v, player %v", n.Items, C().PlayerItems)
	}
	if l := givenTo(key); len(l) != 1 || l[0] != other || field() != weaponName(other) || partsFor(key, h).Want != "" {
		t.Fatalf("take: given %v, field %q, parts %+v", l, field(), partsFor(key, h))
	}
	if !strings.Contains(mem(), "don't have it on you any more") {
		t.Fatalf("take: memories %q", mem())
	}
}

// What the menu has just moved isn't moved again by the talk about it; another gun still is.
func TestNotHandedTwice(t *testing.T) {
	realNames(t)
	const k17, kz = uint32(0x58A6DAA2), uint32(1574299245)
	key := "handedtest"
	if sameHandover(key, "this gun", true, 0) {
		t.Error("nothing was handed over")
	}
	noteHanded(key, k17, true)
	for _, c := range []struct {
		item   string
		give   bool
		inHand uint32
		want   bool
	}{
		{"Klose K17 MCD", true, 0, true}, {"the gun", true, 0, true}, {"your pistol", true, 0, true},
		{"Klose K17 MCD", true, k17, false}, // another one of the kind, held out
		{"the gun", true, kz, false},        // another one in the hand
		{"Kozlov KZ-59", true, 0, false}, {"sunglasses", true, 0, false}, {"the gun", false, 0, false},
	} {
		if got := sameHandover(key, c.item, c.give, c.inHand); got != c.want {
			t.Errorf("%q give %v, in the hand %x: %v", c.item, c.give, c.inHand, got)
		}
	}
	cmMu.Lock()
	handedLast[key] = handedGun{true, k17, time.Now().Add(-time.Minute)}
	cmMu.Unlock()
	if sameHandover(key, "the gun", true, 0) {
		t.Error("a minute later it is another hand-over")
	}
}

func TestItemMoved(t *testing.T) {
	realNames(t)
	if foodName(0x001C44E7) == "" { // food_and_drink.tsv: list, item, text
		t.Error("the food names aren't read")
	}
	id := "ab00000000000000000000000000cd01"
	n := menuPerson(t, id)
	itemMoved(n, "Hurricane", true)
	if got := npcSnapshot(id).Items; hasItem(got, "Hurricane") < 0 {
		t.Fatalf("given: %v", got)
	}
	itemMoved(n, "Hurricane", false)
	itemMoved(n, "", true) // no name: nothing made up on the list
	if got := npcSnapshot(id).Items; len(got) != 0 {
		t.Fatalf("taken back, unnamed: %v", got)
	}
}

func TestHoldNote(t *testing.T) {
	defer companionMenuReset()
	onHandhold([]byte(`{"t":"handhold","id":"x1","on":true,"why":""}`))
	if len(holdNote("x1")) != 1 || len(holdNote("x2")) != 0 || len(holdNote("")) != 0 {
		t.Fatal("the wrong one knows about the hand")
	}
	onHandhold([]byte(`{"t":"handhold","id":"x1","on":false,"why":"a fight"}`))
	if len(holdNote("x1")) != 0 {
		t.Fatal("still holding")
	}
}

func TestKissFit(t *testing.T) {
	want := map[string][3]int{"kiss": {1, 50, 15}, "passionate kiss": {1, 45, 0}, "long kiss": {1, 45, 0}}
	n := 0
	for _, l := range pairedList(defaultPairedAnims) { // every line of the list: only those three are fitted
		f, g, s := kissFit(l)
		if got := [3]int{f, g, s}; got != want[l.Name] {
			t.Errorf("%s: %v, want %v", l.Name, got, want[l.Name])
		}
		n += f
	}
	if n != 3 {
		t.Fatalf("%d fitted kisses, want 3", n)
	}
}

func TestPairedAlias(t *testing.T) {
	for say, want := range map[string]string{"cheek kiss": "kiss on the cheek", "a long hug": "holding hug", "warm embrace": "hug",
		"embrace": "hug", "cheers": "celebrate", "shake hands": "dap up", "make out": "long kiss", "deep kiss": "passionate kiss", "fist bump": "", "kiss": ""} {
		got := ""
		if l, _ := pairedAlias(say); len(l) > 0 {
			got = l[0]
		}
		if got != want {
			t.Errorf("%q gives %q, want %q", say, got, want)
		}
	}
	if o := pairedOffer("kiss, hug"); o != "one of: kiss, hug (kiss = short and tender: take the one that fits what you say and who they are to you)" {
		t.Error(o)
	}
}

// What goes from hand to hand has a name: the game's food and drink, and the smokes its food list doesn't hold.
func TestHandedThingNames(t *testing.T) {
	loadRuntimeData()
	for h, want := range map[uint32]string{0xA1DE5A95: "Joint", 0x3C9C3511: "Cigarette", 0x12345678: ""} {
		if got := handThingName(h); got != want {
			t.Errorf("%08X: %q, want %q", h, got, want)
		}
	}
	if handThingName(0x5B24B1B1) == "" || foodName(0xA1DE5A95) != "" {
		t.Error("a cocktail has a name, a joint is not eaten")
	}
}
