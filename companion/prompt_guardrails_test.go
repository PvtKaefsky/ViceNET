package main

import (
	"strings"
	"testing"
)

func TestVocabWholeWordPhraseCase(t *testing.T) {
	r := []BannedTerm{{Text: "Florida", Replacement: "Leonida", MatchMode: "whole_word", Enforcement: "replace"},
		{Text: "Miami", Replacement: "Vice City", MatchMode: "whole_word", Enforcement: "replace"}}
	out, n := applyVocabularyReplacements("Florida is hot. MIAMI too. Floridas? floridian beaches.", r)
	if out != "Leonida is hot. VICE CITY too. Floridas? floridian beaches." || n != 2 {
		t.Fatalf("%q %d", out, n)
	}
	cs := []BannedTerm{{Text: "Bob", Replacement: "Rob", MatchMode: "whole_word", Enforcement: "replace", CaseSensitive: true}}
	if o, _ := applyVocabularyReplacements("bob and Bob", cs); o != "bob and Rob" {
		t.Fatal(o)
	}
	ph := []BannedTerm{{Text: "let's unpack that", MatchMode: "phrase", Enforcement: "regenerate"}}
	if len(findBannedTerms("OK, let’s   unpack that.", ph)) != 1 {
		t.Fatal("phrase across spacing and a curly apostrophe")
	}
}

func TestVocabRegenerateBlockAndCycles(t *testing.T) {
	r := []BannedTerm{{Text: "As an AI", MatchMode: "phrase", Enforcement: "regenerate"}, {Text: "darn", MatchMode: "whole_word", Enforcement: "block"}}
	_, res := validateGeneratedSpeech("As an AI, I can't. Sure.", r)
	if !res.NeedRegen {
		t.Fatal("regenerate not flagged")
	}
	out, res := validateGeneratedText("As an AI, I can't. Sure thing.", r, false)
	if strings.Contains(out, "As an AI") || out != "Sure thing." {
		t.Fatalf("without a re-ask the sentence goes: %q", out)
	}
	out, res = validateGeneratedText("Darn it.", r, false)
	if out != "" || !res.Blocked {
		t.Fatalf("%q", out)
	}
	if err := validateBannedTerms([]BannedTerm{{Text: "A", Replacement: "B", Enforcement: "replace"}, {Text: "B", Replacement: "A", Enforcement: "replace"}}); err == nil {
		t.Fatal("cycle accepted")
	}
	if err := validateBannedTerms([]BannedTerm{{Text: "cat", Replacement: "cat food", Enforcement: "replace"}}); err == nil {
		t.Fatal("self-containing replacement accepted")
	}
	if err := validateBannedTerms([]BannedTerm{{Text: "x", Enforcement: "replace"}, {Text: "X", Replacement: "y", Enforcement: "replace"}}); err == nil {
		t.Fatal("replace without replacement accepted")
	}
}

func TestVocabEnforcedOnSpeechAndTexts(t *testing.T) {
	spxSetup(t)
	n := exp254Person(t, "Vocab Pfx")
	spxAdd(t, SystemPrefix{Name: "Words", BannedTerms: []BannedTerm{{Text: "Florida", Replacement: "Leonida", Enforcement: "replace"}, {Text: "As an AI", Enforcement: "block", MatchMode: "phrase"}}})
	if o, ok := cleanGeneratedLine("companion_dialogue", n.Key, n.Name, "Back in Florida we did it."); !ok || o != "Back in Leonida we did it." {
		t.Fatal(o)
	}
	if _, ok := cleanGeneratedLine("phone_message", n.Key, n.Name, "As an AI I can't."); ok {
		t.Fatal("blocked text sent")
	}
	// structured output is never touched (no rules reach it unless named)
	if len(vocabularyRulesFor("action_evaluation", n.Key)) != 0 {
		t.Fatal("rules reached a structured task")
	}
	cfgMu.Lock()
	cfg.StrictVocabularyEnabled = false
	cfgMu.Unlock()
	if o, _ := cleanGeneratedLine("companion_dialogue", n.Key, n.Name, "Florida"); o != "Florida" {
		t.Fatal("enforced while off")
	}
}
