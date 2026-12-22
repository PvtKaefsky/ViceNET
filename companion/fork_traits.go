package main

// trtKeepMoved puts each trait the player moved since before into vals, and reports whether there was one.
func trtKeepMoved(vals, before map[string]int, now *NPC) bool {
	kept := false
	if now.TraitsByHand {
		for k, v := range now.TraitVals {
			if v != before[k] {
				vals[k], kept = v, true
			}
		}
	}
	return kept
}
