package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

var questTextRu = map[string]string{
	"GoToLocation":         "Добраться до места: {place}",
	"VisitLocation":        "Посетить место: {place}",
	"MeetNPC":              "Встретиться: {who}",
	"WaitForDuration":      "Подождать {minutes} мин",
	"RemainInArea":         "Оставаться на месте: {place}, {minutes} мин",
	"SpeakToNPC":           "Поговорить: {who}",
	"ReturnToNPC":          "Вернуться и поговорить: {who}",
	"ReportBack":           "Рассказать, как всё прошло: {who}",
	"ReportBack text":      "Написать, как всё прошло: {who}",
	"ReportBack person":    "Рассказать при встрече, как всё прошло: {who}",
	"RecruitNPC":           "Позвать с собой: {who}",
	"TransportNPC":         "Отвезти: {who}, место: {place}",
	"EscortNPC":            "Проводить без происшествий: {who}, место: {place}",
	"PersuadeNPC":          "Уговорить: {who}, цель: {goal}",
	"ObtainInformation":    "Расспросить: {who}, узнать: {info}",
	"IntroduceNPCs":        "Познакомить: {who} и {other}",
	"MakeDecision":         "Решить ({options}) и сообщить: {who}",
	"AttendEvent":          "Быть на месте: {place}, в {time}, {minutes} мин",
	"EndVisit":             "Довести визит до конца: {who}",
	"DefeatHostiles":       "Разобраться: {crew}, место: {place}",
	"SurviveEncounter":     "Выжить в стычке: {crew}, место: {place}",
	"ProtectNPC":           "Уберечь от гибели: {who}",
	"DefeatNPC":            "Вывести из строя: {who}",
	"CompleteBrawl":        "Победить в драке на кулаках: {who}",
	"LoseWantedLevel":      "Оторваться от полиции",
	"AcquireVehicle":       "Забрать машину, место: {place}",
	"AcquireVehicle own":   "Забрать машину, чья: {owner}, место: {place}",
	"DeliverVehicle":       "Пригнать машину, место: {place}",
	"ProtectVehicle":       "Доставить машину без повреждений, место: {place}",
	"KeepVehicleIntact":    "Сберечь машину",
	"AcquireItem":          "Взять: {item}, у кого: {who}",
	"DeliverItem":          "Передать: {item}, кому: {who}",
	"CollectMoney":         "Получить ${amount}, у кого: {who}",
	"TransferMoney":        "Заплатить: {who}, ${amount}",
	"CollectParticipants":  "Забрать всех участников встречи",
	"MeetGroup":            "Встретиться с компанией, место: {place}",
	"SpendTimeTogether":    "Провести время вместе, место: {place}",
	"PurchaseRefreshments": "Взять поесть или выпить, место: {place}",
	"DropOffParticipants":  "Развезти всех по домам",
	"VisitPlayer":          "Принять посетителя: {who}",
	"VisitPlayer place":    "Принять посетителя: {who}, место: {place}",
	"MeetNPC place":        "Встретиться: {who}, место: {place}",
	"MeetNPC plan":         "Встретиться: {who}. {said}",
	"MeetNPC place plan":   "Встретиться: {who}, место: {place}. {said}",
	"BusinessVisitStage":   "Деловой визит",

	"BusinessVisitStage arrive": "Узнать, чего хотят гости",
	"BusinessVisitStage hear":   "Выслушать гостей (говорить можно с любым): {said}",
	"BusinessVisitStage yes":    "Вы согласились: {said}",
	"BusinessVisitStage no":     "Вы отказались: {said}",
	"BusinessVisitStage end":    "Вы отправили гостей без ответа: {said}",
	"BusinessVisitStage depart": "Гости уходят",
	"MakeDecision visit":        "Согласиться, отказать или отправить гостей без ответа",
}

