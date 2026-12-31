package main

// (2.3.0) regression tests: memory consolidation, the inference router and scheduler, guardrails, voices.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// ---------------------------------------------------------------- helpers

// v230Cfg: a copy of the config changed by f, put back when the test ends.
func v230Cfg(t *testing.T, f func(c *Config)) {
	t.Helper()
	cfgMu.Lock()
	old := cfg
	c := *cfg
	c.Roles = map[string]Role{}
	for k, v := range old.Roles {
		c.Roles[k] = v
	}
	c.Providers = append(c.Providers[:0:0], old.Providers...)
	f(&c)
	cfg = &c
	cfgMu.Unlock()
	t.Cleanup(func() { cfgMu.Lock(); cfg = old; cfgMu.Unlock() })
}

// v230Route: the default role on an "openrouter" provider served by h.
func v230Route(t *testing.T, h http.HandlerFunc, f func(c *Config)) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	v230Cfg(t, func(c *Config) {
		c.Roles["default"] = Role{Provider: "openrouter", Models: []ModelParam{{"test/model", 0}}, TimeoutS: 20}
		found := false
		for i := range c.Providers {
			if c.Providers[i].ID == "openrouter" {
				c.Providers[i].BaseURL, c.Providers[i].APIKey, found = srv.URL+"/v1", "k", true
			}
		}
		if !found {
			c.Providers = append(c.Providers, Provider{ID: "openrouter", Name: "OpenRouter", BaseURL: srv.URL + "/v1", APIKey: "k", NeedKey: true, Chat: true})
		}
		c.InferFirstContentS, c.InferStallS, c.InferTotalS, c.InferMaxAttempts = 0.4, 0.4, 6, 2
		c.InferFallbackProvider, c.InferFallbackModel = "", ""
		if f != nil {
			f(c)
		}
	})
	rtMu.Lock()
	rtStats = map[string]*routeStats{}
	rtMu.Unlock()
}

