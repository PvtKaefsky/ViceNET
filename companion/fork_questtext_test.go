package main

import (
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"regexp"

	"strings"
	"testing"
)

var questTextLatin = regexp.MustCompile(`[A-Za-z]+`)

func questTextCast(t *testing.T, code string) NPC {
	t.Helper()
	cache := map[string]string(nil)
	if code == "ru" {
		cache = map[string]string{nameFormKey + "Ray Reyes": "Рэй Рейес"}
	}
	resetTmplCache(t)
	withLanguage(t, code, cache)
	updateConfig(func(c *Config) {
		c.QuestsEnabled, c.QuestAutoTrack, c.QuestMaxPending, c.QuestMaxActive, c.QuestAllowMultipleActive = true, false, 10, 5, true
		c.QuestNotifications, c.GameNotices, c.NoticeInfo = true, true, "card"
	})
	before := currentWorld()
	key := phoneContacts(t, 1)[0]
	npcMu.Lock()
	npcs[key].Name = "Ray Reyes"
	npcMu.Unlock()
	questMu.Lock()
	quests := questByID
	questByID = map[string]*Quest{}
	questMu.Unlock()
	phoneMu.Lock()
	delete(phoneData.Threads, key)
	phoneMu.Unlock()
	t.Cleanup(func() {
		buf := make([]byte, 1<<20)
		eventually(t, "the person's own answer to a text", 30*time.Second, func() bool {
			return !strings.Contains(string(buf[:runtime.Stack(buf, true)]), "vicenet.npcAnswersText")
		})
		setWorld(before)
		questMu.Lock()
		questByID = quests
		questMu.Unlock()
		uiMu.Lock()
		questSel, questTextOffer = -1, ""
		uiMu.Unlock()
	})
	return npcSnapshot(key)
}

