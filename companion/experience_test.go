package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var exp254Seq atomic.Int64

// exp254Person: a kept person of their own (an id no other test uses).
func exp254Person(t *testing.T, name string) NPC {
	t.Helper()
	vn := fmt.Sprintf("exp254-%d", exp254Seq.Add(1))
	npcMu.Lock()
	npcs["vn:"+vn] = &NPC{Key: "vn:" + vn, ID: "vn:" + vn, VNID: vn, UUID: "uuid-" + vn, Name: name, Persistent: true, Following: true, PersistedAt: time.Now().Add(-time.Hour), LastSeen: time.Now()}
	npcMu.Unlock()
	t.Cleanup(func() { npcMu.Lock(); delete(npcs, "vn:"+vn); npcMu.Unlock() })
	n, ok := personaByID(vn)
	if !ok || n.Key == "" {
		t.Fatal("not kept")
	}
	return n
}

func exp254Mems(key, epID string) int {
	c := 0
	for _, m := range memoriesOf(key) {
		if m.EpisodeID == epID {
			c++
		}
	}
	return c
}

func exp254Drive(epID string, facts []ExperienceFact, safe, long bool) *ExperienceEpisode {
	return &ExperienceEpisode{ID: epID, Category: "driving", Subject: "player", Facts: facts, OutcomeConfidence: 1,
		Factors: map[string]bool{"safe": safe, "long_enough": long}, Summary: "You drove around town.", Importance: 0.5}
}

func TestExp254SameOccurrenceTwiceOneMemory(t *testing.T) {
	n := exp254Person(t, "Ana Exp")
	ep := exp254Drive(fmt.Sprintf("ep-test-%d", exp254Seq.Add(1)), []ExperienceFact{{ID: "f1", Type: "serious_collision", Text: "slammed into another car", Confidence: 1}}, false, true)
	pe := []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}}
	commitEpisode(ep, pe)
	commitEpisode(ep, pe)
	if c := exp254Mems(n.Key, ep.ID); c != 1 {
		t.Fatalf("%d memories of one episode", c)
	}
	b, _ := learnedBeliefFor(n.Key, "player", "driving_safety")
	if b.NegativeEvidence != 1 {
		t.Fatalf("evidence counted %d times", b.NegativeEvidence)
	}
}

func TestExp254DistinctOccurrencesSameText(t *testing.T) {
	n := exp254Person(t, "Bea Exp")
	o := MemoryOpts{Importance: 0.8, Source: "test", OccurrenceIDs: []string{"occ-a"}}
	storeMemory(n.Key, "A man was shot outside the bar.", o)
	o.OccurrenceIDs = []string{"occ-b"}
	storeMemory(n.Key, "A man was shot outside the bar.", o)
	c := 0
	for _, m := range memoriesOf(n.Key) {
		if m.Content == "A man was shot outside the bar." {
			c++
		}
	}
	if c != 2 {
		t.Fatalf("two different shootings with the same words: %d memories", c)
	}
	o.OccurrenceIDs = []string{"occ-b"}
	storeMemory(n.Key, "A man was shot outside the bar.", o)
	c = 0
	for _, m := range memoriesOf(n.Key) {
		if m.Content == "A man was shot outside the bar." {
			c++
		}
	}
	if c != 2 {
		t.Fatalf("the same shooting stored again: %d", c)
	}
}

func TestExp254ConcurrentStoreDedupe(t *testing.T) {
	n := exp254Person(t, "Cy Exp")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			storeMemory(n.Key, "The car flipped on the causeway.", MemoryOpts{Importance: 0.8, Source: "test", OccurrenceIDs: []string{"occ-flip"}})
		}()
	}
	wg.Wait()
	c := 0
	for _, m := range memoriesOf(n.Key) {
		if m.Content == "The car flipped on the causeway." {
			c++
		}
	}
	if c != 1 {
		t.Fatalf("%d copies from concurrent stores", c)
	}
}

func TestExp254SafeDrivingOutweighsOneCrash(t *testing.T) {
	n := exp254Person(t, "Dee Exp")
	pe := []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}}
	commitEpisode(exp254Drive(fmt.Sprintf("ep-test-%d", exp254Seq.Add(1)), []ExperienceFact{{ID: "f1", Type: "serious_collision", Text: "x", Confidence: 1}}, false, true), pe)
	b1, _ := learnedBeliefFor(n.Key, "player", "driving_safety")
	if b1.Value >= 0 {
		t.Fatalf("a crash didn't count: %v", b1.Value)
	}
	for i := 0; i < 8; i++ {
		commitEpisode(exp254Drive(fmt.Sprintf("ep-test-%d", exp254Seq.Add(1)), nil, true, true), pe)
	}
	b2, _ := learnedBeliefFor(n.Key, "player", "driving_safety")
	if b2.Value <= b1.Value || b2.PositiveEvidence != 8 {
		t.Fatalf("safe drives didn't improve it: %v -> %v (%d)", b1.Value, b2.Value, b2.PositiveEvidence)
	}
}