func sseWrite(w http.ResponseWriter, parts ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	fl, _ := w.(http.Flusher)
	for _, p := range parts {
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": p}}}})
		fmt.Fprintf(w, "data: %s\n\n", b)
		if fl != nil {
			fl.Flush()
		}
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func v230Turn(fg bool) *dlgTurn { return newDlgTurn(context.Background(), fg) }

var v230Msgs = []Msg{{Role: "system", Content: "stable prefix"}, {Role: "user", Content: "hi"}}

// ---------------------------------------------------------------- memory (1-12)

// 1: a greeting makes no memory and no diary note
func TestV230GreetingNoMemory(t *testing.T) {
	a, b := pid('g'), pid('h')
	memWorld(t, Ped{ID: a, Human: true, HP: 200, X: 1}, Ped{ID: b, Human: true, HP: 200, X: 2})
	memoryObserve(ev("dialogue_npc", a, b, "hey, what's up"))
	if v, _ := segmentVerdict(pendingOf(b)); v == "memory" || v == "plain" {
		t.Fatalf("a greeting became %s", v)
	}
	if len(diaryNotesOf(memKey(b))) != 0 {
		t.Fatal("a greeting became a diary note")
	}
}

// 2: routine surroundings make no memory call
func TestV230RoutineNoMemoryCall(t *testing.T) {
	obs := []Observation{{Time: time.Now(), Text: "it started raining", Type: "weather", Importance: 0}, {Time: time.Now(), Text: "the light turned green", Type: "traffic", Importance: 0}}
	if v, _ := segmentVerdict(obs); v == "memory" {
		t.Fatal("weather and traffic went to the memory writer")
	}
}

// 3: one diary reply with a goal, an opinion and a mood makes no memory at all
func TestV230DiaryChangesNoMemories(t *testing.T) {
	id := pid('d')
	memWorld(t, Ped{ID: id, Human: true, HP: 200, X: 1})
	before := memoryCount(id)
	_, mood, op, goal := splitDiaryReply("Long day.\nMOOD: tired\nOPINION: Jason can be trusted\nGOAL: save for a car")
	applyDiaryChanges(id, mood, op, goal)
	addDiary(id, "Long day.")
	if memoryCount(id) != before {
		t.Fatalf("diary changes became memories: %d -> %d", before, memoryCount(id))
	}
	n := npcSnapshot(id)
	if n.CurrentGoal != "save for a car" || n.Opinion != "Jason can be trusted" {
		t.Fatalf("the goal / opinion aren't on the record: %q %q", n.CurrentGoal, n.Opinion)
	}
	applyDiaryChanges(id, "", "", "buy a boat")
	if n := npcSnapshot(id); n.CurrentGoal != "buy a boat" {
		t.Fatal("a new goal replaces the old one")
	}
	src, _ := os.ReadFile("triggers.go")
	if strings.Contains(string(src), `storeMemory(id, out, MemoryOpts{Importance: 0.7, Emotion: "reflective", Tags: []string{"diary"}`) {
		t.Fatal("the diary entry is still copied into memories")
	}
}

// 4: stretches of one incident are written up as one batch
func TestV230ConsolidatedBatch(t *testing.T) {
	k := "v230-batch"
	mcMu.Lock()
	delete(mbBatches, k)
	mcMu.Unlock()
	now := time.Now()
	memBatchAdd(Segment{Actor: k, Obs: []Observation{{Time: now, Text: "a gun was drawn", EventID: 1, Importance: 7}}})
	memBatchAdd(Segment{Actor: k, Obs: []Observation{{Time: now.Add(time.Second), Text: "Jason was attacked", EventID: 2, Importance: 7}, {Time: now, Text: "a gun was drawn", EventID: 1, Importance: 7}}})
	got := memBatchReady(time.Now(), true)
	var mine []Segment
	for _, sg := range got {
		if sg.Actor == k {
			mine = append(mine, sg)
		} else {
			memBatchDone(sg.Actor)
		}
	}
	if len(mine) != 1 || len(mine[0].Obs) != 2 {
		t.Fatalf("one batch of the two events: %+v", mine)
	}
	memBatchDone(k)
}

// 5: one memory call per person at a time
func TestV230OnePerPerson(t *testing.T) {
	k := "v230-inflight"
	memBatchAdd(Segment{Actor: k, Obs: []Observation{{Time: time.Now(), Text: "x", EventID: 11, Importance: 9}}})
	first := memBatchReady(time.Now(), true)
	memBatchAdd(Segment{Actor: k, Obs: []Observation{{Time: time.Now(), Text: "y", EventID: 12, Importance: 9}}})
	second := memBatchReady(time.Now(), true)
	for _, sg := range second {
		if sg.Actor == k {
			t.Fatal("a second call for the same person while the first is in flight")
		}
		memBatchDone(sg.Actor)
	}
	for _, sg := range first {
		memBatchDone(sg.Actor)
	}
	third := memBatchReady(time.Now(), true)
	ok := false
	for _, sg := range third {
		ok = ok || sg.Actor == k
		memBatchDone(sg.Actor)
	}
	if !ok {
		t.Fatal("the waiting batch goes once the first is done")
	}
}

// 6: a duplicate is caught before it's embedded
func TestV230DuplicateBeforeEmbedding(t *testing.T) {
	id := "v230-dup"
	getNPC(id)
	m1 := storeMemory(id, "Jason paid me back the money he owed.", MemoryOpts{Importance: 0.7, Source: "segment"})
	mfMu.Lock()
	av := mfStats.EmbedsAvoided
	mfMu.Unlock()
	m2 := storeMemory(id, "Jason paid me back the money he owed!", MemoryOpts{Importance: 0.7, Source: "segment"})
	if m1 == nil || m2 != m1 {
		t.Fatal("the same memory was stored twice")
	}
	mfMu.Lock()
	defer mfMu.Unlock()
	if mfStats.EmbedsAvoided <= av {
		t.Fatal("the duplicate wasn't counted as an embedding avoided")
	}
}

// 7: what's happening now is in the person's observation log at once (not held for the memory writer)
func TestV230ObservedAtOnce(t *testing.T) {
	a, b := pid('n'), pid('o')
	memWorld(t, Ped{ID: a, Human: true, HP: 200, X: 1}, Ped{ID: b, Human: true, HP: 200, X: 2})
	memoryObserve(ev("dialogue_npc", a, b, "I'll kill you if you talk to the cops"))
	if len(pendingOf(b)) == 0 {
		t.Fatal("a threat isn't in their log straight away")
	}
}

// 8: important events aren't held by the cooldown; minor ones wait (they aren't thrown away)
func TestV230ImportantSkipsCooldown(t *testing.T) {
	v230Cfg(t, func(c *Config) {
		c.MemConsolidateS, c.MemCooldownMin, c.MemImportantMin, c.MemoryConcurrency = 0, 5, 8, 4
	})
	hi, lo := "v230-hi", "v230-lo"
	mcMu.Lock()
	mbLastGen[hi], mbLastGen[lo] = time.Now(), time.Now()
	mcMu.Unlock()
	memBatchAdd(Segment{Actor: hi, Obs: []Observation{{Time: time.Now(), Text: "she died", EventID: 21, Importance: 10}}})
	memBatchAdd(Segment{Actor: lo, Obs: []Observation{{Time: time.Now(), Text: "a small favour", EventID: 22, Importance: 5}}})
	got := memBatchReady(time.Now().Add(time.Second), false)
	gotHi, gotLo := false, false
	for _, sg := range got {
		gotHi = gotHi || sg.Actor == hi
		gotLo = gotLo || sg.Actor == lo
		memBatchDone(sg.Actor)
	}
	mcMu.Lock()
	_, waiting := mbBatches[lo]
	delete(mbBatches, lo)
	mcMu.Unlock()
	if !gotHi || gotLo || !waiting {
		t.Fatalf("important through, minor waiting: hi %v lo %v waiting %v", gotHi, gotLo, waiting)
	}
}

// 9: two witnesses keep their own memory of the same thing
func TestV230PerspectivesKept(t *testing.T) {
	a, b := "v230-wa", "v230-wb"
	getNPC(a)
	getNPC(b)
	m1 := storeMemory(a, "I saw Jason get jumped outside the diner.", MemoryOpts{Importance: 0.7, Source: "witnessed", Events: []int64{9901}})
	m2 := storeMemory(b, "I saw Jason get jumped outside the diner.", MemoryOpts{Importance: 0.7, Source: "witnessed", Events: []int64{9901}})
	if m1 == nil || m2 == nil || m1 == m2 {
		t.Fatal("each witness keeps their own")
	}
}

// 10: never two diary entries for one person at once
func TestV230DiaryOneAtATime(t *testing.T) {
	v230Cfg(t, func(c *Config) { c.DiaryConcurrency = 2 })
	if !diaryReserve("v230-d1") || diaryReserve("v230-d1") {
		t.Fatal("one entry per person at a time")
	}
	if !diaryReserve("v230-d2") || diaryReserve("v230-d3") {
		t.Fatal("the overall limit")
	}
	diaryRelease("v230-d1")
	diaryRelease("v230-d2")
	if !diaryReserve("v230-d1") {
		t.Fatal("free again once done")
	}
	diaryRelease("v230-d1")
}

// 11: a diary's changes never touch their biography
func TestV230BioUntouched(t *testing.T) {
	id := pid('b')
	memWorld(t, Ped{ID: id, Human: true, HP: 200, X: 1})
	withNPC(id, func(n *NPC) { n.Bio = &Bio{Summary: "Grew up in Little Haiti."} })
	applyDiaryChanges(id, "calm", "the cops are useless", "open a shop")
	n := npcSnapshot(id)
	if n.Bio == nil || n.Bio.Summary != "Grew up in Little Haiti." {
		t.Fatal("the bio changed")
	}
}

// 12: manual and API memories are kept as given (even the same words twice)
func TestV230ManualApiKept(t *testing.T) {
	id := "v230-manual"
	getNPC(id)
	a := storeMemory(id, "Remember the code 4471.", MemoryOpts{Source: "manual"})
	b := storeMemory(id, "Remember the code 4471.", MemoryOpts{Source: "api"})
	if a == nil || b == nil || a == b {
		t.Fatal("manual / API memories were merged")
	}
}

// ---------------------------------------------------------------- dialogue and providers (13-30)

// 13: a healthy provider: exactly one request; 29: the prompt (and usage reporting) is sent as is, for caching
func TestV230OneRequest(t *testing.T) {
	var calls atomic.Int32
	var bodies []map[string]any
	var mu sync.Mutex
	v230Route(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		mu.Lock()
		bodies = append(bodies, b)
		mu.Unlock()
		sseWrite(w, "Hey. ", "Good to see you.")
	}, nil)
	for i := 0; i < 2; i++ {
		out, err := dialogueInfer(v230Turn(true), PrioPlayer, "default", v230Msgs, "test", func(string) {})
		if err != nil || !strings.Contains(out, "Good to see you") {
			t.Fatal(out, err)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("two turns, %d requests", calls.Load())
	}
	mu.Lock()
	defer mu.Unlock()
	a, _ := json.Marshal(bodies[0]["messages"])
	b, _ := json.Marshal(bodies[1]["messages"])
	if string(a) != string(b) || bodies[0]["usage"] == nil {
		t.Fatal("the prompt changed between identical turns, or usage isn't asked for")
	}
}

// 14 + 15: a stalled request is cancelled (its connection closed) BEFORE one replacement goes out: never two at once
func TestV230StallSequential(t *testing.T) {
	var calls, active, peak atomic.Int32
	var firstClosed atomic.Bool
	v230Route(t, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body) // (the server notices a closed connection only once the body is read)
		n := calls.Add(1)
		if a := active.Add(1); a > peak.Load() {
			peak.Store(a)
		}
		defer active.Add(-1)
		if n == 1 {
			<-r.Context().Done() // never answers: the client must give up on it
			firstClosed.Store(true)
			return
		}
		if !firstClosed.Load() {
			time.Sleep(50 * time.Millisecond)
		}
		sseWrite(w, "Sorry, ", "I'm here.")
	}, nil)
	t0 := time.Now()
	out, err := dialogueInfer(v230Turn(true), PrioPlayer, "default", v230Msgs, "test", func(string) {})
	if err != nil || !strings.Contains(out, "I'm here") {
		t.Fatal(out, err)
	}
	if calls.Load() != 2 || peak.Load() != 1 || !firstClosed.Load() {
		t.Fatalf("calls %d, at once %d, first closed %v", calls.Load(), peak.Load(), firstClosed.Load())
	}
	if time.Since(t0) > 4*time.Second {
		t.Fatal("took too long")
	}
}

