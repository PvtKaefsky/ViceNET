package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	luciaKey  = "pc:D058819F"
	luciaHash = "D058819F"
	jasonKey  = "pc:072B3FF4"
	jasonHash = "072B3FF4"
	namedKey  = "pc:0C895C75"
	namedHash = "0C895C75"
)

func personJSON(t *testing.T, key string) string {
	t.Helper()
	b, err := json.Marshal(npcSnapshot(key))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func idCounter() int {
	chainMu.Lock()
	defer chainMu.Unlock()
	return chainState.Next
}

func setIDCounter(n int) {
	chainMu.Lock()
	chainState.Next = n
	chainMu.Unlock()
	saveChainState()
}

// acquainted runs what follows a relationship change between two people who get along, to its end.
func acquainted(t *testing.T, a, b string) {
	t.Helper()
	considerPersistence(a, b, Relation{A: a, B: b, Familiarity: 2 * C().AcquaintanceAt, Affinity: 10})
	buf := make([]byte, 1<<20)
	eventually(t, "the check of who becomes persistent", 30*time.Second, func() bool {
		return !strings.Contains(string(buf[:runtime.Stack(buf, true)]), "vicenet.considerPersistence")
	})
	personaWritten(t)
}

// countAI answers every AI request with an invented person and returns how many there were.
func countAI(t *testing.T) *atomic.Int32 {
	t.Helper()
	manualAI.Add(1)
	t.Cleanup(func() { manualAI.Add(-1) })
	var asked atomic.Int32
	withAI(t, func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		answerWith(w, `{"first":"Zed","last":"Zorn","summary":"Someone else.","occupation":"florist"}`)
	})
	return &asked
}

func addPersistentFriend(id string) string {
	key := "vn:" + id
	addPerson(&NPC{Key: key, VNID: id, Persistent: true, Name: "Ana Ruiz", First: "Ana", Last: "Ruiz"})
	return key
}

func Test_LEAD_1_LeadKnowsAPersistentPerson(t *testing.T) {
	for key, hash := range map[string]string{luciaKey: luciaHash, jasonKey: jasonHash} {
		t.Run(hash, func(t *testing.T) {
			withChain(t, "lead1-"+hash)
			asked := countAI(t)
			friend := addPersistentFriend("vn-0001")
			addPerson(&NPC{Key: key, PCHash: hash, Persistent: true, Name: knownCharacter(parsePC(hash)), First: "Rosa", Last: "Diaz"})
			setIDCounter(2)
			before := personJSON(t, key)
			acquainted(t, key, friend)
			if vn, err := persistNPC(key, "test"); err == nil {
				t.Errorf("persistNPC gave %s", vn)
			}
			personaWritten(t)
			if after := personJSON(t, key); after != before {
				t.Errorf("the lead changed:\n%s\n%s", before, after)
			}
			if n := idCounter(); n != 2 {
				t.Errorf("the ID counter is %d", n)
			}
			if n := asked.Load(); n != 0 {
				t.Errorf("%d AI requests", n)
			}
		})
	}
}

func Test_LEAD_2_ProtectedPersonNamedByKey(t *testing.T) {
	withChain(t, "lead2")
	p := testPed("d4", 3)
	p.Prot, p.PC = true, 0x0C895C75
	withFakeGame(t, snap(p))
	observeNPCs(snap(p))
	for _, id := range []string{namedKey, p.ID} {
		if vn, err := persistNPC(id, "test"); err == nil {
			t.Errorf("%s got %s", id, vn)
		}
	}
	personaWritten(t)
	if n := npcSnapshot(namedKey); n.ID != p.ID || n.VNID != "" {
		t.Errorf("entity %q, ID %q", n.ID, n.VNID)
	}
	withNPC(namedKey, func(n *NPC) { n.VNID = "vn-0009" })
	for _, id := range []string{namedKey, p.ID} {
		if vn, err := persistNPC(id, "test"); vn != "vn-0009" || err != nil {
			t.Errorf("%s with an ID got %q, %v", id, vn, err)
		}
	}
}

