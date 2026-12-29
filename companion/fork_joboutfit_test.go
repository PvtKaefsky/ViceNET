package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	jobOwn     = "0000000000000000000000aa"
	jobUniform = "0000000000000000000000bb"
	jobOther   = "0000000000000000000000cc"
	jobModel   = "00AB"
)

func jobEmployee(t *testing.T, age int, e Employee, worn map[string][]string) (string, *youthGame) {
	t.Helper()
	id := strings.Repeat("7", 32)
	if worn == nil {
		worn = map[string][]string{id: {}}
	}
	g := youthWorld(t, id, age, worn)
	withNPC(id, func(n *NPC) { n.ModelKey, n.Outfit, n.OutfitMK = jobModel, jobOwn, jobModel })
	loadStaff()
	staffMu.Lock()
	employees, roles, jobs := staff.Employees, staff.Roles, staff.JobOutfits
	staff.JobOutfits = nil
	e.Key, e.Name, e.Status, e.PrevOutfit, e.PrevOutfitMK = id, npcName(id), "active", jobOwn, jobModel
	staff.Employees = map[string]*Employee{id: &e}
	staff.Roles = map[string]*StaffRole{strings.ToLower(e.Role): {Name: e.Role, OutfitKey: jobUniform, OutfitMK: jobModel}}
	staffMu.Unlock()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for answered := 0; ; {
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
			}
			g.mu.Lock()
			others := slices.Clone(g.others)
			g.mu.Unlock()
			for ; answered < len(others); answered++ {
				switch f := strings.Split(others[answered], "\t"); f[0] {
				case "SPAWN":
					deliverReply(f[1], []byte(fmt.Sprintf(`{"ok":true,"id":%q}`, id)))
				case "OUTFIT":
					deliverReply(f[1], []byte(fmt.Sprintf(`{"ok":true,"k":%q}`, jobUniform)))
				}
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
		staffMu.Lock()
		staff.Employees, staff.Roles, staff.JobOutfits = employees, roles, jobs
		staffMu.Unlock()
	})
	return id, g
}

func jobSpawns(g *youthGame) (n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, c := range g.others {
		if strings.HasPrefix(c, "SPAWN\t") {
			n++
		}
	}
	return n
}

func Test_RUORD_25_NoWholeJobOutfitUnder18(t *testing.T) {
	youthCatalogue(t)
	other := strings.Repeat("8", 32)
	bare := youthPiece(t, "Underwear", "Bikini Bottoms")
	for _, age := range []int{0, 16, 17} {
		for _, e := range []Employee{{Role: "Bouncer", Outfit: "like:" + other}} {
			for _, away := range []bool{false, true} {
				t.Run(fmt.Sprintf("age %d, %s, away %v", age, e.Outfit[:4], away), func(t *testing.T) {
					youthQuickBios(t)
					id, g := jobEmployee(t, age, e, map[string][]string{strings.Repeat("7", 32): {youthPiece(t, "Dresses", "Dress")}, other: {bare}})
					o, _ := currentWorld().ped(other)
					o.MK = jobModel
					p, _ := currentWorld().ped(id)
					if setWorld(snap(o)); !away {
						setWorld(snap(o, p))
					}
					want := errYouthClothes.Error()
					if away {
						want = "deferred: "
					}
					if why := applyEmployeeOutfit(id); !strings.Contains(why, want) {
						t.Errorf("%q", why)
					}
					if n := npcSnapshot(id); jobSpawns(g) != 0 || g.sets != 0 || n.Outfit != jobOwn {
						t.Errorf("%d spawns, %d changes, stored %s", jobSpawns(g), g.sets, n.Outfit)
					}
				})
			}
		}
	}
}

func Test_RUORD_25_NoSexyRoleUnder18(t *testing.T) {
	shirt, extra := youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Hats & caps", "Cap")
	for role, want := range map[string]string{"Sexy waitress": errYouthClothes.Error(), "Waitress": ""} {
		t.Run(role, func(t *testing.T) {
			id, g := jobEmployee(t, 17, Employee{Role: role, Outfit: "role"}, map[string][]string{strings.Repeat("7", 32): {shirt}})
			staffMu.Lock()
			staff.Roles[strings.ToLower(role)].Pieces = []string{shirt, extra}
			staffMu.Unlock()
			if why := applyEmployeeOutfit(id); why != want {
				t.Errorf("%s: %q, want %q", role, why, want)
			}
			g.mu.Lock()
			if (g.sets == 0) != (want != "") {
				t.Errorf("%s: %d changes", role, g.sets)
			}
			g.mu.Unlock()
		})
	}
	time.Sleep(3 * time.Second)
}

func Test_RUORD_25_AdultsWearTheJobOutfit(t *testing.T) {
	shirt, dress := youthPiece(t, "T-shirts & shirts", "T-Shirt"), youthPiece(t, "Dresses", "Dress")
	id, g := jobEmployee(t, 18, Employee{Role: "Bouncer", Outfit: "role"}, map[string][]string{strings.Repeat("7", 32): {dress}})
	if why := applyEmployeeOutfit(id); !strings.Contains(why, "capture it again") || jobSpawns(g) != 0 || g.sets != 0 || npcSnapshot(id).Outfit != jobOwn {
		t.Errorf("saved as a whole look: %q, %d spawns, %d changes, stored %s", why, jobSpawns(g), g.sets, npcSnapshot(id).Outfit)
	}
	staffMu.Lock()
	staff.Roles["bouncer"].Pieces = []string{shirt}
	staffMu.Unlock()
	if why := applyEmployeeOutfit(id); why != "" || !slices.Contains(g.wearing(id), shirt) {
		t.Errorf("saved as pieces: %q, wearing %v", why, g.wearing(id))
	}
	time.Sleep(3 * time.Second)
}

