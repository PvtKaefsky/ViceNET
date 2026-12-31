package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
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
	refuse string
	reject string
	fails  int
	blind  int
	unread int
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
		if g.unread > 0 {
			g.unread--
			deliverReply(f[1], []byte(`{"ok":false,"why":"busy"}`))
			return
		}
		b, _ := json.Marshal(map[string]any{"ok": true, "items": g.worn[f[2]]})
		deliverReply(f[1], b)
	case "CLOTHSET":
		g.sets++
		g.unread, g.blind = g.blind, 0
		if g.refuse != "" {
			g.worn[f[2]] = slices.DeleteFunc(g.worn[f[2]], func(it string) bool { return slices.Contains(youthParse(f[4]), it[8:]) })
			deliverReply(f[1], []byte(g.refuse))
			g.refuse = ""
			return
		}
		now := slices.DeleteFunc(slices.Clone(g.worn[f[2]]), func(it string) bool { return slices.Contains(youthParse(f[4]), it[8:]) })
		for _, a := range strings.Split(strings.TrimPrefix(f[3], "first:"), ",") {
			if a != "-" {
				now = append(now, strings.Repeat("0", 16-len(a))+a)
			}
		}
		bad := []string{}
		if g.fails > 0 {
			g.fails--
			if n := len(now); n != len(slices.DeleteFunc(slices.Clone(now), func(it string) bool { return it[8:] == g.reject })) {
				now, bad = slices.DeleteFunc(now, func(it string) bool { return it[8:] == g.reject }), []string{g.reject}
			}
		}
		g.worn[f[2]] = now
		b, _ := json.Marshal(map[string]any{"ok": true, "bad": bad})
		deliverReply(f[1], b)
	default:
		g.others = append(g.others, cmd)
	}
}

func init() {
	baseDir = cmp.Or(os.Getenv("VN_REALCLOTH"), "..")
	cmBuild()
	gameWeaponNameRe()
	baseDir = ""
}

func youthCatalogue(t *testing.T) {
	t.Helper()
	if len(clothingItems()) == 0 {
		t.Fatal("no clothes catalogue")
	}
}

func youthQuickBios(t *testing.T) {
	t.Helper()
	c := C()
	on, roles, providers := c.QuickBios, c.Roles, c.Providers
	t.Cleanup(func() { updateConfig(func(c *Config) { c.QuickBios, c.Roles, c.Providers = on, roles, providers }) })
	updateConfig(func(c *Config) {
		c.QuickBios, c.Providers = true, append(slices.Clone(providers), Provider{ID: "youth"})
		c.Roles = maps.Clone(roles)
		r := c.Roles["meta"]
		r.Provider, r.Models = "youth", []ModelParam{{Name: "m"}}
		c.Roles["meta"] = r
	})
	if !roleUsable("meta") {
		t.Fatal("no meta role")
	}
}

