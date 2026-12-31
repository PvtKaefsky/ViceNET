package main

// (2.5.8) The Activities request in the dialogue: the prompt note, the actions it may use, and what its answer
// decides (companionactivities.go). npcRespondT calls these for a turn that carries a request.

import (
	"time"
)

// activityNoAnswer: the request got no answer at all (the AI failed, they couldn't speak): the player is told,
// once, that nothing started (a notice, never words put in their mouth).
func activityNoAnswer(req *CompanionActivityRequest) {
	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		if activityHeard(req.ID) {
			return
		}
		time.Sleep(time.Second)
	}
	activityRequestDone(req)
	n := npcSnapshot(req.NPCKey)
	if n.Key == "" {
		return
	}
	docWrite("activity", "[ACTIVITY] "+n.Name+" never answered "+req.Activity+": nothing started (request "+req.ID+")")
	uiToast(n.Name + " didn't answer: nothing was started")
}

// activityTurnSetup: for a turn answering an Activities request: only its action (or none) on offer, and the note
// for the end of the prompt (legacy, compact and custom templates alike: withMenuAsk).
func activityTurnSetup(req *CompanionActivityRequest, n NPC, s *Snapshot, acts []*ActionDef, data map[string]any) []*ActionDef {
	if req == nil {
		return acts
	}
	acts = activityActs(req, acts)
	data["ActivityAsk"] = companionActivityPromptNote(req, n, s)
	return acts
}
