package main

// (2.2.23) The mission maker and mission templates.
//
// The mission maker (dashboard, Quests > Mission maker) puts 2 or 3 of the steps the game can check (the "blocks")
// in an order; IntelEngine then writes the story around exactly those steps, for the person picked: who needs it
// and why, the people, the real places, their text. The templates are 30 ready shapes with a story seed each, for
// "IntelEngine: a job from the person above" (a random one unless one is picked). Everything else about the job
// (real places only, no companions, the trip length, the checks on the words) is the same as any IntelEngine job.

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"sync"
)

// questBlock: a step the mission maker offers, with the name it shows.
type questBlock struct {
	Type  string `json:"type"`
	Label string `json:"label"`
	Needs string `json:"needs,omitempty"` // a step that has to come before it
	Fight bool   `json:"fight,omitempty"` // people come at you
}

var questBlocks = []questBlock{
	{Type: "GoToLocation", Label: "Go to a place"},
	{Type: "VisitLocation", Label: "Visit a business"},
	{Type: "RemainInArea", Label: "Stay somewhere a while"},
	{Type: "AttendEvent", Label: "Be somewhere at a set time"},
	{Type: "MeetNPC", Label: "Meet someone"},
	{Type: "SpeakToNPC", Label: "Talk with someone"},
	{Type: "PersuadeNPC", Label: "Talk someone into something"},
	{Type: "ObtainInformation", Label: "Find something out"},
	{Type: "IntroduceNPCs", Label: "Introduce two people"},
	{Type: "MakeDecision", Label: "Make a choice and tell them"},
	{Type: "ReportBack", Label: "Report back"},
	{Type: "ReturnToNPC", Label: "Go back to someone"},
	{Type: "RecruitNPC", Label: "Get someone to come along"},
	{Type: "TransportNPC", Label: "Drive someone somewhere"},
	{Type: "EscortNPC", Label: "Escort someone safely"},
	{Type: "AcquireItem", Label: "Get something from someone"},
	{Type: "DeliverItem", Label: "Hand something over", Needs: "AcquireItem"},
	{Type: "CollectMoney", Label: "Collect money"},
	{Type: "TransferMoney", Label: "Pay someone"},
	{Type: "AcquireVehicle", Label: "Get a car"},
	{Type: "DeliverVehicle", Label: "Bring the car somewhere", Needs: "AcquireVehicle"},
	{Type: "ProtectVehicle", Label: "Get the car there in one piece", Needs: "AcquireVehicle"},
	{Type: "KeepVehicleIntact", Label: "Drive the car carefully", Needs: "AcquireVehicle"},
	{Type: "DefeatHostiles", Label: "Deal with people who come for you", Fight: true},
	{Type: "SurviveEncounter", Label: "Live through an ambush", Fight: true},
	{Type: "ProtectNPC", Label: "Keep someone alive", Fight: true},
}

func blockByType(t string) (questBlock, bool) {
	for _, b := range questBlocks {
		if b.Type == t {
			return b, true
		}
	}
	return questBlock{}, false
}

// checkBlocks: 2 or 3 known steps the game can check, each with what it needs before it.
func checkBlocks(blocks []string) error {
	if len(blocks) < 2 || len(blocks) > 3 {
		return fmt.Errorf("pick 2 or 3 parts")
	}
	for i, t := range blocks {
		b, ok := blockByType(t)
		if !ok {
			return fmt.Errorf("%q isn't a part the mission maker has", t)
		}
		if h := objHandlers[t]; h == nil || !h.supported() {
			return fmt.Errorf("%s can't be checked in the game yet", b.Label)
		}
		if b.Needs != "" {
			found := false
			for _, x := range blocks[:i] {
				if x == b.Needs {
					found = true
				}
			}
			if !found {
				nb, _ := blockByType(b.Needs)
				return fmt.Errorf("\"%s\" needs \"%s\" before it", b.Label, nb.Label)
			}
		}
	}
	return nil
}

// questTemplate: a ready shape with a story seed.
type questTemplate struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Blocks []string `json:"blocks"`
	Seed   string   `json:"seed"`
}

