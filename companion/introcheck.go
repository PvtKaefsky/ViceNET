package main

import (
	"fmt"
	"strings"
)

// (2.2.62) Introductions only between people who don't know each other. Thaddeus's "political reception" had
// the player introduce Odalys to Alma: cousins, on record as family. Every IntroduceNPCs step, in a mission or a
// hangout, is checked against what ViceNet keeps: family and other bonds (either side), living together,
// working together, an acquaintance or more between them, and an organiser's thought-up contact who became the
// other one. IntelEngine is told who already knows whom, asked again when it gets it wrong, and anything that
// still slips through is fixed before the quest is made (another pair who really are strangers, or a talk with
// the second person instead).

// knowEachOther: a and b (ViceNet IDs or keys) already know each other, and how.
func knowEachOther(a, b string) (bool, string) {
	// (2.5.4) a business's owner or manager and its landlord's owners (and co-owners, an investor's officials)
	// know each other, characters yet or not
	if ok, why := commercialAcquainted(a, b); ok {
		return true, why
	}
	ka, kb := questActorKey(a), questActorKey(b)
	if ka == "" || kb == "" || ka == kb || ka == "player" || kb == "player" {
		return false, ""
	}
	kind, label := "", ""
	for _, x := range append(bondsOf(ka), bondsOf(kb)...) {
		if (x.A == ka && x.B == kb) || (x.A == kb && x.B == ka) {
			kind = firstNonEmpty(kind, x.Kind)
			label = firstNonEmpty(label, strings.TrimPrefix(x.Label, "your "))
		}
	}
	if kind != "" { // the label from whichever side has it ("cousin" over "family")
		return true, firstNonEmpty(label, kind)
	}
	if h := householdOf(ka); h != nil && indexOf(h.Members, kb) >= 0 {
		return true, "they live together"
	}
	if coworkers(ka, kb) {
		return true, "they work together"
	}
	if knowThroughOrg(ka, kb) { // (2.2.65)
		return true, "they know each other through their organization"
	}
	r := getRelation(ka, kb)
	if r.Contact || r.Interactions > 0 || r.Familiarity > 0 || r.KnowsName[ka] || r.KnowsName[kb] {
		return true, "an existing contact, meeting or name record"
	}
	na, _ := personaByKey(ka)
	nb, _ := personaByKey(kb)
	if indexOf(na.Numbers, kb) >= 0 || indexOf(nb.Numbers, ka) >= 0 ||
		nb.VNID != "" && indexOf(na.Numbers, nb.VNID) >= 0 ||
		na.VNID != "" && indexOf(nb.Numbers, na.VNID) >= 0 {
		return true, "an existing phone contact"
	}
	for _, pair := range [][2]NPC{{na, nb}, {nb, na}} {
		if pair[1].VNID == "" {
			continue
		}
		for _, v := range vipContactsOf(pair[0]) {
			if vipVN(v.ActorID) == pair[1].VNID {
				return true, "an existing World contact"
			}
		}
	}
	gcMu.Lock()
	gcLoadLocked()
	defer gcMu.Unlock()
	for _, c := range gcList {
		if (c.Organizer == ka && nb.VNID != "" && c.VNID == nb.VNID) || (c.Organizer == kb && na.VNID != "" && c.VNID == na.VNID) {
			return true, firstNonEmpty(c.Relation, c.Kind)
		}
	}
	return false, ""
}

// introAcquaintedErr: the first introduction between people who already know each other, as an error for
// IntelEngine to fix.
func introAcquaintedErr(q *Quest) error {
	for i, o := range q.Objectives {
		if o == nil {
			continue
		}
		if o.Type == "MeetNPC" && pStr(o, "purpose") != "rendezvous" {
			if n, ok := apiPerson(pStr(o, "actorId")); ok && playerHasMet(n) {
				return fmt.Errorf("step %d is a first meeting, but %s and the player already have a record. Use an unfamiliar person or an explicit rendezvous with the existing contact", i+1, n.Name)
			}
		}
		if o.Type != "IntroduceNPCs" {
			continue
		}
		a, b := pStr(o, "actorId"), pStr(o, "otherId")
		if ok, why := knowEachOther(a, b); ok {
			return fmt.Errorf("step %d introduces %s to %s, but they already know each other (%s): introduce two people who have never met", i+1, apiName(a), apiName(b), why)
		}
	}
	return nil
}