func youthPiece(t *testing.T, category, name string) string {
	t.Helper()
	for _, it := range clothingItems() {
		if it.Category == category && strings.Contains(it.Name, name) && fitsSex(it, false) {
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
		npcs[p.ID] = &NPC{Key: p.ID, ID: p.ID, Name: "Youth" + p.ID[:4], Age: a, LastSeen: time.Now()}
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

func clothSetTx(id string, rm []string) error {
	return outfitErr(outfitTx(id, id, "a change", "", nil, rm, nil, true))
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
		"own pieces from the dashboard": func() error { return clothSetTx(id, []string{shirt[8:], trousers[8:], dress[8:]}) },
		"pieces in one entry":           func() error { return clothSetTx(id, []string{shirt[8:] + "," + trousers[8:] + "," + dress[8:]}) },
		"a trailing space":              func() error { return clothSetTx(id, []string{shirt[8:] + " ", dress[8:] + " "}) },
		"no leading zeros":              func() error { return clothSetTx(id, []string{strings.TrimLeft(shirt[8:], "0") + ";"}) },
		"two items in one run":          func() error { return clothSetTx(id, []string{shirt + trousers}) },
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
		{"dress", []string{dress}, clothed},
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

func Test_RUORD_3_ShirtOverADressUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	dress := youthPiece(t, "Dresses", "Dress")
	g := youthWorld(t, id, 16, map[string][]string{id: {dress}})
	if _, err := wearDescribed(id, []string{"a white t-shirt"}); err != nil {
		t.Fatal(err)
	}
	if got := g.wearing(id); !slices.Contains(got, dress) {
		t.Errorf("wearing %v", got)
	}
}

func Test_RUORD_3_CoverComesBackUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	shirt, jeans, dress := youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans"), youthPiece(t, "Dresses", "Dress")
	for name, c := range map[string]struct {
		reject, refuse string
		blind          int
	}{
		"a refused shirt":   {reject: shirt[8:]},
		"no answer in time": {refuse: `{"ok":false,"why":"dressing didn't finish in time"}`},
		"no reading":        {reject: shirt[8:], blind: 8},
	} {
		t.Run(name, func(t *testing.T) {
			g := youthWorld(t, id, 16, map[string][]string{id: {dress}})
			g.mu.Lock()
			g.reject, g.fails, g.refuse, g.blind = c.reject, 1, c.refuse, c.blind
			g.mu.Unlock()
			outfitTx(id, id, "a change", "", []string{shirt[8:], jeans[8:]}, []string{dress[8:]}, nil, true)
			if got := g.wearing(id); !slices.Contains(got, dress) {
				t.Errorf("wearing %v", got)
			}
			time.Sleep(3 * time.Second)
		})
	}
}

func Test_RUORD_3_NoOutfitRedrawUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	face, dress := "0000000000ABCDEF", youthPiece(t, "Dresses", "Dress")
	g := youthWorld(t, id, 16, map[string][]string{id: {face, dress}})
	withNPC(id, func(n *NPC) { n.OrigBody = []string{face} })
	actionByName("TakeOffAccessory").run(currentWorld(), npcSnapshot(id), map[string]string{"item": "sunglasses"})
	eventually(t, "the prop is knocked off", 10*time.Second, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return len(g.others) > 0
	})
	time.Sleep(3 * time.Second)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.sets != 0 || !slices.Equal(g.worn[id], []string{face, dress}) {
		t.Fatalf("%d changes, wearing %v", g.sets, g.worn[id])
	}
}

func Test_RUORD_20_CapOffUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	worn := []string{youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans"), youthPiece(t, "Hats & caps", "Cap")}
	g := youthWorld(t, id, 16, map[string][]string{id: worn})
	actionByName("TakeOffAccessory").run(currentWorld(), npcSnapshot(id), map[string]string{"item": "cap"})
	eventually(t, "the cap comes off and the rest stays", 10*time.Second, func() bool { return slices.Equal(g.wearing(id), worn[:2]) })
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
		if err := youthClothesOK(who, nil, []string{shirt}); err != nil {
			t.Errorf("%s: %v", who[:1], err)
		}
	}
}

func Test_RUORD_21_NoSexyStyleUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	worn := []string{youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans"), youthPiece(t, "Jackets", "Jacket")}
	mux := http.NewServeMux()
	webOutfits(mux)
	dashboard := func(op, what string, items ...string) func() error {
		return func() error {
			body, _ := json.Marshal(map[string]any{"op": op, "what": what, "items": items})
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/fw/outfits/"+id, bytes.NewReader(body)))
			if strings.Contains(w.Body.String(), errYouthClothes.Error()) {
				return errYouthClothes
			}
			return errors.New(w.Body.String())
		}
	}
	style := func(what string) func() error {
		return func() error { _, err := dressInStyle(id, what); return err }
	}
	outfit := func(what, pieces string) func() error {
		return func() error { _, _, err := dressOutfit(id, what, pieces); return err }
	}
	wear := func(what string) func() error {
		return func() error { _, err := wearDescribed(id, []string{what}); return err }
	}
	for what, f := range map[string]func() error{
		"the style":              style("something sexy"),
		"the style in capital":   style("SEXY and black"),
		"hot weather, unnamed":   style("something for hot weather"),
		"an outfit":              outfit("something sexy", ""),
		"hot weather, no pieces": outfit("something for hot weather", ""),
		"an outfit's pieces":     outfit("something seductive", "black t-shirt, black jeans"),
		"the word in a piece":    outfit("a party look", "a sexy black t-shirt, jeans"),
		"after another style":    outfit("fancy and sexy", "white blouse, black skirt"),
		"in Russian":             outfit("сексуальный образ", "black t-shirt, black jeans"),
		"one piece":              wear("a slutty black dress"),
		"one Russian piece":      wear("откровенное платье"),
		"a swap":                 func() error { return changeOutfitItem(id, "a sexy dress", "jacket") },
		"the dashboard's style":  dashboard("style", "something sexy"),
		"the dashboard's swap":   dashboard("change", "a sexy dress", worn[2][8:]),
		"another form":           wear("a skimpier dress"),
		"an accent":              wear("a risqué dress"),
		"a short Russian form":   wear("платье, образ сексуален"),
		"a place rule": func() error {
			p, _ := currentWorld().ped(id)
			dressForPlace(p, npcSnapshot(id), OutfitRule{Name: "Sexy night", Wear: []string{"a sexy dress"}, TakeOff: []string{"top"}}, false)
			envMu.Lock()
			defer envMu.Unlock()
			if envOn[id] != "Sexy night" {
				return errors.New("the rule is tried again")
			}
			delete(envOn, id)
			return errYouthClothes
		},
	} {
		for _, age := range []int{16, 17} {
			t.Run(what, func(t *testing.T) {
				g := youthWorld(t, id, age, map[string][]string{id: worn})
				if err := f(); !errors.Is(err, errYouthClothes) {
					t.Errorf("age %d: %v", age, err)
				}
				if g.sets != 0 || !slices.Equal(g.wearing(id), worn) {
					t.Errorf("age %d: %d changes, wearing %v", age, g.sets, g.wearing(id))
				}
			})
		}
	}
}

