package main

// (2.5.3) Removing someone's family on the dashboard: all of it, or one relative. A relative not made yet (a name
// on their record) is taken off; a relative who is a real person keeps existing, only the family bond between the two
// goes (both sides). Once any of it is removed, ViceNet stops thinking up relatives for them (everyone used to get
// three again), so what you removed stays removed. Partners and spouses are romance, not family: untouched.

import (
	"net/http"
	"strings"
)

// removeFamily: which "" = all; else a not-made relative's id (gc_…) or a real relative's key / VNID.
// Returns how many were removed.
func removeFamily(n NPC, which string) int {
	removed := 0
	gcMu.Lock()
	gcLoadLocked()
	kept := gcList[:0]
	for _, c := range gcList {
		if c.Organizer == n.Key && c.Kind == "family" && c.VNID == "" && (which == "" || c.ID == which) {
			removed++
			continue
		}
		kept = append(kept, c)
	}
	gcList = kept
	if removed > 0 {
		gcSaveLocked()
	}
	gcMu.Unlock()
	if which == "" || !strings.HasPrefix(which, "gc_") {
		target := ""
		if which != "" {
			target = resolveCanonicalNPCKey(which)
			if target == "" {
				target = which
			}
		}
		for _, b := range bondsOf(n.Key) {
			if !familyKinds[b.Kind] {
				continue
			}
			other := b.B
			if other == n.Key {
				other = b.A
			}
			if target != "" && other != target {
				continue
			}
			removed += removeBond(b.A, b.B, b.Kind)
		}
	}
	withNPC(n.Key, func(x *NPC) { x.NoAutoFamily = true })
	saveNPCStore()
	docWrite("dashboard", n.Name+": family removed ("+firstNonEmpty(which, "all")+")")
	return removed
}

func apiFamilyRemove(h func(string, func(http.ResponseWriter, *http.Request)), person func(http.ResponseWriter, string) (NPC, bool)) {
	h("DELETE /api/v1/actors/{id}/family", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		ok2(w, map[string]any{"removed": removeFamily(n, "")})
	})
	h("DELETE /api/v1/actors/{id}/family/{member}", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		c := removeFamily(n, r.PathValue("member"))
		if c == 0 {
			fail(w, 404, "no relative like that on their record")
			return
		}
		ok2(w, map[string]any{"removed": c})
	})
	h("POST /api/v1/actors/{id}/family/auto", func(w http.ResponseWriter, r *http.Request) {
		n, ok := person(w, r.PathValue("id"))
		if !ok {
			return
		}
		withNPC(n.Key, func(x *NPC) { x.NoAutoFamily = false })
		saveNPCStore()
		ok2(w, map[string]any{"auto": true})
	})
}
