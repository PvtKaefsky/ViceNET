package main

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func checkLines(t *testing.T, re *regexp.Regexp, want bool, lines ...string) {
	t.Helper()
	for _, l := range lines {
		if re.MatchString(l) != want {
			t.Errorf("%q: match %v, want %v", l, !want, want)
		}
	}
}

func checkSaid(t *testing.T, lines ...string) {
	t.Helper()
	talkClear(t)
	t.Cleanup(func() { talkClear(t) })
	dlgMu.Lock()
	defer dlgMu.Unlock()
	for i, l := range lines {
		dlg = append(dlg, DLine{ID: int64(i + 1), Time: time.Now().Add(-time.Minute), SpeakerID: "player", Speaker: "Jason", TargetID: "julie", Target: "Julie Sato", Text: l})
	}
}

func Test_RUORD_45_Greeting(t *testing.T) {
	checkLines(t, openerRe, true, "Привет, как дела?", "Как тебя зовут?", "Ты кто?", "Извините, не подскажете дорогу?", "привет", "А ты кто?", "Как ты?", "Здорово!", "Добрый вечер", "здорово, рэй", "Извини, не подскажешь дорогу?", "Простите!", "Извините, а у вас есть минутка?", "Hey there")
}

func Test_RUORD_46_NoGreeting(t *testing.T) {
	checkLines(t, openerRe, false, "Поехали со мной", "Ты же говорил привет", "Кто тебя послал?", "Как ты думаешь, он придёт?", "Здорово, что ты пришёл", "Извини, что опоздал", "Извините, что так вышло", "Извини, а я занят", "Приветливый парень", "Let's go")
}

func Test_RUORD_45_46_WhoAnswers(t *testing.T) {
	ids := talkPeople(t, nil, "Bob Stone", "Ray Reyes")
	checkSaid(t, "Нужна помощь")
	dlgMu.Lock()
	dlg[0].TargetID = ids[0]
	dlgMu.Unlock()
	s := currentWorld()
	if _, _, id := partnerTarget(s, s.Peds, ids[1], "привет, как дела?"); id != "" {
		t.Errorf("a greeting to Ray went to %s", npcName(id))
	}
	if _, _, id := partnerTarget(s, s.Peds, ids[1], "поехали со мной"); id != ids[0] {
		t.Errorf("the line went to %q, want Bob", npcName(id))
	}
}

func checkTold(t *testing.T, want bool, lines ...string) {
	t.Helper()
	checkLines(t, selfIntroRe, want, lines...)
	for _, line := range lines {
		ids := talkPeople(t, nil, "Bob Stone", "Kyle")
		noteNPCNamesHeard(ids[1], line)
		if got := knowsNameOf(ids[0], ids[1]); got != want {
			t.Errorf("%q from Kyle: name known %v", line, got)
		}
	}
}

func Test_RUORD_47_NameTold(t *testing.T) {
	checkTold(t, true, "Меня зовут Kyle", "Зови меня Kyle", "Я Kyle, рад знакомству", "Это Kyle", "Моё имя Kyle", "Привет, я Kyle!")
	for _, line := range []string{"Меня зовут Kyle", "Зови меня Kyle", "Я Kyle, рад знакомству", "Это Kyle"} {
		ids := talkPeople(t, nil, "Bob Stone")
		updateConfig(func(c *Config) { c.PlayerName = "Kyle" })
		noteNameHeard("player", line)
		if !knowsPlayerName(ids[0]) {
			t.Errorf("Bob did not learn the player's name from %q", line)
		}
	}
}

func Test_RUORD_48_NameOnlyMentioned(t *testing.T) {
	checkTold(t, false, "Kyle тебе не помощник", "Я не видел Kyle", "Спроси у Kyle", "Меня зовут на обед, Kyle", "Это не Kyle", "Я Kyle видел вчера")
	ids := talkPeople(t, nil, "Bob Stone")
	updateConfig(func(c *Config) { c.PlayerName = "Kyle" })
	noteNameHeard("player", "Kyle тебе не помощник")
	if knowsPlayerName(ids[0]) {
		t.Error("Bob learned the player's name")
	}
}

