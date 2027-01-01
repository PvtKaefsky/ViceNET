package main

// (2.5.11) Come Back to Me calls off a Mingle or Sandbox still being asked; Mingle and Sandbox don't pick people
// walking by.

import (
	"testing"
	"time"
)

func TestComeBackCallsOffActivityAsk(t *testing.T) {
	r := CompanionActivityRequest{ID: "car-test-2511", NPCKey: "pc:test2511", EntityID: "aa00000000000000000000000000a251", Activity: menuSandbox, ExpiresAt: time.Now().Add(time.Minute)}
	plan := CompanionActivityRequest{ID: "car-test-2511b", NPCKey: "pc:test2511", EntityID: r.EntityID, Activity: menuMakePlan, ExpiresAt: time.Now().Add(time.Minute)}
	actReqMu.Lock()
	actReqPending[r.NPCKey+"|"+r.Activity] = r
	actReqPending[plan.NPCKey+"|"+plan.Activity] = plan
	actReqMu.Unlock()
	cancelCompanionActivityRequests("pc:test2511")
	actReqMu.Lock()
	_, still := actReqPending[r.NPCKey+"|"+r.Activity]
	_, planStill := actReqPending[plan.NPCKey+"|"+plan.Activity]
	delete(actReqPending, plan.NPCKey+"|"+plan.Activity)
	actReqMu.Unlock()
	if still {
		t.Fatal("the Sandbox ask is still pending after Come Back to Me")
	}
	if !planStill {
		t.Fatal("Make a Plan isn't Mingle or Sandbox: it stays")
	}
	if claimCompanionActivityExecution(r.ID) {
		t.Fatal("a yes after Come Back to Me would still start the Sandbox")
	}
}

func TestMingleSkipsPeopleWalkingBy(t *testing.T) {
	for mv, want := range map[string]bool{"": false, "still": false, "walk": true, "run": true, "sprint": true} {
		if got := mingleMoving(Ped{Mv: mv}); got != want {
			t.Fatalf("%q: moving %v, want %v", mv, got, want)
		}
	}
}

// (2.5.12) a "can't resist" yes starts it; a real no doesn't
func TestActivityYesIdioms(t *testing.T) {
	for s, want := range map[string]bool{
		"You know I can't resist a good eavesdrop. I'm gonna go see if that couple's fightin'.": true,
		"Can't wait. I'll go see who's around.":                                                 true,
		"I won't be long, I'll go check out the bar.":                                           true,
		"I can't right now, I'd rather stay with you.":                                          false,
		"Nah, I'm good here.":                                                                   false,
	} {
		if got := activityAgreed(s); got != want {
			t.Fatalf("%q: agreed %v, want %v", s, got, want)
		}
	}
}
