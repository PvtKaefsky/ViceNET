package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func withChain(t *testing.T, name string) {
	t.Helper()
	npcSaverOnce.Do(func() {})
	before := C().SaveChain
	if err := switchChain(name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := switchChain(before); err != nil {
			t.Error(err)
		}
	})
}

func addPerson(n *NPC) {
	if n.LastSeen.IsZero() {
		n.LastSeen = time.Now()
	}
	npcMu.Lock()
	npcs[n.Key] = n
	npcMu.Unlock()
}

func putFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func logHas(words ...string) bool {
	logMu.Lock()
	defer logMu.Unlock()
	return slices.ContainsFunc(logTail, func(l string) bool {
		return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(l, w) })
	})
}

func fullDisk(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat("/dev/full"); err != nil {
		t.Skip("no /dev/full here")
	}
	_ = os.Remove(path + ".tmp")
	if err := os.Symlink("/dev/full", path+".tmp"); err != nil {
		t.Fatal(err)
	}
}

func locked(mu *sync.Mutex, f func()) func() {
	return func() {
		mu.Lock()
		defer mu.Unlock()
		f()
	}
}

type storeCase struct {
	path       string
	load, save func()
}

func allStores() []storeCase {
	return []storeCase{
		{npcStorePath(), loadNPCStore, saveNPCStore},
		{chainFile(), loadChain, saveChainState},
		{relFile(), loadRelations, saveRelations},
		{memFile(), loadMemories, func() {
			memMu.Lock()
			memDirty = true
			memMu.Unlock()
			saveMemories()
		}},
		{knowledgeFile(), loadKnowledge, locked(&knowMu, writeKnowledgeLocked)},
		{phoneFile(), loadPhone, locked(&phoneMu, savePhoneLocked)},
		{questFile(), loadQuests, locked(&questMu, saveQuestsLocked)},
		{staffPath(), func() { staffMu.Lock(); staffOK = false; staffMu.Unlock(); loadStaff() }, saveStaff},
		{hrtFile(), locked(&hrtMu, func() { hrtLoaded = false; hrtLoad() }), locked(&hrtMu, hrtSave)},
		{svFile(), locked(&svMu, func() { svLoaded = false; svLoad() }), locked(&svMu, svSave)},
		{meetupFile(), locked(&muMu, func() { muLoaded = false; muLoad() }), locked(&muMu, muSaveLocked)},
		{agFile(), locked(&agMu, func() { agBuriedLoad = false; agLoadBuried() }), locked(&agMu, func() { agBury("Ana", "beach") })},
		{nemFile(), locked(&nemMu, func() { nemPath = ""; nemLoadLocked() }), locked(&nemMu, nemSaveLocked)},
		{givenFile(), locked(&givenMu, func() { givenDir = ""; givenLoadLocked() }), locked(&givenMu, givenSaveLocked)},
	}
}

func Test_STORE_6_DamagedFileIsKept(t *testing.T) {
	withChain(t, "store6")
	knowledgeBefore := readFile(t, knowledgeFile())
	t.Cleanup(func() {
		putFile(t, knowledgeFile(), knowledgeBefore)
		loadKnowledge()
	})
	check := func(c storeCase, damaged string) {
		name := filepath.Base(c.path)
		old, _ := filepath.Glob(c.path + ".bad*")
		for _, f := range old {
			_ = os.Remove(f)
		}
		putFile(t, c.path+".bad", "earlier")
		locked(&storeSaveMu, func() {
			putFile(t, c.path, damaged)
			c.load()
		})()
		c.save()
		if got := readFile(t, c.path+".bad"); got != "earlier" {
			t.Errorf("%s: the earlier .bad file now holds %q", name, got)
		}
		kept, _ := filepath.Glob(c.path + ".bad-*")
		if len(kept) != 1 || readFile(t, kept[0]) != damaged {
			t.Errorf("%s: damaged bytes not kept, .bad files: %v", name, kept)
		}
		if !json.Valid([]byte(readFile(t, c.path))) {
			t.Errorf("%s: not saved anew", name)
		}
		if !logHas(c.path, ".bad") {
			t.Errorf("%s: not named in the log", name)
		}
	}
	for _, c := range allStores() {
		check(c, `{"a":{"x":1},"b":{"y`)
	}
	for _, c := range allStores() {
		if c.path == knowledgeFile() {
			check(c, `{"entries":[{"id":"mine","title":"Mine","enabled":true},]}`)
		}
	}
}

