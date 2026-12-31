package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
)

// newTextsShown returns what f shows, one line per notice, and checks that each is whole and in Russian apart from names.
func newTextsShown(t *testing.T, f func(), names ...string) string {
	t.Helper()
	got := questTextNotices(t, f)
	for _, l := range strings.Split(got, "\n") {
		if _, text, _ := strings.Cut(l, " | "); len(text) > 250 || strings.HasSuffix(text, "...") {
			t.Errorf("cut off: %q", l)
		}
	}
	questTextNoLatin(t, got, names...)
	return got
}

func newTextsStart(t *testing.T) NPC {
	t.Helper()
	n := questTextCast(t, "ru")
	uiConnected(t)
	updateConfig(func(c *Config) { c.NoticeAction = "card" })
	companionMenuUnqueue()
	t.Cleanup(func() {
		if q := queued(); len(q) != 0 {
			t.Errorf("queued for the AI translator: %q", q)
		}
	})
	return n
}

func newTextsHelp(t *testing.T) {
	t.Helper()
	updateConfig(func(c *Config) { c.NoticeInfo = "help" })
	nhMu.Lock()
	old := nhText
	nhText = true
	nhMu.Unlock()
	t.Cleanup(func() {
		nhMu.Lock()
		nhText = old
		nhMu.Unlock()
	})
}

func Test_I18N_31_FirstAidInRussian(t *testing.T) {
	n := newTextsStart(t)
	for why, want := range map[string]string{
		"the player has no Zombix":           "У вас нет зомбикса",
		"the player has no Adrenaline":       "У вас нет адреналина",
		"they aren't hurt":                   "Рэй Рейес: ран нет",
		"they are down: it takes Adrenaline": "Рэй Рейес лежит без сил: нужен адреналин",
		"they aren't down":                   "Рэй Рейес и так на ногах",
		"it doesn't get them up":             "Адреналин не помог, Рэй Рейес не встаёт. Он остался у вас",
		"the game's build is not known":      "Зомбикс и адреналин работают только в сборке игры 1.0.2.1",
		"the player moved away":              "Вы отошли слишком далеко: Рэй Рейес",
		"in a vehicle":                       "В машине нельзя",
		"something new":                      "Рэй Рейес: сейчас не получилось",
	} {
		if got := newTextsShown(t, func() { uiToast(aidWhy(n.Name, aidZombix, why)) }); !strings.HasSuffix(got, "| "+want) {
			t.Errorf("%q shows %q, want %q", why, got, want)
		}
	}
	aidMu.Lock()
	aidWith[n.ID] = &aidSeen{downAt: time.Now().Add(-time.Hour)}
	aidMu.Unlock()
	t.Cleanup(func() { aidMu.Lock(); delete(aidWith, n.ID); aidMu.Unlock() })
	updateConfig(func(c *Config) { c.AidReviveLimitS = 60 })
	if got := newTextsShown(t, func() { aidUse(n.ID, aidAdrenaline) }); !strings.HasSuffix(got, "| Для адреналина слишком поздно: Рэй Рейес лежит слишком долго") {
		t.Errorf("too late shows %q", got)
	}
	updateConfig(func(c *Config) { c.AidReviveLimitS = 0 })
}

func Test_I18N_31_FirstAidGivenInRussian(t *testing.T) {
	g, n := newCompanionMenuGame(t, "ru")
	uiConnected(t)
	updateConfig(func(c *Config) { c.NoticeAction = "card" })
	for pick, want := range map[string]string{aidZombix: "Рэй Рейес принимает зомбикс", aidAdrenaline: "Рэй Рейес снова на ногах"} {
		aidUse(n.ID, pick)
		g.wait(t, want, func(f []string) bool { return f[0] == "UI" && len(f) > 3 && f[3] == want })
	}
}

func Test_I18N_32_VisitInRussian(t *testing.T) {
	newTextsStart(t)
	const group = "Cuban crew"
	for text, want := range map[string]string{
		"Cuban crew came to see you. Hear them out (talk to any of them), then agree, refuse or send them off.":                               "Cuban crew пришли к вам. Выслушайте их (говорить можно с любым), потом согласитесь, откажите или отправьте прочь.",
		"You left before it was settled; Cuban crew went off after a while and will come back about it.":                                      "Вы уехали, ничего не решив. Cuban crew через некоторое время ушли, но ещё вернутся к этому.",
		"Cuban crew: the player sent them off without an answer.":                                                                             "Cuban crew: игрок отправляет их без ответа.",
		"Cuban crew: the player pulled a gun on them; they backed off, left and called the VCPD.":                                             "Cuban crew: игрок угрожает оружием. Гости отступили, ушли и вызвали VCPD.",
		"Cuban crew dealt with the staff and headed off without seeing the player.":                                                           "Cuban crew обошлись разговором с персоналом и ушли. Не застали: игрок.",
		"Cuban crew never got to talk to anyone and headed off.":                                                                              "Cuban crew так ни с кем и не поговорили и ушли.",
		"Cuban crew got caught up in a fight outside and left before anything was settled.":                                                   "Cuban crew попали в драку снаружи и ушли, ничего не решив.",
		"Cuban crew: Ray Reyes and Ray Reyes went down, and the rest of them left without finishing what they came for.":                      "Cuban crew: потери (Рэй Рейес, Рэй Рейес), остальные ушли, не закончив дела.",
		"Removed from the dashboard: they left.":                                                                                              "Визит убран на панели: гости ушли.",
		"Cuban crew: the player agreed. they leave":                                                                                           "Cuban crew: игрок соглашается. гости уходят",
		"Cuban crew: the player refused. they leave":                                                                                          "Cuban crew: игрок отказывается. гости уходят",
		"What you agreed on couldn't be set up (the AI didn't answer: context deadline exceeded). Try again: dashboard, Intel Engine, biz-7.": "Устроить то, о чём вы договорились, не вышло. Повторите на панели: Intel Engine, biz-7.",
	} {
		if got := newTextsShown(t, func() { questTextVisit("Vice Bar", text) }, group, "Vice Bar", "VCPD", "Intel Engine", "biz"); got != "Место: Vice Bar | "+want {
			t.Errorf("%q shows\n got %q\nwant %q", text, got, want)
		}
	}
	if got := newTextsShown(t, func() { noticeInfo("", "Business", "Nobody works for you anywhere yet: hire someone first.") }); got != "Бизнес | На вас пока никто нигде не работает: сначала наймите кого-нибудь." {
		t.Errorf("shown %q", got)
	}
	if got := newTextsShown(t, func() { noticeInfo("", "Business", "One is already going on at Vice Bar: it has to end first.") }, "Vice Bar"); got != "Бизнес | Один визит уже идёт, место: Vice Bar. Сначала он должен закончиться." {
		t.Errorf("shown %q", got)
	}
}

func Test_I18N_32_VisitStepsInRussian(t *testing.T) {
	newTextsStart(t)
	q := Quest{Title: "Cuban crew at Vice Bar", Source: encounterSource + ":business"}
	for _, c := range []struct{ typ, stage, words, want string }{
		{"BusinessVisitStage", "arrive", "They come to you and say what they want", "Узнать, чего хотят гости"},
		{"BusinessVisitStage", "hear", "Hear them out: find out who took the money (talk to any of them)", "Выслушать гостей (говорить можно с любым): find out who took the money"},
		{"BusinessVisitStage", "yes", "You agreed: they get what they came for and go", "Вы согласились: гости получают то, за чем пришли, и уходят"},
		{"BusinessVisitStage", "no", "You refused: they leave", "Вы отказались: гости уходят"},
		{"BusinessVisitStage", "end", "You sent them off without an answer: they leave without an answer", "Вы отправили гостей без ответа: гости уходят без ответа"},
		{"BusinessVisitStage", "depart", "They leave", "Гости уходят"},
		{"MakeDecision", "", "Accept, refuse or send them off", "Согласиться, отказать или отправить гостей без ответа"},
	} {
		o := &QuestObjective{Type: c.typ, Description: c.words, Params: map[string]any{"options": []any{"accept", "refuse", "end"}}}
		if c.stage != "" {
			o.Params["stage"] = c.stage
		}
		if got := questTextStep(q, o); got != c.want {
			t.Errorf("%q shows %q, want %q", c.words, got, c.want)
		}
	}
	personal := Quest{Title: "A ride", Source: encounterSource + ":personal"}
	o := &QuestObjective{Type: "MakeDecision", Description: "Решите, подвезти ли Марию", Params: map[string]any{"options": []any{"help", "can't now"}}}
	if got := questTextStep(personal, o); got != o.Description {
		t.Errorf("the decision of a personal visit shows %q", got)
	}
}

