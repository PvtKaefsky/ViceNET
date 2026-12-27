package main

import (
	"testing"
	"time"
)

func TestHangoutCallOff262(t *testing.T) {
	for _, y := range []string{"I enjoyed this but I think its time we end the hangout", "let's call it a night", "hey I gotta cancel tonight, something came up", "I have to cancel", "can't make it", "let's wrap this up", "rain check?"} {
		if !hangoutOffRe.MatchString(y) {
			t.Errorf("should end it: %q", y)
		}
	}
	for _, n := range []string{"never mind that, what's the plan?", "forget it, it's fine", "this hangout is fun", "I'm off work today"} {
		if hangoutOffRe.MatchString(n) {
			t.Errorf("shouldn't end it: %q", n)
		}
	}
	_, org, fr := hangoutWorld(t)
	c, err := createQuest(hangoutQuest(org, fr, 30), "hangout")
	if err != nil {
		t.Fatal(err)
	}
	questMu.Lock()
	questByID[c.ID].setStatus(QInProgress, "test")
	questMu.Unlock()
	if hangoutCallOff(fr.Key, "I enjoyed this but I think its time we end the hangout") {
		t.Fatal("only the one who planned it")
	}
	if !hangoutCallOff(org.Key, "I enjoyed this but I think its time we end the hangout") {
		t.Fatal("the organiser: ended")
	}
	if g, _ := questCopy(c.ID); g.Status != QCancelled {
		t.Fatalf("abandoned: %s", g.Status)
	}
	time.Sleep(300 * time.Millisecond)
}

func TestSameLine262(t *testing.T) {
	if !sameLine("*shrugs* The money's in the safe.", "the moneys in the safe") || sameLine("The money's in the safe.", "The money's in the car.") {
		t.Fatal("sameLine")
	}
}

func TestRespPendingHoldsTalk262(t *testing.T) {
	done := respBegin("ped262")
	if !respPending(pkgActor("ped262")) {
		t.Fatal("pending while being made")
	}
	done()
	done()
	if respPending(pkgActor("ped262")) {
		t.Fatal("done once, not negative")
	}
}
