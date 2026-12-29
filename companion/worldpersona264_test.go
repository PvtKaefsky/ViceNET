package main

import (
	"strings"
	"testing"
)

func TestWorldPersonaKeepsOffice264(t *testing.T) {
	worldTestReset(t)
	worldEnsure()
	wrMu.Lock()
	var id, title string
	for _, of := range wr.Offices {
		if of != nil && of.HolderID != "" && strings.Contains(of.Title, "Deputy Mayor") {
			id, title = of.HolderID, of.Title
		}
	}
	wrMu.Unlock()
	if id == "" {
		t.Skip("no deputy mayor in this world")
	}
	vn, err := wrResolveActor(id, "test")
	if err != nil {
		t.Fatal(err)
	}
	n, _ := personaByID(vn)
	if !isWorldPersona(&n) {
		t.Fatal("marked as from the registry")
	}
	f := worldPersonaFacts(vn)
	if f.Title != title || !strings.Contains(f.Text, title) || !strings.Contains(f.Text, "FIXED FACTS") {
		t.Fatalf("facts: %+v", f)
	}
	withNPC(n.Key, func(x *NPC) {
		x.ModelName = "a_f_m_aa_corporate_formal_mixed_high_00"
		if enforceModelJob(x) {
			t.Error("the model's job never replaces an office")
		}
	})
	if !bioSaysTitle(&Bio{Summary: "Deputy Mayor of Vice City, sharp."}, title) || bioSaysTitle(&Bio{Summary: "a real estate broker"}, title) {
		t.Fatal("bioSaysTitle")
	}
}
