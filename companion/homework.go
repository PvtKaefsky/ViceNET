package main

import (
	"fmt"
	"math"
	"net/http"
	"strings"
)

// (2.1.59) A companion's new home or workplace, set where the player is standing: by telling them (the SetHome /
// SetWork actions) or from their page on the dashboard (Set Home here / Set Work here, with a confirmation). The
// first time, what they had is kept, so Reset puts it back. Home: their address. Work: where their schedule's work
// hours are spent (a work slot is added, weekdays 9 to 17, if they had none).

func hereSpot() (x, y, z float64, label string, ok bool) {
	s := currentWorld()
	if s == nil {
		return 0, 0, 0, "", false
	}
	x, y, z = s.Player.X, s.Player.Y, s.Player.Z
	label = "the spot " + playerName() + " showed them"
	if pl, d := nearestPlace(x, y); d < 60 && pl.Name != "" {
		label = pl.Name
	}
	if d := districtAt(x, y); d != "" && !strings.Contains(label, d) {
		label += ", " + d
	}
	return x, y, z, label, true
}

// setHomeHere: id's home becomes where the player is. what: a short description ("my place", "the safehouse").
func setHomeHere(id, what string) (string, error) {
	x, y, z, label, ok := hereSpot()
	if !ok {
		return "", fmt.Errorf("the game isn't running")
	}
	if strings.TrimSpace(what) != "" {
		label = strings.TrimSpace(what) + " (" + label + ")"
	}
	var name string
	withNPC(id, func(n *NPC) {
		name = n.Name
		cur := homeOf(*n)
		if n.HomeOrig == nil && cur != nil {
			c := *cur
			n.HomeOrig = &c
		}
		a := &Address{Text: label, Kind: "set by " + playerName(), X: x, Y: y, Z: z, District: districtAt(x, y)}
		if n.Bio != nil {
			n.Bio.Address = a
		} else if n.Quick != nil {
			n.Quick.Home = a
		} else {
			n.Quick = &QuickBio{Home: a}
		}
	})
	if name == "" {
		return "", fmt.Errorf("no such person")
	}
	saveNPCStore()
	if k := npcSnapshot(id).Key; isEmployee(k) { // (2.1.60) a home that came with the job goes when the job does
		staffMu.Lock()
		if x := staff.Employees[k]; x != nil {
			x.HomeByJob = true
			saveStaffLocked()
		}
		staffMu.Unlock()
	}
	addMemory(npcSnapshot(id).Key, playerName()+" made "+label+" your new home. You live there now.")
	return name + "'s home is now " + label, nil
}

func setWorkHere(id, what string) (string, error) {
	x, y, z, label, ok := hereSpot()
	if !ok {
		return "", fmt.Errorf("the game isn't running")
	}
	if strings.TrimSpace(what) != "" {
		label = strings.TrimSpace(what) + " (" + label + ")"
	}
	var name string
	withNPC(id, func(n *NPC) {
		name = n.Name
		sched := scheduleOf(*n)
		if !n.WorkSet {
			n.WorkOrig = append([]ScheduleItem{}, sched...)
			n.WorkSet = true
		}
		var out []ScheduleItem
		found := false
		for _, it := range sched {
			if it.Category == "work" {
				it.LocationName, it.LocationCoords = label, [3]float64{x, y, z}
				found = true
			}
			out = append(out, it)
		}
		if !found {
			out = append(out, ScheduleItem{StartTime: 9, Category: "work", LocationName: label, LocationCoords: [3]float64{x, y, z}, Days: "weekdays"})
			has17 := false
			for _, it := range out {
				if math.Abs(it.StartTime-17) < 0.01 {
					has17 = true
				}
			}
			if !has17 {
				out = append(out, ScheduleItem{StartTime: 17, Category: "home", Days: "weekdays"})
			}
		}
		setSchedule(n, out)
	})
	if name == "" {
		return "", fmt.Errorf("no such person")
	}
	saveNPCStore()
	addMemory(npcSnapshot(id).Key, playerName()+" set you up to work at "+label+" now. That's your workplace.")
	return name + " works at " + label + " now", nil
}

