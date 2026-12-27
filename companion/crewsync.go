package main

// (2.2.61) The player's employees are part of the player's crew (the World Registry's crew_player organization)
// automatically: a membership is added when someone is hired (or found on the payroll) and ended when they're
// fired, quit or die. Members the player added by hand are left alone.

import (
	"strings"
	"sync"
	"time"
)

const playerCrewOrg = "crew_player"

var crewSyncMu sync.Mutex

func syncPlayerCrew() {
	crewSyncMu.Lock()
	defer crewSyncMu.Unlock()
	loadStaff()
	want := map[string]string{} // ViceNet ID -> their job
	staffMu.Lock()
	for _, e := range staff.Employees {
		if e.Status != "active" {
			continue
		}
		n, ok := personaByKey(e.Key)
		if !ok || n.Deceased || n.VNID == "" {
			continue
		}
		want[n.VNID] = firstNonEmpty(e.Role, "member")
	}
	staffMu.Unlock()
	worldEnsure()
	wrMu.Lock()
	if wr.Orgs[playerCrewOrg] == nil {
		wrMu.Unlock()
		return
	}
	have := map[string]bool{}
	var end []string
	for id, a := range wr.Affils {
		if a.OrgID != playerCrewOrg || a.Ended != "" {
			continue
		}
		have[a.ActorID] = true
		if a.Source == "employee" {
			if _, ok := want[a.ActorID]; !ok {
				end = append(end, id)
			}
		}
	}
	wrMu.Unlock()
	for _, id := range end {
		endAffiliation(id)
	}
	for vn, role := range want {
		if !have[vn] {
			if _, err := addAffiliation(vn, playerCrewOrg, "crew", strings.ToLower(role), "employee"); err == nil {
				if n, ok := personaByID(vn); ok {
					docWrite("staff", n.Name+" joined your crew (on the payroll)")
				}
			}
		}
	}
}

// crewSyncLoop: on start and every minute (hires, firings and deaths also sync right away).
func crewSyncLoop() {
	time.Sleep(20 * time.Second)
	for {
		syncPlayerCrew()
		syncNativeMembers("") // (2.2.65) the game's gangs' members and the police, in Organizations
		colleagueIndex()      // (2.2.65) who knows whom there
		time.Sleep(time.Minute)
	}
}
