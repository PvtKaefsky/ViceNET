package main

import (
	"cmp"
	"errors"
	"regexp"
	"slices"
	"strings"
)

const (
	ownMy   = `мо(?:й|я|е|и|его|ему|им|ем|ей|ею|ю|их|ими)`
	ownCase = `(?:а|я|ы|и|е|у|ю|ой|ей|ом|ем|ов|й|ь|ью|ам|ям|ами|ями|ах|ях)?`
)

var (
	ownWhoRe = regexp.MustCompile(`^(?:(` + ownMy + `)|(?:тво(?:й|я|е|и|его|ему|им|ем|ей|ею|ю|их|ими)|ваш(?:а|е|и|его|ему|им|ем|ей|ею|у|их|ими)?)|(друг(?:ой|ая|ое|ие|ого|ому|им|ом|ую|ою|их|ими)))$`)

	ownKinds = []struct {
		re *regexp.Regexp
		en string
	}{
		{regexp.MustCompile(`^офис` + ownCase + `$`), "office"},
		{regexp.MustCompile(`^(?:дом|квартир|особняк|вилл|резиденци)` + ownCase + `$`), "house"},
		{regexp.MustCompile(`^(?:склад|гараж)` + ownCase + `$`), "warehouse"},
		{regexp.MustCompile(`^(?:штаб` + ownCase + ` банды|убежищ` + ownCase + `)$`), "crew headquarters"},
		{regexp.MustCompile(`^штаб(?:-квартир)?` + ownCase + `$`), "headquarters"},
		{regexp.MustCompile(`^(?:клуб|бар)` + ownCase + `$`), "club"},
		{regexp.MustCompile(`^(?:недвижимост|здани|помещени|собственност)` + ownCase + `$`), "property"},
	}
)

// ownPlaceWords returns the Russian words q for a place of the player's as the English ones that possessiveRe reads, such
// as "my other house". The words may stand in any order and grammatical case. q must hold nothing but whose the place is
// and its kind, else it stays as it is.
func ownPlaceWords(q string) string {
	if !strings.ContainsFunc(q, isCyrillic) {
		return q
	}
	player := nameCases(nameFold(strings.Fields(displayName(playerName()) + " x")[0]))
	who, other, kind := "", "", []string{}
	for _, w := range strings.Fields(nameFold(q)) {
		m := ownWhoRe.FindStringSubmatch(w)
		switch {
		case m == nil && slices.Contains(player, w):
			who = "your "
		case m == nil:
			kind = append(kind, w)
		case m[2] != "":
			other = "other "
		case m[1] != "":
			who = "my "
		default:
			who = "your "
		}
	}
	for _, k := range ownKinds {
		if who != "" && k.re.MatchString(strings.Join(kind, " ")) {
			return who + other + k.en
		}
	}
	return q
}

// ownPlaceName returns the stored name of the player's building or business that shows under the Russian name q, in any
// grammatical case. Any other q stays as it is. The caller must not hold wrMu.
func ownPlaceName(q string) string {
	if !strings.ContainsFunc(q, isCyrillic) {
		return q
	}
	worldEnsure()
	wrMu.Lock()
	var names []string
	for _, id := range wrSortedPropIDsLocked() {
		var p WRProperty
		if !effectiveLocked("property", id, &p) {
			continue
		}
		if p.OwnerID == "player" {
			names = append(names, p.Name, p.Place)
		}
		for _, b := range p.Businesses {
			if b.OwnerID == "player" || b.Operator == "player" {
				names = append(names, b.Name)
			}
		}
	}
	wrMu.Unlock()
	said := nameWords(q)
	for _, n := range names {
		if slices.EqualFunc(nameWords(placesShown(n)), said, func(a, b nameWord) bool { return a.key == b.key }) {
			return n
		}
	}
	return q
}

// landlordOptionsRu holds the Russian of the exact options that upstream's templates give the decision of a landlord job.
// They show for such a job only, and never go into the dictionary: "in", "out" and "interested" would match other texts.
var landlordOptionsRu = map[string]string{
	"demand payment":               "потребовать оплату",
	"accept a partial payment":     "принять часть суммы",
	"give an extension":            "дать отсрочку",
	"forgive it":                   "простить долг",
	"give the extension":           "дать отсрочку",
	"refuse":                       "отказать",
	"side with them":               "поддержать эту жалобу",
	"side with the other occupant": "поддержать другую сторону",
	"stay out of it":               "не вмешиваться",
	"renew at the same rent":       "продлить за ту же плату",
	"renew at a higher rent":       "продлить и поднять плату",
	"don't renew":                  "не продлевать",
	"let them go":                  "отпустить",
	"ask them to stay":             "попросить остаться",
	"lease it to them":             "сдать помещение",
	"rent it to them":              "сдать в аренду",
	"not interested":               "неинтересно",
	"interested":                   "интересно",
	"another meeting":              "встретиться ещё раз",
	"sell at the offer":            "продать за эту цену",
	"not selling":                  "не продавать",
	"in":                           "войти в долю",
	"out":                          "не участвовать",
}