func Test_RUORD_49_InTheCar(t *testing.T) {
	checkLines(t, inCarRe, true, "Забрать часы из багажника", "сумка на заднем сиденье", "Возьми пакет в бардачке", "ключи под сиденьем", "конверт в его машине", "Забери деньги из моей синей тачки", "телефон из-под сиденья", "под передним сиденьем", "пакет под задним сиденьем", "под пассажирское сиденье", "на заднее сиденье", "телефон в моём фургоне", "в твоём пикапе", "Get the watch from the trunk")
	q := &Quest{Objectives: []*QuestObjective{
		{Type: "AcquireVehicle", Description: "Забери машину Рэя", Params: map[string]any{}},
		{Type: "AcquireItem", Description: "Забрать часы из багажника", Params: map[string]any{"item": "часы"}},
	}}
	foldCarItems(q)
	if len(q.Objectives) != 1 || pStr(q.Objectives[0], "items") != "часы" {
		t.Errorf("the watch did not come with the car: %d steps", len(q.Objectives))
	}
}

func Test_RUORD_50_NotInTheCar(t *testing.T) {
	checkLines(t, inCarRe, false, "Сядь в машину", "Пригони машину к гаражу", "Забери сумку у Рэя", "Забери детское сиденье")
}

func checkTalkStep(line string) error {
	return intelThingsInPerson(&Quest{Objectives: []*QuestObjective{{Type: "SpeakToNPC", Description: line}}})
}

func Test_RUORD_51_ThingHandedOver(t *testing.T) {
	for _, l := range []string{"Поговори с Рэем и передай ему конверт", "Заплати Рэю", "Отдай ему деньги", "Забери посылку", "Передай Рэю Рейесу $500", "Передай Рэю 500 долларов", "Передай Рэю тысячу долларов", "Отнеси Рэю 5 тысяч долларов", "Отнеси Рэю пять тысяч баксов", "Передай водителю эти деньги", "Заплатить Рэю", "Передать Рэю деньги", "Дай Рэю денег", "Дай Рэю взятку", "Отвези Рэю пять штук", "Принеси Рэю две штуки", "Передай Рэю эти чёртовы деньги", "Передай ему его.", "Скажи Ванессе, что учёба оплачена", "Hand it over"} {
		if checkTalkStep(l) == nil {
			t.Errorf("%q was accepted", l)
		}
	}
}

func Test_RUORD_52_WordsPassedOn(t *testing.T) {
	for _, l := range []string{"Передай Рэю, что сделка отменена", "Поговори с Рэем о долге", "Передай Рэю, что деньги будут завтра", "Передай Рэю что деньги будут завтра", "Передай Рэю про долг", "Передай Рэю о деньгах ни слова", "Передай Рэю одну вещь: сделка отменена", "Верни разговор к деньгам", "Передай товарищу привет", "Передай ему ключевую мысль", "Передай её слова Рэю", "Уговори Рэя отдать сумку"} {
		if err := checkTalkStep(l); err != nil {
			t.Errorf("%q: %v", l, err)
		}
	}
}

func Test_RUORD_53_RumourAboutPlayer(t *testing.T) {
	checkLines(t, aboutPlayerRe, true, "Этот парень опять о своей банде", "Незнакомец ищет людей", "Какой-то мужик предлагал дело", "Обсуждают его предложение", "Говорят об одной девушке", "That guy's offer")
	talkPeople(t, map[string]string{"Jason": "Джейсон"}, "Bob Stone")
	updateConfig(func(c *Config) { c.PlayerName = "Jason" })
	if !topicFromPlayerTalk("Обсуждают Джейсона") {
		t.Error("the player's Russian name was missed")
	}
}

func Test_RUORD_54_RumourAboutElse(t *testing.T) {
	checkLines(t, aboutPlayerRe, false, "Погода сегодня жаркая", "Парни играют в домино", "Машины этого типа", "Ни один человек об этом не знает", "В банке работает одна женщина", "Незнакомые места")
}