func Test_LEAD_3_OrdinaryPersonBecomesPersistent(t *testing.T) {
	withChain(t, "lead3")
	friend := addPersistentFriend("vn-0001")
	addPerson(&NPC{Key: "passer-by", Name: "Bo Lind", First: "Bo", Last: "Lind"})
	setIDCounter(2)
	acquainted(t, "passer-by", friend)
	if n := npcSnapshot("vn:vn-0002"); n.VNID != "vn-0002" || n.Name != "Bo Lind" {
		t.Errorf("got %q, %q", n.VNID, n.Name)
	}
}

// reload saves the chain and loads it again.
func reload(t *testing.T, chain string) {
	t.Helper()
	for _, name := range []string{chain + "-other", chain} {
		if err := switchChain(name); err != nil {
			t.Fatal(err)
		}
	}
}

func leadPerson(key, hash string) *NPC {
	seen := time.Now().Add(-5 * time.Hour).UTC().Truncate(time.Second)
	n := &NPC{Key: key, PCHash: hash, Persistent: true, UUID: "11111111-2222-3333-4444-555555555555", Name: knownCharacter(parsePC(hash)), First: "Rosa", Last: "Diaz",
		Age: 27, Spoken: 4, FirstSeen: seen, LastSeen: seen, FirstVoice: "piper|amy", Phone: "(305) 555-0134", Car: &Car{Model: "sedan", Plate: "ABC 1234"},
		History: []Line{{Time: seen, Speaker: "player", Text: "Hey."}}, Memories: []string{"We talked at the pier."}}
	ensureIdentity(n)
	return n
}

// renamed turns a lead's record into what becoming persistent made of it.
func renamed(n *NPC, vn string) *NPC {
	at := n.LastSeen
	n.VNID, n.PersistedAt, n.PersistReason, n.PrevName, n.GameLabel = vn, at, "knows Ana Ruiz (acquaintance)", n.Name, "Local"
	n.Name, n.Nickname, n.DOB, n.Occupation = "Rosa May Quill", "Rosie", "1999-04-05", "florist"
	n.Appearance = Appearance{Description: "A tall florist.", Source: "vision"}
	n.Bio = &Bio{Source: "ai", Generated: at.Add(time.Minute), FullName: n.Name, DateOfBirth: n.DOB, Summary: "A florist.", Occupation: "florist", Looks: "Tall.",
		Address: &Address{Text: "1 Invented St"}, Schedule: []ScheduleItem{{StartTime: 9, Category: "work"}}}
	return n
}

func Test_LEAD_4_RenamedLeadIsPutRight(t *testing.T) {
	t.Run("Lucia", func(t *testing.T) { leadIsPutRight(t, "lead4-lucia", luciaKey, luciaHash, "Lucia", "Caminos") })
	t.Run("Jason", func(t *testing.T) { leadIsPutRight(t, "lead4-jason", jasonKey, jasonHash, "Jason", "Duval") })
}

func leadIsPutRight(t *testing.T, chain, key, hash, first, last string) {
	withChain(t, chain)
	fixed := leadPerson(key, hash)
	fixed.First, fixed.Last = first, last
	b, err := json.Marshal(fixed)
	if err != nil {
		t.Fatal(err)
	}
	want := string(b)
	addPerson(renamed(leadPerson(key, hash), "vn-0052"))
	setIDCounter(53)
	pk, x, y := pairKey(key, "player")
	locked(&relMu, func() { rels[pk] = &Relation{A: x, B: y, Familiarity: 12, Affinity: 30, Contact: true} })()
	locked(&memMu, func() {
		memories[key] = []*Memory{{ID: 1, Actor: key, Content: "The pier at night."}}
		memDirty = true
	})()
	locked(&phoneMu, func() {
		phoneData.Threads[key] = []PhoneMsg{{From: "npc", Text: "On my way."}}
		savePhoneLocked()
	})()
	for i := 1; i <= 2; i++ {
		reload(t, chain)
		if got := personJSON(t, key); got != want {
			t.Errorf("load %d:\n got %s\nwant %s", i, got, want)
		}
		if r := getRelation(key, "player"); r.Familiarity != 12 || r.Affinity != 30 || !r.Contact {
			t.Errorf("load %d: relation %+v", i, r)
		}
		locked(&memMu, func() {
			if m := memories[key]; len(m) != 1 || m[0].Content != "The pier at night." {
				t.Errorf("load %d: memories %+v", i, m)
			}
		})()
		if th := thread(key); len(th) != 1 || th[0].Text != "On my way." {
			t.Errorf("load %d: texts %+v", i, th)
		}
	}
	addPerson(&NPC{Key: "passer-by", Name: "Bo Lind", First: "Bo", Last: "Lind"})
	vn, err := persistNPC("passer-by", "test")
	personaWritten(t)
	if err != nil || vn != "vn-0053" {
		t.Errorf("the next person got %q, %v", vn, err)
	}
}

