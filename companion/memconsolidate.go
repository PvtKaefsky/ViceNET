package main

// (2.3.0) Memory consolidation before any AI call. A person's closed stretches of events no longer each become a
// memory call: they're batched per person (by their persistent key), and one call writes up the whole batch once
// it's gone quiet (mem_consolidate_s) and their last memory call is a while back (mem_cooldown_min). Someone sees a
// gun drawn, sees you attacked, fights, gets away with you and talks about it after: one memory, not five.
//
//   - One memory call per person at a time (never two for the same person: the second waits, merged into the batch).
//   - memory_concurrency calls at once overall (1 by default for new installs).
//   - A batch with something exceptional in it (a death, a big betrayal: importance mem_important_min or more) isn't
//     held by the cooldown; the cooldown only batches, it never throws an event away.
//   - Working Memory and the Situation System are untouched: they see every event the moment it happens.
//   - A batch that's only structured facts (a payment, a hire, a job done: every event carries who did what) is
//     stored as the plain record of those facts: no AI call.

import (
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

type memBatch struct {
	Key     string
	Obs     []Observation
	First   time.Time
	LastAdd time.Time
	Top     int
}

var (
	mcMu       sync.Mutex
	mbBatches  = map[string]*memBatch{}
	mbInflight = map[string]bool{}
	mbRunning  int
	mbLastGen  = map[string]time.Time{}
	mbStats    struct {
		Consolidated  int `json:"segments_consolidated"`
		Batches       int `json:"batches_written"`
		Deterministic int `json:"deterministic_records"`
		WaitingCool   int `json:"waiting_on_cooldown"`
	}
)

// memBatchAdd: a closed stretch joins its person's batch (merged with what's waiting, in time order, each event once).
func memBatchAdd(sg Segment) {
	if len(sg.Obs) == 0 {
		return
	}
	mcMu.Lock()
	defer mcMu.Unlock()
	b := mbBatches[sg.Actor]
	if b == nil {
		b = &memBatch{Key: sg.Actor, First: time.Now()}
		mbBatches[sg.Actor] = b
	} else {
		mbStats.Consolidated++
	}
	seen := map[int64]bool{}
	for _, o := range b.Obs {
		if o.EventID != 0 {
			seen[o.EventID] = true
		}
	}
	for _, o := range sg.Obs {
		if o.EventID != 0 && seen[o.EventID] {
			continue
		}
		b.Obs = append(b.Obs, o)
		b.Top = max(b.Top, o.Importance)
	}
	sort.SliceStable(b.Obs, func(i, j int) bool { return b.Obs[i].Time.Before(b.Obs[j].Time) })
	// a long situation: the most important events are kept (the oldest minor ones go first)
	if lim := max(C().MemMaxEvents*3, 30); len(b.Obs) > lim {
		for len(b.Obs) > lim {
			drop := -1
			for i, o := range b.Obs {
				if o.Importance < b.Top && o.Type != "thought" {
					drop = i
					break
				}
			}
			if drop < 0 {
				drop = 0
			}
			b.Obs = append(b.Obs[:drop], b.Obs[drop+1:]...)
		}
	}
	b.LastAdd = time.Now()
}

// memBatchReady: the batches that can be written now (and are marked in flight).
func memBatchReady(now time.Time, force bool) []Segment {
	c := C()
	quiet := time.Duration(max(c.MemConsolidateS, 0)) * time.Second
	cool := time.Duration(max(c.MemCooldownMin, 0)) * time.Minute
	imp := c.MemImportantMin
	if imp <= 0 {
		imp = 8
	}
	conc := c.MemoryConcurrency
	if conc <= 0 {
		conc = 1
	}
	mcMu.Lock()
	defer mcMu.Unlock()
	keys := make([]string, 0, len(mbBatches))
	for k := range mbBatches {
		keys = append(keys, k)
	}
	// the most important batch first, then the oldest
	sort.Slice(keys, func(i, j int) bool {
		a, b := mbBatches[keys[i]], mbBatches[keys[j]]
		if a.Top != b.Top {
			return a.Top > b.Top
		}
		return a.First.Before(b.First)
	})
	var out []Segment
	waiting := 0
	for _, k := range keys {
		b := mbBatches[k]
		if mbInflight[k] {
			continue // one call per person at a time: this batch waits for theirs to finish
		}
		if !force && now.Sub(b.LastAdd) < quiet {
			continue
		}
		if !force && b.Top < imp && now.Sub(mbLastGen[k]) < cool {
			waiting++
			continue
		}
		if mbRunning >= conc && !force {
			break
		}
		delete(mbBatches, k)
		mbInflight[k] = true
		mbRunning++
		out = append(out, Segment{Actor: k, Obs: b.Obs})
	}
	mbStats.WaitingCool = waiting
	return out
}

// memBatchDone: the person's call is over (stored, skipped or failed): the next one may go.
func memBatchDone(key string) {
	mcMu.Lock()
	delete(mbInflight, key)
	mbRunning--
	mbLastGen[key] = time.Now()
	mcMu.Unlock()
}

// runMemBatches: the one dispatcher of memory calls.
func runMemBatches() {
	for {
		time.Sleep(2 * time.Second)
		for _, sg := range memBatchReady(time.Now(), false) {
			go func(sg Segment) {
				defer memBatchDone(sg.Actor)
				mcMu.Lock()
				mbStats.Batches++
				mcMu.Unlock()
				generateMemory(sg)
			}(sg)
		}
	}
}

// deterministicOnly: every event in it is a structured fact (who did what to whom), and nothing in it is talk
// whose meaning a record can't hold: the record is the memory.
func deterministicOnly(obs []Observation) bool {
	n := 0
	for _, o := range obs {
		if o.Type == "thought" {
			continue
		}
		if o.Fact == nil || isTalkType(o.Type) || !factEventTypes[o.Type] {
			return false
		}
		n++
	}
	return n > 0 && n <= 4
}

// factEventTypes: events whose record says all there is to it (who gave whom what, who got hired); anything
// else (someone starting to follow you, a name learned along the way, a fight) is written up with its context.
var factEventTypes = map[string]bool{"money_sent": true, "item_given": true, "item_handed": true, "gun_given": true, "gun_received": true,
	"activity_completed": true, "car_refueled": true, "car_repaired": true, "car_resprayed": true}

func isTalkType(t string) bool {
	switch t {
	case "dialogue", "dialogue_npc", "dialogue_player", "speech", "phone", "text", "player_text":
		return true
	}
	return false
}

func memBatchStatus() map[string]any {
	mcMu.Lock()
	defer mcMu.Unlock()
	obs := 0
	for _, b := range mbBatches {
		obs += len(b.Obs)
	}
	return map[string]any{"waiting_batches": len(mbBatches), "waiting_events": obs, "in_flight": mbRunning,
		"consolidated": mbStats.Consolidated, "batches_written": mbStats.Batches, "deterministic_records": mbStats.Deterministic,
		"waiting_on_cooldown": mbStats.WaitingCool}
}

// topImportance: the most an event in the stretch mattered (0-10).
func topImportance(obs []Observation) int {
	t := 0
	for _, o := range obs {
		if o.Type != "thought" {
			t = max(t, o.Importance)
		}
	}
	return t
}

// normMem: a memory's words for comparing (case, punctuation and spacing ignored).
func normMem(s string) string {
	var b strings.Builder
	sp := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			sp = false
		} else if !sp {
			b.WriteByte(' ')
			sp = true
		}
	}
	return strings.TrimSpace(b.String())
}

