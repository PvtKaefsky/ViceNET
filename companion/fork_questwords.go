package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	questWordYou  = `(?:тебе|вам)`
	questWordNone = `(?:ничего|ни (?:цента|гроша|копейки|доллара|бакса)|(?:мо(?:и|их) )?(?:деньги|денег))`
	questWordGive = `не (?:получи(?:шь|те)|дам|отдам|дадим|отдадим)`
	questWordGo   = `(?:проваливай(?:те)?|убирай(?:ся|тесь)|отвали(?:те)?|вали(?:те)?|уходи(?:те)?)`
	questWordDeal = `(?:договорились|по рукам|заплачу|заплатим|вот (?:` + questWordYou + ` )?(?:твои |ваши )?деньги)`
)

var (
	questWordHome = regexp.MustCompile(`(?:^|\PL)(?:дом(?:а|ой|у|е|ом)?|квартир(?:а|ы|е|у|ой)|жиль[её])(?:\PL|$)`)
	questWordWork = regexp.MustCompile(`(?:^|\PL)(?:(?:с|до|после|у|возле|около) (?:\pL+ )?(?:работы|смены)|(?:на|к) (?:\pL+ )?(?:работ|смен)[еу]|перед (?:\pL+ )?(?:работой|сменой))(?:\PL|$)`)
)

func init() {
	bizRefusalRe = regexp.MustCompile(`(?:` + bizRefusalRe.String() + `)|` + questWordLine(
		`ну|нет|не-а|да|ладно|хорошо|эй|так|вс[её]|слушай(?:те)?|я|мы|ты|вы|и|а|никогда|это мо(?:й|[её]|я|и) \pL+|`+questWordYou,
		`не (?:за)?плачу|не (?:за)?платим|не (?:буду|будем|стану|станем|собираюсь|собираемся) (?:`+questWordYou+` )?(?:за)?платить|(?:за)?платить (?:(?:я|мы|`+questWordYou+`) ){0,2}не (?:буду|будем|стану|станем)|`+
			questWordNone+` (?:(?:ты|вы|я|мы|`+questWordYou+`|от меня|от нас) ){0,3}`+questWordGive+`|`+questWordGive+` (?:(?:`+questWordYou+`|от меня|от нас) ){0,2}`+questWordNone+`|`+
			`не договорились|проваливай(?:те)?|убирай(?:ся|тесь)|отвали(?:те)?|вали(?:те)? отсюда|пош(?:[её]л|ла|ли) (?:вон|на ?хуй|на ?хрен|к ч[её]рту)|(?:иди|идите|катись|катитесь) (?:на ?хуй|на ?хрен|к ч[её]рту)`,
		`(?:понял[аи]?|ясно|понятно|слышишь)\??|я|мы|и|а|теперь|нет|никогда|отсюда|из мо(?:его|ей|их) \pL+|`+questWordYou+`|`+questWordNone+`|`+questWordGo))

	bizAgreeRe = regexp.MustCompile(`(?:` + bizAgreeRe.String() + `)|` + questWordLine(
		`ну|да|ладно|хорошо|окей|ок|конечно|отлично|слушай(?:те)?|так и быть|ч[её]рт с (?:тобой|вами)|я|мы|`+questWordYou,
		questWordDeal,
		`и|а|теперь|я|мы|забирай(?:те)?|бери(?:те)?|держи(?:те)?|отсюда|`+questWordYou+`|`+questWordDeal+`|`+questWordGo))

	carWordsRe = orRussian(carWordsRe, `(?:его|е[её]|их|эт(?:а|у|ой|от)|т(?:а|у|ой|от)) (?:\pL+(?:ую|ый|ая) )?`+
		`(?:машин[аыеу]|тачк[аиеу]|авто|автомобил(?:ь|я|ю|е|ем)|(?:грузовик|фургон|внедорожник|пикап|седан|байк|мотоцикл)(?:а|у|е|ом)?)|`+
		`(?:угон|угна|отгон|отог|пригон|пригна|перегон|перегна|прив[её]з|отв[её]з|укра|забер|забра|достав|верн|припарк)\pL* (?:\pL+ )?(?:машину|тачку|авто|автомобиль|грузовик|фургон|внедорожник|пикап|седан|байк|мотоцикл)|припаркуй(?:те)? (?:его|е[её])`, "")
}

// questWordLine returns a pattern for a whole spoken line: core, with nothing before it but the words of lead and
// nothing after it but those of tail. The closing quote and the note that npcRespondT's text carries may follow the line.
func questWordLine(lead, core, tail string) string {
	const gap = `[^\pL\p{N}?]`
	return `(?i:^` + gap + `*(?:(?:` + lead + `)` + gap + `+)*(?:` + core + `)(?:` + gap + `+(?:` + tail + `))*` + gap + `*(?:"(?:[ .(].*)?)?$)`
}

// questWordName returns the stored first name, in lower case, of the person that word of a step's text names by a case
// form of their cached Russian first name, one of ids before anybody else, and word in lower case where it names nobody.
// The first word of the text names a person with a short name only in the nominative.
func questWordName(word, text string, ids map[string]bool) string {
	if curLang().Code != "ru" || !strings.ContainsFunc(word, isCyrillic) {
		return strings.ToLower(word)
	}
	var people []NPC
	for id := range ids {
		if n, ok := apiPerson(id); ok {
			people = append(people, n)
		}
	}
	starts := strings.HasPrefix(strings.TrimSpace(text), word)
	w := nameFold(strings.TrimFunc(word, func(r rune) bool { return !unicode.IsLetter(r) }))
	people = append(people, personas()...)
	i18nMu.Lock()
	defer i18nMu.Unlock()
	d := i18nLoadLocked("ru")
	for _, n := range people {
		name, form := strings.Fields(n.Name), strings.Fields(d[nameFormKey+n.Name])
		if len(name) == 0 || len(form) == 0 {
			continue
		}
		f := nameFold(form[0])
		if f == w || (!starts || utf8.RuneCountInString(f) > 4) && slices.Contains(nameCases(f), w) {
			return strings.ToLower(name[0])
		}
	}
	return strings.ToLower(word)
}

var questGroupRe = regexp.MustCompile(`(?i)\s*(?:[,&]|\s(?:и|плюс|and|plus)\s)\s*`)

// questWordGroup returns a list of people that holds Cyrillic with commas between them and each name a known person's
// cached Russian name gives, in any singular case, as it is stored, the first name in lower case. Other lists stay.
func questWordGroup(list string) string {
	if curLang().Code != "ru" || !strings.ContainsFunc(list, isCyrillic) {
		return list
	}
	people, all := questGroupRe.Split(list, -1), personasAll()
	for i, who := range people {
		if at := slices.IndexFunc(all, func(n NPC) bool { return strings.Contains(who, " ") && pplInCase(n.Name, who) }); at >= 0 {
			people[i] = all[at].Name
			continue
		}
		people[i] = nameWordRe.ReplaceAllStringFunc(who, func(w string) string { return questWordName(w, "", nil) })
	}
	return strings.Join(people, ", ")
}
