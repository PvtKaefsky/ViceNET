package main

// (2.3.1) One persistent NPC, one body in the game.
//
// Tasha Thomas came back five times in one evening as five people (Mariela, Monica, Quiana, Lucia, and herself).
// Every time ViceNet.exe was started again while the game kept running, the save loader treated it as a new game:
// it cleared every persistent person's entity, so her body that was still standing next to you looked like a
// stranger. That stranger got a random name and a record of its own (and, following you, was kept as persistent),
// and the after-load restore spawned a new Tasha. This file is the fix and the guard around it:
//
//   - The game session. ViceNet.asi makes a session id once per game process and sends it with hello. The entity
//     each persistent person had is kept with the save; it's only thrown away when the game itself restarted
//     (another session id). ViceNet.exe restarting, or the pipe reconnecting, keeps everyone's body.
//   - One lifecycle per person (the same lock as recalls: recallLocks). Every system that brings a persistent
//     person into the world goes through spawnPersonAt, and it does the existence check, the spawn, and the binding
//     of the new entity under that lock. A person whose body still exists gets that body (an active companion keeps
//     theirs: nobody spawns them at work or at home while they're with you); only a body the game says is gone (or
//     is another model now) is replaced.
//   - Spawn operations. A persistent person's spawn carries an operation id and the game session; the plugin
//     answers the same operation twice with the first result. A spawn that timed out isn't "failed": it's
//     pending until the plugin says what became of it, and nothing else spawns them meanwhile. A spawn that turns
//     out to have worked after all is bound to them if they still have no body, and removed if they do.
//   - Entity ownership. A body belongs to one persistent person: linking it to a second one is refused, and a live
//     body is only replaced through a replacement (an outfit swap, Fix face).
//   - Reconciliation. Bodies ViceNet itself spawned for someone (recorded, and read back from the session logs for
//     earlier ones) that became separate persistent people are recognised as duplicates: the extra body is removed
//     from the game and its record is no longer persistent. The real person keeps everything.
//
// Runtime states only: nothing here goes into a prompt.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	LifeActive     = "ACTIVE"
	LifeSpawning   = "SPAWNING"
	LifeInit       = "INITIALIZING"
	LifeUnavail    = "TEMPORARILY_UNAVAILABLE"
	LifeDespawned  = "DESPAWNED"
	LifeReplacing  = "REPLACING"
	LifeDeceased   = "DECEASED"
	pendingOpLimit = 2 * time.Minute
)

type lifeRec struct {
	State   string    `json:"state"`
	Entity  string    `json:"entity,omitempty"`
	Op      string    `json:"op,omitempty"`
	Since   time.Time `json:"since"`
	Caller  string    `json:"caller,omitempty"`
	Pending bool      `json:"pending,omitempty"` // a spawn whose result the plugin hasn't given yet
}

var (
	lifeMu    sync.Mutex
	lives     = map[string]*lifeRec{} // persistent key -> lifecycle
	replacing = map[string]string{}   // key -> the body being replaced (an intentional replacement)
	opSeq     atomic.Int64
	gameSess  atomic.Value // string: the game process's session id (from hello)
)

func lifeSet(key, state, ent, op, caller string, pending bool) {
	lifeMu.Lock()
	lives[key] = &lifeRec{State: state, Entity: ent, Op: op, Since: time.Now(), Caller: caller, Pending: pending}
	lifeMu.Unlock()
}

func lifeOf(key string) lifeRec {
	lifeMu.Lock()
	defer lifeMu.Unlock()
	if l := lives[key]; l != nil {
		return *l
	}
	return lifeRec{}
}

// spawnBlocked: a spawn of theirs is still being made or resolved (SPAWNING / INITIALIZING with an open operation).
func spawnBlocked(key string) (lifeRec, bool) {
	// (2.5.3) a timed-out spawn is unresolved, not failed: reserved until the game says what became of it (or the
	// game itself restarts, which clears every lifecycle), never just because two minutes went by
	l := lifeOf(key)
	return l, l.Pending
}

var helloAt atomic.Int64 // unix ms of the last game connection

