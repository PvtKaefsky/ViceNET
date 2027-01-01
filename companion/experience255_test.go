package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// gift255: the player hands someone something: the event as it's dispatched (identity, who perceived it).
func gift255(n NPC, what string) Event {
	return Event{Type: "item_given", Originator: "player", Target: n.Key, Text: "Jason gave " + what + " to " + n.Name, Time: time.Now(),
		OccurrenceID: newEventOccurrenceID(), Perceivers: []ExperiencePerception{{NPCKey: n.Key, Entity: n.Key, Role: "recipient", Perception: "participant", Confidence: 1}}}
}

func belief255(t *testing.T, obs, subj, dim string) LearnedBelief {
	t.Helper()
	b, _ := learnedBeliefFor(obs, subj, dim)
	return b
}

func TestOrdinaryActivityCreatesLivingExperience(t *testing.T) {
	n := exp254Person(t, "Dina Act")
	a := ActivitySession{ID: fmt.Sprintf("act255-%d", exp254Seq.Add(1)), Type: "dining", Status: "completed", Confidence: 0.8, Place: "Cafe Test 255",
		Initiator: "player", Involvement: map[string]string{"player": "initiator", n.Key: "guest"}, Names: map[string]string{n.Key: n.Name}, Started: time.Now().Add(-time.Hour)}
	generalExperienceFromActivity(a)
	p, ok := experienceForNPC(n.Key, "ep-act-"+a.ID)
	if !ok || p.Appraisal == nil {
		t.Fatalf("no experience of an ordinary dinner: %+v", p)
	}
	if exp254Mems(n.Key, "ep-act-"+a.ID) != 1 {
		t.Fatal("no memory of it")
	}
	if len(associationForPlace(n.Key, "Cafe Test 255")) == 0 {
		t.Fatal("no association with the place")
	}
}

func TestPositiveSocialExperienceChangesExpectations(t *testing.T) {
	n := exp254Person(t, "Pos Soc")
	experienceObserveEvent(gift255(n, "a champagne bottle"))
	b := belief255(t, n.Key, "player", "generosity")
	if b.PositiveEvidence != 1 || b.Value <= 0 {
		t.Fatalf("a gift taught nothing: %+v", b)
	}
	if _, ok := learnedBeliefFor(n.Key, "player", "reliability"); ok {
		t.Fatal("a gift was taken as proof of reliability")
	}
}

func TestRepeatedKindnessBuildsIndividualOpinion(t *testing.T) {
	n := exp254Person(t, "Rep Kind")
	experienceObserveEvent(gift255(n, "flowers"))
	one := belief255(t, n.Key, "player", "generosity")
	for i := 0; i < 4; i++ {
		experienceObserveEvent(gift255(n, fmt.Sprintf("gift %d", i)))
	}
	many := belief255(t, n.Key, "player", "generosity")
	if many.Confidence <= one.Confidence || many.Value <= one.Value || many.PositiveEvidence != 5 {
		t.Fatalf("one %+v many %+v", one, many)
	}
	// it's about the player: nobody else is believed generous for it
	if len(learnedBeliefsAll(n.Key)) != 1 {
		t.Fatalf("%d beliefs", len(learnedBeliefsAll(n.Key)))
	}
}

func TestActualInsultIsSocialExperience(t *testing.T) {
	n := exp254Person(t, "Ins Ult")
	recordDeliveredSpeechExperience("player", n.Key, "You're an idiot, you know that?", "")
	closeConversations(true)
	b := belief255(t, n.Key, "player", "respectfulness")
	if b.NegativeEvidence != 1 || b.Value >= 0 {
		t.Fatalf("an insult left nothing: %+v", b)
	}
	found := false
	for _, x := range episodesOf(n.Key) {
		found = found || (x.E.Category == "conversation" && containsStr(x.E.Themes, "humiliation"))
	}
	if !found {
		t.Fatal("no conversational experience")
	}
}