// 16 + 17: a slow upstream is skipped for a while, and used again once it recovers
func TestV230UpstreamCooldownRecovery(t *testing.T) {
	v230Route(t, func(w http.ResponseWriter, r *http.Request) {}, nil)
	for i := 0; i < 3; i++ {
		noteRoute(routeOutcome{Provider: "openrouter", Model: "test/model", Upstream: "Slow Co", Stalled: true})
	}
	ig := ignoredUpstreams("openrouter", "test/model")
	if len(ig) != 1 || ig[0] != "slow-co" {
		t.Fatalf("the slow upstream isn't skipped: %v", ig)
	}
	pr := openRouterPrefs(&inferInfo{Ignore: ig})
	if l, _ := pr["ignore"].([]string); len(l) != 1 {
		t.Fatalf("provider.ignore: %+v", pr)
	}
	rtMu.Lock()
	rtStats[routeKey("openrouter", "test/model", "Slow Co")].Until = time.Now().Add(-time.Second)
	rtMu.Unlock()
	if st := routeState("openrouter", "test/model", "Slow Co"); st != "recovering" {
		t.Fatal("after its cooldown: recovering, got " + st)
	}
	if len(ignoredUpstreams("openrouter", "test/model")) != 0 {
		t.Fatal("still skipped after its cooldown")
	}
	noteRoute(routeOutcome{Provider: "openrouter", Model: "test/model", Upstream: "Slow Co", TTFT: 300 * time.Millisecond, TPS: 60})
	if st := routeState("openrouter", "test/model", "Slow Co"); st != "healthy" {
		t.Fatal("a good call makes it healthy again, got " + st)
	}
}

