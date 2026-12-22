package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func withAI(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	base := C()
	updateConfig(func(c *Config) {
		for _, r := range []string{"meta", "CharacterProfileGeneration"} {
			c.Roles[r] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}}
		}
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				c.Providers[i].BaseURL = srv.URL + "/v1"
			}
		}
	})
	t.Cleanup(func() {
		srv.Close()
		updateConfig(func(c *Config) { *c = base })
	})
}

func Test_STORE_12_CounterRestarts(t *testing.T) {
	withChain(t, "store12")
	putFile(t, npcStorePath(), `{"vn:vn-0001":{"key":"vn:vn-0001","vn_id":"vn-0001","name":"Ana","persistent":true},"pc:1":{"key":"pc:1","vn_id":"vn-0002","name":"Bo","persistent":true}}`)
	_ = os.Remove(chainFile())
	loadChain()
	loadNPCStore()
	addPerson(&NPC{Key: "new", Name: "Cy"})
	vn, err := persistNPC("new", "test")
	if err != nil || vn != "vn-0003" {
		t.Errorf("got %q, %v", vn, err)
	}
	if npcSnapshot("vn:vn-0001").Name != "Ana" || npcSnapshot("pc:1").Name != "Bo" {
		t.Error("an older person changed")
	}
}

func Test_STORE_13_CopiesShareNoMap(t *testing.T) {
	withChain(t, "store13")
	before := currentWorld()
	setWorld(&Snapshot{})
	t.Cleanup(func() { setWorld(before) })
	addPerson(&NPC{Key: "x", Name: "Ana", First: "Ana", LastSeen: time.Now(), GameVoice: 5, BankVotes: map[string]int{}, Meta: map[string]any{}, MetaBy: map[string]string{}, TraitVals: map[string]int{}, Nicknames: map[string]Nick{}})
	var wg sync.WaitGroup
	atOnce(&wg, func() {
		for i := range 2000 {
			withNPC("x", func(n *NPC) {
				k := string(rune('a' + i%26))
				n.BankVotes[k], n.Meta[k], n.MetaBy[k], n.TraitVals[k], n.Nicknames[k] = i, i, k, i, Nick{Name: k}
			})
		}
	})
	read := func(n NPC) {
		s := 0
		for _, v := range n.BankVotes {
			s += v
		}
		for range n.Meta {
			s++
		}
		for range n.MetaBy {
			s++
		}
		for _, v := range n.TraitVals {
			s += v
		}
		for range n.Nicknames {
			s++
		}
	}
	atOnce(&wg, func() {
		for range 2000 {
			withNPC("x", applyName)
		}
	})
	atOnce(&wg, func() {
		for range 2000 {
			if npcName("x") == "" {
				t.Error("no name")
			}
			read(npcSnapshot("x"))
			if _, n, _ := resolveActor("x"); n != nil {
				read(*n)
			}
			for _, n := range allNPCs() {
				read(n)
			}
		}
	})
	wg.Wait()
	c := npcSnapshot("x")
	c.Meta["mine"] = 1
	if _, ok := npcSnapshot("x").Meta["mine"]; ok {
		t.Error("the copy shares its map with the stored person")
	}
	if _, n, _ := resolveActor("x"); n == nil {
		t.Error("resolveActor found nobody, so its copy was not checked")
	}
}

func Test_STORE_15_LoveAndDebtMoveAlong(t *testing.T) {
	withChain(t, "store15")
	addPerson(&NPC{Key: "zz", Name: "Ana"})
	locked(&hrtMu, func() {
		hrtLoad()
		hrt.Pairs["player|zz"] = &hrtPair{A: "player", B: "zz", BName: "Ana", Status: "dating"}
		hrt.Pairs["yy|zz"] = &hrtPair{A: "yy", B: "zz", AName: "Yan", BName: "Ana", Status: "ex"}
		hrt.Pairs["bo|yy"] = &hrtPair{A: "bo", B: "yy", Secret: true, KnownBy: []string{"zz"}}
		hrt.Checked["yy|zz"] = true
		hrt.Desire = map[string]float64{"zz|player": 80}
		hrt.Seen["zz"] = 5
		hrtCheated["zz"] = true
	})()
	locked(&svMu, func() {
		svLoad()
		svDebts["zz|npc"] = &svDebt{Key: "zz", Owes: "npc", Amount: 300}
		svBonds["zz"] = &svBond{Trust: 4}
	})()
	if _, err := persistNPC("zz", "test"); err != nil {
		t.Fatal(err)
	}
	key := "vn:vn-0001"
	hrtMu.Lock()
	defer hrtMu.Unlock()
	if p := hrtGet("player", key); p == nil || p.Status != "dating" || hrtOther(p, "player") != key {
		t.Errorf("romance: %+v", p)
	}
	if p := hrtGet(key, "yy"); p == nil || p.A != key || p.AName != "Ana" || p.BName != "Yan" {
		t.Errorf("pair whose order turns: %+v", p)
	}
	if hrt.Pairs["bo|yy"].KnownBy[0] != key || !hrt.Checked[key+"|yy"] || hrt.Desire[key+"|player"] != 80 || hrt.Seen[key] != 5 || !hrtCheated[key] {
		t.Errorf("rest of the romance record: %+v", hrt)
	}
	svMu.Lock()
	defer svMu.Unlock()
	if d := svDebtOf(key, "npc"); d == nil || d.Amount != 300 || d.Key != key || svBonds[key] == nil {
		t.Errorf("debt: %+v", d)
	}
	if hrtGet("player", "zz") != nil || svDebtOf("zz", "npc") != nil {
		t.Error("still under the old key")
	}
}