func Test_I18N_32_FollowUpStepsInRussian(t *testing.T) {
	n := newTextsStart(t)
	q := Quest{Source: "business:followup", GiverID: n.VNID, Locations: map[string]*QuestLocation{"place": {Place: "Vice Bar", Label: "Vice Bar"}}}
	for _, c := range []struct{ typ, words, want string }{
		{"GoToLocation", "Get to Vice Bar before the VCPD do", "Добраться до места: Vice Bar"},
		{"GoToLocation", "Get to Vice Bar", "Добраться до места: Vice Bar"},
		{"SurviveEncounter", "Hold out when the VCPD raid Vice Bar", "Выжить в стычке: Cuban crew, место: Vice Bar"},
		{"DefeatHostiles", "Deal with Cuban crew when they hit Vice Bar", "Разобраться: Cuban crew, место: Vice Bar"},
		{"LoseWantedLevel", "Lose the cops", "Оторваться от полиции"},
		{"VisitPlayer", "Ray Reyes (inspector) comes to Vice Bar", "Принять посетителя: Рэй Рейес, место: Vice Bar"},
		{"MeetNPC", "Meet Ray Reyes (inspector) at Vice Bar", "Встретиться: Рэй Рейес, место: Vice Bar"},
		{"MeetNPC", "Meet Ray Reyes at Vice Bar: обсудить цену\nдо вечера", "Встретиться: Рэй Рейес, место: Vice Bar. обсудить цену\nдо вечера"},
		{"MeetNPC", "Meet Ray Reyes: find out who took the money", "Встретиться: Рэй Рейес. find out who took the money"},
		{"MeetNPC", "Meet Ray Reyes and hand over the envelope", "Meet Ray Reyes and hand over the envelope"},
		{"GoToLocation", "Get to Vice Bar and photograph the truck", "Get to Vice Bar and photograph the truck"},
	} {
		o := &QuestObjective{Type: c.typ, Description: c.words, Params: map[string]any{"locationKey": "place", "who": "Cuban crew"}}
		if got := questTextStep(q, o); got != c.want {
			t.Errorf("%q shows %q, want %q", c.words, got, c.want)
		}
	}
}

func Test_I18N_35_TitledNoticesInOneText(t *testing.T) {
	newTextsStart(t)
	newTextsHelp(t)
	for _, c := range []struct{ title, text, want string }{
		{"Business", "Nobody works for you anywhere yet: hire someone first.", "Бизнес: На вас пока никто нигде не работает: сначала наймите кого-нибудь."},
		{"Business", "One is already going on at Vice Bar: it has to end first.", "Бизнес: Один визит уже идёт, место: Vice Bar. Сначала он должен закончиться."},
		{"Relationship", "Ray Reyes likes you more (+2.5): friend · прогулка вместе", "Отношения: Рэй Рейес относится к вам лучше (+2.5): друг · прогулка вместе"},
		{"Vice Hearts", "you're not together", "Vice Hearts: вы не пара"},
	} {
		dupMu.Lock()
		dupSeen, recentNotes = map[string]time.Time{}, nil
		dupMu.Unlock()
		for len(cmdCh) > 0 {
			<-cmdCh
		}
		noticeInfo("", c.title, c.text)
		got := ""
		for len(cmdCh) > 0 {
			got += <-cmdCh + "\n"
		}
		if want := "NHUD\thelp\t6\t" + c.want + "\n"; !strings.Contains(got, want) {
			t.Errorf("%s, %q shows %q, want %q", c.title, c.text, got, want)
		}
	}
}

func Test_I18N_33_PurchaseInRussian(t *testing.T) {
	newTextsStart(t)
	worldTestReset(t)
	loadStaff()
	old := takeFromPlayer
	t.Cleanup(func() { takeFromPlayer = old })
	const added, rented = "Он добавлен в ваши предприятия.", " Здание в аренде, владелец: "
	byQuestion := func(a WRAcquisition) {
		if err := purchaseConfirmed(a.ID); err != nil {
			t.Error(err)
		}
	}
	for i, c := range []struct {
		name     string
		building bool
		buy      func(WRAcquisition)
		pays     int
		shown    string
	}{
		{"Biscayne Text Cafe", false, payForBusiness, payDone, "Бизнес куплен: Biscayne Text Cafe, цена {price}. " + added + rented + "{owner}."},
		{"Meridian Text Diner", false, payForBusiness, payLedger, "Бизнес куплен: Meridian Text Diner, цена {price} (только в учёте ViceNet). " + added + rented + "{owner}."},
		{"Flagler Text Bakery", true, payForBusiness, payLedger, "Бизнес куплен: Flagler Text Bakery, цена {price} (только в учёте ViceNet: наличные в этой сборке игры не изменить). " + added},
		{"Collins Text Grill", true, byQuestion, payDone, "Бизнес куплен: Collins Text Grill, цена {price} (подтверждено на экране, деньги с вашего счёта пока не списаны). " + added},
		{"Brickell Text Books", false, byQuestion, payDone, "Бизнес куплен: Brickell Text Books, цена {price} (деньги пока не списаны). " + added + rented + "{owner}."},
	} {
		_, b := biz236Setup(t, c.name, 5300+float64(i)*400, 5300)
		sam := biz236People(t, byte('4'+i), "Sam Seller")[0]
		biz236Bind(t, b.OwnerID, sam)
		if c.building {
			wrMu.Lock()
			wr.Props[b.PropertyID].OwnerID = b.OwnerID
			wrMu.Unlock()
		}
		p, _ := propertyByID(b.PropertyID)
		wrMu.Lock()
		owner := ownerWordsLocked(p)
		wrMu.Unlock()
		a, err := offerBusinessForSale(npcSnapshot(sam.Key), businessValue(b, p, c.building), c.building)
		if err != nil {
			t.Fatal(err)
		}
		price := "$" + commas(a.AgreedPrice)
		shows := func(want string, pays int, buy func(WRAcquisition)) {
			t.Helper()
			takeFromPlayer = func(int) int { return pays }
			got := newTextsShown(t, func() { buy(*a) }, c.name, "Sam Seller", owner, "ViceNet")
			if want = strings.NewReplacer("{price}", price, "{owner}", owner).Replace(want); got != " | "+want {
				t.Errorf("shown %q, want %q", got, want)
			}
		}
		shows("Покупка бизнеса: нужно иметь при себе {price}, чтобы заплатить: Sam Seller", payShort, payForBusiness)
		shows(c.shown, c.pays, c.buy)
		wrMu.Lock()
		wr.Acquisitions[a.ID].Transaction.Status = "uncertain"
		wrMu.Unlock()
		shows("Покупка бизнеса: платёж на {price} (Sam Seller) мог уже пройти: уточните это на панели (Задания)", payDone, payForBusiness)
	}
}

func Test_I18N_34_OutingInRussian(t *testing.T) {
	newTextsStart(t)
	const title = "Beach afternoon"
	at := time.Date(2026, 6, 6, 21, 30, 0, 0, time.UTC).Unix() / 60
	q := Quest{Title: title, Hangout: &HangoutInfo{StartGame: at}, Locations: map[string]*QuestLocation{"beach": {Label: "Ocean Beach"}},
		Objectives: []*QuestObjective{{Type: "GoToLocation", Params: map[string]any{"locationKey": "beach"}}}}
	const step = " Go to the beach (marked on your map)."
	when := gameMinuteClock(at)
	for _, c := range [][3]string{
		{"Hangout Accepted", title + ": " + when + ". It starts then (be there no more than 2 hours late).", "Встреча назначена | Beach afternoon: Сб в 21:30. Тогда и начнётся, опоздать можно не больше чем на 2 часа."},
		{"Mission scheduled", title + ": " + when + ". It starts then.", "Задание назначено | Beach afternoon: Сб в 21:30. Тогда и начнётся."},
		{"Hangout", title + ". First:" + step, "Встреча | Beach afternoon. Сначала: Добраться до места: Оушен-Бич (отмечено на карте)."},
		{"Hangout", title + ".", "Встреча | Beach afternoon."},
		{"Hangout", "Time for " + title + " (" + when + ")." + step, "Встреча | Beach afternoon: пора (Сб в 21:30). Добраться до места: Оушен-Бич (отмечено на карте)."},
		{"Mission", "Time for " + title + " (" + when + ").", "Задание | Beach afternoon: пора (Сб в 21:30)."},
		{"Hangout", title + ": called off. You were more than 2 hours late (it was for " + when + ").", "Встреча | Beach afternoon: отменено. Вы опоздали больше чем на 2 часа (начало: Сб в 21:30)."},
		{"Hangout", title + ": a good time", "Встреча | Beach afternoon: время прошло хорошо"},
		{"Asked for help", title + " (you have missions going: take it on when you're ready)", "Просьба о помощи | Beach afternoon (у вас уже есть задания: возьмитесь, когда будете готовы)"},
	} {
		if got := questTextNotices(t, func() { questNotice(q, c[0], c[1]) }); got != c[2] {
			t.Errorf("%q shows\n got %q\nwant %q", c[1], got, c[2])
		}
	}
	if got := newTextsShown(t, func() {
		noticeInfo("", "Hangout", "Ray Reyes is putting the plan together: the map marker and route will show in a few seconds.")
	}); got != "Встреча | Рэй Рейес продумывает план: метка и маршрут появятся на карте через несколько секунд." {
		t.Errorf("shown %q", got)
	}
}