func setSchedule(n *NPC, s []ScheduleItem) {
	if n.Bio != nil {
		n.Bio.Schedule = s
		return
	}
	if n.Quick == nil {
		n.Quick = &QuickBio{}
	}
	n.Quick.Schedule = s
}

func resetHome(id string) (string, error) {
	var name, msg string
	withNPC(id, func(n *NPC) {
		name = n.Name
		if n.HomeOrig == nil {
			msg = "nothing to reset: their home was never changed"
			return
		}
		a := n.HomeOrig
		if n.Bio != nil {
			n.Bio.Address = a
		} else if n.Quick != nil {
			n.Quick.Home = a
		}
		n.HomeOrig = nil
		msg = name + "'s home is back to " + a.Text
	})
	if name == "" {
		return "", fmt.Errorf("no such person")
	}
	saveNPCStore()
	return msg, nil
}

func resetWork(id string) (string, error) {
	var name, msg string
	withNPC(id, func(n *NPC) {
		name = n.Name
		if !n.WorkSet {
			msg = "nothing to reset: their workplace was never changed"
			return
		}
		setSchedule(n, n.WorkOrig)
		n.WorkOrig, n.WorkSet = nil, false
		msg = name + "'s workplace is back to what it was"
	})
	if name == "" {
		return "", fmt.Errorf("no such person")
	}
	saveNPCStore()
	return msg, nil
}

func homeWorkAPI(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/fw/npc/{key}/homework", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Do   string `json:"do"` // set_home | set_work | reset_home | reset_work
			What string `json:"what"`
		}
		_ = readJSON(r, &in)
		n, ok := personaOrNPC(r.PathValue("key"))
		if !ok {
			fail(w, 404, "no such NPC")
			return
		}
		id := n.ID
		if id == "" {
			id = n.Key
		}
		var msg string
		var err error
		switch in.Do {
		case "set_home":
			msg, err = setHomeHere(id, in.What)
		case "set_work":
			msg, err = setWorkHere(id, in.What)
		case "reset_home":
			msg, err = resetHome(id)
		case "reset_work":
			msg, err = resetWork(id)
		default:
			err = fmt.Errorf("unknown")
		}
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "message": msg})
	})
}

func init() {
	actionDefs = append(actionDefs,
		&ActionDef{Name: "SetHome", Category: "Companion", DefaultOn: true, Params: `{"what": "optional: what the place is, in the player's words (\"my condo\", \"the safehouse\")"}`,
			Description: "The player tells you this place, where they're standing, is your new home (\"this is your place now\", \"you live here now\", \"stay here, this is home\"). Only when they say so.",
			Effect:      "your home address becomes where the player is (your old one is kept, so it can be set back)", When: "a companion of the player (2.1.59)",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return isCompanionNPC(n) },
			run: func(s *Snapshot, n NPC, params map[string]string) string {
				msg, err := setHomeHere(n.ID, params["what"])
				if err != nil {
					return ""
				}
				noticeAction(msg)
				return msg
			}},
		&ActionDef{Name: "SetWork", Category: "Companion", DefaultOn: true, Params: `{"what": "optional: what the place is, in the player's words (\"the club\", \"my shop\")"}`,
			Description: "The player tells you this place, where they're standing, is where you work now (\"you work here now\", \"this is your new job\", \"you'll be running this place\"). Only when they say so.",
			Effect:      "your workplace becomes where the player is: your work hours are spent there (the old one is kept, so it can be set back)", When: "a companion of the player (2.1.59)",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return isCompanionNPC(n) },
			run: func(s *Snapshot, n NPC, params map[string]string) string {
				msg, err := setWorkHere(n.ID, params["what"])
				if err != nil {
					return ""
				}
				noticeAction(msg)
				return msg
			}})
}
