package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func followLLM(t *testing.T, vn string, fail *atomic.Bool) *atomic.Int32 {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail.Load() {
			w.WriteHeader(400)
			return
		}
		out := `{"title":"Rooftop Handshake","why":"You agreed to carry their line.","offer_text":"Come up and meet my boss.","reward":0,"locations":{"club":{"place":"Test Rooftop"}},"objectives":[{"type":"GoToLocation","params":{"locationKey":"club","radius":25}},{"type":"SpeakToNPC","params":{"actorId":"` + vn + `"}}]}`
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": out}}}})
		w.Write(b)
	}))
	var old *Config
	cfgMu.Lock()
	old = cfg
	c := *cfg
	c.Roles = map[string]Role{}
	for k, v := range old.Roles {
		c.Roles[k] = v
	}
	c.Roles["default"] = Role{Provider: "lmstudio", Models: []ModelParam{{"m", 0}}}
	delete(c.Roles, "IntelEngine")
	c.Providers = append(c.Providers[:0:0], c.Providers...)
	for i := range c.Providers {
		if c.Providers[i].ID == "lmstudio" {
			c.Providers[i].BaseURL = srv.URL + "/v1"
		}
	}
	cfg = &c
	cfgMu.Unlock()
	savedP := places
	places = append(append([]Place{}, places...), Place{Name: "Test Rooftop", X: 900, Y: 900, Category: "Nightlife"})
	t.Cleanup(func() {
		srv.Close()
		cfgMu.Lock()
		cfg = old
		cfgMu.Unlock()
		places = savedP
		npcMu.Lock() // nobody left behind for the tests after this one
		for k, n := range npcs {
			if n.VNID == vn {
				delete(npcs, k)
			}
		}
		npcMu.Unlock()
	})
	return &calls
}

