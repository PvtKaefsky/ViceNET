package main

import (
	"regexp"
	"testing"
	"time"
)

func Test_RUORD_8_CompanionWords(t *testing.T) {
	for _, c := range []struct {
		name    string
		re      *regexp.Regexp
		yes, no []string
	}{
		{"quitSelfRe", quitSelfRe, []string{"Всё, я ухожу.", "Я пошла домой, Джейсон.", "С меня хватит.", "Найди себе кого-нибудь другого.", "Мне пора.", "Высади меня здесь.", "Дальше без меня.", "Ладно, пока.", "Я домой.", "Увидимся.", "I'm leaving.",
			"Я пошёл домой.", "Ну всё, я пошёл.", "Пока, Джейсон!", "Мне пора домой.", "Я возвращаюсь домой", "Я с тобой никуда не поеду. Я ухожу отсюда.", "До завтра!", "Я больше не пойду с тобой.", "Пока, детка."},
			[]string{"Я не ухожу.", "Я пошла за тобой.", "Пока не знаю.", "Пока ты ешь, я подожду.", "Пойдём домой.", "Я пойду с тобой.", "Я поехала бы с тобой.",
				"Мне пора поесть.", "Они живут счастливо вместе.", "Я пойду, куда ты скажешь.", "Нам пора ехать.", "Увидимся у машины.", "Не оставляй меня одну.", "Она ушла домой.", "А пока, расскажи о себе.", "А пока, я сама всё сделаю.", "А пока, можешь подождать здесь.", "Пока, всё нормально.", "Я ухожу?"}},
		{"quitToldRe", quitToldRe, []string{"Иди домой.", "Ты свободна.", "Можешь идти.", "На сегодня всё.", "Ты уволена!", "Уходи.", "Отвали.", "Увидимся завтра.", "Ладно, пока.", "Go away.",
			"Ты свободен, Кайл.", "Можешь идти домой.", "Ладно, иди домой и отдохни.", "Ты мне больше не нужна.", "Всё на сегодня.", "Дальше я сам.", "Уходи отсюда!", "Вы свободны", "Можешь идти, спасибо.", "Можешь идти, я справлюсь.", "Ты свободен, я дальше сам.", "Пока, удачи.", "Пошёл на хуй.", "Иди на хер отсюда.", "Свали.", "Съебись."},
			[]string{"Ты свободна сегодня вечером?", "Ты свободна?", "Можешь идти за мной.", "Пойдём домой.", "Поехали домой.", "Не уходи.", "Пока подожди здесь.", "Давай уйдём отсюда.", "Нам пора ехать.",
				"Можешь идти?", "Уходи с дороги!", "Иди домой со мной.", "Дорога свободна.", "Никуда не уходи.", "Ты свободна, детка?", "Ты свободна, поехали.", "Ты свободен, садись за руль.", "Пока, я не против."}},
		{"ofAskRe", ofAskRe, []string{"Тебе что-нибудь нужно?", "Чем я могу помочь?", "Ты голодна?", "Проголодалась?", "Хочешь куда-нибудь съездить?", "Тебя подвезти?", "Какие планы на сегодня?", "Need a ride?",
			"Эй, голоден?", "Ты сегодня голоден?", "Хочешь поесть?", "Что случилось?", "Вам помочь?", "Есть хочешь?", "Пить хочешь?", "Ты голодный?", "Голодная?"},
			[]string{"Мне нужна машина.", "Поехали.", "Красивая машина.", "Я голодна.", "Мне нужна помощь.", "Помоги мне."}},
		{"ofAcceptRe", ofAcceptRe, []string{"Да, поехали.", "Конечно.", "Ладно, давай.", "Почему бы и нет?", "Садись, отвезу.", "Sure.", "Ну давай", "Я тебя подвезу.", "Без проблем", "Да, конечно", "Ладно", "Идёт!", "Давай съездим", "Я за!", "Да поехали уже"},
			[]string{"Нет, не сегодня.", "Не хочу.", "Дай пистолет.", "Давно тут стоишь?", "За что?", "Я за рулём.", "Идёт дождь.", "Да пошёл ты.", "Да ну.", "Да ну тебя.", "Да ладно?", "Давай пистолет.", "Давай отменим.", "Давай обсудим.", "Давай, до свидания.", "Да, щас!", "Да, а куда?", "Да, спасибо, но нет.", "Да, я за рулём.", "Ладно, я хочу спать.", "Да, хочу спросить кое-что.", "Да, Боже мой, отстань.", "Легко сказать."}},
		{"ofDeclineRe", ofDeclineRe, []string{"Нет, спасибо.", "Неа.", "Да нет, не хочу.", "Не могу.", "Nah.", "Нет", "Разумеется, нет.", "Пошли вы!", "Извини, я не могу.", "Давай не будем.", "Нет времени.", "Не могу сегодня."},
			[]string{"Да, поехали.", "Конечно, нет проблем.", "Нет проблем!", "Не могу дождаться!", "Не вопрос."}},
		{"ofPostponeRe", ofPostponeRe, []string{"Поехали завтра.", "Поедем в бар завтра.", "Давай потом.", "Не сейчас.", "Может, в другой раз.", "Maybe later.", "Позже.", "Давай лучше завтра"},
			[]string{"Да, поехали.", "Нет.", "Да, поехали, а потом ко мне."}},
		{"ofCancelRe", ofCancelRe, []string{"Забудь.", "Планы изменились.", "Мы никуда не едем.", "Never mind.", "Я передумал.", "Поездка отменяется.", "Забудь об этом."},
			[]string{"Почти приехали.", "Едем.", "Не забудь кошелёк.", "Передумала?", "Ничего не отменяется.", "Мы не едем?", "Мы туда не едем?", "Мы никуда не едем?", "Планы изменились?", "Забудь?", "Отменяется?"}},
		{"ofUnsureRe", ofUnsureRe, []string{"Может быть.", "Не знаю.", "Посмотрим.", "Not sure.", "Хм...", "Может, и съездим"}, []string{"Да, поехали.", "Да, посмотрим на закат."}},
		{"offerNoRe", offerNoRe, []string{"Всё хорошо, спасибо.", "Мне ничего не нужно.", "I'm good.", "Нет, спасибо."}, []string{"Может, заедем поесть?", "Всё хорошо? Может, поедим?"}},
		{"offerYesRe", offerYesRe, []string{"Может, заедем поесть?", "Хочу есть, поехали в бургерную?", "Wanna eat?", "Я проголодалась.", "Можешь меня подвезти?", "Всё отлично! Может, выпьем?", "Нет, ну ты видел? Может, перекусим?", "Пойдёшь со мной в бар?", "Всё отлично! Выпьем вечером?", "Всё нормально, а у тебя? Как насчёт бара?"},
			[]string{"Мне ничего не нужно.", "Я не хочу есть.", "Да, всё хорошо."}},
		{"quietOnRe", quietOnRe, []string{"Тише!", "Говори шёпотом.", "Тсс, нас услышат.", "Не шуми.", "Keep quiet.", "Ш-ш-ш", "Говори потише.", "Тихо!"}, []string{"Здесь тихоня живёт?", "Говори громче.", "Поехали.", "Здесь стало тише.", "Всё тихо.", "Да, тихо.", "Тихо-мирно посидим."}},
		{"quietOffRe", quietOffRe, []string{"Можешь говорить нормально.", "Хватит шептать.", "Говори нормально.", "Talk normally.", "Всё, мы в безопасности."}, []string{"Говори шёпотом.", "Тише.", "Можешь говорить тише?", "Здесь безопасно?"}},
		{"longGunRe", longGunRe, []string{"дай мне винтовку", "свой автомат", "длинный ствол", "my rifle", "дробовик"}, []string{"дай мне пистолет", "ствол"}},
		{"handAnyRe", handAnyRe, []string{"это", "то, что у тебя в руке", "эту штуку", "it", "what's in your hand", "the item you're holding", "", "вот это"}, []string{"возьми мои очки", "мои солнечные очки", "сумку", "кофе", "my sunglasses", "это кофе", "_it_"}},
		{"handFoodRe", handFoodRe, []string{"кофе", "бутылку пива", "воду", "a beer"}, []string{"очки", "сумку", "водителя"}},
		{"handSmoke", handSmoke, []string{"сигарету", "a smoke"}, []string{"кофе"}},
		{"handWeed", handWeed, []string{"косяк", "the blunt"}, []string{"сигарету"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkLines(t, c.re, true, c.yes...)
			checkLines(t, c.re, false, c.no...)
		})
	}
}