// questTextParts words, in Russian, the reasons, the progress and the outcomes that jobs and business visits put together.
// They stay out of the reviewed dictionary, whose templates match any text, a memory included.
var questTextParts = map[string]string{
	"{1} died":         "погиб персонаж {1}",
	"one of them died": "один из них погиб",
	"you missed it":    "вы опоздали",
	"you went down":    "вы не устояли",
	"you abandoned it": "вы отказались от задания",
	"cancelled":        "отменено",
	"{1} died (it was meant to be a fistfight)":                 "погиб персонаж {1} (драка должна была быть на кулаках)",
	"you pulled a gun in a fistfight":                           "в драке на кулаках вы достали оружие",
	"the car was wrecked":                                       "машина разбита",
	"the quest has no car (an AcquireVehicle step comes first)": "в задании нет машины (сначала нужен шаг AcquireVehicle)",
	"the quest has no car":                                      "в задании нет машины",
	"the car's too damaged ({1}%)":                              "машина слишком повреждена ({1}%)",
	"the car got banged up ({1}%)":                              "машина побита ({1}%)",
	"time ran out":                                              "время вышло",
	"{1} is dead":                                               "{1}: персонаж мёртв",
	"{1} isn't a person ViceNet keeps":                          "{1}: ViceNet не знает такого персонажа",
	"location {1} isn't a real place ViceNet can find":          "место {1}: ViceNet не находит его в игре",
	"no location {1} in the quest":                              "в задании нет места {1}",
	"locationKey is needed":                                     "нужен locationKey",
	"actorId is needed":                                         "нужен actorId",
	"{1} gave you {2}.":                                         "{1} передаёт вам: {2}.",
	"You gave {1} {2}.":                                         "Вы передаёте: {2}, кому: {1}.",
	"you don't have {1} yet":                                    "у вас ещё нет: {1}",
	"You paid {1} ${2}.":                                        "Вы заплатили ${2}, кому: {1}.",
	"{1} paid you ${2}.":                                        "Вам заплатили ${2}, от кого: {1}.",
	"you need ${1} on you to pay {2}":                           "нужно иметь при себе ${1}, чтобы заплатить: {2}",
	"{1} turned up: {2} Get over there; it's on your map.":      "{1} уже там: {2} Поезжайте туда, место отмечено на карте.",
	"You didn't make it. {1} Nothing was lost.":                 "Вы не приехали. {1} Потерь нет.",
	"You didn't make it. {1} It cost ${2} of the takings.":      "Вы не приехали. {1} Это стоило ${2} из выручки.",
	"{1} talked to them, and after a while they left.":          "{1}: разговор состоялся, и через некоторое время гости ушли.",
	"{1} couldn't make them go away empty-handed.":              "{1}: гости не ушли с пустыми руками.",
	"Your people there":                                         "Ваши люди на месте",
	"{1} (the manager)":                                         "{1} (управление)",
	"{1} won't be back: all {2} of them are down.":              "{1} больше не придут: все {2} повержены.",
	"{1}: {2} agreed. {3}":                                      "{1}: {2} соглашается. {3}",
	"{1}: {2} refused. {3}":                                     "{1}: {2} отказывается. {3}",
	"{1} said their piece and headed off.":                      "{1} сказали всё, что хотели, и ушли.",
	"{1} gave up waiting and headed off.":                       "{1} не дождались и ушли.",
	"{1} headed off, {2} of them fewer than they came with.":    "{1} ушли, потеряв людей: {2}.",
	"He pays ${1} and they go.":                                 "Деньги отданы (${1}), гости уходят.",
	"They pay him ${1} and go.":                                 "Гости платят ${1} и уходят.",
	"They get what they came for and go.":                       "Гости получают то, за чем пришли, и уходят.",
	"They make him regret it, right there.":                     "Гости заставляют пожалеть об этом прямо на месте.",
	"They leave angry, and it'll come back on him.":             "Гости уходят в ярости, и это ещё аукнется.",
	"They leave.":                                               "Гости уходят.",
	"{1}: {2} away":                                             "{1}: ещё {2}",
	"{1} ft":                                                    "{1} фт",
	"{1} mi":                                                    "{1} мили",
	"they aren't around":                                        "их нет рядом",
	"meet {1} at {2} ({3} away)":                                "встретиться: {1}, место: {2} (ещё {3})",
	"{1} isn't near you yet":                                    "{1}: ещё не рядом с вами",
	"{1} game minutes to go":                                    "осталось игровых минут: {1}",
	"get to {1} ({2} away)":                                     "доберитесь: {1} (ещё {2})",
	"get to {1} ({2} away): it's started":                       "доберитесь: {1} (ещё {2}), всё уже началось",
	"get to {1}":                                                "доберитесь: {1}",
	"stay at {1}: {2} game minutes to go":                       "оставайтесь на месте: {1}, осталось игровых минут: {2}",
	"at {1}: {2} game minutes to go":                            "на месте: {1}, осталось игровых минут: {2}",
	"be at {1} by {2}":                                          "будьте на месте: {1}, срок: {2}",
	"talk to {1} ({2} of {3})":                                  "поговорите: {1} ({2} из {3})",
	"Listen to {1}":                                             "Выслушайте: {1}",
	"Talk to {1} about {2}":                                     "Поговорите: {1}, тема: {2}",
	"{1}: let {2} talk to you in person ({3} of 2 lines)":       "{1}. Дайте высказаться при встрече: {2} (реплик: {3} из 2)",
	"{1}: bring it up with {2}":                                 "{1}. Начните разговор об этом: {2}",
	"{1}: ask {2} about it yourself":                            "{1}. Спросите об этом сами: {2}",
	"{1}: wait for {2}'s answer":                                "{1}. Дождитесь ответа: {2}",
	"{1}: bring up the money with {2}":                          "{1}. Заговорите о деньгах: {2}",
	"go back to {1}":                                            "вернитесь: {1}",
	"text {1} how it went":                                      "напишите, как всё прошло: {1}",
	"tell {1} in person":                                        "расскажите при встрече: {1}",
	"tell {1} how it went (text or in person)":                  "расскажите, как всё прошло: {1} (в переписке или при встрече)",
	"find them":                                                 "найдите этого человека",
	"find {1} ({2} away)":                                       "найдите: {1} (ещё {2})",
	"find {1}":                                                  "найдите: {1}",
	"get {1} to come with you":                                  "позовите с собой: {1}",
	"pick up {1} ({2} away)":                                    "заберите: {1} (ещё {2})",
	"pick up {1}":                                               "заберите: {1}",
	"drive {1} to {2} ({3} away)":                               "отвезите: {1}, место: {2} (ещё {3})",
	"drive it to {1} ({2} away)":                                "отгоните машину: {1} (ещё {2})",
	"get {1} to {2} ({3} away)":                                 "проводите: {1}, место: {2} (ещё {3})",
	"meet {1} and talk (it's handed over in person)":            "встретьтесь и поговорите: {1} (передача при встрече)",
	"meet {1}":                             "встретьтесь: {1}",
	"convince {1}: {2}":                    "уговорите: {1}, цель: {2}",
	"find out from {1}: {2}":               "расспросите: {1}, узнайте: {2}",
	"bring {1} and {2} together":           "сведите вместе: {1} и {2}",
	"decide and tell {1}: {2}":             "решите и сообщите: {1}, варианты: {2}",
	"{1} is still here":                    "{1}: всё ещё здесь",
	"wait for {1}'s visit":                 "дождитесь визита: {1}",
	"{1} of them still up":                 "на ногах ещё {1}",
	"hold out: {1} of them still up":       "продержитесь: на ногах ещё {1}",
	"keep {1} alive: {2} of them still up": "берегите: {1}, на ногах ещё {2}",
	"put {1} down":                         "выведите из строя: {1}",
	"lose the cops ({1} stars)":            "оторвитесь от полиции (звёзд: {1})",
	"keep your head down":                  "не высовывайтесь",
	"get in the car at {1}":                "сядьте в машину, место: {1}",
	"get back in the car":                  "вернитесь в машину",
	"get in the car":                       "сядьте в машину",
	"drive it carefully ({1} s)":           "ведите аккуратно ({1} с)",
	"drive it carefully":                   "ведите аккуратно",
	"you need ${1} on you":                 "нужно иметь при себе ${1}",
	"Mon {1}":                              "Пн {1}",
	"Tue {1}":                              "Вт {1}",
	"Wed {1}":                              "Ср {1}",
	"Thu {1}":                              "Чт {1}",
	"Fri {1}":                              "Пт {1}",
	"Sat {1}":                              "Сб {1}",
	"Sun {1}":                              "Вс {1}",
	"{1} AM":                               "{1} до полудня",
	"{1} PM":                               "{1} после полудня",

	"You left before it was settled; {1} went off after a while and will come back about it.":        "Вы уехали, ничего не решив. {1} через некоторое время ушли, но ещё вернутся к этому.",
	"{1}: {2} sent them off without an answer.":                                                      "{1}: {2} отправляет их без ответа.",
	"{1}: {2} pulled a gun on them; they backed off, left and called the VCPD.":                      "{1}: {2} угрожает оружием. Гости отступили, ушли и вызвали VCPD.",
	"{1} dealt with the staff and headed off without seeing {2}.":                                    "{1} обошлись разговором с персоналом и ушли. Не застали: {2}.",
	"{1} never got to talk to anyone and headed off.":                                                "{1} так ни с кем и не поговорили и ушли.",
	"{1} got caught up in a fight outside and left before anything was settled.":                     "{1} попали в драку снаружи и ушли, ничего не решив.",
	"{1}: {2} went down, and the rest of them left without finishing what they came for.":            "{1}: потери ({2}), остальные ушли, не закончив дела.",
	"Removed from the dashboard: they left.":                                                         "Визит убран на панели: гости ушли.",
	"{1} came to see you. Hear them out (talk to any of them), then agree, refuse or send them off.": "{1} пришли к вам. Выслушайте их (говорить можно с любым), потом согласитесь, откажите или отправьте прочь.",
	"What you agreed on couldn't be set up ({1}). Try again: dashboard, Intel Engine, {2}.":          "Устроить то, о чём вы договорились, не вышло. Повторите на панели: Intel Engine, {2}.",
	"{1}: the outing couldn't be put together ({2}). Ask again, or plan it from the dashboard.":      "{1}: составить план встречи не вышло. Предложите ещё раз или запланируйте её на панели.",
	"Waiting for a safe arrival. Stand on nearby pavement at {1} so the guests can reach you.":       "Гостям пока негде безопасно появиться. Встаньте поблизости на тротуаре, место: {1}.",
	"late":                               "опоздание",
	"the player":                         "игрок",
	"they get what they came for and go": "гости получают то, за чем пришли, и уходят",
	"they leave":                         "гости уходят",
	"they leave without an answer":       "гости уходят без ответа",
}

