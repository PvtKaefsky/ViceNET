package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func put265(t *testing.T, vn, name, model, group string, police bool) {
	t.Helper()
	npcMu.Lock()
	npcs["vn:"+vn] = &NPC{Key: "vn:" + vn, VNID: vn, UUID: "uuid-" + vn, Name: name, ModelName: model, Group: group, Police: police, Persistent: true, PersistedAt: time.Now().Add(-time.Hour), LastSeen: time.Now()}
	npcMu.Unlock()
	t.Cleanup(func() { npcMu.Lock(); delete(npcs, "vn:"+vn); npcMu.Unlock() })
}

func liveIn265(vn, org string) bool {
	for _, a := range actorAffiliations(vn) {
		if a.OrgID == org {
			return true
		}
	}
	return false
}

func reset265(t *testing.T) {
	worldTestReset(t)
	npcMu.Lock()
	old := npcs
	npcs = map[string]*NPC{}
	npcMu.Unlock()
	colNow.Store(nil)
	t.Cleanup(func() { npcMu.Lock(); npcs = old; npcMu.Unlock(); colNow.Store(nil) })
}

func TestNativeMembers265(t *testing.T) {
	reset265(t)
	put265(t, "vn-9001", "Hernandez Velasquez", "g_m_m_san4san_00", "REL_GANG_SAN_4_SAN", false)
	put265(t, "vn-9002", "Officer Beach", "s_m_x_vb_policeambient_00", "COP", true)
	put265(t, "vn-9003", "Dispatcher City", "s_f_x_vc_policedispatch_00", "COP", true)
	put265(t, "vn-9004", "Medic", "s_m_x_aa_emt_00", "COP", true)
	if n := syncNativeMembers(""); n != 3 {
		t.Fatalf("joined %d, want 3", n)
	}
	if syncNativeMembers("") != 0 {
		t.Fatal("twice")
	}
	if !liveIn265("vn-9001", "gang_san_4_san") || !liveIn265("vn-9002", "dept_police_vice_beach") || !liveIn265("vn-9003", "dept_vc_police") || len(actorAffiliations("vn-9004")) != 0 {
		t.Fatal("memberships")
	}
	in := func(org, vn string) bool {
		for _, m := range orgMembers(org, 0) {
			if m.VN == vn {
				return true
			}
		}
		return false
	}
	if !in("gang_san_4_san", "vn-9001") || !in("dept_police_vice_beach", "vn-9002") {
		t.Fatal("not listed in the organization")
	}
	// killed: the page still shows it, by UUID, and it's saved
	withNPC("vn:vn-9001", func(n *NPC) { n.Deceased, n.DiedAt = true, time.Now() })
	worldOnDeath("vn-9001", "was shot")
	w := actorWorld("uuid-vn-9001")
	f := w["formerAffiliations"].([]WRAffiliation)
	if len(f) != 1 || f[0].OrgID != "gang_san_4_san" || f[0].EndedWhy != "died" || len(w["affiliations"].([]WRAffiliation)) != 0 {
		t.Fatalf("dead: %+v", w)
	}
	if b, _ := os.ReadFile(worldFile()); !strings.Contains(string(b), `"endedWhy": "died"`) {
		t.Fatal("not saved")
	}
	// revived with Adrenaline (#143): in it again
	aidNotDead("vn:vn-9001", "")
	syncNativeMembers("")
	if !liveIn265("vn-9001", "gang_san_4_san") {
		t.Fatal("revived")
	}
	// ended by hand: stays ended
	for _, a := range actorAffiliations("vn-9001") {
		endAffiliation(a.ID)
	}
	if syncNativeMembers("") != 0 || liveIn265("vn-9001", "gang_san_4_san") {
		t.Fatal("put back after the player ended it")
	}
	// died before memberships were kept
	put265(t, "vn-9005", "Old Dead", "g_m_m_san4san_00", "REL_GANG_SAN_4_SAN", false)
	withNPC("vn:vn-9005", func(n *NPC) { n.Deceased = true })
	if f := actorWorld("vn-9005")["formerAffiliations"].([]WRAffiliation); len(f) != 1 || f[0].OrgID != "gang_san_4_san" {
		t.Fatalf("old dead: %+v", f)
	}
}