func Test_STORE_6_WrongTypeKeepsTheRest(t *testing.T) {
	withChain(t, "store6b")
	file := `{"player|vn:a":{"a":"player","b":"vn:a","familiarity":7},"player|vn:b":{"a":"player","b":"vn:b","familiarity":"lots"}}`
	locked(&storeSaveMu, func() {
		putFile(t, relFile(), file)
		loadRelations()
	})()
	relMu.Lock()
	r := rels["player|vn:a"]
	relMu.Unlock()
	if r == nil || r.Familiarity != 7 {
		t.Errorf("the good relation is lost: %+v", r)
	}
	if got := readFile(t, relFile()+".bad"); got != file {
		t.Errorf("kept %q", got)
	}
	loadRelations()
	relMu.Lock()
	r = rels["player|vn:a"]
	relMu.Unlock()
	if r == nil {
		t.Error("the good relation is lost at the second start")
	}
	if kept, _ := filepath.Glob(relFile() + ".bad*"); len(kept) != 1 {
		t.Errorf("one file was kept as %v", kept)
	}
}

func Test_STORE_6_LiveFeedNamesTheFile(t *testing.T) {
	withChain(t, "store6feed")
	for _, content := range []string{`{"a|player":{"a`, `{"b|player":{"a":"b","b":"player","familiarity":"lots"}}`} {
		last := int64(0)
		for _, it := range feedSnapshot() {
			last = it.ID
		}
		locked(&storeSaveMu, func() {
			putFile(t, relFile(), content)
			loadRelations()
		})()
		if !slices.ContainsFunc(feedSnapshot(), func(it FeedItem) bool {
			return it.ID > last && it.Kind == "system" && strings.Contains(it.Text, relFile()) && strings.Contains(it.Text, ".bad")
		}) {
			t.Errorf("the Live Feed does not name the file that held %s", content)
		}
	}
}

func Test_STORE_6_OldKnowledgeListLoads(t *testing.T) {
	before := readFile(t, knowledgeFile())
	t.Cleanup(func() {
		putFile(t, knowledgeFile(), before)
		loadKnowledge()
	})
	putFile(t, knowledgeFile(), ` [{"id":"mine","title":"Mine","content":"old list","enabled":true}]`)
	loadKnowledge()
	if !slices.ContainsFunc(knowledgeList(), func(k *Knowledge) bool { return k.ID == "mine" && k.Content == "old list" }) {
		t.Error("the entry of a bare list is lost")
	}
	if _, err := os.Stat(knowledgeFile() + ".bad"); err == nil && strings.Contains(readFile(t, knowledgeFile()+".bad"), "old list") {
		t.Error("a bare list was taken for damage")
	}
}

func Test_STORE_7_FullDiskKeepsTheGoodFile(t *testing.T) {
	withChain(t, "store7")
	for _, c := range allStores() {
		if c.path == knowledgeFile() || c.path == chainFile() {
			continue
		}
		name := filepath.Base(c.path)
		good := `{"good":{}}`
		save := c.save
		switch c.path {
		case npcStorePath():
			save = func() { writeNPCStore(c.path) }
		case relFile():
			save = func() { writeRelations(c.path) }
		case memFile():
			save = func() {
				locked(&memMu, func() { memDirty = true })()
				writeMemories(c.path)
			}
		}
		c.load()
		locked(&storeSaveMu, func() {
			putFile(t, c.path, good)
			fullDisk(t, c.path)
			save()
			if got := readFile(t, c.path); got != good {
				t.Errorf("%s: the good file became %.40q", name, got)
			}
		})()
		if !logHas(name, "no space left") {
			t.Errorf("%s: the error is not in the log", name)
		}
		saveNPCStore()
		if got := readFile(t, c.path); got == good || !json.Valid([]byte(got)) {
			t.Errorf("%s: not written once the disk had room: %.40q", name, got)
		}
	}
}

func Test_STORE_8_SaversTogether(t *testing.T) {
	withChain(t, "store8")
	addPerson(&NPC{Key: "vn:vn-0001", VNID: "vn-0001", Persistent: true, First: "Ana", Last: "Ruiz"})
	for range 300 {
		var wg sync.WaitGroup
		for i := range 4 {
			atOnce(&wg, func() {
				withNPC("vn:vn-0001", func(n *NPC) { n.Mood = strings.Repeat("calm ", 5000*(i+1)) })
				saveNPCStore()
			})
		}
		wg.Wait()
		if !json.Valid([]byte(readFile(t, npcStorePath()))) {
			t.Fatal("npcs.json is not valid JSON")
		}
	}
}

