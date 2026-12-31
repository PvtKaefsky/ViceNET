package main

// (2.5.3) One persistent person, one record, one body: the identity checks around the 2.3.1 lifecycle.
//
// Sandra Fernandez (vn-1473) and Courtney Holloway (vn-1474) were looked at first: two people, met 13 s apart on
// 30 Dec at 03:50, two different entities alive at the same time (both learned Ngoc's name at 03:51:31), the same
// model, saved outfit keys that differ in their first bytes. They are two real people who share a model, not one
// person twice, and nothing here merges or removes either of them. What they showed is that "same model, same look"
// proves nothing, so nothing below ever decides who someone is from a model, a name or clothes.
//
// What is added to the lifecycle (lifecycle.go) and the save chain (persist.go):
//
//   - Connection states. Between the game's hello and the end of the session check (onGameSession), a ped nobody
//     knows gets no new record (no name, no UUID, no bio, no voice): the bodies kept across a ViceNet.exe restart
//     are bound to their people first. Never longer than 20 s: then everything goes on as before.
//   - Spawn provenance. A body ViceNet spawned for a persistent person in this game process belongs to them: it never
//     becomes a stranger with a random name. Their record has lost its body: that body is bound to them again (the same
//     model, checked). They have another body: the extra one gets no record and is logged (never removed on a guess).
//   - Existence answers. EXISTS is Present, Absent or Unknown. A missing, malformed or partial answer is Unknown, and
//     Unknown never means "gone": nobody is spawned again, nobody is marked despawned on it.
//   - Spawn results. A spawn whose binding is refused (someone else's body) is not reported as a success. A spawn the
//     game hasn't answered stays reserved until the game says what became of it, or the game itself restarts.
//   - Outfits. After a persistent person is brought in with their saved outfit, the outfit they actually wear is read
//     back from the game and logged as restored or not (never changed to hide anything).
//   - Duplicate classes (diagnostics): confirmed identity duplicate (ViceNet's own spawn record, as since 2.3.1),
//     confirmed duplicate body (two live bodies ViceNet spawned for one person), possible visual duplicate (only the
//     model and the outfit match). The last is shown, never removed.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ---------------------------------------------------------------- connection states

const (
	IdentOffline      int32 = iota // never connected (tests, the dashboard on its own): as before
	IdentDisconnected              // the game went away: nothing new is made from the last snapshot
	IdentHandshaking               // hello arrived
	IdentReconciling               // the session check is binding the bodies kept across a restart
	IdentReady
)

const identWaitMax = 20 * time.Second

var (
	identState atomic.Int32
	identSince atomic.Int64
)

func setIdentState(st int32) {
	identState.Store(st)
	identSince.Store(time.Now().UnixMilli())
}

func identStateName() string {
	return map[int32]string{IdentOffline: "offline", IdentDisconnected: "disconnected", IdentHandshaking: "handshaking",
		IdentReconciling: "reconciling identities", IdentReady: "ready"}[identState.Load()]
}

// lastKnownGameSession: the game process ViceNet.exe knew last (this run, else the one saved with the chain).
func lastKnownGameSession() string {
	if gs, _ := gameSess.Load().(string); gs != "" {
		return gs
	}
	b, _ := os.ReadFile(entitySessionFile())
	var prev struct {
		GS string `json:"game_session"`
	}
	_ = json.Unmarshal(b, &prev)
	return prev.GS
}

func beginIdentityReconciliation() { setIdentState(IdentReconciling) }

func completeIdentityReconciliation() {
	setIdentState(IdentReady)
	docWrite("lifecycle", "identity reconciliation complete: new people may be recorded again")
}

// identityReconciliationReady: new records may be made. Handshaking / reconciling: not yet (20 s at most).
// Disconnected: not from the last snapshot of a game that went away.
func identityReconciliationReady() bool {
	switch identState.Load() {
	case IdentHandshaking, IdentReconciling, IdentDisconnected:
		return time.Since(time.UnixMilli(identSince.Load())) > identWaitMax && identState.Load() != IdentDisconnected
	}
	return true
}

// ---------------------------------------------------------------- models

// sameVerifiedModel: both model keys known (not empty, not all zeros) and equal. For identity checks; sameModel
// (visit.go) stays as it is for everything else (an unknown key passes there).
func sameVerifiedModel(a, b string) bool {
	a, b = strings.TrimLeft(strings.TrimSpace(a), "0"), strings.TrimLeft(strings.TrimSpace(b), "0")
	return a != "" && b != "" && strings.EqualFold(a, b)
}

// modelDiffers: both model keys known and different (the handle is somebody else's now).
func modelDiffers(a, b string) bool {
	a, b = strings.TrimLeft(strings.TrimSpace(a), "0"), strings.TrimLeft(strings.TrimSpace(b), "0")
	return a != "" && b != "" && !strings.EqualFold(a, b)
}

// ---------------------------------------------------------------- ownership

