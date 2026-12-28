package main

// (2.3.1) ONE PERSISTENT NPC = ONE ACTIVE PHYSICAL PED. Every test checks it against a fake game: the bodies the
// game has for each person.

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeBody struct {
	mk, owner string
	alive     bool
	x, y      float64
}

type fakeGame struct {
	mu       sync.Mutex
	ents     map[string]*fakeBody
	spawns   map[string]int // owner vn -> spawns asked of the game
	seq      int
	slow     time.Duration // a spawn takes this long to answer
	pending  bool          // spawns "time out": the result comes later through SPAWNOP
	late     map[string]string
	noAnswer bool // EXISTS gets no answer
}

func (g *fakeGame) body(owner, mk string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.seq++
	id := fmt.Sprintf("%032x", 0xF00000+g.seq)
	g.ents[id] = &fakeBody{mk: mk, owner: owner, alive: true}
	return id
}

// alive: how many living bodies the game has for this person
func (g *fakeGame) alive(owner string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	n := 0
	for _, b := range g.ents {
		if b.owner == owner && b.alive {
			n++
		}
	}
	return n
}

func (g *fakeGame) kill(id string) {
	g.mu.Lock()
	if b := g.ents[id]; b != nil {
		b.alive = false
	}
	g.mu.Unlock()
}

// lifeGame: the fake game in place of the plugin, a world with the player in it, and the game "playing".
func lifeGame(t *testing.T) *fakeGame {
	t.Helper()
	g := &fakeGame{ents: map[string]*fakeBody{}, spawns: map[string]int{}, late: map[string]string{}}
	oe, os_, oo := lcExists, lcSpawn, lcSpawnOp
	lcExists = func(id string) (entInfo, bool) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.noAnswer {
			return entInfo{}, false
		}
		b := g.ents[id]
		if b == nil || !b.alive {
			return entInfo{}, true
		}
		return entInfo{Exists: true, MK: b.mk, X: b.x, Y: b.y}, true
	}
	lcSpawn = func(mk string, x, y, z, h float64, outfit, op string) (string, error) {
		owner := "vn-" + strings.SplitN(op, ".", 2)[0]
		g.mu.Lock()
		g.spawns[owner]++
		slow, pend := g.slow, g.pending
		g.mu.Unlock()
		time.Sleep(slow)
		id := g.body(owner, mk)
		if pend {
			g.mu.Lock()
			g.late[op] = id
			g.mu.Unlock()
			return "", errSpawnPending
		}
		return id, nil
	}
	lcSpawnOp = func(op string) (string, string, string) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if id, ok := g.late[op]; ok {
			return "done", id, ""
		}
		return "unknown", "", ""
	}
	worldMu.Lock()
	oldW, oldC := world, connected
	world = &Snapshot{Player: Player{ID: "player", X: 100, Y: 100}}
	connected = true
	lastSnapAt, lastGTMove = time.Now(), time.Now()
	worldMu.Unlock()
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			case <-time.After(300 * time.Millisecond):
				worldMu.Lock()
				lastSnapAt, lastGTMove = time.Now(), time.Now()
				worldMu.Unlock()
			}
		}
	}()
	lifeMu.Lock()
	lives = map[string]*lifeRec{}
	lifeMu.Unlock()
	t.Cleanup(func() {
		close(stop)
		lcExists, lcSpawn, lcSpawnOp = oe, os_, oo
		worldMu.Lock()
		world, connected = oldW, oldC
		worldMu.Unlock()
	})
	return g
}

var lifeSeq atomic.Int64

// lifePerson: a persistent person (a companion when comp), with a body in the game when body.
func lifePerson(t *testing.T, g *fakeGame, name, mk string, comp, body bool) NPC {
	t.Helper()
	vn := fmt.Sprintf("vn-%d", 9000+lifeSeq.Add(1))
	key := "vn:" + vn
	n := &NPC{Key: key, VNID: vn, Name: name, First: strings.Fields(name)[0], ModelKey: mk, Persistent: true, Following: comp, Guard: comp, FirstSeen: time.Now()}
	if body {
		n.ID = g.body(vn, mk)
	}
	npcMu.Lock()
	npcs[key] = n
	if n.ID != "" {
		byEntity[n.ID] = key
	}
	npcMu.Unlock()
	t.Cleanup(func() {
		npcMu.Lock()
		if x := npcs[key]; x != nil && x.ID != "" {
			delete(byEntity, x.ID)
		}
		delete(npcs, key)
		npcMu.Unlock()
	})
	return *n
}