// lifeTransient: their body is being brought in, swapped, or re-found after a connection (lock-free of npcMu).
func lifeTransient(key string) bool {
	if time.Since(time.UnixMilli(helloAt.Load())) < 45*time.Second {
		return true
	}
	lifeMu.Lock()
	defer lifeMu.Unlock()
	l := lives[key]
	if l == nil || time.Since(l.Since) > 20*time.Second {
		return false
	}
	switch l.State {
	case LifeSpawning, LifeInit, LifeUnavail, LifeReplacing:
		return true
	}
	return false
}

// beginReplace: an intentional replacement of someone's live body (an outfit swap, Fix face): the new body may
// be linked while the old one still exists; the caller removes the old one. The returned func ends it.
func beginReplace(key, old string) func() {
	lifeMu.Lock()
	replacing[key] = old
	if l := lives[key]; l != nil {
		l.State = LifeReplacing
	}
	lifeMu.Unlock()
	return func() {
		lifeMu.Lock()
		delete(replacing, key)
		lifeMu.Unlock()
	}
}

func isReplacing(key string) bool {
	lifeMu.Lock()
	defer lifeMu.Unlock()
	_, ok := replacing[key]
	return ok
}

// lifeLock: their one lifecycle lock (the recall lock), for a replacement that spawns their new body itself (an
// outfit swap, Fix face): nothing else spawns or recalls them meanwhile.
func lifeLock(n NPC) func() {
	if n.VNID == "" {
		return func() {}
	}
	mu, _ := recallLocks.LoadOrStore(n.VNID, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	return mu.(*sync.Mutex).Unlock
}

// callerOf: the subsystem (file and function) that asked, for the logs.
func callerOf(skip int) string {
	for i := skip; i < skip+6; i++ {
		pc, file, line, ok := runtime.Caller(i)
		if !ok {
			break
		}
		f := filepath.Base(file)
		if f == "lifecycle.go" || f == "visit.go" && strings.HasSuffix(runtime.FuncForPC(pc).Name(), "spawnPersonAt") {
			continue
		}
		name := runtime.FuncForPC(pc).Name()
		if i := strings.LastIndex(name, "."); i >= 0 {
			name = name[i+1:]
		}
		return fmt.Sprintf("%s:%d %s", f, line, name)
	}
	return "unknown"
}

func spawnLog(n NPC, caller, prev, exists, op, newEnt, reason, retry string, prevented bool) {
	parts := []string{fmt.Sprintf("%s (uuid %s, %s)", n.Name, firstNonEmpty(n.UUID, "-"), firstNonEmpty(n.VNID, "-")), "by " + caller}
	if prev != "" {
		parts = append(parts, "previous entity "+prev)
	}
	if exists != "" {
		parts = append(parts, "game says: "+exists)
	}
	if op != "" {
		parts = append(parts, "op "+op)
	}
	if newEnt != "" {
		parts = append(parts, fmt.Sprintf("new entity %s (generation %d)", newEnt, entityGenOf(n.Key)))
	}
	if reason != "" {
		parts = append(parts, "reason: "+reason)
	}
	if retry != "" {
		parts = append(parts, "retry: "+retry)
	}
	if prevented {
		parts = append(parts, "DUPLICATE SPAWN PREVENTED")
	}
	docWrite("lifecycle", strings.Join(parts, " · "))
}

var (
	errWithPlayer   = errors.New("they're with you right now: their own body is used, never a second one")
	errSpawnPending = errors.New("a spawn of them is still being resolved with the game: not asked for again")
	errBodyUnknown  = errors.New("the game didn't answer whether their body is still there: not spawned again")
)

// test hooks: the game's answers
var (
	lcExists = func(id string) (entInfo, bool) { return entityInfo(id) }
	lcSpawn  = func(mk string, x, y, z, h float64, outfit, op string) (string, error) {
		return spawnAtOp("SPAWN", mk, x, y, z, h, outfit, op)
	}
	lcSpawnOp = spawnOpState
)

// spawnPersonGuarded: the one way a persistent person is brought into the world (spawnPersonAt). fromRecall: the
// recall itself (which already holds their lock and checked their body).
func spawnPersonGuarded(n NPC, x, y, z, h float64, caller string, fromRecall bool) (string, error) {
	if n.VNID == "" {
		return spawnPersonRaw(n, x, y, z, h)
	}
	if !fromRecall {
		mu, _ := recallLocks.LoadOrStore(n.VNID, &sync.Mutex{})
		mu.(*sync.Mutex).Lock()
		defer mu.(*sync.Mutex).Unlock()
	}
	cur := n
	if r, ok := personaByKey(n.Key); ok {
		cur = r // never a stale copy
	}
	if cur.Deceased {
		lifeSet(cur.Key, LifeDeceased, "", "", caller, false)
		return "", errors.New(cur.Name + " is dead")
	}
	repl := isReplacing(cur.Key)
	if l, busy := spawnBlocked(cur.Key); busy && !repl {
		spawnLog(cur, caller, cur.ID, "", l.Op, "", "", "", true)
		return "", errSpawnPending
	}
	if cur.ID != "" && !repl {
		e, known := lcExists(cur.ID)
		switch {
		case !known:
			spawnLog(cur, caller, cur.ID, "no answer", "", "", "", "", true)
			lifeSet(cur.Key, LifeUnavail, cur.ID, "", caller, false)
			return "", errBodyUnknown
		case e.Exists && !modelDiffers(e.MK, cur.ModelKey): // (2.5.3) an unknown model key isn't "another model"
			if (cur.Following || cur.Guard) && !fromRecall {
				spawnLog(cur, caller, cur.ID, "exists (with you)", "", "", "", "", true)
				return "", errWithPlayer
			}
			if math.Hypot(e.X-x, e.Y-y) > 60 {
				placePed(cur.ID, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z))
			}
			spawnLog(cur, caller, cur.ID, "exists", "", "", "their own body is used", "", true)
			lifeSet(cur.Key, LifeActive, cur.ID, "", caller, false)
			return cur.ID, nil
		case e.Exists:
			spawnLog(cur, caller, cur.ID, "another model now ("+e.MK+")", "", "", "", "", false)
		default:
			spawnLog(cur, caller, cur.ID, "gone", "", "", "", "", false)
		}
	}
	if uniqueCharacter(cur) {
		return spawnPersonRaw(cur, x, y, z, h)
	}
	if cur.ModelKey == "" {
		return "", errors.New(cur.Name + " has no recorded model")
	}
	op := fmt.Sprintf("%s.%d.%d", strings.TrimPrefix(cur.VNID, "vn-"), time.Now().UnixMilli()%1e8, opSeq.Add(1))
	lifeSet(cur.Key, LifeSpawning, "", op, caller, true)
	reason := "no body in the game"
	if repl {
		reason = "replacing their body"
	}
	id, err := lcSpawn(cur.ModelKey, x, y, z, h, outfitFor(cur), op)
	if errors.Is(err, errSpawnPending) {
		spawnLog(cur, caller, cur.ID, "", op, "", reason, "the game hasn't said whether it made them: resolved later, not spawned again", false)
		go resolveLateSpawn(cur, op, caller)
		return "", err
	}
	if err != nil {
		lifeSet(cur.Key, LifeDespawned, "", "", caller, false)
		spawnLog(cur, caller, cur.ID, "", op, "", reason, "failed: "+err.Error(), false)
		return "", err
	}
	noteSpawned(id, cur.Key, op) // (2.5.3) first: the body is theirs by provenance even before it is bound
	// checked above, under their lock: the old body is gone (or being replaced on purpose)
	if !linkReplace(cur.Key, id) {
		// (2.5.3) refused (someone else's body, or theirs is still there): not a success. The new body stays theirs
		// by its spawn record (it never gets a record of its own) and is left as it is.
		lifeSet(cur.Key, LifeUnavail, cur.ID, op, caller, false)
		spawnLog(cur, caller, cur.ID, "", op, id, reason, "the game made them but the body couldn't be bound to them", true)
		return "", fmt.Errorf("%s: the new body couldn't be bound to them", cur.Name)
	}
	lifeSet(cur.Key, LifeInit, id, op, caller, false)
	spawnLog(cur, caller, cur.ID, "", op, id, reason, "", false)
	if o := outfitFor(cur); o != "" {
		go verifyRestoredOutfit(cur.Key, id, o) // (2.5.3) what they really wear now, logged
	}
	return id, nil
}

