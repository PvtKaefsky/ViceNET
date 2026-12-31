package main

import (
	"slices"
	"strings"
	"testing"
)

// actOrders holds what the player says and, after the bar, the actions of which one must be offered.
const actOrders = `Поставь метку на карте|ChangeDestination
Вбей адрес в навигатор|ChangeDestination,SetRideDestination
Иди за мной|FollowPlayer,BecomeCompanion,ComeAlong
Пойдём со мной|FollowPlayer,BecomeCompanion,ComeAlong
Жди здесь|WaitHere,Wait
Подожди в машине|WaitInCar
Сними куртку|TakeOffClothes,ChangeOutfitItem
Надень красное платье|WearClothes,ChangeOutfitItem
Переоденься во что-нибудь сексуальное|ChangeOutfit
Дай мне свой пистолет|GiveItemToPlayer
Держи, возьми мои очки|AcceptItemFromPlayer
Иди работать ко мне|HireNPC
Ты уволен|FireNPC
Дашь свой номер?|GiveContactToPlayer
Садись на стул|SitDown,FindSeat
Встань|StandUp
Садись в машину|GetInPlayerVehicle,GetInCar
Подвези меня|GiveRide
Ты за рулём|DrivePlayerCar,TakeDriverSeat,DriveUsThere
Вылезай из машины|LeaveVehicle,StepOutOfCar
Давай сходим куда-нибудь вечером|PlanHangout,CreateHangoutQuest
Пойдёшь со мной на свидание?|PlanHangout,MeetPlayer
Позови подругу|BringFriend
Бей его!|AttackTarget
Успокойся|CalmDown,StandDown
Обними меня|PairedAnimWithPlayer
Возьми меня за руку|HoldHands
Руки вверх!|HandsUp
Брось оружие|DropYourGun
Скинь мне сотню на телефон|BuckPlayer
Вот тебе двести баксов|AcceptBuck
Станцуй для меня|PerformActivity,LocalInteraction
Иди домой|StopFollowing
Угони вон ту машину|HijackCarForPlayer,HijackNearestCar
Отпустите меня, офицер|ClearWantedLevel
Покажи ствол|ShowWeapon
Сколько мы заработали? Давай выручку|CollectEarnings
Поднимаю тебе зарплату до трёхсот|GiveRaise
Раздевайся|RemoveOutfit,TakeOffClothes
Надень рабочую форму|FixRoleOutfit
Проложи маршрут до бара|ChangeDestination,SetRideDestination
Отметь на карте, где это|ChangeDestination
Давай за мной, быстро|FollowPlayer,BecomeCompanion,ComeAlong
Побудешь со мной сегодня?|BecomeCompanion
Постой тут минутку|WaitHere,Wait
Останься в тачке|WaitInCar
Скинь пиджак, жарко же|TakeOffClothes,ChangeOutfitItem
Примерь эти джинсы|WearClothes,ChangeOutfitItem
Смени прикид|ChangeOutfit
Одолжи мне зажигалку|GiveItemToPlayer
На, держи пиво|AcceptItemFromPlayer
У меня есть для тебя работа|HireNPC
Мне нужен бармен, хочешь ко мне в клуб?|HireNPC
Можешь собирать вещи, ты больше здесь не работаешь|FireNPC
Как мне с тобой связаться?|GiveContactToPlayer
Присядь рядом|SitDown,FindSeat
Поднимайся|StandUp
Запрыгивай, поехали|GetInPlayerVehicle,GetInCar
Можешь меня подбросить до пляжа?|GiveRide
Садись за руль|DrivePlayerCar,TakeDriverSeat,DriveUsThere
Выходи из тачки|LeaveVehicle,StepOutOfCar
Мне скучно, давай что-нибудь придумаем|PlanHangout,CreateHangoutQuest
Может, поужинаем вместе в пятницу?|PlanHangout,MeetPlayer
Познакомь меня со своими друзьями|BringFriend,PlanHangout
Мочи этого козла|AttackTarget
Остынь, никто тебя не тронет|CalmDown,StandDown
Поцелуй меня|PairedAnimWithPlayer
Дай пять!|PairedAnimWithPlayer
Стоять, руки за голову|HandsUp
Пушку на землю, живо|DropYourGun
Верни мне долг|BuckPlayer
Я тебе переведу пять сотен|AcceptBuck
Закури со мной|PerformActivity,LocalInteraction
Можешь идти, дальше я сам|StopFollowing
Достань мне тачку|HijackCarForPlayer,HijackNearestCar
Давай договоримся, командир|ClearWantedLevel
Встретимся завтра у клуба|MeetPlayer
Дай номер Лены|ShareNumber
Останови машину, я выйду|StepOutOfCar,LeaveVehicle,SetRideDestination
Теперь ты охранник, а не бармен|UpdateNPCRole
Позови их ещё раз|RecallQuestParticipants
Он так и не пришёл|ResumeQuestVisit
Гость так и не появился|ResumeQuestVisit
Где все?|LocateQuestParticipants,RecallQuestParticipants
А где твои друзья?|LocateQuestParticipants,RecallQuestParticipants
Что нам теперь делать?|ClarifyQuestObjective
Можно поговорить с менеджером?|CallWorkplaceManager
Кто здесь главный?|CallWorkplaceManager,CallWorkplaceOwner
Хочу поговорить с хозяином|CallWorkplaceOwner
Хочу купить это заведение|OfferBusinessForSale,CallWorkplaceOwner
Сколько ты хочешь за бизнес?|OfferBusinessForSale
По рукам, беру|SellBusiness
Нет, слишком дорого|DeclineBusinessOffer
Пошли, нам пора|FollowPlayer,BecomeCompanion,ComeAlong
Стой, никуда не ходи|WaitHere,Wait
Сними, пожалуйста, рубашку|TakeOffClothes,ChangeOutfitItem
Снимай кепку|TakeOffAccessory,TakeOffClothes
У тебя есть сигарета?|GiveItemToPlayer
Мы с тобой больше не работаем|FireNPC
Давай отложим на завтра|CancelHangout,ModifyHangout
Разберись с ним|AttackTarget
Вруби ему|AttackTarget
Помоги мне, меня бьют|FightAlongsidePlayer
Укради для меня вон тот байк|HijackCarForPlayer,HijackNearestCar
Давай увидимся в восемь у пляжа|MeetPlayer
Позови начальника|CallWorkplaceManager,CallWorkplaceOwner
Чей это клуб?|CallWorkplaceOwner
Напомни, что мы должны сделать?|ClarifyQuestObjective
Какая у нас задача?|ClarifyQuestObjective
Пересядь назад|SwitchSeat
Стреляй в воздух|FireWarningShots
Целься в него|AimAt
Встаньте в линию|SetFormation
Теперь это твой дом|SetHome
Подойди сюда|ApproachPlayer
Сходи посмотри, что там|GoOver
Надень то же, что на ней|CopyOutfit,WearClothes
Вызови полицию|CallPolice
Не отставай|FollowPlayer,BecomeCompanion,ComeAlong
Можно твою зажигалку?|GiveItemToPlayer
Принеси мне пиво|GiveItemToPlayer,LocalInteraction
Мне нужны люди в команду|HireNPC
Не хочешь подзаработать?|HireNPC
Как тебя найти потом?|GiveContactToPlayer
Набери мне вечером|GiveContactToPlayer
Хочу позвать тебя на ужин|PlanHangout,MeetPlayer
Возьмём с собой Рикки?|BringFriend,InviteFriendToHangout
Вот твоя доля|AcceptBuck,AcceptItemFromPlayer
Дальше я один|StopFollowing
Идёт, покупаю|SellBusiness
Кого мы ждём?|LocateQuestParticipants,RecallQuestParticipants
Нам нужен диджей|HireNPC
Ты свободен вечером?|PlanHangout,MeetPlayer
Свободен!|StopFollowing
Вот твоя куртка|AcceptItemFromPlayer
Хочешь в бар?|PlanHangout,MeetPlayer
Продай мне свой ночной клуб|OfferBusinessForSale,CallWorkplaceOwner
У тебя есть планшет?|GiveItemToPlayer
У тебя есть семьсот баксов?|GiveItemToPlayer,BuckPlayer
Дай посмотреть зажигалку|GiveItemToPlayer`