var questTextTmpls = buildTmpls(questTextParts)

// questTextInCar matches what foldCarItems adds to a car's step for a thing that lies in the car.
var questTextInCar = regexp.MustCompile(` ?\(((?:[^()]|\([^()]*\))+) is in it\)`)

// questTextFollowStep reports whether shapedFollowUp or fallbackFollowUp worded the step o of q, whole. The same jobs can
// also hold steps the AI wrote.
func questTextFollowStep(q Quest, o *QuestObjective) bool {
	if q.Source != "business:followup" {
		return false
	}
	at := ""
	if l := q.Locations[pStr(o, "locationKey")]; l != nil {
		at = regexp.QuoteMeta(l.Place)
	}
	n, _ := apiPerson(stepActor(&q, o))
	who := regexp.QuoteMeta(n.Name)
	return regexp.MustCompile(`^(?:Lose the cops|Get to ` + at + `(?: before .+ do)?|Hold out when .+ raid ` + at + `|Deal with .+ when they hit ` + at + `|` +
		who + ` \([^()]*\) comes to ` + at + `|Meet ` + who + `(?: \([^()]*\))?(?: at ` + at + `)?(?s:: .+)?)$`).MatchString(o.Description)
}

// questTextStep returns the words of the step o of q as the phone, the notices and the map show them: those of
// questTextStored, with places under their Russian names where the language is ru.
func questTextStep(q Quest, o *QuestObjective) string {
	return placesShown(questTextStored(q, o))
}