func oneBody(t *testing.T, g *fakeGame, n NPC) {
	t.Helper()
	if c := g.alive(n.VNID); c > 1 {
		t.Fatalf("%s has %d bodies in the game (spawned %d times)", n.Name, c, g.spawns[n.VNID])
	}
	cur, _ := personaByKey(n.Key)
	if cur.ID != "" {
		g.mu.Lock()
		b := g.ents[cur.ID]
		g.mu.Unlock()
		if b != nil && b.owner != n.VNID {
			t.Fatalf("%s is bound to someone else's body", n.Name)
		}
	}
}

// 1: a spawn that works but isn't in the ped list for 10 s: not spawned again
func TestLife231SlowToShow(t *testing.T) {
	g := lifeGame(t)
	n := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, false)
	if _, err := recallPersonaNow(n.VNID, false); err != nil {
		t.Fatal(err)
	}
	// still not in the snapshot: asked again (the old code spawned a second one after 2.5 s)
	if _, err := recallPersonaNow(n.VNID, false); err != nil {
		t.Fatal(err)
	}
	if g.spawns[n.VNID] != 1 {
		t.Fatalf("spawned %d times", g.spawns[n.VNID])
	}
	oneBody(t, g, n)
}

// 2: the spawn's answer comes after the request timed out: pending, never spawned again; the late body is theirs
func TestLife231AnswerAfterTimeout(t *testing.T) {
	g := lifeGame(t)
	g.pending = true
	n := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, false)
	if _, err := recallPersonaNow(n.VNID, false); !errors.Is(err, errSpawnPending) {
		t.Fatalf("a timed-out spawn: %v", err)
	}
	g.mu.Lock()
	g.pending = false
	g.mu.Unlock()
	for i := 0; i < 3; i++ {
		if _, err := recallPersonaNow(n.VNID, false); err == nil {
			cur, _ := personaByKey(n.Key)
			if cur.ID == "" {
				t.Fatal("recalled with no body")
			}
		}
		oneBody(t, g, n)
	}
	for t0 := time.Now(); time.Since(t0) < 6*time.Second; time.Sleep(100 * time.Millisecond) {
		if cur, _ := personaByKey(n.Key); cur.ID != "" {
			break
		}
	}
	cur, _ := personaByKey(n.Key)
	if cur.ID == "" || g.spawns[n.VNID] != 1 {
		t.Fatalf("the late body wasn't bound (%q), or spawned %d times", cur.ID, g.spawns[n.VNID])
	}
	oneBody(t, g, n)
}

// 3 + 15: several recalls at once (restore, the dashboard, external API calls): one spawn
func TestLife231ConcurrentRecalls(t *testing.T) {
	g := lifeGame(t)
	g.slow = 300 * time.Millisecond
	n := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, false)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, _ = recallPersonaNow(n.VNID, true) }()
	}
	wg.Wait()
	if g.spawns[n.VNID] != 1 {
		t.Fatalf("spawned %d times", g.spawns[n.VNID])
	}
	oneBody(t, g, n)
}

// 4 + 9 (systems): a quest and the companion restore both want her: one body; the quest can't spawn a companion
func TestLife231QuestAndRestore(t *testing.T) {
	g := lifeGame(t)
	g.slow = 200 * time.Millisecond
	n := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, false)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = recallPersonaNow(n.VNID, true) }()
	go func() { defer wg.Done(); _, _ = spawnPersonAt(n, 500, 500, 0, 0) }()
	wg.Wait()
	if g.spawns[n.VNID] > 1 {
		t.Fatalf("spawned %d times", g.spawns[n.VNID])
	}
	// with her body in the game: a job / home / quest spawn gets nothing new
	for i := 0; i < 3; i++ {
		if _, err := spawnPersonAt(n, 900, 900, 0, 0); err == nil {
			cur, _ := personaByKey(n.Key)
			if cur.Following {
				t.Fatal("a companion with you was handed to another system")
			}
		}
	}
	oneBody(t, g, n)
}

