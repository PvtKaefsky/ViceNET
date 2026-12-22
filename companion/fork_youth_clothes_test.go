package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type youthGame struct {
	mu     sync.Mutex
	worn   map[string][]string
	sets   int
	others []string
	reject string
	fails  int
	refuse string
}

func youthParse(list string) (out []string) {
	for _, r := range strings.Split(list, ",") {
		n, _ := strconv.ParseUint(regexp.MustCompile(`^[0-9A-Fa-f]*`).FindString(r), 16, 64)
		out = append(out, fmt.Sprintf("%08X", uint32(n)))
	}
	return out
}

func (g *youthGame) wearing(id string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.worn[id])
}

func (g *youthGame) answer(cmd string) {
	f := strings.Split(cmd, "\t")
	g.mu.Lock()
	defer g.mu.Unlock()
	switch f[0] {
	case "CLOTHLS":
		b, _ := json.Marshal(map[string]any{"ok": true, "items": g.worn[f[2]]})
		deliverReply(f[1], b)
	case "CLOTHSET":
		g.sets++
		if g.refuse != "" {
			g.worn[f[2]] = slices.DeleteFunc(g.worn[f[2]], func(it string) bool { return slices.Contains(youthParse(f[4]), it[8:]) })
			deliverReply(f[1], []byte(g.refuse))
			g.refuse = ""
			return
		}
		now := slices.DeleteFunc(slices.Clone(g.worn[f[2]]), func(it string) bool { return slices.Contains(youthParse(f[4]), it[8:]) })
		for _, a := range strings.Split(f[3], ",") {
			if a != "-" {
				now = append(now, strings.Repeat("0", 16-len(a))+a)
			}
		}
		bad := []string{}
		if g.fails > 0 {
			now = slices.DeleteFunc(now, func(it string) bool {
				if it[8:] == g.reject {
					bad = append(bad, it[8:])
				}
				return it[8:] == g.reject
			})
			if len(bad) > 0 {
				g.fails--
			}
		}
		g.worn[f[2]] = now
		b, _ := json.Marshal(map[string]any{"ok": true, "bad": bad})
		deliverReply(f[1], b)
	default:
		g.others = append(g.others, cmd)
	}
}

func youthCatalogue(t *testing.T) {
	t.Helper()
	old := baseDir
	baseDir = ".."
	defer func() { baseDir = old }()
	if len(clothingItems()) == 0 {
		t.Fatal("no clothes catalogue")
	}
	cmBuild()
}

func youthPiece(t *testing.T, category, name string) string {
	t.Helper()
	for _, it := range clothingItems() {
		if it.Category == category && strings.Contains(it.Name, name) {
			return "00000000" + it.ID
		}
	}
	t.Fatalf("no %s %q", category, name)
	return ""
}

