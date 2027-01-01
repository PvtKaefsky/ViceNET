package main

import (
	"encoding/json"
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
	locked(&storeSaveMu, func() {
		putFile(t, npcStorePath(), `{"vn:vn-0001":{"key":"vn:vn-0001","vn_id":"vn-0001","name":"Ana","persistent":true},"pc:1":{"key":"pc:1","vn_id":"vn-0002","name":"Bo","persistent":true}}`)
		_ = os.Remove(chainFile())
		loadChain()
		loadNPCStore()
	})()
	addPerson(&NPC{Key: "new", Name: "Cy"})
	vn, err := persistNPC("new", "test")
	personaWritten(t)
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
		hrt.Desire["zz|player"] = 80
		hrt.Prefs["zz"] = romPrefs{}
		hrtSave()
	})()
	locked(&bondMu, func() {
		bondLoadLocked()
		bondData.Bonds = []*Bond{
			{A: "player", B: "zz", Kind: "partner", Rom: &Romance{Stage: "dating", ConcernOf: "zz"}},
			{A: "bo", B: "yy", Kind: "other", Rom: &Romance{Secret: true, KnownBy: []string{"zz"}}},
			{A: "zz", B: "yy", Kind: "friend"},
		}
		bondSaveLocked()
	})()
	locked(&svMu, func() {
		svLoad()
		svDebts["zz|npc"] = &svDebt{Key: "zz", Owes: "npc", Amount: 300}
		svBonds["zz"] = &svBond{Trust: 4}
	})()
	if _, err := persistNPC("zz", "test"); err != nil {
		t.Fatal(err)
	}
	personaWritten(t)
	key := "vn:vn-0001"
	romance, bonds := readFile(t, hrtFile()), readFile(t, bondPath())
	if !strings.Contains(romance, `"`+key+`|player": 80`) || !strings.Contains(romance, `"`+key+`": {`) || strings.Contains(romance, `"zz`) {
		t.Errorf("romance.json: %s", romance)
	}
	var saved bondFile
	if err := json.Unmarshal([]byte(bonds), &saved); err != nil || len(saved.Bonds) != 3 {
		t.Fatalf("bonds.json: %v %s", err, bonds)
	}
	if b := saved.Bonds[0]; b.A != "player" || b.B != key || b.Rom.Stage != "dating" || b.Rom.ConcernOf != key {
		t.Errorf("couple: %+v %+v", b, b.Rom)
	}
	if b := saved.Bonds[1]; b.Rom.KnownBy[0] != key {
		t.Errorf("who knows the secret: %+v", b.Rom)
	}
	if b := saved.Bonds[2]; b.A != "zz" {
		t.Errorf("a friend's bond moved: %+v", b)
	}
	svMu.Lock()
	defer svMu.Unlock()
	if d := svDebtOf(key, "npc"); d == nil || d.Amount != 300 || d.Key != key || svBonds[key] == nil {
		t.Errorf("debt: %+v", d)
	}
	if svDebtOf("zz", "npc") != nil {
		t.Error("still under the old key")
	}
}

func Test_STORE_16_BioStays(t *testing.T) {
	withChain(t, "store16")
	setGameDate(t, "2031-06-15")
	withAI(t, func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusInternalServerError) })
	bio := Bio{FullName: "Ana Maria Ruiz", DateOfBirth: "1990-02-03", Summary: "A florist.", Occupation: "florist", Clothing: "green apron"}
	stored := bio
	addPerson(&NPC{Key: "vn:vn-0001", VNID: "vn-0001", Persistent: true, Name: "Ana Maria Ruiz", First: "Ana", Middle: "Maria", Last: "Ruiz", Age: 22, Bio: &stored})
	enrichPersona("vn:vn-0001")
	n := npcSnapshot("vn:vn-0001")
	if n.Bio == nil || n.Bio.FullName != bio.FullName || n.Bio.DateOfBirth != bio.DateOfBirth || n.Bio.Summary != bio.Summary || n.Bio.Occupation != bio.Occupation || n.Bio.Clothing != bio.Clothing {
		t.Errorf("bio: %+v", n.Bio)
	}
	if n.DOB != bio.DateOfBirth || n.Age != 41 {
		t.Errorf("born %s, aged %d, the bio says %s", n.DOB, n.Age, bio.DateOfBirth)
	}
}