// landlordOptions returns the exact options that the template id gives a decision, none for any other template.
func landlordOptions(id string) []string {
	t, _ := worldEventByID(id)
	_, list, ok := strings.Cut(t.Seed, "(options exactly: ")
	if !ok {
		return nil
	}
	list, _, _ = strings.Cut(list, ")")
	return strings.Split(list, ", ")
}

func optionFold(s string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(s), "’", "'"))
}

// questFits does what validateQuest does. With the language ru, it also refuses a landlord job whose decision has other
// options than its template, and stores the others as the template spells them, in the order they came in.
func questFits(q *Quest) error {
	exact := landlordOptions(q.TemplateID)
	if exact == nil || curLang().Code != "ru" {
		return validateQuest(q)
	}
	stored := map[string]string{}
	for _, e := range exact {
		stored[optionFold(e)] = e
	}
	var wrong *QuestObjective
	for _, o := range q.Objectives {
		if o == nil || o.Type != "MakeDecision" {
			continue
		}
		given := decisionOptions(o)
		options := make([]any, 0, len(exact))
		for _, s := range given {
			if e := stored[optionFold(s)]; e != "" && !slices.Contains(options, any(e)) {
				options = append(options, e)
			}
		}
		if len(options) != len(exact) || len(given) != len(exact) {
			wrong = o
			continue
		}
		o.Params["options"] = options
		for s, id := range o.OnDecision {
			if e := stored[optionFold(s)]; e != "" && e != s {
				delete(o.OnDecision, s)
				o.OnDecision[e] = id
			}
		}
	}
	invalid := validateQuest(q)
	if wrong != nil {
		said := "objective " + wrong.ID + ": its options stay in English, exactly: " + strings.Join(exact, ", ")
		if invalid != nil && !strings.Contains(invalid.Error(), ": options: ") {
			said += "; " + invalid.Error()
		}
		return errors.New(said)
	}
	return invalid
}

// landlordOptionsShown returns the options of the decision o of q joined by "или", in Russian where q is a landlord job.
func landlordOptionsShown(q Quest, o *QuestObjective) string {
	options := decisionOptions(o)
	if landlordOptions(q.TemplateID) != nil {
		for i, s := range options {
			options[i] = cmp.Or(landlordOptionsRu[s], s)
		}
	}
	return strings.Join(options, " или ")
}

// landlordProgress returns the progress of the step o of q, with the options in it as landlordOptionsShown gives them
// where the language is ru and q is a landlord job.
func landlordProgress(q Quest, o *QuestObjective) string {
	head, ok := strings.CutSuffix(o.Progress, strings.Join(decisionOptions(o), " or "))
	if !ok || o.Type != "MakeDecision" || curLang().Code != "ru" || landlordOptions(q.TemplateID) == nil {
		return o.Progress
	}
	return head + landlordOptionsShown(q, o)
}

var soldWhatRu = map[string]string{"здание": "building", "помещение": "building", "бизнес": "business", "дело": "business",
	"оба": "both", "и то и другое": "both", "вместе": "both"}

// soldWhat returns the Russian words what for the thing that is sold as the value that sellToNPCWhat reads. Any other
// text stays as it is.
func soldWhat(what string) string { return cmp.Or(soldWhatRu[what], what) }

var propertyJobs = []struct {
	re *regexp.Regexp
	en string
}{
	{answWord(`бандит(?:ка)?`), "gang member"}, {answWord(`дилер(?:ша)?`), "dealer"},
	{answWord(`(?:юрист|адвокат)(?:ка|есса)?`), "lawyer"}, {answWord(`бухгалтер(?:ша)?`), "accountant"}, {answWord(`консультант(?:ка)?`), "consultant"},
	{answWord(`советни(?:к|ца)`), "advisor"}, {answWord(`преступни(?:к|ца)`), "criminal"},
	{answWord(`владел(?:ец|ица)`), "owner"}, {answWord(`бизнесмен(?:ка)?|бизнес(?:-леди|вумен)`), "business"}, {answWord(`предприниматель(?:ница)?`), "entrepreneur"},
	{answWord(`инвестор(?:ша)?`), "investor"}, {answWord(`застройщи(?:к|ца)`), "developer"}, {answWord(`арендодатель(?:ница)?`), "landlord"},
	{answWord(`политик(?:есса)?`), "politician"}, {answWord(`мэр(?:ша)?`), "mayor"}, {answWord(`банкир(?:ша)?`), "banker"},
}

// propertyJob returns the job s, with the English words that upstream's checks of property jobs look for after a Russian one.
func propertyJob(s string) string {
	if !strings.ContainsFunc(s, isCyrillic) {
		return s
	}
	out := s
	for _, j := range propertyJobs {
		if j.re.MatchString(s) {
			out += ", " + j.en
		}
	}
	return out
}
