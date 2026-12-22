package main

import (
	"os"
	"strings"
	"testing"
)

func TestGunParts(t *testing.T) {
	oldBase := baseDir
	baseDir = t.TempDir()
	partsMu.Lock()
	partsDir = ""
	partsMu.Unlock()
	defer func() { baseDir = oldBase; partsMu.Lock(); partsDir = ""; partsMu.Unlock() }()

	name := func(want string) string { // the slot.hash of a part, found by its name
		for h, n := range partsNames() {
			if n == want {
				const x = "0123456789abcdef"
				s := ""
				for i := 28; i >= 0; i -= 4 {
					s += string(x[(h>>i)&15])
				}
				return "00000014." + s
			}
		}
		t.Fatal("no part named " + want)
		return ""
	}
	sup, frame, tung := name("Aftermath Suppressor"), name("Tactical frame"), name("tungsten metal")
	unknown := "00000014.00000001"
	list := strings.Join([]string{unknown, sup, frame, tung}, ",")
	if got := partsText(list); got != "Aftermath Suppressor, Tactical frame, tungsten metal" {
		t.Fatal(got)
	}
	if !validParts(list) || validParts("") || validParts("1|x") || validParts(list+",") || validParts("00000014.0000000G") {
		t.Fatal("only the plugin's own format goes back to the game")
	}

	loadRuntimeData()
	var gun uint32
	for h, n := range rtWeapons {
		if n == "Duke 1922" {
			gun = h
		}
	}
	if gun == 0 {
		gun = 63701876
		rtWeapons[gun] = "Duke 1922"
		defer delete(rtWeapons, gun)
	}
	setParts("k", gun, gunParts{Want: list})
	if s := partsFacts("k", "Duke 1922"); s != "" {
		t.Fatal("nothing is claimed before the game says it's on: " + s)
	}
	setParts("k", gun, gunParts{Want: list, Have: unknown + "," + sup})
	if s := partsFacts("k", "a knife, Duke 1922"); s != " On your Duke 1922: Aftermath Suppressor. With the suppressor its shots are quiet." {
		t.Fatal(s)
	}
	if s := itemsWithParts(NPC{Key: "k", Items: []string{"phone", "Duke 1922"}}); s != "phone, Duke 1922 (fitted on it, as you can see: Aftermath Suppressor. With the suppressor its shots are quiet)" {
		t.Fatal(s)
	}
	if w, g := partsMatch(partsFor("k", gun)); w != 4 || g != 2 {
		t.Fatal(w, g)
	}
	partsMu.Lock()
	partsDir = "" // read again from the file
	partsMu.Unlock()
	if partsFor("k", gun).Want != list {
		t.Fatal("not kept in given_parts.json")
	}
	if partsFacts("k", "a knife") != "" {
		t.Fatal("a gun they don't have any more")
	}
	forgetAllParts("k")
	if b, _ := os.ReadFile(partsFile()); strings.Contains(string(b), "Want") || partsFor("k", gun).Want != "" {
		t.Fatal("not forgotten")
	}
}

func TestGunPartsReply(t *testing.T) {
	oldBase := baseDir
	baseDir = t.TempDir()
	partsMu.Lock()
	partsDir = ""
	partsMu.Unlock()
	npcMu.Lock()
	npcs["gunparts-test"] = &NPC{ID: "gunparts-test", Key: "gunparts-test", Name: "Kev"}
	npcMu.Unlock()
	defer func() {
		npcMu.Lock()
		delete(npcs, "gunparts-test")
		npcMu.Unlock()
		baseDir = oldBase
		partsMu.Lock()
		partsDir = ""
		partsMu.Unlock()
	}()
	var sup string
	for h, n := range partsNames() {
		if n == "Aftermath Suppressor" {
			sup = "00000014." + strings.ToLower(hex32(h))
		}
	}
	setParts("gunparts-test", 5, gunParts{Want: sup})
	addMemory("gunparts-test", gunMemory("the gun"))
	onGunParts([]byte(`{"t":"gunparts","id":"gunparts-test","hash":5,"parts":"` + sup + `","why":""}`))
	onGunParts([]byte(`{"t":"gunparts","id":"gunparts-test","hash":5,"parts":"` + sup + `","why":""}`))
	m := npcSnapshot("gunparts-test").Memories
	if len(m) != 1 || strings.Count(m[0], "It came with: Aftermath Suppressor.") != 1 {
		t.Fatal(m)
	}
	onGunParts([]byte(`{"t":"gunparts","id":"gunparts-test","hash":5,"parts":"","why":"a fault"}`))
	if partsFor("gunparts-test", 5).Have != "" {
		t.Fatal("what isn't on the gun any more isn't claimed")
	}
}