// questTextStored returns the words of the step o of q in Russian where the language is ru, else what objWords gives.
// Places keep their stored names. A step's own description is looked up in the dictionary only, apart from "Listen to" and
// a person's name. People have their display names, and what a person or the AI wrote stays as it is.
func questTextStored(q Quest, o *QuestObjective) string {
	w := objWords(q, o)
	if o == nil || curLang().Code != "ru" {
		return w
	}
	bare := *o
	bare.Description = ""
	visit := q.Source == encounterSource+":business"
	followUp := questTextFollowStep(q, o)
	worded := followUp || visit && (o.Type == "BusinessVisitStage" || o.Type == "MakeDecision")
	if o.Description != "" && !worded && w != objWords(q, &bare) && !questTextJoins(q, o) {
		if i := questTextInCar.FindStringIndex(w); i != nil && o.Type == "AcquireVehicle" {
			return firstNonEmpty(hudText(w[:i[0]]), questTextStored(q, &bare)) + questTextInCar.ReplaceAllString(w[i[0]:], " (внутри: $1)")
		}
		if strings.HasPrefix(w, "Listen to ") {
			return questTextOf(w)
		}
		return hudText(w)
	}
	form := o.Type
	_, said, _ := strings.Cut(strings.TrimSuffix(o.Description, " (talk to any of them)"), ": ")
	switch {
	case o.Type == "ReportBack" && questTextRu[o.Type+" "+pStr(o, "how")] != "":
		form += " " + pStr(o, "how")
	case o.Type == "AcquireVehicle" && pStr(o, "ownerId") != "":
		form += " own"
	case o.Type == "BusinessVisitStage" && questTextRu[o.Type+" "+pStr(o, "stage")] != "":
		form += " " + pStr(o, "stage")
	case o.Type == "MakeDecision" && visit:
		form += " visit"
	case o.Type == "VisitPlayer" && followUp:
		form += " place"
	case o.Type == "MeetNPC" && followUp:
		if l := q.Locations[pStr(o, "locationKey")]; l != nil && strings.Contains(o.Description, " at "+l.Place) {
			form += " place"
		}
		if said != "" {
			form += " plan"
		}
	}
	if v, ok := questTextFill(said); ok && visit && pStr(o, "stage") != "hear" {
		said = v
	}
	t, ok := questTextRu[form]
	if !ok {
		return w
	}
	return strings.NewReplacer(
		"{who}", questTextWho(stepActor(&q, o)),
		"{other}", questTextWho(pStr(o, "otherId")),
		"{owner}", questTextWho(pStr(o, "ownerId")),
		"{place}", questTextLabel(q, q.Locations[pStr(o, "locationKey")]),
		"{crew}", firstNonEmpty(pStr(o, "who"), "банда"),
		"{minutes}", fmt.Sprint(int(pNum(o, "minutes", 20))),
		"{time}", fmt.Sprintf("%02d:%02d", int(pNum(o, "hour", 0)), int(pNum(o, "minute", 0))),
		"{goal}", pStr(o, "goal"),
		"{info}", pStr(o, "info"),
		"{item}", pStr(o, "item"),
		"{options}", strings.Join(decisionOptions(o), " или "),
		"{amount}", commas(int(pNum(o, "amount", 0))),
		"{said}", said,
	).Replace(t)
}

