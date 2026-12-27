package main

// (2.2.65) Two lighter things than clearing someone, on the NPCs page (one person, the ones you select, or all):
//   - Remove persistent: they're an ordinary person again. Their name, face, bio and memories stay for as long as
//     the game keeps them (two hours after they were last seen, like anyone), then they're gone. Kept again before
//     that, they get their old ViceNet ID back, and with it everything that names them by it.
//   - Erase memories: who they are stays (name, face, bio, home, job, family), what they remember goes: memories,
//     conversations, diary, thoughts, what they saw and heard. Their relationships and your texts with them too,
//     when that's ticked.
// The save chain's files are copied first (before_clear/, the last five).

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type npcSkipped struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Why  string `json:"why"`
}

// npcRecordsFor: the records behind keys or UUIDs, sorted by name.
func npcRecordsFor(keys []string) []NPC {
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	npcMu.Lock()
	defer npcMu.Unlock()
	var out []NPC
	for k, n := range npcs {
		if want[k] || (n.UUID != "" && want[n.UUID]) {
			out = append(out, *n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name+out[i].Key < out[j].Name+out[j].Key })
	return out
}

const clearBackups = 5

// backupBeforeClear: the save chain's people as they are now, copied aside.
func backupBeforeClear() string {
	saveNPCStore()
	saveMemories()
	saveRelations()
	root := filepath.Join(chainDir(), "before_clear")
	dir := filepath.Join(root, time.Now().Format("2006-01-02_150405.000"))
	if os.MkdirAll(dir, 0o755) != nil {
		return ""
	}
	n := 0
	for _, f := range []string{npcStorePath(), memFile(), relFile(), phoneFile(), chainFile(), worldFile(), socialFile(), sxFile(), raFile()} {
		b, err := os.ReadFile(f)
		if err == nil && os.WriteFile(filepath.Join(dir, filepath.Base(f)), b, 0o644) == nil {
			n++
		}
	}
	if es, err := os.ReadDir(root); err == nil { // (sorted by name: by time)
		for i := 0; i < len(es)-clearBackups; i++ {
			_ = os.RemoveAll(filepath.Join(root, es[i].Name()))
		}
	}
	if n == 0 {
		return ""
	}
	return dir
}

// unpersistNPCs: they're not persistent any more. Someone with you, on your payroll or in a mission that's under
// way is left as they are, with why.
func unpersistNPCs(keys []string) (int, []npcSkipped) {
	skipped := []npcSkipped{}
	onPayroll := map[string]bool{}
	for _, e := range activeEmployees() {
		onPayroll[e.Key] = true
	}
	s := currentWorld()
	type moved struct {
		from, to, ent, vn, name string
	}
	var done []moved
	var todo []NPC // decided before persistMu: the missions have their own lock
	for _, n := range npcRecordsFor(keys) {
		why := ""
		switch {
		case n.VNID == "":
			why = "not persistent"
		case n.Following || n.Guard:
			why = "with you right now"
		case onPayroll[n.Key]:
			why = "on your payroll (fire them first)"
		case questKeepsThem(n.VNID):
			why = "in a mission that's under way"
		}
		if why != "" {
			skipped = append(skipped, npcSkipped{n.Key, n.Name, why})
			continue
		}
		todo = append(todo, n)
	}
	persistMu.Lock()
	for _, n := range todo {
		here := false
		var p Ped
		if s != nil && n.ID != "" {
			p, here = s.ped(n.ID)
		}
		npcMu.Lock()
		r := npcs[n.Key]
		if r == nil || r.VNID == "" {
			npcMu.Unlock()
			continue
		}
		to := r.Key
		if r.PCHash == "" { // back under an ordinary key: their entity when they're about, else their own UUID
			to = "was:" + firstNonEmpty(r.UUID, r.VNID)
			if here && npcs[r.ID] == nil {
				to = r.ID
			}
			delete(npcs, r.Key)
			npcs[to] = r
		}
		if r.ID != "" && byEntity[r.ID] == r.Key {
			if here {
				byEntity[r.ID] = to
			} else {
				delete(byEntity, r.ID)
			}
		}
		done = append(done, moved{r.Key, to, r.ID, r.VNID, r.Name})
		r.WasVN, r.VNID = r.VNID, ""
		r.Persistent = r.PCHash != ""
		r.PersistedAt = time.Time{}
		r.KeptOff, r.KeptOffAt = true, time.Now()
		if here {
			r.Model, r.Male = p.Model, p.Male // what an ordinary person is recognised by
		} else {
			r.ID = ""
		}
		r.Key = to
		npcMu.Unlock()
	}
	persistMu.Unlock()
	if len(done) == 0 {
		return 0, skipped
	}
	vns := map[string]bool{}
	for _, m := range done {
		vns[m.vn] = true
		if m.ent != "" {
			sendCmd("ACT", "release", m.ent, noID, "") // the game may take them away again
		}
		if m.from != m.to {
			rekeyMemories(m.from, m.to)
			rekeyRelations(m.from, m.to)
		}
		pk, _, _ := pairKey(m.to, "player")
		relMu.Lock()
		if r := rels[pk]; r != nil {
			r.Contact = false // only persistent people are in your contacts
		}
		relMu.Unlock()
		docWrite("persist", m.vn+" "+m.name+" isn't persistent any more")
	}
	froms := make([]string, 0, len(done))
	for _, m := range done {
		froms = append(froms, m.from)
	}
	nemRemove("keys", froms, false) // only people ViceNet keeps can come back for the player
	worldLeft(vns, false)
	saveNPCStore()
	saveRelations()
	saveMemories()
	return len(done), skipped
}

// worldLeft: people ViceNet doesn't keep any more: out of the World Registry's organizations and offices. With
// forGood, a registry person who had become a full character is only a registry person again (otherwise the link stays, for when they're kept
// again).
func worldLeft(vns map[string]bool, forGood bool) {
	if len(vns) == 0 || !C().WorldRegistry {
		return
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	changed := false
	for _, a := range wr.Affils {
		if vns[a.ActorID] && a.Ended == "" {
			a.Ended, a.EndedWhy, changed = wrNow(), "cleared", true
		}
	}
	for _, a := range wr.Actors {
		if forGood && a.ResolvedVN != "" && vns[a.ResolvedVN] {
			a.ResolvedVN, changed = "", true
			a.Revision++
		}
	}
	for _, o := range wr.Offices {
		if vns[o.HolderID] {
			o.HolderID, changed = "", true
			bumpRevisionLocked("government_office", o.ID)
		}
	}
	for _, o := range wr.Orgs {
		if vns[o.LeaderID] {
			o.LeaderID, o.Vacant, changed = "", true, true
			bumpRevisionLocked("organization", o.ID)
		}
	}
	for vn := range vns {
		if _, ok := wr.Identified[vn]; ok {
			delete(wr.Identified, vn)
			changed = true
		}
	}
	if changed {
		saveWorldLocked()
	}
}

// forgetNPCs: what these people remember is gone; who they are stays. rel: their relationships too (how close they
// are to you and to others, whose names they know, being your contact); texts: your message threads with them.
func forgetNPCs(keys []string, rel, texts bool) int {
	l := npcRecordsFor(keys)
	if len(l) == 0 {
		return 0
	}
	gone := map[string]bool{}
	for _, n := range l {
		gone[n.Key] = true
	}
	inPair := func(k string) bool { // "a|b"
		a, b, _ := strings.Cut(k, "|")
		return gone[a] || gone[b]
	}
	memMu.Lock()
	for k := range gone {
		delete(memories, k)
		delete(pending, k)
	}
	memDirty = true
	memMu.Unlock()
	npcMu.Lock()
	for k := range gone {
		n := npcs[k]
		if n == nil {
			continue
		}
		n.Memories, n.History, n.Summarized = nil, nil, 0
		n.Diary, n.DiaryUpTo, n.Thoughts, n.Together = nil, 0, nil, nil
		n.KnownDeaths, n.PlayerSaid, n.AskedPlayer = nil, nil, nil
		n.LastTalk = time.Time{}
		if rel {
			n.KnowsName, n.Nicknames, n.Numbers = false, nil, nil
		}
	}
	npcMu.Unlock()
	anchorMu.Lock() // where the prompt's block of their conversation began
	for k := range gone {
		delete(anchors, k)
		delete(anchors, "c:"+k)
	}
	anchorMu.Unlock()
	wmMu.Lock()
	for k := range gone {
		delete(wm, k)
	}
	wmMu.Unlock()
	gmDiscussedMu.Lock()
	for k := range gmDiscussed {
		if inPair(k) {
			delete(gmDiscussed, k)
		}
	}
	gmDiscussedMu.Unlock()
	gmPairMu.Lock()
	for k := range gmPairHistory {
		if inPair(k) {
			delete(gmPairHistory, k)
		}
	}
	gmPairMu.Unlock()
	mfMu.Lock()
	for k := range gone {
		delete(diaryNoteMap, k)
	}
	mfMu.Unlock()
	sxMu.Lock()
	var keep []sharedExp
	for _, x := range sxList {
		if !gone[x.NPC] {
			keep = append(keep, x)
		}
	}
	if len(keep) != len(sxList) {
		sxList, sxDirty = keep, true
	}
	sxMu.Unlock()
	if rel {
		relMu.Lock()
		for k, r := range rels {
			if gone[r.A] || gone[r.B] {
				delete(rels, k)
			}
		}
		relMu.Unlock()
		raMu.Lock()
		raLoadLocked()
		for k := range raData.Attrs {
			if inPair(k) || gone[k] {
				delete(raData.Attrs, k)
			}
		}
		raSaveLocked()
		raMu.Unlock()
		forgot := make([]string, 0, len(gone))
		for k := range gone {
			forgot = append(forgot, k)
		}
		nemRemove("keys", forgot, false) // they don't hold what they don't remember
		rpMu.Lock()
		for k := range gone {
			delete(rpExchanges, k)
			delete(rpLastVibe, k)
			delete(rpScore, k)
		}
		rpMu.Unlock()
		heardNameMu.Lock()
		for k := range gone {
			delete(heardName, k)
		}
		heardNameMu.Unlock()
		socialMu.Lock()
		socialLoadLocked()
		for k := range gone {
			delete(socialData.Learned, k)
		}
		socialSaveLocked()
		socialMu.Unlock()
	} else {
		relMu.Lock()
		for _, r := range rels {
			if gone[r.A] || gone[r.B] {
				r.Notes = nil // what happened between them, in words
			}
		}
		relMu.Unlock()
	}
	if texts {
		phoneMu.Lock()
		for k := range gone {
			delete(phoneData.Threads, k)
		}
		savePhoneLocked()
		phoneMu.Unlock()
	}
	for _, n := range l { // what isn't a memory of something but who they are
		if n.VNID != "" {
			if f := worldPersonaFacts(n.VNID); f.Title != "" {
				addMemory(n.Key, "You are "+f.Title+".")
			}
		}
		docWrite("memory", n.Name+"'s memories were erased from the dashboard")
	}
	saveNPCStore()
	saveMemories()
	saveRelations()
	return len(l)
}

// npcKeysForMode: the people a button on the NPCs page is about.
func npcKeysForMode(mode string, keys []string) ([]string, error) {
	switch mode {
	case "all":
		return npcKeysWhere(func(n *NPC) bool { return true }), nil
	case "persistent":
		return npcKeysWhere(func(n *NPC) bool { return n.VNID != "" }), nil
	case "nonpersistent":
		return npcKeysWhere(func(n *NPC) bool { return n.VNID == "" }), nil
	case "keys":
		return keys, nil
	}
	return nil, fmt.Errorf("mode: all, persistent, nonpersistent or keys")
}

func npcForgetAPI(mux *http.ServeMux) {
	type body struct {
		Mode          string   `json:"mode"`
		Keys          []string `json:"keys"`
		Relationships bool     `json:"relationships"`
		Texts         bool     `json:"texts"`
	}
	mux.HandleFunc("POST /api/fw/npcs/unpersist", func(w http.ResponseWriter, r *http.Request) {
		var in body
		_ = readBody(r, &in)
		keys, err := npcKeysForMode(firstNonEmpty(in.Mode, "keys"), in.Keys)
		if err != nil || len(keys) == 0 {
			fail(w, 400, "nobody selected")
			return
		}
		b := backupBeforeClear()
		n, skipped := unpersistNPCs(keys)
		ok(w, map[string]any{"changed": n, "skipped": skipped, "backup": b})
	})
	mux.HandleFunc("POST /api/fw/npcs/forget", func(w http.ResponseWriter, r *http.Request) {
		var in body
		_ = readBody(r, &in)
		keys, err := npcKeysForMode(firstNonEmpty(in.Mode, "keys"), in.Keys)
		if err != nil || len(keys) == 0 {
			fail(w, 400, "nobody selected")
			return
		}
		b := backupBeforeClear()
		ok(w, map[string]any{"changed": forgetNPCs(keys, in.Relationships, in.Texts), "backup": b})
	})
}
