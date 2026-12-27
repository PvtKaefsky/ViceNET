package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// (2.2.66) Vice Hearts on ViceNet's own systems: the plan's regression list.

func hearts266(t *testing.T) *Snapshot {
	t.Helper()
	reset265(t)
	cfgMu.Lock()
	c := *cfg
	pl := map[string]PluginState{}
	for k, v := range cfg.Plugins {
		pl[k] = v
	}
	pl["hearts"] = PluginState{Enabled: true}
	c.Plugins = pl
	c.QuestsEnabled = true
	cfg = &c
	cfgMu.Unlock()
	bondMu.Lock()
	bondChain, bondData = "", bondFile{}
	bondMu.Unlock()
	hrtMu.Lock()
	hrtChain = ""
	hrtMu.Unlock()
	relMu.Lock()
	oldR := rels
	rels = map[string]*Relation{}
	relMu.Unlock()
	raMu.Lock()
	raPath, raData.Attrs, raData.Ledger = "", nil, nil
	raMu.Unlock()
	romSeenMu.Lock()
	romSeen = map[string]time.Time{}
	romSeenMu.Unlock()
	sitReset()
	s := snap()
	s.Player.Male = true
	setWorld(s)
	t.Cleanup(func() {
		relMu.Lock()
		rels = oldR
		relMu.Unlock()
		bondMu.Lock()
		bondChain = ""
		bondMu.Unlock()
		hrtMu.Lock()
		hrtChain = ""
		hrtMu.Unlock()
		raMu.Lock()
		raPath, raData.Attrs = "", nil
		raMu.Unlock()
	})
	return s
}

func lover266(t *testing.T, vn, name string, male bool, into string) NPC {
	t.Helper()
	put265(t, vn, name, "", "CIV", false)
	withNPC("vn:"+vn, func(n *NPC) { n.Male, n.Age = male, 30 })
	n, _ := personaByID(vn)
	if err := romPrefsSet(n, romPrefs{Orientation: into}); err != nil {
		t.Fatal(err)
	}
	n, _ = personaByID(vn)
	return n
}

func must266(t *testing.T, a, b, st string) {
	t.Helper()
	if _, err := romSet(a, b, st, "test"); err != nil {
		t.Fatal(a, b, st, err)
	}
}