func questTextOffered(t *testing.T, q *Quest, text string) Quest {
	t.Helper()
	c, err := createQuest(q, "test")
	if err == nil {
		c, err = offerQuest(c.ID, text)
	}
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func questTextJob(t *testing.T, n NPC, title string) Quest {
	t.Helper()
	q := newTestQuest(n, 0)
	q.Title = title
	return questTextOffered(t, q, "Нужна помощь на пирсе.")
}

func questTextAnswerRows(t *testing.T, native bool, picked string) {
	t.Helper()
	screen := phoneScreen(native)
	for _, l := range questBtnLabels {
		w := hudText(l)
		rows := strings.Count(screen, "\t"+w+"\n")
		if native {
			rows = strings.Count(screen, "\x1DS\x1F"+w+"\x1D") + strings.Count(screen, "\x1Ds\x1F"+w+"\x1D")
			if (w == picked) != strings.Contains(screen, "\x1DS\x1F"+w+"\x1D") {
				t.Fatalf("%q is picked, want %q", w, picked)
			}
		}
		if want := map[bool]int{true: 1}[picked != ""]; rows != want {
			t.Fatalf("%d rows of %q, want %d", rows, w, want)
		}
	}
	if strings.Contains(screen, "On my way") {
		t.Fatal("a suggestion shows while the offer waits")
	}
}

func questTextState(id string) Quest {
	q, _ := questCopy(id)
	return q
}

func questTextNotices(t *testing.T, f func()) string {
	t.Helper()
	dupMu.Lock()
	dupSeen, recentNotes = map[string]time.Time{}, nil
	dupMu.Unlock()
	worldMu.Lock()
	lastSnapAt = time.Now()
	worldMu.Unlock()
	for len(cmdCh) > 0 {
		<-cmdCh
	}
	f()
	var shown []string
	for len(cmdCh) > 0 {
		if f := strings.Split(<-cmdCh, "\t"); f[0] == "UI" && len(f) > 3 {
			shown = append(shown, f[2]+" | "+f[3])
		}
	}
	return strings.Join(shown, "\n")
}

func questTextNoLatin(t *testing.T, s string, names ...string) {
	t.Helper()
	left := s
	for _, n := range names {
		left = strings.ReplaceAll(left, n, "")
	}
	if m := questTextLatin.FindAllString(left, -1); len(m) > 0 || !strings.ContainsFunc(s, isCyrillic) {
		t.Errorf("%q is not in Russian: %q", s, m)
	}
}

func questTextCard(n NPC) *Quest {
	q := newTestQuest(n, 0)
	q.Title, q.Summary = "Night run", "My cousin left it there"
	q.Locations["pickup"].Label = "Ocean Beach"
	q.Objectives = []*QuestObjective{
		{Type: "GoToLocation", Params: map[string]any{"locationKey": "pickup"}},
		{Type: "MeetNPC", Params: map[string]any{"actorId": n.VNID, "locationKey": "pickup"}},
		{Type: "WaitForDuration", Params: map[string]any{"minutes": 5.0}},
	}
	return q
}

func Test_I18N_19_CardInRussian(t *testing.T) {
	n := questTextCast(t, "ru")
	q := questTextOffered(t, questTextCard(n), "Выручай")
	at := time.Date(2026, 6, 15, 15, 4, 0, 0, time.UTC).Unix() / 60
	questMu.Lock()
	questByID[q.ID].OfferExpiresGame, questByID[q.ID].Rewards.Money = at, 1500
	questMu.Unlock()
	for _, st := range []struct {
		status QuestStatus
		line   string
	}{
		{QPending, "Истекает: Пн 15:04"}, {QInProgress, "Принято, выполняется"}, {QDeclined, "Отклонено"}, {QExpired, "Истекло"},
		{QFailed, "Провалено"}, {QCompleted, "Выполнено"}, {QAbandoned, "Вы отказались"}, {QCancelled, "Отменено"},
	} {
		questMu.Lock()
		questByID[q.ID].Status = st.status
		questMu.Unlock()
		want := []string{
			"Задание: Night run",
			"Что сделать: Добраться до места: Оушен-Бич, затем Встретиться: Рэй Рейес, затем Подождать 5 мин",
			"Награда: $1,500", "Место: Оушен-Бич", st.line,
		}
		got, _ := questCardLines(q.ID)
		if !slices.Equal(got, want) {
			t.Fatalf("%s: %q, want %q", st.status, got, want)
		}
		eachVersion(t, func(t *testing.T, native bool) {
			openThread(n.Key)
			screen := strings.Join(strings.Fields(phoneScreen(native)), " ")
			for _, w := range []string{"Задание: Night run", "Что сделать:", st.line} {
				if !strings.Contains(screen, w) {
					t.Errorf("%s: the phone does not show %q", st.status, w)
				}
			}
			if strings.Contains(screen, "cousin") {
				t.Errorf("%s: the reason is on the card", st.status)
			}
		})
	}
}

func Test_I18N_20_EveryStepInRussian(t *testing.T) {
	n := questTextCast(t, "ru")
	places := map[string]*QuestLocation{"home": {LocationType: "home", ActorID: n.VNID, Label: "Ray Reyes's place"}, "beach": {Label: "Ocean Beach"}, "bar": {Label: "Vice Bar"}}
	q := Quest{GiverID: "nobody", Locations: places}
	for _, name := range sortedKeys(objHandlers) {
		h := objHandlers[name]
		if !h.supported() {
			continue
		}
		full := map[string]any{"goal": "мир", "info": "код", "item": "ключ", "who": "банда", "options": []any{"да", "нет"}, "locationKey": "home",
			"actorId": n.VNID, "otherId": n.VNID, "ownerId": n.VNID, "minutes": 7.0, "hour": 9.0, "minute": 5.0, "amount": 1500.0}
		bare := map[string]any{}
		for _, p := range h.Params {
			if p.Required && p.Type == "string" && p.Name != "actorId" && p.Name != "otherId" && p.Name != "locationKey" {
				bare[p.Name] = full[p.Name]
			}
		}
		for _, params := range []map[string]any{full, bare} {
			o := &QuestObjective{Type: name, Params: params}
			if _, ok := questTextRu[name]; !ok {
				t.Errorf("no Russian wording for %s", name)
			}
			questTextNoLatin(t, questTextStep(q, o))
		}
	}
	for _, c := range []struct {
		kind, want string
		params     map[string]any
	}{
		{"GoToLocation", "Добраться до места: указанная точка", nil},
		{"GoToLocation", "Добраться до места: дом (Рэй Рейес)", map[string]any{"locationKey": "home"}},
		{"GoToLocation", "Добраться до места: Оушен-Бич", map[string]any{"locationKey": "beach"}},
		{"GoToLocation", "Добраться до места: Vice Bar", map[string]any{"locationKey": "bar"}},
		{"DefeatNPC", "Вывести из строя: этот человек", nil},
		{"DefeatHostiles", "Разобраться: банда, место: указанная точка", nil},
		{"ReportBack", "Написать, как всё прошло: этот человек", map[string]any{"how": "text"}},
		{"ReportBack", "Рассказать при встрече, как всё прошло: этот человек", map[string]any{"how": "person"}},
	} {
		o := &QuestObjective{Type: c.kind, Params: c.params}
		if got := questTextStep(q, o); got != c.want {
			t.Errorf("%s: %q, want %q", c.kind, got, c.want)
		}
	}
	for range 12 {
		q.Objectives = append(q.Objectives, &QuestObjective{Type: "TransportNPC", Params: map[string]any{"actorId": n.VNID, "locationKey": "home"}})
	}
	if got := questTextSteps(q); strings.Count(got, "Отвезти: Рэй Рейес, место: дом (Рэй Рейес)") != 12 {
		t.Errorf("twelve steps: %q", got)
	} else {
		questTextNoLatin(t, got)
	}
}

func Test_I18N_21_CardAndMapLabelNotQueued(t *testing.T) {
	n := questTextCast(t, "ru")
	withSuggestAI(t, threeReplies)
	q := questTextCard(n)
	q.Objectives[0].Description = "Knock on the blue door"
	c := questTextOffered(t, q, "Выручай")
	eachVersion(t, func(t *testing.T, native bool) {
		openThread(n.Key)
		if !strings.Contains(strings.Join(strings.Fields(phoneScreen(native)), " "), "Knock on the") {
			t.Error("the step's own description does not show as it is")
		}
	})
	if _, err := decideQuest(c.ID, "accept", ""); err != nil {
		t.Fatal(err)
	}
	if got := wantedPlaceBlips()["q:"+c.ID].label; got != "Задание: Night run - Knock on the blue door" {
		t.Errorf("map label %q", got)
	}
	for _, k := range queued() {
		if strings.Contains(k, "Night run") || strings.Contains(k, "Knock") || strings.Contains(k, "cousin") || strings.Contains(k, "Ocean") {
			t.Errorf("queued for the AI translator: %q", k)
		}
	}
}

func Test_I18N_22_NoticesInRussian(t *testing.T) {
	n := questTextCast(t, "ru")
	uiConnected(t)
	shows := func(want string, f func()) {
		t.Helper()
		if got := questTextNotices(t, f); !strings.Contains(got, want) {
			t.Errorf("shown %q, want %q", got, want)
		}
	}
	for _, style := range []string{"card", "help"} {
		updateConfig(func(c *Config) { c.NoticeInfo = style })
		var q Quest
		shows("Рэй Рейес | Задание: Night run", func() { q = questTextOffered(t, questTextCard(n), "Выручай") })
		if got := questTextNotices(t, func() { _, _ = decideQuest(q.ID, "accept", "") }); got != "Задание принято | Night run" {
			t.Errorf("accepting shows %q", got)
		}
		shows("Задание провалено | Night run: вы отказались", func() { _, _ = abandonQuest(q.ID) })
		for text, want := range map[string]string{
			"Ray Reyes gave you ключ.":                "Рэй Рейес передаёт вам: ключ.",
			"You gave Ray Reyes the key.":             "Вы передаёте: the key, кому: Рэй Рейес.",
			"you don't have посылка yet":              "у вас ещё нет: посылка",
			"find out from Ray Reyes: how Marco died": "расспросите: Рэй Рейес, узнайте: how Marco died",
			"convince Ray Reyes: find the truck":      "уговорите: Рэй Рейес, цель: find the truck",
			"You gave them a warning.":                "You gave them a warning.",
			"the informant died":                      "the informant died",
			"get to the pier (1.2 mi away)":           "доберитесь: the pier (ещё 1.2 мили)",
		} {
			shows("Night run | "+want, func() { questTextInfo("Night run", text) })
		}
	}
	q := questTextOffered(t, questTextCard(n), "Выручай")
	q = questTextState(q.ID)
	shows("Срок задания истёк | Night run", func() { announceQuest(questAnnounce{kind: "quest_expired", q: q}) })
	shows("Задание выполнено | Night run", func() { announceQuest(questAnnounce{kind: "quest_completed", q: q}) })
	for next, want := range map[string]string{
		questTextStep(q, q.Objectives[1]): "Night run | Дальше: Встретиться: Рэй Рейес",
		"":                                "Night run | Дальше: подробности в телефоне",
	} {
		if got := questTextNotices(t, func() {
			announceQuest(questAnnounce{kind: "quest_objective_completed", q: q, obj: q.Objectives[0], extra: next})
			later := q
			later.Current = 1
			announceQuest(questAnnounce{kind: "quest_objective_started", q: later, obj: q.Objectives[1]})
		}); got != want {
			t.Errorf("a completed step shows %q, want %q", got, want)
		}
	}
	uiConnected(t)
	named := q
	named.Title, named.Current = "Mission", 0
	for kind, want := range map[string]string{"quest_objective_completed": "подробности в телефоне", "quest_objective_started": "Добраться до места: Оушен-Бич"} {
		shows("Mission | Дальше: "+want, func() { announceQuest(questAnnounce{kind: kind, q: named, obj: q.Objectives[0]}) })
	}
	npcMu.Lock()
	npcs[n.Key].Deceased = true
	npcMu.Unlock()
	for _, why := range []string{"Ray Reyes died", "Ray Reyes is dead", "one of them died", "you missed it", "you went down", "cancelled", "Ray Reyes died (it was meant to be a fistfight)",
		"you pulled a gun in a fistfight", "the car was wrecked", "the quest has no car", "the car's too damaged (40%)", "the car got banged up (55%)", "time ran out"} {
		got := questTextNotices(t, func() { announceQuest(questAnnounce{kind: "quest_failed", q: q, extra: why}) })
		if !strings.Contains(got, "Задание провалено | Night run: ") {
			t.Errorf("%s: shown %q", why, got)
		}
		questTextNoLatin(t, got, "Night run", "_")
	}
	if got := queued(); len(got) != 0 {
		t.Errorf("queued for the AI translator: %q", got)
	}
}

func Test_I18N_22_RefusalsInRussian(t *testing.T) {
	n := questTextCast(t, "ru")
	uiConnected(t)
	refused := func(q *Quest, want string, before func(q *Quest)) {
		t.Helper()
		c := questTextOffered(t, q, "Выручай")
		questMu.Lock()
		before(questByID[c.ID])
		questMu.Unlock()
		got := questTextNotices(t, func() {
			_, err := decideQuest(c.ID, "accept", "")
			if err == nil {
				t.Fatalf("no refusal, want %q", want)
			}
			setStatus(err.Error(), time.Second)
		})
		if !strings.Contains(got, want) {
			t.Errorf("shown %q, want %q", got, want)
		}
		_, _ = endQuest(c.ID, QCancelled, "", []QuestStatus{QPending})
	}
	refused(questTextCard(n), "срок предложения истёк", func(q *Quest) { q.OfferExpiresGame = 1 })
	refused(questTextCard(n), "задание уже отклонено", func(q *Quest) { q.Status = QDeclined })
	refused(questTextCard(n), "Рэй Рейес больше не может заплатить $90000", func(q *Quest) { q.Rewards.Money = 90000 })
	busy := questTextOffered(t, questTextCard(n), "Выручай")
	if _, err := decideQuest(busy.ID, "accept", ""); err != nil {
		t.Fatal(err)
	}
	updateConfig(func(c *Config) { c.QuestMaxActive = 1 })
	refused(questTextCard(n), "у вас уже идёт заданий: 1 (Задания", func(*Quest) {})
}

func Test_I18N_22_VisitAndWaypointInRussian(t *testing.T) {
	n := questTextCast(t, "ru")
	g := withFakeGame(t, currentWorld())
	take, give := takeFromPlayer, giveToPlayer
	takeFromPlayer, giveToPlayer = func(int) int { return payDone }, func(int) int { return payDone }
	t.Cleanup(func() { takeFromPlayer, giveToPlayer = take, give })
	shows := func(want string, f func()) {
		t.Helper()
		dupMu.Lock()
		dupSeen, recentNotes = map[string]time.Time{}, nil
		dupMu.Unlock()
		f()
		eventually(t, want, 3*time.Second, func() bool {
			g.mu.Lock()
			defer g.mu.Unlock()
			return slices.ContainsFunc(g.cmds, func(c string) bool { return strings.HasPrefix(c, "UI ") && strings.Contains(c, want) })
		})
	}
	for payer, want := range map[string]string{"player": "Место: Vice Bar Вы заплатили $1,500, кому: Cuban crew.", "them": "Место: Vice Bar Вам заплатили $1,500, от кого: Cuban crew."} {
		shows(want, func() {
			bizResolve(&bizEvent{Place: "Vice Bar", Group: "Cuban crew", Payer: payer, Amount: 1500, Result: &atomic.Int32{}}, true, "deal")
		})
	}
	shows("Место: Vice Bar Вы не приехали. ", func() {
		missedBiz(&bizPlan{Place: "Vice Bar", Pick: bizPick{Group: "Cuban crew", Purpose: "money"}}, "test", "missed")
	})
	q := questTextOffered(t, questTextCard(n), "Выручай")
	if _, err := decideQuest(q.ID, "accept", ""); err != nil {
		t.Fatal(err)
	}
	addDialogue("player", n.ID, "Put it in the GPS", "voice", false, "")
	shows("Место: Ocean Beach. Метка на карте поставлена.", func() {
		actionByName("ChangeDestination").run(currentWorld(), n, map[string]string{"place": "Ocean Beach"})
	})
}

func Test_I18N_23_OwnTextsInLanguage(t *testing.T) {
	for code, w := range map[string]struct {
		offer   string
		yes, no []string
	}{
		"ru": {"Есть для тебя дело, если интересно.", []string{"Я в деле.", "Да, сделаю. Уже занимаюсь.", "Можешь на меня рассчитывать."},
			[]string{"Извини, сейчас не могу.", "Мне это неинтересно.", "Придётся тебе найти кого-то другого."}},
		"en": {"Got a job for you if you want it.", playerYesLines, playerNoLines},
	} {
		t.Run(code, func(t *testing.T) {
			n := questTextCast(t, code)
			for decision, lines := range map[string][]string{"accept": w.yes, "deny": w.no} {
				phoneMu.Lock()
				delete(phoneData.Threads, n.Key)
				phoneMu.Unlock()
				card := questTextCard(n)
				card.Summary = ""
				q := questTextOffered(t, card, "")
				if th := thread(n.Key); q.OfferText != w.offer || th[0].Text != w.offer {
					t.Errorf("the offer is stored as %q and sent as %q", q.OfferText, th[0].Text)
				}
				if _, err := decideQuest(q.ID, decision, ""); err != nil {
					t.Fatal(err)
				}
				if got := threadPlayerText(n.Key); !slices.Contains(lines, got) {
					t.Errorf("%s: sent %q, want one of %q", decision, got, lines)
				}
			}
		})
	}
}

func Test_I18N_24_MapLabelsInRussian(t *testing.T) {
	n := questTextCast(t, "ru")
	loadStaff()
	staffMu.Lock()
	old := staff.Employees
	staff.Employees = map[string]*Employee{}
	for i := range 3 {
		staff.Employees[fmt.Sprint(i)] = &Employee{Key: fmt.Sprint(i), Status: "active", WorkName: "Vice Bar", WorkX: 9, WorkY: 9}
	}
	staffMu.Unlock()
	t.Cleanup(func() { staffMu.Lock(); staff.Employees = old; staffMu.Unlock() })
	updateConfig(func(c *Config) { c.WorkplaceBlips = true })
	label := func(title string) string {
		q := questTextCard(n)
		q.Title = title
		c := questTextOffered(t, q, "Выручай")
		if _, err := decideQuest(c.ID, "accept", ""); err != nil {
			t.Fatal(err)
		}
		return wantedPlaceBlips()["q:"+c.ID].label
	}
	if got := label("Доставка"); got != "Задание: Доставка - Добраться до места: Оушен-Бич" {
		t.Errorf("job label %q", got)
	}
	if got := wantedPlaceBlips()["wp:vice bar"].label; got != "Vice Bar" {
		t.Errorf("workplace label %q", got)
	}
	long := label(strings.Repeat("Доставка груза ", 9) + "вовремя")
	if r := []rune(long); len(r) > 100 || len(r) < 90 || !utf8.ValidString(long) || !strings.HasSuffix(long, "...") || !strings.HasPrefix(long, "Задание: Доставка груза ") {
		t.Errorf("long label of %d letters: %q", len(r), long)
	}
}

func Test_PHONE_33_JobPlace(t *testing.T) {
	for lang, w := range map[string]struct{ first, second, place, label string }{
		"ru": {"Добраться до места: Оушен-Бич", "Ждать у входа, Оушен-Бич", "Место: Оушен-Бич", "Задание: Ocean Beach - Добраться до места: Оушен-Бич"},
		"en": {"Go to Ocean Beach", "Ждать у входа, Ocean Beach", "Location: Ocean Beach", "Mission: Ocean Beach - Go to Ocean Beach"},
	} {
		t.Run(lang, func(t *testing.T) {
			n := questTextCast(t, lang)
			card := questTextCard(n)
			card.Title, card.Objectives[2].Description = "Ocean Beach", "Ждать у входа, Ocean Beach"
			q := questTextOffered(t, card, "Выручай")
			lines, _ := questCardLines(q.ID)
			for _, want := range []string{w.first, w.second, w.place} {
				if !strings.Contains(strings.Join(lines, "\n"), want) {
					t.Errorf("PHONE-33: the card shows %q, want %q in it", lines, want)
				}
			}
			if _, err := decideQuest(q.ID, "accept", ""); err != nil {
				t.Fatal(err)
			}
			if got := wantedPlaceBlips()["q:"+q.ID].label; got != w.label {
				t.Errorf("PHONE-33: the map label is %q, want %q", got, w.label)
			}
			q = questTextState(q.ID)
			questTextPublic(q)
			if got, _ := questTextFind("Go to Ocean Beach", false); lang == "ru" && got != "Добраться до места: Ocean Beach" {
				t.Errorf("PHONE-33: the dashboard shows %q", got)
			}
			if l := q.Locations["pickup"].Label; l != "Ocean Beach" {
				t.Errorf("PHONE-33: the stored place became %q", l)
			}
		})
	}
}

func Test_I18N_25_JobFormsInRussian(t *testing.T) {
	for en, ru := range map[string]string{
		"Hire NPC": "Нанять NPC", "Edit NPC Job": "Изменить работу NPC", "Manager notes": "Указания управляющему",
		"what you want them to do as manager (only they get it)": "что нужно делать на посту управляющего (больше никто этого не видит)",
	} {
		withLanguage(t, "ru", nil)
		if got := hudText(en); got != ru {
			t.Errorf("%q shows as %q, want %q", en, got, ru)
		}
	}
}

func Test_I18N_26_PromptsAndAPIStayEnglish(t *testing.T) {
	n := questTextCast(t, "ru")
	log, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	docMu.Lock()
	oldLog := docText
	docText = log
	docMu.Unlock()
	t.Cleanup(func() { docMu.Lock(); docText = oldLog; docMu.Unlock(); log.Close() })
	q := questTextOffered(t, questTextCard(n), "Выручай")
	if _, err := decideQuest(q.ID, "accept", ""); err != nil {
		t.Fatal(err)
	}
	q = questTextState(q.ID)
	questReaction(questAnnounce{kind: "quest_objective_completed", q: q, obj: q.Objectives[0]})
	written, _ := os.ReadFile(log.Name())
	stored, _ := os.ReadFile(questFile())
	mux := http.NewServeMux()
	apiQuests(func(p string, h func(http.ResponseWriter, *http.Request)) { mux.HandleFunc(p, h) })
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/quests", nil))
	for what, c := range map[string]struct {
		text string
		want []string
	}{
		"questOfferNote": {questOfferNote(q.ID), []string{"Go to Ocean Beach, then Join Ray Reyes at the agreed spot., then Wait 5 minutes"}},
		"questReaction":  {string(written), []string{"that part's done: Go to Ocean Beach"}},
		"quests.json":    {string(stored), []string{`"giverName": "Ray Reyes"`, `"label": "Ocean Beach"`}},
		"the API":        {rec.Body.String(), []string{"Go to Ocean Beach", "Join Ray Reyes at the agreed spot.", `"` + gameMinuteClock(q.OfferExpiresGame) + `"`}},
	} {
		for _, w := range c.want {
			if !strings.Contains(c.text, w) {
				t.Errorf("%s has no %q: %s", what, w, truncate(c.text, 600))
			}
		}
		if strings.Contains(c.text, "Добраться") || strings.Contains(c.text, "Рейес") {
			t.Errorf("%s holds Russian step words or names", what)
		}
	}
}

func questTextModel(t *testing.T, answer func(prompt string) string) {
	t.Helper()
	withAI(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Write([]byte(`{"choices":[{"message":{"content":` + jsonQuote(answer(string(b))) + `}}]}`))
	})
	updateConfig(func(c *Config) { c.Roles["default"] = c.Roles["meta"] })
}

