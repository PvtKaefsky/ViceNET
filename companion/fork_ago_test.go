package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func Test_STORE_24_OneAgo(t *testing.T) {
	withChain(t, "store24")
	p := testPed("93", 2)
	prev := currentWorld()
	setWorld(snap(p))
	t.Cleanup(func() { setWorld(prev) })
	observeNPCs(snap(p))
	key := npcSnapshot(p.ID).Key
	staff := NPC{Key: "staff24", Following: true}
	awMu.Lock()
	oldLog := awLog
	awMu.Unlock()
	fsMu.Lock()
	oldCur := fsCur
	fsMu.Unlock()
	bizMu.Lock()
	oldPlans := bizPlans
	bizMu.Unlock()
	vbMu.Lock()
	vbMods[kidnapPkg] = &viperMod{Seen: time.Now()}
	vbMu.Unlock()
	t.Cleanup(func() {
		locked(&awMu, func() { awLog = oldLog })()
		locked(&fsMu, func() { fsCur = oldCur })()
		locked(&bizMu, func() { bizPlans = oldPlans })()
		locked(&vbMu, func() { delete(vbMods, kidnapPkg) })()
		locked(&kn.mu, func() { kn.captive = "" })()
		locked(&ordealMu, func() { delete(ordeals, p.ID) })()
	})
	for _, age := range []time.Duration{0, 50 * time.Second, 10 * time.Minute} {
		at := time.Now().Add(-age)
		locked(&awMu, func() { awLog = []happening{{at: at, who: "other", text: "A car was stolen"}} })()
		locked(&fsMu, func() { fsCur = &fsBattle{Start: at} })()
		locked(&bizMu, func() {
			bizPlans = []*bizPlan{{Place: "Pier", Announced: at, Pick: bizPick{Group: "Two men", Purpose: "a debt"}}}
		})()
		locked(&kn.mu, func() { kn.captive, kn.since = p.ID, at })()
		locked(&ordealMu, func() { ordeals[p.ID] = ordeal{"were robbed", at} })()
		withNPC(key, func(n *NPC) { n.LastTalk = at })
		texts := map[string]string{
			"sighting":     strings.Join(happeningsFor(p.ID, time.Hour), "\n"),
			"fight":        fmt.Sprint(fsStatus(pluginByID("fightsum"))),
			"business":     strings.Join(bizNote(staff), "\n"),
			"staff":        bizNoteStaff("staff24", "Pier"),
			"kidnapping":   strings.Join(kidnapContext(nil, p.ID), "\n"),
			"ordeal":       strings.Join(ordealNote(p.ID), "\n"),
			"last meeting": lastTimeNote(npcSnapshot(key)),
		}
		for name, text := range texts {
			if strings.Contains(text, "ago ago") || strings.Contains(text, "just now ago") {
				t.Errorf("%s after %v: %s", name, age, text)
			}
			if !strings.Contains(text, " ago") && !strings.Contains(text, "just now") {
				t.Errorf("%s after %v has no age: %q", name, age, text)
			}
		}
	}
}