// 5 + 6 + 7: out of the observation radius, in another car, or left behind while you drive: her body is used
func TestLife231OutOfSight(t *testing.T) {
	g := lifeGame(t)
	n := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, true)
	g.mu.Lock()
	g.ents[n.ID].x, g.ents[n.ID].y = 2000, 2000 // far away, not in the snapshot
	g.mu.Unlock()
	for i := 0; i < 3; i++ {
		if _, err := recallPersonaNow(n.VNID, true); err != nil {
			t.Fatal(err)
		}
		if _, err := spawnPersonAt(n, 100, 100, 0, 0); !errors.Is(err, errWithPlayer) {
			t.Fatalf("another system spawning her while she's with you: %v", err)
		}
	}
	if g.spawns[n.VNID] != 0 {
		t.Fatalf("spawned %d times", g.spawns[n.VNID])
	}
	// no answer from the game about her body: not "gone"
	g.mu.Lock()
	g.noAnswer = true
	g.mu.Unlock()
	if _, err := recallPersonaNow(n.VNID, true); !errors.Is(err, errBodyUnknown) || g.spawns[n.VNID] != 0 {
		t.Fatalf("spawned on a maybe: %v", err)
	}
	oneBody(t, g, n)
}

// 8: an outfit swap / Fix face: the new body replaces the old one on purpose; nothing else can add a second
func TestLife231OutfitReplace(t *testing.T) {
	g := lifeGame(t)
	n := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, true)
	worldMu.Lock()
	world.Peds = []Ped{{ID: n.ID, Human: true, MK: n.ModelKey, X: 101, Y: 101, Follower: true}}
	worldMu.Unlock()
	stray := g.body("stray", n.ModelKey)
	if linkEntity(n.Key, stray) {
		t.Fatal("a second body was linked to her while hers is standing there")
	}
	unlock := lifeLock(n)
	fresh := g.body(n.VNID, n.ModelKey)
	g.kill(n.ID) // despawnPed(old)
	if !linkReplace(n.Key, fresh) {
		t.Fatal("the swap was refused")
	}
	unlock()
	if cur, _ := personaByKey(n.Key); cur.ID != fresh {
		t.Fatal("she isn't on her new body")
	}
	oneBody(t, g, n)
}

// 9 + 11: ViceNet.exe restarts (or the pipe reconnects) while the game runs: everyone keeps their body; after the
// game itself restarted, each is spawned once
func TestLife231RestartKeepsBodies(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, true)
	b := lifePerson(t, g, "Lucia Aguilar", "aaaa469dbfdc1000", true, true)
	gameSess.Store("")
	onGameSession("123-456")
	// what loading the save does: their entities put aside
	npcMu.Lock()
	for _, k := range []string{a.Key, b.Key} {
		stashSavedEntity(k, npcs[k].ID)
		delete(byEntity, npcs[k].ID)
		npcs[k].ID = ""
	}
	npcMu.Unlock()
	gameSess.Store("")
	onGameSession("123-456") // the same game process
	onGameSession("123-456") // a reconnect
	for _, n := range []NPC{a, b} {
		if cur, _ := personaByKey(n.Key); cur.ID != n.ID {
			t.Fatalf("%s lost her body over the restart", n.Name)
		}
		if _, err := recallPersonaNow(n.VNID, false); err != nil {
			t.Fatal(err)
		}
		if g.spawns[n.VNID] != 0 {
			t.Fatalf("%s spawned again after ViceNet.exe restarted", n.Name)
		}
		oneBody(t, g, n)
	}
	// the game restarts: the bodies are gone with it
	for _, n := range []NPC{a, b} {
		g.kill(n.ID)
	}
	onGameSession("789-1")
	for _, n := range []NPC{a, b} {
		if _, err := recallPersonaNow(n.VNID, false); err != nil {
			t.Fatal(err)
		}
		if _, err := recallPersonaNow(n.VNID, false); err != nil {
			t.Fatal(err)
		}
		if g.spawns[n.VNID] != 1 {
			t.Fatalf("%s spawned %d times after the game restarted", n.Name, g.spawns[n.VNID])
		}
		oneBody(t, g, n)
	}
}

