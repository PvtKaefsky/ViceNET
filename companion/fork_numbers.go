package main

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	numYoursRe = regexp.MustCompile(`(?i)\b(?:yours|your (?:(?:phone|cell|new) )?(?:number|digits|phone|cell|contact))\b|(?:^|\PL)(?:(?:сво[йи]|твой|ваш)|у (?:тебя|вас)(?: есть)?) (?:номер|телефон)`)
	numWordRe  = regexp.MustCompile(`(?i)(?:^|\PL)(?:номер|телефон|сотов|мобильн)`)
	numTheirRe = regexp.MustCompile(`(?i)\b(?:his|her|their|\pL+['’]s) (?:(?:phone|cell) )?(?:number|digits|phone|cell|contact)\b|\b(?:number|digits|contact) (?:of|for) (?:the|my|your|his|her|a|an|(?-i:\p{Lu})\pL+)\b|` +
		`\b(?:taxi|cab|police|hotel|hospital|front desk|office)(?:['’]s)? (?:phone )?number\b|\bcall (?:him|her|them|(?:my|the) (?:brother|sister|mom|dad|wife|husband|friend|cousin|boss|manager|agent|police|cops|taxi|hotel|front desk))\b|` +
		`(?:^|\PL)(?:его|е[её]|их|у (?:него|не[её]|них|(?-i:\p{Lu})\pL+)) (?:\pL+ )?(?:номер|телефон)|(?:по)?звони(?:те)? (?:ему|ей|им|мо(?:ему|ей|им)|в (?:полици|такси|отел|больниц|справочн|служб)\pL*)(?: \pL+)?\s*[:,—-]|` + ruNumberOf + `(?:\PL|$)`)
	numPhoneOfRe = regexp.MustCompile(`(?i) (?:мо|тво|сво|ваш)его(?: (?:личного|рабочего|мобильного|сотового|телефона))+|(?:^|\PL)у (?:меня|тебя|вас)(?: |$)|\bmy (?:(?:office|work|phone|cell) )?number\b`)
	numOursRe    = regexp.MustCompile(`(?i)\bmy (?:(?:phone|cell) )?(?:number|digits|phone|cell)\b|(?:^|\PL)(?:где|мой|моего|моему|(?:снять|сними|снимем|сниму)(?: \pL+){0,2}) (?:номер|телефон)`)
	numNameRe    = regexp.MustCompile(`(?i:номер|телефон)(?:а|ок|чик)?(?: телефона)? (\p{Lu}\pL+)`)
	numNoRe      = regexp.MustCompile(`(?i)^\PL*(?:(?:uh|um|well|oh|sorry|hell)\PL+)*(?:no|nope|nah)[.,!]|\b(?:not (?:giving|gonna give|going to give)|won['’]?t (?:give|tell)|no way|none of your)\b|` +
		`^\PL*(?:(?:ну|ой|ох|ай|эй|э+|хм+|извини|прости)\PL+)*(?:нет|неа|не-[ае]+)\s*[.,!…]|(?:^|\PL)(?:не (?:дам|скажу|даю|получишь|получите|дожд[её]шься)|обойд[её](?:шься|тесь)|не тво[её] дело|ни за что|отвали|отстань)(?:\PL|$)`)
	numYesRe  = regexp.MustCompile(`(?i)\b(?:fine|okay|ok|alright|just kidding)\b|(?:^|\PL)(?:ладно|хорошо|так и быть|окей|ок|шучу|уговорил[аи]?|держи|записывай|пиши)(?:\PL|$)`)
	numUnitRe = regexp.MustCompile(`^(?:[$€£₽]|долл|бакс|руб|евро|euro|pounds|тысяч|миллион|цент|процент|час|минут|секунд|утра|вечера|ночи|дня|дней|лет|год|метр|километр|миль|штук|dollars|bucks|grand|hours|minutes|years|percent|am$|pm$)`)
	numPartRe = regexp.MustCompile(`\d+|\pL+|[^\pL\d\s]`)
	numTeenRe = regexp.MustCompile(`^(?:десять|(?:один|две|три|четыр|пят|шест|сем|восем|девят)надцать)$`)
	numFills  = strings.Fields("нет не ой э эм эмм ну и а потом дальше затем извини прости стоп погоди подожди то есть так вот uh um no wait sorry then")
)

const ruNumberOf = `(?:номер|телефон)(?:а|ок|чик)?(?: телефона)? (?:его|е[её]|их|(?:тво|сво|мо|ваш|эт|т)(?:его|ей|их|ого|ой|ех)|такси|полиции|отеля|больницы|друга|подруги|брата|сестры|босса|начальника)`

func init() {
	forkRu["{1} gave you their number: {2} (saved to your phone)"] = "{1}: номер {2} теперь в вашем телефоне"
	tmplList = buildTmpls(forkRu)
}

// numWordDigits returns how many digits of a phone number a Russian number word stands for, and how many digits of the
// words right after it belong to the same number: "триста" holds the "пять" of "триста пять".
func numWordDigits(w string) (digits, holds int) {
	switch {
	case slices.Contains(strings.Fields("сто двести триста четыреста пятьсот шестьсот семьсот восемьсот девятьсот"), w):
		return 3, 2
	case slices.Contains(strings.Fields("двадцать тридцать сорок пятьдесят шестьдесят семьдесят восемьдесят девяносто"), w):
		return 2, 1
	case numTeenRe.MatchString(w):
		return 2, 0
	case slices.Contains(strings.Fields("ноль нуль нуля один одна два две три четыре пять шесть семь восемь девять"), w):
		return 1, 0
	}
	return 0, 0
}

