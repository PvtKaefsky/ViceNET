package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	waitEn = ruFrom + `(?:(?:hey|ok|okay|alright|please|just|now|and|so|then|go|can|could|will|would|should|better|gotta|have to|you|you['’]ll|i(?:['’]ll)? (?:need|want) you to) ){0,5}(?:(?:wait|stay) (?:(?:right|over|just|for me) ){0,2}(?:here|in (?:the|my|your) car)|stay put|wait for me)\b`
	waitRu = `(?:(?:(?:подожди|жди|стой|постой)(?:те)?|оставай(?:ся|тесь)|остан(?:ься|ьтесь)) (?:(?:меня|нас|пока|немного|минут[уы]|минутку|секунду) ){0,2}(?:здесь|тут|в ` + ruCar + `)|жди(?:те)? меня)`
	yesEn  = `(?:sure|okay|ok|alright|all right|yeah|yes|yep|fine|of course|got it|no problem|will do|understood|i['’]?ll (?:be (?:right )?(?:here|waiting)|wait|stay)|waiting (?:here|right here)|staying (?:here|put))`
	yesRu  = `ага|угу|ладно|хорошо|окей|ок|конечно|договорились|без проблем|нет проблем|понял[аи]?|понятно|ясно|так и быть|жду|подожду|стою|постою|сижу|посижу|(?:ждать|здесь|тут) буду|буду (?:ждать|здесь|тут)|остаюсь|останусь`
)

var (
	waitOrderRe = orRussian(regexp.MustCompile(`(?i)`+waitEn), waitRu, "")
	waitHoldRe  = regexp.MustCompile(`(?i)(?:^|\PL)постой(?:те)?\PL*$`)
	waitNotRe   = regexp.MustCompile(`(?i)(?:^|\PL)(?:(?:не|нельзя) (?:\pL+ )?` + waitRu + `|(?:when|once|когда|как только)\PL.*(?:wait|stay|жди|стой|остав|остан)|(?:if|or|если|или)(?:\PL|$))`)
	waitCarRe   = regexp.MustCompile(`(?i)(?:in (?:the|my|your) car|в ` + ruCar + `)\PL*$`)
	waitBackRe  = regexp.MustCompile(`(?i)(?:^|\PL)(?:не надо|не нужно|забудь|отбой|отставить|поехали|never ?mind|forget it|scratch that|actually,? no)\PL*$`)
	waitNegRe   = regexp.MustCompile(`(?i)(?:^|\PL)(?:не|not|never|dont|\pL+n['’]t)(?:\PL|$)`)
	waitAskRe   = regexp.MustCompile(`[^.!?…\n]*[.!…]*\?`)
	waitYesRe   = orRussian(regexp.MustCompile(`(?i)\b`+yesEn+`\b`), yesRu, ruFrom+`да`+ruTill)

	waitRefuseRe = orRussian(regexp.MustCompile(`(?i)\b(?:no way|(?:hell|fuck) no|forget it|not a chance|absolutely not|why should i|yeah,? right|with you|com(?:e|ing)|go(?:ing)?|follow\w*|leav(?:e|ing)|heading|walk\w*|out|bye|behind|along|`+
		`(?:not|never|\w+n['’]t) (?:\w+ )?(?:`+yesEn+`|wait(?:ing)?|stay(?:ing)?)|`+yesEn+`,? not)\b`),
		`не (?:\pL+ )?(?:`+yesRu+`|буду|стану|хочу|собираюсь|оставлю)|(?:`+yesRu+`),? нет|да ладно|ни за что|с чего|зачем мне|ещ[её] чего|(?:с|за) (?:тобой|вами)|щас|как же|разбежал\pL*|размечтал\pL*|прогуля\pL*|следом|домой|`+
			`(?:вы|по|у)?(?:ид|йд|ед)(?:у|[её]м)(?:те)?|(?:у|вы)хожу|бегу|поед[уе]\pL*|по(?:шли|ехали|гнали)|(?:по|у)ш(?:[её]л|ла)|поехала|сваливаю`,
		ruFrom+`(?:no|nope|(?:ну )?(?:уж )?нет(?: уж)?)`+ruTill)
)

// agreesToWait returns the waiting action a person carries out when a sentence of the player's line in trigger orders
// them to wait and their reply agrees: WaitInCar in a car or when told to wait in one, else WaitHere. It returns "" when
// there is no such order or agreement, for a story lead, and when offered, the actions this person has, holds neither.
func agreesToWait(n NPC, p Ped, trigger, reply string, offered []*ActionDef) string {
	quoted := strings.SplitN(trigger, `"`, 3)
	if len(quoted) < 3 || !playerSaidIt(trigger) || leadNameOf(&n) != "" ||
		!waitYesRe.MatchString(waitAskRe.ReplaceAllString(reply, "")) || waitRefuseRe.MatchString(reply) || soundsLikeDecline(reply) {
		return ""
	}
	order, forOther := "", false
	sentences := strings.FieldsFunc(strings.TrimRight(quoted[1], " "), func(r rune) bool { return strings.ContainsRune(".!?", r) })
	for i, said := range sentences {
		if self, other := namedNear(n.ID, said); self || other {
			forOther = !self
		}
		switch {
		case forOther:
		case waitBackRe.MatchString(said), comeAlongAsk.MatchString(said) && !waitNegRe.MatchString(said):
			order = ""
		case waitNotRe.MatchString(said):
		case i == len(sentences)-1 && waitHoldRe.MatchString(said):
			order = said
		default:
			order = firstNonEmpty(waitOrderRe.FindString(strings.TrimSpace(said)), order)
		}
	}
	if order == "" {
		return ""
	}
	names := []string{"WaitHere"}
	if p.Veh || waitCarRe.MatchString(order) {
		names = []string{"WaitInCar", "WaitHere"}
	}
	for _, name := range names {
		if slices.ContainsFunc(offered, func(a *ActionDef) bool { return a.Name == name }) {
			return name
		}
	}
	return ""
}

// namedNear reports whether a sentence of the player's names the person id, and whether it names somebody else near.
func namedNear(id, said string) (self, other bool) {
	s := currentWorld()
	if s == nil {
		return false, false
	}
	words := strings.FieldsFunc(strings.ToLower(heardNames(said)), func(r rune) bool { return !unicode.IsLetter(r) })
	for _, p := range s.Peds {
		first, _, _ := strings.Cut(strings.ToLower(npcName(p.ID)), " ")
		if slices.Contains(words, first) {
			self, other = self || p.ID == id, other || p.ID != id
		}
	}
	return self, other
}
