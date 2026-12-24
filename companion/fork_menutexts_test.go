package main

import (
	"strings"
	"testing"
	"time"
)

func Test_I18N_27_ThingsInTheCar(t *testing.T) {
	n := questTextCast(t, "ru")
	uiConnected(t)
	q := questTextCard(n)
	q.Objectives = []*QuestObjective{
		{Type: "AcquireVehicle", Description: "Забери машину Эстер (синий седан)", Params: map[string]any{"locationKey": "pickup"}},
		{Type: "AcquireItem", Description: "in the trunk", Params: map[string]any{"item": "сумка (красная)", "actorId": n.VNID}},
		{Type: "AcquireItem", Description: "in the trunk", Params: map[string]any{"item": "аптечка", "actorId": n.VNID}},
	}
	foldCarItems(q)
	c := questTextOffered(t, questTextCard(n), "Выручай")
	questMu.Lock()
	questByID[c.ID].Objectives = q.Objectives
	questMu.Unlock()
	const step = "Забери машину Эстер (синий седан) (внутри: сумка (красная)) (внутри: аптечка)"
	if l, _ := questCardLines(c.ID); len(l) < 2 || l[1] != "Что сделать: "+step {
		t.Errorf("the job card: %q", l)
	}
	if _, err := decideQuest(c.ID, "accept", ""); err != nil {
		t.Fatal(err)
	}
	c = questTextState(c.ID)
	if got := wantedPlaceBlips()["q:"+c.ID].label; got != "Задание: Night run - "+step {
		t.Errorf("the map label: %q", got)
	}
	if got := questTextNotices(t, func() { announceQuest(questAnnounce{kind: "quest_objective_started", q: c, obj: c.Objectives[0]}) }); got != "Night run | Дальше: "+step {
		t.Errorf("the notice: %q", got)
	}
	noWords := &QuestObjective{Type: "AcquireVehicle", Description: " (сумка is in it)", Params: map[string]any{"locationKey": "pickup"}}
	if got := questTextStep(c, noWords); !strings.HasPrefix(got, "Забрать машину") || !strings.HasSuffix(got, " (внутри: сумка)") {
		t.Errorf("a step with no words of its own: %q", got)
	}
	if got := c.Objectives[0].Description; got != "Забери машину Эстер (синий седан) (сумка (красная) is in it) (аптечка is in it)" {
		t.Errorf("the stored step: %q", got)
	}
}

func Test_DASH_74_StepSavedInUpstreamsWords(t *testing.T) {
	n := questTextCast(t, "ru")
	q := *questTextCard(n)
	q.Locations["pickup"].LocationType, q.Locations["pickup"].Label = "home", "Ray's place"
	o := &QuestObjective{Type: "TransportNPC", Params: map[string]any{"actorId": n.VNID, "locationKey": "pickup"}}
	for _, d := range []string{"", "Drive Ray Reyes to Ray's place"} {
		o.Description = d
		if got := questTextStep(q, o); got != "Отвезти: Рэй Рейес, место: дом (Рэй Рейес)" {
			t.Errorf("%q shows as %q", d, got)
		}
	}
}

func Test_I18N_28_ContactListMarksAJob(t *testing.T) {
	n := questTextCast(t, "ru")
	questTextOffered(t, questTextCard(n), "Выручай")
	rows := phoneList()
	uiMu.Lock()
	phoneRows = rows
	uiMu.Unlock()
	withPhone(t, true)
	if screen := phoneScreen(true); !strings.Contains(screen, "Задание") || strings.Contains(screen, "Mission") {
		t.Errorf("the list: %q", screen)
	}
}

func Test_I18N_29_NewSettingsInRussian(t *testing.T) {
	withLanguage(t, "ru", nil)
	seen := false
	for _, r := range gsRows {
		if r.Key == "companion_menu" {
			seen = true
			r = gsLocal(r)
			if r.Label != "Меню компаньона" {
				t.Errorf("label %q", r.Label)
			}
			questTextNoLatin(t, r.Desc, "Greet", "Taunt")
		}
	}
	if !seen {
		t.Error("no setting companion_menu")
	}
	if got := hudText("Customer-facing?"); got != "Работа с клиентами?" {
		t.Errorf("label %q", got)
	}
	questTextNoLatin(t, hudText("customers come up to everyone in this role at work while you're around"))
}

func Test_TALK_43_StaffTextWithoutNotes(t *testing.T) {
	n := questTextCast(t, "ru")
	loadStaff()
	staffMu.Lock()
	old := staff.Employees
	staff.Employees = map[string]*Employee{n.Key: {Key: n.Key, Name: n.Name, Status: "active", WorkName: "Rusty Anchor", Manager: true}}
	staffMu.Unlock()
	t.Cleanup(func() { staffMu.Lock(); staff.Employees = old; staffMu.Unlock() })
	const task, fallback = "Text the boss about it.", "Some people turned up at Rusty Anchor."
	for answer, want := range map[string]string{notesLong + "\n\nБосс, тут гости, приезжай.": "Босс, тут гости, приезжай.", "": fallback} {
		talkAI(t, func(string) string { return answer })
		placeStaffText("Rusty Anchor", task, fallback)
		eventually(t, "the manager's text", 5*time.Second, func() bool {
			phoneMu.Lock()
			defer phoneMu.Unlock()
			l := phoneData.Threads[n.Key]
			return len(l) > 0 && l[len(l)-1].Text == want
		})
	}
}