func Test_LEAD_5_WhatThePlayerWroteStays(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(n *NPC)
		check  func(n NPC) bool
	}{
		"edited biography": {
			func(n *NPC) { n.Bio.Source, n.Bio.Summary = "edited", "My own words." },
			func(n NPC) bool {
				return n.Bio != nil && n.Bio.Summary == "My own words." && n.Bio.FullName == "Jason Duval" && n.DOB == "1999-04-05" && n.Nickname == ""
			},
		},
		"older biography": {
			func(n *NPC) { n.Bio.Generated, n.Bio.DateOfBirth = n.PersistedAt.Add(-time.Hour), "1994-01-02" },
			func(n NPC) bool {
				return n.Bio != nil && n.Bio.Summary == "A florist." && n.Occupation == "florist" && n.DOB == "1994-01-02"
			},
		},
		"form": {
			func(n *NPC) {
				n.First, n.Middle, n.Last, n.DOB, n.Nickname = "Rosa", "May", "Quill", "1994-01-02", "Jay"
			},
			func(n NPC) bool { return n.Bio == nil && n.DOB == "1994-01-02" && n.Nickname == "Jay" },
		},
		"home": {
			func(n *NPC) {
				n.HomeOrig, n.Bio.Address = n.Bio.Address, &Address{Text: "My place", Kind: "set by Tess"}
			},
			func(n NPC) bool {
				return n.Bio != nil && n.Bio.Address.Text == "My place" && n.HomeOrig == nil && n.Bio.Summary == "" && len(n.Bio.Schedule) == 0 && n.DOB == ""
			},
		},
		"first home": {
			func(n *NPC) {
				n.Bio = &Bio{Source: "persist", Generated: n.Bio.Generated, Address: &Address{Text: "My place", Kind: "set by Tess"}}
			},
			func(n NPC) bool { return n.Bio != nil && n.Bio.Address.Text == "My place" },
		},
		"workplace": {
			func(n *NPC) {
				n.WorkSet, n.WorkOrig = true, []ScheduleItem{n.Bio.Schedule[0]}
				n.Bio.Schedule[0].LocationName = "My shop"
			},
			func(n NPC) bool {
				return n.Bio != nil && n.Bio.Schedule[0].LocationName == "My shop" && n.WorkOrig == nil && n.Bio.Summary == "" && n.Bio.Address == nil && n.DOB == ""
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			chain := "lead5-" + strings.ReplaceAll(name, " ", "-")
			withChain(t, chain)
			n := renamed(leadPerson(jasonKey, jasonHash), "vn-0007")
			tc.change(n)
			addPerson(n)
			reload(t, chain)
			if got := npcSnapshot(jasonKey); got.Name != "Jason Duval" || got.VNID != "" || !tc.check(got) {
				t.Errorf("got %s", personJSON(t, jasonKey))
			}
		})
	}
}

func Test_LEAD_6_OtherRecordsStay(t *testing.T) {
	const chain = "lead6"
	withChain(t, chain)
	addPerson(leadPerson(luciaKey, luciaHash))
	other := renamed(leadPerson(namedKey, namedHash), "vn-0009")
	other.First, other.Middle, other.Last, other.Despawned = "Rosa", "May", "Quill", true
	addPerson(other)
	lucia, named := personJSON(t, luciaKey), personJSON(t, namedKey)
	reload(t, chain)
	if got := personJSON(t, luciaKey); got != lucia {
		t.Errorf("the lead changed:\n%s\n%s", lucia, got)
	}
	if got := personJSON(t, namedKey); got != named {
		t.Errorf("the other person changed:\n%s\n%s", named, got)
	}
}

func answerWith(w http.ResponseWriter, content string) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"choices":[{"message":{"content":%s}}]}`, jsonQuote(content))
}
