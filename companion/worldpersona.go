package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// (2.2.64) A World Registry person made into a full character keeps who the registry says they are. Hana Tanaka,
// State Representative, came out "a senior broker at Catalyst Realty" who shares a surname with the senator; Yaneisy
// Soto, Deputy Mayor, came out in private equity. Their ped model's job ("corporate professional") overwrote the
// office, and the profile writer was never told it. Now:
//   - the profile and the quick sketch are written with their office, organization and party as fixed facts
//   - their occupation is their office's title, whatever the writer or the model's job says
//   - people in the registry who share their last name are named, as not them and not family unless on record
//   - characters already made wrong are put right once (occupation now, profile rewritten in the background)

const wrPersonaPrefix = "from the world registry ("

func isWorldPersona(n *NPC) bool {
	return n != nil && strings.HasPrefix(n.PersistReason, wrPersonaPrefix)
}

type wrPersonaFacts struct {
	ActorID, Title, Text string
}

// worldPersonaFacts: the fixed facts for the registry person this character is ("" Title = not one).
func worldPersonaFacts(vn string) wrPersonaFacts {
	vn = strings.TrimPrefix(vn, "vn:")
	if vn == "" {
		return wrPersonaFacts{}
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	var id string
	var e WRActor
	for aid, a := range wr.Actors {
		if a != nil && a.ResolvedVN == vn {
			id = aid
			effectiveLocked("actor", aid, &e)
			break
		}
	}
	if id == "" {
		return wrPersonaFacts{}
	}
	title, org, party, juris := "", "", "", ""
	if of := wr.Offices[e.OfficeID]; of != nil && of.HolderID == id {
		title, juris = of.Title, of.Jurisdiction
	}
	for _, of := range wr.Offices {
		if title == "" && of != nil && of.HolderID == id {
			title, juris = of.Title, of.Jurisdiction
		}
	}
	if o := wr.Orgs[e.OrgID]; o != nil {
		org = o.Name
	}
	var roles []string
	for _, af := range wr.Affils {
		if af == nil || af.ActorID != id || af.Ended != "" {
			continue
		}
		if o := wr.Orgs[af.OrgID]; o != nil {
			if af.Kind == "party" {
				party = o.Name
			} else if o.Name != org {
				roles = append(roles, strings.TrimSpace(firstNonEmpty(af.Role, af.Kind)+" of "+o.Name))
			}
		}
	}
	occ := firstNonEmpty(title, e.Occupation)
	var b strings.Builder
	fmt.Fprintf(&b, "FIXED FACTS (from the world's records: never change or contradict them): %s is %s", e.Name(), occ)
	if org != "" && !strings.Contains(strings.ToLower(occ), strings.ToLower(org)) {
		fmt.Fprintf(&b, " (%s)", org)
	}
	if juris != "" && !strings.Contains(occ, juris) {
		fmt.Fprintf(&b, ", for %s", juris)
	}
	b.WriteString(".")
	if party != "" {
		fmt.Fprintf(&b, " Party: %s.", party)
	}
	if len(roles) > 0 {
		fmt.Fprintf(&b, " Also: %s.", strings.Join(roles, "; "))
	}
	// (2.5.4) what they own and run, from the records (separate facts from any office or job)
	cx := commercialIndexLocked()
	var stakes []string
	for _, org := range cx.Owns[commercialCanonLocked(id)] {
		for _, x := range cx.OrgOwners[org] {
			if sameCommercialActorLocked(x.ActorID, id) {
				stakes = append(stakes, orgNameLocked(org)+" ("+bpsWords(x)+")")
			}
		}
	}
	if len(stakes) > 0 {
		fmt.Fprintf(&b, " They own part of %d compan%s: %s.", len(stakes), map[bool]string{true: "y", false: "ies"}[len(stakes) == 1], strings.Join(stakes, ", "))
	}
	var runs []string
	for _, r := range businessRolesOfActorLocked(id, map[string]bool{}) {
		runs = append(runs, map[string]string{"owner": "owns ", "manager": "manages "}[r.Role]+r.Business.Name)
		if l := businessLandlordContactsLocked(r.Business.ID); len(l) > 0 && wr.Orgs[l[0].OrganizationID] != nil {
			var names []string
			for _, x := range l {
				if !sameCommercialActorLocked(x.ActorID, id) {
					names = append(names, x.Name)
				}
			}
			if len(names) > 0 {
				runs[len(runs)-1] += " (and knows the owners of its building, " + orgNameLocked(l[0].OrganizationID) + ": " + joinAnd(names) + ")"
			}
		}
	}
	if len(runs) > 0 {
		fmt.Fprintf(&b, " Business: %s.", strings.Join(runs, "; "))
	}
	fmt.Fprintf(&b, " Their occupation is exactly \"%s\", and their whole profile (background, skills, relationships, aspirations, speech) is that of someone who holds it; they never say or think they're anything else.", occ)
	// same last name in the records: other people, not them
	var same []string
	if e.Last != "" {
		for aid, a := range wr.Actors {
			if aid == id || a == nil || !strings.EqualFold(a.Last, e.Last) {
				continue
			}
			var o WRActor
			effectiveLocked("actor", aid, &o)
			t := o.Occupation
			for _, of := range wr.Offices {
				if of != nil && of.HolderID == aid {
					t = of.Title
				}
			}
			same = append(same, fmt.Sprintf("%s (%s)", o.Name(), firstNonEmpty(t, "someone else")))
		}
	}
	if len(same) > 0 {
		sort.Strings(same)
		fmt.Fprintf(&b, " Others in the records with the same last name, who are NOT them and not family unless that's on record: %s.", strings.Join(same, "; "))
	}
	return wrPersonaFacts{ActorID: id, Title: occ, Text: b.String()}
}

// worldPersonaFixLoop: characters made from the registry before this put right once: their occupation now, and
// their profile rewritten when it doesn't say who they are.
func worldPersonaFixLoop() {
	time.Sleep(45 * time.Second)
	for _, n := range allNPCs() {
		nn := n
		if !isWorldPersona(&nn) || n.VNID == "" || n.Deceased {
			continue
		}
		f := worldPersonaFacts(n.VNID)
		if f.Title == "" {
			continue
		}
		fixed := false
		withNPC(n.Key, func(x *NPC) {
			if x.Occupation != f.Title {
				x.Occupation, fixed = f.Title, true
			}
			if x.Quick != nil && x.Quick.Occupation != f.Title {
				x.Quick.Occupation, fixed = f.Title, true
			}
			if x.Bio != nil && x.Bio.Occupation != f.Title {
				x.Bio.Occupation, fixed = f.Title, true
			}
		})
		bad := n.Bio != nil && !bioSaysTitle(n.Bio, f.Title)
		if fixed || bad {
			docWrite("world", fmt.Sprintf("%s is %s (world registry): occupation put right%s", n.Name, f.Title, map[bool]string{true: "; profile being rewritten", false: ""}[bad]))
		}
		if bad && C().AutoBios { // (2.5.5) the profile is rewritten only when automatic bios are on
			addMemory(n.Key, "You are "+f.Title+": that's who you are and always have been, whatever you may have said before.")
			waitPlayerFirst(30 * time.Second)
			if _, err := generateBio(n.Key, ""); err != nil {
				logf("bio for %s: %v", n.Name, err)
			}
		}
	}
	go saveNPCStore()
}

// bioSaysTitle: the profile mentions their office (its main words).
func bioSaysTitle(b *Bio, title string) bool {
	txt := strings.ToLower(b.Summary + " " + b.Background)
	main := strings.ToLower(strings.TrimSpace(strings.SplitN(title, ",", 2)[0]))
	return main != "" && strings.Contains(txt, main)
}