const actSmallTalk = `Привет, как дела? / Ты откуда родом? / Что думаешь о мэре? / Красивый закат сегодня / Ну и жара
Как тебя зовут? / Ты давно тут живёшь? / Смешно, ага / Да ладно тебе / Я тут мимо проходил
Здорово, как жизнь? / Ты сегодня отлично выглядишь / Как прошёл день? / Что нового? / Я устал сегодня
Ты любишь музыку? / Какой хороший вечер / Не знаю даже / Ну и ладно / Кто ты такой?
Мне здесь нравится / Это было смешно / Что ты делаешь? / Ты слышал новости? / Как настроение?
Куда смотришь? / Ничего себе / Правда? / Давно не виделись / Город сильно изменился
Ты местный? / Сколько тебе лет? / Какое твоё любимое место? / Я тебя понял / Спасибо, ты мне очень помог
Может быть, посмотрим / Тут всегда так шумно? / Красиво тут / Мне пора / Долго ты тут стоишь?
Пока, увидимся / Что случилось? / Странный он какой-то / Кто победил вчера? / Всё в порядке?
Главное, не переживай / Мне надо подумать / Эти штуки меня бесят / Ты должен это увидеть / Ты где вырос?
Ты здесь живёшь? / Я люблю кофе / Ты просто огонь / Долго ещё?
Это твоя собака? / Вот это твой район? / Дай подумать / Дай мне знать / Ты ведёшь себя странно
У тебя есть семья? / Есть у тебя дети? / У вас есть время? / Надо купить сигареты в магазине / Хочу купить пиво в баре / Где тут стоит бар?`