var questTemplates = []questTemplate{
	{"pickup_drop", "Pickup and drop", []string{"AcquireItem", "DeliverItem"}, "Something has to go from one person to another across town, and the giver can't take it themselves."},
	{"debt_collector", "Debt collector", []string{"CollectMoney", "ReportBack"}, "Someone owes the giver money and keeps dodging them; the player collects it and tells them how it went."},
	{"paid_tip", "Paid tip", []string{"TransferMoney", "ObtainInformation"}, "Someone knows something the giver needs, and they want paying before they talk."},
	{"the_ride", "The ride", []string{"TransportNPC", "ReportBack"}, "Someone the giver cares about needs a ride somewhere, and the giver wants to know they got there."},
	{"walk_them_in", "Walk them in", []string{"EscortNPC", "RemainInArea"}, "Someone has a meeting they're nervous about; the player walks them there and hangs around while it happens."},
	{"peace_talk", "Peace talk", []string{"PersuadeNPC", "ReportBack"}, "Two people fell out; the player talks one of them round on the giver's behalf."},
	{"matchmaker", "Matchmaker", []string{"IntroduceNPCs", "ReportBack"}, "Two people should know each other (business, romance, a favour) and the giver wants the player to bring them together."},
	{"word_on_the_street", "Word on the street", []string{"ObtainInformation", "ReportBack"}, "The giver heard a rumour and needs to know if it's true, from someone who'd know."},
	{"car_return", "Car return", []string{"AcquireVehicle", "DeliverVehicle"}, "A car got left somewhere (a night out, a breakdown, an argument) and needs bringing back."},
	{"handle_with_care", "Handle with care", []string{"AcquireVehicle", "ProtectVehicle"}, "A car that matters to its owner has to get somewhere without a scratch."},
	{"test_drive", "Test drive", []string{"AcquireVehicle", "KeepVehicleIntact", "DeliverVehicle"}, "Someone wants an honest opinion of a car before buying or selling it: drive it gently, then drop it off."},
	{"left_in_the_trunk", "Left in the trunk", []string{"AcquireVehicle", "AcquireItem", "DeliverItem"}, "Something important was left in someone's car; get the car, the thing in it, and hand it to whoever needs it."},
	{"stakeout", "Stakeout", []string{"GoToLocation", "RemainInArea", "ReportBack"}, "The giver wants eyes on a place for a while and to hear what the player saw."},
	{"stand_in", "Stand-in", []string{"AttendEvent", "ReportBack"}, "The giver can't make something they promised to be at; the player goes in their place."},
	{"new_blood", "New blood", []string{"SpeakToNPC", "RecruitNPC"}, "Someone could be useful; the player sizes them up in person and gets them to come along."},
	{"middleman", "Middleman", []string{"CollectMoney", "TransferMoney"}, "Money has to pass from one person to another without the two of them meeting."},
	{"cash_on_delivery", "Cash on delivery", []string{"AcquireItem", "DeliverItem", "CollectMoney"}, "A sale: pick the goods up, hand them to the buyer, collect the money."},
	{"shopping_run", "Shopping run", []string{"TransferMoney", "AcquireItem", "DeliverItem"}, "The giver wants something bought from a particular person and brought to someone."},
	{"gone_quiet", "Gone quiet", []string{"MeetNPC", "SpeakToNPC", "ReportBack"}, "Someone the giver knows has gone quiet; check on them in person and tell the giver."},
	{"pick_a_side", "Pick a side", []string{"ObtainInformation", "MakeDecision"}, "There's a dispute; the player hears one side out, then makes the call and tells the giver."},
	{"clear_them_out", "Clear them out", []string{"GoToLocation", "DefeatHostiles"}, "People are making trouble somewhere the giver cares about; the player goes and deals with them."},
	{"get_them_out", "Get them out", []string{"MeetNPC", "ProtectNPC", "EscortNPC"}, "Someone is in danger: reach them, keep them alive when trouble comes, and get them somewhere safe."},
	{"hot_package", "Hot package", []string{"AcquireItem", "SurviveEncounter", "DeliverItem"}, "Someone wants what the player is carrying; get it, live through it, and hand it over."},
	{"bring_them_in", "Bring them in", []string{"RecruitNPC", "ReturnToNPC"}, "The giver wants to see someone who won't come on their own; the player brings them along."},
	{"errand", "Errand", []string{"VisitLocation", "AcquireItem", "DeliverItem"}, "A plain errand: go to a business, get something from someone there, bring it where it's needed."},
	{"peace_offering", "Peace offering", []string{"AcquireItem", "DeliverItem", "PersuadeNPC"}, "The giver wronged someone; the player brings a peace offering and talks them round."},
	{"night_out", "Night out", []string{"TransportNPC", "RemainInArea"}, "Someone needs a ride to a night out and a bit of company once they're there."},
	{"the_witness", "The witness", []string{"ObtainInformation", "TransportNPC"}, "Someone saw something; find out what, then drive them where they need to be."},
	{"car_sale", "Car sale", []string{"AcquireVehicle", "DeliverVehicle", "CollectMoney"}, "A car is sold: get it, bring it to the buyer, collect the money."},
	{"rent_day", "Rent day", []string{"CollectMoney", "CollectMoney", "ReportBack"}, "Two people owe the giver this month; collect from both and report back."},
}

