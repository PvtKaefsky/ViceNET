package main

// (2.3.9) People with pull over the police (a mayor or deputy mayor, a governor, a county commissioner, a police
// chief, a judge, a district attorney...) can make one call and get the police off the player's back:
// CallOffPolice. They know they can (a line in their prompt while the player is wanted), so the deputy mayor no
// longer answers "I don't have that kind of power". The effect is the game's own: the wanted level is cleared.

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var swayTitles = map[string]bool{"Mayor": true, "Deputy Mayor": true, "Chief of Staff": true, "Governor": true, "Lieutenant Governor": true,
	"County Commissioner": true, "United States Senator": true, "United States Representative": true, "State Senator": true, "State Representative": true,
	"Attorney General": true, "District Attorney": true, "State Attorney": true, "Sheriff": true, "Police Chief": true, "Chief of Police": true}

var swayOccupationRe = regexp.MustCompile(`(?i)\b(mayor|deputy mayor|governor|police chief|chief of police|police commissioner|commissioner|sheriff|district attorney|state attorney|attorney general|judge|justice|senator|congress(?:man|woman)|council ?(?:man|woman|member)|city manager)\b`)

// policeSwayOf: the office or job that gives them pull with the police ("" = none). Cops have ClearWantedLevel.
func policeSwayOf(n NPC) string {
	if n.Key == "" || n.Police || n.Deceased {
		return ""
	}
	if C().WorldRegistry && n.VNID != "" {
		worldEnsure()
		wrMu.Lock()
		ids := map[string]bool{}
		for _, id := range actorIDsForVNLocked(n.VNID) {
			ids[id] = true
		}
		offs := officesOfLocked(ids)
		wrMu.Unlock()
		for _, o := range offs {
			if swayTitles[o.Title] || strings.Contains(strings.ToLower(o.Title), "mayor") || strings.Contains(strings.ToLower(o.Title), "police") || judicialTitle(o.Title) {
				return o.Title
			}
		}
	}
	if m := swayOccupationRe.FindString(n.Occupation); m != "" && !strings.HasPrefix(strings.ToLower(strings.TrimSpace(n.Occupation)), "assistant") {
		return strings.TrimSpace(n.Occupation)
	}
	return ""
}

// policeSwayNote: their prompt line while the player is wanted.
func policeSwayNote(n NPC) string {
	s := currentWorld()
	if s == nil || !wanted(s) {
		return ""
	}
	t := policeSwayOf(n)
	if t == "" {
		return ""
	}
	return fmt.Sprintf("[YOUR PULL] As %s you have real pull with the police: one phone call from you can get them to drop the chase after %s (CallOffPolice). If %s asks and you're willing, do it; it's your call whether to.", t, playerName(), playerName())
}

func init() {
	actionDefs = append(actionDefs, &ActionDef{Name: "CallOffPolice", Category: "Police", DefaultOn: true,
		Description: "You have pull with the police (an official: mayor, deputy mayor, commissioner, judge, police chief...): make a call and get them to drop the chase after the player.",
		Effect:      "a phone call, then the player's wanted level is cleared", When: "you're an official with pull over the police and the player is wanted",
		eligible: func(p Ped, n NPC, s *Snapshot) bool {
			return !p.Combat && wanted(s) && policeSwayOf(n) != ""
		},
		run: func(s *Snapshot, n NPC, prm map[string]string) string {
			phoneCallEmote(n)
			go func() {
				time.Sleep(4 * time.Second)
				act("clear_wanted", n, "", "")
			}()
			uiToast(fmt.Sprintf("%s made a call: the police are dropping the chase", n.Name))
			return ""
		}})
}
