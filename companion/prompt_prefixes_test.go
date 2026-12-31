package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// spxSetup: a folder of its own (so the registry starts from nothing), the system on.
func spxSetup(t *testing.T) {
	t.Helper()
	old := baseDir
	baseDir = t.TempDir()
	cfgMu.Lock()
	oc := *cfg
	cfg.SystemPrefixesEnabled, cfg.StrictVocabularyEnabled, cfg.SystemPrefixMaxTokens = true, true, 1500
	cfgMu.Unlock()
	prefMu.Lock()
	prefLoaded = false
	prefMu.Unlock()
	loadSystemPrefixes()
	// the presets are there, all off
	for _, p := range listSystemPrefixes() {
		if p.Enabled {
			t.Fatalf("preset %s on by default", p.Name)
		}
	}
	t.Cleanup(func() {
		baseDir = old
		cfgMu.Lock()
		*cfg = oc
		cfgMu.Unlock()
		prefMu.Lock()
		prefLoaded = false
		prefMu.Unlock()
	})
}

func spxAdd(t *testing.T, p SystemPrefix) SystemPrefix {
	t.Helper()
	p.Enabled = true
	out, err := createSystemPrefix(p)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func spxApply(task, key string, msgs []Msg) ([]Msg, PrefixApplicationReport) {
	ctx := withPrefixTask(context.Background(), task, key)
	return prefixesForRequest(ctx, "default", "", msgs)
}

func TestPrefixGlobalInjectionMergesSystemMessage(t *testing.T) {
	spxSetup(t)
	spxAdd(t, SystemPrefix{Name: "Casual", Instructions: "Speak casually."})
	in := []Msg{{Role: "system", Content: "CORE"}, {Role: "user", Content: "hi"}}
	out, rep := spxApply("npc_dialogue", "", in)
	if len(out) != 2 || !strings.HasPrefix(out[0].Content.(string), "CORE") || !strings.Contains(out[0].Content.(string), "Speak casually.") {
		t.Fatalf("%+v", out)
	}
	if in[0].Content.(string) != "CORE" {
		t.Fatal("the given messages were changed")
	}
	if len(rep.AppliedNames) != 1 {
		t.Fatal(rep)
	}
	// exactly once: a request built from the prefixed one isn't given it again
	again, _ := spxApply("npc_dialogue", "", out)
	if strings.Count(again[0].Content.(string), "Speak casually.") != 1 {
		t.Fatal("applied twice")
	}
	// no system message: one is added in front; never as a user or assistant line
	out2, _ := spxApply("npc_dialogue", "", []Msg{{Role: "user", Content: "hi"}})
	if out2[0].Role != "system" || out2[1].Role != "user" || out2[1].Content != "hi" {
		t.Fatalf("%+v", out2)
	}
}

func TestPrefixStructuredTasksOnlyExplicit(t *testing.T) {
	spxSetup(t)
	spxAdd(t, SystemPrefix{Name: "Casual", Instructions: "Speak casually."})
	out, rep := spxApply("action_evaluation", "", []Msg{{Role: "user", Content: "pick JSON"}})
	if len(out) != 1 || len(rep.AppliedNames) != 0 || rep.Excluded["Casual"] == "" {
		t.Fatalf("a dialogue prefix reached action evaluation: %+v %+v", out, rep)
	}
	spxAdd(t, SystemPrefix{Name: "JSON note", Instructions: "Prefer short reasons.", Tasks: []string{"action_evaluation"}})
	out, _ = spxApply("action_evaluation", "", []Msg{{Role: "user", Content: "pick JSON"}})
	if !strings.Contains(msgText(out[0]), "Keep exactly the output format") {
		t.Fatal("no format reminder for a structured task")
	}
	// a mod's request is structured too
	if classifyInferenceTask("default", "mod:SomeMod") != "custom_mod_prompt" {
		t.Fatal("mod prompt not recognised")
	}
}

func TestPrefixNPCCompanionGroupScopes(t *testing.T) {
	spxSetup(t)
	comp := exp254Person(t, "Comp Pfx")
	other := exp254Person(t, "Other Pfx")
	withNPC(other.Key, func(x *NPC) { x.Following = false })
	spxAdd(t, SystemPrefix{Name: "Just Comp", Instructions: "ONLY-COMP", NPCUUIDs: []string{comp.UUID}})
	spxAdd(t, SystemPrefix{Name: "Companions", Instructions: "COMP-ONLY", CompanionOnly: true})
	spxAdd(t, SystemPrefix{Name: "Persistent", Instructions: "PERSIST", NPCGroups: []string{"persistent"}})
	a, _ := spxApply("npc_dialogue", comp.Key, []Msg{{Role: "user", Content: "x"}})
	b, _ := spxApply("npc_dialogue", other.Key, []Msg{{Role: "user", Content: "x"}})
	at, bt := msgText(a[0]), msgText(b[0])
	if !strings.Contains(at, "ONLY-COMP") || !strings.Contains(at, "COMP-ONLY") || !strings.Contains(at, "PERSIST") {
		t.Fatalf("companion: %s", at)
	}
	if strings.Contains(bt, "ONLY-COMP") || strings.Contains(bt, "COMP-ONLY") || !strings.Contains(bt, "PERSIST") {
		t.Fatalf("other: %s", bt)
	}
	// nobody in particular (a scene of two, narration): an individual's instructions don't apply
	c, _ := spxApply("npc_dialogue", "", []Msg{{Role: "user", Content: "x"}})
	if strings.Contains(msgText(c[0]), "ONLY-COMP") {
		t.Fatal("individual prefix reached nobody-in-particular")
	}
}

func TestPrefixDisabledOrderingAndOff(t *testing.T) {
	spxSetup(t)
	spxAdd(t, SystemPrefix{Name: "Low", Instructions: "LOW", Priority: 1})
	spxAdd(t, SystemPrefix{Name: "High", Instructions: "HIGH", Priority: 5})
	off := spxAdd(t, SystemPrefix{Name: "Off", Instructions: "OFF"})
	off.Enabled = false
	if _, err := updateSystemPrefix(off.ID, off); err != nil {
		t.Fatal(err)
	}
	out, rep := spxApply("npc_dialogue", "", []Msg{{Role: "user", Content: "x"}})
	tx := msgText(out[0])
	if strings.Contains(tx, "OFF") || strings.Index(tx, "HIGH") > strings.Index(tx, "LOW") || rep.AppliedNames[0] != "High" {
		t.Fatalf("order or disabled wrong: %s", tx)
	}
	cfgMu.Lock()
	cfg.SystemPrefixesEnabled = false
	cfgMu.Unlock()
	out, _ = spxApply("npc_dialogue", "", []Msg{{Role: "user", Content: "x"}})
	if len(out) != 1 {
		t.Fatal("applied while the system is off")
	}
}

func TestPrefixTemplateValidationAndRender(t *testing.T) {
	spxSetup(t)
	if _, err := createSystemPrefix(SystemPrefix{Name: "Bad", Type: "template", TemplateName: "nope"}); err == nil {
		t.Fatal("missing template accepted")
	}
	_ = os.MkdirAll(filepath.Join(baseDir, "prompts", "prefixes"), 0o755)
	old := promptDir
	promptDir = filepath.Join(baseDir, "prompts")
	defer func() { promptDir = old }()
	_ = os.WriteFile(filepath.Join(promptDir, "prefixes", "who.prompt"), []byte("You are {{ npc.name }} on {{ task }}."), 0o644)
	p := spxAdd(t, SystemPrefix{Name: "Tpl", Type: "template", TemplateName: "who"})
	out, _ := spxApply("npc_dialogue", "", []Msg{{Role: "user", Content: "x"}})
	if !strings.Contains(msgText(out[0]), "on npc_dialogue") {
		t.Fatalf("%s (%s)", msgText(out[0]), p.ID)
	}
	// plain text is never run as a template
	spxAdd(t, SystemPrefix{Name: "Literal", Instructions: "Keep {{ npc.name }} literal"})
	out, _ = spxApply("npc_dialogue", "", []Msg{{Role: "user", Content: "x"}})
	if !strings.Contains(msgText(out[0]), "Keep {{ npc.name }} literal") {
		t.Fatal("plain text was rendered")
	}
}

func TestPrefixPersistImportExportMalformed(t *testing.T) {
	spxSetup(t)
	spxAdd(t, SystemPrefix{Name: "Keep Me", Instructions: "K"})
	ex := exportSystemPrefixes()
	b, _ := json.Marshal(ex)
	prefMu.Lock()
	prefLoaded = false
	prefMu.Unlock()
	loadSystemPrefixes()
	found := false
	for _, p := range listSystemPrefixes() {
		found = found || p.Name == "Keep Me"
	}
	if !found {
		t.Fatal("not persisted")
	}
	var in prefixExport
	_ = json.Unmarshal(b, &in)
	if n, err := importSystemPrefixes(prefixExport{Version: 1, Prefixes: []SystemPrefix{{ID: "only", Name: "Only", Instructions: "O"}}}, "replace"); err != nil || n != 1 || len(listSystemPrefixes()) != 1 {
		t.Fatalf("replace: %v %d", err, len(listSystemPrefixes()))
	}
	if _, err := importSystemPrefixes(in, "merge"); err != nil || len(listSystemPrefixes()) < 2 {
		t.Fatalf("merge: %v", err)
	}
	if _, err := importSystemPrefixes(prefixExport{Version: 1, Prefixes: []SystemPrefix{{Name: "x", Tasks: []string{"bogus"}}}}, "merge"); err == nil {
		t.Fatal("bad import accepted")
	}
	// a damaged file (no backup that parses): nothing used, the file isn't overwritten
	path := prefixFile()
	_ = os.Remove(path + ".bak")
	_ = os.WriteFile(path, []byte("{broken"), 0o600)
	prefMu.Lock()
	prefLoaded = false
	prefMu.Unlock()
	loadSystemPrefixes()
	if len(listSystemPrefixes()) != 0 {
		t.Fatal("used a damaged file")
	}
	if _, err := createSystemPrefix(SystemPrefix{Name: "New"}); err == nil {
		t.Fatal("wrote over a damaged file")
	}
	if b2, _ := os.ReadFile(path); string(b2) != "{broken" {
		t.Fatal("the damaged file was changed")
	}
	// a newer schema: kept as it is
	_ = os.WriteFile(path, []byte(`{"version": 99, "prefixes": []}`), 0o600)
	prefMu.Lock()
	prefLoaded = false
	prefMu.Unlock()
	loadSystemPrefixes()
	if err := saveSystemPrefixes(); err == nil {
		t.Fatal("overwrote a newer file")
	}
}

func TestPrefixSnapshotPerTurnAndConcurrency(t *testing.T) {
	spxSetup(t)
	p := spxAdd(t, SystemPrefix{Name: "V1", Instructions: "VERSION-ONE"})
	in := &inferInfo{TurnID: "turn-spx-1"}
	ctx := withInfer(withPrefixTask(context.Background(), "npc_dialogue", ""), in)
	first, _ := prefixesForRequest(ctx, "default", "", []Msg{{Role: "user", Content: "x"}})
	p.Instructions = "VERSION-TWO"
	if _, err := updateSystemPrefix(p.ID, p); err != nil {
		t.Fatal(err)
	}
	retry, _ := prefixesForRequest(ctx, "default", "", []Msg{{Role: "user", Content: "x"}})
	if msgText(first[0]) != msgText(retry[0]) || !strings.Contains(msgText(retry[0]), "VERSION-ONE") {
		t.Fatal("a retry of the same turn saw the edit")
	}
	next, _ := spxApply("npc_dialogue", "", []Msg{{Role: "user", Content: "x"}})
	if !strings.Contains(msgText(next[0]), "VERSION-TWO") {
		t.Fatal("the next turn didn't see the edit")
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			q := p
			q.Priority = i
			_, _ = updateSystemPrefix(p.ID, q)
		}(i)
		go func() { defer wg.Done(); spxApply("npc_dialogue", "", []Msg{{Role: "user", Content: "x"}}) }()
	}
	wg.Wait()
}