// spawnAtOp: a person's spawn with an operation id. A timeout isn't a failure: the plugin is asked what became of
// the operation; still being made: errSpawnPending.
func spawnAtOp(cmd, mk string, x, y, z, h float64, outfit, op string) (string, error) {
	if mk == "" {
		return "", errors.New("no model key")
	}
	gs, _ := gameSess.Load().(string)
	req, ch := newReq()
	args := []string{cmd, req, mk, fmt.Sprintf("%.2f,%.2f,%.2f", x, y, z), fmt.Sprintf("%.3f", h), firstNonEmpty(outfit, "-")}
	if op != "" {
		args = append(args, "op="+op+"@"+gs)
	}
	sendCmd(args...)
	b, err := awaitReply(req, ch, 12*time.Second)
	if err != nil {
		if op == "" {
			return "", err
		}
		for t0 := time.Now(); time.Since(t0) < 15*time.Second; time.Sleep(time.Second) {
			st, id, why := lcSpawnOp(op)
			switch st {
			case "done":
				if id != "" {
					docWrite("spawn", fmt.Sprintf("%s %s at %.0f,%.0f -> %s (op %s, answered late)", cmd, mk, x, y, id, op))
					return id, nil
				}
				return "", errors.New(firstNonEmpty(why, "spawn failed"))
			case "unknown":
				return "", errors.New("the game never got the request (nothing was made)")
			}
		}
		return "", errSpawnPending
	}
	var r spawnReply
	_ = json.Unmarshal(b, &r)
	if !r.OK || r.ID == "" {
		if strings.HasPrefix(r.Why, "pending") {
			return "", errSpawnPending
		}
		return "", errors.New(firstNonEmpty(r.Why, "unknown"))
	}
	docWrite("spawn", fmt.Sprintf("%s %s at %.0f,%.0f -> %s (op %s)", cmd, mk, x, y, r.ID, firstNonEmpty(op, "-")))
	return r.ID, nil
}

