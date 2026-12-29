package main

import (
	"strings"
	"testing"
)

// (2.4.2) a listening step is done once they've said their piece to you: two lines (or one long one)
func TestListenStep242(t *testing.T) {
	for d, want := range map[string]bool{"Listen to Jimmy’s pitch about the investment.": true, "Hear her out about the loan.": true, "Hear Ray's offer.": true,
		"Let him explain the plan.": true, "Talk to Yaneisy Soto about the zoning request": false, "Ask Ray about the money he owes": false} {
		o := &QuestObjective{Type: "SpeakToNPC", Description: d}
		if listenStep(o) != want {
			t.Fatalf("%q: %v", d, !want)
		}
	}
	ps := biz236People(t, 'L', "Jimmy Pitch")
	q := &Quest{ID: "quest_t242"}
	o := &QuestObjective{ID: "objective_2", Type: "SpeakToNPC", Description: "Listen to Jimmy’s pitch about the investment.",
		Params: map[string]any{"actorId": npcSnapshot(ps[0].Key).VNID, "requiredIntent": "request_payment", "topic": "property investment deal"}}
	h := objHandlers["SpeakToNPC"]
	if r := h.Tick(q, o, nil, 0); r.Done || !strings.Contains(r.Progress, "0 of 2") {
		t.Fatalf("not yet: %+v", r)
	}
	qSigMu.Lock()
	sg := sigOfLocked(sigKey(q, o))
	sg.NPCLines, sg.NPCChars = 2, 90
	qSigMu.Unlock()
	if r := h.Tick(q, o, nil, 0); !r.Done {
		t.Fatalf("two lines from him: done (%+v)", r)
	}
}