func partyPerson(t *testing.T, following bool) string {
	t.Helper()
	id := talkPeople(t, nil, "Dana Cruz")[0]
	withNPC(id, func(n *NPC) { n.Following = following })
	talkAI(t, func(string) string { return "" })
	updateConfig(func(c *Config) { c.ActionsEnabled = true })
	return id
}

func partySay(from, to, line string) {
	dlgMu.Lock()
	defer dlgMu.Unlock()
	dlg = append(dlg, DLine{ID: int64(len(dlg) + 1), Time: time.Now(), SpeakerID: from, TargetID: to, Text: line})
}

func partyQuits(t *testing.T, told, said string) bool {
	t.Helper()
	id := partyPerson(t, true)
	partySay("player", id, told)
	partySay(id, "player", said)
	runAction(currentWorld(), npcSnapshot(id), "StopFollowing", nil)
	return !npcSnapshot(id).Following
}

func Test_RUORD_61_LetGo(t *testing.T) {
	for _, l := range []string{"You can go home.", "Иди домой.", "Можешь идти."} {
		if !partyQuits(t, l, "Хорошо.") {
			t.Errorf("still follows after %q", l)
		}
	}
}

func Test_RUORD_62_LeavesOnTheirOwn(t *testing.T) {
	for _, l := range []string{"I'm leaving.", "Я ухожу.", "Я пошёл домой.", "Я пошла домой."} {
		if !partyQuits(t, "Как ты?", l) {
			t.Errorf("still follows after saying %q", l)
		}
	}
}