// spawnOpState: what the plugin says became of a spawn operation: pending, done (with the entity), unknown.
func spawnOpState(op string) (string, string, string) {
	req, ch := newReq()
	sendCmd("SPAWNOP", req, op)
	b, err := awaitReply(req, ch, 3*time.Second)
	if err != nil {
		return "noanswer", "", ""
	}
	var r struct {
		State string `json:"state"`
		OK    bool   `json:"ok"`
		ID    string `json:"id"`
		Why   string `json:"why"`
	}
	_ = json.Unmarshal(b, &r)
	return r.State, r.ID, r.Why
}

// resolveLateSpawn: a spawn whose answer didn't come in time. Made after all: theirs if they still have no body,
// otherwise removed (ViceNet's own extra copy). Never made: their lifecycle is free again.
func resolveLateSpawn(n NPC, op, caller string) {
	gs0, _ := gameSess.Load().(string)
	resolved := false
	defer func() {
		if !resolved {
			return // (2.5.3) still unresolved: stays reserved (a new game session clears it)
		}
		lifeMu.Lock()
		if l := lives[n.Key]; l != nil && l.Op == op {
			l.Pending = false
		}
		lifeMu.Unlock()
	}()
	said := false
	for t0 := time.Now(); ; {
		wait := 2 * time.Second
		if time.Since(t0) > pendingOpLimit {
			wait = 10 * time.Second
			if !said {
				said = true
				spawnLog(n, caller, "", "", op, "", "", "still unresolved after 2 minutes: kept reserved until the game says what became of it", false)
			}
		}
		time.Sleep(wait)
		if gs, _ := gameSess.Load().(string); gs != gs0 {
			return // the game itself restarted: that world is gone (onGameSession cleared their lifecycle)
		}
		if l := lifeOf(n.Key); l.Op != op {
			return // their lifecycle moved on (cleared, dead, a new operation)
		}
		st, id, why := lcSpawnOp(op)
		if st == "unknown" || st == "done" {
			resolved = true
		}
		switch st {
		case "unknown":
			lifeSet(n.Key, LifeDespawned, "", "", caller, false)
			spawnLog(n, caller, "", "", op, "", "", "the game says it never made them", false)
			return
		case "done":
			if id == "" {
				lifeSet(n.Key, LifeDespawned, "", "", caller, false)
				spawnLog(n, caller, "", "", op, "", "", "failed: "+why, false)
				return
			}
			mu, _ := recallLocks.LoadOrStore(n.VNID, &sync.Mutex{})
			mu.(*sync.Mutex).Lock()
			cur, _ := personaByKey(n.Key)
			keep := cur.ID == "" || cur.ID == id
			if !keep {
				if st, _ := queryEntityExistence(cur.Key, cur.ID, entityGenOf(cur.Key)); st == EntityAbsent {
					keep = true // (2.5.3) the game says their bound body is gone: the late one is them
				}
			}
			noteSpawned(id, n.Key, op)
			if cur.Deceased || cur.VNID == "" {
				// (2.5.3) died or let go meanwhile: the late body isn't bound to anyone
				despawnPed(id)
				spawnLog(n, caller, cur.ID, "", op, id, "", "the spawn that timed out worked after all, but they are dead or no longer kept: removed", true)
			} else if keep && !linkReplace(n.Key, id) { // checked: no other body of theirs
				lifeSet(n.Key, LifeUnavail, cur.ID, "", caller, false)
				spawnLog(n, caller, cur.ID, "", op, id, "", "the spawn that timed out worked after all, but the body couldn't be bound to them: left as it is", false)
			} else if keep {
				keepAlive(id)
				lifeSet(n.Key, LifeInit, id, op, caller, false)
				spawnLog(n, caller, "", "", op, id, "the spawn that timed out worked after all", "", false)
			} else {
				despawnPed(id)
				spawnLog(n, caller, cur.ID, "exists", op, id, "", "the spawn that timed out worked after all, but they have a body: the late copy was removed", true)
			}
			mu.(*sync.Mutex).Unlock()
			return
		}
	}
}