func TestExp254NPCDriverNotBlamedOnPlayer(t *testing.T) {
	n := exp254Person(t, "Eve Exp")
	d := exp254Person(t, "Fox Exp")
	ep := exp254Drive(fmt.Sprintf("ep-test-%d", exp254Seq.Add(1)), []ExperienceFact{{ID: "f1", Type: "serious_collision", Text: "x", Confidence: 1}}, false, true)
	ep.Subject = d.Key
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}})
	if _, ok := learnedBeliefFor(n.Key, "player", "driving_safety"); ok {
		t.Fatal("the player blamed for someone else's driving")
	}
	if b, ok := learnedBeliefFor(n.Key, d.Key, "driving_safety"); !ok || b.Value >= 0 {
		t.Fatalf("the driver wasn't: %+v", b)
	}
}

func TestExp254CounterResetNotDoubleCounted(t *testing.T) {
	j := &drivingJourney{}
	s := &Snapshot{}
	s.Player.Chits = []CarHit{{N: 5000, K: "v", F: 7000}}
	updateDrivingEpisode(j, nil, s)
	updateDrivingEpisode(j, nil, s) // the same hit seen again
	if len(j.Facts) != 1 {
		t.Fatalf("%d facts from one hit", len(j.Facts))
	}
	s2 := &Snapshot{}
	s2.Player.Chits = []CarHit{{N: 3, K: "f", F: 2000}} // a new plugin run
	updateDrivingEpisode(j, s, s2)
	if len(j.Facts) != 2 || j.Facts[1].Type != "collision" {
		t.Fatalf("after a counter reset: %+v", j.Facts)
	}
}

func TestExp254RobberyUnknownIsNotSuccess(t *testing.T) {
	o, c := resolveRobberyOutcome(ActivitySession{Status: "ended"}, map[string]bool{})
	if o != "unknown" || c > 0.6 {
		t.Fatalf("%s %v", o, c)
	}
	if o, _ := resolveRobberyOutcome(ActivitySession{}, map[string]bool{"escalated": true}); o != "escalated" {
		t.Fatal(o)
	}
}

func TestExp254WitnessIsNotParticipant(t *testing.T) {
	w := exp254Person(t, "Gil Exp")
	ep := &ExperienceEpisode{ID: fmt.Sprintf("ep-test-%d", exp254Seq.Add(1)), Category: "robbery", Subject: "player", OutcomeConfidence: 0.5,
		Outcome: "unknown", Factors: map[string]bool{}, Summary: "A robbery at a store.", Importance: 0.5}
	commitEpisode(ep, []PersonalExperience{{NPCKey: w.Key, Role: "witness", Perception: "direct_witness", Confidence: 1}})
	p, ok := experienceForNPC(w.Key, ep.ID)
	if !ok || p.Role != "witness" || p.Perception != "direct_witness" {
		t.Fatalf("%+v", p)
	}
}

func TestExp254FriendDeathMoreSignificantThanStranger(t *testing.T) {
	n := exp254Person(t, "Hal Exp")
	friend := exp254Person(t, "Ivy Exp")
	mk := func(dead string) ExperienceAppraisal {
		ep := ExperienceEpisode{Category: "death", ParticipantRoles: map[string]string{"dead": dead}, Factors: map[string]bool{"violent": true}}
		return appraiseExperience(n, ep, PersonalExperience{NPCKey: n.Key, Perception: "direct_witness", Confidence: 1})
	}
	if f, s := mk(friend.Key), mk(""); f.Significance <= s.Significance || f.Sadness <= s.Sadness {
		t.Fatalf("friend %+v stranger %+v", f, s)
	}
}

func TestExp254AffectDecays(t *testing.T) {
	a := ExperienceAffectState{Stress: 0.8, Grief: 0.6, LastUpdatedAt: time.Now().Add(-3 * time.Hour)}
	d := decayAffect(a, time.Now())
	if d.Stress >= a.Stress || d.Grief >= a.Grief {
		t.Fatalf("no fade: %+v", d)
	}
	b := decayAffect(ExperienceAffectState{Stress: 0.8, LastUpdatedAt: time.Now().Add(time.Hour)}, time.Now())
	if b.Stress != 0.8 {
		t.Fatal("a clock going backwards changed it")
	}
}

