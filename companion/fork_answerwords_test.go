package main

import (
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func answKind(kind string) *regexp.Regexp {
	for _, k := range hangoutKindWords {
		if k.kind == kind {
			return k.said
		}
	}
	return nil
}

func Test_RUORD_8_AnswersAndOrders(t *testing.T) {
	for _, c := range []struct {
		name    string
		either  []*regexp.Regexp
		yes, no []string
	}{
		{"ipYesRe", []*regexp.Regexp{ipYesRe}, []string{"Да, конечно, помогу.", "Ладно, сделаю.", "Без проблем.", "Нет проблем.", "Договорились.", "Берусь.", "Yeah, sure, I'll help."}, []string{"Расскажи подробнее.", "А что случилось?", "Нет, не могу.", "Конечно, нет."}},
		{"ipNoRe", []*regexp.Regexp{ipNoRe}, []string{"Нет, извини, не могу.", "Не сейчас.", "Найди кого-нибудь другого.", "Мне некогда.", "No, sorry, I can't."}, []string{"Да, помогу.", "Конечно."}},
		{"hangoutYesRe", []*regexp.Regexp{hangoutYesRe}, []string{"Да, поехали.", "Звучит отлично.", "Я за.", "Почему бы и нет?", "Давай так и сделаем.", "Организуй.", "Да, организуй", "Договаривайся.", "Давай устраивай.", "Забронируй.", "Звучит идеально.", "Yeah, let's go."}, []string{"Нет, не сегодня.", "Куда поедем?", "Подожди.", "Не организуй.", "Организуй мне встречу с Рэем.", "Договаривайся, но не сегодня.", "Не звучит идеально."}},
		{"hangoutPreYesRe", []*regexp.Regexp{hangoutPreYesRe}, []string{"На твой выбор.", "Удиви меня.", "Мне всё равно, решай ты.", "Surprise me."}, []string{"Нет, не сегодня.", "Куда поедем?", "Подожди."}},
		{"hangoutNoRe hangoutNoStartRe", []*regexp.Regexp{hangoutNoRe, hangoutNoStartRe}, []string{"Нет, не сегодня.", "Может, в другой раз.", "Я пас.", "Забудь.", "Неа.", "No, not tonight."}, []string{"Да, поехали.", "Нет проблем, поехали."}},
		{"hangoutEndRe hangoutOffRe", []*regexp.Regexp{hangoutEndRe, hangoutOffRe}, []string{"Мне пора, давай на сегодня закончим.", "Отменяется, не смогу.", "Я домой.", "Давай закончим этот вечер.", "Прогулка отменяется.", "I gotta go, let's call it a night."}, []string{"Куда дальше?", "Не отменяй.", "Поехали домой ко мне."}},
		{"hangoutAskRe hangoutPlanRe", []*regexp.Regexp{hangoutAskRe, hangoutPlanRe}, []string{"Хочешь потусоваться?", "Чем займёмся?", "Мне скучно.", "Поехали куда-нибудь.", "Придумай что-нибудь.", "Спланируй вечер.", "Wanna hang out?"}, []string{"Чем ты занималась вчера?", "Что случилось?"}},
		{"hangoutGoRe", []*regexp.Regexp{hangoutGoRe}, []string{"Поехали.", "Прямо сейчас.", "Let's go."}, []string{"Чем ты занималась вчера?", "Что случилось?"}},
		{"hangoutKindWords food", []*regexp.Regexp{answKind("food")}, []string{"Поехали за пиццей.", "Я голодная.", "Let's get pizza."}, []string{"Поехали.", "Как дела?"}},
		{"hangoutKindWords drinks", []*regexp.Regexp{answKind("drinks")}, []string{"Пойдём выпьем.", "Хочу танцевать.", "Let's grab a drink."}, []string{"Поехали.", "Как дела?"}},
		{"hangoutKindWords coffee", []*regexp.Regexp{answKind("coffee")}, []string{"Выпьем кофе?", "Coffee?"}, []string{"Поехали.", "Как дела?"}},
		{"hangoutKindWords beach", []*regexp.Regexp{answKind("beach")}, []string{"Поехали на пляж.", "Let's hit the beach."}, []string{"Поехали.", "Как дела?"}},
		{"hangoutKindWords scenic", []*regexp.Regexp{answKind("scenic")}, []string{"Покатаемся?", "Посмотрим закат.", "Let's watch the sunset."}, []string{"Поехали.", "Как дела?"}},
		{"hangoutKindWords theater", []*regexp.Regexp{answKind("theater")}, []string{"Пойдём в кино.", "Let's see a movie."}, []string{"Поехали.", "Как дела?"}},
		{"hangoutKindWords shopping", []*regexp.Regexp{answKind("shopping")}, []string{"Поедем по магазинам.", "Let's go shopping."}, []string{"Поехали.", "Как дела?"}},
		{"bizStrongYesRe bizYesRe", []*regexp.Regexp{bizStrongYesRe, bizYesRe}, []string{"Хорошо, я согласен.", "Идёт.", "Я в деле.", "Вот деньги.", "Я заплачу.", "Беру.", "Yes, we have a deal.",
			"Мы заинтересованы", "Нас это интересует", "Мне интересно", "Меня это интересует", "Подписываю договор", "Мы подпишем", "Звучит отлично", "Годится",
				"Мы заинтересованы в этом.", "Мне это интересно, давайте.", "Это звучит хорошо, по рукам.", "Предложение звучит отлично."},
			[]string{"Нет, не согласен.", "Я не буду платить.", "На что я соглашаюсь?", "Мы не заинтересованы", "Мне это неинтересно", "Отлично, где подписать?",
				"Мне интересно, кто вы.", "Не звучит отлично.", "Не годится.", "Не думаю, что это звучит хорошо."}},
		{"bizSignsRe", []*regexp.Regexp{bizSignsRe}, []string{"*подписывает* Отлично", "Конечно *подписываю* это отлично", "*signs* Great"}, []string{"*отказывается подписывать*", "Где подписать?"}},
		{"bizRefusalRe", []*regexp.Regexp{bizRefusalRe}, []string{"Мы не заинтересованы", "Мне это неинтересно", "Меня это не интересует.", "No deal.", "Мы не заинтересованы в этом.", "Мы в этом не заинтересованы.", "Нас это предложение не интересует.",
			"Мы не заинтересованы в вашем предложении.", "Меня это не интересует, уходите.", "Нам это не интересно, спасибо."}, []string{"Меня не интересует, сколько это стоит.", "Мы заинтересованы", "Мне интересно"}},
		{"bizNoStartRe", []*regexp.Regexp{bizNoStartRe}, []string{"Нет, так не пойдёт.", "Ни за что.", "Не буду.", "No, not happening."}, []string{"Да, согласен."}},
		{"bizHedgeRe", []*regexp.Regexp{bizHedgeRe}, []string{"Да, но сначала скажи, кто вы.", "Может быть.", "Смотря сколько.", "Yes, but who are you?"}, []string{"Да, согласен."}},
		{"bizNegotiateRe", []*regexp.Regexp{bizNegotiateRe}, []string{"Это слишком много. Давай обсудим цену.", "Как насчёт половины?", "Могу дать двести.", "Давай дешевле.", "That's too much."}, []string{"Согласен.", "Половина людей ушла."}},
		{"bizLaterRe", []*regexp.Regexp{bizLaterRe}, []string{"Не сейчас, зайди позже.", "Мне надо подумать.", "Дай мне время.", "Приходи завтра.", "Not now, come back later."}, []string{"Сейчас.", "Позже всех пришёл Рэй."}},
		{"bizPoliceRe", []*regexp.Regexp{bizPoliceRe}, []string{"Они пойдут в полицию.", "Напишет жалобу.", "Вызовет копов.", "They go to the police."}, []string{"Они уйдут злые."}},
		{"reviveSureRe", []*regexp.Regexp{reviveSureRe}, []string{"Я всё ещё готов помочь.", "Давай сделаем это.", "Та работа ещё актуальна?", "Let's do it."}, []string{"Что за работа?", "Не хочу."}},
		{"playerPaysRe", []*regexp.Regexp{playerPaysRe}, []string{"Вот деньги.", "Держи, это тебе.", "Я заплачу.", "Возьми деньги.", "Here's the money."}, []string{"Где деньги?", "Я не буду платить."}},
		{"askAlongRe", []*regexp.Regexp{askAlongRe}, []string{"Пойдём со мной.", "Поехали со мной.", "Садись в машину.", "Хочешь со мной?", "Мне нужна твоя помощь.", "Прикрой меня.", "Работай на меня.", "Come with me."}, []string{"Я пойду один.", "Не ходи за мной.", "Кто пойдёт со мной, узнаем потом."}},
		{"yourCarRe", []*regexp.Regexp{yourCarRe}, []string{"Садись за руль моей машины.", "Ты за рулём.", "Веди мою тачку.", "Возьми мою машину.", "Drive my car."}, []string{"Садись в машину.", "Чья это машина?", "Моя машина сломалась."}},
		{"bagHoldRe", []*regexp.Regexp{bagHoldRe}, []string{"Подержи мою сумку.", "Понеси рюкзак.", "Hold my bag."}, []string{"Красивая сумка.", "Отдай мне мою сумку."}},
		{"newFriendRe", []*regexp.Regexp{newFriendRe}, []string{"Приведи кого-нибудь нового.", "Я их не знаю.", "Кого-нибудь другого.", "Позови другую подругу.", "Bring someone new."}, []string{"Приведи Рэя.", "Позови своих друзей."}},
		{"refuseRe", []*regexp.Regexp{refuseRe}, []string{"Нет.", "Ни за что, я не буду этого делать.", "Не надену.", "Забудь.", "Даже не думай.", "Не продам и за четыре миллиона.", "Я его не продам.", "Никогда не продам.", "Этот бар не продам никому.", "Не продам этот бар и за пять миллионов.", "Не продам за миллион.", "No way, I'm not doing that."}, []string{"Нет проблем, сейчас.", "Нетрудно, сейчас надену.", "Не продам дешевле четырёх миллионов.", "Не продам меньше чем за миллион.", "Я не продам его дешевле четырёх миллионов.", "Не продам этот бар меньше чем за миллион.", "Не продам за копейки, хочу пять миллионов.", "Не продам за такие деньги, только за пять."}},
		{"requestLineRe", []*regexp.Regexp{requestLineRe}, []string{"Садись в машину.", "Уходи.", "Дай мне пистолет.", "Можешь подождать?", "Ты должна уйти.", "Get in the car."}, []string{"Я сел в машину.", "Красивая машина."}},
		{"rhetoricalQ", []*regexp.Regexp{rhetoricalQ}, []string{"Да?", "Правда?", "Понимаешь?", "Ну и что?", "Верно?", "Right?"}, []string{"Ты идёшь?", "Правда, что он уехал?"}},
		{"sitSupportRe", []*regexp.Regexp{sitSupportRe}, []string{"Осторожно!", "Берегись!", "Ты в порядке?", "Ложись!", "Прикрой меня.", "Уходим!", "Watch out!"}, []string{"Ты осторожный человек.", "Привет."}},
		{"ownTopicRe", []*regexp.Regexp{ownTopicRe}, []string{"Кто владелец этого места?", "Чей это дом?", "Кто здесь главный?", "Who owns this place?"}, []string{"Где ты живёшь?"}},
		{"politicsRe", []*regexp.Regexp{politicsRe}, []string{"Что думаешь о губернаторе?", "За кого голосуешь?", "Мэр опять врёт.", "What do you think of the governor?"}, []string{"Какая вечеринка сегодня?"}},
		{"gangTopicRe", []*regexp.Regexp{gangTopicRe}, []string{"Какая банда держит этот район?", "Это чья территория?", "Кто эти люди?", "Which gang runs this block?"}, []string{"Банка пива есть?"}},
		{"opportunityAskRe", []*regexp.Regexp{opportunityAskRe}, []string{"Есть для меня работа?", "Познакомь меня с кем-нибудь.", "Кто владеет этим зданием?", "Got any work for me?"}, []string{"Как работа?"}},
		{"colleagueTopicRe", []*regexp.Regexp{colleagueTopicRe}, []string{"С кем ты работаешь?", "Кто твой начальник?", "Расскажи о коллегах.", "Who do you work with?"}, []string{"Где ты работаешь?"}},
		{"vipTalkRe", []*regexp.Regexp{vipTalkRe}, []string{"Ты знаешь кого-нибудь из властей?", "Мне нужны связи.", "Познакомь меня с владельцем.", "Do you know anyone in power?"}, []string{"Ты знаешь Рэя?"}},
		{"managerAsk", []*regexp.Regexp{managerAsk}, []string{"Позови менеджера.", "Можно поговорить с менеджером?", "Кто здесь главный?", "Кто тут старший?", "Can I talk to the manager?"}, []string{"Я работаю менеджером.", "Менеджер ушёл?"}},
		{"ownerAsk", []*regexp.Regexp{ownerAsk}, []string{"Хочу поговорить с хозяином.", "Позови владельца.", "Хочу купить это заведение.", "Продай мне этот бар.", "Кто владеет этим местом?", "Кто здесь владеет баром?", "Can I talk to the owner?"}, []string{"Хозяин был здесь вчера.", "Куплю тут пива.", "Кто владеет информацией?", "Кто здесь владеет карате?"}},
		{"ownerMeetingAsk namedOwnerInviteAsk", []*regexp.Regexp{ownerMeetingAsk, namedOwnerInviteAsk}, []string{"Можно поговорить с владельцем?", "Позови хозяина.", "Can I talk to the owner?"}, []string{"Хозяин был здесь вчера."}},
		{"ownerInviteWords", []*regexp.Regexp{ownerInviteWords}, []string{"Я ему позвоню.", "Сейчас напишу ей.", "I'll call him."}, []string{"Я не буду звонить."}},
		{"ownerInviteLater", []*regexp.Regexp{ownerInviteLater}, []string{"завтра", "через два часа", "после работы", "tomorrow"}, []string{"Хозяин был здесь вчера."}},
		{"visAskRe outfit", []*regexp.Regexp{visAskRe["outfit"]}, []string{"Классная куртка.", "Nice jacket."}, []string{"Привет."}},
		{"visAskRe vehicle", []*regexp.Regexp{visAskRe["vehicle"]}, []string{"Это твоя тачка?", "Is that your car?"}, []string{"Привет."}},
		{"visAskRe seat", []*regexp.Regexp{visAskRe["seat"]}, []string{"Присядем?", "Wanna sit?"}, []string{"Привет."}},
		{"visAskRe buy", []*regexp.Regexp{visAskRe["buy"]}, []string{"Сколько это стоит?", "How much is it?"}, []string{"Привет."}},
		{"visAskRe that", []*regexp.Regexp{visAskRe["that"]}, []string{"Что это там?", "What's that?"}, []string{"Привет."}},
		{"visAskRe place", []*regexp.Regexp{visAskRe["place"]}, []string{"Что это за место?", "What is this place?"}, []string{"Привет."}},
		{"romTalkRe", []*regexp.Regexp{romTalkRe}, []string{"Хочешь быть моей девушкой?", "Мы встречаемся?", "Ты замужем?", "Давай расстанемся.", "Я скучала.", "Do you wanna be my girlfriend?"}, []string{"Встречаемся в пять у бара.", "Где бензин?"}},
		{"romMoveRe", []*regexp.Regexp{romMoveRe}, []string{"Переезжай ко мне.", "Давай жить вместе.", "Move in with me."}, []string{"Он переехал.", "Поедем ко мне."}},
		{"romDateAskRe", []*regexp.Regexp{romDateAskRe}, []string{"Давай сходим на свидание.", "Приглашаю тебя на ужин.", "Поужинаем вместе?", "Let me take you out to dinner."}, []string{"Он на свидании."}},
		{"romBioSameRe", []*regexp.Regexp{romBioSameRe}, []string{"лесбиянка", "гей", "lesbian"}, []string{"геймер", "Он любит гейзеры."}},
		{"romBioBothRe", []*regexp.Regexp{romBioBothRe}, []string{"бисексуал", "бисексуалка", "bisexual"}, []string{"геймер", "Он любит гейзеры."}},
		{"hqYesRe", []*regexp.Regexp{hqYesRe}, []string{"Да.", "Да, согласна.", "Конечно.", "Согласен.", "Давай.", "Я за.", "Почему бы и нет?", "Yes."}, []string{"Нет.", "Конечно, нет.", "Не знаю.", "Давай не сейчас."}},
		{"hqNoRe", []*regexp.Regexp{hqNoRe}, []string{"Нет.", "Нет, не сейчас.", "Не могу.", "Не хочу.", "Никогда.", "Конечно, нет.", "Давай не сейчас.", "No."}, []string{"Да.", "Нет проблем, давай."}},
		{"bizAcceptRe", []*regexp.Regexp{bizAcceptRe}, []string{"По рукам.", "Договорились.", "Беру.", "Да, согласен.", "Идёт.", "Deal."}, []string{"Нет, спасибо.", "Слишком дорого.", "Беру паузу."}},
		{"bizRefuseRe", []*regexp.Regexp{bizRefuseRe}, []string{"Нет, спасибо.", "Слишком дорого.", "Не интересует.", "Не могу себе позволить.", "Я пас.", "No, thanks."}, []string{"Да, договорились.", "Нет проблем, беру."}},
		{"bizPayRe", []*regexp.Regexp{bizPayRe}, []string{"Вот деньги.", "Вот ваши деньги", "Держи деньги", "Забирай наличку", "Деньги у меня с собой", "Плачу сразу", "*отдаёт сумку с деньгами*", "Перевожу деньги", "У меня есть вся сумма", "Вот вся сумма наличными", "Вот деньги за бар.", "Вот деньги, держи.", "Деньги при себе.", "Кладу деньги на стол", "Держи деньги прямо сейчас", "Here's the money."}, []string{"Вот это да", "Где мои деньги?", "У меня нет денег", "Держи меня в курсе", "Не плачу сразу", "Не бери деньги", "Деньги тут ни при чём", "Деньги у меня украли", "Отдай мне мои деньги", "Вот деньги я тебе не отдам.", "Вот деньги, а бар мне не нужен.", "Вот деньги, но не тебе.", "Вот деньги за пиво", "Вот деньги?", "Держи деньги при себе.", "Кладу деньги обратно в карман", "У меня есть деньги, но не на это"}},
		{"bizBuyAsk", []*regexp.Regexp{bizBuyAsk}, []string{"Я хочу купить этот бар", "Сколько вы хотите за бар?", "Продай мне это место", "Какая цена?", "Назови цену", "За сколько продашь?", "Сколько стоит?", "How much for the place?"}, []string{"Сколько времени?", "Я купил пиво", "Как дела?"}},
		{"bizWithBuildingRe", []*regexp.Regexp{bizWithBuildingRe}, []string{"вместе со зданием", "за бизнес и здание", "с помещением", "с землёй и постройкой", "За бизнес и здание четыре миллиона", "За бизнес и здание прошу 4 миллиона", "Пять миллионов, включая здание", "Плюс здание", "Мне с помещением дороже", "the building included"}, []string{"за сам бизнес", "без здания", "Здание не моё", "Четыре миллиона, и здание не продаётся", "Бизнес и здание отдельно", "Четыре миллиона, не включая здание", "Только бизнес, не вместе со зданием.", "Четыре миллиона, не со зданием", "Четыре миллиона, и здание остаётся за мной", "Четыре миллиона, и здание моё", "Четыре миллиона, и здание, увы, не моё.", "Четыре миллиона и здание ни при чём"}},
		{"listenStepRe", []*regexp.Regexp{listenStepRe}, []string{"Выслушай Джимми", "Послушай предложение Рэя", "Дай ему объяснить", "Выслушать её историю", "Listen to Jimmy"}, []string{"Поговори с Рэем о долге", "Прослушай запись на диктофоне"}},
		{"bizTalkRe", []*regexp.Regexp{bizTalkRe}, []string{"Кто здесь хозяин?", "Позови менеджера", "Кто тут главный?", "Кто здесь главный у вас?", "Ты здесь главная?", "Я хочу купить этот бар", "Кто владелец?", "Продай мне бар", "Who's the owner?"}, []string{"Который час?", "Я бы выпил пива", "Здесь главная проблема в деньгах"}},
		{"workRoleEvidence", []*regexp.Regexp{workRoleEvidence}, []string{"Пекарь", "Продавец-консультант", "Кондитер", "Бармен", "Работает в пекарне", "Baker"}, []string{"Врач", "Прохожий"}},
		{"swayOccupationRe", []*regexp.Regexp{swayOccupationRe}, []string{"Мэр Вайс-Сити", "Окружной судья", "Прокурор округа", "Шериф", "Начальник полиции", "Заместитель мэра", "Mayor"}, []string{"Повар", "Врач", "Прохожий", "Помощник прокурора", "Секретарь мэра", "Мэрия, уборщик"}},
		{"meetAskRe", []*regexp.Regexp{meetAskRe}, []string{"Можем встретиться?", "Забери меня.", "Приезжай вечером.", "Ты где?", "Can we meet?"}, []string{"Как дела?", "Не знаю."}},
		{"meetReplyRe", []*regexp.Regexp{meetReplyRe}, []string{"Уже еду.", "Буду через десять минут.", "Жду у входа.", "I'm on my way."}, []string{"Как дела?", "Не знаю."}},
		{"greetRe", []*regexp.Regexp{greetRe}, []string{"Привет!", "Спасибо, пока.", "Hey, thanks."}, []string{"Привет, поехали в доки за товаром."}},
		{"historyRe", []*regexp.Regexp{historyRe}, []string{"Помнишь, что было вчера?", "Как мы познакомились?", "Do you remember what happened?"}, []string{"Поехали."}},
		{"taskRe", []*regexp.Regexp{taskRe}, []string{"Сколько ты хочешь за работу?", "Надень платье.", "Дай мне номер.", "Put on the dress."}, []string{"Как настроение?"}},
		{"groupWords", []*regexp.Regexp{groupWords}, []string{"Эй, вы все!", "Ребята, сюда.", "You guys, come here."}, []string{"Вы Рэй?"}},
		{"followUpRe", []*regexp.Regexp{followUpRe}, []string{"Ну что, сделал?", "Он ещё там?", "Давай же.", "So, did you do it?"}, []string{"Привет."}},
		{"claimDoneRe", []*regexp.Regexp{claimDoneRe}, []string{"Готово.", "Отметил на карте.", "Скинул тебе.", "Done."}, []string{"Ещё не готово.", "Нет."}},
		{"agreeReplyRe", []*regexp.Regexp{agreeReplyRe}, []string{"Хорошо, сейчас.", "Понял.", "Okay, got you."}, []string{"Ещё не готово.", "Нет."}},
		{"commitRe", []*regexp.Regexp{commitRe}, []string{"Я сейчас подойду.", "Поехали.", "Запрыгивай.", "Держи.", "I'll be right there."}, []string{"Не знаю."}},
		{"vehicleTopicRe", []*regexp.Regexp{vehicleTopicRe}, []string{"Угони мне тачку.", "Steal me a car."}, []string{"Как дела?"}},
		{"envTopicRe", []*regexp.Regexp{envTopicRe}, []string{"Присядь на скамейку.", "Sit on the bench."}, []string{"Как дела?"}},
		{"numberTopicRe", []*regexp.Regexp{numberTopicRe}, []string{"Какой у тебя номер?", "What's your number?"}, []string{"Как дела?"}},
		{"diaryAskRe", []*regexp.Regexp{diaryAskRe}, []string{"Как ты себя чувствуешь?", "О чём думаешь?", "Всё ещё злишься?", "How are you feeling?"}, []string{"Поехали."}},
		{"askOffRe", []*regexp.Regexp{askOffRe}, []string{"Не здесь.", "Отстань.", "Убери руки.", "Я на работе.", "Not here."}, []string{"Иди сюда."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			any := regexp.MustCompile(answEither(c.either))
			checkLines(t, any, true, c.yes...)
			checkLines(t, any, false, c.no...)
		})
	}
}

func answEither(list []*regexp.Regexp) string {
	s := list[0].String()
	for _, re := range list[1:] {
		s = "(?:" + s + ")|(?:" + re.String() + ")"
	}
	return s
}

func Test_RUORD_8_MoreAnswerWords(t *testing.T) {
	for _, c := range []struct {
		name    string
		re      *regexp.Regexp
		yes, no []string
	}{
		{"goTalkWhyRe", goTalkWhyRe, []string{"спросить его о машине", "ask him about the car"}, []string{"забрать машину"}},
		{"askBadRe", askBadRe, []string{"*отталкивает тебя*", "*отшатывается*", "*качает головой*", "*вытирает губы*", "*pushes you off*"}, []string{"*улыбается*", "*кивает головой*", "*smiles*"}},
		{"topicWordAny", topicWordAny, []string{"Где мои деньги?", "Ты мне должен.", "Where's my money?"}, []string{"Красивый закат.", "Ты должна прийти.", "Он в долгой поездке."}},
		{"groupFollowup", groupFollowup, []string{"Давай с девчонками.", "Где встретимся?", "The girls, maybe drinks"}, []string{"Ясно.", "Красивая машина."}},
		{"nearTextClaim", nearTextClaim, []string{"Я позади тебя."}, []string{"За тебя!", "Я тут подумал о нас."}},
		{"hangoutEndRe", hangoutEndRe, []string{"Давай в другой раз."}, []string{"Мы вернулись домой."}},
		{"hangoutOffRe", hangoutOffRe, []string{"Отменяется, не смогу.", "Давай закончим этот вечер.", "Прогулка отменяется.", "Расходимся по домам уже.", "Давай отменим нашу встречу.", "Давай отменим эту поездку.", "Let's end the night."}, []string{"Мне пора.", "Не отменяй.", "Давай отменим заказ.", "Хватит этот вечер портить.", "Достаточно на сегодня стрельбы.", "Мы расходимся во мнениях.", "На сегодня хватит стрельбы.", "Расходимся по машинам, погнали."}},
		{"bizYesRe", bizYesRe, []string{"Конечно, без проблем.", "Легко.", "Sure."}, []string{"Ладно", "Конечно, нет.", "Да нет, спасибо"}},
		{"ownerMeetingAsk", ownerMeetingAsk, []string{"Можно поговорить с владельцем?", "Позови хозяина.", "Can I meet the owner?"}, []string{"Хозяин был здесь вчера."}},
		{"namedOwnerInviteAsk", namedOwnerInviteAsk, []string{"Позови Рэя.", "Свяжись с ним.", "Call Ray."}, []string{"Рэй был здесь вчера."}},
		{"hqYesRe", hqYesRe, []string{"Можно, конечно.", "Ладно тогда.", "Ну да, конечно", "Нет вопросов."}, []string{"Да нет, спасибо", "Да, но не сегодня", "Хорошо выглядишь", "Можно вопрос?", "Идёт дождь", "Конечно же, нет.", "Конечно же нет.", "Конечно же не буду.", "Да ладно!", "Можно, я подумаю?", "Можно... я подумаю"}},
		{"hqNoRe", hqNoRe, []string{"Да нет, спасибо", "Нет времени.", "Конечно же, нет.", "Я не согласен."}, []string{"Я не могу дождаться!", "Никогда не был лучше."}},
		{"greetRe", greetRe, []string{"Да.", "Спокойной ночи.", "Привет, Рэй!", "Привет, босс."}, []string{"Привет, дай пистолет.", "Да, поехали.", "Пока не знаю.", "Рэй сказал no."}},
		{"historyRe", historyRe, []string{"Когда ты видел Рэя?", "Что случилось вчера ночью?", "Расскажи свою историю."}, []string{"Когда ты придёшь?", "Запомни это.", "Когда мы купим стол?"}},
		{"taskRe", taskRe, []string{"Ты уволен.", "Заплачу тебе завтра.", "Подвези меня.", "Встретимся у бара.", "Сколько это стоит?", "Купи мне пиво."}, []string{"Телефон не работает.", "Красивый закат.", "Пойдём купаться."}},
		{"groupWords", groupWords, []string{"Вы двое, сюда!", "Где все?", "Привет всем!"}, []string{"Всё хорошо.", "Все дороги ведут в бар.", "Где все деньги?"}},
		{"followUpRe", followUpRe, []string{"Ну?", "Ещё раз.", "Сделай это.", "Где он?", "Ну так что?"}, []string{"Надень красное платье.", "Чей это клуб?", "Где взять пиво?"}},
		{"claimDoneRe", claimDoneRe, []string{"*достаёт телефон* Готово.", "Вот, держи.", "Да, отправила тебе номер.", "Поставил метку на карте.", "Проверь карту.", "Адрес у тебя в телефоне.", "Метка на карте."}, []string{"Скоро будет готово.", "Готово?", "Отправил его домой к маме.", "Я не отметил.", "Держи дистанцию.", "У тебя в телефоне есть мой номер?", "Это моя любимая точка на карте.", "У тебя на карте этого нет."}},
		{"agreeReplyRe", agreeReplyRe, []string{"Конечно, босс.", "Уже иду.", "Я тебя подвезу.", "Секунду.", "Дам."}, []string{"Конечно, нет.", "Хорошо выглядишь.", "Сейчас не могу.", "Не сделаю.", "Рэй всё понял.", "Понял, но не могу.", "Секунду, я не расслышал.", "Вряд ли приду."}},
		{"commitRe", commitRe, []string{"Ладно, сниму куртку.", "Давай я поведу.", "Веди.", "*кивает* Пошли.", "Уже еду.", "Садитесь, подвезу.", "Пошли все вместе!", "Пошли в бар.", "Давай посмотрим.", "Сяду и подожду.", "Сейчас дам.", "Пошли выпьем.", "Пошли во двор.", "Пошли все в бар.", "Пошли все.", "И приду.", "Ладно, дам.", "Давай спасём его."}, []string{"Никуда я не поеду.", "Вчера мы поехали к морю.", "Держи себя в руках.", "Веди себя прилично.", "Не садись туда.", "Давай не будем.", "Давай потом.", "Давай сам.", "Пошли вы все к чёрту.", "Пошли все вон!", "Давай я не буду.", "Вряд ли приду.", "Тут много дам.", "Пошли все к чёрту.", "Пошли все в жопу.", "Давай совсем без этого."}},
		{"vehicleTopicRe", vehicleTopicRe, []string{"Где ключи?", "Припаркуйся тут."}, []string{"Вода холодная."}},
		{"envTopicRe", envTopicRe, []string{"Посмотри на это.", "Выпьем?", "Закурим?"}, []string{"Барбара звонила.", "Курица вкусная."}},
		{"numberTopicRe", numberTopicRe, []string{"Позвони мне.", "Как с тобой связаться?"}, []string{"Звонкий голос."}},
		{"diaryAskRe", diaryAskRe, []string{"Как ты?", "Ты в порядке?", "Что ты думаешь про нас?"}, []string{"Как ты сюда попал?"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkLines(t, c.re, true, c.yes...)
			checkLines(t, c.re, false, c.no...)
		})
	}
	if isQuestionLine("Жарко, да?") || isQuestionLine("It's hot, right?") || !isQuestionLine("Ты идёшь?") {
		t.Error("a tag question counts as a question, or a question does not")
	}
	if g := lastBagLine("Отдай мне мою сумку.") && lastBagLine("Верни рюкзак.") && lastBagLine("Дай сюда сумку.") && lastBagLine("Give me my bag back."); !g || lastBagLine("Красивая сумка.") || lastBagLine("Где твоя сумка?") {
		t.Error("a bag is not asked back, or is without asking")
	}
}

func lastBagLine(line string) bool { return bagWordRe.MatchString(line) && bagBackRe.MatchString(line) }

func Test_RUORD_8_NearClaimsInTexts(t *testing.T) {
	for line, held := range map[string]bool{"Я уже здесь, рядом с тобой.": true, "Я у твоей двери.": true, "Вижу тебя.": true, "Сижу в твоей машине.": true, "*садится в машину*": true, "I'm right here next to you.": true,
		"Я дома.": false, "Скоро буду.": false, "Я рядом с офисом.": false} {
		if got := groundPhoneReply(line, textPresence{}) != line; got != held {
			t.Errorf("%q: held back %v, want %v", line, got, held)
		}
	}
	checkLines(t, remoteTextStage, true, "садится в машину", "walks in the room")
	checkLines(t, remoteTextStage, false, "машина красивая")
}

func Test_RUORD_72_InvitedAlong(t *testing.T) {
	for line, want := range map[string]bool{"Поехали со мной.": true, "Come with me.": true, "Не ходи за мной.": false} {
		id := partyPerson(t, false)
		partySay("player", id, line)
		runAction(currentWorld(), npcSnapshot(id), "BecomeCompanion", nil)
		if got := npcSnapshot(id).Following; got != want {
			t.Errorf("%q: joined %v, want %v", line, got, want)
		}
	}
}

func Test_RUORD_73_HelpAnswered(t *testing.T) {
	id := partyPerson(t, false)
	n := npcSnapshot(id)
	for _, c := range []struct {
		line    string
		yes, ok bool
	}{{"Нет проблем.", true, true}, {"Yeah, I got you.", true, true}, {"Нет, извини, не могу.", false, true}, {"Нет, извини, не могу.", true, false}, {"Нет проблем.", false, false}, {"Расскажи подробнее.", true, false}, {"Конечно, нет.", true, false}} {
		notePlayerLineTo(id, c.line)
		if ok, why := ipAnswerOK(n, c.yes, false); ok != c.ok {
			t.Errorf("%q as yes=%v: %v %s, want %v", c.line, c.yes, ok, why, c.ok)
		}
	}
}

func Test_RUORD_74_OutingAnswered(t *testing.T) {
	for line, want := range map[string]string{"Да, поехали.": "yes", "Нет проблем, поехали.": "yes", "Нет проблем.": "yes", "Нет проблем, но не сегодня.": "no", "Нет проблем, я пас.": "no", "Нет проблем, но что там?": "", "Yeah, let's go.": "yes", "Может, в другой раз.": "no", "Not tonight.": "no", "Подожди.": ""} {
		got := ""
		if hangoutNoRe.MatchString(line) {
			got = "no"
		} else if hangoutYesRe.MatchString(line) {
			got = "yes"
		}
		if got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
	id := partyPerson(t, false)
	n := npcSnapshot(id)
	for line, want := range map[string]string{"Отменяется, не смогу.": "cancelled", "Может, в другой раз.": "cancelled", "Куда дальше?": "proposed"} {
		p := &hangoutPlan{ID: "answ74", Organizer: n.Key, Status: "proposed", Created: time.Now()}
		hgMu.Lock()
		old := hgPlans
		hgPlans = map[string]*hangoutPlan{p.ID: p}
		hgMu.Unlock()
		notePlayerLineTo(id, line)
		actionByName("CancelHangout").run(currentWorld(), n, map[string]string{})
		hgMu.Lock()
		if p.Status != want {
			t.Errorf("%q: the plan is %s, want %s", line, p.Status, want)
		}
		hgPlans = old
		hgMu.Unlock()
	}
}

func Test_RUORD_75_VisitAnswered(t *testing.T) {
	for line, want := range map[string]string{"Хорошо, я согласен.": "accept", "Да, договорились.": "accept", "Нет, так не пойдёт.": "refuse", "Да, но сначала скажи, кто вы.": "", "Могу дать двести.": "negotiate", "Это слишком много. Давай обсудим цену.": "negotiate",
		"Не сейчас, зайди позже.": "end", "Ладно": "", "Я подумаю": "end", "Ладно, я ещё подумаю над этим.": "end", "I'll think about it": "end", "И не подумаю": "", "Подумаю, кому позвонить.": "", "Нет проблем.": "", "No problem.": "", "Я подумаю, ладно?": "end", "Подумаю, хорошо?": "end", "Я подумаю и скажу.": "end", "Я подумаю над вашим предложением.": "end", "Я подумаю об этом позже.": "end", "Alright, I'll take it.": "accept", "Not now, come back later.": "end"} {
		if got := bizPlayerChoice(line); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

func Test_RUORD_76_RomanceAnswered(t *testing.T) {
	id := partyPerson(t, false)
	n := npcSnapshot(id)
	for line, want := range map[string]string{"Да, согласна.": "yes", "Нет проблем, давай.": "yes", "Yes, I'd love that": "yes", "Конечно, нет.": "no", "Нет, это не ok.": "no", "Не знаю.": "open"} {
		got := "no"
		heartsAskOpen(n, "be together", "being together", func() { got = "yes" })
		if !heartsAnswer(n.Key, line) {
			got = "open"
		}
		if got != want {
			t.Errorf("%q: %s, want %s", line, got, want)
		}
	}
	hqMu.Lock()
	delete(hqs, n.Key)
	hqMu.Unlock()
}

func answSeller(t *testing.T) NPC {
	t.Helper()
	worldTestReset(t)
	loadStaff()
	_, b := biz236Setup(t, "Answer Test Cafe", 5300, 5300)
	ps := biz236People(t, 'a', "Sam Seller")
	biz236Bind(t, b.OwnerID, ps[0])
	return npcSnapshot(ps[0].Key)
}

func answSale(t *testing.T, n NPC) WRAcquisition {
	t.Helper()
	wrMu.Lock()
	defer wrMu.Unlock()
	var last WRAcquisition
	for _, a := range wr.Acquisitions {
		if a.NegotiatorVN == n.VNID && a.ID > last.ID {
			last = *a
		}
	}
	return last
}

func Test_RUORD_77_BusinessBargained(t *testing.T) {
	n := answSeller(t)
	for _, c := range []struct {
		line, status string
		accepted     bool
	}{{"По рукам.", "accepted", true}, {"Слишком дорого.", "declined", false}, {"Беру за восемьдесят тысяч.", "offered", false}, {"Беру за тыщу.", "offered", false}, {"Да ладно!", "offered", false}, {"Беру паузу.", "offered", false}} {
		if _, err := offerBusinessForSale(n, 100000, false); err != nil {
			t.Fatal(err)
		}
		bizOfferHeard(n.Key, c.line)
		a := answSale(t, n)
		if a.Status != c.status || a.PlayerAccepted != c.accepted || a.AgreedPrice != 100000 {
			t.Errorf("%q: %s at %d, accepted %v", c.line, a.Status, a.AgreedPrice, a.PlayerAccepted)
		}
		if c.status != "offered" {
			wrMu.Lock()
			wr.Acquisitions[a.ID].Status = "declined"
			wrMu.Unlock()
		}
	}
}

func Test_RUORD_78_ClothesAskedFor(t *testing.T) {
	for line, want := range map[string]string{"Надень красную куртку.": "red jacket", "Слушай, надень красную куртку": "red jacket", "Put on the red jacket.": "red jacket", "Надень что-нибудь.": "", "Надень это, пожалуйста.": "", "Не надевай красную куртку.": "", "Красивая куртка.": "", "Надень наручники на него.": "", "Надень красную куртку на вечеринку.": "red jacket", "Надень платье и пойдём со мной.": "dress", "Надень, пожалуйста, на себя красную куртку.": "red jacket", "Надень куртку с капюшоном.": "jacket"} {
		if got := wearAsked(line); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

func Test_RUORD_79_FriendsAskedFor(t *testing.T) {
	for line, want := range map[string]int{"Возьми с собой двух друзей.": 2, "Позови троих подруг.": 3, "Позови трёх своих лучших друзей": 3, "Позови Рэя и двух друзей.": 2, "Позови, пожалуйста, своих друзей.": 2, "Пригласи на ужин друзей.": 2, "Возьми пушку и прикрой ребят.": 0, "Приведи четырёх коллег": 4, "Пригласи пять друзей": 5, "Познакомь меня с подругой.": 1, "Пригласи своих друзей.": 2, "Позови Рэя сюда.": 1, "Какая погода?": 0, "Не зови друзей.": 0, "Возьми пушку, прикрой ребят.": 0, "Напиши заявление на этих людей.": 0, "Бери машину и вали от этих людей.": 0, "Собери деньги со всех.": 0, "Возьми деньги у друга.": 0, "Bring two friends along.": 2} {
		if got := classifySocialRequest(line); got != want {
			t.Errorf("%q: %d, want %d", line, got, want)
		}
	}
	if !agreedToGroup("Да.") || agreedToGroup("Нет.") {
		t.Error("a plain yes or no to a group is misheard")
	}
}

func Test_RUORD_80_FamilyInTheBiography(t *testing.T) {
	talkPeople(t, map[string]string{"Carmen Diaz": "Кармен Диас"}, "Carmen Diaz")
	for bio, want := range map[string]string{"сирота": "orphan", "единственный ребёнок": "only child", "мать умерла": "mother died", "Его отец погиб.": "father died", "Брат умер, сестры не стало.": "brother died. sister died", "сестра Кармен": "sister Carmen", "Навещает сестру Кармен.": "sister Carmen", "У неё есть дочь Кармен.": "daughter Carmen", "Сын по имени Кармен.": "son Carmen", "Матери не стало в детстве.": "mother died", "Отца не стало три года назад.": "father died", "mother died": "mother died"} {
		if got := bioWords(NPC{Bio: &Bio{Background: bio}}); !strings.Contains(got, want) {
			t.Errorf("%q: %q, want %q in it", bio, got, want)
		}
	}
	for _, bio := range []string{"Мать живёт в Майами.", "Брат работает на пирсе.", "Мать не умерла.", "Брат не погиб, он в тюрьме.", "Едва не убили отца.", "Матери не стало легче.", "Дочь Кармен и Рэя.", "Мать Кармен.", "У сестры есть сын Кармен."} {
		if got := bioWords(NPC{Bio: &Bio{Background: bio}}); got != " "+bio+"  " {
			t.Errorf("%q: %q", bio, got)
		}
	}
}

func Test_RUORD_81_StrangerSaysBoss(t *testing.T) {
	id := partyPerson(t, false)
	lines := map[string]string{"Спасибо, босс.": "Спасибо.", "Шеф, вы идёте?": "Вы идёте?", "Да, шеф, поехали.": "Да, поехали.", "Эй, босс, как дела?": "Эй, как дела?", "Мой босс злится.": "Мой босс злится.", "Начальник уехал.": "Начальник уехал.", "Boss, you good?": "You good?"}
	for in, want := range lines {
		if got := bossOut(id, in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	loadStaff()
	k := npcSnapshot(id).Key
	staffMu.Lock()
	old := maps.Clone(staff.Employees)
	staff.Employees = map[string]*Employee{k: {Key: k, Name: "Dana Cruz", Status: "active"}}
	staffMu.Unlock()
	t.Cleanup(func() { staffMu.Lock(); staff.Employees = old; staffMu.Unlock() })
	for in := range lines {
		if got := bossOut(id, in); got != in {
			t.Errorf("an employee's %q became %q", in, got)
		}
	}
}

func Test_RUORD_82_TimesAsInEnglish(t *testing.T) {
	for ru, en := range map[string]string{"завтра в пять вечера": "tomorrow at 5 pm", "через два часа": "in two hours", "сегодня вечером": "tonight", "прямо сейчас": "right now", "через 2 часа": "in 2 hours", "завтра утром": "tomorrow morning"} {
		if got, want := followMinutes(ru, 14, 0), followMinutes(en, 14, 0); got != want {
			t.Errorf("followMinutes %q: %d, want %d", ru, got, want)
		}
		got, ok := hangoutMinutesUntil(ru, 14, 0)
		want, wok := hangoutMinutesUntil(en, 14, 0)
		if got != want || ok != wok {
			t.Errorf("hangoutMinutesUntil %q: %d %v, want %d %v", ru, got, ok, want, wok)
		}
		if got, want := hgTimeInText(ru), hgTimeInText(en); got != want {
			t.Errorf("hgTimeInText %q: %q, want %q", ru, got, want)
		}
	}
}

func Test_RUORD_86_OfferInWords(t *testing.T) {
	s := answSeller(t)
	prm := map[string]string{"price": "шестьдесят тысяч"}
	actionByName("OfferBusinessForSale").run(currentWorld(), s, prm)
	if a := answSale(t, s); a.AgreedPrice != 60000 || a.Status != "offered" {
		t.Errorf("an offer at %d, %s (%s)", a.AgreedPrice, a.Status, prm["_failed"])
	}
}

func Test_RUORD_86_SumsInWordsMoveMoney(t *testing.T) {
	id := partyPerson(t, false)
	withFakeGame(t, currentWorld())
	n := npcSnapshot(id)
	old := takeFromPlayer
	taken := 0
	takeFromPlayer = func(amount int) int { taken = amount; return payDone }
	t.Cleanup(func() { takeFromPlayer = old })
	addHistory(id, playerName(), "Вот тебе пятьсот баксов.")
	actionByName("AcceptBuck").run(currentWorld(), npcSnapshot(id), map[string]string{})
	if taken != 500 {
		t.Errorf("%d paid, want 500", taken)
	}
	before := pocketCash(n.Key)
	prm := map[string]string{"amount": "двести долларов"}
	actionByName("BuckPlayer").run(currentWorld(), n, prm)
	if got := before - pocketCash(n.Key); got != 200 {
		t.Errorf("%d received, want 200 (%s)", got, prm["_failed"])
	}
	if got := amountParam("триста долларов"); got != 300 {
		t.Errorf("a wage of %d, want 300", got)
	}
	if got := svAmount("Обещаю, я верну тебе пятьсот долларов."); got != 500 {
		t.Errorf("a debt of %d, want 500", got)
	}
}

func Test_RUORD_87_LineGoesOnWithTheTopic(t *testing.T) {
	const topic = "the shooting at the docks with Ray last night"
	for line, want := range map[string]bool{"А что было потом с Рэем?": true, "Привет.": false, "Ага.": false, "Хорошо, спасибо!": false, "Hey.": false, "What about the shooting at the docks?": true} {
		if got := topicCarried(topic, line); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
}

func Test_RUORD_88_LineNamesTheTopic(t *testing.T) {
	checkLines(t, topicWordAny, true, "Где мои деньги?", "Ты мне должен.")
	checkLines(t, topicWordAny, false, "Красивый закат.")
}

func Test_RUORD_89_GestureRefused(t *testing.T) {
	const hug = "*I give you a playful hug*"
	for reply, want := range map[string]string{"Отстань.": "", "Не здесь.": "", "*отталкивает тебя* Эй!": "", "Иди сюда.": "playful hug", "Come here.": "playful hug"} {
		if got := menuAskTaken(hug, reply, 2); got != want {
			t.Errorf("%q: %q, want %q", reply, got, want)
		}
	}
}

func Test_RUORD_90_EnglishWordInRussian(t *testing.T) {
	for _, re := range []*regexp.Regexp{greetRe, rhetoricalQ, bizNoStartRe, refuseRe, hqYesRe, hqNoRe, bizAcceptRe, bizRefuseRe} {
		checkLines(t, re, false, "Рэй сказал ok и no.")
	}
	checkLines(t, rhetoricalQ, false, "Рэй сказал right?")
	checkLines(t, plainGroupYes, false, "Да, но без Рэя.")
}

func Test_RUORD_92_OnlyAgrees(t *testing.T) {
	both := regexp.MustCompile(answEither([]*regexp.Regexp{affirmThirdRe, affirmWordRe}))
	checkLines(t, both, true, "Он прав.", "Она права, там опасно.", "Тиффани права.", "Они правы.", "Он абсолютно прав.", "Точно, босс.", "Именно, так и было.", "Согласен.", "Согласна, поехали.", "Ага, ещё бы.", "Верно.", "Факт.", "И не говори.",
		"Как он и сказал.", "Он дело говорит.", "*кивает* Да, жуть.", "She's right.")
	checkLines(t, both, false, "Ты прав.", "Вы правы, шеф.", "Я прав, вот увидишь.", "Он не прав.", "Это правда?", "Правда?", "Да?", "Он правша.", "Да ты что!", "Точно не знаю.", "Именно он это сделал.", "Согласен на всё.", "Что это было?")
}

func Test_RUORD_JoinInWhenNamed(t *testing.T) {
	talkPeople(t, map[string]string{"Tiffany Cole": "Тиффани Коул"}, "Tiffany Cole")
	if got := latinNames("Тиффани, ты слышала?"); !strings.Contains(got, "Tiffany") {
		t.Errorf("%q names nobody", got)
	}
	if got := latinNames("Ты слышала?"); got != "Ты слышала?" {
		t.Errorf("a line without a name became %q", got)
	}
}

func Test_I18N_39_MissedOutingText(t *testing.T) {
	id := partyPerson(t, false)
	old := places
	places = []Place{{Name: "Ocean Beach", X: 400}}
	t.Cleanup(func() { places = old })
	ru, ok := placeRu("Ocean Beach")
	if !ok {
		t.Fatal("no Russian name for the place")
	}
	var mu sync.Mutex
	asked := ""
	talkAI(t, func(body string) string {
		mu.Lock()
		if asked == "" {
			asked = body
		}
		mu.Unlock()
		return "Okay, I should be upset here.</think>Ну и где ты был?"
	})
	hangoutLateText(Quest{Title: "Drinks at Ocean Beach", Hangout: &HangoutInfo{Organizer: npcSnapshot(id).Key}})
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(asked, "Russian") || !strings.Contains(asked, ru) {
		t.Errorf("the request names neither the language nor %q: %s", ru, asked)
	}
	th := thread(npcSnapshot(id).Key)
	if len(th) == 0 || th[len(th)-1].Text != "Ну и где ты был?" {
		t.Errorf("the text that arrived: %+v", th)
	}
}

func Test_I18N_32_FollowUpNoticeNamesThePlace(t *testing.T) {
	n := questTextCast(t, "ru")
	g := withFakeGame(t, currentWorld())
	cfgMu.Lock()
	old := cfg.QuestsEnabled
	cfg.QuestsEnabled = false
	cfgMu.Unlock()
	t.Cleanup(func() { cfgMu.Lock(); cfg.QuestsEnabled = old; cfgMu.Unlock() })
	dupMu.Lock()
	dupSeen, recentNotes = map[string]time.Time{}, nil
	dupMu.Unlock()
	errMuteMu.Lock()
	clear(errMuted)
	errMuteMu.Unlock()
	ev := &bizEvent{UID: "BE-1", Place: "Vice Bar", Group: "Cuban crew", IDs: []string{n.ID}, Leader: n.ID, IfYes: "he pays", Result: &atomic.Int32{}}
	if err := runFollowUp(ev, &bizPrep{Outcome: "accept", Plan: "they call", State: "ready", leader: "nobody"}); err == nil {
		t.Fatal("the mission was set up")
	}
	eventually(t, "the notice names the place in Russian", 3*time.Second, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return slices.ContainsFunc(g.cmds, func(c string) bool { return strings.Contains(c, "Место: Vice Bar") })
	})
}

func Test_TALK_50_PromiseWithoutAction(t *testing.T) {
	withLanguage(t, "ru", nil)
	roles := C().Roles
	t.Cleanup(func() { updateConfig(func(c *Config) { c.Roles = roles }) })
	updateConfig(func(c *Config) { c.Roles = maps.Clone(roles) })
	var asked atomic.Int32
	withAI(t, func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.Write([]byte(`{"choices":[{"message":{"content":"WearClothes"}}]}`))
	})
	updateConfig(func(c *Config) { c.Roles["action_evaluation"] = c.Roles["meta"] })
	rest := realActs(t, "WearClothes", "SitDown", "GiveRide")
	for _, c := range []struct {
		reply, want string
		calls       int32
	}{
		{"Ладно, сейчас надену.", "WearClothes", 1}, {"Okay, I'll put it on.", "WearClothes", 1},
		{"Мне нравится этот цвет.", "", 0}, {"Нет, я не надену его.", "", 0}, {"I like that color.", "", 0},
	} {
		asked.Store(0)
		got, _ := actionFallback(NPC{ID: "ped-act", Key: "act-test", Name: "Dulce"}, `Jason says to you: "Надень красное платье"`, c.reply, rest)
		if got != c.want || asked.Load() != c.calls {
			t.Errorf("%q: action %q after %d requests, want %q after %d", c.reply, got, asked.Load(), c.want, c.calls)
		}
	}
}

func Test_RUORD_8_DealAnsweredInRussian(t *testing.T) {
	for said, want := range map[string]bool{"Мы заинтересованы": true, "*подписывает* Отлично": true, "Звучит отлично": true, "Мы не заинтересованы": false,
		"Мне это неинтересно": false, "*отказывается подписывать*": false, "Отлично, где подписать?": false} {
		if got := bizSaysYes(said); got != want {
			t.Errorf("%q says yes: %v", said, got)
		}
	}
}