func questTextFollowUp(t *testing.T, n NPC, reply string) string {
	t.Helper()
	questTextModel(t, func(string) string { return reply })
	phoneMu.Lock()
	delete(phoneData.Threads, n.Key)
	phoneMu.Unlock()
	for range 60 {
		quietFollowUp(Quest{GiverKey: n.Key, Title: "Доставка"})
		if th := thread(n.Key); len(th) > 0 {
			return th[0].Text
		}
	}
	return ""
}

func Test_RUORD_43_FollowUpLimitCountsLetters(t *testing.T) {
	n := questTextCast(t, "ru")
	long := strings.Repeat("я", 299) + "."
	if got := questTextFollowUp(t, n, long); got != long {
		t.Errorf("a text of 300 letters: sent %q", got)
	}
	if got := questTextFollowUp(t, n, "я"+long); got != "" {
		t.Errorf("a text of 301 letters was sent: %q", got)
	}
}

func Test_TALK_30_FollowUpText(t *testing.T) {
	n := questTextCast(t, "ru")
	const said, english = "Ты там живой вообще?", "Are you even alive?"
	for reply, want := range map[string]string{notesLong + "\n\n" + said: said, english: english} {
		if got := questTextFollowUp(t, n, reply); got != want {
			t.Errorf("sent %q, want %q", got, want)
		}
	}
}

