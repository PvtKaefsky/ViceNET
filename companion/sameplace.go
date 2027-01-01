package main

// (2.4.9) One place, two names: a name and the same name with " - <its district>" after it. (2.5.0) This is now
// one of the identity system's name rules (property_identity.go: equivalentPlaceName), which matches and joins
// records by evidence and keeps them joined for good.

import (
	"strings"
)

const samePlaceM = 60.0

// placeNameSplit: "mezzasega espresso", "tequesta" for "Mezzasega Espresso - Tequesta" (sep " - ") or
// "Mezzasega Espresso, Tequesta" (sep ", ").
func placeNameSplit(s, sep string) (string, string) {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.LastIndex(s, sep); i > 0 {
		return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+len(sep):])
	}
	return s, ""
}

// samePlaceNames: one name is the other with " - <district>" or ", <district>" after it (the district the record
// is in, or one of the game's districts). Two different suffixes, or the same name twice, aren't this.
func samePlaceNames(a, b, district string) bool {
	return sameNameButDistrict(a, b, district, " - ") || sameNameButDistrict(a, b, district, ", ")
}

func sameNameButDistrict(a, b, district, sep string) bool {
	ba, sa := placeNameSplit(a, sep)
	bb, sb := placeNameSplit(b, sep)
	if ba == "" || ba != bb || (sa == "") == (sb == "") {
		return false
	}
	suf := sa + sb
	return suf == strings.ToLower(strings.TrimSpace(district)) || isDistrictName(suf)
}

func isDistrictName(s string) bool {
	if s == "" {
		return false
	}
	// (2.5.0) no loadRuntimeData() here: this runs inside it (matching its rows), and a sync.Once called from
	// inside itself never returns; main loads the runtime data before anything else asks
	for _, d := range rtDistricts {
		if strings.EqualFold(d.Name, s) {
			return true
		}
	}
	for _, p := range places {
		if strings.EqualFold(p.District, s) {
			return true
		}
	}
	return false
}

// mergeSamePlaceProps: (2.5.0) the identity system's pass (property_identity.go): how many records were made
// part of another.
func mergeSamePlaceProps() int {
	worldEnsure()
	wrMu.Lock()
	before := 0
	for _, p := range wr.Props {
		if p.AliasOf != "" {
			before++
		}
	}
	identityRegistryPassLocked()
	after := 0
	for _, p := range wr.Props {
		if p.AliasOf != "" {
			after++
		}
	}
	wrMu.Unlock()
	identityStaffPass()
	return after - before
}

func jsonHas(b, q []byte) bool { return len(b) > 0 && strings.Contains(string(b), string(q)) }

func absf(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