func TestColleagues265(t *testing.T) {
	reset265(t)
	for i := 0; i < 40; i++ {
		put265(t, fmt.Sprintf("vn-91%02d", i), fmt.Sprintf("Gangster N%02d", i), "g_m_m_san4san_00", "REL_GANG_SAN_4_SAN", false)
	}
	for i := 0; i < 4; i++ {
		put265(t, fmt.Sprintf("vn-92%02d", i), fmt.Sprintf("Kolt N%02d", i), "g_m_m_koltandassoc_00", "REL_GANG_KOLT_AND_ASSOCIATES", false)
	}
	syncNativeMembers("")
	x := buildColleagues()
	for i := 0; i < 40; i++ {
		if n := len(x.know[fmt.Sprintf("vn-91%02d", i)]); n < 10 {
			t.Fatalf("knows %d", n)
		}
	}
	for i := 0; i < 4; i++ {
		if n := len(x.know[fmt.Sprintf("vn-92%02d", i)]); n != 3 {
			t.Fatalf("small gang: %d, want everyone (3)", n)
		}
	}
	// every government person, office holder or not
	wrMu.Lock()
	holders, party := 0, 0
	for _, o := range wr.Offices {
		if o.HolderID == "" {
			continue
		}
		if o.Kind != "party" {
			holders++
			if n := len(x.know[o.HolderID]); n < 10 {
				wrMu.Unlock()
				t.Fatalf("%s knows %d", o.Title, n)
			}
		} else {
			party++
			if n := len(x.know[o.HolderID]); n < 10 {
				wrMu.Unlock()
				t.Fatalf("%s knows %d", o.Title, n)
			}
		}
	}
	wrMu.Unlock()
	if holders < 20 || party != 2 {
		t.Fatal("seed", holders, party)
	}
	// mutual, and kept when more come
	before := map[string]bool{}
	for _, c := range x.know["vn-9100"] {
		before[c.ID] = true
		if !x.edges[c.ID]["vn-9100"] {
			t.Fatal("not mutual")
		}
	}
	for i := 40; i < 80; i++ {
		put265(t, fmt.Sprintf("vn-91%02d", i), fmt.Sprintf("Gangster N%02d", i), "g_m_m_san4san_00", "REL_GANG_SAN_4_SAN", false)
	}
	syncNativeMembers("")
	y := buildColleagues()
	for id := range before {
		if !y.edges["vn-9100"][id] {
			t.Fatal("forgot someone they knew")
		}
	}
	// a name they know; no relationship came of it
	other := ""
	for id := range before {
		other = id
	}
	if !knowsNameOf("vn:vn-9100", "vn:"+other) {
		t.Fatal("name")
	}
	if knowsNameOf("vn:vn-9100", "vn:vn-9200") {
		t.Fatal("another gang's")
	}
	if r := getRelation("vn:vn-9100", "vn:"+other); r.Familiarity != 0 || r.Affinity != 0 {
		t.Fatal("a relationship was made")
	}
	// the prompt: only when it comes up, within its size
	n, _ := personaByID("vn-9100")
	if colleagueNote(n, "nice weather today") != "" || colleagueNote(n, "") != "" {
		t.Fatal("there when it didn't come up")
	}
	s := colleagueNote(n, "who do you run with?")
	if c := strings.Count(s, "Gangster N"); c < 10 || c > colleaguesShown {
		t.Fatalf("%d names: %s", c, s)
	}
	if len(s) > 900 {
		t.Fatal("long", len(s))
	}
}

func TestPoliticsNoteNoLonger265(t *testing.T) {
	reset265(t)
	wrMu.Lock()
	h := wr.Offices["office_vc_deputy_mayor"].HolderID
	wrMu.Unlock()
	put265(t, "vn-9301", "Yaneisy Soto", "a_f_m_aa_corporate_00", "CIV", false)
	wrMu.Lock()
	wr.Actors[h].ResolvedVN = "vn-9301"
	saveWorldLocked()
	wrMu.Unlock()
	buildColleagues()
	n, _ := personaByID("vn-9301")
	note := colleagueNote(n, "who do you work with at city hall?")
	pol := strings.Join(worldPoliticsNote(n), "\n")
	t.Log(note)
	t.Log(pol)
	if !strings.Contains(note, "Mayor of Vice City") {
		t.Fatal("their own office's people first")
	}
	for _, c := range colleaguesOf("vn-9301") {
		if strings.Contains(pol, c.Name) {
			t.Fatal("named twice", c.Name)
		}
	}
	if ok, _ := knowEachOther("vn:vn-9301", "vn:vn-9301"); ok {
		t.Fatal("self")
	}
}

