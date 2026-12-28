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

func TestNoForcedCompanionRecoveryClimb(t *testing.T) {
	b, err := os.ReadFile("../plugin/src/vicenet.cpp")
	if err != nil { t.Fatal(err) }
	if strings.Contains(string(b), "invoke<void>(N_TASK_CLIMB") { t.Fatal("unguarded native climb restored") }
}