func Test_RUORD_63_NobodySpokeOfLeaving(t *testing.T) {
	for _, l := range [][2]string{{"Поехали домой.", "Хорошо."}, {"Не уходи.", "Хорошо."}, {"Ты свободна сегодня вечером?", "Хорошо."}, {"Как ты?", "Я не ухожу."}} {
		if partyQuits(t, l[0], l[1]) {
			t.Errorf("left after %q and %q", l[0], l[1])
		}
	}
}

func partyOffers(t *testing.T, list ...*Offer) {
	t.Helper()
	set := func(l []*Offer) {
		offerMu.Lock()
		offers = l
		clear(askedAt)
		clear(ofHint)
		offerMu.Unlock()
	}
	set(list)
	t.Cleanup(func() { set(nil) })
}

func Test_RUORD_64_AskedWhatTheyNeed(t *testing.T) {
	oldPlaces, oldOffers := places, C().ConversationOffers
	t.Cleanup(func() { places = oldPlaces; updateConfig(func(c *Config) { c.ConversationOffers = oldOffers }) })
	places = []Place{{Name: "Cassava Cuban Cuisine", X: 500}}
	updateConfig(func(c *Config) { c.ConversationOffers = true })
	for _, c := range []struct {
		line, kind, why string
		following       bool
	}{{"Are you hungry?", "dining", "you are hungry", true}, {"Ты голодна?", "dining", "you are hungry", true}, {"Need a ride?", "ride", "you do need to get somewhere", false}, {"Тебя подвезти?", "ride", "you do need to get somewhere", false}} {
		id := partyPerson(t, c.following)
		withNPC(id, func(n *NPC) {
			n.Quick = &QuickBio{Schedule: []ScheduleItem{{Category: "home", LocationName: "Apt 4", LocationCoords: [3]float64{1000, 0, 0}}}}
		})
		key := npcSnapshot(id).Key
		ndMu.Lock()
		ndByKey[key] = &needs{Hunger: 90}
		ndMu.Unlock()
		t.Cleanup(func() { ndMu.Lock(); delete(ndByKey, key); ndMu.Unlock() })
		partyOffers(t)
		offersOnPlayerLine(id, c.line)
		offerMu.Lock()
		if len(offers) != 1 || offers[0].Kind != c.kind || offers[0].Why != c.why {
			t.Errorf("%q: %d offers, want one for %s because %q", c.line, len(offers), c.kind, c.why)
		}
		offerMu.Unlock()
	}
}

