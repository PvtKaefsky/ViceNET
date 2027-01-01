package main

import (
	"archive/zip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
		{svFile(), locked(&svMu, func() { svLoaded = false; svLoad() }), locked(&svMu, svSave)},
		{meetupFile(), locked(&muMu, func() { muLoaded = false; muLoad() }), locked(&muMu, muSaveLocked)},
		{agFile(), locked(&agMu, func() { agBuriedLoad = false; agLoadBuried() }), locked(&agMu, func() { agBury("Ana", "beach") })},
		{nemFile(), locked(&nemMu, func() { nemPath = ""; nemLoadLocked() }), locked(&nemMu, nemSaveLocked)},
		{givenFile(), locked(&givenMu, func() { givenDir = ""; givenLoadLocked() }), locked(&givenMu, givenSaveLocked)},
	}
}

func noticed(words ...string) bool {
	saveNoticeMu.Lock()
	defer saveNoticeMu.Unlock()
	return slices.ContainsFunc(saveNotices, func(n saveNotice) bool {
		return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(n.Text, w) })
	})
}

func newCopy(t *testing.T, path, content string) string {
	t.Helper()
	var found []string
	for _, f := range storeCopies(path) {
		if readFile(t, f) == content {
			found = append(found, filepath.Base(f))
		}
	}
	if len(found) != 1 {
		t.Errorf("%s: damaged bytes not kept once, kept: %v", filepath.Base(path), storeCopies(path))
		return "nothing kept"
	}
	return found[0]
}

func Test_STORE_6_DamagedFileIsKept(t *testing.T) {
	withChain(t, "store6")
	knowledgeBefore := readFile(t, knowledgeFile())
	t.Cleanup(func() {
		putFile(t, knowledgeFile(), knowledgeBefore)
		loadKnowledge()
	})
	check := func(c storeCase, damaged string, snapshot bool) {
		name := filepath.Base(c.path)
		for _, f := range storeCopies(c.path) {
			_ = os.Remove(f)
		}
		_ = os.RemoveAll(snapDir(chainDir()))
		good := ""
		if snapshot {
			c.load()
			c.save()
			locked(&storeSaveMu, func() {
				good = readFile(t, c.path)
				locked(&snapsMu, func() {
					if _, err := makeSnapshot(chainDir(), snapManual, ""); err != nil {
						t.Fatal(err)
					}
				})()
			})()
		}
		earlier := c.path + ".damaged-20000101-000000.000"
		putFile(t, earlier, "earlier")
		locked(&storeSaveMu, func() {
			putFile(t, c.path, damaged)
			c.load()
			got, err := os.ReadFile(c.path)
			switch {
			case snapshot && string(got) != good:
				t.Errorf("%s: holds %.60q, not the snapshot's copy", name, got)
			case !snapshot && c.path != knowledgeFile() && err == nil && string(got) == damaged:
				t.Errorf("%s: the damaged file is still in place", name)
			}
		})()
		c.save()
		if got := readFile(t, earlier); got != "earlier" {
			t.Errorf("%s: the earlier copy now holds %q", name, got)
		}
		kept := newCopy(t, c.path, damaged)
		if !json.Valid([]byte(readFile(t, c.path))) {
			t.Errorf("%s: not saved anew", name)
		}
		if !logHas(name, kept) || !noticed(name, kept) {
			t.Errorf("%s: the log or the notices do not name the file", name)
		}
	}
	for _, c := range allStores() {
		check(c, `{"a":{"x":1},"b":{"y`, false)
		if rel, err := filepath.Rel(chainDir(), c.path); err == nil && snapFileRe.MatchString(filepath.ToSlash(rel)) {
			check(c, `{"a":{"x":1},"b":{"y`, true)
		} else if c.path != knowledgeFile() {
			t.Errorf("%s: snapshots do not hold it", c.path)
		}
	}
	check(storeCase{knowledgeFile(), loadKnowledge, locked(&knowMu, writeKnowledgeLocked)},
		`{"entries":[{"id":"mine","title":"Mine","enabled":true},]}`, false)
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
	newCopy(t, relFile(), file)
	loadRelations()
	relMu.Lock()
	r = rels["player|vn:a"]
	relMu.Unlock()
	if r == nil {
		t.Error("the good relation is lost at the second start")
	}
	if kept := storeCopies(relFile()); len(kept) != 1 {
		t.Errorf("one file was kept as %v", kept)
	}
}

func Test_STORE_6_NoticesNameTheFile(t *testing.T) {
	withChain(t, "store6feed")
	for _, f := range storeCopies(relFile()) {
		_ = os.Remove(f)
	}
	for _, content := range []string{`{"a|player":{"a`, `{"b|player":{"a":"b","b":"player","familiarity":"lots"}}`} {
		locked(&storeSaveMu, func() {
			putFile(t, relFile(), content)
			loadRelations()
		})()
		if !noticed("relationships.json", newCopy(t, relFile(), content)) {
			t.Errorf("the notices do not name the file that held %s", content)
		}
	}
}