func Test_STORE_17_StrangersDropOut(t *testing.T) {
	withChain(t, "store17")
	people := `{"vn:vn-0001":{"key":"vn:vn-0001","vn_id":"vn-0001","name":"Ana","persistent":true},"vn:vn-0002":{"key":"vn:vn-0002","vn_id":"vn-0002","name":"Bo","persistent":true}}`
	file := `{"gone|lost":{"a":"gone","b":"lost"},"player|vn:vn-0001":{"a":"player","b":"vn:vn-0001"},"vn:vn-0001|vn:vn-0002":{"a":"vn:vn-0001","b":"vn:vn-0002"}}`
	locked(&storeSaveMu, func() {
		putFile(t, npcStorePath(), people)
		putFile(t, relFile(), file)
		loadNPCStore()
		loadRelations()
	})()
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
	locked(&storeSaveMu, func() {
		putFile(t, relFile(), file)
		putFile(t, npcStorePath(), `{"vn:vn-0001":`)
		npcMu.Lock()
		npcs = map[string]*NPC{}
		npcMu.Unlock()
		loadNPCStore()
		loadRelations()
	})()
	if len(rels) != 3 {
		t.Errorf("%d relations left after npcs.json was damaged, want 3", len(rels))
	}
	locked(&storeSaveMu, func() {
		for _, f := range storeCopies(npcStorePath()) {
			_ = os.Remove(f)
		}
		putFile(t, npcStorePath(), "{}")
		putFile(t, npcStorePath()+".damaged-20000101-000000.000", "kept")
		loadRelations()
	})()
	if len(rels) != 3 {
		t.Errorf("%d relations left while npcs.json can't be read, want 3", len(rels))
	}
	locked(&storeSaveMu, func() {
		for _, f := range storeCopies(npcStorePath()) {
			_ = os.Remove(f)
		}
		putFile(t, npcStorePath()+".bad", "kept")
		loadRelations()
	})()
	if len(rels) != 3 {
		t.Errorf("%d relations left while npcs.json.bad is there, want 3", len(rels))
	}
}