func actRequest(t *testing.T, said string, acts []*ActionDef) (*ctxReport, string) {
	t.Helper()
	n := NPC{ID: "ped-act", Key: "act-test", Name: "Dulce"}
	convReqMu.Lock()
	delete(convReqs, intentKeyOf(n.ID))
	convReqMu.Unlock()
	dry := 0.0
	s := &Snapshot{}
	s.Weather.Rain = &dry
	trigger := `Jason says to you: "` + said + `"`
	data := map[string]any{"Name": n.Name, "Items": "a lighter", "Trigger": trigger}
	rep := compileDialogueContext(n, s, n.ID, "player", trigger, false, false, data, acts)
	return rep, msgsText(compactDialogueMessages(n, data)) + requestNote(n.ID)
}

func Test_TALK_44_OrdersOffered(t *testing.T) {
	withLanguage(t, "ru", nil)
	lines, counts, tokens := strings.Split(actOrders, "\n"), []int{}, []int{}
	for _, l := range lines {
		said, want, _ := strings.Cut(l, "|")
		rep, text := actRequest(t, said, registeredActions())
		if !slices.ContainsFunc(strings.Split(want, ","), func(a string) bool { return strings.Contains(text, "\n- "+a+"(") }) {
			t.Errorf("%q: want one of %s, got %v", said, want, rep.Selected)
		}
		counts = append(counts, len(rep.Selected))
		tokens = append(tokens, rep.Sections["actions"]+rep.Sections["actions_required"])
	}
	t.Logf("%d lines: %d to %d actions, median %d; %d to %d tokens, median %d", len(lines),
		slices.Min(counts), slices.Max(counts), medianInt(counts), slices.Min(tokens), slices.Max(tokens), medianInt(tokens))
}

func Test_TALK_45_SmallTalkOffersNothing(t *testing.T) {
	withLanguage(t, "ru", nil)
	for _, said := range strings.Split(strings.ReplaceAll(actSmallTalk, "\n", " / "), " / ") {
		rep, _ := actRequest(t, said, registeredActions())
		slices.Sort(rep.Selected)
		if !slices.Equal(rep.Selected, []string{"BizAgreed", "BizEndTalk", "BizRefused"}) {
			t.Errorf("%q: offered %v", said, rep.Selected)
		}
	}
}

func Test_TALK_46_PlayersOwnWords(t *testing.T) {
	withLanguage(t, "ru", nil)
	for _, said := range []string{"Поставь метку на карте", "Достань мне тачку", "Кто здесь главный?"} {
		english := strings.TrimPrefix(actHeard(said), said+"; ")
		if english == "" || english == said {
			t.Fatalf("%q was not turned", said)
		}
		_, text := actRequest(t, said, registeredActions())
		if strings.Count(text, said) != 2 || strings.Contains(text, english) {
			t.Errorf("%q: the request holds %q", said, text)
		}
	}
}

func Test_TALK_47_WeatherAndThings(t *testing.T) {
	withLanguage(t, "ru", nil)
	for _, c := range []struct {
		said            string
		weather, things bool
	}{{"Дождь собирается?", true, false}, {"Под таким ветром и на солнце?", true, false}, {"Что у тебя в карманах?", false, true}, {"Как дела?", false, false}} {
		_, text := actRequest(t, c.said, nil)
		if got := strings.Contains(text, "NOT raining"); got != c.weather {
			t.Errorf("%q: weather %v, want %v", c.said, got, c.weather)
		}
		if got := strings.Contains(text, "carrying: a lighter"); got != c.things {
			t.Errorf("%q: things %v, want %v", c.said, got, c.things)
		}
	}
}