func Test_RUORD_26_StoredJobOutfitUnder18(t *testing.T) {
	jeans, shirt := youthPiece(t, "Pants & jeans", "Jeans"), youthPiece(t, "T-shirts & shirts", "T-Shirt")
	id, g := jobEmployee(t, 17, Employee{Role: "Bouncer", Outfit: "role"}, map[string][]string{strings.Repeat("7", 32): {jeans}})
	if got := outfitFor(npcSnapshot(id)); got != jobOwn {
		t.Errorf("their own outfit comes back as %q", got)
	}
	withNPC(id, func(n *NPC) { n.Outfit, n.OrigClothes = jobUniform, []string{jeans, shirt} })
	if got := outfitFor(npcSnapshot(id)); got != "" {
		t.Errorf("comes back in %q", got)
	}
	e, _ := employeeRecordByKey(id)
	afterJob(e)
	if got := g.wearing(id); jobSpawns(g) != 0 || !slices.Contains(got, shirt) || npcSnapshot(id).Outfit != jobOwn {
		t.Errorf("after the job: %d spawns, wearing %v, stored %s", jobSpawns(g), got, npcSnapshot(id).Outfit)
	}
	time.Sleep(3 * time.Second)
}

func jobHire(id, outfit string) {
	setContact(id)
	hireDone(0, &formDef{Fields: []formField{{Key: "who", Value: id + "|" + npcName(id)}, {Key: "role", Value: "Guard"}, {Key: "outfit", Value: outfit}, {Key: "work", Value: placeHere}}})
}

func Test_RUORD_26_NewOwnLookAfterHiring(t *testing.T) {
	youthQuickBios(t)
	for _, age := range []int{0, 30} {
		t.Run(fmt.Sprint(age), func(t *testing.T) {
			id, _ := jobEmployee(t, age, Employee{Role: "Bouncer"}, nil)
			withNPC(id, func(n *NPC) { n.VNID = "VN-1" })
			jobHire(id, "Role outfit")
			withNPC(id, func(n *NPC) { n.Outfit = jobOther })
			for _, status := range []string{"active", "fired"} {
				staffMu.Lock()
				staff.Employees[id].Status = status
				staffMu.Unlock()
				if got := outfitFor(npcSnapshot(id)); got != jobOther {
					t.Errorf("%s: comes back in %q", status, got)
				}
			}
			jobHire(id, "None")
			if e, _ := employeeRecordByKey(id); e.PrevOutfit != jobOther || outfitFor(npcSnapshot(id)) != jobOther {
				t.Errorf("hired again: %q before the job, comes back in %q", e.PrevOutfit, outfitFor(npcSnapshot(id)))
			}
		})
	}
}

func Test_RUORD_26_HiredAgainUnder18(t *testing.T) {
	shirt := youthPiece(t, "T-shirts & shirts", "T-Shirt")
	for _, outfit := range []string{"None", "Role outfit"} {
		for _, first := range []Employee{{Role: "Bouncer", Outfit: "role"}, {Role: "Bouncer", Outfit: "like:" + strings.Repeat("8", 32)}} {
			for _, age := range []int{17, 18} {
				t.Run(fmt.Sprintf("%s after %s, first at %d", outfit, first.Outfit[:4], age), func(t *testing.T) {
					id, g := jobEmployee(t, age, first, nil)
					stored := jobUniform
					if first.Outfit != "role" {
						stored = jobOther
					}
					withNPC(id, func(n *NPC) { n.Outfit, n.VNID = stored, "VN-1" })
					jobHire(id, outfit)
					withNPC(id, func(n *NPC) { n.Age = 17 })
					e, _ := employeeRecordByKey(id)
					if got := outfitFor(npcSnapshot(id)); e.Role != "Guard" || got != "" {
						t.Errorf("a %s comes back in %q", e.Role, got)
					}
					withNPC(id, func(n *NPC) { n.OrigClothes = []string{shirt} })
					afterJob(e)
					if got := npcSnapshot(id).Outfit; got != jobOwn || jobSpawns(g) != 0 || !slices.Contains(g.wearing(id), shirt) {
						t.Errorf("after the job: %d spawns, wearing %v, stored %q", jobSpawns(g), g.wearing(id), got)
					}
				})
			}
		}
	}
}

func Test_RUORD_26_OrdinaryOutfitOfUnknownAge(t *testing.T) {
	youthQuickBios(t)
	id, _ := jobEmployee(t, 0, Employee{Role: "Bouncer", Outfit: "none"}, nil)
	withNPC(id, func(n *NPC) { n.Outfit = jobOther })
	if got := outfitFor(npcSnapshot(id)); got != jobOther {
		t.Errorf("an outfit with a job that gives none comes back as %q", got)
	}
	staffMu.Lock()
	staff.Employees[id].Outfit, staff.Employees[id].PrevOutfit = "role", ""
	staffMu.Unlock()
	if got := outfitFor(npcSnapshot(id)); got != jobOther {
		t.Errorf("an outfit first seen during a job comes back as %q", got)
	}
	e, _ := employeeRecordByKey(id)
	afterJob(e)
	if got := npcSnapshot(id).Outfit; got != jobOther {
		t.Errorf("an outfit first seen during a job is stored as %q after it", got)
	}
	staffMu.Lock()
	delete(staff.Employees, id)
	staffMu.Unlock()
	if got := outfitFor(npcSnapshot(id)); got != jobOther {
		t.Errorf("an outfit without a job comes back as %q", got)
	}
}