func hex32(h uint32) string {
	const x = "0123456789abcdef"
	s := ""
	for i := 28; i >= 0; i -= 4 {
		s += string(x[(h>>i)&15])
	}
	return s
}

func TestGunTaken(t *testing.T) {
	loadRuntimeData()
	rtWeapons[5] = "Test Kozlov"
	defer delete(rtWeapons, 5)
	npcMu.Lock()
	npcs["taken-test"] = &NPC{ID: "taken-test", Key: "taken-test", Name: "Kev", Items: []string{"Test Kozlov"}}
	npcMu.Unlock()
	defer func() { npcMu.Lock(); delete(npcs, "taken-test"); npcMu.Unlock() }()
	pendingWeapon("taken-test", "player", "Test Kozlov")
	gunTaken("taken-test", 5, false, "full")
	n := npcSnapshot("taken-test")
	if len(n.Items) != 1 || len(n.Memories) != 1 || !strings.Contains(n.Memories[0], "still have it on you") {
		t.Fatal("not taken: they keep it and know it", n.Items, n.Memories)
	}
	_, _ = metaSet("taken-test", weaponGameField, "Other Gun 8, Test Kozlov", true)
	_, _ = metaSet("taken-test", weaponField, "Test Kozlov", true)
	pendingWeapon("taken-test", "player", "Test Kozlov")
	gunTaken("taken-test", 5, true, "")
	if g, _ := metaGet("taken-test", weaponGameField); g != "Other Gun 8" || weaponOf("taken-test") != "" {
		t.Fatal("still on their record", g, weaponOf("taken-test"))
	}
	if n = npcSnapshot("taken-test"); len(n.Items) != 0 {
		t.Fatal("taken: it isn't theirs any more", n.Items)
	}
}

func TestSoundsLikeGun(t *testing.T) {
	const koz, duke = "Kozlov KZ-59", "Duke 1922"
	for _, s := range []string{"Kazlov KZ-59", "Kazlov", "kozlof", "the Kaz", "Koz", "KZ59", "kz-59 rifle", "Kozlov"} {
		if !soundsLikeGun(s, koz) {
			t.Fatal("not recognised: " + s)
		}
	}
	for _, s := range []string{"sunglasses", "keys", "kit", "a cold beer", "cash", "", "protein bar", "weed", "Duke 1922", "59"} {
		if soundsLikeGun(s, koz) {
			t.Fatal("not a Kozlov: " + s)
		}
	}
	if !soundsLikeGun("my 1922", duke) || !soundsLikeGun("dukee", "Dukes 12") || soundsLikeGun("Kazlov", duke) || soundsLikeGun("anything", "") {
		t.Fatal("Duke")
	}
}

func TestGunTheyHave(t *testing.T) {
	loadRuntimeData()
	rtWeapons[5], rtWeapons[6] = "Testkov KT-59", "Other Gun 8"
	defer func() { delete(rtWeapons, 5); delete(rtWeapons, 6) }()
	npcMu.Lock()
	npcs["have-test"] = &NPC{ID: "have-test", Key: "have-test", Name: "Kev"}
	npcMu.Unlock()
	defer func() { npcMu.Lock(); delete(npcs, "have-test"); npcMu.Unlock() }()
	_, _ = metaSet("have-test", weaponGameField, "Other Gun 8, Testkov KT-59", true)
	n := npcSnapshot("have-test")
	if gunTheyHave(n, "Tastkov") != 5 || gunToHand(n, "the kt-59") != "5" || gunTheyHave(n, "sunglasses") != 0 {
		t.Fatal(gunTheyHave(n, "Tastkov"), gunToHand(n, "the kt-59"))
	}
}