func Test_STORE_16_BioStays(t *testing.T) {
	withChain(t, "store16")
	withAI(t, func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusInternalServerError) })
	bio := Bio{FullName: "Ana Maria Ruiz", DateOfBirth: "1990-02-03", Summary: "A florist.", Occupation: "florist", Clothing: "green apron"}
	stored := bio
	addPerson(&NPC{Key: "vn:vn-0001", VNID: "vn-0001", Persistent: true, Name: "Ana Maria Ruiz", First: "Ana", Middle: "Maria", Last: "Ruiz", Age: 22, Bio: &stored})
	enrichPersona("vn:vn-0001")
	n := npcSnapshot("vn:vn-0001")
	if n.Bio == nil || n.Bio.FullName != bio.FullName || n.Bio.DateOfBirth != bio.DateOfBirth || n.Bio.Summary != bio.Summary || n.Bio.Occupation != bio.Occupation || n.Bio.Clothing != bio.Clothing {
		t.Errorf("bio: %+v", n.Bio)
	}
	if n.DOB != bio.DateOfBirth || n.Age != 36 {
		t.Errorf("born %s, aged %d, the bio says %s", n.DOB, n.Age, bio.DateOfBirth)
	}
}

func Test_STORE_17_StrangersDropOut(t *testing.T) {
	withChain(t, "store17")
	putFile(t, npcStorePath(), `{"vn:vn-0001":{"key":"vn:vn-0001","vn_id":"vn-0001","name":"Ana","persistent":true},"vn:vn-0002":{"key":"vn:vn-0002","vn_id":"vn-0002","name":"Bo","persistent":true}}`)
	file := `{"gone|lost":{"a":"gone","b":"lost"},"player|vn:vn-0001":{"a":"player","b":"vn:vn-0001"},"vn:vn-0001|vn:vn-0002":{"a":"vn:vn-0001","b":"vn:vn-0002"}}`
	putFile(t, relFile(), file)
	loadNPCStore()
	loadRelations()
	saveRelations()
	got := readFile(t, relFile())
	if strings.Contains(got, "gone") || !strings.Contains(got, `"player|vn:vn-0001"`) || !strings.Contains(got, `"vn:vn-0001|vn:vn-0002"`) {
		t.Errorf("saved %s", got)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(relFile(), old, old); err != nil {
		t.Fatal(err)
	}
	saveRelations()
	if st, err := os.Stat(relFile()); err != nil || !st.ModTime().Equal(old) {
		t.Error("written again with no change")
	}
	putFile(t, relFile(), file)
	putFile(t, npcStorePath(), `{"vn:vn-0001":`)
	npcMu.Lock()
	npcs = map[string]*NPC{}
	npcMu.Unlock()
	loadNPCStore()
	loadRelations()
	if len(rels) != 3 {
		t.Errorf("%d relations left after npcs.json was damaged, want 3", len(rels))
	}
	_ = os.Remove(npcStorePath() + ".bad")
	putFile(t, npcStorePath(), "{}")
	locked(&storeMu, func() { storeDamaged[npcStorePath()] = true })()
	loadRelations()
	locked(&storeMu, func() { delete(storeDamaged, npcStorePath()) })()
	if len(rels) != 3 {
		t.Errorf("%d relations left while npcs.json can't be read, want 3", len(rels))
	}
}

func Test_STORE_18_PlayerNameCopiesNothing(t *testing.T) {
	base := C()
	updateConfig(func(c *Config) { c.PlayerName = "Ivan" })
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = base }) })
	if n := testing.AllocsPerRun(100, func() { playerName() }); n != 0 || playerName() != "Ivan" {
		t.Errorf("%v allocations, name %q", n, playerName())
	}
}