func apiName(id string) string {
	if n, ok := apiPerson(id); ok && n.Name != "" {
		return n.Name
	}
	return id
}

// Preserve venue text: location inference runs after introduction repair.
func rendezvousDescription(text, fallback string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(strings.ToLower(text), "meet ") {
		return "Join " + text[len("meet "):]
	}
	return firstNonEmpty(text, fallback)
}

// repairIntroductions: an introduction between people who know each other becomes one between two of the
// quest's people who don't (keeping the first person when it can), or else a talk with the second person.
// Returns what it changed (for the log).
func repairIntroductions(q *Quest) []string {
	var changed []string
	for _, o := range q.Objectives {
		if o == nil {
			continue
		}
		if o.Type == "MeetGroup" && (q.Hangout == nil || !q.Hangout.GroupIntroduction) {
			for _, id := range pStrs(o, "participantIds") {
				if n, ok := apiPerson(id); ok && playerHasMet(n) {
					o.Description = rendezvousDescription(o.Description, "Join the group at the agreed spot.")
					break
				}
			}
		}
		if o.Type == "MeetNPC" && pStr(o, "purpose") != "rendezvous" {
			if n, ok := apiPerson(pStr(o, "actorId")); ok && playerHasMet(n) {
				o.Params["purpose"] = "rendezvous"
				o.Description = rendezvousDescription(o.Description, "Join "+n.Name+" at the agreed spot.")
				changed = append(changed, n.Name+": a rendezvous with an existing contact")
			}
		}
		if o.Type != "IntroduceNPCs" {
			continue
		}
		a, b := pStr(o, "actorId"), pStr(o, "otherId")
		ok, why := knowEachOther(a, b)
		if !ok {
			continue
		}
		var cands []string
		for _, id := range append(append([]string{a, b, q.GiverID}, stepParticipantIDs(q)...), q.NewPeople...) {
			if strings.HasPrefix(id, "vn-") && indexOf(cands, id) < 0 {
				if _, err := questActor(id); err == nil {
					cands = append(cands, id)
				}
			}
		}
		na, nb := "", ""
	pick:
		for _, x := range cands {
			for _, y := range cands {
				if x == y || (x == a && y == b) || (x == b && y == a) {
					continue
				}
				if k, _ := knowEachOther(x, y); !k {
					na, nb = x, y
					if x == a || x == b {
						break pick // keeps one of the two the step named
					}
				}
			}
		}
		was := fmt.Sprintf("%s and %s (%s)", apiName(a), apiName(b), why)
		if na != "" {
			o.Params["actorId"], o.Params["otherId"] = na, nb
			o.Description = "Introduce " + apiName(na) + " to " + apiName(nb) + "."
			changed = append(changed, was+": introduces "+apiName(na)+" and "+apiName(nb)+" instead")
			continue
		}
		o.Type = "SpeakToNPC"
		o.Params["actorId"] = b
		delete(o.Params, "otherId")
		o.Description = "Talk with " + apiName(b) + "."
		changed = append(changed, was+": a talk with "+apiName(b)+" instead (nobody there is a stranger to anyone)")
	}
	return changed
}

// knownPairsText: for a prompt: who among these people already know each other (never introduced).
func knownPairsText(ids []string) string {
	var pairs []string
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			if ok, why := knowEachOther(ids[i], ids[j]); ok {
				pairs = append(pairs, fmt.Sprintf("%s & %s (%s)", apiName(ids[i]), apiName(ids[j]), why))
			}
		}
	}
	if len(pairs) == 0 {
		return ""
	}
	if len(pairs) > 20 {
		pairs = pairs[:20]
	}
	return "- ALREADY KNOW EACH OTHER (never introduce these two to each other: IntroduceNPCs is only for two people who have never met): " + strings.Join(pairs, "; ") + ".\n"
}