// saysPhoneNumber reports whether a line holds a phone number: one spokenNumberRe finds, or seven digits or more in a row,
// said in Russian number words, in digits or both. Punctuation and words such as "нет" or "потом" do not end a shorter row. A
// colon, a slash, a dot or a comma between digits and any other word do, and a row with a unit after it or a currency sign before
// it is no number.
func saysPhoneNumber(speech string) bool {
	if spokenNumberRe.MatchString(speech) {
		return true
	}
	speech = nameFold(speech)
	row, holds, priced := 0, 0, false
	for _, at := range numPartRe.FindAllStringIndex(speech, -1) {
		w := speech[at[0]:at[1]]
		digits, more := numWordDigits(w)
		switch {
		case w[0] >= '0' && w[0] <= '9':
			row, holds = row+len(w), 0
		case digits > 0:
			if digits > holds {
				row += digits
			}
			holds = more
		case !(w == "." || w == ",") || at[1] == len(speech) || speech[at[1]] < '0' || speech[at[1]] > '9':
			holds = 0
			if (strings.Contains(`.,;!?…()+-–—"«»*`, w) || slices.Contains(numFills, w)) && (row < 7 || !strings.Contains(".!?…", w)) {
				continue
			}
			fallthrough
		default:
			if row >= 7 && !priced && !numUnitRe.MatchString(w) {
				return true
			}
			row, priced = 0, strings.Contains("$€£₽", w)
		}
	}
	return row >= 7 && !priced
}

// numSaidDigits returns the digits of the one phone number a line writes, or of the whole line where it holds none written
// that way. A line that also says three digits or more in Russian number words has only a number of ten digits.
func numSaidDigits(speech string) string {
	words := 0
	for _, w := range numPartRe.FindAllString(nameFold(speech), -1) {
		d, _ := numWordDigits(w)
		words += d
	}
	if m := spokenNumberRe.FindAllString(speech, -1); len(m) == 1 && phoneDigits(m[0]) != "" {
		speech = m[0]
	}
	if d := phoneDigits(speech); words < 3 || len(d) == 10 {
		return d
	}
	return ""
}

// numAskedOwn reports whether the player's newest line to a person in the last minute that is about a phone number asks for
// that person's own.
func numAskedOwn(n NPC) bool {
	pn := playerName()
	for i := len(n.History) - 1; i >= 0 && time.Since(n.History[i].Time) < time.Minute; i-- {
		l := n.History[i]
		if l.Speaker != pn && l.Speaker != "player" || !numberAskRe.MatchString(l.Text) && !numWordRe.MatchString(l.Text) {
			continue
		}
		return numberAskRe.MatchString(l.Text) && (numYoursRe.MatchString(l.Text) || !numOfOther(n, l.Text) && !numOursRe.MatchString(l.Text))
	}
	return false
}

// numOfOther reports whether a line is about the number of someone other than this person.
func numOfOther(n NPC, line string) bool {
	line = numPhoneOfRe.ReplaceAllString(line, " ")
	if numTheirRe.MatchString(line) {
		return true
	}
	m := numNameRe.FindStringSubmatch(line)
	if m == nil || pplNamed(n.Name, m[1]) {
		return false
	}
	digits, _ := numWordDigits(nameFold(m[1]))
	return digits == 0
}

// numRefused reports whether a line turns the player down with no word of agreement after it.
func numRefused(speech string) bool {
	speech = emoteRe.ReplaceAllString(speech, "")
	at := numNoRe.FindAllStringIndex(speech, -1)
	return len(at) > 0 && !numYesRe.MatchString(speech[at[len(at)-1][1]:])
}

// givesOwnNumber reports whether a person who runs no action gives the player their own number in what they say: the player
// asked them for it in the last minute and does not have it.
func givesOwnNumber(n NPC, target, action, speech string) bool {
	return (action == "" || strings.EqualFold(action, "NONE")) && target == "player" && playerAskedNumber() && numAskedOwn(n) && !hasContact(n.Key) &&
		saysPhoneNumber(speech) && !numOfOther(n, speech) && !soundsLikeDecline(speech) && !numRefused(speech)
}

var numComeOver = map[string]bool{"MeetPlayer": true, "VisitPlayer": true, "PickUpPlayer": true, "GroupMeet": true}

// numGameChar reports whether a person is a character of the game's own whom ViceNet never brings into the world: a story
// lead, or a person with a character hash and no ViceNet ID.
func numGameChar(n NPC) bool {
	return n.PCHash != "" && (n.VNID == "" || n.VNID == n.Key || knownCharacter(parsePC(n.PCHash)) != "")
}

// withGameChars adds the game's own characters who gave their number to a list of people with a ViceNet ID, and leaves out
// the character the player controls and a second person of the same name. An added person's ViceNet ID is their key. No
// character of the game's own keeps the ID of an entity that is someone else now.
func withGameChars(people []NPC) []NPC {
	for _, n := range allNPCs() {
		if n.PCHash != "" && n.VNID == "" && !n.Deceased && hasContact(n.Key) && !slices.ContainsFunc(people, func(o NPC) bool { return strings.EqualFold(o.Name, n.Name) && hasContact(o.Key) }) {
			n.VNID, n.GameLabel = n.Key, gameLabel(&n)
			people = slices.Insert(people, 0, n)
		}
	}
	for i, n := range people {
		if numGameChar(n) && npcKeyFor(n.ID) != n.Key {
			people[i].ID = ""
		}
	}
	s := currentWorld()
	return slices.DeleteFunc(people, func(n NPC) bool {
		return s != nil && s.Player.PC != 0 && n.PCHash != "" && parsePC(n.PCHash) == uint32(s.Player.PC)
	})
}
