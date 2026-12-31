package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

// The cheap looks must answer what the full ones did.

func dashPeople(t *testing.T) {
	npcMu.Lock()
	oldN, oldE := npcs, byEntity
	npcs, byEntity = map[string]*NPC{}, map[string]string{}
	add := func(key, id, vnid, uuid, name string, dead bool) {
		npcs[key] = &NPC{Key: key, ID: id, VNID: vnid, UUID: uuid, Name: name, Deceased: dead, Meta: map[string]any{"k": key},
			LastSeen: time.Unix(int64(len(npcs)), 0)}
	}
	add("k-ann", "e1", "vn-0003", "u1", "Ann Lee", false)
	add("k-ann2", "e2", "vn-0001", "u2", "Ann Moss", false)
	add("k-bob", "e3", "vn-0002", "u3", "Bob Ray", false)
	add("k-dead", "e4", "vn-0000", "u4", "Ann Dead", true)
	add("k-amb", "e5", "", "u5", "Cy Ambient", false)
	add("k-nameless", "e6", "vn-0004", "", "", false)
	npcMu.Unlock()
	t.Cleanup(func() { npcMu.Lock(); npcs, byEntity = oldN, oldE; npcMu.Unlock() })
}

func TestPersonaWhereIsPersonas(t *testing.T) {
	dashPeople(t)
	preds := map[string]func(*NPC) bool{"any": func(*NPC) bool { return true }, "none": func(*NPC) bool { return false }}
	for _, id := range []string{"e1", "e2", "e4", "e5", "k-bob", "k-amb", "k-dead", "vn-0000", "vn-0002", "vn-0003", "u1", "u4", "u5", "nobody"} {
		preds[id] = func(n *NPC) bool { return n.ID == id || n.Key == id || n.VNID == id || n.UUID == id }
	}
	preds["ann"] = func(n *NPC) bool { return strings.HasPrefix(n.Name, "Ann") }
	for what, m := range preds {
		var want NPC
		found := false
		for _, n := range personas() {
			if m(&n) {
				want, found = n, true
				break
			}
		}
		got, ok := personaWhere(m)
		if ok != found || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %v %q, want %v %q", what, ok, got.Key, found, want.Key)
		}
	}
}

func TestPersonaForOrder(t *testing.T) {
	dashPeople(t)
	for q, want := range map[string]string{"vn-0003": "", "e3": "k-bob", "bob ray": "k-bob", "Ann": "k-ann2", "ann lee": "k-ann", "Bob whatever": "k-bob"} {
		n, err := personaFor(q)
		if want == "" {
			if p, ok := apiPerson(q); !ok || p.Key != "k-ann" {
				t.Fatalf("%s by ViceNet ID: %q", q, p.Key)
			}
			continue
		}
		if err != nil || n.Key != want {
			t.Fatalf("%s: %q %v, want %q", q, n.Key, err, want)
		}
	}
	for _, q := range []string{"", "player", "nobody"} {
		if n, ok := apiPerson(q); ok {
			t.Fatalf("%q is nobody persistent: %q", q, n.Key)
		}
	}
}

func TestQuestRoleStillFound(t *testing.T) {
	dashPeople(t)
	questMu.Lock()
	old := questByID
	questByID = map[string]*Quest{"q": {ID: "q", Status: QInProgress, GiverID: "vn-0002", Objectives: []*QuestObjective{
		{Type: "MeetNPC", Status: ObjActive, Params: map[string]any{"actorId": "vn-0003"}}}}}
	questMu.Unlock()
	t.Cleanup(func() { questMu.Lock(); questByID = old; questMu.Unlock() })
	for key, want := range map[string]string{"k-bob": "giver", "k-ann": "participant", "k-ann2": "", "k-amb": ""} {
		npcMu.Lock()
		n := *npcs[key]
		npcMu.Unlock()
		if _, _, role, ok := resolveRelevantQuest(n); role != want || ok != (want != "") {
			t.Fatalf("%s: %q, want %q", key, role, want)
		}
	}
}

