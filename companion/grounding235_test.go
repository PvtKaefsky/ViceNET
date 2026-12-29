package main

import (
	"strings"
	"testing"
	"time"
)

func TestRemoteSMSRejectsPhysicalClaims235(t *testing.T) {
	for _, line := range []string{
		"*looks up from phone* i'm literally sat in your passenger seat rn.",
		"*gets out, walks round, knocks on your window* i'm stood here like an idiot",
		"*parks up, kills the engine* here. door open?",
		"IN PERSON: I got in.",
	} {
		got := groundPhoneReply(line, textPresence{})
		if strings.Contains(got, "*") || strings.Contains(got, "passenger seat") || strings.Contains(got, "stood here") || strings.HasPrefix(got, "here.") || strings.HasPrefix(got, "IN PERSON:") {
			t.Errorf("%q leaked through as %q", line, got)
		}
	}
	if got := groundPhoneReply("I'll hop in when I get there.", textPresence{}); got != "I'll hop in when I get there." {
		t.Fatalf("future plans should survive: %q", got)
	}
	if got := groundPhoneReply("I'm in your car.", textPresence{near: true}); got != "I'm not with you yet." {
		t.Fatalf("nearby NPC cannot claim a seat: %q", got)
	}
	if got := groundPhoneReply("I'm in your car.", textPresence{near: true, inPlayerVehicle: true}); got != "I'm in your car." {
		t.Fatalf("confirmed vehicle state lost: %q", got)
	}
}

func TestQuestParticipantKnowsGiver235(t *testing.T) {
	id := "vn-2355"
	q := &Quest{ID: "quest_test_235", GiverID: "vn-2356", GiverName: "Lisa Tran", Title: "Drive Magdalena to her meetings", Status: QDeclined,
		Objectives: []*QuestObjective{{Type: "TransportNPC", Params: map[string]any{"passengerId": id}, Description: "Drive Magdalena to her appointment"}}}
	questMu.Lock()
	questByID[q.ID] = q
	questMu.Unlock()
	t.Cleanup(func() {
		questMu.Lock()
		delete(questByID, q.ID)
		questMu.Unlock()
	})
	line := strings.Join(missionAssignments(NPC{VNID: id}), " ")
	for _, part := range []string{"Lisa Tran", "Drive Magdalena to her appointment", "declined"} {
		if !strings.Contains(line, part) {
			t.Fatalf("participant missing %q in %q", part, line)
		}
	}
}

func TestArrivalProbeValidatesFloor235(t *testing.T) {
	s := &Snapshot{}
	s.Player.X, s.Player.Y, s.Player.Z, s.Player.Interior = 30, 40, 5, 19
	tests := 0
	x, _, z, ok := playerArrivalSpot(s, 5, func(x, y, z float64) (float64, float64, float64, int, bool) {
		tests++
		switch tests {
		case 1:
			return x, y, z, 2, true
		case 2:
			return x, y, z + 7, 19, true
		default:
			return x, y, z, 19, true
		}
	})
	if !ok || tests != 3 || z != 5 || x == 0 {
		t.Fatalf("arrival landed on a wrong floor: %v %v %v %v", ok, tests, x, z)
	}
	if visitArrivalLimit != 3*time.Minute || visitRecoveryDelay >= visitArrivalLimit {
		t.Fatal("visit arrival window changed")
	}
}

func TestParentAgeAndFamilyLimits235(t *testing.T) {
	child := NPC{DOB: "2020-06-01"}
	for _, tc := range []struct {
		dob string
		ok  bool
	}{{"2002-06-02", false}, {"2002-06-01", true}, {"1969-06-02", true}, {"1969-06-01", false}} {
		if got := parentAgeAtBirthAllowed(NPC{DOB: tc.dob}, child); got != tc.ok {
			t.Errorf("parent born %s: got %v, want %v", tc.dob, got, tc.ok)
		}
	}
	for _, counts := range []map[string]int{{"mother": 1}, {"father": 1}, {"cousin": 20}, {"aunt": 4, "uncle": 6}} {
		for role := range counts {
			if familyRoleAvailable(counts, role) {
				t.Errorf("role %q still available with counts %v", role, counts)
			}
		}
	}
}

func TestWorkplaceAliasesAndServices235(t *testing.T) {
	if !workOwnerNameMatches("Barnes", "Kelsey Barnes") || workOwnerNameMatches("Kelsey Bishop", "Kelsey Barnes") {
		t.Fatal("surname-only workplace request chose the wrong person")
	}
	if workplaceName("The Gemini Towers") != workplaceName("Gemini Tower") {
		t.Fatal("map name alias did not match employee record")
	}
	for role, want := range map[string]string{"hotel bellhop": "", "upscale bartender": "Bar", "barista": "Coffee Shop", "deli worker": "Deli"} {
		if got := lobbyBusinessKind(role); got != want {
			t.Errorf("%q: got %q, want %q", role, got, want)
		}
	}
}

func TestSeverCascade235(t *testing.T) {
	loadStaff()
	staffMu.Lock()
	old := staff
	staff = staffStore{
		Employees: map[string]*Employee{
			"former": {Key: "former", WorkName: "Test Cafe 235", Role: "Barista", Status: "fired"},
			"other":  {Key: "other", WorkName: "Other Cafe 235", Role: "Barista", Status: "fired"},
		},
		Roles:      map[string]*StaffRole{"barista": {Name: "Barista", Desc: "Coffee", CustomerFacing: true}},
		Ledgers:    map[string]*Ledger{"test cafe 235": {Place: "Test Cafe 235", Balance: 80}, "other cafe 235": {Place: "Other Cafe 235", Balance: 42}},
		WorkLog:    []WorkEntry{{Place: "Test Cafe 235"}, {Place: "Other Cafe 235"}},
		BizHistory: []BizVisit{{Place: "Test Cafe 235", Outcome: "Completed"}},
	}
	staffMu.Unlock()
	t.Cleanup(func() {
		staffMu.Lock()
		staff = old
		saveStaffLocked()
		staffMu.Unlock()
	})
	if _, err := editSeverRole("Barista", "Counter staff", "Drinks"); err != nil {
		t.Fatal(err)
	}
	staffMu.Lock()
	edited := staff.Roles["counter staff"]
	staffMu.Unlock()
	if edited == nil || edited.Desc != "Drinks" || !edited.CustomerFacing {
		t.Fatalf("role edit failed to preserve settings: %#v", edited)
	}
	if n, err := closeSeverBusiness("TEST CAFE 235"); n != 0 || err != nil {
		t.Fatalf("business close: %d, %v", n, err)
	}
	staffMu.Lock()
	defer staffMu.Unlock()
	if staff.Employees["former"] != nil || staff.Ledgers["test cafe 235"] != nil || len(staff.WorkLog) != 1 ||
		len(staff.BizHistory) != 1 || staff.Ledgers["other cafe 235"].Balance != 42 || staff.Employees["other"] == nil {
		t.Fatalf("business close left incorrect data: %+v", staff)
	}
}
