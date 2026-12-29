package main

import (
	"strings"
	"testing"
)

// (2.4.2) the courts and the District Attorneys' offices, with their people, in every county
func TestJusticeSeed242(t *testing.T) {
	worldTestReset(t)
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	for _, id := range []string{"judiciary_leonida", "court_vice_dale", "da_vice_dale", "court_kelly", "da_lummox", "court_mariana", "da_leonard", "us_district_court_leonida"} {
		o := wr.Orgs[id]
		if o == nil || o.LeaderID == "" {
			t.Fatalf("%s with a leader: %+v", id, o)
		}
	}
	for _, id := range []string{"office_vice_dale_da", "office_vice_dale_judge_1", "office_vice_dale_judge_2", "office_kelly_chief_judge", "office_leonida_chief_justice", "office_us_district_judge_1"} {
		of := wr.Offices[id]
		if of == nil || of.HolderID == "" {
			t.Fatalf("%s held: %+v", id, of)
		}
	}
	pros := 0
	for _, af := range wr.Affils {
		if af.OrgID == "da_vice_dale" && af.Role == "prosecutor" {
			pros++
		}
	}
	if pros != 4 {
		t.Fatalf("Vice-Dale's prosecutors: %d", pros)
	}
	// added again: nothing new
	if seedJusticeLocked() {
		t.Fatal("seeded once")
	}
	if !judicialTitle("District Judge, Kelly County (seat 1)") || !judicialTitle("District Attorney, Vice-Dale County") || judicialTitle("Assistant District Attorney (prosecutor)") {
		t.Fatal("who the police revere")
	}
	_ = strings.ToLower
}