func Test_STORE_6_OldKnowledgeListLoads(t *testing.T) {
	before := readFile(t, knowledgeFile())
	t.Cleanup(func() {
		putFile(t, knowledgeFile(), before)
		loadKnowledge()
	})
	copies := len(storeCopies(knowledgeFile()))
	putFile(t, knowledgeFile(), ` [{"id":"mine","title":"Mine","content":"old list","enabled":true}]`)
	loadKnowledge()
	if !slices.ContainsFunc(knowledgeList(), func(k *Knowledge) bool { return k.ID == "mine" && k.Content == "old list" }) {
		t.Error("the entry of a bare list is lost")
	}
	if len(storeCopies(knowledgeFile())) != copies {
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
	if err := os.Symlink(t.TempDir(), path); err != nil {
		t.Skip("no symlinks here:", err)
	}
	ready := filepath.Join(chainDir(), "busy.ready")
	putFile(t, ready, "{}")
	time.AfterFunc(120*time.Millisecond, func() { _ = os.Rename(ready, path) })
	if b, err := storeRead(path); err != nil || string(b) != "{}" {
		t.Errorf("got %q, %v", b, err)
	}
	if kept := storeCopies(path); len(kept) != 0 {
		t.Errorf("a busy file was set aside: %v", kept)
	}
}

func savedJobs(t *testing.T, chain string) []questSaved {
	t.Helper()
	var d questFileData
	if err := json.Unmarshal([]byte(readFile(t, filepath.Join(baseDir, "saves", chain, "quests", "quests.json"))), &d); err != nil {
		t.Fatal(err)
	}
	return d.Quests
}

func forgetChains(pattern string) {
	dirs, _ := filepath.Glob(filepath.Join(baseDir, "saves", pattern))
	for _, d := range dirs {
		_ = os.RemoveAll(d)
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

func Test_STORE_36_SnapshotRestoredAtTheNextStart(t *testing.T) {
	withChain(t, "store36")
	dir := chainDir()
	_ = os.RemoveAll(snapDir(dir))
	then := `{"player|vn:a":{"a":"player","b":"vn:a","familiarity":7}}`
	later := `{"player|vn:a":{"a":"player","b":"vn:a","familiarity":9}}`
	locked(&storeSaveMu, func() {
		putFile(t, relFile(), then)
		var in snapInfo
		locked(&snapsMu, func() {
			var err error
			if in, err = makeSnapshot(dir, snapManual, ""); err != nil {
				t.Fatal(err)
			}
		})()
		putFile(t, relFile(), later)
		mux := http.NewServeMux()
		snapshotsAPI(mux)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/fw/snapshots/restore", strings.NewReader(`{"id":"`+in.ID+`"}`)))
		if got := readFile(t, relFile()); w.Code != 200 || got != later {
			t.Fatalf("before the restart: status %d, the file %s", w.Code, got)
		}
		applyPendingRestore()
		if got := readFile(t, relFile()); got != then {
			t.Errorf("at the start the file is %s", got)
		}
		var kept []byte
		for _, s := range listSnapshots(dir) {
			if s.Kind != snapUndo {
				continue
			}
			z, err := zip.OpenReader(filepath.Join(snapDir(dir), s.ID))
			if err != nil {
				t.Fatal(err)
			}
			kept, err = readZipped(&z.Reader, "relationships.json")
			_ = z.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		if string(kept) != later {
			t.Errorf("the state before is kept as %q", kept)
		}
		loadRelations()
		relMu.Lock()
		r := rels["player|vn:a"]
		relMu.Unlock()
		if r == nil || r.Familiarity != 7 {
			t.Errorf("loaded after the restore: %+v", r)
		}
	})()
}

func Test_STORE_6_DamagedFileStillThereIsNotWrittenOver(t *testing.T) {
	withChain(t, "store6left")
	damaged := `{"a":`
	locked(&storeSaveMu, func() {
		putFile(t, relFile(), damaged)
		if err := storeWrite(relFile(), []byte(`{}`), nil); err != nil {
			t.Fatal(err)
		}
	})()
	copies := storeCopies(relFile())
	if len(copies) != 1 || readFile(t, copies[0]) != damaged {
		t.Errorf("the damaged bytes are in %v", copies)
	}
	if got := readFile(t, relFile()); got != `{}` {
		t.Errorf("the file holds %q", got)
	}
}

func Test_STORE_6_FileThatCouldNotBeReadOrMovedIsNotWrittenOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), strings.Repeat("x", 245)+".json")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(locked(&storeMu, func() {
		delete(storeUnsaved, path)
		delete(storeUnkept, path)
	}))
	if _, err := storeRead(path); err == nil {
		t.Fatal("a directory was read")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	putFile(t, path, `{"kept":1}`)
	if err := storeWrite(path, []byte(`{}`), nil); err == nil {
		t.Error("the save went through")
	}
	if got := readFile(t, path); got != `{"kept":1}` {
		t.Errorf("the file holds %q", got)
	}
}

func Test_STORE_6_FileThatCouldNotBeSetAsideIsKeptOnTheNextSave(t *testing.T) {
	withChain(t, "store6unkept")
	held := `{"a":"not a relation"}`
	locked(&storeSaveMu, func() {
		putFile(t, relFile(), held)
		locked(&storeMu, func() { storeUnkept[relFile()] = true })()
		if err := storeWrite(relFile(), []byte(`{}`), nil); err != nil {
			t.Fatal(err)
		}
	})()
	copies := storeCopies(relFile())
	if len(copies) != 1 || readFile(t, copies[0]) != held {
		t.Errorf("the kept bytes are in %v", copies)
	}
}