func Test_I18N_34_OutingRefusedInRussian(t *testing.T) {
	n := newTextsStart(t)
	const id = "hg-newtexts"
	hgMu.Lock()
	hgPlans[id] = &hangoutPlan{ID: id, Status: "proposed", Organizer: "nobody", Name: n.Name}
	hgMu.Unlock()
	t.Cleanup(func() { hgMu.Lock(); delete(hgPlans, id); hgMu.Unlock() })
	got := newTextsShown(t, func() {
		if _, err := buildHangoutQuest(id, false); err == nil {
			t.Error("the plan was made")
		}
	})
	if got != "Встреча | Рэй Рейес: составить план встречи не вышло. Предложите ещё раз или запланируйте её на панели." {
		t.Errorf("shown %q", got)
	}
}

func Test_I18N_34_GuestsWaitInRussian(t *testing.T) {
	n := newTextsStart(t)
	withNPC(n.Key, func(x *NPC) { x.ModelKey, x.Following, x.Guard = "1111111111111111", false, false })
	newTextsHelp(t)
	w := *currentWorld()
	w.Peds = nil
	g := withFakeGame(t, &w)
	l := &QuestLocation{X: 5000, Y: 5000, Label: "Ocean Beach"}
	o := &QuestObjective{ID: "o1", Type: "GoToLocation", Params: map[string]any{"locationKey": "beach"}}
	q := Quest{ID: "newtexts-wait", Title: "Beach afternoon", Locations: map[string]*QuestLocation{"beach": l}, Objectives: []*QuestObjective{o}}
	k := q.ID + "/" + o.ID + "/" + n.Key
	presMu.Lock()
	presFirst[k] = time.Now().Add(-2 * time.Minute)
	presMu.Unlock()
	t.Cleanup(func() {
		presMu.Lock()
		delete(presFirst, k)
		delete(presLast, k)
		delete(presSaid, q.ID+"/"+o.ID+"/arrival")
		presMu.Unlock()
	})
	bringToStep(&w, q, o, l, n.Key)
	eventually(t, "the notice", 5*time.Second, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return strings.Contains(strings.Join(g.cmds, "\n"), "Beach afternoon: Гостям пока негде безопасно появиться. Встаньте поблизости на тротуаре, место: Оушен-Бич.")
	})
}

func Test_I18N_35_PeopleInRussian(t *testing.T) {
	newTextsStart(t)
	toast := func(s string) func() { return func() { uiToast(s) } }
	for _, c := range []struct {
		show func()
		want string
	}{
		{toast("Ray Reyes is dead (nemesis eliminated)"), "| Заклятый враг повержен: Рэй Рейес"},
		{toast("Ray Reyes is dead"), "| Рэй Рейес погиб(ла)"},
		{toast("Exclusive with Ray Reyes"), "| Теперь вы встречаетесь только друг с другом: Рэй Рейес"},
		{toast("Open relationship with Ray Reyes"), "| Теперь у вас свободные отношения: Рэй Рейес"},
		{toast("You live with Ray Reyes now"), "| Теперь вы живёте вместе: Рэй Рейес"},
		{func() { noticeInfo("", "Vice Hearts", "you're not together") }, "| вы не пара"},
		{func() { noticeInfo("", "Vice Hearts", "Ray Reyes has no home on record") }, "| Рэй Рейес: дом не записан"},
		{func() {
			noticeInfo("", "Vice Hearts", "Ray Reyes has no home on record (World Registry: a residence they own)")
		}, "| Рэй Рейес: дом не записан (в реестре мира нет своего жилья)"},
		{func() {
			noticeInfo("", "Introduction", "Ray Reyes couldn't reach the meeting. You can try arranging another meetup.")
		}, "Знакомство | Рэй Рейес не может добраться до места встречи. Можно договориться о другой встрече."},
		{func() {
			noticeInfo("", "Introduction", "Ray Reyes can no longer make it. You can try arranging another meetup.")
		}, "Знакомство | Рэй Рейес уже не сможет прийти. Можно договориться о другой встрече."},
		{func() {
			noticeInfo("", "Introduction", "Ray Reyes the host left the meeting. You can try arranging another meetup.")
		}, "Знакомство | Рэй Рейес: на месте встречи уже никто не ждёт. Можно договориться о другой встрече."},
		{func() { noticeInfo("", "Relationship", "Ray Reyes likes you more (+2.5): friend · hangout outing") }, "Отношения | Рэй Рейес относится к вам лучше (+2.5): друг · прогулка вместе"},
		{func() { noticeInfo("", "Relationship", "Ray Reyes likes you less (-3.0): met once · wasted time") }, "Отношения | Рэй Рейес относится к вам хуже (-3.0): виделись однажды · потраченное впустую время"},
		{func() { noticeInfo("", "Relationship", "Someone likes you less (-3.0): enemy · the conversation") }, "Отношения | Кто-то относится к вам хуже (-3.0): враг · разговор"},
	} {
		if got := newTextsShown(t, c.show, "Vice Hearts"); !strings.HasSuffix(got, c.want) {
			t.Errorf("shown %q, want %q", got, c.want)
		}
	}
	for kind := range defaultRelRewards() {
		newTextsShown(t, func() {
			noticeInfo("", "Relationship", "Ray Reyes likes you more (+1.0): friend · "+strings.ReplaceAll(kind, "_", " "))
		})
	}
}

func Test_I18N_37_ContactElsewhereInRussian(t *testing.T) {
	const claim = "I'm in your car."
	for code, want := range map[string]string{"ru": "Я пока не рядом.", "en": "I'm not with you yet."} {
		withLanguage(t, code, nil)
		for _, s := range []string{claim, "IN PERSON: I got in.", "*gets out, knocks on your window*", "Сижу в твоей машине."} {
			if got := groundPhoneReply(s, textPresence{}); got != want {
				t.Errorf("%s: %q becomes %q, want %q", code, s, got, want)
			}
		}
		if got := groundPhoneReply(claim, textPresence{near: true, inPlayerVehicle: true}); got != claim {
			t.Errorf("%s: a true text becomes %q", code, got)
		}
	}
}

func Test_I18N_37_MissedMeetingInRussian(t *testing.T) {
	withLanguage(t, "ru", map[string]string{nameFormKey + "Ana Ruiz": "Ана Руис"})
	key := phoneContacts(t, 1)[0]
	openConversation(t, key)
	for s, want := range map[string]string{
		"Ana Ruiz couldn't reach the meeting at Ocean Beach in time.": "Ана Руис не успевает на встречу (Оушен-Бич).",
		"Ana Ruiz couldn't reach the meeting at Port in time.":        "Ана Руис не успевает на встречу (Port).",
	} {
		phoneNote(key, s)
		th := thread(key)
		notes := phoneNotes(forPlayer(th))
		if got := notes[len(notes)-1].Text; got != want || th[len(th)-1].Text != s {
			t.Errorf("%q shows %q, want %q, stored %q", s, got, want, th[len(th)-1].Text)
		}
	}
}

func Test_I18N_38_VisitorCloseInRussian(t *testing.T) {
	n := questTextCast(t, "ru")
	var asked string
	talkAI(t, func(body string) string {
		if strings.Contains(body, "Text them a heads-up") {
			asked = body
		}
		return notesLong + "\n\n" + notesLine
	})
	visitHeadsUp(&Visit{Key: n.Key, Ent: n.ID, Name: n.Name, Target: "player"}, n, false, 40)
	if !strings.Contains(asked, strings.Trim(jsonQuote(langNote()), `"`)) || !strings.Contains(asked, "Vice City = Вайс-Сити") {
		t.Errorf("the request names no language or no Russian places: %q", asked)
	}
	if th := thread(n.Key); len(th) != 1 || th[0].Text != notesLine {
		t.Errorf("arrived: %+v", th)
	}
}

func Test_TALK_48_RepeatedLineAskedAgain(t *testing.T) {
	const repeated, second = "Опять этот дождь, и кофе остыл совсем, как всегда.", "Ладно, пойдём отсюда, пока не стемнело."
	id := numPeople(t, "Mia Torres")[0]
	talkClear(t)
	addHistory(id, "Mia Torres", repeated)
	asked := 0
	talkAI(t, func(body string) string {
		switch {
		case strings.Contains(body, "which was already said"):
			asked++
			return notesLong + "\n\n" + second
		case strings.Contains(body, notesAsk):
			return repeated
		}
		return "OK."
	})
	npcRespondT(id, "player", "Diana says to you: \"Как погода?\" "+notesAsk, 0, &SpeechTurn{})
	if asked != 1 {
		t.Errorf("asked again %d times", asked)
	}
	if l := lastDLines(1); len(l) != 1 || l[0].Text != second {
		t.Errorf("spoken: %+v", l)
	}
}