// questTextSteps returns the job card's line of steps, in order, each translated on its own.
func questTextSteps(q Quest) string {
	if curLang().Code != "ru" {
		return "Job: " + questStepsWords(q)
	}
	var w []string
	for _, o := range q.Objectives {
		w = append(w, questTextStep(q, o))
	}
	return "Что сделать: " + strings.Join(w, ", затем ")
}

// questTextJoins reports whether the description of the step o of q is the one repairIntroductions words for a meeting
// with somebody the player knows.
func questTextJoins(q Quest, o *QuestObjective) bool {
	n, ok := apiPerson(stepActor(&q, o))
	return ok && o.Type == "MeetNPC" && o.Description == "Join "+n.Name+" at the agreed spot."
}

func questTextWho(id string) string {
	if n, ok := apiPerson(id); ok {
		return displayName(n.Name)
	}
	return "этот человек"
}

// questTextPlace returns the place l of a job, which may be nil, as the job card shows it: what questTextLabel gives,
// under its Russian name where the language is ru.
func questTextPlace(q Quest, l *QuestLocation) string {
	return placesShown(questTextLabel(q, l))
}

// questTextLabel returns the label of a job's place l, which may be nil. In Russian, only the labels ViceNet words itself
// are translated: the one of no named place, and a person's home.
func questTextLabel(q Quest, l *QuestLocation) string {
	if l != nil && curLang().Code != "ru" {
		return l.Label
	}
	if l == nil || l.Label == "the spot" {
		return "указанная точка"
	}
	if name, ok := strings.CutSuffix(l.Label, "'s place"); ok && strings.EqualFold(l.LocationType, "home") {
		if n, ok := apiPerson(firstNonEmpty(l.ActorID, q.GiverID)); ok && strings.HasPrefix(n.Name, name) {
			return "дом (" + displayName(n.Name) + ")"
		}
	}
	return l.Label
}