func waitState(t *testing.T, ev *bizEvent, id string, want ...string) bizPrep {
	t.Helper()
	for i := 0; i < 400; i++ {
		if p := ev.prep(id); p != nil {
			bizPrepMu.Lock()
			c := *p
			bizPrepMu.Unlock()
			for _, w := range want {
				if c.State == w {
					return c
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	p := ev.prep(id)
	t.Fatalf("%s never got to %v: %+v", id, want, p)
	return bizPrep{}
}

func followEv(lead string) *bizEvent {
	ev := &bizEvent{Place: "Gas Station Xero", Group: "a crew from a boutique brand", Purpose: "carry their line", Leader: lead, IDs: []string{lead}, Target: "vn-emp", Result: &atomic.Int32{}, UID: "BV-TEST", Outcomes: []bizOutcome{
		{ID: "accept", Description: "They set up a display", FollowUp: "Later that night, their marketing director will meet Jason at the rooftop club to talk about a cut."},
		{ID: "refuse", Description: "They leave", FollowUp: "They take the line to a rival station across town."}}}
	return ev
}

// The reported case: they came for an employee, their leader's number isn't known, and the player agreed.
func TestBizFollowUpPreparedThenScheduled(t *testing.T) {
	s, n := questTestWorld(t)
	s.Clock.H = 10
	relMu.Lock()
	for k, r := range rels {
		if strings.Contains(k, n.Key) || strings.Contains(k, n.VNID) {
			r.Contact = false
		}
	}
	relMu.Unlock()
	if getRelation(n.Key, "player").Contact {
		t.Fatal("still a contact: the test needs a stranger")
	}
	var bad atomic.Bool
	calls := followLLM(t, n.VNID, &bad)
	ev := followEv(n.ID)
	prepareBizFollowUps(ev)
	a := waitState(t, ev, "accept", "ready")
	b := waitState(t, ev, "refuse", "ready")
	if a.Payload["title"] != "Rooftop Handshake" || a.When == "" || b.QuestID == a.QuestID || calls.Load() != 2 {
		t.Fatalf("both endings ready, with their payload: %+v %+v %d", a, b, calls.Load())
	}
	if q, _ := questCopy(a.QuestID); q.Status != QDraft || q.StoryID != "BV-TEST" {
		t.Fatal("only a draft until it's decided", q.Status, q.StoryID)
	}
	ev.Result.Store(1)
	bizFollowUp(ev, true)
	waitState(t, ev, "accept", "scheduled")
	d := waitState(t, ev, "refuse", "dropped")
	for i := 0; i < 40; i++ {
		if _, ok := questCopy(d.QuestID); !ok {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, ok := questCopy(d.QuestID); ok {
		t.Fatal("the ending that didn't happen leaves no mission")
	}
	q, _ := questCopy(a.QuestID)
	if q.Status != QAccepted || q.StartGame == 0 {
		t.Fatal("taken on, for that night", q.Status, q.StartGame)
	}
	hangoutScheduleTick()
	if q, _ = questCopy(a.QuestID); q.Status != QAccepted {
		t.Fatal("not before its time", q.Status)
	}
	s.Clock.H = 21
	hangoutScheduleTick()
	if q, _ = questCopy(a.QuestID); q.Status != QInProgress || q.Objectives[0].Status != ObjActive || q.Rewards.TxID != "qtx_"+q.ID {
		t.Fatal("at nine it starts", q.Status, q.Rewards.TxID)
	}
	if calls.Load() != 2 {
		t.Fatal("nothing written twice")
	}
	bizFollowUp(ev, true) // again: nothing twice
	time.Sleep(100 * time.Millisecond)
	if calls.Load() != 2 {
		t.Fatal("one mission per ending")
	}
	_, _ = cancelQuest(a.QuestID, "test over")
}

// It couldn't be written: it's said, and "Try again" makes it.
func TestBizFollowUpRetry(t *testing.T) {
	_, n := questTestWorld(t)
	var bad atomic.Bool
	bad.Store(true)
	followLLM(t, n.VNID, &bad)
	ev := followEv(n.ID)
	ev.Outcomes = ev.Outcomes[:1]
	ev.Outcomes[0].FollowUp = "Their boss wants to meet you at the club."
	prepareBizFollowUps(ev)
	// (2.2.70) IntelEngine failing still gives a mission: a meeting with the one who set it up
	if p := waitState(t, ev, "accept", "ready"); p.QuestID == "" {
		t.Fatal("a mission is always made")
	} else if q, _ := questCopy(p.QuestID); len(q.Objectives) != 1 || q.Objectives[0].Type != "MeetNPC" {
		t.Fatalf("the meeting it falls back to: %+v", q.Objectives)
	}
	ev.Result.Store(1)
	bad.Store(false)
	if err := runFollowUp(ev, ev.prep("accept")); err != nil {
		t.Fatal(err)
	}
	p := waitState(t, ev, "accept", "started")
	if q, _ := questCopy(p.QuestID); q.Status != QInProgress {
		t.Fatal("no time named: at once", q.Status)
	}
	_, _ = cancelQuest(p.QuestID, "test over")
}

func TestBizLeftUndecidedDropsAll(t *testing.T) {
	_, n := questTestWorld(t)
	var bad atomic.Bool
	followLLM(t, n.VNID, &bad)
	ev := followEv(n.ID)
	prepareBizFollowUps(ev)
	waitState(t, ev, "refuse", "ready")
	bizOver(ev)
	waitState(t, ev, "accept", "dropped")
	waitState(t, ev, "refuse", "dropped")
	time.Sleep(100 * time.Millisecond)
	if v := prepViews(ev); len(v) != 2 || v[0]["title"] != "Rooftop Handshake" {
		t.Fatal("what was thrown away can still be looked at", v)
	}
}

func TestFollowMinutes(t *testing.T) {
	for _, c := range []struct {
		text       string
		h, m, want int
	}{
		{"Later that night, the director will meet Jason at the Skyline rooftop club", 10, 45, 10*60 + 15},
		{"Meet Rafi tonight at 11 pm", 20, 0, 180},
		{"He'll be at the marina tomorrow morning", 10, 0, 1440},
		{"In 2 hours a truck shows up", 10, 0, 120},
		{"Later that night they come", 22, 0, 60},
		{"They pay $900 and take 20 percent at the club", 10, 0, 0},
		{"Their boss wants to meet you", 10, 0, 0},
	} {
		if got := followMinutes(c.text, c.h, c.m); got != c.want {
			t.Errorf("%q at %d:%02d: %d, want %d", c.text, c.h, c.m, got, c.want)
		}
	}
}

// Every story its own ID, there after a restart.
func TestStoryIDsKept(t *testing.T) {
	seen := map[string]bool{}
	now := time.Now()
	for i := 1; i <= 500; i++ {
		u := storyUID([]string{"business", "grudge"}[i%2], i, now)
		if seen[u] {
			t.Fatal("twice", u)
		}
		seen[u] = true
	}
	storyStart("grudge", "", "Hernandez Velasquez", "player", "old debt", "", true)
	storyMu.Lock()
	uid := storyLog[len(storyLog)-1].UID
	storyMu.Unlock()
	if !strings.HasPrefix(uid, "GR-") {
		t.Fatal(uid)
	}
	storySave()
	if b, err := os.ReadFile(storyFile()); err != nil || !strings.Contains(string(b), uid) {
		t.Fatal("not written", err)
	}
	storyMu.Lock()
	storyLog, storyChain, storySeq = nil, "", 0
	storyLoadLocked()
	ok := len(storyLog) > 0 && storyLog[len(storyLog)-1].UID == uid
	storyMu.Unlock()
	if !ok {
		t.Fatal("gone after a restart")
	}
}