// spawnOwnerLocked: the persistent person ViceNet spawned this entity for in this game process ("" = none known).
// Caller holds npcMu (spawnedMu is taken inside: nothing takes npcMu while holding spawnedMu).
func spawnOwnerLocked(ent string) string {
	if ent == "" {
		return ""
	}
	gs, _ := gameSess.Load().(string)
	spawnedMu.Lock()
	loadSpawned()
	r, ok := spawned[ent]
	spawnedMu.Unlock()
	if ok && r.GS != "" && r.GS == gs {
		if o := npcs[r.Key]; o != nil && o.VNID != "" && !o.Deceased {
			return r.Key
		}
	}
	savedEntMu.Lock()
	defer savedEntMu.Unlock()
	for key, e := range savedEnts { // kept from the last run, the session check hasn't bound it yet
		if e == ent {
			if o := npcs[key]; o != nil && o.VNID != "" && !o.Deceased {
				return key
			}
		}
	}
	return ""
}

var ownLogMu sync.Mutex
var ownLogged = map[string]time.Time{}

func ownLog(what, text string) {
	ownLogMu.Lock()
	if time.Since(ownLogged[what]) < 5*time.Minute {
		ownLogMu.Unlock()
		return
	}
	ownLogged[what] = time.Now()
	ownLogMu.Unlock()
	docWrite("lifecycle", text)
}

// resolveEntityIdentityLocked: a ped nobody has a record for. Returns the persistent record it is (bound again
// when it had lost its body), or blocked: no new record may be made for it now. Caller holds npcMu.
func resolveEntityIdentityLocked(p Ped) (owner *NPC, blocked bool) {
	if key := spawnOwnerLocked(p.ID); key != "" {
		o := npcs[key]
		switch {
		case o.ID == p.ID:
			return o, false
		case o.ID == "" && sameVerifiedModel(o.ModelKey, p.MK) && !isReplacing(key):
			o.ID = p.ID // ViceNet spawned this body for them and they have no other: theirs again
			byEntity[p.ID] = key
			ownLog("rebind|"+p.ID, fmt.Sprintf("%s (%s): their body %s (spawned for them this game session) was bound to them again", o.Name, o.VNID, p.ID))
			return o, false
		case modelDiffers(o.ModelKey, p.MK):
			// that handle is somebody else's now
		default:
			ownLog("extra|"+p.ID, fmt.Sprintf("%s (%s): entity %s was spawned for them but they have body %s: it gets no record of its own (not removed)", o.Name, o.VNID, p.ID, o.ID))
			return nil, true
		}
	}
	if !identityReconciliationReady() {
		return nil, true
	}
	return nil, false
}

// canCreateNPCRecord: may a new (ambient) record be made for this entity now.
func canCreateNPCRecord(entityID string) bool {
	s := currentWorld()
	p, ok := Ped{}, false
	if s != nil {
		p, ok = s.ped(entityID)
	}
	if !ok {
		p = Ped{ID: entityID}
	}
	npcMu.Lock()
	defer npcMu.Unlock()
	if k, ok := byEntity[entityID]; ok {
		if o := npcs[k]; o != nil && o.VNID != "" && o.ID == entityID {
			return false // a persistent person's body
		}
	}
	o, blocked := resolveEntityIdentityLocked(p)
	return o == nil && !blocked
}

// resolveCanonicalNPCKey: a key, an entity, a UUID or a VNID to the record it is now.
func resolveCanonicalNPCKey(key string) string {
	if strings.HasPrefix(key, "vn-") {
		key = "vn:" + key
	}
	npcMu.Lock()
	defer npcMu.Unlock()
	if n := lookup(key); n != nil {
		return n.Key
	}
	return ""
}

// ---------------------------------------------------------------- existence

type EntityExistenceState int

const (
	EntityUnknown EntityExistenceState = iota
	EntityPresent
	EntityAbsent
)

func (e EntityExistenceState) String() string {
	return [...]string{"unknown", "present", "absent"}[e]
}

// queryEntityExistence: is this person's body still in the game. Present: it exists and isn't another model.
// Absent: the game says it's gone (dead counts), or it is another model now. Unknown: no answer, a bad answer, or
// their body was replaced while asking.
func queryEntityExistence(key, entityID string, expectedGen int) (EntityExistenceState, entInfo) {
	if entityID == "" {
		return EntityUnknown, entInfo{}
	}
	e, ok := lcExists(entityID)
	if !ok {
		return EntityUnknown, e
	}
	if key != "" && entityGenOf(key) != expectedGen {
		return EntityUnknown, e
	}
	if !e.Exists {
		return EntityAbsent, e
	}
	n, _ := personaByKey(key)
	if modelDiffers(e.MK, n.ModelKey) {
		return EntityAbsent, e
	}
	return EntityPresent, e
}

// ---------------------------------------------------------------- outfits

type outfitCheck struct {
	Name, VNID, Entity string
	Saved, Wearing     string
	Match              bool
	Why                string
	At                 time.Time
}

var (
	outfitChkMu  sync.Mutex
	outfitChks   = map[string]outfitCheck{} // persistent key -> the last check
	lcReadOutfit = readOutfit
)

