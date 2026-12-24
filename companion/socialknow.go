package main

// (2.2.28) Social knowledge: who knows whom, how, and as what. One resolver answers "what does A know about B"
// (their name or only their look, the relationship between them, B's role as A sees it, and where that came from)
// from the rules that were spread around: family/partners, companions together, coworkers, a job's giver and its
// people, real friends, a name heard or told (kept), and now also a visitor's crew (they came together) and the
// service relationship between a customer and the employee serving them (each knows the other's role, not their
// name). Learning a name is kept with where it came from (social.json, per save chain) and sent as the
// npc_name_learned event. Names learned before 2.2.28 (relations' knows_name) are still known; their source reads
// "learned earlier".

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Identity: what observer knows about subject.
type Identity struct {
	Observer  string `json:"observer"`
	Subject   string `json:"subject"`
	KnowsName bool   `json:"knows_name"`
	Name      string `json:"name,omitempty"`     // the name they'd use ("" when they don't know it)
	Seen      string `json:"seen_as,omitempty"`  // how they'd describe them when they don't know the name
	Relation  string `json:"relation,omitempty"` // family, companions together, coworkers, visit crew, service, friend...
	Role      string `json:"role,omitempty"`     // the subject's role as the observer sees it (their job now)
	Source    string `json:"source"`             // why they know what they know
	Since     string `json:"since,omitempty"`    // when the name was learned (kept ones)
}

type nameSource struct {
	Source string    `json:"source"`
	At     time.Time `json:"at"`
}

var (
	socialMu   sync.Mutex
	socialPath string
	socialData struct {
		Learned map[string]map[string]nameSource `json:"learned"` // knower key -> person key -> how and when
	}
)

func socialFile() string { return filepath.Join(chainDir(), "social.json") }

func socialLoadLocked() {
	f := socialFile()
	if f == socialPath && socialData.Learned != nil {
		return
	}
	socialPath = f
	socialData.Learned = map[string]map[string]nameSource{}
	if b, err := os.ReadFile(f); err == nil {
		_ = json.Unmarshal(b, &socialData)
	}
	if socialData.Learned == nil {
		socialData.Learned = map[string]map[string]nameSource{}
	}
}

func socialSaveLocked() {
	b, err := json.MarshalIndent(socialData, "", " ")
	if err != nil || socialPath == "" {
		return
	}
	_ = os.WriteFile(socialPath+".tmp", b, 0o644)
	_ = os.Rename(socialPath+".tmp", socialPath)
}

// noteNameLearned: knower (relation key) learned who's name (relation key) through source. Once per pair: the
// first source is kept, and the npc_name_learned event is sent then.
func noteNameLearned(knower, who, source string) {
	if knower == "" || who == "" || knower == who || knower == "player" || who == "player" {
		return
	}
	socialMu.Lock()
	socialLoadLocked()
	m := socialData.Learned[knower]
	if m == nil {
		m = map[string]nameSource{}
		socialData.Learned[knower] = m
	}
	if _, had := m[who]; had {
		socialMu.Unlock()
		return
	}
	m[who] = nameSource{Source: source, At: time.Now()}
	socialSaveLocked()
	socialMu.Unlock()
	kn, wn := socialKeyName(knower), socialKeyName(who)
	if kn == "" || wn == "" {
		return
	}
	emitEvent("npc_name_learned", map[string]any{"name": wn, "how": source}, entOf(knower), entOf(who),
		EmitOpts{Text: kn + " learned " + wn + "'s name (" + source + ")", ShortLived: true, Importance: 1})
}

// socialKeyName: the record's name for a relation key ("" for none or a placeholder).
func socialKeyName(key string) string {
	npcMu.Lock()
	defer npcMu.Unlock()
	if n := npcs[key]; n != nil && n.Name != "" && n.Name != "someone" {
		return n.Name
	}
	return ""
}

// entOf: the live entity for a relation key (the key itself when they aren't in the game).
func entOf(key string) string {
	npcMu.Lock()
	defer npcMu.Unlock()
	if n := npcs[key]; n != nil && n.ID != "" {
		return n.ID
	}
	return key
}

func learnedSource(knower, who string) (nameSource, bool) {
	socialMu.Lock()
	defer socialMu.Unlock()
	socialLoadLocked()
	s, ok := socialData.Learned[knower][who]
	return s, ok
}

// visitCrewmates: both came on the same visit (a visitor and their crew, or two of the crew).
func visitCrewmates(a, b string) bool {
	if !visitMu.TryLock() { // never waits on the visit lock (checked from inside visit code too)
		return false
	}
	defer visitMu.Unlock()
	for _, v := range visits {
		if v == nil {
			continue
		}
		in := func(id string) bool {
			if id == v.Ent {
				return true
			}
			for _, c := range v.CrewIDs {
				if c == id {
					return true
				}
			}
			return false
		}
		if in(a) && in(b) {
			return true
		}
	}
	return false
}

// serviceBetween: one is a live customer and the other the employee serving them. "customer" when a is the
// customer, "staff" when a is the one serving, "" otherwise.
func serviceBetween(a, b string) string {
	if cu := customerOf(a); cu != nil && cu.EmpID == b {
		return "customer"
	}
	if cu := customerOf(b); cu != nil && cu.EmpID == a {
		return "staff"
	}
	return ""
}

// currentRole: what someone does now, as people around would see it: their job for the player (the role at the
// place) comes before the bio's occupation, which may be what they did before.
func currentRole(n NPC) string {
	if e, ok := employeeByKey(n.Key); ok && e.Status == "active" && strings.TrimSpace(e.Role) != "" {
		if e.WorkName != "" {
			return e.Role + " at " + e.WorkName
		}
		return e.Role
	}
	return strings.TrimSpace(n.Occupation)
}