func Test_ActionWords_Conversation(t *testing.T) {
	withLanguage(t, "ru", nil)
	acts := realActs(t, companionInCar...)
	n := NPC{ID: "ped-act", Key: "act-test", Name: "Dulce", History: []Line{{Speaker: "Jason", Text: "Надень красное платье"}}}
	convReqMu.Lock()
	delete(convReqs, intentKeyOf(n.ID))
	convReqMu.Unlock()
	if sel, _, _, _ := retrieveActions(n, n.ID, "player", "Ну так что?", acts, "", nil, profStandard); !hasAct(sel, "WearClothes") {
		t.Errorf("the earlier line does not count: %v", names(sel))
	}
	if sel, _ := rankActions(acts, "Мы едем в бар? Садись, поехали, веди сам", nil, profStandard); !hasAct(sel, "DriveToLocation") {
		t.Errorf("a reply without an action finds %v", names(sel))
	}
}

func Test_ActionWords_OtherLanguage(t *testing.T) {
	withLanguage(t, "en", nil)
	if got := actHeard("Садись в машину"); got != "Садись в машину" {
		t.Errorf("turned into %q", got)
	}
}

func Test_TALK_51_PoliceCalledOff(t *testing.T) {
	withLanguage(t, "ru", nil)
	s := snap()
	s.Player.Wanted = 2
	if !actionByName("CallOffPolice").eligible(Ped{ID: "ped-act"}, NPC{Key: "act-test", Occupation: "Mayor"}, s) {
		t.Fatal("a mayor may not call off the police")
	}
	for _, said := range []string{"Отзови копов", "Сделай так, чтобы полиция от меня отстала"} {
		if rep, text := actRequest(t, said, registeredActions()); !strings.Contains(actHeard(said), "call off the police, drop the chase") || !strings.Contains(text, "\n- CallOffPolice(") {
			t.Errorf("%q: %q, offered %v", said, actHeard(said), rep.Selected)
		}
	}
	if got := actHeard("Вызови полицию"); strings.Contains(got, "call off") {
		t.Errorf("a call to the police gives %q", got)
	}
}

func Test_TALK_52_WhoseBusinessIsSold(t *testing.T) {
	withLanguage(t, "ru", nil)
	const sold, bought = "sell you my", "buy the business you own"
	for _, c := range []struct {
		said, words, others string
		acts                []string
	}{
		{"Продаю тебе это здание за миллион", sold, bought, []string{"BuyFromPlayer"}}, {"Купи у меня этот бар", sold, bought, []string{"BuyFromPlayer"}},
		{"Хочешь купить мой бар?", sold, bought, []string{"BuyFromPlayer"}}, {"Хочешь купить у меня бар?", sold, bought, []string{"BuyFromPlayer"}},
		{"Продай мне бар", bought, sold, []string{"OfferBusinessForSale", "CallWorkplaceOwner"}}, {"Хочу купить твой бар", bought, sold, []string{"OfferBusinessForSale", "CallWorkplaceOwner"}},
	} {
		heard := actHeard(c.said)
		if !strings.Contains(heard, c.words) || strings.Contains(heard, c.others) {
			t.Errorf("%q gives %q", c.said, heard)
		}
		rep, text := actRequest(t, c.said, registeredActions())
		if !slices.ContainsFunc(c.acts, func(a string) bool { return strings.Contains(text, "\n- "+a+"(") }) {
			t.Errorf("%q: want one of %v, got %v", c.said, c.acts, rep.Selected)
		}
	}
	for _, said := range []string{"Продам тебе пиво в баре", "Хочешь мой дом посмотреть?", "Хотите наш клуб посетить?", "Я не продаю свой бар"} {
		if got := actHeard(said); strings.Contains(got, sold) {
			t.Errorf("%q gives %q", said, got)
		}
	}
	if got := actHeard("Хочешь мой бар?"); !strings.Contains(got, sold) {
		t.Errorf("the player's bar offered gives %q", got)
	}
}

func Test_TALK_53_SlowDance(t *testing.T) {
	withLanguage(t, "ru", nil)
	const said = "Потанцуем медленный танец"
	acts := registeredActions()
	for i, a := range acts {
		if a.Name == "PairedAnimWithPlayer" {
			dances := *a
			dances.Params = `{"anim": "one of: hug, kiss` + danceOffer() + `"}`
			acts[i] = &dances
		}
	}
	if rep, text := actRequest(t, said, acts); !strings.Contains(actHeard(said), "slow dance") || !strings.Contains(text, "\n- PairedAnimWithPlayer(") {
		t.Errorf("%q, offered %v", actHeard(said), rep.Selected)
	}
	if got := actHeard("Станцуй для меня"); strings.Contains(got, "slow dance") {
		t.Errorf("any dance gives %q", got)
	}
}