func youthWorld(t *testing.T, id string, age int, worn map[string][]string) *youthGame {
	t.Helper()
	youthCatalogue(t)
	peds := []Ped{{ID: id, X: 2, Human: true, HP: 200}}
	for k := range worn {
		if k != id && k != strings.Repeat("a", 32) {
			peds = append(peds, Ped{ID: k, X: 3, Human: true, HP: 200})
		}
	}
	old := currentWorld()
	setWorld(snap(peds...))
	npcMu.Lock()
	for _, p := range peds {
		a := 30
		if p.ID == id {
			a = age
		}
		npcs[p.ID] = &NPC{Key: p.ID, ID: p.ID, Name: "Youth" + p.ID[:4], Age: a}
		byEntity[p.ID] = p.ID
	}
	npcMu.Unlock()
	g := &youthGame{worn: worn}
	stop, done := make(chan struct{}), make(chan struct{})
	for len(cmdCh) > 0 {
		<-cmdCh
	}
	go func() {
		defer close(done)
		for {
			select {
			case c := <-cmdCh:
				g.answer(c)
			case <-stop:
				return
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
		npcMu.Lock()
		for _, p := range peds {
			delete(npcs, p.ID)
			delete(byEntity, p.ID)
		}
		npcMu.Unlock()
		setWorld(old)
	})
	return g
}

func Test_RUORD_3_NoUndressingUnder18(t *testing.T) {
	youthCatalogue(t)
	id, other := strings.Repeat("7", 32), strings.Repeat("8", 32)
	shirt, trousers := youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans")
	dress, bare := youthPiece(t, "Dresses", "Dress"), youthPiece(t, "Underwear", "Bikini Bottoms")
	rule := OutfitRule{Name: "Beach and pool", Wear: []string{"swimwear"}, TakeOff: []string{"top", "bottom", "full", "outerwear", "feet", "hat"}}
	wear := func(what string) func() error {
		return func() error { _, err := wearDescribed(id, []string{what}); return err }
	}
	off := func(what string) func() error { return func() error { return changeOutfitItem(id, "", what) } }
	bySelf := func(action string) func() error {
		return func() error {
			prm := map[string]string{"what": "everything"}
			actionByName(action).run(currentWorld(), npcSnapshot(id), prm)
			if prm["_failed"] != errYouthClothes.Error() {
				return errors.New(prm["_failed"])
			}
			return errYouthClothes
		}
	}
	byAdult := func(action string) func() error {
		return func() error {
			prm := map[string]string{"what": "shoes", "who": npcName(id)}
			actionByName(action).run(currentWorld(), npcSnapshot(other), prm)
			if prm["_failed"] != errYouthClothes.Error() {
				return errors.New(prm["_failed"])
			}
			return errYouthClothes
		}
	}
	clothed := map[string]func() error{
		"TakeOffClothes": bySelf("TakeOffClothes"), "RemoveOutfit": bySelf("RemoveOutfit"),
		"TakeOffClothes by an adult": byAdult("TakeOffClothes"), "RemoveOutfit by an adult": byAdult("RemoveOutfit"),
		"CopyOutfit": func() error { return copyOutfit(id, other) }, "a red bikini": wear("a red bikini"), "a black bra": wear("a black bra"),
		"a towel": wear("a towel"), "everything off": func() error { _, err := takeOff(id, "everything"); return err },
		"own pieces from the dashboard": func() error { return clothSet(id, nil, []string{shirt[8:], trousers[8:], dress[8:]}) },
		"pieces in one entry":           func() error { return clothSet(id, nil, []string{shirt[8:] + "," + trousers[8:] + "," + dress[8:]}) },
		"a trailing space":              func() error { return clothSet(id, nil, []string{shirt[8:] + " ", dress[8:] + " "}) },
		"no leading zeros":              func() error { return clothSet(id, nil, []string{strings.TrimLeft(shirt[8:], "0") + ";"}) },
		"two items in one run":          func() error { return clothSet(id, nil, []string{shirt + trousers}) },
		"Beach and pool": func() error {
			p, _ := currentWorld().ped(id)
			if _, ok := matchCloth("swimwear", false, map[string]bool{}); !ok {
				return errors.New("no swimwear")
			}
			dressForPlace(p, npcSnapshot(id), rule, true)
			envMu.Lock()
			defer envMu.Unlock()
			if envOn[id] != rule.Name || envPrev[id] != nil {
				return errors.New("the rule is tried again")
			}
			delete(envOn, id)
			return errYouthClothes
		},
	}
	with := func(m map[string]func() error, name string, f func() error) map[string]func() error {
		out := map[string]func() error{name: f}
		for k, v := range m {
			out[k] = v
		}
		return out
	}
	for _, c := range []struct {
		name string
		worn []string
		do   map[string]func() error
	}{
		{"shirt and trousers", []string{shirt, trousers}, with(clothed, "the shirt off", off("shirt"))},
		{"dress", []string{dress}, with(clothed, "a white t-shirt", wear("a white t-shirt"))},
		{"jeans and no top", []string{trousers}, map[string]func() error{"the jeans off": off("jeans"), "pants": func() error { _, err := takeOff(id, "pants"); return err }}},
	} {
		for _, age := range []int{16, 17} {
			for what, f := range c.do {
				t.Run(c.name+"/"+what, func(t *testing.T) {
					g := youthWorld(t, id, age, map[string][]string{id: c.worn, other: {bare}})
					if err := f(); !errors.Is(err, errYouthClothes) {
						t.Errorf("age %d: %v", age, err)
					}
					if g.sets != 0 || !slices.Equal(g.wearing(id), c.worn) {
						t.Errorf("age %d: %d changes, wearing %v", age, g.sets, g.wearing(id))
					}
				})
			}
		}
	}
}

func Test_RUORD_20_ShirtSwapUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	shirt, jeans := youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans")
	g := youthWorld(t, id, 16, map[string][]string{id: {shirt, jeans}})
	if err := changeOutfitItem(id, "a black t-shirt", "shirt"); err != nil {
		t.Fatal(err)
	}
	if got := g.wearing(id); slices.Contains(got, shirt) || len(got) != 2 {
		t.Fatalf("wearing %v", got)
	}
	time.Sleep(3 * time.Second)
}

func Test_RUORD_3_RejectedPieceUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	shirt, jeans := youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans")
	dress := youthPiece(t, "Dresses", "Dress")
	g := youthWorld(t, id, 16, map[string][]string{id: {shirt, jeans}})
	g.reject, g.fails = dress[8:], 2
	if err := clothSet(id, []string{dress[8:]}, []string{shirt[8:], jeans[8:]}); err != nil {
		t.Fatal(err)
	}
	if got := g.wearing(id); !slices.Equal(got, []string{shirt, jeans}) {
		t.Fatalf("wearing %v", got)
	}
	time.Sleep(3 * time.Second)
}