// validateOutfitModel: a saved outfit key is for this model.
func validateOutfitModel(modelKey, outfitMK string) bool {
	return outfitMK == "" || sameModel(outfitMK, modelKey)
}

// verifyRestoredOutfit: what they actually wear after being brought in with their saved outfit, read back from the
// game (OUTFIT) and logged. Nothing is changed.
func verifyRestoredOutfit(key, entityID, saved string) {
	if len(saved) != 24 || entityID == "" {
		return
	}
	time.Sleep(2500 * time.Millisecond)
	n, _ := personaByKey(key)
	if n.ID != entityID {
		return
	}
	c := outfitCheck{Name: n.Name, VNID: n.VNID, Entity: entityID, Saved: strings.ToLower(saved), At: time.Now()}
	if k, ok := lcReadOutfit(entityID); ok {
		c.Wearing = k
		c.Match = k == c.Saved
		if !c.Match {
			c.Why = "the game put another outfit on them than the one saved"
		}
	} else {
		c.Why = "the game didn't say what they wear"
	}
	outfitChkMu.Lock()
	outfitChks[key] = c
	outfitChkMu.Unlock()
	if c.Match {
		docWrite("lifecycle", fmt.Sprintf("%s (%s): outfit restored (%s)", n.Name, n.VNID, c.Saved))
	} else {
		docWrite("lifecycle", fmt.Sprintf("%s (%s): outfit NOT verified: saved %s, wearing %s (%s)", n.Name, n.VNID, c.Saved, firstNonEmpty(c.Wearing, "?"), c.Why))
	}
}

// ---------------------------------------------------------------- duplicate classes (diagnostics)

type IdentityConflict struct {
	Class    string   `json:"class"` // confirmed_identity_duplicate | confirmed_duplicate_body | possible_visual_duplicate
	VNIDs    []string `json:"vn_ids"`
	Names    []string `json:"names"`
	Entities []string `json:"entities,omitempty"`
	Evidence string   `json:"evidence"`
	AutoFix  bool     `json:"auto_repaired"` // only confirmed identity duplicates (ViceNet's own spawn record), as since 2.3.1
}

// scanPersistentIdentityConflicts: every class, for the dashboard. Nothing is changed here.
func scanPersistentIdentityConflicts() []IdentityConflict {
	var out []IdentityConflict
	for _, d := range findDuplicates() {
		out = append(out, IdentityConflict{Class: "confirmed_identity_duplicate", VNIDs: []string{d.Owner.VNID, d.Dup.VNID},
			Names: []string{d.Owner.Name, d.Dup.Name}, Entities: []string{d.Dup.ID},
			Evidence: "ViceNet spawned that body for " + d.Owner.Name + " (its own spawn record)", AutoFix: true})
	}
	// two live bodies ViceNet spawned for one person in this game process
	gs, _ := gameSess.Load().(string)
	s := currentWorld()
	spawnedMu.Lock()
	loadSpawned()
	byKey := map[string][]string{}
	for ent, r := range spawned {
		if r.GS != "" && r.GS == gs {
			byKey[r.Key] = append(byKey[r.Key], ent)
		}
	}
	spawnedMu.Unlock()
	for key, ents := range byKey {
		var live []string
		for _, e := range ents {
			if s != nil {
				if p, ok := s.ped(e); ok && !p.Dead {
					live = append(live, e)
				}
			}
		}
		if len(live) > 1 {
			n, _ := personaByKey(key)
			sort.Strings(live)
			out = append(out, IdentityConflict{Class: "confirmed_duplicate_body", VNIDs: []string{n.VNID}, Names: []string{n.Name},
				Entities: live, Evidence: "ViceNet spawned each of these bodies for them in this game session"})
		}
	}
	// the same model and the same saved outfit: shown only
	all := personas()
	for i := 0; i < len(all); i++ {
		for j := i + 1; j < len(all); j++ {
			a, b := all[i], all[j]
			if !sameVerifiedModel(a.ModelKey, b.ModelKey) || len(a.Outfit) != 24 || len(b.Outfit) != 24 {
				continue
			}
			if a.Outfit[8:] != b.Outfit[8:] {
				continue
			}
			out = append(out, IdentityConflict{Class: "possible_visual_duplicate", VNIDs: []string{a.VNID, b.VNID}, Names: []string{a.Name, b.Name},
				Evidence: "only the model and the saved outfit match: not proof they are one person; never removed"})
		}
	}
	return out
}

func identityDiag() map[string]any {
	outfitChkMu.Lock()
	oc := []outfitCheck{}
	for _, c := range outfitChks {
		oc = append(oc, c)
	}
	outfitChkMu.Unlock()
	sort.Slice(oc, func(i, j int) bool { return oc[i].At.After(oc[j].At) })
	gs, _ := gameSess.Load().(string)
	return map[string]any{"state": identStateName(), "game_session": gs, "conflicts": scanPersistentIdentityConflicts(), "outfit_checks": oc}
}

func webIdentity253(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/identity/diagnostics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(identityDiag())
	})
}