func TestExp254DevelopmentBounded(t *testing.T) {
	n := exp254Person(t, "Jo Exp")
	for i := 0; i < 80; i++ {
		ep := ExperienceEpisode{ID: fmt.Sprintf("ep-dev-%d-%d", exp254Seq.Load(), i), Category: "death", Factors: map[string]bool{"violent": true}}
		updatePersonalityDevelopment(n, ep, ExperienceAppraisal{Significance: 0.9, Fear: 0.9, Sadness: 0.9})
	}
	for k, d := range developmentOf(n.Key) {
		if d > C().ExpMaxTraitDelta || d < -C().ExpMaxTraitDelta {
			t.Fatalf("%s moved %d", k, d)
		}
	}
	base := alignTraits(n, traitsOfRaw(n))
	eff := effectiveTraitsOf(n, base)
	for k, v := range eff {
		if v < -100 || v > 100 {
			t.Fatalf("%s = %d", k, v)
		}
	}
	if traitsOfRaw(npcSnapshot(n.ID))["empathy"] != traitsOfRaw(n)["empathy"] {
		t.Fatal("the stored traits were changed")
	}
}

func TestExp254TraitsByHandNeverChange(t *testing.T) {
	n := exp254Person(t, "Kai Exp")
	withNPC(n.ID, func(x *NPC) { x.TraitsByHand = true })
	n = npcSnapshot(n.ID)
	updatePersonalityDevelopment(n, ExperienceEpisode{ID: "ep-hand", Category: "death"}, ExperienceAppraisal{Significance: 0.9, Fear: 0.9})
	if len(developmentOf(n.Key)) != 0 {
		t.Fatal("hand-set traits developed")
	}
}

func TestExp254RecallExposureIsNotDiscussion(t *testing.T) {
	n := exp254Person(t, "Lu Exp")
	ep := exp254Drive(fmt.Sprintf("ep-test-%d", exp254Seq.Add(1)), []ExperienceFact{{ID: "f1", Type: "serious_collision", Text: "x", Confidence: 1}}, false, true)
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}})
	markExperienceExposed(n.Key, []string{ep.ID})
	p, _ := experienceForNPC(n.Key, ep.ID)
	if !p.LastDiscussedAt.IsZero() || p.TimesDiscussed != 0 {
		t.Fatal("being in the prompt counted as talking about it")
	}
}

func TestExp254DialogueIsNotEvidence(t *testing.T) {
	n := exp254Person(t, "Mo Exp")
	experienceOnDialogue(Event{Type: "dialogue", Originator: n.ID, Data: map[string]any{"dialogue": "You drive like a maniac, you crash every time."}})
	if _, ok := learnedBeliefFor(n.Key, "player", "driving_safety"); ok {
		t.Fatal("a line became driving evidence")
	}
}

func TestExp254SaveReload(t *testing.T) {
	n := exp254Person(t, "Ned Exp")
	ep := exp254Drive(fmt.Sprintf("ep-test-%d", exp254Seq.Add(1)), nil, true, true)
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}})
	flushExperienceState()
	expMu.Lock()
	expStore, expPath = nil, ""
	expMu.Unlock()
	if _, ok := experienceForNPC(n.Key, ep.ID); !ok {
		t.Fatal("lost on reload")
	}
	if b, _ := learnedBeliefFor(n.Key, "player", "driving_safety"); b.PositiveEvidence != 1 {
		t.Fatalf("belief after reload %+v", b)
	}
}

func TestExp254Disabled(t *testing.T) {
	n := exp254Person(t, "Oz Exp")
	cfgMu.Lock()
	cfg.LivingExperiences = false
	cfgMu.Unlock()
	defer func() { cfgMu.Lock(); cfg.LivingExperiences = true; cfgMu.Unlock() }()
	ep := exp254Drive(fmt.Sprintf("ep-test-%d", exp254Seq.Add(1)), nil, true, true)
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}})
	if _, ok := experienceForNPC(n.Key, ep.ID); ok {
		t.Fatal("recorded while off")
	}
	if l, _ := buildExperienceContext(n, nil, n.ID, "player", `"hey"`, false); len(l) != 0 {
		t.Fatal("context while off")
	}
}

func TestExp254RecallBringsBackSharedDriveNotInCombat(t *testing.T) {
	n := exp254Person(t, "Pia Exp")
	ep := exp254Drive(fmt.Sprintf("ep-test-%d", exp254Seq.Add(1)), []ExperienceFact{{ID: "f1", Type: "serious_collision", Text: "slammed into another car", Confidence: 1}}, false, true)
	ep.Summary, ep.ActorKeys = "You drove and slammed into another car on the causeway.", []string{n.Key, "player"}
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}})
	l, ids := buildExperienceContext(n, nil, n.ID, "player", `"remember the causeway?"`, false)
	found := false
	for _, id := range ids {
		found = found || id == ep.ID
	}
	if !found || len(l) == 0 {
		t.Fatalf("not recalled: %v %v", l, ids)
	}
	if l, _ := buildExperienceContext(n, nil, n.ID, "player", `"remember the causeway?"`, true); len(l) != 0 {
		t.Fatal("recall in a fight")
	}
	if got := compactExperienceContext([]string{"a b c d e f g h", "x y z"}, 3); len(got) != 1 {
		t.Fatalf("budget: %v", got)
	}
}