// ---------------------------------------------------------------- the game session

func entitySessionFile() string { return filepath.Join(chainDir(), "entity_session.json") }

var (
	savedEntMu sync.Mutex
	savedEnts  = map[string]string{} // persistent key -> the entity they had when ViceNet.exe last saved
	loadedEnts = map[string]string{} // the same, kept for the duplicate check (never cleared)
)

// stashSavedEntity: at load, under npcMu: kept aside until the game says which session it is.
func stashSavedEntity(key, ent string) {
	if ent == "" {
		return
	}
	savedEntMu.Lock()
	savedEnts[key] = ent
	loadedEnts[key] = ent
	savedEntMu.Unlock()
}

// onGameSession: hello's session id. The same game process as when ViceNet.exe last ran: everyone keeps the body
// they had. Another one (the game restarted): last session's entities mean nothing, as before.
func onGameSession(gs string) {
	beginIdentityReconciliation() // (2.5.3) identity253.go
	defer completeIdentityReconciliation()
	prevB, _ := os.ReadFile(entitySessionFile())
	var prev struct {
		GS string `json:"game_session"`
	}
	_ = json.Unmarshal(prevB, &prev)
	helloAt.Store(time.Now().UnixMilli())
	old, _ := gameSess.Load().(string)
	gameSess.Store(gs)
	if b, err := json.Marshal(map[string]any{"game_session": gs, "at": time.Now()}); err == nil {
		_ = os.MkdirAll(chainDir(), 0o755)
		_ = os.WriteFile(entitySessionFile(), b, 0o644)
	}
	same := gs != "" && (gs == prev.GS || gs == old)
	savedEntMu.Lock()
	saved := savedEnts
	savedEnts = map[string]string{}
	savedEntMu.Unlock()
	if old != "" && gs != old {
		// the game restarted while ViceNet.exe kept running: last session's bodies are gone
		npcMu.Lock()
		for _, n := range npcs {
			if n.VNID != "" && n.ID != "" {
				if byEntity[n.ID] == n.Key {
					delete(byEntity, n.ID)
				}
				n.ID, n.Despawned = "", true
			}
		}
		npcMu.Unlock()
		lifeMu.Lock()
		lives = map[string]*lifeRec{}
		lifeMu.Unlock()
		docWrite("lifecycle", "the game restarted (new session "+gs+"): last session's bodies are gone")
		return
	}
	if !same || len(saved) == 0 {
		return
	}
	kept := 0
	npcMu.Lock()
	for key, ent := range saved {
		n := npcs[key]
		if n == nil || n.VNID == "" || n.ID != "" || n.Deceased {
			continue
		}
		if o, ok := byEntity[ent]; ok && o != key {
			if on := npcs[o]; on != nil && on.VNID != "" {
				continue // somebody else's body: never two people on one
			}
			delete(npcs, o) // a throwaway record made for that body meanwhile
		}
		n.ID = ent
		byEntity[ent] = key
		kept++
	}
	npcMu.Unlock()
	for key, ent := range saved {
		lifeSet(key, LifeUnavail, ent, "", "restart", false)
	}
	if kept > 0 {
		docWrite("lifecycle", fmt.Sprintf("ViceNet.exe restarted while the game kept running (session %s): %d persistent people keep the body they had", gs, kept))
	}
}