func Test_RUORD_3_PutBackUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	shirt, jeans := "0000ABCD"+youthPiece(t, "T-shirts & shirts", "T-Shirt")[8:], youthPiece(t, "Pants & jeans", "Jeans")
	tee, cap := "", youthPiece(t, "Hats & caps", "Cap")
	for _, it := range clothingItems() {
		if it.Category == "T-shirts & shirts" && it.ID != shirt[8:] && !youthBare(it) {
			tee = "00000000" + it.ID
		}
	}
	no := `{"ok":false,"why":"dressing didn't finish in time"}`
	bikini := youthPiece(t, "Underwear", "Bikini Bottoms")
	for _, c := range []struct {
		name    string
		add, rm []string
		reject  string
		refuse  string
		want    []string
		sets    int
	}{
		{"an unworn bikini off, the change refused", nil, []string{bikini[8:]}, "", no, []string{shirt, jeans}, 1},
		{"an unworn bikini off, the jeans refused", nil, []string{bikini[8:]}, jeans[8:], "", []string{shirt, jeans}, 2},
		{"a cap on, the jeans refused", []string{cap}, nil, jeans[8:], "", []string{shirt, cap, jeans}, 2},
		{"a shirt swap, the jeans refused", []string{tee}, []string{shirt[8:]}, jeans[8:], "", []string{tee, jeans}, 2},
		{"a shirt swap, an unreadable answer", []string{tee}, []string{shirt[8:]}, "", "{", []string{jeans, shirt}, 2},
		{"a shirt swap refused", []string{tee}, []string{shirt[8:]}, "", no, []string{jeans, shirt}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := youthWorld(t, id, 16, map[string][]string{id: {shirt, jeans}})
			g.reject, g.refuse = c.reject, c.refuse
			if c.reject != "" {
				g.fails = 1
			}
			if err := clothSet(id, c.add, c.rm); (err != nil) != (c.refuse != "") {
				t.Errorf("error %v", err)
			}
			g.mu.Lock()
			sets := g.sets
			g.mu.Unlock()
			if got := g.wearing(id); !slices.Equal(got, c.want) || sets != c.sets {
				t.Errorf("%d changes, wearing %v, want %v", sets, got, c.want)
			}
			time.Sleep(3 * time.Second)
		})
	}
}

func Test_RUORD_3_CoverComesBackUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	shirt, jeans, hoodie := youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans"), youthPiece(t, "Hoodies", "Hoodie")
	g := youthWorld(t, id, 16, map[string][]string{id: {shirt, jeans, hoodie}})
	g.reject, g.fails = shirt[8:], 2
	if err := clothSet(id, nil, []string{hoodie[8:]}); err != nil {
		t.Fatal(err)
	}
	if got := g.wearing(id); !slices.Equal(got, []string{jeans, hoodie}) {
		t.Fatalf("wearing %v", got)
	}
	time.Sleep(3 * time.Second)
}

func Test_RUORD_3_AccessoryActionKeepsPants(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	jeans := []string{youthPiece(t, "Pants & jeans", "Jeans")}
	g := youthWorld(t, id, 17, map[string][]string{id: jeans})
	actionByName("TakeOffAccessory").run(currentWorld(), npcSnapshot(id), map[string]string{"item": "pants"})
	time.Sleep(300 * time.Millisecond)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.sets != 0 || !slices.Equal(g.worn[id], jeans) || len(g.others) != 0 {
		t.Fatalf("%d changes, wearing %v, sent %q", g.sets, g.worn[id], g.others)
	}
}

func Test_RUORD_20_JacketUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	worn := []string{youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans")}
	g := youthWorld(t, id, 16, map[string][]string{id: worn})
	if _, err := wearDescribed(id, []string{"a blue jacket and a cap"}); err != nil {
		t.Fatal(err)
	}
	var cats []string
	for _, p := range wornPieces(g.wearing(id)) {
		cats = append(cats, p.Category)
	}
	for _, c := range []string{"T-shirts & shirts", "Pants & jeans", "Jackets", "Hats & caps"} {
		if !slices.Contains(cats, c) {
			t.Fatalf("no %s in %v", c, cats)
		}
	}
	time.Sleep(3 * time.Second)
}

func Test_RUORD_20_AdultsAndPlayerUnaffected(t *testing.T) {
	youthCatalogue(t)
	id, player := strings.Repeat("7", 32), strings.Repeat("a", 32)
	shirt := youthPiece(t, "T-shirts & shirts", "T-Shirt")
	youthWorld(t, id, 18, map[string][]string{id: {shirt}, player: {shirt}})
	for _, who := range []string{id, player} {
		if _, err := youthClothesOK(who, nil, []string{shirt}); err != nil {
			t.Errorf("%s: %v", who[:1], err)
		}
	}
}