func Test_I18N_45_TalkStepsInRussian(t *testing.T) {
	n := questTextCast(t, "ru")
	companionMenuUnqueue()
	topic := map[string]any{"actorId": n.VNID, "topic": "долг"}
	leads := maps.Clone(topic)
	leads["requirePlayerInitiation"] = true
	money := maps.Clone(topic)
	money["requiredIntent"] = "request_payment"
	heard := map[string]bool{"QuestionAsked": true}
	for _, c := range []struct {
		described string
		params    map[string]any
		sig       qSig
		en, ru    string
	}{
		{"Listen to Ray Reyes", map[string]any{"actorId": n.VNID}, qSig{NPCLines: 1}, "Listen to Ray Reyes: let Ray Reyes talk to you in person (1 of 2 lines)", "Выслушайте: Рэй Рейес. Дайте высказаться при встрече: Рэй Рейес (реплик: 1 из 2)"},
		{"", topic, qSig{}, "Talk to Ray Reyes about долг: bring it up with Ray Reyes", "Поговорите: Рэй Рейес, тема: долг. Начните разговор об этом: Рэй Рейес"},
		{"", leads, qSig{Outcomes: heard}, "Talk to Ray Reyes about долг: ask Ray Reyes about it yourself", "Поговорите: Рэй Рейес, тема: долг. Спросите об этом сами: Рэй Рейес"},
		{"", topic, qSig{Outcomes: heard}, "Talk to Ray Reyes about долг: wait for Ray Reyes's answer", "Поговорите: Рэй Рейес, тема: долг. Дождитесь ответа: Рэй Рейес"},
		{"", money, qSig{Outcomes: map[string]bool{"QuestionAsked": true, "TopicAcknowledged": true}}, "Talk to Ray Reyes about долг: bring up the money with Ray Reyes", "Поговорите: Рэй Рейес, тема: долг. Заговорите о деньгах: Рэй Рейес"},
	} {
		q := newTestQuest(n, 0)
		o := &QuestObjective{ID: "o1", Type: "SpeakToNPC", Description: c.described, Params: c.params}
		q.Objectives = []*QuestObjective{o}
		qSigMu.Lock()
		qSigs[sigKey(q, o)] = &c.sig
		qSigMu.Unlock()
		got := objHandlers[o.Type].Tick(q, o, currentWorld(), 0).Progress
		qSigMu.Lock()
		delete(qSigs, sigKey(q, o))
		qSigMu.Unlock()
		if got != c.en {
			t.Errorf("the step's progress is %q, want %q", got, c.en)
		}
		if ru := questTextOf(got); ru != c.ru {
			t.Errorf("%q shows %q, want %q", got, ru, c.ru)
		}
		card := questTextSteps(*q)
		questTextNoLatin(t, card)
		if !strings.Contains(card, "Рэй Рейес") || o.Description != c.described {
			t.Errorf("the card shows %q, the job holds %q", card, o.Description)
		}
	}
	for en, ru := range map[string]string{
		"Listen to Jimmy's pitch: let Ray Reyes talk to you in person (1 of 2 lines)": "Listen to Jimmy's pitch. Дайте высказаться при встрече: Рэй Рейес (реплик: 1 из 2)",
		"Talk to the bartender about the robbery: bring it up with Ray Reyes":         "Talk to the bartender about the robbery. Начните разговор об этом: Рэй Рейес",
		"Talk to Ray Reyes about late":                                                "Поговорите: Рэй Рейес, тема: late",
	} {
		if got := questTextOf(en); got != ru {
			t.Errorf("%q shows %q, want %q", en, got, ru)
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_I18N_49_LandlordOptionsInRussian(t *testing.T) {
	giver := questTextCast(t, "ru")
	seen := map[string]bool{}
	for template, list := range propertyJobTemplates {
		exact := strings.Split(list, "|")
		var russian []string
		for _, o := range exact {
			ru := landlordOptionsRu[o]
			if ru == "" || regexp.MustCompile(`[A-Za-z]`).MatchString(ru) {
				t.Errorf("%q shows as %q", o, ru)
			}
			seen[o] = true
			russian = append(russian, ru)
		}
		q := *propertyWordsJob(giver, template, exact...)
		o := q.Objectives[0]
		o.Params["actorId"] = giver.VNID
		o.Progress = "decide and tell Ray Reyes: " + strings.Join(exact, " or ")
		shown := strings.Join(russian, " или ")
		if got, want := questTextStep(q, o), "Решить ("+shown+") и сообщить: Рэй Рейес"; got != want {
			t.Errorf("%s: the card shows %q, want %q", template, got, want)
		}
		if got, want := questTextPublic(q)[o.Progress], "решите и сообщите: Рэй Рейес, варианты: "+shown; got != want {
			t.Errorf("%s: the page shows %q, want %q", template, got, want)
		}
		if !slices.Equal(decisionOptions(o), exact) {
			t.Errorf("%s: stored %q", template, decisionOptions(o))
		}
	}
	if len(seen) != 23 || len(landlordOptionsRu) != 23 {
		t.Errorf("%d options in the templates, %d with Russian", len(seen), len(landlordOptionsRu))
	}
	for _, s := range []string{"in", "out", "interested"} {
		if got := hudText(s); got == landlordOptionsRu[s] {
			t.Errorf("%q alone shows as %q", s, got)
		}
	}
	q := *propertyWordsJob(giver, "donor_meeting", "in", "out")
	if got := questTextStep(q, q.Objectives[0]); !strings.Contains(got, "(in или out)") {
		t.Errorf("another job shows %q", got)
	}
}