// 10: after you're busted or wasted the regroup and a dropped-companion restore run at once: one body
func TestLife231RegroupOnce(t *testing.T) {
	g := lifeGame(t)
	g.slow = 300 * time.Millisecond
	n := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, false)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); restoreOne(n) }()
	}
	wg.Wait()
	if g.spawns[n.VNID] != 1 {
		t.Fatalf("spawned %d times", g.spawns[n.VNID])
	}
	oneBody(t, g, n)
}

// 12: two different people with the same model: neither is taken for the other
func TestLife231SameModel(t *testing.T) {
	g := lifeGame(t)
	a := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, true)
	b := lifePerson(t, g, "Tasha Brown", "1048f469dbfdc103", false, false)
	worldMu.Lock()
	world.Peds = []Ped{{ID: a.ID, Human: true, MK: a.ModelKey, X: 101, Y: 101}}
	worldMu.Unlock()
	if id, ok := inWorld(currentWorld(), b); ok {
		t.Fatalf("%s was taken to be %s (%s)", a.Name, b.Name, id)
	}
	if linkEntity(b.Key, a.ID) {
		t.Fatal("two persistent people on one body")
	}
	if _, err := recallPersonaNow(b.VNID, false); err != nil {
		t.Fatal(err)
	}
	if g.spawns[b.VNID] != 1 || g.spawns[a.VNID] != 0 {
		t.Fatalf("spawns: %v", g.spawns)
	}
	oneBody(t, g, a)
	oneBody(t, g, b)
}

// 13 + 14: dismissed, or killed, while being brought back: not made a companion again, never a second body
func TestLife231DismissedOrDeadWhilePending(t *testing.T) {
	for _, what := range []string{"dismissed", "died"} {
		g := lifeGame(t)
		g.slow = 400 * time.Millisecond
		n := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, false)
		done := make(chan bool, 1)
		go func() { done <- restoreOne(n) }()
		time.Sleep(150 * time.Millisecond)
		withNPC(n.Key, func(x *NPC) {
			if what == "dismissed" {
				x.Following, x.Guard = false, false
			} else {
				x.Deceased = true
			}
		})
		if <-done {
			t.Fatalf("%s while pending: restored anyway", what)
		}
		if cur, _ := personaByKey(n.Key); what == "dismissed" && cur.Following {
			t.Fatalf("%s while pending: a companion again", what)
		}
		if _, err := recallPersonaNow(n.VNID, false); what == "died" && err == nil {
			t.Fatal("a dead companion recalled")
		}
		if g.spawns[n.VNID] > 1 {
			t.Fatalf("%s: spawned %d times", what, g.spawns[n.VNID])
		}
		oneBody(t, g, n)
	}
}

// the logged evening: bodies ViceNet spawned for Tasha that became separate people are found as duplicates; an
// ambient stranger with her first name and model is not
func TestLife231DuplicatesFound(t *testing.T) {
	g := lifeGame(t)
	tasha := lifePerson(t, g, "Tasha Thomas", "1048f469dbfdc103", true, true)
	dup := lifePerson(t, g, "Lucia Aguilar", "1048f469dbfdc103", true, true)
	look := lifePerson(t, g, "Tasha Lee", "1048f469dbfdc103", false, true)
	spawnedMu.Lock()
	loadSpawned()
	old := spawned
	spawned = map[string]spawnedRec{dup.ID: {Key: tasha.Key, Name: tasha.Name, At: time.Now()}}
	spawnedMu.Unlock()
	defer func() { spawnedMu.Lock(); spawned = old; spawnedMu.Unlock() }()
	d := findDuplicates()
	if len(d) != 1 || d[0].Dup.Key != dup.Key || d[0].Owner.Key != tasha.Key {
		t.Fatalf("duplicates: %+v", d)
	}
	for _, x := range d {
		if x.Dup.Key == look.Key {
			t.Fatal("a stranger with her name and model was called a duplicate")
		}
	}
	if !logBackRe.MatchString(`16:21:23.750 [event] {"originator":"d236e8bea0417c530002030f6b317343","source":"builtin","target":"player","text":"Tasha Thomas is back","type":"npc_respawned"}`) ||
		!logSpawnRe.MatchString(`16:21:23.236 [spawn] SPAWN 1048f469dbfdc103 at 1719,40 -> d236e8bea0417c530002030f6b317343`) {
		t.Fatal("the session log lines aren't read")
	}
}