func partyAnswer(t *testing.T, status, line, want string) {
	t.Helper()
	id := partyPerson(t, true)
	o := &Offer{ID: "ruord", NPC: id, Key: npcSnapshot(id).Key, Name: "Dana Cruz", Kind: "time", Status: status, Created: time.Now(), WasComp: true}
	partyOffers(t, o)
	offersOnPlayerLine(id, line)
	offerMu.Lock()
	defer offerMu.Unlock()
	if o.Status != want {
		t.Errorf("%q: the offer is %s, want %s", line, o.Status, want)
	}
}

func Test_RUORD_65_InvitationAnswered(t *testing.T) {
	for line, want := range map[string]string{"Да, поехали.": "accepted", "Да нет, спасибо.": "declined", "Давай потом.": "postponed", "Давай съездим завтра.": "postponed", "Может быть.": "open", "Да, может быть.": "open"} {
		partyAnswer(t, "open", line, want)
	}
}

func Test_RUORD_66_InvitationCalledOff(t *testing.T) {
	partyAnswer(t, "accepted", "Планы изменились.", "cancelled")
	partyAnswer(t, "accepted", "Почти приехали.", "accepted")
}

func Test_RUORD_67_TheirOwnNo(t *testing.T) {
	for line, want := range map[string]string{"Мне ничего не нужно.": "done", "Может, заедем поесть?": "open", "Нет, спасибо. Хотя давай заедем поесть.": "open"} {
		o := &Offer{ID: "ruord", NPC: "dana", Kind: "time", Status: "pending", Created: time.Now()}
		partyOffers(t, o)
		ofHint["dana"] = "ask"
		offerVoiced("dana", line)
		if o.Status != want {
			t.Errorf("%q: the offer is %s, want %s", line, o.Status, want)
		}
	}
}

func Test_RUORD_68_KeepQuiet(t *testing.T) {
	old := quietUntil.Load()
	t.Cleanup(func() { quietUntil.Store(old) })
	quietUntil.Store(0)
	stealthOrder("Говори шёпотом.")
	if left := time.Until(time.UnixMilli(quietUntil.Load())); left < 9*time.Minute || left > 10*time.Minute {
		t.Errorf("quiet for %v", left)
	}
	stealthOrder("Можешь говорить нормально.")
	if quietUntil.Load() != 0 {
		t.Error("still quiet")
	}
}

const (
	partyCoffee    = 0x0110FAC4
	partyCigarette = 0x3C9C3511
	partyJoint     = 0xA1DE5A95
)

func partyHand(t *testing.T, held uint32, want bool, said ...string) {
	t.Helper()
	for _, l := range said {
		if sameHandThing(l, held) != want {
			t.Errorf("%q with %08X in the hand: %v", l, held, !want)
		}
	}
}

func Test_RUORD_69_ThingInTheHand(t *testing.T) {
	realNames(t)
	partyHand(t, partyCoffee, true, "это", "кофе")
	partyHand(t, partyCigarette, true, "это", "сигарету")
	partyHand(t, partyJoint, true, "это", "косяк")
	for _, held := range []uint32{partyCoffee, partyCigarette, partyJoint} {
		partyHand(t, held, false, "мои солнечные очки")
	}
	partyHand(t, partyCigarette, false, "косяк")
}

func Test_RUORD_71_EnglishThingInTheHand(t *testing.T) {
	realNames(t)
	partyHand(t, partyCoffee, true, "it", "what's in your hand", "my coffee")
	partyHand(t, partyCoffee, false, "my sunglasses")
}

func Test_RUORD_70_LongGunMeant(t *testing.T) {
	realNames(t)
	const rifle = uint32(0xB371B958)
	has := map[uint32]bool{gunByName("Duke 1922"): true, rifle: true}
	for said, want := range map[string]uint32{"дай мне винтовку": rifle, "ствол": 0, "my rifle": rifle} {
		if got := gunAmong(has, rifle, said); got != want {
			t.Errorf("%q: %x, want %x", said, got, want)
		}
	}
}

