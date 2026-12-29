package main

import "testing"

func TestBizYes244(t *testing.T) {
	for _, l := range []string{"hmm i think we're interested", "sure *signs* This is great", "alright sounds good man", "let's do it", "we're in"} {
		if !bizSaysYes(l) {
			t.Fatalf("a yes: %q", l)
		}
	}
	for _, l := range []string{"no thanks", "not interested", "what's in it for me?"} {
		if bizSaysYes(l) {
			t.Fatalf("not a yes: %q", l)
		}
	}
	// the decision read from the line: accept, never refuse
	q := Quest{ID: "quest_t244", Title: "t"}
	o := QuestObjective{ID: "objective_3", Type: "MakeDecision", Params: map[string]any{"options": []any{"accept", "refuse", "end"}}}
	judgeStep(q, o, "sure *signs* This is great", "player")
	qSigMu.Lock()
	c := sigOfLocked(q.ID + "/" + o.ID).Chosen
	qSigMu.Unlock()
	if c != 1 {
		t.Fatalf("accept: %d", c)
	}
}