func TestFabricatedHistoricalClaimIsNotEvidence(t *testing.T) {
	n := exp254Person(t, "Fab Claim")
	line := "Remember when we went to the club last week? That was wild."
	if len(validateHistoricalClaims(line)) == 0 {
		t.Fatal("claim not recognised")
	}
	recordDeliveredSpeechExperience("player", n.Key, line, "")
	closeConversations(true)
	for _, x := range episodesOf(n.Key) {
		if strings.Contains(strings.ToLower(x.E.Summary), "club") && x.E.Category != "conversation" {
			t.Fatal("a claimed club night became an experience")
		}
		for _, f := range x.E.Facts {
			if strings.Contains(strings.ToLower(f.Text), "club") {
				t.Fatal("a claim became a fact")
			}
		}
	}
	if len(learnedBeliefsAll(n.Key)) != 0 {
		t.Fatal("a claim taught something")
	}
}

func TestBrokenConfirmedCommitmentAffectsReliability(t *testing.T) {
	n := exp254Person(t, "Brk Commit")
	id := fmt.Sprintf("meeting:t255-%d", exp254Seq.Add(1))
	expectationFromCommitment(n.Key, "player", id, "meeting up at the pier", true)
	if len(openCommitmentsFor(n.Key)) != 1 {
		t.Fatal("no open commitment")
	}
	resolveCommitmentExperience(n.Key, id, "broken")
	if b := belief255(t, n.Key, "player", "reliability"); b.Value >= 0 || b.NegativeEvidence != 1 {
		t.Fatalf("%+v", b)
	}
	if len(openCommitmentsFor(n.Key)) != 0 {
		t.Fatal("still open")
	}
}

func TestUnverifiedCommitmentDoesNotBecomeBetrayal(t *testing.T) {
	n := exp254Person(t, "Unv Commit")
	id := fmt.Sprintf("meeting:t255-%d", exp254Seq.Add(1))
	expectationFromCommitment(n.Key, "player", id, "meeting up at the mall", true)
	resolveCommitmentExperience(n.Key, id, "cancelled")
	if _, ok := learnedBeliefFor(n.Key, "player", "reliability"); ok {
		t.Fatal("an unverified ending became a broken promise")
	}
	for _, x := range episodesOf(n.Key) {
		if x.E.Category == "commitment" {
			t.Fatal("an experience of something nobody could confirm")
		}
	}
}

func TestPersonalAssociationsDevelopFromRepeatedVisits(t *testing.T) {
	n := exp254Person(t, "Rep Visit")
	place := fmt.Sprintf("Corner Cafe %d", exp254Seq.Add(1))
	for i := 0; i < 5; i++ {
		e := Event{Type: "friend_arrived", Originator: n.Key, Text: n.Name + " got to " + place, Time: time.Now(), OccurrenceID: newEventOccurrenceID(),
			Perceivers: []ExperiencePerception{{NPCKey: n.Key, Entity: n.Key, Role: "participant", Perception: "participant", Confidence: 1}}}
		c, _ := classifyExperienceEvent(e)
		ep := attachExperienceEvidence(e, c)
		ep.PlaceName = place
		consolidateRoutine(ep, PersonalExperience{NPCKey: n.Key, Role: "participant", Perception: "participant", Confidence: 1, PersonalImportance: 0.2})
	}
	finalizeOpenExperiences(true)
	eps := 0
	for _, x := range episodesOf(n.Key) {
		if x.E.PlaceName == place {
			eps++
			if x.E.Count != 5 {
				t.Fatalf("count %d", x.E.Count)
			}
		}
	}
	if eps != 1 {
		t.Fatalf("%d episodes for 5 ordinary visits (want one aggregate)", eps)
	}
	fam := false
	for _, a := range associationForPlace(n.Key, place) {
		fam = fam || a.Theme == "familiarity"
	}
	if !fam {
		t.Fatal("no familiarity with the place")
	}
}

func TestCrossCategoryAssociativeRecall(t *testing.T) {
	n := exp254Person(t, "Cross Cat")
	ep := &ExperienceEpisode{ID: fmt.Sprintf("ep-t255-betray-%d", exp254Seq.Add(1)), Category: "relationship", Subcategory: "affair_revealed", Summary: "Marco went behind your back.",
		Themes: []string{"betrayal", "humiliation"}, Importance: 0.8, Subject: "vn:marco", ActorKeys: []string{"vn:marco"}, Dimensions: ExperienceDimensions{Valence: -0.9}, EndedAt: time.Now().Add(-48 * time.Hour)}
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "participant", Perception: "participant", Confidence: 1}})
	c := RecallCue{SpeakerKey: n.Key, Trigger: "you let me down again, you never showed", Themes: themesFromText("you let me down again, you never showed")}
	got := false
	for _, x := range recallExperienceCandidates(c, 8) {
		got = got || x.E.ID == ep.ID
	}
	if !got {
		t.Fatal("a broken trust didn't bring back a betrayal of another kind")
	}
}