// ---------------------------------------------------------------- what ViceNet spawned, and duplicates

type spawnedRec struct {
	Key  string    `json:"key"`
	Name string    `json:"name"`
	Op   string    `json:"op,omitempty"`
	GS   string    `json:"game_session,omitempty"`
	At   time.Time `json:"at"`
}

var (
	spawnedMu sync.Mutex
	spawned   map[string]spawnedRec // entity -> whom ViceNet spawned it for
)

func spawnedFile() string { return filepath.Join(chainDir(), "spawned_bodies.json") }

func loadSpawned() {
	if spawned != nil {
		return
	}
	spawned = map[string]spawnedRec{}
	if b, err := os.ReadFile(spawnedFile()); err == nil {
		_ = json.Unmarshal(b, &spawned)
	}
}

func saveSpawnedLocked() {
	// the last 400 are kept
	if len(spawned) > 400 {
		type kv struct {
			k string
			v spawnedRec
		}
		var l []kv
		for k, v := range spawned {
			l = append(l, kv{k, v})
		}
		sort.Slice(l, func(i, j int) bool { return l[i].v.At.After(l[j].v.At) })
		spawned = map[string]spawnedRec{}
		for _, x := range l[:400] {
			spawned[x.k] = x.v
		}
	}
	if b, err := json.Marshal(spawned); err == nil {
		_ = os.MkdirAll(chainDir(), 0o755)
		_ = os.WriteFile(spawnedFile(), b, 0o644)
	}
}

// noteSpawned: ViceNet made this body for this person.
func noteSpawned(ent, key, op string) {
	n, _ := personaByKey(key)
	gs, _ := gameSess.Load().(string)
	spawnedMu.Lock()
	loadSpawned()
	spawned[ent] = spawnedRec{Key: key, Name: n.Name, Op: op, GS: gs, At: time.Now()}
	saveSpawnedLocked()
	spawnedMu.Unlock()
}

var (
	logSpawnRe = regexp.MustCompile(`\[spawn\] SPAWN ([0-9a-fA-F]+) at [-0-9.,]+ -> ([0-9a-f]{32})`)
	logBackRe  = regexp.MustCompile(`"originator":"([0-9a-f]{32})".*"text":"(.+) is back","type":"npc_respawned"`)
)

// backfillSpawnedFromLogs: bodies ViceNet spawned before 2.3.1 kept this record, read from the session logs: a
// SPAWN line answered with an entity, then "<name> is back" for that very entity. Only ViceNet's own words count.
func backfillSpawnedFromLogs() int {
	if docDir == "" {
		return 0
	}
	files, _ := filepath.Glob(filepath.Join(docDir, "session-*[0-9].log"))
	sort.Strings(files)
	if len(files) > 40 {
		files = files[len(files)-40:]
	}
	byName := map[string]string{}
	for _, n := range personas() {
		byName[n.Name] = n.Key
	}
	added := 0
	spawnedMu.Lock()
	defer spawnedMu.Unlock()
	loadSpawned()
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		made := map[string]bool{}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			if m := logSpawnRe.FindStringSubmatch(line); m != nil {
				made[m[2]] = true
				continue
			}
			if m := logBackRe.FindStringSubmatch(line); m != nil && made[m[1]] {
				if key := byName[m[2]]; key != "" {
					if _, ok := spawned[m[1]]; !ok {
						spawned[m[1]] = spawnedRec{Key: key, Name: m[2], At: time.Now()}
						added++
					}
				}
			}
		}
		fh.Close()
	}
	if added > 0 {
		saveSpawnedLocked()
	}
	return added
}