// duplicateMemory (2.3.0): an existing memory of this person that m adds nothing to: the same words, or exactly
// the same source events with no more to it. Manual and API memories are always kept as given.
func duplicateMemory(key string, m *Memory) *Memory {
	memMu.Lock()
	defer memMu.Unlock()
	return duplicateMemoryLocked(key, m)
}

// duplicateMemoryLocked (2.5.4): the same memory already kept for this person (caller holds memMu):
//   - the same episode (one memory per person per episode), or the same set of occurrences: a duplicate;
//   - the same words of a DIFFERENT occurrence (two strangers who died in front of you, hours apart): two memories;
//   - nothing to tell occurrences apart (a thought, a legacy record): the same words are a duplicate, as before;
//   - by hand or from the API: never.
func duplicateMemoryLocked(key string, m *Memory) *Memory {
	if m.Source == "manual" || m.Source == "api" {
		return nil
	}
	nc := normMem(m.Content)
	if nc == "" {
		return nil
	}
	for _, x := range memories[key] {
		if x.Invalid != "" {
			continue
		}
		if m.EpisodeID != "" && x.EpisodeID == m.EpisodeID {
			return x
		}
		if len(m.OccurrenceIDs) > 0 && sameOccurrenceSet(x.OccurrenceIDs, m.OccurrenceIDs) {
			return x
		}
		distinct := (len(m.OccurrenceIDs) > 0 || m.EpisodeID != "") && (len(x.OccurrenceIDs) > 0 || x.EpisodeID != "")
		if distinct {
			continue // both know which occurrence they are, and they aren't the same one
		}
		if normMem(x.Content) == nc {
			return x
		}
		// the event numbers start again with every run: they only tell one run's events apart
		if len(m.Events) > 0 && len(m.OccurrenceIDs) == 0 && len(x.OccurrenceIDs) == 0 && x.Time.After(processStart) &&
			sameEvents(x.Events, m.Events) && len(nc) <= len(normMem(x.Content))+20 {
			return x
		}
	}
	return nil
}