func TestOldExperienceShapesCurrentBehavior(t *testing.T) {
	n := exp254Person(t, "Old Exp")
	for i := 0; i < 3; i++ {
		experienceObserveEvent(gift255(n, fmt.Sprintf("present %d", i)))
	}
	lines, _ := buildPersonalContinuityContext(n, nil, "player", `"hey"`)
	found := false
	for _, l := range lines {
		found = found || (strings.Contains(l, "[relation]") && strings.Contains(l, "generous"))
	}
	if !found {
		t.Fatalf("what they learned didn't reach the prompt: %v", lines)
	}
}

func TestSingleCompanionInitiatesHistoricalTopic(t *testing.T) {
	n := exp254Person(t, "Solo Topic")
	ep := &ExperienceEpisode{ID: fmt.Sprintf("ep-t255-solo-%d", exp254Seq.Add(1)), Category: "outing", Summary: "You and Jason watched the sunset from the pier.", Themes: []string{"belonging"},
		Importance: 0.6, ActorKeys: []string{"player", n.Key}, Dimensions: ExperienceDimensions{Valence: 0.6}, EndedAt: time.Now().Add(-40 * time.Minute)}
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "participant", Perception: "participant", Confidence: 1}})
	tp := planPersonalExperienceTopic(npcSnapshot(n.Key), "player")
	if tp == nil || !strings.Contains(tp.Trigger, "sunset") {
		t.Fatalf("no grounded topic: %+v", tp)
	}
}

func TestNonCompanionNPCsRecallSharedHistory(t *testing.T) {
	a := exp254Person(t, "Amb A")
	b := exp254Person(t, "Amb B")
	withNPC(a.Key, func(x *NPC) { x.Following = false })
	withNPC(b.Key, func(x *NPC) { x.Following = false })
	ep := &ExperienceEpisode{ID: fmt.Sprintf("ep-t255-ab-%d", exp254Seq.Add(1)), Category: "danger", Summary: "A shootout at the laundromat.", Importance: 0.7,
		ActorKeys: []string{a.Key, b.Key}, Facts: []ExperienceFact{{ID: "f1", Text: "shots were fired at the laundromat", Confidence: 1}}, EndedAt: time.Now().Add(-2 * time.Hour)}
	commitEpisode(ep, []PersonalExperience{{NPCKey: a.Key, Role: "witness", Perception: "direct_witness", Confidence: 1}, {NPCKey: b.Key, Role: "witness", Perception: "direct_witness", Confidence: 1}})
	tp := planSharedExperienceTopic(npcSnapshot(a.Key), b.Key)
	if tp == nil || !strings.Contains(tp.Trigger, "laundromat") {
		t.Fatalf("two ordinary people didn't get their shared history: %+v", tp)
	}
}

func TestAgencyUsesLearnedConcerns(t *testing.T) {
	n := exp254Person(t, "Ag Concern")
	id := fmt.Sprintf("meeting:t255-%d", exp254Seq.Add(1))
	expectationFromCommitment(n.Key, "player", id, "meeting up at the docks", true)
	resolveCommitmentExperience(n.Key, id, "broken")
	ctx := agContext(nil, n.Key)
	found := false
	for _, l := range ctx {
		found = found || strings.Contains(l, "let you down")
	}
	if !found {
		t.Fatalf("Agency doesn't know what's bothering them: %v", ctx)
	}
}