func Test_DASH_74_JobTextsTravelInRussian(t *testing.T) {
	n := newTextsStart(t)
	const unknown, gone, shot, car = "Give Ray Reyes the blue box quietly", "Ray Reyes walked off in a huff", "Fire a warning shot at the door", "Steal the blue van behind the diner (the parcel is in it)"
	q := questTextCard(n)
	q.ID, q.Status, q.EndReason = "quest_dash74", QFailed, "Ray Reyes died"
	q.Objectives[1].Progress = "drive Ray Reyes to Ocean Beach (120 ft away)"
	q.Objectives = append(q.Objectives, &QuestObjective{Type: "MeetNPC", Description: unknown, Progress: gone},
		&QuestObjective{Type: "MeetNPC", Description: shot},
		&QuestObjective{Type: "AcquireVehicle", Description: car})
	questMu.Lock()
	questByID[q.ID] = q
	questMu.Unlock()
	mux := http.NewServeMux()
	apiQuests(func(p string, h func(http.ResponseWriter, *http.Request)) { mux.HandleFunc(p, h) })
	ask := func(url string) (string, map[string]string) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
		var got []struct {
			InRussian map[string]string `json:"inRussian"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 1 {
			t.Fatalf("%s: %v: %s", url, err, rec.Body)
		}
		return rec.Body.String(), got[0].InRussian
	}
	plain, none := ask("/api/v1/quests")
	body, got := ask("/api/v1/quests?russian=1")
	want := map[string]string{
		"Go to Ocean Beach": "Добраться до места: Ocean Beach",
		"Meet Ray Reyes":    "Встретиться: Рэй Рейес",
		"Wait 5 minutes":    "Подождать 5 мин",
		"drive Ray Reyes to Ocean Beach (120 ft away)": "отвезите: Рэй Рейес, место: Ocean Beach (ещё 120 фт)",
		"Ray Reyes died": "погиб персонаж Рэй Рейес",
	}
	if !maps.Equal(got, want) {
		t.Errorf("inRussian is %q, want %q", got, want)
	}
	if none != nil {
		t.Errorf("a request that does not ask for it gets inRussian: %q", none)
	}
	for _, s := range append(slices.Collect(maps.Keys(want)), unknown, gone, shot, car) {
		if !strings.Contains(plain, `"`+s+`"`) || !strings.Contains(body, `"`+s+`"`) {
			t.Errorf("the English %q is missing", s)
		}
	}
	cache := map[string]string{}
	for s, ru := range want {
		if v, _ := i18nGet("ru", cache, i18nNum.ReplaceAllString(s, "#")); v != i18nNum.ReplaceAllString(ru, "#") {
			t.Errorf("%q is translated as %q, want %q", s, v, ru)
		}
	}
	for _, s := range []string{unknown, gone, shot, car} {
		if v, ok := i18nGet("ru", cache, s); ok {
			t.Errorf("the unknown %q does not go to the AI translator, it is %q", s, v)
		}
		if v, _ := i18nGet("ru", map[string]string{s: "Перевод"}, s); v != "Перевод" {
			t.Errorf("the AI translation of %q is not shown, it is %q", s, v)
		}
	}
	withLanguage(t, "en", nil)
	if english, none := ask("/api/v1/quests?russian=1"); none != nil || english != plain {
		t.Errorf("in English the answer changes: %s", english)
	}
}

// newTextsForm opens f, or waits up to 10 seconds for ViceNet to open one where f is nil, and returns the texts on the
// screen and the form.
func newTextsForm(t *testing.T, f *formDef) ([]string, *formDef) {
	t.Helper()
	if f != nil && !openForm(f) {
		t.Fatal("another form is open")
	}
	eventually(t, "the form", 10*time.Second, formOpen)
	t.Cleanup(func() {
		formMu.Lock()
		formCur = nil
		formMu.Unlock()
		uiMu.Lock()
		menuOpen = false
		uiMu.Unlock()
	})
	var shown []string
	var fr frame
	uiMu.Lock()
	drawForm(&fr)
	uiMu.Unlock()
	for _, l := range strings.Split(fr.b.String(), "\n") {
		if p := strings.Split(l, "\t"); p[0] == "T" {
			shown = append(shown, p[len(p)-1])
		}
	}
	formMu.Lock()
	defer formMu.Unlock()
	return shown, formCur
}

func Test_MENU_12_DancesInRussian(t *testing.T) {
	g, _ := newCompanionMenuGame(t, "ru")
	uiConnected(t)
	updateConfig(func(c *Config) { c.CompanionMenu, c.InteractMenu, c.AIOn, c.NoticeAction = true, true, false, "card" })
	up, _ := menuStrangers(t)
	companionMenuUnqueue()
	paMu.Lock()
	for _, l := range coupleDances {
		a := l[0].anim("")
		paHave[animHash(a.DictA)], paHave[animHash(a.DictB)] = true, true
	}
	paMu.Unlock()
	en := []string{"Twirl and Drop", "Show Off", "Sway and Embrace", "Slow Dance", "Back"}
	ru := []string{"Кружение и прогиб", "Показать себя", "Танец в обнимку", "Медленный танец", "Назад"}
	for code, want := range map[string][]string{"en": en, "ru": ru} {
		updateConfig(func(c *Config) { c.Language = code })
		if f := menuPickDoes(t, g, up.ID, "Fun", hudText("Dance")); f[0] != "PMPAGE" || f[2] != menuDance || f[3] != strings.Join(want, "|") {
			t.Errorf("%s: Dance opens %q", code, f)
		}
		if f := menuPickDoes(t, g, up.ID, menuDance, want[4]); f[0] != "PMPAGE" || f[2] != "Fun" {
			t.Errorf("%s: Back opens %q", code, f)
		}
		for i, asks := range []string{"dance twirl", "dance show off", "dance embrace", "dance slow"} {
			if got := menuPicked(menuDance, companionMenuPick(menuDance, want[i])); got != asks {
				t.Errorf("%s: %s asks for %q, want %q", code, want[i], got, asks)
			}
		}
	}
	updateConfig(func(c *Config) { c.Language = "ru" })
	for anim, want := range map[string]string{
		"dance twirl":    "*Я зову тебя на танец, живой, с кружением*",
		"dance show off": "*Я зову тебя на танец, чтобы показать, что мы умеем*",
		"dance embrace":  "*Я зову тебя на танец, покачиваясь близко друг к другу*",
		"dance slow":     "*Я зову тебя на медленный танец*",
	} {
		says := menuAskFor(anim).says
		if got := questTextGesture(says); got != want || askedInMenu(says) == nil {
			t.Errorf("%s shows as %q, want %q", says, got, want)
		}
	}
	if got := hudText("Dap Up"); got != "Рукопожатие" {
		t.Errorf("Dap Up shows as %q", got)
	}
}

func Test_I18N_40_PurchaseWindowInRussian(t *testing.T) {
	for name, c := range map[string]struct {
		building, byManager, ownerMade bool
		from, bld                      string
	}{
		"the owner, with the building":   {true, false, false, "Ray Reyes (владение)", "Да"},
		"the manager":                    {false, true, false, "Ray Reyes (владение), предлагает Nick Star (управление)", "Нет, владелец здания "},
		"the owner's, through a manager": {false, true, true, "Ray Reyes (владение), предлагает Nick Star (от имени владельца)", "Нет, владелец здания "},
	} {
		t.Run(name, func(t *testing.T) {
			speaker, _ := purchaseAskGame(t, "ru", c.building, c.byManager)
			companionMenuUnqueue()
			id := purchaseAskMake(t, speaker, 4_000_000, c.building)
			if c.ownerMade {
				wrMu.Lock()
				wr.Acquisitions[id].AuthorizedBy = "owner"
				wrMu.Unlock()
			}
			guiMu.Lock()
			old := guiBridge
			guiBridge = false
			guiMu.Unlock()
			t.Cleanup(func() { guiMu.Lock(); guiBridge = old; guiMu.Unlock() })
			purchasePopup(id, speaker)
			shown, f := newTextsForm(t, nil)
			all := strings.Join(shown, "\n")
			for _, want := range []string{"Купить Ocean Bar?", "Бизнес", "Продавец", c.from, "Вместе со зданием", c.bld, "Цена", "$4,000,000", "Оплата", "Деньги пока не спишут", "Купить", "Отмена"} {
				if !slices.ContainsFunc(shown, func(s string) bool { return s == want || want == c.bld && strings.HasPrefix(s, want) }) {
					t.Errorf("no %q in %q", want, shown)
				}
			}
			wrMu.Lock()
			p := *wr.Props[wr.Acquisitions[id].PropertyID]
			landlord := ownerNameLocked(p.OwnerID)
			wrMu.Unlock()
			questTextNoLatin(t, all, "Ocean Bar", "Ray Reyes", "Nick Star", landlord, "Up/Down", "Left/Right", "Enter", "Esc")
			if f.Buttons[0] != "Purchase" || f.val("biz") != "Ocean Bar" {
				t.Errorf("the form holds %q", f.Buttons)
			}
			if q := queued(); len(q) != 0 {
				t.Errorf("queued for the AI translator: %q", q)
			}
		})
	}
}

func Test_I18N_41_PurchaseRefusedInRussian(t *testing.T) {
	newTextsStart(t)
	const bar, own, by = "Ocean Bar", "Nick Star", "Vance Holdings"
	for _, why := range []string{
		own + " doesn't own or manage a business", bar + " is already Jason's", "another mod controls " + bar + "'s records", "the owner of " + bar + " is dead",
		"the building belongs to " + by + ", not to the business: only the business can be sold", "the building's ownership is controlled by " + by, "no price named",
		"$5 isn't a believable price for " + bar + " (it's worth about $85,000)", own + " (the owner) won't sell for $1,000", "no offer is open", "no offer is open (make one first)",
		"Jason hasn't accepted the offer", "the business changed hands since the offer", "the seller can no longer sell the building",
		"a payment for this may already have gone through: settle it on the dashboard (World > Businesses)", "the seller couldn't be reached (nothing was paid)",
		"the game didn't take the payment (nothing changed hands; the offer is still open)", "no such acquisition", "no verified payment of the agreed price by Jason",
		"the business is gone from the registry", bar + " was already bought (acq_1)", "nothing to settle", "the offer is gone", "the offer isn't open any more",
		"paid, but not finished yet (the business is gone from the registry): it finishes on its own, without paying again",
	} {
		got := newTextsShown(t, func() { uiToast("Business purchase: " + why) }, bar, own, by, "Jason", "acq_1", "ViceNet")
		if !strings.HasPrefix(got, " | Покупка бизнеса: ") {
			t.Errorf("%q shows %q", why, got)
		}
	}
	for _, role := range [][2]string{{"manager", "управляющего"}, {"owner", "владельца"}} {
		for _, why := range []string{
			"they don't work at a business ViceNet knows", bar + " has no " + role[0] + " to call", "the " + role[0] + " of " + bar + " is unavailable (dead)", own + " is the " + role[0],
			"the " + role[0] + " of " + bar + " is unavailable", own + " is dead", own + " isn't near the player, so nobody would see the visit", own + " is part of a mission you're on and stays where it has them",
			`no person "wa_1" in the world registry`, "no ped model in the catalogue fits " + own + " (male)",
		} {
			got := newTextsShown(t, func() { uiToast("Calling the " + role[0] + ": " + why) }, bar, own, "wa_1", "(male)", "ViceNet")
			if !strings.HasPrefix(got, " | Вызов "+role[1]+": ") {
				t.Errorf("%q shows %q", why, got)
			}
		}
	}
	for s, want := range map[string]string{
		"Business purchase: $5 isn't a believable price for Ocean Bar (it's worth about $85,000)": "Покупка бизнеса: $5 не похоже на правду, Ocean Bar стоит около $85,000",
		"Business purchase: the offer isn't open any more":                                        "Покупка бизнеса: предложение уже закрыто",
		"Calling the owner: Ocean Bar has no owner to call":                                       "Вызов владельца: Ocean Bar, вызывать некого",
	} {
		if got := newTextsShown(t, func() { uiToast(s) }, bar); got != " | "+want {
			t.Errorf("%q shows %q, want %q", s, got, want)
		}
	}
}

func Test_I18N_41_SaleEndsInRussian(t *testing.T) {
	speaker, _ := purchaseAskGame(t, "ru", false, false)
	updateConfig(func(c *Config) { c.NoticeAction = "card" })
	companionMenuUnqueue()
	run := func(action string) func() {
		return func() { actionByName(action).run(currentWorld(), speaker, map[string]string{"price": "5"}) }
	}
	for _, c := range []struct {
		does func()
		want string
	}{
		{func() { purchaseCancelled(purchaseAskMake(t, speaker, 4_000_000, false)) }, "Покупка отменена: Ocean Bar"},
		{func() { purchaseAskMake(t, speaker, 4_000_000, false); run("DeclineBusinessOffer")() }, "Ray Reyes: продажа отменена"},
		{run("DeclineBusinessOffer"), "Покупка бизнеса: открытого предложения нет"},
		{run("CallWorkplaceOwner"), "Вызов владельца: Ray Reyes и есть владелец"},
	} {
		if got := newTextsShown(t, c.does, "Ocean Bar", "Ray Reyes"); !strings.HasSuffix(got, "| "+c.want) {
			t.Errorf("shown %q, want %q", got, c.want)
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_I18N_42_SaleInRussian(t *testing.T) {
	buyer, _ := purchaseAskGame(t, "ru", false, false)
	updateConfig(func(c *Config) { c.NoticeAction = "card" })
	companionMenuUnqueue()
	old := giveToPlayer
	pays := payDone
	giveToPlayer = func(int) int { return pays }
	t.Cleanup(func() { giveToPlayer = old })
	sells := func(place, price, building, want string) {
		t.Helper()
		got := newTextsShown(t, func() {
			actionByName("BuyFromPlayer").run(currentWorld(), buyer, map[string]string{"place": place, "price": price, "includesBuilding": building})
		}, "Coral Text Hardware", "Meridian Text Deli", "Ray Reyes")
		if !strings.HasSuffix(got, "| "+want) {
			t.Errorf("shown %q, want %q", got, want)
		}
	}
	sells("", "5000", "", "Продажа: игрок, продавать нечего")
	for i, name := range []string{"Coral Text Hardware", "Meridian Text Deli"} {
		p, b := biz236Setup(t, name, 7100+float64(i)*400, 7100)
		if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			if _, err := setBuildingOwner(p.ID, "player", "dashboard"); err != nil {
				t.Fatal(err)
			}
		}
	}
	sells("", "0", "", "Продажа: цена не согласована")
	sells("somewhere", "5000", "", "Продажа: какое место? игрок, мест во владении: 3")
	pays = payFailed
	sells("coral", "5000", "", "Продажа: деньги не дошли: игрок (игра их не приняла)")
	pays = payShort
	sells("coral", "5000", "", "Продажа: деньги не дошли: игрок")
	pays = payDone
	sells("coral", "5000", "", "Продано: Coral Text Hardware. Покупает Ray Reyes за $5,000, теперь это чужая собственность.")
	sells("meridian", "250000", "true", "Продано: Meridian Text Deli и здание. Покупает Ray Reyes за $250,000, теперь это чужая собственность.")
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_I18N_43_OfficialsOutingsSeaInRussian(t *testing.T) {
	n := newTextsStart(t)
	ownedClearMu.Lock()
	ownedClearAt["newtexts-staff"] = accessSpot{propID: "newtexts-place", name: "Ocean Bar"}
	ownedClearMu.Unlock()
	t.Cleanup(func() { ownedClearMu.Lock(); delete(ownedClearSaid, "newtexts-place"); ownedClearMu.Unlock() })
	for _, c := range []struct {
		show func()
		want string
	}{
		{func() { actionByName("CallOffPolice").run(currentWorld(), n, map[string]string{}) }, "Рэй Рейес: звонок сделан, полиция прекращает погоню"},
		{func() { uiToast(n.Name + " is setting up the outing") }, "Рэй Рейес: идёт подготовка вашей встречи"},
		{func() { staffGone("newtexts-staff", false) }, "Ocean Bar: это ваше место. Персонал игры ушёл, внутри вас никто не прогонит. Не грабьте свой магазин: игра его закроет."},
		{func() { uiToast("you're at sea: no car") }, "вы в море: машины не будет"},
	} {
		if got := newTextsShown(t, c.show, "Ocean Bar"); !strings.HasSuffix(got, "| "+c.want) {
			t.Errorf("shown %q, want %q", got, c.want)
		}
	}
}

func Test_I18N_44_BagAndToolsInRussian(t *testing.T) {
	n := newTextsStart(t)
	bagThingName("")
	old := bagNames
	bagNames = map[string]string{"0a": "Medkit", "0b": "Adrenaline", "0c": "Marked Bills", "0d": "Pistol Ammo"}
	t.Cleanup(func() { bagNames = old; setBag(n.Key, nil) })
	for items, want := range map[string]string{
		`[{"h":"0A","q":1}]`:                  "1 х аптечка",
		`[{"h":"0A","q":2},{"h":"0B","q":1}]`: "2 х аптечка, 1 х Адреналин",
		`[{"h":"0A","q":2},{"h":"0B","q":1},{"h":"0C","q":3},{"h":"0D","q":40}]`: "2 х аптечка, 1 х Адреналин, 3 х меченые купюры, 40 х патроны для пистолета",
	} {
		for _, c := range [][2]string{{"take", "Рэй Рейес несёт вашу сумку: "}, {"give", "Рэй Рейес отдаёт вам сумку: "}} {
			line := fmt.Sprintf(`{"t":"bag","id":%q,"dir":%q,"ok":true,"items":%s}`, n.ID, c[0], items)
			if got := newTextsShown(t, func() { onBagReply([]byte(line)) }); !strings.HasSuffix(got, "| "+c[1]+want) {
				t.Errorf("%s %s shows %q, want %q", c[0], items, got, want)
			}
		}
	}
	brands := []string{"Arras Bullhead", "Arras Flasher", "Coil Shocker"}
	for _, name := range moreArms {
		got := newTextsShown(t, func() { uiNote("people", "ViceNet", n.Name+" has your "+name+" now") }, append(brands, "ViceNet")...)
		if !strings.Contains(got, "Рэй Рейес теперь носит ваше оружие: ") || slices.Contains(brands, name) != strings.HasSuffix(got, name) {
			t.Errorf("%s shows %q", name, got)
		}
	}
}

func Test_I18N_46_OwnPlaceHiresInRussian(t *testing.T) {
	purchaseAskGame(t, "ru", false, false)
	companionMenuUnqueue()
	p, b := biz236Setup(t, "Coral Text Hardware", 7100, 7100)
	if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	pick := b.Name + placeYours
	if !slices.Contains(placeOptions(""), pick) {
		t.Fatalf("no %q among %q", pick, placeOptions(""))
	}
	var work string
	shown, f := newTextsForm(t, &formDef{Title: "Hire", Fields: []formField{{Key: "work", Label: "Work location", Kind: "place", Value: pick}},
		Places: placeOptions, OnDone: func(_ int, f *formDef) { work, _, _, _, _ = resolveWork(f.val("work")) }})
	if !slices.ContainsFunc(shown, func(s string) bool { return strings.Contains(s, "Coral Text Hardware (ваше)") }) {
		t.Errorf("shown %q", shown)
	}
	f.OnDone(0, f)
	if work != b.Name {
		t.Errorf("works at %q, want %q", work, b.Name)
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_I18N_47_OwnPlaceLabelIsItsName(t *testing.T) {
	purchaseAskGame(t, "ru", false, false)
	companionMenuUnqueue()
	updateConfig(func(c *Config) { c.WorkplaceBlips = true })
	const name = "Coral Text Hardware"
	p, b := biz236Setup(t, name, 7100, 7100)
	if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	for _, somebody := range []bool{false, true} {
		if somebody {
			staffMu.Lock()
			staff.Employees["newtexts-clerk"] = &Employee{Key: "newtexts-clerk", Name: "Nick Star", Status: "active", WorkName: name, WorkX: p.X, WorkY: p.Y}
			staffMu.Unlock()
			t.Cleanup(func() { staffMu.Lock(); delete(staff.Employees, "newtexts-clerk"); staffMu.Unlock() })
		}
		var labels []string
		for key, blip := range wantedPlaceBlips() {
			if strings.HasPrefix(key, "wp:") {
				labels = append(labels, blip.label)
			}
		}
		if !slices.Equal(labels, []string{name}) {
			t.Errorf("somebody works there %v: the labels are %q", somebody, labels)
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_I18N_50_RentInRussian(t *testing.T) {
	purchaseAskGame(t, "ru", false, false)
	companionMenuUnqueue()
	updateConfig(func(c *Config) { c.GameNotices, c.NoticeInfo = true, "card" })
	old := giveToPlayer
	giveToPlayer = func(int) int { return payDone }
	t.Cleanup(func() { giveToPlayer = old })
	var ids []string
	for i := range 3 {
		p, _ := biz236Setup(t, fmt.Sprintf("Rent Text House %d", i), 7300+float64(i)*300, 7300)
		if _, err := setBuildingOwner(p.ID, "player", "dashboard"); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	for _, c := range []struct {
		tenants []int
		want    string
	}{
		{[]int{1}, "Аренда | Получена аренда: $1,250. Арендаторов: 1, зданий: 1."},
		{[]int{3}, "Аренда | Получена аренда: $1,250. Арендаторов: 3, зданий: 1."},
		{[]int{1, 1}, "Аренда | Получена аренда: $2,500. Арендаторов: 2, зданий: 2."},
		{[]int{2, 2, 1}, "Аренда | Получена аренда: $3,750. Арендаторов: 5, зданий: 3."},
	} {
		wrMu.Lock()
		for i, n := range c.tenants {
			b := wr.Props[ids[i]]
			b.RentPending, b.RentLog = 1250, []WRRentDay{{Day: "2026-10-02", Amount: 1250, Tenants: n}}
		}
		wrMu.Unlock()
		if got := newTextsShown(t, func() { payRent("2026-10-02") }); got != c.want {
			t.Errorf("shown %q, want %q", got, c.want)
		}
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_I18N_50_ClubIsYoursInRussian(t *testing.T) {
	purchaseAskGame(t, "ru", false, false)
	companionMenuUnqueue()
	updateConfig(func(c *Config) { c.WorldRegistry, c.OwnedPlaceClearStaff = true, true })
	const name = "Coral Text Cabaret"
	p, b := biz236Setup(t, name, 7500, 7100)
	if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ownedClearMu.Lock()
		delete(ownedClearSaid, p.ID)
		ownedClearIn = ""
		ownedClearMu.Unlock()
	})
	want := name + ": теперь ваш клуб. Весь персонал остаётся и знает, что вы начальство. Зарплату платите не вы, а сторонняя кадровая фирма."
	got := newTextsShown(t, func() { ownedStaffTick(&Snapshot{Player: Player{ID: "player", X: p.X, Y: p.Y, Z: p.Z}}) }, name)
	if !strings.HasSuffix(got, "| "+want) {
		t.Errorf("shown %q, want %q", got, want)
	}
	if q := queued(); len(q) != 0 {
		t.Errorf("queued for the AI translator: %q", q)
	}
}

func Test_I18N_51_PropertyJobsInRussian(t *testing.T) {
	newTextsStart(t)
	i := slices.IndexFunc(worldEventTpls, func(e worldEventTpl) bool { return e.Name == "Overdue Rent" })
	j := slices.IndexFunc(worldEventTpls, func(e worldEventTpl) bool { return e.Name == "Property Manager Meeting" })
	if i < 0 || j-i+1 != 19 {
		t.Fatalf("the jobs of property_events.go are at %d to %d", i, j)
	}
	for _, e := range worldEventTpls[i : j+1] {
		questTextNoLatin(t, hudText(e.Name))
	}
}

func newTextsPage(t *testing.T, s string, names ...string) {
	t.Helper()
	key := i18nNum.ReplaceAllString(s, "#")
	named := key
	for _, n := range names {
		named = strings.ReplaceAll(named, i18nNum.ReplaceAllString(n, "#"), "{0}")
	}
	if ru := firstNonEmpty(forkRu[key], forkRu["\x00page:"+named]); !strings.ContainsFunc(ru, isCyrillic) {
		t.Errorf("%q has no Russian text: %q", s, ru)
	}
}

func Test_I18N_52_PremisesInRussian(t *testing.T) {
	purchaseAskGame(t, "ru", false, false)
	nativeTestStore(t)
	const x, y, z, in, name, room = 7700, 7100, 15.0, 777, "Coral Text Bistro", "Upstairs bar"
	t.Cleanup(func() {
		staffMu.Lock()
		delete(staff.Inner, strings.ToLower(name))
		staffMu.Unlock()
	})
	p, b := biz236Setup(t, name, x, y)
	if _, _, err := setBusinessOwner(p.ID, b.ID, "player", "dashboard"); err != nil {
		t.Fatal(err)
	}
	elsewhere := false
	move := premTestGame(t, x, y, z, in, func(q WorkPosition) (WorkPosition, int64, bool) {
		if elsewhere {
			return WorkPosition{q.X, q.Y, 4}, 0, true
		}
		return q, in, true
	})
	at := func(dx, dy, h float64) { move(x+dx, y+dy, h, in) }
	step := func(action, label, want string) {
		t.Helper()
		msg, _, err := premisesCapture(name, action, label)
		if err != nil {
			msg = err.Error()
		}
		if !strings.Contains(msg, want) {
			t.Fatalf("%s: %q, want %q", action, msg, want)
		}
		newTextsPage(t, msg, "Floor 1", room)
	}
	native := func(action, want string) {
		t.Helper()
		msg, err := nativeAction(name, action)
		if err != nil {
			msg = err.Error()
		}
		if !strings.Contains(msg, want) {
			t.Fatalf("%s: %q, want %q", action, msg, want)
		}
		newTextsPage(t, msg, name)
	}
	status := func(want string) {
		t.Helper()
		raw, _ := premisesRawByKey(premisesKey(name))
		got, _ := nativeStatus(raw)["status"].(string)
		if !strings.Contains(got, want) {
			t.Fatalf("state %q, want %q", got, want)
		}
		newTextsPage(t, got)
	}
	corners := func(points ...[2]float64) {
		t.Helper()
		for _, c := range points {
			at(c[0], c[1], z)
			step("boundary_point", "", "recorded")
		}
	}

	status("no positions yet")
	native("auto", "nothing recorded for")
	worldMu.Lock()
	connected = false
	worldMu.Unlock()
	step("add_floor", "", "the game isn't running")
	native("record", "the game isn't running")
	worldMu.Lock()
	connected = true
	world.Player.Veh = true
	worldMu.Unlock()
	step("add_floor", "", "get out of the vehicle")
	move(x, y, z, 0)
	step("use_current_interior", "", "not inside an interior")
	move(x+4000, y+4000, z, in)
	native("record", "a place of yours")

	at(3, 2, z)
	step("boundary_point", "", "start a floor first")
	step("complete_boundary", "", "no outline")
	step("stair_start", "", "at the top or bottom")
	step("stair_end", "", "press Record stair")
	step("primary_entrance", "", "by its main entrance")
	elsewhere = true
	step("use_current_interior", "", "somewhere else")
	elsewhere = false
	step("use_current_interior", "", "Floor 1 started")
	step("use_current_interior", "", "recorded already")
	step("add_floor", "", "finish the outline")
	step("complete_boundary", "", "at least 3 corners")
	at(3, 2, 40)
	step("boundary_point", "", "you're not on Floor 1")
	corners([2]float64{0, 0}, [2]float64{6, 5}, [2]float64{6, 0}, [2]float64{0, 3})
	step("boundary_point", "", "the corner you just recorded")
	step("complete_boundary", "", "edges cross")
	draft := func(points ...WorkPoint2D) {
		t.Helper()
		if _, err := premisesEdit(name, func(p *WorkplacePremises) error { p.DraftPts = points; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	draft(sq2(0, 0, 0.5, 0.5)...)
	step("complete_boundary", "", "square metre")
	draft(WorkPoint2D{1e8, 0}, WorkPoint2D{1, 0}, WorkPoint2D{1, 1})
	step("complete_boundary", "", "isn't a real position")
	draft(make([]WorkPoint2D, 24)...)
	step("boundary_point", "", "24 corners")
	draft()
	corners([2]float64{0, 0}, [2]float64{6, 0}, [2]float64{6, 5}, [2]float64{0, 5})
	step("complete_boundary", "", "Floor 1's outline is kept (4 corners)")
	at(3, 2, z)
	step("add_floor", "", "you're in Floor 1 already")
	step("stair_start", "", "Walk up or down")
	step("stair_end", "", "finish on the other")
	step("primary_entrance", "", "Primary entrance set")

	at(3, 2, z+5)
	step("add_interior", room, room+" started")
	at(3, 2, z)
	step("boundary_point", "", "you're not on "+room)
	if _, err := premisesEdit(name, func(p *WorkplacePremises) error {
		p.DraftPts = sq2(x, y, x+6, y+5)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	step("complete_boundary", "", room+"'s outline is kept")
	at(3, 2, z+5)
	step("add_interior", "", "you're in "+room+" already")
	step("stair_end", "", "Stair connection recorded")
	for i := range 4 {
		at(3, 2, z+10+float64(i)*5)
		step("add_floor", "", "started")
		if _, err := premisesEdit(name, func(p *WorkplacePremises) error { p.Draft = ""; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	at(3, 2, z+40)
	step("add_floor", "", "6 floors")
	step("revalidate", "", "checked again")
	step("reset", "", "Premises cleared.")

	at(0, 0, z)
	native("record", "new position(s) kept")
	if !recordNativeWorkAnchor(premisesKey(name), name, p.ID, NativeWorkAnchor{X: x + 1, Y: y + 2, Z: z, InteriorID: in}) {
		t.Fatal("no position kept")
	}
	status("automatic placement")
	native("revalidate", "checked again")
	native("manual", "Manual boundaries: only")
	status("Manual boundaries is chosen")
	native("auto", "Automatic placement: the positions")
	native("clear", "learned again")
	for _, label := range []string{"Floor 1", "Room 2"} {
		newTextsPage(t, label)
	}
}

func newTextsFrame(t *testing.T, p page, names ...string) string {
	t.Helper()
	uiMu.Lock()
	menuOpen, stack, typeTarget, pickOn, optsOn, npcRows = true, []page{pgType, p}, "", false, false, nil
	uiMu.Unlock()
	out := render()
	closeMenu()
	var shown []string
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Split(l, "\t"); len(f) >= 7 && f[0] == "T" {
			shown = append(shown, strings.Join(f[6:], "\t"))
		}
	}
	all := strings.Join(shown, "\n")
	closed := map[string]bool{}
	uiMu.Lock()
	menuOpen, stack = true, []page{pgType}
	uiMu.Unlock()
	for _, l := range strings.Split(render(), "\n") {
		if f := strings.Split(l, "\t"); len(f) >= 7 && f[0] == "T" {
			closed[strings.Join(f[6:], "\t")] = true
		}
	}
	closeMenu()
	var own []string
	for _, s := range strings.Split(all, "\n") {
		if !closed[s] && strings.ContainsFunc(s, unicode.IsLetter) {
			own = append(own, s)
		}
	}
	got := strings.Join(own, "\n")
	for _, s := range own {
		if len(questTextLatin.FindString(newTextsWithout(s, names))) > 0 {
			t.Errorf("not in Russian: %q", s)
		}
	}
	return got
}

func newTextsWithout(s string, names []string) string {
	for _, n := range append([]string{"Up/Down", "Left/Right/Enter", "Backspace", "Tab", "Esc", "Enter"}, names...) {
		s = strings.ReplaceAll(s, n, "")
	}
	return s
}

func newTextsOrder(t *testing.T, n NPC, typ, phase string) string {
	t.Helper()
	id := "text-" + typ
	ordMu.Lock()
	ordLoadLocked()
	ordActive[n.Key] = &CompanionOrder{ID: id, CompanionKey: n.Key, Type: typ, State: OrdExecuting, Phase: phase, Deadline: time.Now().Add(time.Hour)}
	ordMu.Unlock()
	t.Cleanup(func() {
		ordMu.Lock()
		delete(ordActive, n.Key)
		ordMu.Unlock()
	})
	return id
}

func newTextsCompanion(t *testing.T) NPC {
	t.Helper()
	n := newTextsStart(t)
	nativeTestStore(t)
	npcMu.Lock()
	for _, x := range npcs {
		if following, guard := x.Following, x.Guard; following || guard {
			x.Following, x.Guard = false, false
			t.Cleanup(func() {
				npcMu.Lock()
				x.Following, x.Guard = following, guard
				npcMu.Unlock()
			})
		}
	}
	npcMu.Unlock()
	return n
}

func Test_I18N_53_OrdersRefusedAndCancelledInRussian(t *testing.T) {
	n := newTextsCompanion(t)
	refreshOrderRows()
	if got := newTextsFrame(t, pgOrders); !strings.Contains(got, "Сейчас с вами никого нет") {
		t.Errorf("the form with nobody: %q", got)
	}
	withNPC(n.Key, func(x *NPC) { x.Following = true })
	ru := npcName(n.ID)
	newTextsOrder(t, n, OrderTakeWheel, "")
	uiMu.Lock()
	ordUIPickKey = n.Key
	uiMu.Unlock()
	t.Cleanup(func() {
		uiMu.Lock()
		ordUIPickKey, ordUIRows, ordUIText, ordUIPick, ordUIPickText = "", nil, nil, nil, nil
		uiMu.Unlock()
	})
	refreshOrderRows()
	newTextsFrame(t, pgOrders, "Ray Reyes", ru)
	if got := newTextsFrame(t, pgOrderPick, "Ray Reyes", ru, "ViceNet", "Scooter Bros", "F3"); !strings.Contains(got, "нельзя:") {
		t.Errorf("the orders of a companion: %q", got)
	}
	reasons := []string{"no such order", "nobody like that", n.Name + " is dead", n.Name + " isn't with you", "the game isn't connected",
		n.Name + " isn't around you right now (Come Back to Me brings them)", n.Name + " is down", n.Name + " is out cold", "not in a fight", n.Name + " is already on it",
		n.Name + " is already following you in their car", "you aren't the one driving", n.Name + " is already driving",
		"your car isn't close by (or somebody is at its wheel)", "another companion is already on an order with that car",
		"no car named to sell", "that's your own car: it's never sold", "that's one of your companions' own cars: it's never sold",
		"ViceNet doesn't know your car yet (drive it once this session)", "you're in a car right now", "the game didn't say where your car is",
		"your car isn't in the game any more (wrecked or removed): nothing is spawned in its place", "somebody is at the wheel of your car",
		"your car is right here", "your car is 0.4 mi away: they walk up to 1/4 mi for it"}
	for _, why := range unsupportedWhy {
		reasons = append(reasons, why)
	}
	for typ, label := range orderLabel {
		if words := orderStartWords(n, typ); words != "" {
			newTextsShown(t, func() { uiToast(n.Name + " " + words) }, "Ray Reyes", ru)
		}
		for _, why := range reasons {
			newTextsShown(t, func() { uiToast(label + ": " + shortWhy(why)) }, "Ray Reyes", ru, "ViceNet", "Scooter Bros")
		}
	}
	if got := newTextsShown(t, func() { uiToast(orderLabel[OrderGrabLoot] + ": " + shortWhy(unsupportedWhy[OrderGrabLoot])) }); !strings.Contains(got, questTextOwn("not possible in this game build")) {
		t.Errorf("a refusal with a colon shows %q", got)
	}
	newTextsShown(t, func() {
		if !cancelCompanionOrder(n.Key, "cancelled from the F3 menu") {
			t.Error("nothing cancelled")
		}
		uiToast("Order cancelled")
	})
	row := "Follow Me by Car  (can't: Jonathan Castellanos isn't around you right now (Come Back to Me brings them))"
	want := hudText("Follow Me by Car") + "  (нельзя: Jonathan Castellanos не рядом с вами…)"
	if got := hudText(truncate(row, 96)); got != want || !strings.ContainsFunc(want[:strings.Index(want, "  (")], isCyrillic) {
		t.Errorf("a cut row: %q, want %q", got, want)
	}
	car := "Bring My Car  (can't: your car isn't in the game any more (wrecked or removed): nothing is spawned in its place)"
	if got, want := hudText(truncate(car, 96)), "Пригони мою машину  (нельзя: вашей машины в игре больше нет: замена не создаётся)"; got != want {
		t.Errorf("a cut row with its own entry: %q", got)
	}
}

func Test_I18N_54_DrivingSeatsContactsInRussian(t *testing.T) {
	n := newTextsCompanion(t)
	withNPC(n.Key, func(x *NPC) { x.Following = true })
	ru := npcName(n.ID)
	for what, show := range map[string]func(){
		"auto mic on":  func() { uiTip("auto-mic", "Auto mic on", 3) },
		"voice chat":   func() { uiTip("talkpick", "Voice chat: talking to "+ru+" (speak, then pause to send)", 4) },
		"hold to talk": func() { uiTip("talkpick", "Voice chat: talking to "+ru+" (hold V and speak)", 4) },
		"auto mic":     func() { notify("ViceNet auto mic: WASAPI") },
		"way in":       func() { uiHintMsg("The way into Pay N Spray is known now: whoever drives you can take the car in.") },
		"driver":       func() { _ = setCarSeat(n.Key, "driver") },
		"front":        func() { _ = setCarSeat(n.Key, "front") },
		"back":         func() { _ = setCarSeat(n.Key, "back") },
		"any": func() {
			withNPC(n.Key, func(x *NPC) { x.CarSeat = "back" })
			_ = setCarSeat(n.Key, "")
		},
		"now":           func() { uiToast(n.Name + " will take the wheel: stop the car") },
		"next stop":     func() { uiHintMsg(n.Name + " takes the wheel when the car stops") },
		"next waypoint": func() { uiToast(n.Name + " takes the wheel once you set a waypoint") },
		"number":        func() { menuSay(n, "you already have their number") },
		"/seat":         func() { seatOrdersSaid(n.ID, "/seat") },
		"no shop":       func() { seatOrdersSaid(n.ID, "/shop") },
	} {
		if got := newTextsShown(t, show, "Ray Reyes", ru, "Pay N Spray", "WASAPI", "ViceNet", "V", "/seat", "name", "driver", "front", "back", "any", "/shop"); got == "" {
			t.Errorf("%s: nothing shown", what)
		}
	}
	wayMu.Lock()
	loadShopWays()
	shopWays["Pay N Spray"], shopWays["Downtown Motors"] = [][3]float64{{1, 1, 1}, {2, 2, 2}}, [][3]float64{{9000, 9000, 1}, {9001, 9000, 1}}
	err := saveShopWays()
	wayMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	for _, said := range []string{"/shop", "/shop forget nowhere", "/shop forget o", "/shop forget downtown", "/shop forget"} {
		if got := newTextsShown(t, func() { seatOrdersSaid(n.ID, said) }, "Pay N Spray", "Downtown Motors", "nowhere", "downtown", "ViceNet", "/shop", "forget", "name"); got == "" {
			t.Errorf("%s: nothing shown", said)
		}
	}
}

func Test_I18N_55_ActivitiesRefusedInRussian(t *testing.T) {
	n := newTextsCompanion(t)
	ru := npcName(n.ID)
	t.Cleanup(func() {
		bagQueueMu.Lock()
		clear(bagQueue)
		bagQueueMu.Unlock()
	})
	shown := []func(){
		func() { queueBagBack(n) },
		func() { uiToast(n.Name + " didn't answer: nothing was started") },
		func() { uiToast("Ann Lee is invited to your outing") },
		func() { uiToast(n.Name + " goes to get Ann Lee") },
		func() { uiToast("Ann Lee is on the way (Ann Lee is on the way)") },
		func() { uiToast("Ann Lee is on the way (Ann Lee is already on the way)") },
	}
	for _, why := range []string{"they aren't here", n.Name + " isn't close enough to hear you", n.Name + " is down", n.Name + " is out cold",
		"they're gone", "not the same person any more", "their body was replaced in the game meanwhile", "the game restarted meanwhile",
		"another save was loaded meanwhile", "they're no longer with you", "nobody like that", n.Name + " isn't with you", "the game isn't connected",
		n.Name + " isn't around you right now", "not with a fight or the police going on", n.Name + " is hurt", "not from a car: on foot only",
		n.Name + " is driving (following you in their car, or a ride)", n.Name + " is waiting where you told them", "you're holding " + n.Name + "'s hand",
		n.Name + " is scared right now", n.Name + " is needed for a job step right now", n.Name + " is here on business", n.Name + " is already doing that",
		n.Name + " is on another order of yours (" + orderLabel[OrderTakeWheel] + ")", "nobody was invited: no friend named",
		"nobody was invited: " + n.Name + " doesn't know anyone called Ann that ViceNet has on record", aiOffWhy} {
		shown = append(shown, func() { menuSay(n, why) })
	}
	for i, show := range shown {
		if got := newTextsShown(t, show, "Ray Reyes", ru, "Ann Lee", "ViceNet"); got == "" {
			t.Errorf("%d: nothing shown", i)
		}
	}
}

func Test_I18N_56_OrderStatesAndResultsInRussian(t *testing.T) {
	n := newTextsCompanion(t)
	withNPC(n.Key, func(x *NPC) { x.Following = true })
	ru := npcName(n.ID)
	t.Cleanup(func() {
		uiMu.Lock()
		ordUIRows, ordUIText = nil, nil
		uiMu.Unlock()
	})
	for _, phase := range []string{phPreparing, phSeeking, phApproaching, phConversing, phEvaluating, phRelaxing, phLooking, phReturning, phDanger, "talking with you",
		"following you in their car", "being brought back to you", "on the way back to you", "going to your car", "driving your car to you", "parking",
		"getting in at the wheel of your car", "at the wheel: get in beside them", "paused: a fight", "getting out to ride with you",
		"waiting for you to get in the car with them", "waiting for you to stop the car", "waiting for a destination: set a waypoint", "swapping seats",
		"moving over to the wheel of your car", "getting out to take the wheel of your car"} {
		newTextsOrder(t, n, OrderMingle, phase)
		refreshOrderRows()
		if got := newTextsFrame(t, pgOrders, "Ray Reyes", ru); strings.Count(got, "  -  ") < 3 {
			t.Errorf("phase %q draws no row: %q", phase, got)
		}
	}
	results := []string{"they're dead", "they're no longer with you", "their body was replaced in the game meanwhile", "it didn't work out in time",
		"stopped following you in their car", "couldn't be brought back right now", "the game didn't say where they are: try again in a moment",
		"back with you", "they went down", "got into another car than yours", "isn't at the wheel of your car any more", "brought your car: waiting at the wheel",
		"couldn't get in at the wheel of your car", "the game or their body changed meanwhile"}
	for _, why := range []string{"out of sight", "down", "you got in a car", "they got in a car", "the time was up", phDanger, "you took their hand",
		"you walked off (more than 40 m)", "nobody else around to talk to", "nobody around to talk to", "talked with 2 people", "nothing more to do around here",
		"nothing to do around here", "they've had their time"} {
		results = append(results, "back with you ("+why+")")
	}
	results = append(results, "back with you (talked with 2 people): talked with Ann Lee; tried talking to Bo, who didn't really answer",
		"back with you (the time was up): went up to Coral Bar and asked for something; took a seat for a while; spent a while leaning")
	for _, res := range results {
		newTextsShown(t, func() { uiToast(n.Name + ": " + res) }, "Ray Reyes", ru, "Ann Lee", "Bo", "Coral Bar", "leaning")
	}
	id := newTextsOrder(t, n, OrderBringMyCar, "parking")
	newTextsShown(t, func() { completeCompanionOrder(id, n.Key, true, "brought your car: waiting at the wheel") }, "Ray Reyes", ru)
	ordMu.Lock()
	last := ordHistory[len(ordHistory)-1]
	ordMu.Unlock()
	if last.Result != "brought your car: waiting at the wheel" || strings.ContainsFunc(fmt.Sprint(npcSnapshot(n.Key).Memories), isCyrillic) {
		t.Errorf("the notes for the AI: %q, %q", last.Result, fmt.Sprint(npcSnapshot(n.Key).Memories))
	}
}