func TestHeartsMigration266(t *testing.T) { // 1, 2, 3
	hearts266(t)
	a := lover266(t, "vn-6001", "Ana Ruiz", false, "men")
	b := lover266(t, "vn-6002", "Ben Cole", true, "women")
	c := lover266(t, "vn-6003", "Cara Diaz", false, "both")
	d := lover266(t, "vn-6004", "Dan Fox", true, "both")
	_, _ = setBond(c, d, "spouse", "", "", "dashboard") // on record already: the truth
	hrtMu.Lock()
	hrtChain = ""
	_ = os.Remove(hrtFile())
	hrtMu.Unlock()
	old := `{"pairs":{
 "player|vn:vn-6001":{"a":"player","b":"vn:vn-6001","status":"married","affection":80,"since":"2026-12-01T10:00:00Z","since_game":"2026-05-01T10:00:00Z","how_met":"met at the gym"},
 "vn:vn-6002|vn:vn-6003":{"a":"vn:vn-6002","b":"vn:vn-6003","status":"divorced","affection":10,"since":"2026-11-01T10:00:00Z"},
 "vn:vn-6003|vn:vn-6004":{"a":"vn:vn-6003","b":"vn:vn-6004","status":"dating","affection":50,"since":"2026-11-02T10:00:00Z"},
 "player|vn:vn-6004":{"a":"player","b":"vn:vn-6004","status":"hookup","open":true,"affection":60,"since":"2026-11-03T10:00:00Z"}},
 "desire":{"vn:vn-6001|player":97}}`
	if err := os.WriteFile(hrtOldFile(), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	load := func() {
		hrtMu.Lock()
		hrtChain = ""
		hrtLoad()
		hrtMu.Unlock()
	}
	load()
	p, ok := romGet(a.Key, "player")
	if !ok || p.Stage() != "married" || p.Kind != "spouse" || !p.R.Exclusive || p.R.HowMet != "met at the gym" || p.R.StartedAt.Year() != 2026 || p.R.StartedAt.Month() != 12 {
		t.Fatalf("marriage: %+v", p)
	}
	if romInterest(a.Key, "player") < 60 {
		t.Fatal("interest")
	}
	if p, _ := romGet(b.Key, c.Key); p.Stage() != "former" || p.R.Ended != "divorced" || p.R.Was != "married" {
		t.Fatalf("history: %+v", p)
	}
	if p, _ := romGet(c.Key, d.Key); p.Stage() != "married" {
		t.Fatalf("the bond on record was overwritten: %+v", p)
	}
	if romWith(d.Key, "player") != "casual" {
		t.Fatal("casual")
	}
	hrtMu.Lock()
	des, ver := hrt.Desire[a.Key+"|player"], hrt.Version
	hrtMu.Unlock()
	if des != 97 || ver != romVersion {
		t.Fatal(des, ver)
	}
	if _, err := os.Stat(chainDir() + "/before_vicehearts_2.2.66/plugin_hearts.json"); err != nil {
		t.Fatal("no backup")
	}
	if _, err := os.Stat(hrtOldFile()); err == nil {
		t.Fatal("the old store is still in use")
	}
	b1, _ := os.ReadFile(bondPath())
	_, _ = romEnd(a.Key, "player", "")
	load() // again: nothing comes back
	if romWith(a.Key, "player") != "former" {
		t.Fatal("migrated twice")
	}
	if strings.Contains(string(b1), "affection") {
		t.Fatal("a second score")
	}
	n := 0 // each romance once, on one side
	bondMu.Lock()
	for _, x := range bondData.Bonds {
		if x.Rom != nil {
			n++
		}
	}
	bondMu.Unlock()
	if n > 4 {
		t.Fatal("duplicates", n)
	}
}

func TestHeartsNothingByItself266(t *testing.T) { // 4, 5, 6, 7, 8, 22, 23
	s := hearts266(t)
	a := lover266(t, "vn-6101", "Ana Ruiz", false, "men")
	w := lover266(t, "vn-6102", "Wendy Sol", false, "women")
	size := func() int {
		hrtMu.Lock()
		defer hrtMu.Unlock()
		return len(hrt.Desire)
	}
	hrtDesireFromLine("player", a.Key, "hot day, huh? pass me that cute mug")
	if size() != 0 || len(romList("")) != 0 || romInterest(a.Key, "player") != 0 {
		t.Fatal("a casual conversation made a record")
	}
	bumpRelation(a.Key, "player", 80, 95, "best friends")
	hrtTick(pluginByID("hearts"))
	if romWith(a.Key, "player") != "" {
		t.Fatal("affinity made it a romance")
	}
	if c := hrtContext(pluginByID("hearts"), a.Key); len(c) != 0 {
		t.Fatal("romance in an unrelated prompt", c)
	}
	hrtDesireFromLine("player", a.Key, "you look beautiful tonight")
	hrtMu.Lock()
	_, back := hrt.Desire["player|"+a.Key]
	hrtMu.Unlock()
	if back || size() != 1 {
		t.Fatal("one way")
	}
	hrtDesireFromLine("player", w.Key, "you look beautiful tonight")
	if romInterest(w.Key, "player") != 0 || romFits(w.Key, "player") == nil {
		t.Fatal("someone who isn't into men")
	}
	for i := 0; i < 30; i++ {
		hrtDesireFromLine("player", a.Key, "you look beautiful tonight")
	}
	if v := romInterest(a.Key, "player"); v <= 0 || v > 8 {
		t.Fatal("a day's flirting", v)
	}
	// family, minors
	sis := lover266(t, "vn-6103", "Sis Ruiz", false, "both")
	_, _ = setBond(a, sis, "sibling", "", "", "test")
	if _, err := romSet(a.Key, sis.Key, "dating", ""); err == nil {
		t.Fatal("family")
	}
	kid := lover266(t, "vn-6104", "Kid", true, "both")
	withNPC(kid.Key, func(n *NPC) { n.Age = 0; n.DOB = time.Now().AddDate(-15, 0, 0).Format("2006-01-02") })
	if _, err := romSet(kid.Key, "player", "dating", ""); err == nil {
		t.Fatal("not an adult")
	}
	k2, _ := personaByKey(kid.Key)
	for _, x := range hrtActions() {
		if x.eligible(Ped{ID: kid.Key}, k2, s) {
			t.Fatal("an action for a minor:", x.Name)
		}
	}
	if (romPair{}).Active() || (romPair{}).Stage() != "" {
		t.Fatal("nobody isn't a partner")
	}
	stranger := lover266(t, "vn-6105", "Stan Ger", false, "men")
	for _, x := range hrtActions() {
		switch x.Name {
		case "ExpressRomanticInterest", "AgreeToHookUp", "AgreeToDate":
		default:
			if x.eligible(Ped{ID: stranger.Key}, stranger, s) {
				t.Fatal("for someone they aren't with:", x.Name)
			}
		}
	}
	// the fact in a prompt is short
	must266(t, a.Key, "player", "committed")
	romAgree(a.Key, "player", true, false)
	c := strings.Join(hrtContext(pluginByID("hearts"), a.Key), " ")
	if !strings.Contains(c, "your boyfriend; exclusive") || len(c) > 160 {
		t.Fatalf("%d: %s", len(c), c)
	}
}

func TestHeartsExclusivityAndWitness266(t *testing.T) { // 14, 15, 16, 17, 18, 21
	hearts266(t)
	t.Cleanup(func() { time.Sleep(300 * time.Millisecond) }) // the events it sent finish before the world is reset (runs first)
	a := lover266(t, "vn-6201", "Ana Ruiz", false, "men")
	b := lover266(t, "vn-6202", "Bea Lam", false, "men")
	w := lover266(t, "vn-6203", "Wit Ness", true, "women")
	must266(t, a.Key, "player", "committed")
	p, _ := romGet(a.Key, "player")
	if p.R.Exclusive {
		t.Fatal("exclusive without agreeing")
	}
	kiss := func(id int64, saw ...string) {
		romObserve(Event{ID: id, Type: "paired_anim", Originator: "player", Target: b.Key, Text: "Jason and Bea Lam kiss", Witnesses: saw})
	}
	kiss(1, a.Key)
	if p, _ := romGet(a.Key, "player"); p.R.Concern != "" {
		t.Fatal("not exclusive: not cheating")
	}
	romAgree(a.Key, "player", true, false)
	must266(t, b.Key, "player", "casual")
	if q, _ := romGet(b.Key, "player"); !q.R.Secret {
		t.Fatal("behind Ana's back")
	}
	kiss(2) // nobody saw
	kiss(3, w.Key)
	if p, _ := romGet(a.Key, "player"); p.R.Concern != "" {
		t.Fatal("she couldn't know")
	}
	romObserve(Event{ID: 4, Type: "paired_anim", Originator: "player", Target: b.Key, Text: "Jason and Bea Lam hug", Witnesses: []string{a.Key}})
	romObserve(Event{ID: 5, Type: "dialogue", Originator: "player", Target: b.Key, Text: "talking at a restaurant about a romantic movie", Witnesses: []string{a.Key}})
	if p, _ := romGet(a.Key, "player"); p.R.Concern != "" {
		t.Fatal("a hug or a talk is no proof")
	}
	if !hrtKnowsSecret(w.Key) {
		t.Fatal("the witness knows")
	}
	before := getRelation(a.Key, "player").Affinity
	kiss(6, a.Key)
	p, _ = romGet(a.Key, "player")
	if !strings.Contains(p.R.Concern, "Bea Lam") || p.R.ConcernOf != a.Key || getRelation(a.Key, "player").Affinity >= before {
		t.Fatalf("saw it: %+v", p.R)
	}
	after := getRelation(a.Key, "player").Affinity
	kiss(6, a.Key) // the same event again
	kiss(7, a.Key)
	if getRelation(a.Key, "player").Affinity != after {
		t.Fatal("twice")
	}
	// another mod's scene, reported twice
	ev := Event{ID: 9, Type: "ostim.scene.ended", Data: map[string]any{"sceneId": "sc1", "participants": []any{"player", b.Key}}, Originator: "player", Target: b.Key}
	romObserve(ev)
	v := romInterest(b.Key, "player")
	ev.ID, ev.Type = 10, "ostim.relationship.interaction_completed"
	romObserve(ev)
	if v <= 0 || romInterest(b.Key, "player") != v {
		t.Fatal("processed twice", v, romInterest(b.Key, "player"))
	}
	romObserve(Event{ID: 11, Type: "relationship_confirmed", Data: map[string]any{"stage": "dating", "participantIds": []any{"player", b.Key}, "eventId": "x1"}})
	if romWith(b.Key, "player") != "dating" {
		t.Fatal("a mod's confirmed change")
	}
	// a breakup, on the one record there is
	if _, err := romEnd(a.Key, "player", "broke up"); err != nil {
		t.Fatal(err)
	}
	if bondBetweenRaw266(a.Key, "player") != "ex" || romWith(a.Key, "player") != "former" {
		t.Fatal("the bond says", bondBetweenRaw266(a.Key, "player"))
	}
}

func bondBetweenRaw266(a, b string) string {
	for _, x := range bondsOf(a) {
		if x.B == b {
			return x.Kind
		}
	}
	return ""
}

func TestHeartsDates266(t *testing.T) { // 9, 10, 13, 28
	hearts266(t)
	if err := checkHangoutTemplates(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"romantic_coffee_date", "romantic_dinner_date", "sunset_beach_date", "movie_date", "romantic_shopping_date", "romantic_double_date", "meet_partners_family", "meet_partners_friends",
		"romantic_anniversary", "romantic_night_out", "romantic_reconciliation", "romantic_household_viewing", "engagement_celebration", "wedding_celebration"} {
		x, ok := hangoutTemplateByID(id)
		if !ok || hangoutCategory(x) != "Romantic activities" || len(x.Steps) > 5 {
			t.Fatal(id)
		}
	}
	a := lover266(t, "vn-6301", "Ana Ruiz", false, "men")
	x, _ := hangoutTemplateByID("romantic_dinner_date")
	ok := func(id string) string {
		tp, _ := hangoutTemplateByID(id)
		n, _ := personaByKey(a.Key)
		return hangoutTemplateOK(tp, n, hangoutCircle(n), "", "")
	}
	if ok(x.ID) == "" {
		t.Fatal("a date with someone who isn't interested")
	}
	must266(t, a.Key, "player", "dating")
	if why := ok(x.ID); why != "" {
		t.Fatal(why)
	}
	if ok("wedding_celebration") == "" || ok("romantic_reconciliation") == "" || ok("romantic_anniversary") == "" {
		t.Fatal("not engaged, no trouble, no anniversary")
	}
	q := Quest{ID: "q-date", Title: "Dinner", TemplateID: x.ID, Hangout: &HangoutInfo{Organizer: a.Key, Tier: "outing", Present: map[string]int{a.Key: 90}}}
	hangoutEnded(q, true)
	r1, i1 := getRelation(a.Key, "player").Affinity, romInterest(a.Key, "player")
	hangoutEnded(q, true)
	if r1 <= 0 || i1 <= 0 || getRelation(a.Key, "player").Affinity != r1 || romInterest(a.Key, "player") != i1 {
		t.Fatal("rewards", r1, i1)
	}
	n := 0
	for _, l := range relLedgerOf(a.Key, 50) {
		if strings.Contains(l.ID, "q-date") {
			n++
		}
	}
	if n != 1 {
		t.Fatal("entries for one date:", n)
	}
	if romWith(a.Key, "player") != "dating" {
		t.Fatal("a date doesn't move them on by itself")
	}
	// stood up → something to talk out; talking doesn't promise they make up
	romStoodUp(q)
	if why := ok("romantic_reconciliation"); why != "" {
		t.Fatal(why)
	}
	q2 := q
	q2.ID, q2.TemplateID = "q-talk", "romantic_reconciliation"
	romHangoutDone(q2, true)
	p, _ := romGet(a.Key, "player")
	if p.R.Concern == "" || !p.R.Discussed {
		t.Fatalf("%+v", p.R)
	}
	// a wedding: only when engaged, and done
	q3 := q
	q3.ID, q3.TemplateID = "q-wed", "wedding_celebration"
	romHangoutDone(q3, true)
	if romWith(a.Key, "player") == "married" {
		t.Fatal("not engaged")
	}
	must266(t, a.Key, "player", "engaged")
	q3.ID = "q-wed2"
	romHangoutDone(q3, false)
	if romWith(a.Key, "player") != "engaged" {
		t.Fatal("it was called off")
	}
	q3.ID = "q-wed3"
	romHangoutDone(q3, true)
	if romWith(a.Key, "player") != "married" || bondBetweenRaw266(a.Key, "player") != "spouse" {
		t.Fatal("married", romWith(a.Key, "player"))
	}
	na, _ := personaByKey(a.Key)
	if na.SchedOverride != nil || na.Following {
		t.Fatal("their own life goes on")
	}
}

func TestHeartsHomeGiftDeath266(t *testing.T) { // 11, 12, 19
	hearts266(t)
	a := lover266(t, "vn-6401", "Ana Ruiz", false, "men")
	b := lover266(t, "vn-6402", "Ben Cole", true, "women")
	withNPC(a.Key, func(n *NPC) { n.Quick = &QuickBio{Home: &Address{Text: "12 Palm St"}} })
	a, _ = personaByKey(a.Key)
	if _, err := romMoveIn(a, "mine"); err == nil {
		t.Fatal("not together")
	}
	must266(t, a.Key, "player", "committed")
	if _, err := romMoveIn(a, "mine"); err != nil {
		t.Fatal(err)
	}
	h := householdOf(a.Key)
	if h == nil || indexOf(h.Members, "player") < 0 || h.Home == nil || h.Home.Text != "12 Palm St" {
		t.Fatalf("%+v", h)
	}
	_, _ = romEnd(a.Key, "player", "")
	if h := householdOf(a.Key); h != nil && indexOf(h.Members, "player") >= 0 {
		t.Fatal("still living together")
	}
	// a gift is ViceNet's: only something really handed over, and no second item or affinity
	must266(t, a.Key, "player", "dating")
	i0, aff := romInterest(a.Key, "player"), getRelation(a.Key, "player").Affinity
	romObserve(Event{ID: 1, Type: "item_handed", Originator: "player", Target: a.Key, Data: map[string]any{"item": "a bouquet of roses"}})
	romObserve(Event{ID: 2, Type: "item_given", Originator: "player", Target: a.Key, Data: map[string]any{"item": "a bouquet of roses"}})
	x, _ := personaByKey(a.Key)
	if romInterest(a.Key, "player") <= i0 || getRelation(a.Key, "player").Affinity != aff || len(x.Items) != 0 {
		t.Fatal("gift")
	}
	// death
	must266(t, a.Key, b.Key, "casual")
	must266(t, a.Key, b.Key, "married")
	storeMemory(b.Key, "You danced with Ana on the pier.", MemoryOpts{})
	withNPC(a.Key, func(n *NPC) { n.Deceased = true })
	romDeath(a.Key)
	p, _ := romGet(a.Key, b.Key)
	if p.Stage() != "former" || p.R.Ended != "died" || p.Kind != "spouse" || romLabel(p, a.Key) != "late wife" || p.R.StartedAt.IsZero() {
		t.Fatalf("%+v", p)
	}
	if len(memoriesOf(b.Key)) != 1 || len(romPartners(b.Key)) != 0 {
		t.Fatal("memories, or a replacement")
	}
	aidNotDead(a.Key, "") // Adrenaline (#143)
	if romWith(a.Key, b.Key) != "married" {
		t.Fatal("revived", romWith(a.Key, b.Key))
	}
}

func TestHeartsNPCs266(t *testing.T) { // 20, 24, 25, 26, 27
	s := hearts266(t)
	for i := 0; i < 300; i++ {
		lover266(t, fmt.Sprintf("vn-65%03d", i), fmt.Sprintf("Per Son%03d", i), i%2 == 0, "both")
	}
	relMu.Lock()
	n0 := len(rels)
	relMu.Unlock()
	t0 := time.Now()
	pl := pluginByID("hearts")
	hrtNext = time.Time{}
	hrtTick(pl)
	if d := time.Since(t0); d > 400*time.Millisecond {
		t.Fatal("slow:", d)
	}
	if len(romList("")) != 0 {
		t.Fatal("strangers got together")
	}
	relMu.Lock()
	n1 := len(rels)
	relMu.Unlock()
	hrtMu.Lock()
	kept := len(hrt.Desire)
	hrtMu.Unlock()
	if n1 != n0 || kept != 0 {
		t.Fatal("records for people who never met", n1-n0, kept)
	}
	t0 = time.Now()
	hrtTick(pl) // within the minute: nothing
	if time.Since(t0) > 2*time.Millisecond {
		t.Fatal("every second")
	}
	// one memory each, not from the event too
	a, b := "vn:vn-65000", "vn:vn-65001"
	bumpRelation(a, b, 20, 40, "friends")
	must266(t, a, b, "dating")
	x, _ := personaByKey(a)
	if len(x.Memories) != 1 || !strings.Contains(x.Memories[0], "dating") {
		t.Fatal(x.Memories)
	}
	memMu.Lock()
	pend := len(pending[a])
	memMu.Unlock()
	if pend != 0 {
		t.Fatal("remembered twice")
	}
	_ = s
}

func TestHeartsNoAICalls266(t *testing.T) { // 24, 25: nothing in Vice Hearts asks a model or takes a picture
	for _, f := range []string{"plugin_hearts.go", "hearts_romance.go", "hearts_desire.go", "hearts_dates.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"chat(", "chatWith(", "chatStream(", "omnisight(", "captureScreen", "generateBio("} {
			if strings.Contains(string(b), bad) {
				t.Fatal(f, bad)
			}
		}
	}
}