func TestRulesPassIsEvalRules(t *testing.T) {
	calls := 0
	decoMu.Lock()
	for name, v := range map[string]any{"zz_yes": true, "zz_no": false} {
		decorators[name] = &Decorator{Name: name, fn: func([]any) (any, error) { calls++; return v, nil }}
	}
	decorators["zz_err"] = &Decorator{Name: "zz_err", fn: func([]any) (any, error) { calls++; return true, fmt.Errorf("broken") }}
	decoMu.Unlock()
	t.Cleanup(func() {
		decoMu.Lock()
		delete(decorators, "zz_yes")
		delete(decorators, "zz_no")
		delete(decorators, "zz_err")
		decoMu.Unlock()
	})
	names := []string{"zz_yes", "zz_no", "zz_err", "zz_missing"}
	var all []EligibilityRule
	for _, op := range []string{"AND", "OR", ""} {
		for _, req := range []bool{true, false} {
			all = append(all, EligibilityRule{LogicalOperator: op, Required: req})
			for _, a := range names {
				for _, b := range names {
					r := EligibilityRule{LogicalOperator: op, Required: req}
					for _, n := range []string{a, b} {
						r.Conditions = append(r.Conditions, dashCond(n))
					}
					all = append(all, r)
				}
			}
		}
	}
	passed := 0
	for i := range all {
		for j := range all {
			rs := []EligibilityRule{all[i], all[j]}
			want, _ := evalRules(rs, "a")
			if got := rulesPass(rs, "a"); got != want {
				t.Fatalf("%+v: %v, want %v", rs, got, want)
			}
			if want {
				passed++
			}
		}
	}
	if passed == 0 || passed == len(all)*len(all) {
		t.Fatalf("the cases don't tell anything: %d of %d", passed, len(all)*len(all))
	}
	calls = 0
	no := EligibilityRule{LogicalOperator: "AND", Required: true}
	no.Conditions = append(no.Conditions, dashCond("zz_no"), dashCond("zz_yes"))
	rulesPass([]EligibilityRule{no, no}, "a")
	if calls != 1 {
		t.Fatalf("stops at the condition that settles it: %d", calls)
	}
}

func TestEffectivePropIsEffective(t *testing.T) {
	wrMu.Lock()
	defer wrMu.Unlock()
	old, oldC := wr, wrCache
	defer func() { wr, wrCache = old, oldC }()
	wr, wrCache = newWorldStore(), map[string]any{}
	wr.Props["a"] = &WRProperty{ID: "a", Name: "Plain", OwnerID: "player", Businesses: []WRBusinessRef{{ID: "b1", OwnerID: "player"}}}
	wr.Props["b"] = &WRProperty{ID: "b", Name: "Changed", OwnerID: "x"}
	wr.Props["old"] = &WRProperty{ID: "old", Name: "Changed, its old record", AliasOf: "b"}
	wr.Props["lost"] = &WRProperty{ID: "lost", Name: "An alias of nothing", AliasOf: "gone"}
	wr.Overrides["o"] = &WROverride{RecordType: "property", RecordID: "b", ModID: "m", Fields: map[string]any{"ownerId": "player"}}
	for round := 0; round < 2; round++ { // the second one from the cache
		for _, id := range []string{"a", "b", "old", "lost", "missing"} {
			var want WRProperty
			if round == 0 {
				wrCache = map[string]any{}
			}
			got, ok := effectivePropLocked(id)
			if round == 0 {
				wrCache = map[string]any{}
			}
			if w := effectiveLocked("property", id, &want); w != ok || ok && !reflect.DeepEqual(*got, want) {
				t.Fatalf("%s: %v %+v, want %v %+v", id, ok, got, w, want)
			}
		}
	}
	if p, _ := effectivePropLocked("b"); p.OwnerID != "player" || wr.Props["b"].OwnerID != "x" {
		t.Fatal("the override counts and the record stays as it was")
	}
}

func dashCond(name string) Condition {
	return Condition{DecoratorName: name, ComparisonOperator: "==", ExpectedValue: "true"}
}

func TestHeavyListsStopWhenThePageLeaves(t *testing.T) {
	mux := http.NewServeMux()
	webV2(mux)
	s := snap()
	s.Peds = append(s.Peds, Ped{ID: "dash-1", X: 1, Human: true, HP: 200})
	setWorld(s)
	ctx, cancel := context.WithCancel(context.Background())
	for _, gone := range []bool{false, true} {
		if gone {
			cancel()
		}
		for _, path := range []string{"/api/fw/npcs", "/api/fw/actions"} {
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil).WithContext(ctx))
			if (w.Body.Len() == 0) != gone {
				t.Fatalf("%s, page gone %v: %d bytes", path, gone, w.Body.Len())
			}
		}
	}
	cancel()
}
