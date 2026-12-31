package main

import (
	"fmt"
	"strings"
)

// bizRegistryNote (2.5.9): a few real names from the World Registry around a business, for IntelEngine's business
// visit: the businesses close by (with whoever owns them) and the gangs with turf there. At most 6 short lines
// (about 100 tokens), and only "may": the visit can come from one of them (a rival business's people, a gang's
// crew, sent by a real owner, named) or be something else.
func bizRegistryNote(x, y float64, place string) string {
	if !C().WorldRegistry || (x == 0 && y == 0) {
		return ""
	}
	ctx := wrContext(x, y, "", 700)
	var lines []string
	if l, ok := ctx["territories"].([]map[string]any); ok {
		seen := map[string]bool{}
		for _, t := range l {
			name, _ := t["name"].(string)
			if name == "" || seen[name] || len(seen) >= 2 {
				continue
			}
			seen[name] = true
			lines = append(lines, "- "+name+" (a gang with turf here)")
		}
	}
	if l, ok := ctx["relevantPropertyOwners"].([]map[string]any); ok {
		n := 0
		for _, p := range l {
			if n >= 4 {
				break
			}
			bl, _ := p["businesses"].([]map[string]any)
			for _, b := range bl {
				name, _ := b["name"].(string)
				if mine, _ := b["playerOwned"].(bool); mine || name == "" || strings.EqualFold(name, place) || n >= 4 {
					continue
				}
				owner := ""
				if id, _ := b["ownerId"].(string); id != "" {
					if o, ok := wrPerson(id); ok && o.Name != "" {
						owner = ", owned by " + o.Name
					}
				}
				lines = append(lines, fmt.Sprintf("- %s (a business %.0f m away%s)", name, p["distanceM"], owner))
				n++
			}
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "\nReal people and groups around here (the World Registry). The visitors MAY come from one of them or be sent by its owner, named exactly as here, when it fits; otherwise make up your own:\n" + strings.Join(lines, "\n") + "\n"
}