func Test_STORE_17_PeopleWhoComeBackStay(t *testing.T) {
	withChain(t, "store17back")
	locked(&storeSaveMu, func() {
		putFile(t, npcStorePath(), "{}")
		putFile(t, relFile(), `{"pc:0C895C75|player":{"a":"pc:0C895C75","b":"player","familiarity":40},"player|vn:vn-0007":{"a":"player","b":"vn:vn-0007"},"pc:0C895C75|session":{"a":"pc:0C895C75","b":"session"}}`)
		loadNPCStore()
		loadRelations()
	})()
	saveRelations()
	got := readFile(t, relFile())
	if !strings.Contains(got, `"pc:0C895C75|player"`) || !strings.Contains(got, `"familiarity":40`) || !strings.Contains(got, `"player|vn:vn-0007"`) || strings.Contains(got, "session") {
		t.Errorf("saved %s", got)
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

func Test_STORE_19_DebtAmounts(t *testing.T) {
	for in, want := range map[string]int{"500 долларов": 500, "500.00": 500, "$500": 500, "5,000": 5000, "5 000": 5000, "1 000 000 $": 1000000, "$10k": 10000, "-200": 200, "20": 20, "+500": 500, "1 000": 1000,
		"5.000 долларов": 5000, "5 тысяч долларов": 5000, "1,5 тыс.": 1500, "10тыс": 10000, "5к долларов": 5000, "5к": 5000, "5 косарей": 5000, "5_000": 5000, "2 миллиона": 2000000, "$5,000.50": 5000, "": 0, "nothing": 0} {
		if got := svAmount(in); got != want {
			t.Errorf("svAmount(%q) = %d, want %d", in, got, want)
		}
	}
}

func Test_STORE_20_StoryWaits(t *testing.T) {
	withChain(t, "store20")
	intel := C().Plugins["intel"]
	updateConfig(func(c *Config) {
		p := c.Plugins["intel"]
		p.Settings = map[string]any{"hostile_car_pct": 0.0}
		c.Plugins["intel"] = p
	})
	roadNodeMu.Lock()
	dead, deadAt := roadNodeDead, roadNodeDeadAt
	roadNodeDead, roadNodeDeadAt = true, time.Now()
	roadNodeMu.Unlock()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case l := <-cmdCh:
				if f := strings.Split(l, "\t"); f[0] == "SPAWN" {
					deliverReply(f[1], []byte(`{"ok":true,"id":"`+strings.Repeat("e", 32)+`"}`))
				}
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
		roadNodeMu.Lock()
		roadNodeDead, roadNodeDeadAt = dead, deadAt
		roadNodeMu.Unlock()
		updateConfig(func(c *Config) { c.Plugins["intel"] = intel })
	})
	used := func() bool {
		nemMu.Lock()
		defer nemMu.Unlock()
		return nemData.CopKills[0].Used
	}
	locked(&nemMu, func() {
		nemLoadLocked()
		nemData.CopKills = []CopKill{{Name: "Officer Diaz", Where: "Ocean Drive", At: time.Now().Add(-3 * time.Hour), Model: "0123456789ABCDEF"}}
	})()
	driving, indoors, outside := snap(), snap(), snap()
	driving.Player.Veh = true
	indoors.Player.Interior = 7
	for _, s := range []*Snapshot{driving, indoors} {
		if inPoliceHit(s, 2) || used() {
			t.Fatal("the story was used up while it had to wait")
		}
	}
	locked(&copHitMu, func() {
		if inPoliceHit(outside, 2) {
			t.Error("two checks at once both started the story")
		}
	})()
	if !inPoliceHit(outside, 2) || !used() {
		t.Error("the story did not start outside")
	}
}

func Test_STORE_21_OneAgo(t *testing.T) {
	at := time.Now().Add(-3*time.Hour - time.Minute)
	got := nemesisReason(&Nemesis{Reasons: []NemReason{{What: "knocked them out", Where: "Ocean Drive", At: at}}})
	if !strings.HasSuffix(got, "at Ocean Drive, 3 hours ago") {
		t.Errorf("got %q", got)
	}
}

func Test_STORE_22_NewSuggestionStays(t *testing.T) {
	asked, answer := make(chan struct{}), make(chan struct{})
	withAI(t, func(w http.ResponseWriter, _ *http.Request) {
		close(asked)
		<-answer
		w.Write([]byte(`{"choices":[{"message":{"content":"{\"1\": \"refused\", \"2\": \"open\"}"}}]}`))
	})
	locked(&agMu, func() {
		agLastRes = time.Time{}
		agOpen = []*agTopic{{Name: "Ana", Direction: "beach", At: time.Now()}, {Name: "Bo", Direction: "bar", At: time.Now()}}
	})()
	t.Cleanup(locked(&agMu, func() { agOpen = nil }))
	agResolve(pluginByID("agency"))
	select {
	case <-asked:
	case <-time.After(10 * time.Second):
		t.Fatal("no question was asked")
	}
	locked(&agMu, func() { agOpen = append(agOpen, &agTopic{Name: "Cy", Direction: "cinema", At: time.Now()}) })()
	close(answer)
	names := ""
	for range 200 {
		time.Sleep(20 * time.Millisecond)
		locked(&agMu, func() {
			names = ""
			for _, o := range agOpen {
				names += o.Name + " "
			}
		})()
		if !strings.Contains(names, "Ana") {
			break
		}
	}
	if names != "Bo Cy " {
		t.Errorf("open: %s", names)
	}
}