func Test_RUORD_22_OtherWordsAndAdults(t *testing.T) {
	youthCatalogue(t)
	youthQuickBios(t)
	id := strings.Repeat("7", 32)
	worn := []string{youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans")}
	for _, c := range []struct {
		name string
		age  int
		do   func() error
	}{
		{"hot pink", 16, func() error { _, err := wearDescribed(id, []string{"a hot pink t-shirt"}); return err }},
		{"hot weather", 16, func() error {
			_, _, err := dressOutfit(id, "something for hot weather", "white t-shirt, denim shorts")
			return err
		}},
		{"an adult", 18, func() error {
			withNPC(id, func(n *NPC) { n.Quick = &QuickBio{Age: 18} })
			_, err := dressInStyle(id, "something sexy")
			return err
		}},
		{"a guessed age, quick bios off", 34, func() error {
			updateConfig(func(c *Config) { c.QuickBios = false })
			_, err := dressInStyle(id, "something sexy")
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			g := youthWorld(t, id, c.age, map[string][]string{id: worn})
			if err := c.do(); err != nil {
				t.Fatal(err)
			}
			if slices.Equal(g.wearing(id), worn) {
				t.Fatal("nothing changed")
			}
			time.Sleep(3 * time.Second)
		})
	}
}

func Test_RUORD_23_AgeNotRecorded(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	worn := []string{youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans")}
	youthQuickBios(t)
	for name, age := range map[string]int{"no age": 0, "a guessed age": 34} {
		t.Run(name, func(t *testing.T) {
			g := youthWorld(t, id, age, map[string][]string{id: worn})
			prm := map[string]string{}
			actionByName("TakeOffClothes").run(currentWorld(), npcSnapshot(id), prm)
			if prm["_failed"] != errYouthClothes.Error() {
				t.Errorf("TakeOffClothes: %q", prm["_failed"])
			}
			if _, err := dressInStyle(id, "something sexy"); !errors.Is(err, errYouthClothes) {
				t.Errorf("the style: %v", err)
			}
			if g.sets != 0 || !slices.Equal(g.wearing(id), worn) {
				t.Errorf("%d changes, wearing %v", g.sets, g.wearing(id))
			}
			if _, err := wearDescribed(id, []string{"a blue jacket"}); err != nil {
				t.Fatal(err)
			}
			if got := g.wearing(id); len(got) != 3 {
				t.Errorf("wearing %v", got)
			}
			time.Sleep(3 * time.Second)
		})
	}
}

func Test_RUORD_23_AgeRecorded(t *testing.T) {
	youthQuickBios(t)
	for name, c := range map[string]struct {
		n    NPC
		want bool
	}{
		"a guess":            {NPC{Age: 34}, false},
		"no age, a bio":      {NPC{Bio: &Bio{}}, false},
		"a quick bio":        {NPC{Age: 34, Quick: &QuickBio{Age: 34}}, true},
		"a full bio":         {NPC{Age: 34, Bio: &Bio{}}, true},
		"a stored home":      {NPC{Age: 34, Quick: &QuickBio{Home: &Address{}}}, false},
		"an ageless sketch":  {NPC{Age: 34, Quick: &QuickBio{Made: time.Now()}}, true},
		"a story character":  {NPC{Age: 34, Persistent: true}, true},
		"the model's letter": {NPC{Age: 24, ModelName: "a_f_y_aa_touristgeneral_mixed_mixed_mid_00"}, true},
		"a model of any age": {NPC{Age: 24, ModelName: "a_f_x_aa_touristgeneral_mixed_mixed_mid_00"}, false},
	} {
		if got := youthAgeKnown(c.n); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	updateConfig(func(c *Config) { c.QuickBios = false })
	if !youthAgeKnown(NPC{Age: 34}) || youthAgeKnown(NPC{}) {
		t.Error("with quick bios off, a guessed age stands and no age does not")
	}
}

func Test_RUORD_24_BirthDateUnder18(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	worn := []string{youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans")}
	born := func(years, days int) string { return time.Now().AddDate(-years, 0, days).Format("2006-01-02") }
	for name, c := range map[string]struct {
		set     func(n *NPC)
		refused bool
	}{
		"in the bio":     {func(n *NPC) { n.Bio = &Bio{DateOfBirth: born(16, 0)} }, true},
		"in the record":  {func(n *NPC) { n.Persistent, n.DOB = true, born(16, 0) }, true},
		"in words":       {func(n *NPC) { n.Bio = &Bio{DateOfBirth: "March 5, 2012"} }, true},
		"no birth date":  {func(n *NPC) { n.Bio = &Bio{} }, false},
		"18 in two days": {func(n *NPC) { n.Bio = &Bio{DateOfBirth: born(18, 2)} }, true},
		"18 already":     {func(n *NPC) { n.Bio, n.DOB = &Bio{DateOfBirth: born(18, -2)}, born(18, -2) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			g := youthWorld(t, id, 20, map[string][]string{id: worn})
			setGameDate(t, time.Now().Format("2006-01-02"))
			withNPC(id, c.set)
			_, err := dressInStyle(id, "something sexy")
			if errors.Is(err, errYouthClothes) != c.refused || (g.sets == 0) != c.refused {
				t.Errorf("%v, %d changes", err, g.sets)
			}
			time.Sleep(3 * time.Second)
		})
	}
}

func Test_RUORD_23_PlayerUnaffected(t *testing.T) {
	youthCatalogue(t)
	youthQuickBios(t)
	id, player := strings.Repeat("7", 32), strings.Repeat("a", 32)
	shirt := youthPiece(t, "T-shirts & shirts", "T-Shirt")
	g := youthWorld(t, id, 34, map[string][]string{player: {shirt}})
	if why := youthRefused(player); why != "" {
		t.Error(why)
	}
	prm := map[string]string{"who": "player", "what": "top"}
	actionByName("TakeOffClothes").run(currentWorld(), npcSnapshot(id), prm)
	time.Sleep(3 * time.Second)
	if prm["_failed"] != "" || len(g.wearing(player)) != 0 {
		t.Errorf("%q, wearing %v", prm["_failed"], g.wearing(player))
	}
}

func Test_RUORD_44_WorkOutfitNoteUnder18(t *testing.T) {
	youthCatalogue(t)
	fits := func(category string, male bool) string {
		for _, it := range clothingItems() {
			if it.Category == category && fitsSex(it, male) && !fitsSex(it, !male) && !youthBare(it) {
				return "00000000" + it.ID
			}
		}
		t.Fatalf("no %s for male %v", category, male)
		return ""
	}
	id, near := strings.Repeat("7", 32), strings.Repeat("8", 32)
	shirt, trousers := fits("T-shirts & shirts", false), fits("Pants & jeans", false)
	mans := []string{fits("T-shirts & shirts", true), fits("Pants & jeans", true)}
	own := []string{youthPiece(t, "Sweatshirts", ""), youthPiece(t, "Shorts", "")}
	uniform, bikini := []string{shirt, trousers}, youthPiece(t, "Underwear", "Bikini Bottoms")
	for _, c := range []struct {
		name   string
		age    int
		outfit string
		pieces []string
		noted  bool
	}{
		{"an ordinary uniform", 17, "role", uniform, true},
		{"a uniform with a bikini bottom", 17, "role", append(slices.Clone(uniform), bikini), false},
		{"a man's uniform", 17, "role", mans, false},
		{"like somebody", 17, "like:" + near, uniform, false},
		{"an ordinary uniform on an adult", 18, "role", uniform, true},
		{"a uniform with a bikini bottom on an adult", 18, "role", append(slices.Clone(uniform), bikini), true},
		{"an adult like somebody", 18, "like:" + near, uniform, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := Employee{Role: "Waitress", WorkName: "Ocean View", Outfit: c.outfit, AllDay: true}
			_, g := jobEmployee(t, c.age, e, map[string][]string{id: own, near: c.pieces})
			staffMu.Lock()
			staff.Roles["waitress"].Pieces = c.pieces
			e = *staff.Employees[id]
			staffMu.Unlock()
			wornMu.Lock()
			delete(worn, wornKey(id))
			wornMu.Unlock()
			_ = applyEmployeeOutfit(id)
			g.mu.Lock()
			dressed := g.sets > 0
			g.mu.Unlock()
			if dressed {
				for t0 := time.Now(); !hasWornList(id) && time.Since(t0) < 5*time.Second; {
					time.Sleep(50 * time.Millisecond)
				}
			}
			mine, theirs := strings.Join(onDutyNote(npcSnapshot(id)), "\n"), strings.Join(onDutyNote(npcSnapshot(near)), "\n")+workOutfitsAround(npcSnapshot(near), currentWorld())
			for what, got := range map[string]bool{
				"their own prompt":     strings.Contains(mine, "wearing your work outfit"),
				"the prompt of others": strings.Contains(theirs, "In their work outfits"),
				"the note on them":     workOutfitNoteFor(id) != "",
			} {
				if got != c.noted {
					t.Errorf("%s: %v, want %v", what, got, c.noted)
				}
			}
			if names := strings.Join(workOutfitPieces(e), ", "); c.noted && !strings.Contains(mine, names) {
				t.Errorf("%q does not name %s", mine, names)
			}
		})
	}
	time.Sleep(3 * time.Second)
}

func Test_RUORD_121_GameDateAndTodayDisagree(t *testing.T) {
	youthCatalogue(t)
	id := strings.Repeat("7", 32)
	worn := []string{youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Pants & jeans", "Jeans")}
	aged := func(years int) string { return time.Now().AddDate(-years, 0, -30).Format("2006-01-02") }
	for name, c := range map[string]struct{ born, atLoad, after string }{
		"under 18 in the game":                      {aged(21), "2019-06-01", "2019-06-01"},
		"under 18 in the game, date learned later":  {aged(21), "", "2019-06-01"},
		"under 18 in the game, date not known":      {aged(21), "", ""},
		"under 18 today, adult on a later game day": {aged(16), "2040-06-01", "2040-06-01"},
	} {
		t.Run(name, func(t *testing.T) {
			g := youthWorld(t, id, 20, map[string][]string{id: worn})
			ageChain(t, "youth121")
			b, err := json.Marshal(map[string]*NPC{id: {Key: id, ID: id, Name: "Youth Loaded", Persistent: true, Age: 30, DOB: c.born, LastSeen: time.Now()}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(npcStorePath(), b, 0o600); err != nil {
				t.Fatal(err)
			}
			setGameDate(t, c.atLoad)
			loadNPCStore()
			setGameDate(t, c.after)
			_, err = dressInStyle(id, "something sexy")
			if !errors.Is(err, errYouthClothes) || g.sets != 0 {
				t.Errorf("%v, %d changes", err, g.sets)
			}
			time.Sleep(3 * time.Second)
		})
	}
}

func Test_RUORD_121_FirstGameDateKeepsAMinorsBirthDate(t *testing.T) {
	ageChain(t, "youth121date")
	setGameDate(t, "")
	born := time.Now().AddDate(-16, 0, -30).Format("2006-01-02")
	addPerson(&NPC{Key: "vn:vn-0121", VNID: "vn-0121", Persistent: true, Age: 30, DOB: born})
	noteGameDate(snapOn(2019, 5, 1))
	noteGameDate(snapOn(2019, 5, 1))
	if n := npcSnapshot("vn:vn-0121"); npcDOB(n) != born || !youthBornUnder18(n) {
		t.Errorf("born %s became %s", born, npcDOB(n))
	}
}