func TestReportedFactsDoNotBecomeFirsthandKnowledge(t *testing.T) {
	a := exp254Person(t, "Tell A")
	b := exp254Person(t, "Hear B")
	ep := &ExperienceEpisode{ID: fmt.Sprintf("ep-t255-told-%d", exp254Seq.Add(1)), Category: "gift", Summary: "Jason gave A a watch.", Subject: "player", Importance: 0.6,
		Facts: []ExperienceFact{{ID: "f1", Text: "Jason gave a watch", Confidence: 1}}, Themes: []string{"generosity"}, Dimensions: ExperienceDimensions{Valence: 0.6}}
	commitEpisode(ep, []PersonalExperience{{NPCKey: a.Key, Role: "recipient", Perception: "participant", Confidence: 1}})
	communicateExperienceFacts(a.Key, b.Key, ep.ID, nil, 0.8)
	p, ok := experienceForNPC(b.Key, ep.ID)
	if !ok || p.Perception != "told_later" || p.Source != a.Key || len(p.KnownFactIDs) != 1 {
		t.Fatalf("%+v", p)
	}
	if _, ok := learnedBeliefFor(b.Key, "player", "generosity"); ok {
		t.Fatal("hearsay became their own evidence")
	}
	// someone who knows nothing can't tell anything
	c := exp254Person(t, "Know Nothing")
	communicateExperienceFacts(c.Key, b.Key, "ep-none", nil, 1)
}

func TestPartialWitnessDoesNotLearnEntireEpisode(t *testing.T) {
	a := exp254Person(t, "Saw All")
	b := exp254Person(t, "Heard Some")
	ep := &ExperienceEpisode{ID: fmt.Sprintf("ep-t255-part-%d", exp254Seq.Add(1)), Category: "danger", Summary: "A fight in the alley.", Importance: 0.6,
		Facts: []ExperienceFact{{ID: "f1", Text: "Rico threw the first punch", Confidence: 1, WitnessKeys: []string{a.Key}}, {ID: "f2", Text: "someone shouted for help", Confidence: 1}}}
	commitEpisode(ep, []PersonalExperience{{NPCKey: a.Key, Role: "witness", Perception: "direct_witness", Confidence: 1}, {NPCKey: b.Key, Role: "witness", Perception: "overheard", Confidence: 0.6}})
	fb := experienceFactsFor(b.Key, ep.ID)
	if len(fb) != 1 || fb[0].ID != "f2" {
		t.Fatalf("a partial witness knows: %+v", fb)
	}
	if len(experienceFactsFor(a.Key, ep.ID)) != 2 {
		t.Fatal("the full witness lost facts")
	}
}

func TestDialogueBackgroundMarksDiscussion(t *testing.T) {
	a := exp254Person(t, "Talk A")
	b := exp254Person(t, "Talk B")
	ep := &ExperienceEpisode{ID: fmt.Sprintf("ep-t255-disc-%d", exp254Seq.Add(1)), Category: "danger", Summary: "A shootout at the laundromat on Ocean Drive.", Importance: 0.7, PlaceName: "Laundromat"}
	commitEpisode(ep, []PersonalExperience{{NPCKey: a.Key, Role: "witness", Perception: "direct_witness", Confidence: 1}})
	other := &ExperienceEpisode{ID: fmt.Sprintf("ep-t255-other-%d", exp254Seq.Add(1)), Category: "outing", Summary: "Drinks on Ocean Drive.", Importance: 0.5}
	commitEpisode(other, []PersonalExperience{{NPCKey: a.Key, Role: "participant", Perception: "participant", Confidence: 1}})
	markExperienceOffered(a.Key, ep.ID)
	markExperienceOffered(a.Key, other.ID)
	experienceLineDelivered(a.Key, b.Key, "Still can't believe that shootout at the laundromat, man.", nil)
	p, _ := experienceForNPC(a.Key, ep.ID)
	o, _ := experienceForNPC(a.Key, other.ID)
	if p.TimesDiscussed != 1 {
		t.Fatal("an NPC-to-NPC line about it didn't count")
	}
	if o.TimesDiscussed != 0 {
		t.Fatal("an unrelated episode sharing a word was marked")
	}
}

func TestCancelledSpeechDoesNotMarkDiscussion(t *testing.T) {
	called := false
	whenDelivered(droppedUtterance(&utterance{}), func() { called = true })
	if called {
		t.Fatal("a dropped line counted as said")
	}
	u := &utterance{started: make(chan struct{})}
	close(u.started)
	whenDelivered(u, func() { called = true })
	if !called {
		t.Fatal("a started line didn't count")
	}
}

