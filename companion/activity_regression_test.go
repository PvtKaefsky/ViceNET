package main

import (
	"os"
	"strings"
	"testing"
)

func TestActivityScenarioExactMatch(t *testing.T) {
	if !activityScenarioMatches(0x12345678, 0x12345678) { t.Fatal("exact native scenario should match") }
	if activityScenarioMatches(0x12345678, 0x12345679) { t.Fatal("different scenario reported as successful") }
	if activityScenarioMatches(0x12345678, 0) { t.Fatal("missing scenario reported as success") }
}

func TestManualOutfitRequestSource(t *testing.T) {
	if manualOutfitRequested(nil) { t.Fatal("autonomous change must not enable manual lock") }
	if !manualOutfitRequested(map[string]string{"_manual_outfit":"1"}) { t.Fatal("player request not recognized") }
	if !manualOutfitRequested(map[string]string{"_forced":"1"}) { t.Fatal("forced dashboard action not recognized") }
}

// (2.3.6) companions never climb or vault on a whim: every climb is either the player's own observed vault
// repeated, or the guarded obstacle vault, which only climbs after its stuck, geometry, landing and facing checks.
func TestNoForcedCompanionRecoveryClimb(t *testing.T) {
	b, err := os.ReadFile("../plugin/src/vicenet.cpp")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if strings.Contains(src, "invoke<void>(N_TASK_CLIMB") {
		t.Fatal("unguarded native climb restored")
	}
	lines := strings.Split(src, "\n")
	allowed := map[string]bool{"tryObservedVault": true, "tryObstacleVault": true}
	fn := ""
	found := 0
	for _, l := range lines {
		if len(l) > 0 && l[0] != ' ' && l[0] != '\t' && l[0] != '/' && l[0] != '}' && strings.Contains(l, "(") && strings.HasSuffix(strings.TrimSpace(l), "{") {
			head := l[:strings.Index(l, "(")]
			fn = head[strings.LastIndexAny(head, " *&")+1:]
		}
		if strings.Contains(l, "TASK_CLIMB(") && !strings.Contains(l, "constexpr") {
			found++
			if !allowed[fn] {
				t.Fatalf("a climb outside the guarded vaults, in %s: %s", fn, strings.TrimSpace(l))
			}
		}
	}
	if found != 2 {
		t.Fatalf("%d climb calls (the observed vault and the guarded obstacle vault: 2)", found)
	}
	body := func(name string) string {
		i := strings.Index(src, "bool "+name+"(")
		if i < 0 {
			t.Fatalf("%s is missing", name)
		}
		j := strings.Index(src[i:], "\n}\n")
		return src[i : i+j]
	}
	ov := body("tryObstacleVault")
	climb := strings.Index(ov, "TASK_CLIMB(")
	for _, must := range []string{"shouldAttemptObstacleVault(", "detectVaultableObstacle(", "validateVaultLanding(", "validateVaultAlignment(", "c.vaultUntil = now + 2400"} {
		if k := strings.Index(ov, must); k < 0 || k > climb {
			t.Fatalf("the obstacle vault climbs without %s first", must)
		}
	}
	should := body("shouldAttemptObstacleVault")
	for _, must := range []string{"c.stuckN < 2", "7000", "IS_PED_IN_COMBAT", "IS_PED_FLEEING", "IS_PED_RAGDOLL", "IS_PED_IN_ANY_VEHICLE", "dz > 1.2f"} {
		if !strings.Contains(should, must) {
			t.Fatalf("the vault's eligibility lost its %q check", must)
		}
	}
	det := body("detectVaultableObstacle")
	for _, must := range []string{"nothing in the way", "too high", "no room beyond", "no ground beyond (a drop)", "another level"} {
		if !strings.Contains(det, must) {
			t.Fatalf("the vault's geometry lost its %q check", must)
		}
	}
	// a failed line of sight alone, or landSafe alone, never authorises it
	if strings.Contains(ov, "landSafe(") {
		t.Fatal("the obstacle vault must not be authorised by landSafe")
	}
}
