package main

// (2.4.6) The location catalogue's homes in the World Registry. locations.txt lists 94 places under "Homes &
// Apartments"; a property used to be registered only once someone came across it, and its kind came from its name
// (an estate, a mansion or a cabin was taken for a shop). Now every catalogued home is registered once per save
// chain and catalogue revision: a residence (private_residence), with the usual procedural owner (a light registry
// record, no bio, look or body until needed). Nothing already registered is touched: the IDs, owners, designations,
// businesses, coordinates, mod overrides and records the player made stay as they are; a home already there (by
// its catalogue ID, or its name at its spot) isn't added again; two different houses close together stay two.
// An entry the catalogue files under homes that plainly isn't one (a warehouse, an office tower) is left out. No
// interior is claimed for any of them until one is really found.

import (
	"fmt"
	"hash/fnv"
	"math"
	"regexp"
	"sort"
	"strings"
)

var notAHomeCatRe = regexp.MustCompile(`(?i)\b(warehouse|depot|storage|factory|plant|hangar|office|offices|mall|store|shop|hotel|motel|plaza|church|school|hospital|station|terminal|dock|marina|garage|construction|lot)\b`)

func isCatalogueHome(p Place) bool {
	return strings.EqualFold(strings.TrimSpace(p.Category), "Homes & Apartments") && !notAHomeCatRe.MatchString(p.Name) && strings.TrimSpace(p.Name) != ""
}

// residentialRevision: which homes the catalogue has (its homes' IDs and names): a new catalogue registers again.
func residentialRevision(homes []Place) string {
	h := fnv.New64a()
	for _, p := range homes {
		fmt.Fprintf(h, "%s|%s|%.0f|%.0f;", p.CatalogueID, p.Name, p.X, p.Y)
	}
	return fmt.Sprintf("%d:%x", len(homes), h.Sum64())
}

// residentialPropertyExistsLocked: the home is registered already: by its catalogue ID, or a property of that name
// at that spot (within 25 m). A nearby property of another name is another building.
func residentialPropertyExistsLocked(pl Place) bool {
	for _, p := range wr.Props {
		if p == nil {
			continue
		}
		if pl.CatalogueID != "" && p.CatalogueID == pl.CatalogueID {
			return true
		}
		same := strings.EqualFold(strings.TrimSpace(p.Place), strings.TrimSpace(pl.Name)) || strings.EqualFold(strings.TrimSpace(p.Name), strings.TrimSpace(pl.Name))
		if same && math.Hypot(p.X-pl.X, p.Y-pl.Y) < 25 {
			return true
		}
	}
	return false
}

// registerResidentialPlaceLocked: the home as a new residence record (saved with the rest, once).
func registerResidentialPlaceLocked(pl Place) *WRProperty {
	id := wrNewIDLocked("prop")
	district := firstNonEmpty(pl.District, districtAt(pl.X, pl.Y))
	p := &WRProperty{ID: id, Name: pl.Name, Type: "residence", Access: "private_residence", X: pl.X, Y: pl.Y, Z: pl.Z, District: district, Place: pl.Name,
		Source: "procedural", Persistent: true, CreatedAt: wrNow(), OwnershipSource: "procedural", CatalogueID: pl.CatalogueID, CatalogueFlags: pl.Flags}
	proceduralOwnerLocked(p)
	wr.Props[id] = p
	return p
}

// seedResidentialPropertiesLocked: every catalogued home not registered yet (once per catalogue revision).
// Returns how many were added.
func seedResidentialPropertiesLocked() int {
	var homes []Place
	for _, p := range places {
		if isCatalogueHome(p) {
			homes = append(homes, p)
		}
	}
	if len(homes) == 0 {
		return 0
	}
	sort.SliceStable(homes, func(i, j int) bool { return homes[i].CatalogueID < homes[j].CatalogueID })
	rev := residentialRevision(homes)
	if wr.ResidentialSeeded == rev {
		return 0
	}
	added := 0
	for _, pl := range homes {
		if residentialPropertyExistsLocked(pl) {
			continue
		}
		registerResidentialPlaceLocked(pl)
		added++
	}
	wr.ResidentialSeeded = rev
	saveWorldLocked() // one save for all of them
	if added > 0 {
		go docWrite("world", fmt.Sprintf("%d homes from the location catalogue registered (residences)", added))
	}
	return added
}
