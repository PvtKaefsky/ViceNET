package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	pplFemaleRe = pplWords(`woman|women|girl|girls|lady|ladies|chick|female|policewoman|policewomen|girlfriend|wife|sister|mother|mom|daughter|женщин\pL*|девушк\pL*|девчонк\pL*|девочк\pL*|дам[аеуы]|дамой|тетк\pL*|бабушк\pL*|старушк\pL*|блондинк\pL*|брюнетк\pL*|полицейск(?:ая|ую)|подруг\pL*|жен[аеуы]|женой|сестр\pL*|мать|мам[аеуы]|доч\pL*`)
	pplMaleRe   = pplWords(`man|men|guy|guys|dude|male|policeman|policemen|boy|boys|boyfriend|husband|brother|father|dad|son|мужчин\pL*|мужик\pL*|муж(?:а|у|ем|е)?|парень|парн(?:я|ю|ем|е)|пацан\pL*|мальчик\pL*|чувак\pL*|дядьк\pL*|дедушк\pL*|старик\pL*|блондин(?:а|у|ом|е|ы|ов)?|брат(?:а|у|ом|е)?|от(?:ец|ца|цу|цом|це)|сын(?:а|у|ом|е)?`)
	pplHerRe    = regexp.MustCompile(`^\PL*(?:her|she|ее|нее|ней|она|эту|ту|той)\PL*$`)
	pplHimRe    = regexp.MustCompile(`^\PL*(?:him|he|его|него|нему|он|этого|того|тот|этот)\PL*$`)
	pplCopRe    = pplWords(`cops?|police|policeman|policewoman|policemen|policewomen|officers?|полицейск\pL*|полици\pL*|коп(?:а|у|ом|ы|ов)?|мент(?:а|у|ом|ы|ов)?|офицер\pL*`)
	pplHurtRe   = pplWords(`hurt|injured|wounded|down|downed|ground|bleeding|shot|dead|body|lying|ранен\pL*|пострадавш\pL*|истекающ\pL*|лежащ\pL*|лежит|мертв\pL*|труп\pL*|убит\pL*|тело`)
	pplVehRe    = pplWords(`driver|passenger|водител\pL*|пассажир\pL*`)
	pplAnyRe    = pplWords(`persons?|people|someone|somebody|anyone|anybody|them|they|stranger|strangers|nearest|closest|nearby|kid|enemy|enemies|attacker|attackers|target|bystander|pedestrian|` +
		`человек\pL*|люди|людей|людям|кого-нибудь|кто-нибудь|кого-то|кто-то|любого|любой|их|них|этих|тех|ближайш\pL*|враг\pL*|прохож\pL*|незнаком\pL*|цел(?:ь|и)`)
	pplWhoRe    = regexp.MustCompile(`(?:^|\PL)(?:(?:who|whoever|whose|(?:one|person|guy|man|woman|girl|kid|dude|lady|cop) that|котор\pL*)(?:\PL|$)|кто(?:[^\pL-]|$))|['’]s(?:\PL|$)`)
	pplNearRe   = pplWords(`next to|near|beside|behind|with|by|of|in front of|рядом|возле|около|у|с|со|за|перед`)
	pplThat     = `(?:the|an?|that|this|этот|этого|тот|того|эту|ту)`
	pplThose    = `(?:т(?:от|ого|ому|ем|а|у|ой)|эт(?:от|ого|ому|ом|им|а|у|ой))`
	pplAloneRe  = regexp.MustCompile(`(?i)^\s*` + pplThose + `\s*(?:[,(.!?]|$)`)
	pplBeforeRe = regexp.MustCompile(`(?i)(^|\PL)(?:том|` + pplThose + `)(\s+\pL)`)
	pplGuy      = `(?:guy|man|dude|girl|woman|lady|мужик(?:а|у|ом)?|мужчин(?:а|у|е|ой)|парень|парн(?:я|ю|ем)|женщин(?:а|у|е|ой)|девушк(?:а|у|е|ой))`
	pplRoles    = []string{"narrator", "assistant", "npc", "you", "player", "рассказчик", "игрок"}
	pplTitles   = `(?:mr|mrs|ms|miss|dr|doctor|officer|detective|мистер|миссис|мисс|доктор|офицер|детектив)\.?`
)

type pplWant struct{ female, male, cop, hurt, veh, known bool }