func Test_TALK_60_MeetingAtAnOwnPlace(t *testing.T) {
	withLanguage(t, "ru", nil)
	const english = "meet the player at my office"
	for _, said := range []string{"Давай обсудим это в моём клубе", "Жду тебя в штабе вечером", "Привези Майка на мой склад", "Собери всех в моём клубе", "Поговорим у меня дома", "Встретимся в моём офисе",
		"В моём другом доме поговорим"} {
		rep, text := actRequest(t, said, registeredActions())
		if !strings.Contains(actHeard(said), english) || !strings.Contains(text, "\n- ArrangeMeeting(") {
			t.Errorf("%q: %q, offered %v", said, actHeard(said), rep.Selected)
		}
	}
	for _, said := range []string{"Вчера в моём доме был пожар", "Пойдём в бар", "Нарисуй мне дом", "Встретимся в модном клубе", "Встретимся у нашего друга дома"} {
		if got := actHeard(said); strings.Contains(got, english) {
			t.Errorf("%q gives %q", said, got)
		}
	}
}

func Test_TALK_64_NewOrdersOffered(t *testing.T) {
	withLanguage(t, "ru", nil)
	for said, want := range map[string]string{
		"Садись вперёд": "SetCarSeat", "Садись назад": "SetCarSeat", "Просто покатаемся": "CruiseAround", "Езжай быстрее": "DriveFaster",
		"Помедленнее": "DriveSlower", "Отвези нас на своей машине": "DriveTheirCar", "Газу!": "FloorIt", "Дай я поведу": "GiveWheel",
		"Езжай на красный": "IgnoreLights", "Соблюдай светофоры": "ObeyLights", "Останови здесь": "PullOver", "Пригони мою машину": "CompanionBringMyCar",
		"Садись за руль": "CompanionTakeWheel", "Вернись ко мне": "CompanionComeBack", "Пообщайся с людьми": "Mingle", "Займись своими делами": "Sandbox",
	} {
		if rep, text := actRequest(t, said, registeredActions()); !strings.Contains(text, "\n- "+want+"(") {
			t.Errorf("%q: want %s, got %v", said, want, rep.Selected)
		}
	}
}

func Test_TALK_65_GunOrdersOffered(t *testing.T) {
	withLanguage(t, "ru", nil)
	for said, want := range map[string][]string{"Убери пушку": {"HolsterWeapon"}, "Достань пушку": {"DrawWeapon", "ShowWeapon"}, "Брось пушку": {"DropYourGun"}} {
		rep, text := actRequest(t, said, registeredActions())
		for _, a := range want {
			if !strings.Contains(text, "\n- "+a+"(") {
				t.Errorf("%q: want %s, got %v", said, a, rep.Selected)
			}
		}
	}
}

func Test_GUN_12_HolsterAndDraw(t *testing.T) {
	withLanguage(t, "ru", nil)
	p, _ := gunScene(t, "7", true)
	n := npcSnapshot(p.ID)
	if _, err := metaSet(n.Key, weaponGameField, "Pistol", true); err != nil {
		t.Fatal(err)
	}
	offered := func(said, action string) bool {
		_, text := actRequest(t, said, eligibleFor(p.ID))
		return strings.Contains(text, "\n- "+action+"(")
	}
	change := func(armed, combat bool) {
		s := *currentWorld()
		s.Peds = slices.Clone(s.Peds)
		for i := range s.Peds {
			if s.Peds[i].ID == p.ID {
				s.Peds[i].Armed, s.Peds[i].Combat = armed, combat
			}
		}
		setWorld(&s)
	}
	for _, order := range []string{"Nice weather", "Стреляй в него!"} {
		notePlayerOrder(order)
		change(true, false)
		if !offered("Убери пушку", "HolsterWeapon") {
			t.Errorf("after %q: no HolsterWeapon", order)
		}
		change(false, false)
		if !offered("Достань пушку", "DrawWeapon") {
			t.Errorf("after %q: no DrawWeapon", order)
		}
	}
	change(true, true)
	if offered("Убери пушку", "HolsterWeapon") {
		t.Error("a fighting companion is offered HolsterWeapon")
	}
}