// 18: the price ceiling, sort and latency preferences go to OpenRouter; reasoning off for an ordinary line
func TestV230RoutingBody(t *testing.T) {
	var body map[string]any
	var hdr string
	v230Route(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		hdr = r.Header.Get("X-OpenRouter-Metadata")
		sseWrite(w, "Yeah.")
	}, func(c *Config) {
		c.ORRouting, c.ORSort, c.ORMaxPricePrompt, c.ORMaxPriceCompletion, c.ORMaxLatencyP90, c.DialogueReasoningOff = true, "latency", 1, 2, 3, true
	})
	if _, err := dialogueInfer(v230Turn(true), PrioPlayer, "default", v230Msgs, "test", func(string) {}); err != nil {
		t.Fatal(err)
	}
	pr, _ := body["provider"].(map[string]any)
	mp, _ := pr["max_price"].(map[string]any)
	if pr["sort"] != "latency" || mp["prompt"] != 1.0 || mp["completion"] != 2.0 || pr["preferred_max_latency"] == nil {
		t.Fatalf("routing: %+v", body["provider"])
	}
	if rz, _ := body["reasoning"].(map[string]any); rz["effort"] != "none" {
		t.Fatalf("reasoning: %+v", body["reasoning"])
	}
	if hdr != "enabled" {
		t.Fatal("router metadata not asked for")
	}
}