// hangoutVIPKind (2.2.62): the kind of people in power a template is with ("" = not one of those).
func hangoutVIPKind(tpl string) string {
	switch tpl {
	case "political_reception":
		return "official"
	case "property_owner_gathering":
		return "owner"
	}
	return ""
}

// hangoutVIPs: the organiser's people in power of that kind (any kind when none of it).
func hangoutVIPs(g NPC, kind string) []vipContact {
	var out []vipContact
	all := vipContactsOf(g)
	for _, v := range all {
		if v.Kind == kind {
			out = append(out, v)
		}
	}
	return out
}

// vipVN: the ViceNet ID a World Registry person was made into ("" = not made yet).
func vipVN(actorID string) string {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	if wr.Actors[actorID] == nil {
		return ""
	}
	var e WRActor
	effectiveLocked("actor", actorID, &e)
	return e.ResolvedVN
}

// hangoutVIPsIn: which of the organiser's people in power (of the template's kind) the quest has.
func hangoutVIPsIn(q *Quest, g NPC, tpl string) (have int, list []vipContact) {
	kind := hangoutVIPKind(tpl)
	if kind == "" {
		return 0, nil
	}
	list = hangoutVIPs(g, kind)
	in := map[string]bool{}
	for _, id := range stepParticipantIDs(q) {
		in[id] = true
	}
	for _, v := range list {
		if vn := vipVN(v.ActorID); vn != "" && in[vn] {
			have++
		}
	}
	return have, list
}

// hangoutPeopleCheck (2.2.62): for IntelEngine to fix: an introduction of people who know each other, and a
// political reception / owners' gathering without the organiser's own people in power.
func hangoutPeopleCheck(q *Quest, g NPC, p *hangoutPlan) error {
	if have, list := hangoutVIPsIn(q, g, p.Template); len(list) > 0 && have == 0 {
		var names []string
		for _, v := range list {
			names = append(names, fmt.Sprintf("%s (rec:%s)", v.Name, v.ActorID))
		}
		return fmt.Errorf("this is a %s with the people in power %s knows, and none of them is in it: put at least one of %s in the MeetGroup and SpendTimeTogether participantIds, and make the title and offer say what it is", strings.ReplaceAll(p.Template, "_", " "), g.Name, strings.Join(names, ", "))
	}
	return introAcquaintedErr(q)
}

// hangoutPeopleFix: the same, fixed in place on the last try: the people in power (up to two) added to the
// meeting and the time together, then the introductions put right.
func hangoutPeopleFix(q *Quest, g NPC, p *hangoutPlan) {
	if have, list := hangoutVIPsIn(q, g, p.Template); len(list) > 0 && have == 0 {
		var add []string
		for _, v := range list {
			if len(add) >= 2 {
				break
			}
			if vn, err := wrResolveActor(v.ActorID, "the hangout "+q.Title); err == nil && vn != "" {
				add = append(add, vn)
			}
		}
		for _, o := range q.Objectives {
			if o == nil || (o.Type != "MeetGroup" && o.Type != "SpendTimeTogether") {
				continue
			}
			cur := pStrs(o, "participantIds")
			var l []any
			for _, x := range uniqStrings(append(cur, add...)) {
				l = append(l, x)
			}
			o.Params["participantIds"] = l
		}
		if q.Hangout != nil {
			for _, vn := range add {
				if n, ok := apiPerson(vn); ok && n.Key != "" && indexOf(q.Hangout.Participants, n.Key) < 0 {
					q.Hangout.Participants = append(q.Hangout.Participants, n.Key)
					q.Hangout.Names[n.Key] = n.Name
				}
			}
		}
		if p.Template == "political_reception" && len(add) > 0 {
			for _, o := range q.Objectives {
				if o != nil && o.Type == "IntroduceNPCs" {
					o.Params["actorId"] = add[0] // one of them, introduced to someone (put right below if they know each other)
				}
			}
		}
		docWrite("quests", fmt.Sprintf("hangout %s: brought in %d of %s's people in power (IntelEngine left them out)", q.Title, len(add), g.Name))
	}
	for _, ch := range repairIntroductions(q) {
		docWrite("quests", "introduction fixed in "+q.Title+": "+ch)
	}
}
