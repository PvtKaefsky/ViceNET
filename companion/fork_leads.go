package main

import (
	"strings"
	"time"
)

// leadNameOf returns the name of the story lead n is, "" for anyone else.
func leadNameOf(n *NPC) string {
	return knownCharacter(parsePC(n.PCHash))
}

// persistBarred reports whether the person id names, by entity reference, record key or UUID, may not become persistent:
// a story lead, or someone the game protects. Someone who already has a ViceNet ID is not barred.
func persistBarred(id string) bool {
	lead, has := false, false
	withNPC(id, func(n *NPC) {
		id, lead, has = n.ID, leadNameOf(n) != "", n.VNID != ""
	})
	return !has && (lead || pedProtected(id))
}

// repairLead undoes what becoming persistent did to a story lead. It keeps a biography the player or a mod wrote or one
// older than the ViceNet ID, a home and workplace the player set, and, where the name was last saved in the dashboard's
// form, the birth date and nickname saved with it. With the invented biography goes what the player's home and workplace
// could be reset to. Persistent stays set, because the save drops everyone without it. The caller holds npcMu.
func repairLead(n *NPC) {
	name := leadNameOf(n)
	if name == "" || n.VNID == "" {
		return
	}
	logf("%s: put back as a story lead (was persistent NPC %s, %s)", name, n.VNID, n.Name)
	if n.Name != n.fullName() {
		n.DOB, n.Nickname = "", ""
	}
	if b := n.Bio; b != nil {
		if b.Source == "edited" || b.Source == "api" || b.Generated.Before(n.PersistedAt) {
			b.FullName = name
			n.DOB = firstNonEmpty(b.DateOfBirth, n.DOB)
		} else {
			n.Bio = nil
			if n.Occupation == b.Occupation {
				n.Occupation = ""
			}
			homeSet := b.Address != nil && strings.HasPrefix(b.Address.Kind, "set by ")
			if homeSet || n.WorkSet {
				n.Bio = &Bio{Source: "persist", Generated: b.Generated}
			}
			if homeSet {
				n.Bio.Address, n.HomeOrig = b.Address, nil
			}
			if n.WorkSet {
				n.Bio.Schedule, n.WorkOrig = b.Schedule, nil
			}
		}
	}
	n.Name, n.First, n.Middle, n.Last = name, "", "", ""
	splitNameParts(n)
	n.VNID, n.PersistedAt, n.PersistReason, n.PrevName, n.GameLabel = "", time.Time{}, "", "", ""
	n.Appearance, n.Despawned = Appearance{}, false
}