type dupFound struct {
	Dup, Owner NPC
}

// findDuplicates: persistent records sitting on a body ViceNet spawned for SOMEONE ELSE (the same model): that
// body was that someone, and the record is a copy of them under a made-up name. Never decided by name or look.
func findDuplicates() []dupFound {
	spawnedMu.Lock()
	loadSpawned()
	reg := map[string]spawnedRec{}
	for k, v := range spawned {
		reg[k] = v
	}
	spawnedMu.Unlock()
	var out []dupFound
	all := personas()
	byKey := map[string]NPC{}
	for _, n := range all {
		byKey[n.Key] = n
	}
	savedEntMu.Lock()
	loaded := map[string]string{}
	for k, v := range loadedEnts {
		loaded[k] = v
	}
	savedEntMu.Unlock()
	for _, n := range all {
		ent := firstNonEmpty(n.ID, loaded[n.Key])
		if ent == "" {
			continue
		}
		r, ok := reg[ent]
		if !ok || r.Key == n.Key {
			continue
		}
		owner, ok := byKey[r.Key]
		if !ok || !sameVerifiedModel(owner.ModelKey, n.ModelKey) || (owner.ID != "" && owner.ID == ent) { // (2.5.3) both models known
			continue
		}
		if !n.FirstSeen.IsZero() && !r.At.IsZero() && r.GS != "" && n.FirstSeen.Before(r.At.Add(-time.Minute)) {
			continue // their record is older than that spawn: someone else entirely
		}
		out = append(out, dupFound{n, owner})
	}
	return out
}

// reconcileDuplicates: each duplicate is let go: no longer with you, their extra body removed from the game (only
// one ViceNet spawned, in this game session, with the right model), their record no longer persistent (kept two
// hours like anyone, then gone). No death, no relationship change. The real person keeps everything.
func reconcileDuplicates() int {
	d := findDuplicates()
	if len(d) == 0 {
		return 0
	}
	var keys []string
	for _, x := range d {
		dup := x.Dup
		if dup.Following || dup.Guard {
			setFollowing(dup.Key, false, false)
		}
		// their body is removed only when it's from this game session (their entity was kept across a ViceNet.exe
		// restart): after the game itself restarted, that handle may be anybody now
		if dup.ID != "" && x.Owner.ID != dup.ID {
			if e, ok := lcExists(dup.ID); ok && e.Exists && sameModel(e.MK, dup.ModelKey) {
				despawnPed(dup.ID)
			}
		}
		keys = append(keys, dup.Key)
		docWrite("lifecycle", fmt.Sprintf("duplicate removed: %s (%s, entity %s) was a body ViceNet spawned for %s (%s): their record is no longer persistent; %s keeps everything",
			dup.Name, dup.VNID, dup.ID, x.Owner.Name, x.Owner.VNID, x.Owner.Name))
	}
	backupBeforeClear()
	n, _ := unpersistNPCs(keys)
	if n > 0 {
		names := []string{}
		for _, x := range d {
			names = append(names, x.Dup.Name)
		}
		publish("system", "", fmt.Sprintf("Removed %d duplicate(s) of your companion: %s", n, joinNames(names)), nil)
	}
	return n
}

// lifecycleStartup: once per game connection, after the session is known and the world is in.
func lifecycleStartup() {
	if n := backfillSpawnedFromLogs(); n > 0 {
		docWrite("lifecycle", fmt.Sprintf("%d bodies ViceNet spawned earlier read back from the session logs", n))
	}
	reconcileDuplicates()
}