// questTextClock returns the running game minute m as a day and a time: 24-hour with a Russian day in Russian, else what
// gameMinuteClock gives.
func questTextClock(m int64) string {
	if curLang().Code != "ru" || m <= 0 {
		return gameMinuteClock(m)
	}
	t := time.Unix(m*60, 0).UTC()
	return phoneNoteDays[t.Format("Mon")] + t.Format(stampClock())
}

// questTextOwn returns a text ViceNet words itself for a person in the language, for a text that is sent and stored.
func questTextOwn(s string) string {
	if v, ok := forkRu[s]; ok && curLang().Code == "ru" {
		return v
	}
	return s
}

// questTextOf returns the reason, progress or outcome s in Russian where the language is ru, with the name forms the
// cache holds in place of the names. A text the companion did not word stays as it is, and nothing is queued.
func questTextOf(s string) string {
	if curLang().Code != "ru" {
		return s
	}
	v, ok := questTextFill(s)
	if !ok {
		v = hudText(s)
	}
	return questTextNames(v)
}

// questTextNames returns s with the name forms the Russian cache holds in place of the names.
func questTextNames(s string) string {
	i18nMu.Lock()
	defer i18nMu.Unlock()
	return nameFormsIn(i18nLoadLocked("ru"), s)
}

// questTextQuotes matches the templates of questTextParts that hold a goal, a question, options, an item or a purpose, which
// the companion did not word.
var questTextQuotes = regexp.MustCompile(`^[^{]*\{1\}: \{2\}$|gave|have \{1\}|turned up|about \{2\}`)

// questTextPerson returns the longest name of a person that s starts with, or an empty string.
func questTextPerson(s string) string {
	name := ""
	for _, n := range personasAll() {
		if len(n.Name) > len(name) && strings.HasPrefix(s+" ", n.Name+" ") {
			name = n.Name
		}
	}
	return name
}

func questTextFill(s string) (string, bool) {
	if v, ok := questTextParts[s]; ok {
		return v, true
	}
	for _, t := range questTextTmpls {
		m := t.re.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		switch t.key {
		case "{1} died", "{1} is dead", "Listen to {1}", "Talk to {1} about {2}":
			if questTextPerson(m[1]) != m[1] {
				continue
			}
		case "You gave {1} {2}.":
			given := m[1] + " " + m[2]
			if m[1] = questTextPerson(given); m[1] == "" {
				continue
			}
			m[2] = strings.TrimPrefix(given, m[1]+" ")
		case "{1}: {2} went down, and the rest of them left without finishing what they came for.":
			m[2] = strings.ReplaceAll(m[2], " and ", ", ")
		}
		var pairs []string
		for i, ph := range t.nums {
			part := m[i+1]
			if v, ok := questTextFill(part); ok && !questTextQuotes.MatchString(t.key) {
				part = v
			}
			pairs = append(pairs, ph, part)
		}
		return strings.NewReplacer(pairs...).Replace(questTextParts[t.key]), true
	}
	return "", false
}

const questTextWhen = `((?:Mon|Tue|Wed|Thu|Fri|Sat|Sun) \d{1,2}:\d\d [AP]M)`