func Test_STORE_9_NullFile(t *testing.T) {
	withChain(t, "store9")
	locked(&storeSaveMu, func() {
		putFile(t, relFile(), "null")
		loadRelations()
	})()
	addPerson(&NPC{Key: "vn:vn-0001", VNID: "vn-0001", Persistent: true, Name: "Ana"})
	bumpRelation("vn:vn-0001", "player", 5, 1, "")
	if r := getRelation("vn:vn-0001", "player"); r.Familiarity != 5 {
		t.Errorf("familiarity %v, want 5", r.Familiarity)
	}
}

func fillChain(tag string) {
	key := "vn:vn-0001"
	addPerson(&NPC{Key: key, VNID: "vn-0001", Persistent: true, Name: tag, First: tag, LastSeen: time.Now()})
	loadStaff()
	locked(&staffMu, func() { staff.Employees[tag] = &Employee{Key: tag} })()
	locked(&hrtMu, func() {
		hrtLoad()
		hrt.Pairs["player|"+tag] = &hrtPair{A: "player", B: tag, Status: "dating"}
		hrt.Dates[tag] = 3
		hrtCheated[key] = true
	})()
	locked(&svMu, func() {
		svLoad()
		svDebts[tag+"|npc"] = &svDebt{Key: tag, Owes: "npc", Amount: 7}
		svBucked[tag] = 1
	})()
	locked(&muMu, func() {
		muLoad()
		muList = append(muList, &NPCMeetup{ID: muNextID, AKey: tag, BKey: tag, State: "planned"})
	})()
	locked(&agMu, func() {
		agBury(tag, "topic")
		agOpen = append(agOpen, &agTopic{NPC: tag, Name: tag, At: time.Now()})
		agCarry[tag] = agTopic{NPC: tag}
	})()
	locked(&phoneMu, func() {
		phoneData.Threads[tag] = []PhoneMsg{{Text: tag}}
		phoneData.Groups = map[string]*PhoneGroup{tag: {Name: tag}}
	})()
	locked(&questMu, func() {
		q := &Quest{ID: fmt.Sprintf("quest_%06d", questNext), Title: tag}
		questByID[q.ID] = q
		questNext++
	})()
	storeRelation := &Relation{A: "player", B: key, Notes: []string{tag}}
	locked(&relMu, func() { rels["player|"+key] = storeRelation })()
	locked(&memMu, func() {
		memories[key] = []*Memory{{ID: 1, Content: tag}}
		memDirty = true
	})()
}

func chainStoreFiles() []string {
	return []string{npcStorePath(), relFile(), memFile(), staffPath(), hrtFile(), svFile(), meetupFile(), agFile(), phoneFile(), questFile()}
}

func saveEveryStore() {
	locked(&memMu, func() { memDirty = true })()
	for _, c := range allStores() {
		if c.path != agFile() && c.path != knowledgeFile() {
			c.save()
		}
	}
}

func Test_STORE_10_ChainsStayApart(t *testing.T) {
	withChain(t, "store10one")
	fillChain("Zoya")
	if err := switchChain("store10two"); err != nil {
		t.Fatal(err)
	}
	knowledgeBefore := readFile(t, knowledgeFile())
	fillChain("Boris")
	if err := switchChain("store10one"); err != nil {
		t.Fatal(err)
	}
	locked(&svMu, func() { svDebts["Zoya|npc"].Amount = 4242 })()
	locked(&hrtMu, func() { hrt.Pairs["player|Zoya"].Settle = 4242 })()
	if err := switchChain("store10two"); err != nil {
		t.Fatal(err)
	}
	saveEveryStore()
	for _, f := range chainStoreFiles() {
		two := readFile(t, f)
		one := readFile(t, strings.Replace(f, "store10two", "store10one", 1))
		if !strings.Contains(one, "Zoya") || strings.Contains(one, "Boris") {
			t.Errorf("%s of chain one: %.300s", filepath.Base(f), one)
		}
		if !strings.Contains(two, "Boris") || strings.Contains(two, "Zoya") {
			t.Errorf("%s of chain two: %.300s", filepath.Base(f), two)
		}
		if b := filepath.Base(f); (b == "plugin_sever.json" || b == "plugin_hearts.json") && !strings.Contains(one, "4242") {
			t.Errorf("%s lost chain one's last change", b)
		}
	}
	if len(agOpen) != 0 || len(agCarry) != 0 || svBucked["Zoya"] != 0 || hrt.Dates["Zoya"] != 0 {
		t.Error("chain one's data is still in memory")
	}
	if readFile(t, knowledgeFile()) != knowledgeBefore {
		t.Error("knowledge.json changed")
	}
}