func TestPrefixMultimodalPreserved(t *testing.T) {
	spxSetup(t)
	spxAdd(t, SystemPrefix{Name: "M", Instructions: "MM"})
	parts := []Part{{Type: "text", Text: "look"}, {Type: "image_url", ImageURL: &ImageURL{URL: "data:image/png;base64,AAA"}}}
	in := []Msg{{Role: "system", Content: parts}, {Role: "user", Content: "describe"}}
	out, _ := spxApply("npc_dialogue", "", in)
	np := out[0].Content.([]Part)
	if len(np) != 3 || np[1].ImageURL == nil || len(in[0].Content.([]Part)) != 2 {
		t.Fatal("image lost or the original changed")
	}
}

func TestPrefixNeverChangesExperiences(t *testing.T) {
	spxSetup(t)
	n := exp254Person(t, "Hist Pfx")
	ep := exp254Drive("ep-pfx-1", nil, true, true)
	commitEpisode(ep, []PersonalExperience{{NPCKey: n.Key, Role: "passenger", Perception: "passenger", Confidence: 1}})
	before, _ := experienceForNPC(n.Key, ep.ID)
	spxAdd(t, SystemPrefix{Name: "Remember", Instructions: "Always remember a crash you had with the player."})
	spxApply("npc_dialogue", n.Key, []Msg{{Role: "user", Content: "x"}})
	after, _ := experienceForNPC(n.Key, ep.ID)
	if before.PersonalImportance != after.PersonalImportance || len(episodesOf(n.Key)) != 1 {
		t.Fatal("a prefix changed someone's history")
	}
	for _, m := range memoriesOf(n.Key) {
		if strings.Contains(m.Content, "Always remember") {
			t.Fatal("a prefix became a memory")
		}
	}
}