func Test_RUORD_122_DismissedAndAgreed(t *testing.T) {
	yes := [][2]string{
		{"Уходи.", "Ладно, ухожу."},
		{"Пошёл на хуй. Вали.", "Да пошёл ты. Я ухожу."},
		{"Пошла на хер отсюда", "Хорошо, я пошла."},
		{"Отвали.", "Сваливаю."},
		{"Свали.", "Всё, меня тут нет."},
		{"Ты уволен.", "Бывай."},
		{"Иди домой.", "Ладно, я домой."},
		{"Ты мне больше не нужен.", "Как знаешь."},
		{"Можешь идти.", "Увидимся."},
		{"Ты мне надоел, уходи.", "Ну и чёрт с тобой, я пошёл."},
		{"Воздух густой? Съебись отсюда.", "Ухожу, ухожу."},
		{"Убирайся!", "Извини. Я ухожу."},
		{"Идите вы на хуй.", "Уходим, уходим. Я ухожу."},
		{"Катитесь на хуй.", "Ухожу."},
		{"Сегодня не понадобишься.", "Как скажешь."},
	}
	for _, c := range yes {
		if !dismissedAndAgreed(c[0], c[1]) {
			t.Errorf("not a leaving: %q / %q", c[0], c[1])
		}
		if !quitToldRe.MatchString(c[0]) {
			t.Errorf("StopFollowing would refuse %q", c[0])
		}
	}
	no := [][2]string{
		{"Не уходи.", "Я ухожу."},
		{"Никуда не уходи", "Я ухожу."},
		{"Уходи.", "Никуда я не уйду."},
		{"Уходи.", "Я остаюсь."},
		{"Вали отсюда.", "Не уйду."},
		{"Отвали.", "Прости, я не хотел."},
		{"Выходи из машины!", "Выхожу."},
		{"Вернись в машину и вали отсюда", "Иду, иду!"},
		{"Гони! Гони!", "Еду, еду!"},
		{"Уходим!", "Я ухожу."},
		{"Поехали на пляж", "Иду, иду!"},
		{"Вали его!", "Я ухожу в укрытие."},
		{"Отвали от него.", "Ладно, ухожу."},
		{"Он сказал мне: уходи от неё", "Я пошёл домой."},
		{"Иди сюда.", "Ладно, иду."},
		{"Пошли!", "Я пошёл."},
		{"Пока.", "Ладно, ухожу."},
		{"Хватит.", "Ладно, ухожу."},
		{"Хватит на сегодня.", "Ладно, ухожу."},
		{"На сегодня всё.", "Ладно, ухожу."},
		{"Уходи! Нет, не уходи.", "Ладно, ухожу."},
		{"Вали отсюда, гони!", "Ладно, ухожу."},
		{"Садись за руль, и вали отсюда.", "Ладно, ухожу."},
		{"Уходи.", "Я ухожу? Не дождёшься. Как скажешь, конечно, но я тут."},
		{"Уходи.", "Как хочешь, а я остаюсь."},
		{"Уходи.", "Увидимся? Никуда я не денусь."},
		{"Уходи.", "Прости, братан. Пока."},
		{"Уходи.", "Ещё чего. Бывай."},
		{"Свали его!", "Ладно, ухожу."},
		{"Выходи из машины, вали отсюда.", "Ухожу."},
		{"Убирайся! Вон из машины!", "Ухожу."},
		{"Вылезай из тачки. Уходи.", "Ухожу."},
		{"Выйди из автомобиля. Уходи.", "Ухожу."},
		{"Мне не нужен.", "Как скажешь."},
		{"Нет, не нужны.", "Как хочешь."},
		{"Уходите.", "Не дождётесь. Увидимся."},
	}
	for _, c := range no {
		if dismissedAndAgreed(c[0], c[1]) {
			t.Errorf("a leaving: %q / %q", c[0], c[1])
		}
	}
}

func Test_RUORD_122_CompanionLeaves(t *testing.T) {
	id := partyPerson(t, true)
	talkAI(t, func(string) string { return "Ладно, ухожу." })
	updateConfig(func(c *Config) { c.ActionsEnabled = true })
	partySay("player", id, "Уходи.")
	npcRespondT(id, "player", playerName()+` says to you: "Уходи."`, 0, &SpeechTurn{})
	for end := time.Now().Add(30 * time.Second); npcSnapshot(id).Following; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("still follows after agreeing to leave")
		}
	}
}