func Test_RUORD_55_ThirdPerson(t *testing.T) {
	checkLines(t, thirdPersonRe, true, "Он ищет людей для ограбления", "Говорили с ней", "Поехали с ним", "Мужик собирает команду")
}

func Test_RUORD_56_NobodySingular(t *testing.T) {
	checkLines(t, thirdPersonRe, false, "Мне нужна машина", "Они уехали", "Пойдём к ним", "Типа ограбление")
}

func Test_RUORD_57_RumourRepeatsPlayer(t *testing.T) {
	shared := func(a, b string) bool {
		return slices.ContainsFunc(rumorWords(a), func(w string) bool {
			return slices.ContainsFunc(rumorWords(b), func(x string) bool { return rumorSame(w, x) })
		})
	}
	said, again, other := "Мне нужны люди на ограбление", "Он собирает людей для ограбления", "Он забыл купить молоко"
	if !shared(said, again) || shared(said, other) {
		t.Errorf("%v, %v, %v", rumorWords(said), rumorWords(again), rumorWords(other))
	}
	if shared(said, "Ему нужна новая работа, люди говорят") || shared("Мне кажется, ты должен идти", "Он, кажется, должен был уйти") || shared("Знаешь, где тут бар?", "Он, знаешь, странный") || shared("Позови своих", "Он опять ждёт своих") || shared("Мне нужны деньги этих людей", "Он боится этих") {
		t.Error("common words count as shared")
	}
	checkSaid(t, said)
	if !retellsPlayerTalk(again) || retellsPlayerTalk(other) {
		t.Error("the retold line was not told from the other one")
	}
}

func Test_RUORD_58_SameThing(t *testing.T) {
	for _, p := range [][2]string{{"Сумка с деньгами", "сумку"}, {"Ключи от сейфа", "ключ"}, {"Сумка с деньгами", "сумка денег"}, {"Пачка наличных", "наличные"}, {"Часы Cartier", "часов"}, {"Свёрток из багажника", "свёртка"}, {"Чемодан в багажнике моей машины", "чемодан с заднего сиденья вашей тачки"}} {
		if !itemMatch(p[0], p[1]) {
			t.Errorf("%q and %q: %v, %v", p[0], p[1], itemWords(p[0]), itemWords(p[1]))
		}
	}
}

func Test_RUORD_59_TwoThings(t *testing.T) {
	for _, p := range [][2]string{{"Сумка с деньгами", "ключ"}, {"Синяя сумка", "Красная сумка"}, {"Часы Cartier", "сумка Gucci"}} {
		if itemMatch(p[0], p[1]) {
			t.Errorf("%q and %q are one thing", p[0], p[1])
		}
	}
}

func Test_RUORD_60_StoryAboutCompanion(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Kyle": "Кайл"}, "Kyle")
	withNPC(ids[0], func(n *NPC) { n.Following = true })
	bob := questWordPerson(t, "vn-9060", "Bob Stone")
	setContact(bob.Key)
	t.Cleanup(func() { removeContact(bob.Key); npcMu.Lock(); delete(npcs, bob.Key); npcMu.Unlock() })
	if got := companionNamedIn("Вчера я вытащил Кайла из передряги", bob.Key); got != "Kyle" {
		t.Errorf("companion named: %q", got)
	}
	asked := 0
	talkAI(t, func(string) string {
		asked++
		return `{"contact":"` + bob.VNID + `","message":"Вчера я вытащил Кайла из передряги","reason":"новость"}`
	})
	if vn, err := gmText(true); vn != "" || err != nil || asked != 2 {
		t.Errorf("sent by %q, %v, after %d requests", vn, err, asked)
	}
	phoneMu.Lock()
	defer phoneMu.Unlock()
	for _, m := range phoneData.Threads[bob.Key] {
		if strings.Contains(m.Text, "Кайла") {
			t.Error("the text was sent")
		}
	}
}
