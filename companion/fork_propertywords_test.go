package main

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func propertyWordsStart(t *testing.T, designations ...string) []string {
	t.Helper()
	withLanguage(t, "ru", map[string]string{nameFormKey + "Jason": "Джейсон"})
	updateConfig(func(c *Config) { c.PlayerName = "Jason" })
	purchaseAskOwnPeople(t)
	worldTestReset(t)
	loadStaff()
	before := currentWorld()
	t.Cleanup(func() { setWorld(before) })
	setWorld(snap())
	var names []string
	for i, d := range designations {
		name := "Keyword Test Site " + string(rune('A'+i))
		propertyWordsOwned(t, name, 7100+100*float64(i), 7100, d)
		names = append(names, name)
	}
	return names
}

func propertyWordsOwned(t *testing.T, name string, x, y float64, designation string) WRProperty {
	t.Helper()
	p, ok := propertyAt(x, y, name, 40)
	if !ok {
		t.Fatalf("no property %s", name)
	}
	if _, err := setBuildingOwner(p.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	if designation != "" {
		if _, err := wrSetOverride("dashboard", "property", p.ID, map[string]any{"designation": designation}, 100, true); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func propertyWordsMeeting(t *testing.T, guest NPC, place string) string {
	t.Helper()
	phoneMu.Lock()
	old := phoneData.Meetings
	phoneData.Meetings = nil
	phoneMu.Unlock()
	defer func() {
		phoneMu.Lock()
		phoneData.Meetings = old
		phoneMu.Unlock()
	}()
	if _, err := arrangeMeeting(guest, place, "", ""); err != nil {
		return err.Error()
	}
	if m := pendingMeeting(guest.Key); m != nil {
		return m.Place
	}
	return ""
}

func Test_TALK_58_OwnPlaceByRussianWords(t *testing.T) {
	names := propertyWordsStart(t, "Private Office", "Private Residence", "Private Residence", "Warehouse", "Corporate Headquarters", "Crew Headquarters", "Entertainment Venue")
	guest := biz236People(t, 'k', "Gus Guest")[0]
	crew, _, ok := playerPropertyPlace("my crew headquarters", true)
	if !ok {
		t.Fatal("no crew headquarters by the English words")
	}
	for said, want := range map[string]string{"мой офис": names[0], "мой склад": names[3], "мой штаб банды": crew.Name, "мой другой дом": names[2], "моя другая недвижимость": names[1]} {
		if got := propertyWordsMeeting(t, guest, said); got != want {
			t.Errorf("%q: the meeting is at %q, want %q", said, got, want)
		}
	}
	for said, want := range map[string]string{"твой офис": names[0], "ваш клуб": names[6], "офис Джейсона": names[0]} {
		if got, ok := resolvePlace(said, ""); !ok || got.Name != want {
			t.Errorf("%q finds %q, want %q", said, got.Name, want)
		}
	}
	for _, said := range []string{"мой офис", "мой друг", "твой дом на пляже"} {
		if got, _ := resolvePlace(said, ""); slices.Contains(names, got.Name) {
			t.Errorf("%q finds the player's %q", said, got.Name)
		}
	}
	for said, want := range map[string]string{
		"Моём офисе": "my office", "вашему офису": "your office", "твоя квартира": "your house", "мой особняк": "my house", "моей вилле": "my house",
		"моей резиденцией": "my house", "мои дома": "my house", "вашем гараже": "your warehouse", "моём штабе": "my headquarters", "моей штаб-квартиры": "my headquarters",
		"моё убежище": "my crew headquarters", "твоём баре": "your club", "моё другое здание": "my other property", "ваши помещения": "your property",
		"твоей собственности": "your property", "дом Джейсона": "your house",
		"мой друг": "мой друг", "дом": "дом", "другой дом": "другой дом", "мой": "мой", "my office": "my office",
	} {
		if got := ownPlaceWords(said); got != want {
			t.Errorf("%q reads %q, want %q", said, got, want)
		}
	}
}

func Test_TALK_59_OwnPlaceByItsRussianName(t *testing.T) {
	propertyWordsStart(t)
	guest := biz236People(t, 'k', "Gus Guest")[0]
	for i, c := range [][2]string{{"Mezzasega Espresso - Tequesta", "Mezzasega Espresso – Текеста"}, {"482 NW 10th Ave", "482 Северо-Западная 10-я авеню"}} {
		at := Place{X: 7100, Y: 7100}
		if i == 0 {
			at, _ = placePoint(c[:1])
		}
		p := propertyWordsOwned(t, c[0], at.X, at.Y, "")
		if got := placesShown(c[0]); got != c[1] {
			t.Fatalf("%q shows as %q", c[0], got)
		}
		for _, said := range []string{c[1], c[0]} {
			if got := propertyWordsMeeting(t, guest, said); got != c[0] {
				t.Errorf("%q: the meeting is at %q", said, got)
			}
			if got, ok := resolvePlace(said, ""); !ok || got.X != p.X || got.Y != p.Y {
				t.Errorf("%q finds %+v, want the place at %v", said, got, p.X)
			}
		}
	}
	if got := ownPlaceName("Mezzasega Espresso – Капри"); got != "Mezzasega Espresso – Капри" {
		t.Errorf("a place of nobody's turned into %q", got)
	}
}

var propertyJobTemplates = map[string]string{
	"overdue_rent": "demand payment|accept a partial payment|give an extension|forgive it", "rental_extension": "give the extension|refuse",
	"tenant_dispute": "side with them|side with the other occupant|stay out of it", "lease_renewal": "renew at the same rent|renew at a higher rent|don't renew",
	"tenant_departure": "let them go|ask them to stay", "commercial_expansion": "lease it to them|not interested", "prospective_tenant": "rent it to them|not interested",
	"property_acquisition_opportunity": "interested|not interested|another meeting", "retirement_sale": "interested|not interested|another meeting",
	"commercial_property_viewing": "interested|not interested|another meeting", "property_portfolio_expansion": "interested|not interested",
	"unsolicited_purchase_offer": "sell at the offer|not selling", "investment_opportunity": "in|out",
}

func propertyWordsJob(giver NPC, template string, options ...string) *Quest {
	given := []any{}
	for _, o := range options {
		given = append(given, o)
	}
	return &Quest{Title: "Разговор об аренде", TemplateID: template, GiverID: giver.VNID,
		Objectives: []*QuestObjective{{ID: "o1", Type: "MakeDecision", Params: map[string]any{"options": given}}}}
}

func Test_TALK_61_OptionsStayInEnglish(t *testing.T) {
	giver := questTextCast(t, "ru")
	drop := func(q Quest) { questMu.Lock(); delete(questByID, q.ID); questMu.Unlock() }
	for template, list := range propertyJobTemplates {
		exact := strings.Split(list, "|")
		want := "objective o1: its options stay in English, exactly: " + strings.Join(exact, ", ")
		var russian []string
		for _, o := range exact {
			russian = append(russian, landlordOptionsRu[o])
		}
		for _, wrong := range [][]string{russian, exact[1:], append(slices.Clone(exact[1:]), exact[1])} {
			if _, err := createQuest(propertyWordsJob(giver, template, wrong...), "test"); err == nil || err.Error() != want {
				t.Errorf("%s with %q: %v, want %s", template, wrong, err, want)
			}
		}
		given, turned := []string{}, slices.Clone(exact)
		slices.Reverse(turned)
		for _, o := range turned {
			given = append(given, strings.ReplaceAll(strings.ToUpper(o), "'", "’"))
		}
		q := propertyWordsJob(giver, template, given...)
		q.Objectives = append(q.Objectives, &QuestObjective{ID: "o2", Type: "ReportBack"})
		q.Objectives[0].OnDecision = map[string]string{strings.ToUpper(turned[0]): "o2"}
		c, err := createQuest(q, "test")
		if err != nil || !slices.Equal(decisionOptions(c.Objectives[0]), turned) || !maps.Equal(c.Objectives[0].OnDecision, map[string]string{turned[0]: "o2"}) {
			t.Errorf("%s with %q: %v, stored %+v", template, given, err, c.Objectives)
			continue
		}
		drop(c)
	}
	both := propertyWordsJob(giver, "rental_extension", "продлить", "отказать")
	both.Rewards.Money = -1
	if _, err := createQuest(both, "test"); err == nil || !strings.Contains(err.Error(), "exactly: give the extension, refuse; ") {
		t.Errorf("two faults: %v", err)
	}
	other, err := createQuest(propertyWordsJob(giver, "donor_meeting", "поддержать", "отказать"), "test")
	if err != nil {
		t.Errorf("another template: %v", err)
	}
	drop(other)
	updateConfig(func(c *Config) { c.Language = "en" })
	english, err := createQuest(propertyWordsJob(giver, "rental_extension", "дать отсрочку", "отказать"), "test")
	if err != nil {
		t.Errorf("in English: %v", err)
	}
	drop(english)
}

func Test_TALK_61_AskedAgain(t *testing.T) {
	giver := questTextCast(t, "ru")
	var asked, right atomic.Int32
	withAI(t, func(w http.ResponseWriter, r *http.Request) {
		if body, _ := io.ReadAll(r.Body); !strings.Contains(string(body), "You write ONE job") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		options := `"продать","не продавать"`
		if asked.Add(1) >= right.Load() {
			options = `"not selling","sell at the offer"`
		}
		content := `{"title":"Предложение","why":"Нужен ответ.","offer_text":"Ну что, продаёшь?","reward":0,"objectives":[{"id":"o1","type":"MakeDecision","params":{"options":[` + options + `]}}]}`
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
	})
	updateConfig(func(c *Config) {
		c.Roles = maps.Clone(c.Roles)
		c.Roles["IntelEngine"] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}}
	})
	for _, c := range []struct {
		right, asked int32
		job          bool
	}{{2, 2, true}, {3, 3, true}, {9, 3, false}} {
		asked.Store(0)
		right.Store(c.right)
		id, err := intelQuestShaped(giver.Key, &intelShape{TemplateID: "unsolicited_purchase_offer", FollowUp: true, Prepare: true})
		if asked.Load() != c.asked || (err == nil) != c.job {
			t.Fatalf("right at try %d: asked %d times, %q, %v", c.right, asked.Load(), id, err)
		}
		if !c.job {
			if !strings.Contains(err.Error(), "its options stay in English, exactly: sell at the offer, not selling") {
				t.Errorf("the refusal says %v", err)
			}
			continue
		}
		if q, _ := questCopy(id); !slices.Equal(decisionOptions(q.Objectives[0]), []string{"not selling", "sell at the offer"}) {
			t.Errorf("stored %+v", q.Objectives[0].Params)
		}
		questMu.Lock()
		delete(questByID, id)
		questMu.Unlock()
	}
}

func Test_TALK_62_WhatIsSoldInRussian(t *testing.T) {
	old := giveToPlayer
	giveToPlayer = func(int) int { return payDone }
	t.Cleanup(func() { giveToPlayer = old })
	propertyWordsStart(t)
	buyer := biz236People(t, 'v', "Bea Buyer")[0]
	i := 0
	for said, want := range map[string][2]bool{"здание": {true, false}, "Помещение": {true, false}, "бизнес": {false, true}, "дело": {false, true},
		"оба": {true, true}, "и то и другое": {true, true}, "вместе": {true, true}} {
		i++
		name := "Twin Test Deli " + string(rune('A'+i))
		p, b := biz236Setup(t, name, 7100+300*float64(i), 7100)
		if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "test"); err != nil {
			t.Fatal(err)
		}
		if _, err := setBuildingOwner(p.ID, "player", "test"); err != nil {
			t.Fatal(err)
		}
		prm := map[string]string{"place": name, "price": "250000", "what": said}
		actionByName("BuyFromPlayer").run(currentWorld(), buyer, prm)
		building, _ := propertyByID(p.ID)
		business, _, _ := businessByID(b.ID)
		if got := [2]bool{building.OwnerID == buyer.VNID, business.OwnerID == buyer.VNID}; got != want {
			t.Errorf("%q sells building and business %v, want %v (%s)", said, got, want, prm["_failed"])
		}
	}
}