// questTextTitled holds the forms of a notice that starts with a job's title, and those of "Time for " and the title,
// without them.
var questTextTitled = []struct {
	re *regexp.Regexp
	ru string
}{
	{regexp.MustCompile(`^ \(you have missions going: take it on when you're ready\)$`), "{title} (у вас уже есть задания: возьмитесь, когда будете готовы)"},
	{regexp.MustCompile(`^: a good time$`), "{title}: время прошло хорошо"},
	{regexp.MustCompile(`^: ` + questTextWhen + `\. It starts then\.$`), "{title}: {at}. Тогда и начнётся."},
	{regexp.MustCompile(`^: ` + questTextWhen + `\. It starts then \(be there no more than 2 hours late\)\.$`), "{title}: {at}. Тогда и начнётся, опоздать можно не больше чем на 2 часа."},
	{regexp.MustCompile(`^\. First: .+ \(marked on your map\)\.$`), "{title}. Сначала: {step} (отмечено на карте)."},
	{regexp.MustCompile(`^ \(` + questTextWhen + `\)\.$`), "{title}: пора ({at})."},
	{regexp.MustCompile(`^ \(` + questTextWhen + `\)\. .+ \(marked on your map\)\.$`), "{title}: пора ({at}). {step} (отмечено на карте)."},
	{regexp.MustCompile(`^: called off\. You were more than 2 hours late \(it was for ` + questTextWhen + `\)\.$`), "{title}: отменено. Вы опоздали больше чем на 2 часа (начало: {at})."},
}

// questTextSaid returns the notice s of the job q, which holds its title, in Russian where the language is ru, with the
// title as stored, the time on the 24-hour clock and the step in the words of questTextStep. Any other text stays as it
// is.
func questTextSaid(q Quest, s string) string {
	rest, ok := strings.CutPrefix(s, "Time for "+q.Title)
	if !ok {
		rest, ok = strings.CutPrefix(s, q.Title)
	}
	if !ok || curLang().Code != "ru" {
		return s
	}
	for _, f := range questTextTitled {
		if m := f.re.FindStringSubmatch(rest); m != nil {
			at := ""
			if len(m) > 1 {
				at = phoneNoteAt(m[1][:3], m[1][4:])
			}
			return strings.NewReplacer("{title}", q.Title, "{at}", at, "{step}", questTextStep(q, q.cur())).Replace(f.ru)
		}
	}
	return s
}

// questTextGesture returns the player's line s as the screen shows it: in the language where s is a gesture of the menu,
// else as it is.
func questTextGesture(s string) string {
	if askedInMenu(s) == nil {
		return s
	}
	return questTextOwn(strings.TrimSpace(s))
}

type questTextEntry struct {
	ru   string
	once bool
}

var (
	questTextMu    sync.Mutex
	questTextKnown = map[string]questTextEntry{}
)

// questTextFind returns what questTextNotice holds for the key k where once is set, and drops it. Otherwise it returns
// what questTextPublic keeps, which is empty for a text of a job that has no Russian of its own.
func questTextFind(k string, once bool) (string, bool) {
	questTextMu.Lock()
	defer questTextMu.Unlock()
	e, ok := questTextKnown[k]
	if !ok || e.once != once {
		return "", false
	}
	if once {
		delete(questTextKnown, k)
	}
	return e.ru, true
}

func questTextPut(s, ru string, once bool) {
	if curLang().Code != "ru" || !translatable(s) {
		return
	}
	key := i18nNum.ReplaceAllString(strings.TrimSpace(s), "#")
	questTextMu.Lock()
	defer questTextMu.Unlock()
	if len(questTextKnown) > 2000 {
		questTextKnown = map[string]questTextEntry{}
	}
	questTextKnown[key] = questTextEntry{i18nNum.ReplaceAllString(ru, "#"), once}
}

// questTextPublic keeps the Russian of what the API says of the job q in English, for the dashboard: the steps, their
// progress and the reason it ended. Places keep their stored names there. It returns that Russian by the English text,
// without the texts that have none, or that stay partly in English because ViceNet did not word them. Those it keeps as
// empty, so that i18nGet leaves them to the AI translator whole.
func questTextPublic(q Quest) map[string]string {
	known := map[string]string{}
	keep := func(s, ru string) {
		if s == ru {
			return
		}
		if ru == questTextNames(s) || questTextMixed(s, ru) {
			ru = ""
		} else {
			known[strings.TrimSpace(s)] = ru
		}
		questTextPut(s, ru, false)
	}
	for _, o := range q.Objectives {
		keep(objWords(q, o), questTextStored(q, o))
		keep(o.Progress, questTextOf(o.Progress))
	}
	keep(q.EndReason, questTextOf(q.EndReason))
	return known
}