func Test_STORE_10_SaveDuringTheSwitch(t *testing.T) {
	withChain(t, "store10a")
	fillChain("Zoya")
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for _, c := range allStores() {
		if c.path == agFile() || c.path == knowledgeFile() {
			continue
		}
		atOnce(&wg, func() {
			for {
				select {
				case <-stop:
					return
				default:
					c.save()
					time.Sleep(time.Millisecond)
				}
			}
		})
	}
	for range 5 {
		for _, name := range []string{"store10b", "store10a"} {
			if err := switchChain(name); err != nil {
				t.Error(err)
			}
		}
	}
	close(stop)
	wg.Wait()
	saveEveryStore()
	for _, f := range chainStoreFiles() {
		if !strings.Contains(readFile(t, f), "Zoya") {
			t.Errorf("%s lost chain one's data", filepath.Base(f))
		}
		other, err := os.ReadFile(strings.Replace(f, "store10a", "store10b", 1))
		if err != nil && !errors.Is(err, fs.ErrNotExist) || bytes.Contains(other, []byte("Zoya")) {
			t.Errorf("%s of the other chain: %v %.200s", filepath.Base(f), err, other)
		}
	}
}

func Test_STORE_11_NewChainIsEmpty(t *testing.T) {
	withChain(t, "store11one")
	fillChain("Zoya")
	file, entries := readFile(t, knowledgeFile()), len(knowledgeList())
	if err := switchChain("store11three"); err != nil {
		t.Fatal(err)
	}
	saveEveryStore()
	if len(npcs) != 0 || len(memories) != 0 || len(rels) != 0 || len(staff.Employees) != 0 || len(hrt.Pairs) != 0 || len(hrtCheated) != 0 || len(svDebts) != 0 ||
		len(muList) != 0 || len(agBuried) != 0 || len(phoneData.Threads) != 0 || len(phoneData.Groups) != 0 || len(questByID) != 0 {
		t.Error("the new chain is not empty")
	}
	if readFile(t, knowledgeFile()) != file || len(knowledgeList()) != entries {
		t.Error("the shared knowledge changed")
	}
}

func Test_STORE_4_MemoriesStayUnsaved(t *testing.T) {
	withChain(t, "store4")
	older := `{"vn:vn-0001":[{"id":1,"content":"older"}]}`
	putFile(t, memFile(), older)
	loadMemories()
	locked(&memMu, func() {
		memories["vn:vn-0001"] = append(memories["vn:vn-0001"], &Memory{ID: 2, Content: "newer"})
		memDirty = true
	})()
	fullDisk(t, memFile())
	saveMemories()
	if got := readFile(t, memFile()); got != older {
		t.Errorf("the older file became %q", got)
	}
	if !logHas(memFile(), "no space left") {
		t.Error("the error is not in the log")
	}
	saveMemories()
	if got := readFile(t, memFile()); !strings.Contains(got, "older") || !strings.Contains(got, "newer") {
		t.Errorf("the second save wrote %q", got)
	}
}

func atOnce(wg *sync.WaitGroup, f func()) {
	wg.Add(1)
	go func() {
		defer wg.Done()
		f()
	}()
}

func Test_STORE_7_NotANumberIsRefused(t *testing.T) {
	for _, v := range []any{"nan", "inf", 1e307} {
		if got, err := metaClean(MetaDef{Type: "number"}, v); err == nil {
			t.Errorf("%v would stop npcs.json from being written", got)
		}
	}
}

func Test_STORE_6_BusyFileIsReadLater(t *testing.T) {
	withChain(t, "store6c")
	path := filepath.Join(chainDir(), "busy.json")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(150*time.Millisecond, func() {
		_ = os.Remove(path)
		_ = os.WriteFile(path, []byte("{}"), 0o644)
	})
	if b, err := storeRead(path); err != nil || string(b) != "{}" {
		t.Errorf("got %q, %v", b, err)
	}
	if kept, _ := filepath.Glob(path + ".bad*"); len(kept) != 0 {
		t.Errorf("a busy file was set aside: %v", kept)
	}
}

func Test_STORE_10_LateMemoryStaysOut(t *testing.T) {
	withChain(t, "store10c")
	if m := storeMemory("zz", "I saw a boat burn at the pier.", MemoryOpts{Source: "segment", chain: "another"}); m != nil {
		t.Errorf("a memory of another chain was stored: %+v", m)
	}
}

