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

	bring := builtinByName("BringFriend")
	run := bring.run
	bring.run = func(s *Snapshot, n NPC, prm map[string]string) string {
		if workplaceLeaderNamed(n, prm["name"]) == "" {
			prm["name"] = questWordFriend(n.Key, prm["name"])
		}
		return run(s, n, prm)
	}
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

// questWordGroup returns a list of people that holds Cyrillic with commas between them. Other lists stay.
func questWordGroup(list string) string {
	if curLang().Code != "ru" || !strings.ContainsFunc(list, isCyrillic) {
		return list
	}
	return strings.Join(questGroupRe.Split(list, -1), ", ")
}

// questWordFriend returns the stored name of the person that ask names in Cyrillic, one ViceNet keeps before anybody else and
// never the one with the key self. Where people with one stored first name fit alike, it returns that first name. Where
// people with different ones do, or nobody does, it returns ask.
func questWordFriend(self, ask string) string {
	if curLang().Code != "ru" || !strings.ContainsFunc(ask, isCyrillic) {
		return ask
	}
	for _, people := range [][]NPC{personasAll(), allNPCs()} {
		names := questWordNamed(slices.DeleteFunc(people, func(n NPC) bool { return n.Key == self }), strings.Fields(nameFold(ask)))
		if len(names) == 0 {
			continue
		}
		if len(names) == 1 {
			return names[0]
		}
		first := strings.Fields(names[0])[0]
		if slices.ContainsFunc(names, func(n string) bool { return strings.Fields(n)[0] != first }) {
			return ask
		}
		return first
	}
	return ask
}

// questWordNamed returns the stored names, each once, of the people whom words, folded, name by the cached Russian form of the
// whole name, or else by that of the first name at its start, each in the nominative before any other singular case form.
func questWordNamed(people []NPC, words []string) []string {
	for _, whole := range []bool{true, false} {
		for _, cased := range []bool{false, true} {
			var names []string
			for _, n := range people {
				known, said := pplForms(n.Name), words
				form := strings.Fields(nameFold(known[len(known)-1]))
				if len(form) == 0 {
					continue
				}
				if !whole || len(words) == 1 {
					said, form = words[:1], form[:1]
				}
				if slices.EqualFunc(said, form, func(w, f string) bool { return w == f || cased && slices.Contains(nameCases(f), w) }) {
					names = append(names, n.Name)
				}
			}
			if slices.Sort(names); len(names) > 0 {
				return slices.Compact(names)
			}
		}
	}
	return nil
}