// 19 + 20: the player's call never waits; background work waits for it (and on a one-slot local server, for idle)
func TestV230PlayerFirstScheduling(t *testing.T) {
	relBG, _, _ := admit(context.Background(), PrioBackground, "lmstudio")
	t0 := time.Now()
	relP, _, _ := admit(context.Background(), PrioPlayer, "lmstudio")
	if time.Since(t0) > 50*time.Millisecond {
		t.Fatal("the player's call waited behind background work")
	}
	relBG()
	got := make(chan time.Duration, 1)
	go func() {
		s := time.Now()
		r, _, _ := admit(context.Background(), PrioBackground, "lmstudio")
		got <- time.Since(s)
		r()
	}()
	time.Sleep(300 * time.Millisecond)
	relP()
	if d := <-got; d < 250*time.Millisecond {
		t.Fatalf("background work started alongside the player's call (waited %v)", d)
	}
	// NPC talk on a one-slot local server waits for an important call too
	relI, _, _ := admit(context.Background(), PrioImportant, "lmstudio")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if _, _, err := admit(ctx, PrioNormal, "lmstudio"); err == nil {
		t.Fatal("NPC talk ran alongside an important call on a one-slot server")
	}
	relI()
}

// 21 + 24: a turn that's called off makes no request and gives no words
func TestV230CancelledTurnNothing(t *testing.T) {
	var calls atomic.Int32
	v230Route(t, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); sseWrite(w, "late words") }, nil)
	tt := v230Turn(true)
	tt.cancel()
	words := false
	_, err := dialogueInfer(tt, PrioPlayer, "default", v230Msgs, "test", func(string) { words = true })
	if err == nil || words || calls.Load() != 0 {
		t.Fatalf("a called-off turn: err %v, words %v, calls %d", err, words, calls.Load())
	}
	// superseded while waiting: the turn's context ends
	st := &SpeechTurn{}
	ctx, cancel := turnContextFor(st, "v230-nobody", false, false)
	defer cancel()
	st.cancelled.Store(true)
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("a superseded turn wasn't called off")
	}
}

// 22 + 23: superficial guardrails make no new AI call (third person, a name of someone present, made-up past,
// similar wording); only an empty answer to a question and a word-for-word repeat to the player ask again
func TestV230SoftGuardrailsNoCall(t *testing.T) {
	src, _ := os.ReadFile("dialogue.go")
	s := string(src)
	// (2.5.5) 3: the vocabulary rules the player sets to "regenerate" (System Prefixes) ask again too, within the
	// same turn's budget; nothing asks again unless the player made such a rule
	if n := strings.Count(s, "reask(msgs)"); n != 3 {
		t.Fatalf("guardrails that ask again: %d (want 3)", n)
	}
	if strings.Contains(s, "aboutPresentThird(speech") || strings.Contains(s, "chatStreamHedged") {
		t.Fatal("a soft guardrail still asks again, or the parallel re-ask is back")
	}
	if aboutNameThird("I'm handing you Yaneisy's lease papers.", "Yaneisy") {
		t.Fatal("whose papers isn't talking about her")
	}
	if !aboutNameThird("Natasha's been acting shady lately.", "Natasha") {
		t.Fatal("Natasha has been: still about her")
	}
}