// sameOccurrenceSet: the same occurrences, all of them.
func sameOccurrenceSet(a, b []string) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	set := map[string]bool{}
	for _, x := range a {
		set[x] = true
	}
	for _, x := range b {
		if !set[x] {
			return false
		}
	}
	return true
}

// memoryOccurrencesKnown: the occurrences this person already has a memory of.
func memoryOccurrencesKnown(key string) map[string]bool {
	memMu.Lock()
	defer memMu.Unlock()
	out := map[string]bool{}
	for _, m := range memories[key] {
		for _, o := range m.OccurrenceIDs {
			out[o] = true
		}
	}
	return out
}

func sameEvents(a, b []int64) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	set := map[int64]bool{}
	for _, x := range a {
		set[x] = true
	}
	for _, x := range b {
		if !set[x] {
			return false
		}
	}
	return true
}

var (
	embReuseMu sync.Mutex
	embReuse   = map[string][]float32{} // model|normalized content -> its embedding (any person's)
)

// embedFor (2.3.0): a memory's embedding without needless remote calls: the same words already embedded with the
// same model are reused; thoughts, moods, goals and low-value records get the offline embedder; while the player
// waits on a reply, the offline one now and the remote one afterwards.
func embedFor(m *Memory) ([]float32, string, bool) {
	c := C()
	remote := c.EmbeddingProvider != "" && c.EmbeddingProvider != "local"
	if !remote {
		return localEmbed(m.Content), "local-hash-384", false
	}
	k := c.EmbeddingProvider + "|" + c.EmbeddingModel + "|" + normMem(m.Content)
	embReuseMu.Lock()
	v, ok := embReuse[k]
	embReuseMu.Unlock()
	if ok {
		mfCount(func(s *memFilterStats) { s.EmbedsAvoided++ })
		return v, c.EmbeddingModel, false
	}
	lowValue := m.Source == "thought" || m.Importance < 0.4
	for _, t := range m.Tags {
		if t == "mood" || t == "goal" || t == "opinion" {
			lowValue = true
		}
	}
	if lowValue {
		mfCount(func(s *memFilterStats) { s.EmbedsAvoided++ })
		return localEmbed(m.Content), "local-hash-384", false
	}
	if playerWaiting() { // the remote one is made after the reply (reembedLater, once it's stored)
		return localEmbed(m.Content), "local-hash-384", true
	}
	ev, model := embedText(m.Content)
	if model == c.EmbeddingModel {
		embReuseMu.Lock()
		if len(embReuse) > 4000 {
			embReuse = map[string][]float32{}
		}
		embReuse[k] = ev
		embReuseMu.Unlock()
	}
	return ev, model, false
}

// reembedLater: the remote embedding, once the player's reply is out.
func reembedLater(actor string, id int64, content string) {
	waitForegroundIdle()
	c := C()
	k := c.EmbeddingProvider + "|" + c.EmbeddingModel + "|" + normMem(content)
	ev, model := embedText(content)
	if model != C().EmbeddingModel {
		return
	}
	memMu.Lock()
	for i, x := range memories[actor] {
		if x.ID == id && x.Content == content { // a fresh copy: anyone reading the old one keeps reading it unchanged
			cp := *x
			cp.Embedding, cp.EmbedModel = ev, model
			memories[actor][i] = &cp
			memDirty = true
			break
		}
	}
	memMu.Unlock()
	embReuseMu.Lock()
	embReuse[k] = ev
	embReuseMu.Unlock()
}

// flushMemBatches: everything waiting is written up now (the dashboard's flush; the cooldown and quiet time don't
// apply). Waits for segments just closed to reach their batches first.
func flushMemBatches() {
	for t0 := time.Now(); time.Since(t0) < 2*time.Second; time.Sleep(50 * time.Millisecond) {
		memMu.Lock()
		q := segStats.Queued
		memMu.Unlock()
		if q <= 0 && len(segQueue) == 0 {
			break
		}
	}
	for _, sg := range memBatchReady(time.Now(), true) {
		go func(sg Segment) {
			defer memBatchDone(sg.Actor)
			mcMu.Lock()
			mbStats.Batches++
			mcMu.Unlock()
			generateMemory(sg)
		}(sg)
	}
}
