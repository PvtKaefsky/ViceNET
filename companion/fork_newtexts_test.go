package main

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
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