func Test_TALK_63_RussianJobsSuitPropertyJobs(t *testing.T) {
	propertyWordsStart(t, "Private Office", "Private Residence")
	forget := func() {
		holdMu.Lock()
		holdCache = holdStats{}
		holdMu.Unlock()
	}
	forget()
	t.Cleanup(forget)
	guest := biz236People(t, 'k', "Gus Guest")[0]
	setContact(guest.Key)
	bumpRelation(guest.Key, "player", 0, 40, "a favour")
	hosts := []string{"host:crew", "host:professional", "host:business"}
	got := func(job string) string {
		withNPC(guest.Key, func(n *NPC) { n.Occupation = job })
		out := ""
		for _, h := range hosts {
			if len(propertyEventPeople(h, WRProperty{ID: "p"})) > 0 {
				out += h + " "
			}
		}
		note := strings.Join(holdingsNote(npcSnapshot(guest.Key)), " ")
		if strings.Contains(note, "fellow investor") {
			out += "investor"
		} else if strings.Contains(note, "real money") {
			out += "influence"
		}
		return out
	}
	for _, c := range []struct{ jobs, want string }{
		{"Преступник|Преступница|Бандит|Бандитка|Дилер|Дилерша", "host:crew "},
		{"Юрист|Юристка|Адвокат|Адвокатка", "host:professional influence"},
		{"Бухгалтер|Бухгалтерша|Консультант|Консультантка|Советник|Советница", "host:professional "},
		{"Владелец бара|Владелица бара", "host:business "},
		{"Бизнесмен|Бизнесменка|Бизнес-леди|Предприниматель|Предпринимательница", "host:business influence"},
		{"Инвестор|Инвесторша|Застройщик|Застройщица|Арендодатель|Арендодательница", "investor"},
		{"Политик|Мэр|Мэрша|Банкир|Банкирша", "influence"},
		{"Повар|Работник мэрии", ""},
	} {
		for _, job := range strings.Split(c.jobs, "|") {
			if g := got(job); g != c.want {
				t.Errorf("%s: %q, want %q", job, g, c.want)
			}
		}
	}
}