var questTextProse = regexp.MustCompile(`(?:^|[^\p{L}'])[a-z]{2,}`)

// questTextMixed reports whether ru, the Russian of s, comes from a pattern of the dictionary for any text and still holds
// English words. What questTextStored adds about a thing in a car does not count.
func questTextMixed(s, ru string) bool {
	if head, _, ok := strings.Cut(ru, " (внутри: "); ok {
		s, ru = questTextInCar.ReplaceAllString(s, ""), head
	}
	v := hudText(s)
	return (ru == v || ru == questTextNames(v)) && questTextProse.MatchString(ru)
}

// questTextShown returns out, what the API says of the job q. Where the request r carries russian=1, as the dashboard's
// does, and q has texts in Russian, out gets them in the field inRussian, by the English text.
func questTextShown(r *http.Request, q Quest, out map[string]any) map[string]any {
	if r.URL.Query().Get("russian") == "1" {
		if known := questTextPublic(q); len(known) > 0 {
			out["inRussian"] = known
		}
	}
	return out
}

// questTextNotice returns the notice s, which is in the language already, and makes tr leave it as it is the next time,
// so that the titles and the names in it stay as stored and nothing is queued for the AI translator.
func questTextNotice(s string) string {
	t := uiText(s)
	questTextPut(t, t, true)
	return s
}

// questTextInfo shows the notice of a job or a visit, with its title as it is. The style that joins the two parts of a
// notice translates them as one text, so that text is marked too.
func questTextInfo(title, text string) {
	text = questTextOf(text)
	questTextNotice(title + ": " + text)
	noticeInfo("", questTextNotice(title), questTextNotice(text))
}

// noticeJoined returns t, the title and the text of a notice in the style that shows them as one, in the reviewed Russian
// of the two parts where the text has some. Any other notice stays as it is.
func noticeJoined(title, t string) string {
	body, ok := strings.CutPrefix(t, title+": ")
	v := hudText(body)
	if !ok || v == body {
		return t
	}
	i18nMu.Lock()
	t = nameFormsIn(i18nLoadLocked("ru"), hudText(title)+": "+v)
	i18nMu.Unlock()
	return questTextNotice(t)
}

// questTextVisit shows the notice of a visit at a business, with the place's name as it is.
func questTextVisit(place, text string) {
	if curLang().Code == "ru" {
		questTextInfo("Место: "+place, text)
		return
	}
	noticeInfo("", "At "+place, text)
}

// questTextOffer is the offer whose answers the phone showed last. uiMu guards it.
var questTextOffer string

// questTextAnswers returns the answers to the job offer that waits in the conversation, in the language, and the picked
// one, or no answers where the message field holds text. It returns false where no offer waits. uiMu is held.
func questTextAnswers(key string) ([]string, int, bool) {
	_, q, ok := liveOfferIn(key)
	if !ok {
		return nil, 0, false
	}
	if q.ID != questTextOffer {
		questTextOffer, questSel = q.ID, -1
	}
	if len(phoneTyped) > 0 {
		return nil, 0, true
	}
	return hudAll(questBtnLabels), max(questSel, 0), true
}

// questTextPad works a job offer's answers with the controller button vk in a conversation with an empty message field,
// and reports whether the button was one of the answers' own.
func questTextPad(key string, vk int) bool {
	uiMu.Lock()
	defer uiMu.Unlock()
	_, pick, offer := questTextAnswers(key)
	if !offer {
		return false
	}
	switch vk {
	case phUp:
		questSel = max(pick-1, 0)
	case phDown:
		questSel = min(pick+1, len(questBtnLabels)-1)
	case phCross:
		questKey(vkReturn)
	default:
		return false
	}
	uiDirty()
	return true
}