func pplWords(words string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|\PL)(?:` + words + `)(?:\PL|$)`)
}

// pplRead reads the kind of person a description names, in English or Russian. known is false where the description is not
// empty and holds none of the words it knows, names both a man and a woman, or tells
// who they are by what they do or whose they are. Words after "with", "next to" and the like are not read.
func pplRead(want string) pplWant {
	if strings.TrimSpace(want) == "" {
		return pplWant{known: true}
	}
	want = strings.NewReplacer("ё", "е", "down the ", "").Replace(strings.ToLower(want))
	if pplWhoRe.MatchString(want) {
		return pplWant{}
	}
	want = pplHead(want)
	w := pplWant{female: pplFemaleRe.MatchString(want) || pplHerRe.MatchString(want), male: pplMaleRe.MatchString(want) || pplHimRe.MatchString(want),
		cop: pplCopRe.MatchString(want), hurt: pplHurtRe.MatchString(want), veh: pplVehRe.MatchString(want)}
	w.known = !(w.female && w.male) && (w.female || w.male || w.cop || w.hurt || w.veh || pplAnyRe.MatchString(want))
	return w
}

func (w pplWant) fits(p Ped) bool {
	return w.known && !(w.female && p.Male) && !(w.male && !p.Male) && !(w.cop && !isCopGroup(p.Grp)) && !(w.veh && !p.Veh) &&
		!(w.hurt && !(p.Dead || p.Down || p.Ragdoll || p.DS >= 4 || (p.HP > 0 && p.HP < 150)))
}

func pplHead(want string) string {
	if near := pplNearRe.FindStringIndex(want); near != nil {
		return want[:near[0]]
	}
	return want
}

// pplSpeaker reports whether the text before a colon is the name of the player or of a known person, whole, first, last or in
// its cached Russian form, a first name ViceNet gives people, a role a model writes, or a speech label.
func pplSpeaker(label string) bool {
	label = strings.Trim(label, " *\"'“”«»")
	if isSpeechLabel(label) || slices.Contains(pplRoles, strings.ToLower(label)) {
		return true
	}
	for bg := range firstNames {
		if slices.ContainsFunc(slices.Concat(namePool(bg, true), namePool(bg, false)), func(n string) bool { return strings.EqualFold(n, label) }) {
			return true
		}
	}
	names := []string{playerName()}
	npcMu.Lock()
	for _, n := range npcs {
		names = append(names, n.Name)
	}
	npcMu.Unlock()
	for _, name := range names {
		for _, n := range pplForms(name) {
			f := strings.Fields(n)
			if strings.EqualFold(label, n) || len(f) > 0 && (strings.EqualFold(label, f[0]) || strings.EqualFold(label, f[len(f)-1])) {
				return true
			}
		}
	}
	return false
}

func pplForms(name string) []string {
	i18nMu.Lock()
	defer i18nMu.Unlock()
	if f := i18nLoadLocked("ru")[nameFormKey+name]; f != "" {
		return []string{name, f}
	}
	return []string{name}
}

// pplNamed reports whether a description names a person, in the name's own form or its cached Russian one: it is part of the
// name by whole words, the whole name or a title with the last name between words like "that" and "guy", or any part of the
// name after "guy" or the like. Only the text before a comma or a bracket is read.
func pplNamed(name, want string) bool {
	want, _, _ = strings.Cut(strings.ReplaceAll(pplHead(want), "(", ","), ",")
	want = strings.Trim(want, " .!?")
	if want == "" || name == "" || name == "someone" {
		return false
	}
	for _, n := range pplForms(name) {
		f := strings.Fields(n)
		if len(f) == 0 {
			continue
		}
		full, first, last := regexp.QuoteMeta(n), regexp.QuoteMeta(f[0]), regexp.QuoteMeta(f[len(f)-1])
		if pplWords(regexp.QuoteMeta(want)).MatchString(n) || regexp.MustCompile(`(?i)^(?:`+pplThat+`\s+)?(?:(?:`+pplTitles+`\s+)?`+full+`|`+pplTitles+`\s+`+last+`)(?:\s+`+pplGuy+`)?$|`+
			`^(?:`+pplThat+`\s+)?`+pplGuy+`\s+(?:(?:named|called|по имени)\s+)?(?:`+full+`|`+first+`|`+last+`)$`).MatchString(want) {
			return true
		}
	}
	return false
}

// pplLatin returns a description with the Russian names in it, in any singular case form, as they are stored, in lower case.
// "That one" with no name after it names nobody, although "тому" is also a form of a name.
func pplLatin(want string) string {
	if pplAloneRe.MatchString(pplHead(want)) {
		return strings.ToLower(want)
	}
	named := nameWordRe.ReplaceAllStringFunc(strings.ToLower(want), func(w string) string {
		_, n := utf8.DecodeRuneInString(w)
		return strings.ToUpper(w[:n]) + w[n:]
	})
	return strings.ToLower(strings.TrimPrefix(heardNames("x "+named), "x "))
}

// pplCalled returns a function that reports whether a description names the person of a stored name, as pplNamed does, also
// where it gives the name in a Russian case form.
func pplCalled(want string) func(name string) bool {
	latin := pplLatin(want)
	return func(name string) bool { return pplNamed(name, want) || pplNamed(name, latin) }
}

// pplInCase reports whether want is the Russian form of a stored name, whole, first or last, in any singular case form. The
// person need not be near. "That one" names nobody, although "тому" is also a form of a name.
func pplInCase(name, want string) bool {
	known := pplForms(name)
	forms, words := strings.Fields(nameFold(known[len(known)-1])), strings.Fields(nameFold(want))
	if len(forms) == 0 || len(words) == 0 || pplAloneRe.MatchString(want) || curLang().Code != "ru" {
		return false
	}
	is := func(word, form string) bool { return word == form || slices.Contains(nameCases(form), word) }
	if len(words) == 1 {
		return is(words[0], forms[0]) || is(words[0], forms[len(forms)-1])
	}
	return slices.EqualFunc(words, forms, is)
}

// pplDescribed reads a description as pplRead does, and knows nobody where it also holds the first or last name of a person
// near who fits it, in any singular case form. A word like "that" is no name there.
func pplDescribed(s *Snapshot, self, want string) pplWant {
	w, head := pplRead(want), pplHead(pplLatin(pplBeforeRe.ReplaceAllString(want, "$1$2")))
	for _, p := range s.Peds {
		if p.ID == self || !p.Human || !w.fits(p) {
			continue
		}
		for _, n := range pplForms(npcName(p.ID)) {
			if f := strings.Fields(n); n != "someone" && len(f) > 0 && pplWords(regexp.QuoteMeta(f[0])+`|`+regexp.QuoteMeta(f[len(f)-1])).MatchString(head) {
				return pplWant{}
			}
		}
	}
	return w
}

// paramText returns an action parameter's value as text, a number without an exponent.
func paramText(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}