func TestUnpersistAndForget265(t *testing.T) {
	reset265(t)
	setWorld(snap())
	for i := 1; i <= 4; i++ {
		put265(t, fmt.Sprintf("vn-940%d", i), fmt.Sprintf("Person Number%d", i), "g_m_m_san4san_00", "REL_GANG_SAN_4_SAN", false)
	}
	syncNativeMembers("")
	withNPC("vn:vn-9402", func(n *NPC) { n.Following = true })
	addMemory("vn:vn-9401", "You had a coffee.") // the short ones on their record
	storeMemory("vn:vn-9401", "You saw a boat sink.", MemoryOpts{})
	bumpRelation("vn:vn-9401", "player", 30, 30, "test")
	got, skipped := unpersistNPCs([]string{"vn:vn-9401", "uuid-vn-9402", "vn:vn-9403"})
	if got != 2 || len(skipped) != 1 || skipped[0].Why != "with you right now" {
		t.Fatal(got, skipped)
	}
	n, ok := recordOf("uuid-vn-9401")
	if !ok || n.VNID != "" || n.Persistent || n.Name != "Person Number1" || len(memoriesOf(n.Key)) != 1 || getRelation(n.Key, "player").Affinity <= 0 {
		t.Fatalf("%+v", n)
	}
	if liveIn265("vn-9401", "gang_san_4_san") {
		t.Fatal("still a member")
	}
	considerPersistence(n.Key, "player", Relation{Familiarity: 1000, Affinity: 90, Interactions: 99})
	time.Sleep(50 * time.Millisecond)
	if x, _ := recordOf("uuid-vn-9401"); x.VNID != "" {
		t.Fatal("became persistent again by itself")
	}
	vn, err := persistNPC(n.Key, "kept again")
	if err != nil || vn != "vn-9401" || len(memoriesOf("vn:vn-9401")) != 1 {
		t.Fatal(vn, err)
	}
	syncNativeMembers("")
	if !liveIn265("vn-9401", "gang_san_4_san") {
		t.Fatal("not back in the gang")
	}
	// memories
	withNPC("vn:vn-9401", func(n *NPC) {
		n.Bio = &Bio{Summary: "A fisherman."}
		n.History = []Line{{Text: "hey"}}
		n.Diary = []DiaryEntry{{Text: "x"}}
		n.KnowsName = true
	})
	storeMemory("vn:vn-9404", "You like tea.", MemoryOpts{})
	dir := backupBeforeClear()
	if b, _ := os.ReadFile(dir + "/memories.json"); !strings.Contains(string(b), "boat sink") {
		t.Fatal("backup")
	}
	if forgetNPCs([]string{"vn:vn-9401"}, false, false) != 1 {
		t.Fatal("forget")
	}
	x, _ := personaByID("vn-9401")
	if len(memoriesOf(x.Key))+len(x.Memories) != 0 || len(x.History)+len(x.Diary) != 0 || x.Bio == nil || !x.KnowsName || getRelation(x.Key, "player").Affinity <= 0 {
		t.Fatalf("%+v", x)
	}
	forgetNPCs([]string{"uuid-vn-9401"}, true, true)
	x, _ = personaByID("vn-9401")
	if x.KnowsName || getRelation(x.Key, "player").Affinity != 0 || x.Bio == nil || len(memoriesOf("vn:vn-9404")) != 1 {
		t.Fatal("relationships, or someone else's memories")
	}
	for i := 0; i < 8; i++ {
		backupBeforeClear()
		time.Sleep(2 * time.Millisecond)
	}
	if es, _ := os.ReadDir(chainDir() + "/before_clear"); len(es) != clearBackups {
		t.Fatal("backups", len(es))
	}
	if clearNPCKeys([]string{"vn:vn-9401"}) != 1 || liveIn265("vn-9401", "gang_san_4_san") {
		t.Fatal("clear")
	}
}

func TestNemesisRemoval265(t *testing.T) {
	reset265(t)
	for i := 1; i <= 5; i++ {
		put265(t, fmt.Sprintf("vn-950%d", i), fmt.Sprintf("Foe Number%d", i), "a_m_m_aa_genpop_00", "CIV", false)
	}
	withNPC("vn:vn-9505", func(n *NPC) { n.Deceased = true })
	nemMu.Lock()
	nemLoadLocked()
	for i := 1; i <= 5; i++ {
		k := fmt.Sprintf("vn:vn-950%d", i)
		nemData.Nemeses[k] = &Nemesis{Key: k, Name: fmt.Sprintf("Foe Number%d", i), Score: 20 + i, Reasons: []NemReason{{What: "attacked them", At: time.Now()}}}
	}
	nemSaveLocked()
	nemMu.Unlock()
	bumpRelation("vn:vn-9501", "player", 5, -60, "test")
	bumpRelation("vn:vn-9502", "player", 5, -60, "test")
	if c := nemCounts(); c["total"] != 5 || c["dead"] != 1 || c["alive"] != 4 {
		t.Fatal(c)
	}
	if nemRemove("keys", []string{"vn:vn-9501"}, true) != 1 || getRelation("vn:vn-9501", "player").Affinity != 0 || isNemesis("vn:vn-9501") {
		t.Fatal("one, with peace")
	}
	if nemRemove("keys", []string{"vn:vn-9502"}, false) != 1 || getRelation("vn:vn-9502", "player").Affinity != -60 {
		t.Fatal("one, still an enemy")
	}
	if nemRemove("dead", nil, true) != 1 || nemCounts()["total"] != 2 {
		t.Fatal("dead")
	}
	if nemRemove("all", nil, true) != 2 || nemCounts()["total"] != 0 {
		t.Fatal("all")
	}
	b, _ := os.ReadFile(nemFile())
	if strings.Contains(string(b), "Foe") {
		t.Fatal("not saved")
	}
	p := intelPlugin()
	for _, st := range p.Settings {
		if (st.Key == "pick_enemies" || st.Key == "pick_gang") && st.Default != "Only near home/work" {
			t.Fatal(st.Key, st.Default)
		}
	}
}