func templateByID(id string) (questTemplate, bool) {
	for _, t := range questTemplates {
		if t.ID == id {
			return t, true
		}
	}
	return questTemplate{}, false
}

var (
	tplMu     sync.Mutex
	tplRecent []string // the last templates used, so a random one isn't the same few
)

// randomTemplate: one of the templates the game can check now, not one of the last 8 used.
func randomTemplate() (questTemplate, bool) {
	tplMu.Lock()
	defer tplMu.Unlock()
	var ok []questTemplate
	for _, t := range questTemplates {
		if checkBlocks(t.Blocks) != nil {
			continue
		}
		recent := false
		for _, r := range tplRecent {
			if r == t.ID {
				recent = true
			}
		}
		if !recent {
			ok = append(ok, t)
		}
	}
	if len(ok) == 0 {
		return questTemplate{}, false
	}
	t := ok[rand.Intn(len(ok))]
	tplRecent = append(tplRecent, t.ID)
	if len(tplRecent) > 8 {
		tplRecent = tplRecent[len(tplRecent)-8:]
	}
	return t, true
}

// intelShape: the steps a job must have, in order, and what it's about.
type intelShape struct {
	Name   string
	Blocks []string
	Seed   string
	Hint   string
}

func (sh *intelShape) promptText() string {
	if sh == nil || len(sh.Blocks) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\nTHE JOB'S SHAPE (fixed, it overrides \"2 to 4 steps\" below): exactly %d steps, in this order, no more and no fewer:\n", len(sh.Blocks))
	for i, t := range sh.Blocks {
		bl, _ := blockByType(t)
		fmt.Fprintf(&b, "%d. %s (%s)\n", i+1, t, bl.Label)
	}
	if sh.Seed != "" {
		fmt.Fprintf(&b, "What it's about (shape it to who the giver is, their life and the people they know): %s\n", sh.Seed)
	}
	if sh.Hint != "" {
		fmt.Fprintf(&b, "%s's idea for it (follow it where the steps and the rules allow): %s\n", playerName(), sh.Hint)
	}
	b.WriteString("Write the story (title, why, their text, each step's description) so these steps, in this order, are the whole job and make sense one after the other.\n")
	return b.String()
}

// checkShape: the job's steps are exactly the shape's, in order (checked on the answer as written).
func (sh *intelShape) check(out string) error {
	if sh == nil || len(sh.Blocks) == 0 {
		return nil
	}
	if a, b := strings.Index(out, "{"), strings.LastIndex(out, "}"); a >= 0 && b > a {
		out = out[a : b+1]
	}
	var j struct {
		Objectives []struct {
			Type string `json:"type"`
		} `json:"objectives"`
	}
	if err := json.Unmarshal([]byte(looseJSON(out)), &j); err != nil {
		return fmt.Errorf("not valid JSON (%v)", err)
	}
	var got []string
	for _, o := range j.Objectives {
		got = append(got, o.Type)
	}
	if strings.Join(got, ",") != strings.Join(sh.Blocks, ",") {
		return fmt.Errorf("the steps must be exactly %s, in that order (you wrote %s)", strings.Join(sh.Blocks, ", "), firstNonEmpty(strings.Join(got, ", "), "none"))
	}
	return nil
}
