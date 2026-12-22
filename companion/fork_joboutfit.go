package main

import (
	"slices"
	"strings"
)

// noteJobOutfit records that a job dressed a person in a whole outfit, so that it is never taken for their own later. With an
// empty outfit it records only that every outfit a job gives them from now on is recorded.
func noteJobOutfit(key, outfit string) {
	loadStaff()
	staffMu.Lock()
	defer staffMu.Unlock()
	if slices.Contains(staff.JobOutfits[key], outfit) {
		return
	}
	if staff.JobOutfits == nil {
		staff.JobOutfits = map[string][]string{}
	}
	staff.JobOutfits[key] = append(staff.JobOutfits[key], outfit)
	saveStaffLocked()
}

// jobOutfit reports whether the whole outfit on a person's record came from a job. For an employee with nothing recorded by
// noteJobOutfit, it is a job's where it is a role's outfit taken from someone else, the outfit of the person they were told
// to look like, or another one than they had before a job that gives an outfit.
func jobOutfit(n NPC) bool {
	e, had := employeeRecordByKey(n.Key)
	src, like := strings.CutPrefix(e.Outfit, "like:")
	same := like && npcSnapshot(src).Outfit == n.Outfit
	staffMu.Lock()
	defer staffMu.Unlock()
	given, recorded := staff.JobOutfits[n.Key]
	if n.Outfit == "" || recorded || !had {
		return n.Outfit != "" && slices.Contains(given, n.Outfit)
	}
	if same || (like || e.Outfit == "role") && e.PrevOutfit != "" && n.Outfit != e.PrevOutfit {
		return true
	}
	for _, r := range staff.Roles {
		if r.OutfitKey == n.Outfit && r.OutfitFrom != n.Name {
			return true
		}
	}
	return false
}
