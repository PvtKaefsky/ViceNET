package main

// (2.4.2) The justice system in the World Registry: the courts and the prosecutors, with their people.
//
//   - Leonida Judiciary: the Chief Justice and two Justices of the Leonida Supreme Court.
//   - Each county (Vice-Dale, Kelly, Lummox, Mariana, Leonard: the game's counties) has a Circuit Court (a Chief
//     Judge and two District Judges, a court clerk, bailiffs and a court reporter) and a District Attorney's Office
//     (the elected District Attorney, a Chief Assistant District Attorney, a Chief of Investigations, and its
//     people: assistant district attorneys who prosecute the cases, investigators, a victim advocate, a paralegal).
//   - The United States District Court for Leonida: two United States District Judges.
//
// Judges and district attorneys have pull with the police and are held in the highest regard by them (policesway.go,
// fame.go). Added to a save that doesn't have them, nothing there touched; fictional names, one person per job.

import "strings"

var justiceCounties = []string{"Vice-Dale County", "Kelly County", "Lummox County", "Mariana County", "Leonard County"}

func countySlug(c string) string {
	return strings.NewReplacer(" county", "", "-", "_", " ", "_").Replace(strings.ToLower(c))
}

type staffSeed struct {
	role, occupation, wealth string
	n                        int
}