// jobForPrompt: the job line of someone's own prompt: their role now, and the bio's occupation as what they did
// before when it's different.
func jobForPrompt(n NPC) string {
	r := currentRole(n)
	occ := strings.TrimSpace(n.Occupation)
	if r == "" || r == occ || occ == "" || strings.Contains(strings.ToLower(r), strings.ToLower(occ)) {
		return r
	}
	return r + " (that's your job now; " + occ + " is what you did before or on the side)"
}

// resolveIdentity: what a knows about b.
func resolveIdentity(a, b string) Identity {
	id := Identity{Observer: a, Subject: b}
	nb := npcSnapshot(b)
	full := strings.TrimSpace(nb.Name)
	if full == "someone" {
		full = ""
	}
	if b == "player" {
		full = playerName()
	}
	set := func(rel, src string) {
		if id.Relation == "" {
			id.Relation = rel
		}
		if id.Source == "" {
			id.Source = src
		}
	}
	if bd := bondBetween(a, b); bd != "" {
		set(bd, "family / partner / roommate")
		id.KnowsName = true
	}
	if isCompanionID(a) && isCompanionID(b) {
		set("companions together", "both out with "+playerName())
		id.KnowsName = true
	}
	if coworkers(a, b) {
		set("coworkers", "they work at the same place")
		id.KnowsName = true
	}
	if questLinked(a, b) {
		set("same job", "the job's giver and a person in it")
		id.KnowsName = true
	}
	if visitCrewmates(a, b) {
		set("visit crew", "they came together")
		id.KnowsName = true
	}
	if lv := relationLevel(getRelation(a, b)); lv != "" && lv != "stranger" {
		set(lv, "time spent together")
		switch lv {
		case "friend", "close friend", "confidant", "partner":
			id.KnowsName = true
		}
	}
	switch serviceBetween(a, b) {
	case "customer":
		set("service", "being served by them")
		if e, ok := employeeByKey(nb.Key); ok {
			id.Role = firstNonEmpty(e.Role, "staff") + " here"
		}
	case "staff":
		set("service", "serving them")
		id.Role = "a customer"
	}
	if !id.KnowsName && knowsNameOf(a, b) {
		id.KnowsName = true
		if s, ok := learnedSource(relKey(a), relKey(b)); ok {
			id.Source, id.Since = firstNonEmpty(id.Source, s.Source), s.At.Format(time.RFC3339)
		} else {
			id.Source = firstNonEmpty(id.Source, "learned earlier")
		}
	}
	if id.Role == "" && nb.Key != "" {
		id.Role = currentRole(nb)
	}
	if id.KnowsName {
		id.Name = full
	} else if s := currentWorld(); s != nil {
		if p, ok := s.ped(b); ok {
			id.Seen = describeLook(p)
		}
	}
	if id.Source == "" {
		id.Source = "stranger: only what they can see"
	}
	if id.Relation == "" {
		id.Relation = "stranger"
	}
	return id
}

// describeLook: how a stranger would describe someone ("a young woman").
func describeLook(p Ped) string {
	if p.Male {
		return "a man"
	}
	return "a woman"
}

// socialFor: one person's view of everyone around (for the inspector).
func socialFor(id string) []Identity {
	s := currentWorld()
	if s == nil {
		return nil
	}
	var out []Identity
	for _, p := range s.Peds {
		if !p.Human || p.ID == id {
			continue
		}
		if s.distToPlayer(p) > 60 {
			continue
		}
		out = append(out, resolveIdentity(id, p.ID))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].KnowsName && !out[j].KnowsName })
	return out
}

// resolveWho: an entity id from what the dashboard sends: an entity id, an NPC key, or a name.
func resolveWho(q string) string {
	q = strings.TrimSpace(q)
	if q == "" || q == "player" {
		return q
	}
	npcMu.Lock()
	defer npcMu.Unlock()
	if n := npcs[q]; n != nil && n.ID != "" {
		return n.ID
	}
	for _, n := range npcs {
		if n.ID == q {
			return q
		}
	}
	for _, n := range npcs {
		if n.ID != "" && strings.EqualFold(n.Name, q) {
			return n.ID
		}
	}
	for _, n := range npcs {
		if n.ID != "" && n.Name != "" && strings.HasPrefix(strings.ToLower(n.Name), strings.ToLower(q)) {
			return n.ID
		}
	}
	return q
}

func webSocial(mux *http.ServeMux) {
	// what a knows about b
	mux.HandleFunc("GET /api/v1/social/identity", func(w http.ResponseWriter, r *http.Request) {
		a, b := resolveWho(r.URL.Query().Get("a")), resolveWho(r.URL.Query().Get("b"))
		if a == "" || b == "" {
			fail(w, 400, "a and b (entity ids) are needed")
			return
		}
		writeJSON(w, resolveIdentity(a, b))
	})
	// one person's view of the people around the player
	mux.HandleFunc("GET /api/v1/social/known", func(w http.ResponseWriter, r *http.Request) {
		id := resolveWho(r.URL.Query().Get("id"))
		if id == "" {
			fail(w, 400, "id (entity id, NPC key or name) is needed")
			return
		}
		writeJSON(w, map[string]any{"id": id, "name": npcName(id), "people": socialFor(id)})
	})
	// the names learned, with how (this save chain)
	mux.HandleFunc("GET /api/v1/social/learned", func(w http.ResponseWriter, r *http.Request) {
		socialMu.Lock()
		socialLoadLocked()
		b, _ := json.Marshal(socialData.Learned)
		socialMu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	})
}
