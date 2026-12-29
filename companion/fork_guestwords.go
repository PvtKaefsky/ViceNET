package main

import (
	"slices"
	"strings"
)

const (
	guestPerson = ` (?:такой|такая|парень|мужик|мужчина|девушка|женщина|блондин\pL*|брюнет\pL*|и (?:худ|строй|красив)\pL*)`
	guestStays  = `(?:` + ruTill + `| (?:и|у|с|со|в|на|за|возле|один|одна|сидит|стоит|жд[её]т))`
	guestEyes   = `(?:кар|голуб|зел[её]н|сер|син|ч[её]рн)`
	guestColour = `(?:красном|ч[её]рном|белом|синем|голубом|зел[её]ном|розовом|ж[её]лтом|фиолетовом|оранжевом|коричневом|сером)`
	guestCame   = `(?:приехал[аи]?|подъехал[аи]?|приш[её]л|пришла|вош[её]л|вошл[аи]|заш[её]л|зашла)(?:` + ruTill +
		`| (?:сюда|сам|сама|один|одна|первым|первой|раньше|пораньше|вовремя|минут\pL*|только|с|со|и|уже|из-за|ко? (?:мне|нам|тебе|вам|бару|клубу)|за (?:мной|тобой)|недавно|час назад|(?-i:\p{Lu}\p{Ll})\pL*|на (?:\pL+ ){0,2}(?:такси|машине|тачке|байке|вечеринку|встречу)|в (?:\pL+ )?(?:бар|клуб|ресторан|кафе|зал|отель|дом))(?:\PL|$))`
)

func init() {
	npcTextsRu["I can't tell from here."] = "Мне отсюда не видно."
	guestAppearanceClaim = orRussian(guestAppearanceClaim, `одет[аы]?|в (?:\pL+ )?наряд(?:е|ах)|костюм\pL*|похож[аи]? на|выглядит как|волос\pL*|`+guestEyes+`(?:ие|ые) глаз(?:а|ки)|`+guestEyes+`(?:ими|ыми) глаз(?:ами|ками)|глаза `+guestEyes+`(?:ие|ые)|кож(?:а|ей|у)|(?:высокого|невысокого|небольшого) роста|(?:не)?высок(?:ий|ая)`+guestPerson+`|`+
		`блондин\pL*|брюнет\pL*|рыж(?:ий|ая|ей|его|ую)|(?:светло|темно|т[её]мно)волос\pL*|т(?:а|от),? (?:что|котор\pL+) в|рубашк\pL*|футболк\pL*|плать(?:е|я|ем|ю|ях|ями)|куртк\pL*|пиджак\pL*|жакет\pL*|пальто|кепк\pL*|юбк\pL*|штан(?:ы|ах|ами)|брюк(?:и|ах|ами)|джинс(?:ы|ах|ами)|`+
		`каблук\pL*|туфл\pL*|сапог\pL*|ботин(?:ки|ках|ками)|тату|татуиров\pL*|в `+guestColour+guestStays, "")
	guestArrivalClaim = orRussian(guestArrivalClaim, `припаркова(?:л(?:ся|ась|ись)|н\pL*)|(?:уже (?:здесь|тут|там|на месте|внутри)|(?:сто|сид)[ия]т там|там (?:сто|сид)[ия]т)`+guestStays+`|(?:они(?: с \pL+)?|и (?-i:\p{Lu})\pL+) пришли`+ruTill+`|сейчас внутри|внутри сейчас|за (?:\pL+ )?(?:столом|столиком)|(?:вон|прямо) там|вон (?:он|она|они)`,
		answWill+`(?:`+guestCame+`|только что написал[аи]?(?:\PL|$)|уже (?:пишет|строчит)(?:\PL|$)|(?:написал[аи]?|пишет) мне(?:\PL|$)|мне (?:написал[аи]?|пишет)(?:\PL|$))`)
}

// guestNamed reports whether a Russian text names the person called name by the form the cache holds, in any singular
// case and with a capital letter: by the first word of the form where first is set, else by the whole form.
func guestNamed(text, name string, first bool) bool {
	if curLang().Code != "ru" {
		return false
	}
	i18nMu.Lock()
	form := strings.Fields(nameFold(i18nLoadLocked("ru")[nameFormKey+name]))
	i18nMu.Unlock()
	if first && len(form) > 1 {
		form = form[:1]
	}
	hit := 0
	for _, m := range nameWordRe.FindAllStringIndex(text, -1) {
		if hit == len(form) {
			break
		}
		w := nameFold(text[m[0]:m[1]])
		is := func(i int) bool { return w == form[i] || slices.Contains(nameCases(form[i]), w) }
		starts, _, capital := namePlace(text, m[0], m[1])
		switch {
		case !capital || starts && nameStop[w]:
			hit = 0
		case is(hit):
			hit++
		case is(0):
			hit = 1
		default:
			hit = 0
		}
	}
	return hit > 0 && hit == len(form)
}