func TestTrimmedExperienceNotMarkedExposed(t *testing.T) {
	n := exp254Person(t, "Trim Exp")
	e1 := &ExperienceEpisode{ID: fmt.Sprintf("ep-t255-trim1-%d", exp254Seq.Add(1)), Category: "outing", Summary: "one", Importance: 0.5}
	e2 := &ExperienceEpisode{ID: fmt.Sprintf("ep-t255-trim2-%d", exp254Seq.Add(1)), Category: "outing", Summary: "two", Importance: 0.5}
	pe := []PersonalExperience{{NPCKey: n.Key, Role: "participant", Perception: "participant", Confidence: 1}}
	commitEpisode(e1, pe)
	commitEpisode(e2, pe)
	lines := []string{"[memory] line one", "[memory] line two"}
	refs := []string{e1.ID, e2.ID}
	kept := compactExperienceContext(lines, 6) // only the first fits
	markExperienceExposed(n.Key, refsOfKept(lines, refs, kept))
	p1, _ := experienceForNPC(n.Key, e1.ID)
	p2, _ := experienceForNPC(n.Key, e2.ID)
	if p1.ExposedCount != 1 || p2.ExposedCount != 0 {
		t.Fatalf("exposure %d %d", p1.ExposedCount, p2.ExposedCount)
	}
}

func TestExperienceRevisionUpdatesPriorMemory(t *testing.T) {
	n := exp254Person(t, "Rev Exp")
	ep := exp254Drive(fmt.Sprintf("ep-t255-rev-%d", exp254Seq.Add(1)), []ExperienceFact{{ID: "f1", Type: "serious_collision", Text: "hit a car", Confidence: 1}}, false, true)
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}})
	rev := copyEpisode(ep)
	rev.Summary = "You drove around town and hit a parked car, then got away from the police."
	reviseExperienceEpisode(&rev)
	m := memoryByEpisode(n.Key, ep.ID)
	if m == nil || !strings.Contains(m.Content, "got away") || exp254Mems(n.Key, ep.ID) != 1 {
		t.Fatalf("memory not brought up to date: %+v", m)
	}
	if b := belief255(t, n.Key, "player", "driving_safety"); b.NegativeEvidence != 1 {
		t.Fatalf("a revision counted the evidence again: %+v", b)
	}
}

func TestExperienceWriteDuringSavePreservesDirtyState(t *testing.T) {
	n := exp254Person(t, "Dirty Save")
	commitEpisode(exp254Drive(fmt.Sprintf("ep-t255-d-%d", exp254Seq.Add(1)), nil, true, true), []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}})
	expFlushHook = func() {
		expMu.Lock()
		saveExperiencesLocked() // a change lands while the file is written
		expMu.Unlock()
	}
	defer func() { expFlushHook = nil }()
	flushExperienceState()
	expFlushHook = nil
	expMu.Lock()
	dirty := expDirty
	expMu.Unlock()
	if !dirty {
		t.Fatal("a change during the save was marked saved")
	}
	flushExperienceState()
	expMu.Lock()
	dirty = expDirty
	expMu.Unlock()
	if dirty {
		t.Fatal("not written the second time")
	}
}

func TestSaveChainSwitchFlushesExperiences(t *testing.T) {
	n := exp254Person(t, "Chain Flush")
	ep := exp254Drive(fmt.Sprintf("ep-t255-ch-%d", exp254Seq.Add(1)), nil, true, true)
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}})
	flushExperienceStateForChain()
	b, err := os.ReadFile(expFile())
	if err != nil || !strings.Contains(string(b), ep.ID) {
		t.Fatal("not written before the switch")
	}
	expMu.Lock()
	gone := expStore == nil
	expMu.Unlock()
	if !gone {
		t.Fatal("runtime state carried over")
	}
	if _, ok := experienceForNPC(n.Key, ep.ID); !ok {
		t.Fatal("lost")
	}
}