func offerJob(t *testing.T, giver, title string) Quest {
	t.Helper()
	key := "vn:vn-0001"
	addPerson(&NPC{Key: key, VNID: "vn-0001", Persistent: true, Name: giver})
	setContact(key)
	job := newTestQuest(npcSnapshot(key), 0)
	job.Title = title
	q, err := createQuest(job, "test")
	if err == nil {
		q, err = offerQuest(q.ID, title)
	}
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func savedJobs(t *testing.T, chain string) []questSaved {
	t.Helper()
	var d questFileData
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(baseDir, "saves", chain, "quests", "quests.json"))), &d); err != nil {
		t.Fatal(err)
	}
	return d.Quests
}

func changeJobs(id string) (stop func()) {
	done := make(chan struct{})
	var wg sync.WaitGroup
	atOnce(&wg, func() {
		for {
			select {
			case <-done:
				return
			default:
				locked(&questMu, func() {
					if q := questByID[id]; q != nil {
						q.EndReason = "changed"
					}
					saveQuestsLocked()
				})()
				time.Sleep(100 * time.Microsecond)
			}
		}
	})
	return func() {
		close(done)
		wg.Wait()
	}
}

func forgetChains(pattern string) {
	dirs, _ := filepath.Glob(filepath.Join(baseDir, "saves", pattern))
	for _, d := range dirs {
		_ = os.RemoveAll(d)
	}
}

func Test_STORE_6_JobNumbersFollowTheJobs(t *testing.T) {
	forgetChains("store6jobs")
	withChain(t, "store6jobs")
	questTestWorld(t)
	putFile(t, questFile(), `{"next":"lots","msgNext":"lots","quests":[{"id":"quest_000004","messageId":"msg_000007","title":"Zoya one"}]}`)
	loadQuests()
	if q := offerJob(t, "Boris", "Boris one"); q.ID != "quest_000005" || q.MessageID != "msg_000008" {
		t.Errorf("the next job is %s with the message %s", q.ID, q.MessageID)
	}
	if jobs := savedJobs(t, "store6jobs"); len(jobs) != 2 || jobs[0].Title != "Zoya one" {
		t.Errorf("the file holds %+v", jobs)
	}
}

func Test_STORE_30_JobsStayWithTheirChain(t *testing.T) {
	forgetChains("store30*")
	withChain(t, "store30two")
	questTestWorld(t)
	offerJob(t, "Boris", "Boris one")
	if err := switchChain("store30one"); err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"Zoya one", "Zoya two", "Zoya three"} {
		offerJob(t, "Zoya", title)
	}
	locked(&questMu, func() { questByID["quest_000003"].Status = QDeclined })()
	if err := switchChain("store30two"); err != nil {
		t.Fatal(err)
	}
	if jobs := savedJobs(t, "store30one"); len(jobs) != 3 || jobs[2].Status != QDeclined {
		t.Errorf("chain one's last answer is not in its file: %+v", jobs)
	}
	stop := changeJobs("quest_000002")
	for range 5 {
		for _, name := range []string{"store30one", "store30two"} {
			if err := switchChain(name); err != nil {
				t.Error(err)
			}
		}
	}
	stop()
	for chain, want := range map[string][]string{"store30one": {"Zoya one", "Zoya two", "Zoya three"}, "store30two": {"Boris one"}} {
		var got []string
		for _, q := range savedJobs(t, chain) {
			got = append(got, q.Title)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s holds the jobs %q, want %q", chain, got, want)
		}
	}
	if q := offerJob(t, "Boris", "Boris two"); q.ID != "quest_000002" || q.MessageID != "msg_000002" {
		t.Errorf("chain two's next job is %s with the message %s", q.ID, q.MessageID)
	}
}

func Test_STORE_31_NewChainHasNoJobs(t *testing.T) {
	forgetChains("store31*")
	withChain(t, "store31one")
	questTestWorld(t)
	for _, title := range []string{"Zoya one", "Zoya two", "Zoya three"} {
		offerJob(t, "Zoya", title)
	}
	for i := range 5 {
		stop := changeJobs("quest_000002")
		err := switchChain(fmt.Sprintf("store31three%d", i))
		stop()
		if err != nil {
			t.Fatal(err)
		}
		if jobs := allQuests(); len(jobs) != 0 {
			t.Errorf("the new chain lists %d jobs", len(jobs))
		}
		if m, _, ok := liveOfferIn("vn:vn-0001"); ok {
			t.Errorf("the phone shows the offer %q", m.Text)
		}
		if q := offerJob(t, "Boris", "Boris one"); q.ID != "quest_000001" || q.MessageID != "msg_000001" {
			t.Errorf("the new chain's first job is %s with the message %s", q.ID, q.MessageID)
		}
		if err := switchChain("store31one"); err != nil {
			t.Fatal(err)
		}
	}
}