// seedJusticeLocked: the courts and the DA's offices, when missing. Returns whether anything was added.
func seedJusticeLocked() bool {
	added := false
	org := func(id, name, parent, juris, desc string) *WROrg {
		if wr.Orgs[id] == nil {
			if parent != "" && wr.Orgs[parent] == nil {
				parent = ""
			}
			wr.Orgs[id] = &WROrg{ID: id, Name: name, Type: "government_department", ParentID: parent, Jurisdiction: juris, WealthTier: "institutional",
				Source: "core", Roles: map[string]string{}, Publicly: true, LeaderSource: "core", Description: desc}
			added = true
		}
		o := wr.Orgs[id]
		if o.Roles == nil {
			o.Roles = map[string]string{}
		}
		return o
	}
	office := func(s officeSeed, prop string, leads *WROrg) {
		if wr.Offices[s.id] == nil {
			o := &WROffice{ID: s.id, Title: s.title, OrgID: s.org, Jurisdiction: s.juris, Seat: s.seat, Occupation: s.occupation, Kind: s.kind,
				VehicleProfile: s.veh, SecurityProfile: s.sec, Unique: true, Party: s.party, Public: s.public, PropertyID: prop}
			wr.Offices[s.id] = o
			a := newLazyActorLocked("office:"+s.id, s.occupation, s.org, s.id, officeWealth(o))
			o.HolderID = a.ID
			if s.party {
				if p := partyFor("office:" + s.id); p != "" {
					wr.Affils["aff_"+a.ID+"_party"] = &WRAffiliation{ID: "aff_" + a.ID + "_party", ActorID: a.ID, OrgID: p, Kind: "party", Role: "member", Since: wrNow(), Source: "procedural"}
				}
			}
			wr.Affils["aff_"+a.ID+"_emp"] = &WRAffiliation{ID: "aff_" + a.ID + "_emp", ActorID: a.ID, OrgID: s.org, Kind: "employer", Role: s.title, Since: wrNow(), Source: "procedural"}
			if g := wr.Orgs[s.org]; g != nil {
				g.Roles[a.ID] = strings.ToLower(s.occupation)
			}
			added = true
		}
		if of := wr.Offices[s.id]; leads != nil && leads.LeaderID == "" && of.HolderID != "" {
			leads.LeaderID, leads.LeaderSource = of.HolderID, "procedural"
			added = true
		}
	}
	staff := func(g *WROrg, seeds []staffSeed) {
		have := map[string]int{}
		for _, af := range wr.Affils {
			if af.OrgID == g.ID && af.Kind == "employer" && af.Ended == "" {
				have[af.Role]++
			}
		}
		for _, st := range seeds {
			for i := have[st.role]; i < st.n; i++ {
				a := newLazyActorLocked(g.ID+":"+st.role+":"+string(rune('a'+i)), st.occupation, g.ID, "", st.wealth)
				wr.Affils["aff_"+a.ID+"_emp"] = &WRAffiliation{ID: "aff_" + a.ID + "_emp", ActorID: a.ID, OrgID: g.ID, Kind: "employer", Role: st.role, Since: wrNow(), Source: "procedural"}
				g.Roles[a.ID] = st.role
				added = true
			}
		}
	}
	courtIn := func(federal bool, county string) string { // a courthouse in the registry for it, when there is one
		for id, p := range wr.Props {
			if p.Type != "courthouse" {
				continue
			}
			fed := strings.Contains(strings.ToLower(p.Name), "united states") || strings.Contains(strings.ToLower(p.Name), "federal")
			if fed == federal && (federal || county == "" || strings.Contains(p.District+" "+p.Name, strings.TrimSuffix(county, " County"))) {
				return id
			}
		}
		return ""
	}
	anyCourt := courtIn(false, "")

	// the state's highest court
	jud := org("judiciary_leonida", "Leonida Judiciary", "gov_leonida", "Leonida", "the state's courts: the Leonida Supreme Court and the county circuit courts")
	office(officeSeed{"office_leonida_chief_justice", "Chief Justice, Leonida Supreme Court", jud.ID, "Leonida", "", "Chief Justice", "judicial", "government_executive", "standard", false, true}, anyCourt, jud)
	for i, seat := range []string{"1", "2"} {
		office(officeSeed{"office_leonida_justice_" + seat, "Justice, Leonida Supreme Court (seat " + seat + ")", jud.ID, "Leonida", "seat " + seat, "Supreme Court Justice", "judicial", "government_standard", "", false, i == 0}, anyCourt, nil)
	}
	for _, c := range justiceCounties {
		sl := countySlug(c)
		court := courtIn(false, c)
		if court == "" {
			court = anyCourt
		}
		short := strings.TrimSuffix(c, " County")
		cc := org("court_"+sl, c+" Circuit Court", jud.ID, c, "the county's court: its judges hear the criminal and civil cases of "+c)
		office(officeSeed{"office_" + sl + "_chief_judge", "Chief Judge, " + c + " Circuit Court", cc.ID, c, "", "Chief Judge", "judicial", "government_standard", "", false, true}, court, cc)
		for _, seat := range []string{"1", "2"} {
			office(officeSeed{"office_" + sl + "_judge_" + seat, "District Judge, " + c + " (seat " + seat + ")", cc.ID, c, "seat " + seat, "District Judge", "judicial", "government_standard", "", false, true}, court, nil)
		}
		staff(cc, []staffSeed{{"court clerk", "Clerk of Court", "middle", 1}, {"bailiff", "Bailiff", "working", 2}, {"court reporter", "Court Reporter", "middle", 1}})

		da := org("da_"+sl, c+" District Attorney's Office", "gov_leonida", c, "the prosecutors of "+c+": they decide which cases go to court, bring the charges and try them (the District Attorney leads it)")
		office(officeSeed{"office_" + sl + "_da", "District Attorney, " + c, da.ID, c, "", "District Attorney", "elected", "government_standard", "standard", true, true}, court, da)
		office(officeSeed{"office_" + sl + "_chief_ada", "Chief Assistant District Attorney, " + c, da.ID, c, "", "Chief Assistant District Attorney", "administration", "government_standard", "", false, false}, court, nil)
		office(officeSeed{"office_" + sl + "_da_investigations", "Chief of Investigations, " + short + " District Attorney's Office", da.ID, c, "", "Chief Investigator", "administration", "government_standard", "", false, false}, court, nil)
		n := 2
		if c == "Vice-Dale County" {
			n = 4 // the city's office: the most cases
		}
		staff(da, []staffSeed{{"prosecutor", "Assistant District Attorney (prosecutor)", "upper", n}, {"investigator", "District Attorney's Investigator", "middle", 2},
			{"victim advocate", "Victim Advocate", "middle", 1}, {"paralegal", "Paralegal", "working", 1}})
	}
	// the federal court
	fc := org("us_district_court_leonida", "United States District Court for Leonida", "gov_us_federal", "Leonida", "the federal trial court for Leonida")
	for i, seat := range []string{"1", "2"} {
		var leads *WROrg
		if i == 0 {
			leads = fc
		}
		office(officeSeed{"office_us_district_judge_" + seat, "United States District Judge for Leonida (seat " + seat + ")", fc.ID, "Leonida", "seat " + seat, "United States District Judge", "judicial", "government_standard", "", false, i == 0}, courtIn(true, ""), leads)
	}
	staff(fc, []staffSeed{{"clerk", "Clerk of the Court", "middle", 1}, {"court security officer", "Court Security Officer", "working", 1}})
	return added
}

// judicialTitle: a judge, a justice, or a (chief assistant) district attorney: the police revere them.
func judicialTitle(t string) bool {
	l := strings.ToLower(t)
	return strings.Contains(l, "judge") || strings.Contains(l, "justice") || strings.Contains(l, "district attorney") && !strings.HasPrefix(l, "assistant district attorney")
}