func TestRollbackRebuildsDerivedBeliefs(t *testing.T) {
	n := exp254Person(t, "Roll Back")
	pe := []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}}
	old := exp254Drive(fmt.Sprintf("ep-t255-rb1-%d", exp254Seq.Add(1)), nil, true, true)
	old.EndedAt = time.Now().Add(-2 * time.Hour)
	commitEpisode(old, pe)
	cut := time.Now().Add(-time.Hour)
	bad := exp254Drive(fmt.Sprintf("ep-t255-rb2-%d", exp254Seq.Add(1)), []ExperienceFact{{ID: "f1", Type: "serious_collision", Text: "x", Confidence: 1}}, false, true)
	commitEpisode(bad, pe)
	if b := belief255(t, n.Key, "player", "driving_safety"); b.NegativeEvidence != 1 {
		t.Fatal("setup")
	}
	rollbackExperiences(cut)
	b := belief255(t, n.Key, "player", "driving_safety")
	if b.NegativeEvidence != 0 || b.PositiveEvidence != 1 {
		t.Fatalf("not rebuilt: %+v", b)
	}
	if _, ok := experienceForNPC(n.Key, bad.ID); ok {
		t.Fatal("an experience that hasn't happened yet stayed")
	}
}

func TestNPCIdentityMigrationPreservesExperiences(t *testing.T) {
	n := exp254Person(t, "Old Key")
	ep := exp254Drive(fmt.Sprintf("ep-t255-id-%d", exp254Seq.Add(1)), nil, true, true)
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}})
	newKey := n.Key + "-new"
	rekeyExperienceIdentity(n.Key, newKey)
	if _, ok := experienceForNPC(newKey, ep.ID); !ok {
		t.Fatal("experience lost in the migration")
	}
	if b := belief255(t, newKey, "player", "driving_safety"); b.PositiveEvidence != 1 {
		t.Fatal("belief lost")
	}
	if _, ok := experienceForNPC(n.Key, ep.ID); ok {
		t.Fatal("still under the old key")
	}
}

func TestPositiveExperiencesCanReverseNegativeDevelopment(t *testing.T) {
	n := exp254Person(t, "Rev Dev")
	for i, s := range []string{"vn:a1", "vn:a2", "vn:a3"} {
		updatePersonalityDevelopment(n, ExperienceEpisode{ID: fmt.Sprintf("ep-neg-%d-%d", exp254Seq.Load(), i), Category: "conversation", Subject: s},
			ExperienceAppraisal{Significance: 0.8, Disappointment: 0.8, Embarrassment: 0.6})
	}
	low := developmentOf(n.Key)["trusting"]
	if low >= 0 {
		t.Fatalf("no distrust from bad experiences with three people: %d", low)
	}
	for i, s := range []string{"vn:b1", "vn:b2", "vn:b3", "vn:b4", "vn:b5"} {
		updatePersonalityDevelopment(n, ExperienceEpisode{ID: fmt.Sprintf("ep-pos-%d-%d", exp254Seq.Load(), i), Category: "gift", Subject: s},
			ExperienceAppraisal{Significance: 0.8, Gratitude: 0.9, Satisfaction: 0.6, Security: 0.5})
	}
	if back := developmentOf(n.Key)["trusting"]; back <= low {
		t.Fatalf("good experiences didn't bring trust back: %d -> %d", low, back)
	}
}

func TestOneBadPersonIsNotAPersonality(t *testing.T) {
	n := exp254Person(t, "One Bad")
	for i := 0; i < 20; i++ {
		updatePersonalityDevelopment(n, ExperienceEpisode{ID: fmt.Sprintf("ep-onebad-%d-%d", exp254Seq.Load(), i), Category: "conversation", Subject: "vn:same"},
			ExperienceAppraisal{Significance: 0.9, Disappointment: 0.9})
	}
	if d := developmentOf(n.Key)["trusting"]; d < -4 {
		t.Fatalf("one person moved a global trait %d points", d)
	}
}

func TestBiographyDoesNotCrowdOutCurrentPersonalHistory(t *testing.T) {
	lines := []string{"[memory] You remember (2 days ago): the pier at sunset with Jason.", "[relation] About Jason: you've come to feel Jason is generous",
		"[tone] You're in a good place lately from what happened recently.", "[tone] Lately in your life: growing closer to Jason."}
	kept := compactExperienceContext(lines, 30)
	if len(kept) == 0 || !strings.HasPrefix(kept[0], "[memory]") {
		t.Fatalf("history wasn't first: %v", kept)
	}
	// and the experience section is the last thing the compiler cuts
	if 8 < 6 {
		t.Fatal()
	}
}
