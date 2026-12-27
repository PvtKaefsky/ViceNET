package main

import (
	"strings"
	"testing"
)

func TestBizFallbackAndRemove270(t *testing.T) {
	_, org, _ := hangoutWorld(t)
	id, err := fallbackFollowUp(followCtx{UID: "BV-TEST", Place: "Test Place"}, org, "Their boss wants to meet you tonight to talk numbers")
	if err != nil {
		t.Fatal("a follow-up is always made:", err)
	}
	q, ok := questCopy(id)
	if !ok || q.Source != "business:followup" || len(q.Objectives) != 1 || q.Objectives[0].Type != "MeetNPC" {
		t.Fatalf("a meeting with them: %+v", q)
	}
	dropDraft(id)
	bizMu.Lock()
	p := &bizPlan{Place: "Test Place", UID: "BV-REM-TEST", Pick: bizPick{Group: "two inspectors"}}
	bizPlans = append(bizPlans, p)
	bizMu.Unlock()
	if _, err := removeBizPlan("BV-REM-TEST", -1); err != nil {
		t.Fatal(err)
	}
	bizMu.Lock()
	done := p.Done
	bizMu.Unlock()
	if !done {
		t.Fatal("removed: off the calendar")
	}
	if _, err := removeBizPlan("BV-REM-TEST", -1); err == nil {
		t.Fatal("once")
	}
}

func TestBizShapes270(t *testing.T) {
	worldTestReset(t) // its places (a bodega plaza among them)
	_, org, _ := hangoutWorld(t)
	pl := "Test Bodega Plaza"
	cx := followCtx{UID: "BV-SHAPE", Place: pl, Group: "a crew of three"}
	for _, c := range []struct{ plan, first string }{
		{"A few days later, the Vice City Department of Public Safety raids the station over the complaint", "GoToLocation"},
		{"They come back with more guys to shoot up the place", "GoToLocation"},
		{"Later that week, a health inspector from the city will drop by to verify the new safety standards", "VisitPlayer"},
		{"Jason must meet the senior health inspector tomorrow at 10am to sign the paperwork", "MeetNPC"},
	} {
		id, ok := shapedFollowUp(cx, org, c.plan)
		_, _, look1 := ambientLook(true, [2]float64{}, false)
		_, _, look2 := ambientLook(false, [2]float64{}, false)
		if !ok && (c.first == "VisitPlayer" || c.first == "MeetNPC") && !look1 && !look2 {
			continue // nobody's look seen in this test world to make the inspector with
		}
		if !ok {
			t.Fatalf("built at once: %q", c.plan)
		}
		q, _ := questCopy(id)
		if q.Objectives[0].Type != c.first {
			t.Fatalf("%q: starts with %s", c.plan, q.Objectives[0].Type)
		}
		dropDraft(id)
		dropMissionPeople(q.NewPeople)
	}
	if _, ok := shapedFollowUp(cx, org, "They pay $900 and take 20 percent"); ok {
		t.Fatal("none of the usual ones")
	}
	if otherPlaceNamed("Meet senior health inspector Marcos Vega", "Vice City Hall") == "Health" {
		t.Fatal("a word isn't a place")
	}
}

func TestHangoutNotAJob270(t *testing.T) {
	_, org, fr := hangoutWorld(t)
	c, err := createQuest(hangoutQuest(org, fr, 30), "hangout")
	if err != nil {
		t.Fatal(err)
	}
	questMu.Lock()
	questByID[c.ID].setStatus(QInProgress, "test")
	questMu.Unlock()
	defer cancelQuest(c.ID, "test over")
	for _, l := range questGiverNotes(org) {
		if strings.Contains(l, "YOUR JOB FOR") {
			t.Fatal("an outing isn't a job the organiser gave:", l)
		}
	}
	h := strings.Join(hangoutNote(org), " ")
	if !strings.Contains(h, "who does what") || !strings.Contains(h, "never tell") {
		t.Fatal("the hangout note says who does what:", h)
	}
	if strings.Contains(mannerFor(NPC{Occupation: "Deputy Mayor"}, "x"), "perp") {
		t.Fatal("a deputy mayor isn't a cop")
	}
}