// 27 + 30: a provider that always fails: at most the turn's attempts, then it stops; nested asks share the budget
func TestV230BudgetBounded(t *testing.T) {
	var calls atomic.Int32
	v230Route(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(500)
		io.WriteString(w, `{"error":{"message":"down"}}`)
	}, nil)
	tt := v230Turn(true)
	if _, err := dialogueInfer(tt, PrioPlayer, "default", v230Msgs, "test", nil); err == nil {
		t.Fatal("no error from a dead provider")
	}
	if _, err := dialogueInfer(tt, PrioPlayer, "default", v230Msgs, "test", nil); err == nil {
		t.Fatal("a guardrail ask after the budget is spent went out")
	}
	if calls.Load() != 2 {
		t.Fatalf("%d requests for one turn (budget 2)", calls.Load())
	}
	b := &dlgTurn{Budget: 2, Deadline: time.Now().Add(time.Minute), ctx: context.Background()}
	if !b.take() || !b.take() || b.take() {
		t.Fatal("the budget")
	}
}

// 28: the answer to the player has its own voice slot: other lines' voices can't hold it up
func TestV230PlayerVoiceSlot(t *testing.T) {
	for i := 0; i < cap(synthSem); i++ {
		synthSem <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(synthSem); i++ {
			<-synthSem
		}
	}()
	select {
	case synthP0Sem <- struct{}{}:
		<-synthP0Sem
	case <-time.After(100 * time.Millisecond):
		t.Fatal("the player's voice slot is shared")
	}
}

// ---------------------------------------------------------------- voices (31-43)

func v230Voices(t *testing.T, engine string) {
	v230Cfg(t, func(c *Config) { c.TTSEngine = engine; c.MaleVoices, c.FemaleVoices = nil, nil })
}

// 31 + 32: someone met for the first time (no bio) gets a verified voice of their sex
func TestV230FirstContactVoice(t *testing.T) {
	v230Voices(t, "windows")
	for _, male := range []bool{true, false} {
		n := NPC{Key: fmt.Sprint("v230-first-", male), Name: "x", Male: male}
		v, r := ResolveNPCVoice(n, "", "stock", false)
		want := map[bool]string{true: "male", false: "female"}[male]
		if v == "" || voiceClass("windows", v) != want || r.Gender != want {
			t.Fatalf("%v: %q %+v", male, v, r)
		}
	}
}

// 33: someone nobody can resolve gets no voice (never "female because false")
func TestV230UnresolvedNoVoice(t *testing.T) {
	v230Voices(t, "windows")
	n := npcSnapshot("v230-no-such-ped")
	if v, r := ResolveNPCVoice(n, voiceFor(n), "stock", false); v != "" || r.Gender != "unknown" {
		t.Fatalf("unresolved got %q (%s)", v, r.Gender)
	}
	if _, err := synthesizeNPCOpt("hello", n, voiceFor(n), "", false); err != errNoVerifiedVoice {
		t.Fatalf("unresolved was voiced: %v", err)
	}
}

// 34 + 38: a woman's voice in the men's list, or a saved voice of the other sex, is turned down
func TestV230WrongListedVoice(t *testing.T) {
	v230Cfg(t, func(c *Config) { c.TTSEngine = "windows"; c.MaleVoices = []string{"Microsoft Zira Desktop"} })
	n := NPC{Key: "v230-wrong", Male: true}
	v, r := ResolveNPCVoice(n, voiceFor(n), "stock", false)
	if voiceClass("windows", v) != "male" || len(r.Rejected) == 0 {
		t.Fatalf("got %q %+v", v, r)
	}
	if ok, _ := voiceFits("windows", "Microsoft Zira Desktop", true); ok {
		t.Fatal("a saved woman's voice fits a man")
	}
}

// 35: ElevenLabs never gives a woman its default man's voice
func TestV230ElevenNoMaleDefault(t *testing.T) {
	v230Voices(t, "elevenlabs")
	n := NPC{Key: "v230-el", Male: false}
	v, _ := ResolveNPCVoice(n, elevenMale[0], "stock", false)
	if voiceClass("elevenlabs", v) != "female" {
		t.Fatalf("got %q", v)
	}
	if _, err := elevenLabsSpeech(C(), "hi", "", nil); err == nil {
		t.Fatal("an empty voice was filled in")
	}
}

// 36: a clone that isn't there (failed) falls back to a voice of the right sex
func TestV230FailedCloneFallback(t *testing.T) {
	v230Voices(t, "inworld")
	n := NPC{Key: "v230-clone", Male: true}
	v, r := ResolveNPCVoice(n, "default-unknown-clone-id", "clone", false)
	if voiceClass("inworld", v) != "male" || r.Source != "stock" {
		t.Fatalf("got %q %+v", v, r)
	}
}

// 37: the first line never waits for a voice being designed
func TestV230NoDesignWait(t *testing.T) {
	src, _ := os.ReadFile("voices.go")
	s := string(src)
	i := strings.Index(s, "func synthesizeNPCOpt(")
	j := strings.Index(s[i:], "\nfunc ")
	if strings.Contains(s[i:i+j], "waitDesigned(") {
		t.Fatal("a line waits for a designed voice")
	}
}

// 39: an entity reused by someone else doesn't say the old person's line
func TestV230EntityReuse(t *testing.T) {
	worldMu.Lock()
	old := world
	world = &Snapshot{Peds: []Ped{{ID: "v230-ent", Human: true, Male: false, Model: 222}}}
	worldMu.Unlock()
	defer func() { worldMu.Lock(); world = old; worldMu.Unlock() }()
	u := &utterance{id: "v230-ent", npc: &NPC{Key: "old-man", Male: true, Model: 111}}
	if !voiceStale(u) {
		t.Fatal("the old occupant's line would play")
	}
	u2 := &utterance{id: "v230-ent", npc: &NPC{Key: "her", Male: false, Model: 222}}
	if voiceStale(u2) {
		t.Fatal("her own line was dropped")
	}
}

// 40: a line made ahead is only used for the same person, sex, voice, tone and text
func TestV230PrepKeyed(t *testing.T) {
	v230Voices(t, "windows")
	n := NPC{Key: "v230-prep", Male: true, Model: 5}
	prepMu.Lock()
	prepAudio[prepKey(&n, "Microsoft David Desktop", "calm", "hey")] = &PCM{Rate: 16000}
	prepMu.Unlock()
	f := n
	f.Male = false
	if takePrepAudioFor(&f, "Microsoft David Desktop", "calm", "hey") != nil {
		t.Fatal("used for someone of the other sex")
	}
	if takePrepAudioFor(&NPC{}, "Microsoft David Desktop", "calm", "hey") != nil {
		t.Fatal("used for an unresolved person")
	}
	if takePrepAudioFor(&n, "Microsoft David Desktop", "calm", "hey") == nil {
		t.Fatal("not used for the right person")
	}
}

// 41: Pocket-TTS / Qwen3-TTS falling back to Windows keep the sex
func TestV230FallbackKeepsSex(t *testing.T) {
	if v := sapiFallback(2, "pvoice:marius"); sapiClass(v) != "female" {
		t.Fatalf("a woman with a man's Pocket voice name fell back to %q", v)
	}
	if v := sapiFallback(1, ""); sapiClass(v) != "male" {
		t.Fatalf("got %q", v)
	}
	if v := sapiFallback(0, "pvoice:not-a-known-voice"); v != "" {
		t.Fatalf("an unknown voice fell back to %q", v)
	}
	if pocketClass("pref:f:abc") != "female" || pocketClass("pvoice:javert") != "male" {
		t.Fatal("pocket voice classes")
	}
}

// 42: no voice of their sex on this engine: the line is a subtitle
func TestV230NoVoiceSubtitles(t *testing.T) {
	v230Voices(t, "piper") // no Piper voices installed in the test
	if len(piperVoicePool(false)) > 0 {
		t.Skip("Piper voices are installed here")
	}
	v, r := ResolveNPCVoice(NPC{Key: "v230-piper", Male: false}, "", "stock", false)
	if v != "" || r.Source != "none" {
		t.Fatalf("got %q %+v", v, r)
	}
}

// 43: several people arriving at once each get a voice of their own sex
func TestV230ManyAtOnce(t *testing.T) {
	v230Voices(t, "windows")
	var wg sync.WaitGroup
	var bad atomic.Int32
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			male := i%2 == 0
			v, _ := ResolveNPCVoice(NPC{Key: fmt.Sprint("v230-many-", i), Male: male}, "", "stock", false)
			if voiceClass("windows", v) != map[bool]string{true: "male", false: "female"}[male] {
				bad.Add(1)
			}
		}(i)
	}
	wg.Wait()
	if bad.Load() > 0 {
		t.Fatalf("%d got a voice of the other sex", bad.Load())
	}
}
