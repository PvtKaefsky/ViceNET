package main

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type ruSumUnit struct {
	re *regexp.Regexp
	en string
}

var (
	ruSumGroupRe  = regexp.MustCompile(`(^|[^\d:.,+-])([1-9]\d{0,2})((?:[ \x{a0}\x{202f}]\d{3})+)(\s*(?:[^\d\s-]|$))`)
	ruSumDotRe    = regexp.MustCompile(`(^|[^\d:.,+-])([1-9]\d{0,2}(?:\.\d{3})+)(\s*\pL+|[^\d-]|$)`)
	ruSumScaleRe  = regexp.MustCompile(`(?i)^\s*(?:k|m|mil|million|grand|thousand|billion|e)$`)
	ruSumCommaRe  = regexp.MustCompile(`(\d),(\d{1,2}|\d{4,})(\D|$)`)
	ruSumHalfRe   = regexp.MustCompile(`(?i)(\d) с (половиной|четвертью)(\s+(?:тыс|тыщ|косар|миллион|млн|лям|миллиард|млрд))`)
	ruSumAfterRe  = regexp.MustCompile(`(?i)(\d)(\s+(?:тыс|тыщ|косар|миллион|млн|лям|миллиард|млрд)\pL*)( с (?:половиной|четвертью))`)
	ruSumUnitRe   = regexp.MustCompile(`(\d+(?:[.,]\d+)*)(\s*)(\pL+)\.?(?:(\s+)(\pL+))?`)
	ruHouseRe     = regexp.MustCompile(`(?i)(?:^|\PL)(?:дом(?:а|е|у)?|корпус(?:а|е)?|квартир[аеуы])\s*№?\s*\d{1,3}\s?к(?:\PL|$)`)
	ruClockOnlyRe = regexp.MustCompile(`\d{1,2}:\d{2}`)
	ruNumOnlyRe   = regexp.MustCompile(`^[\s\d$.,\x{a0}\x{202f}]*$`)
	ruCountedRe   = regexp.MustCompile(`^(?:раза?|людей|лет|года?|человека?|км|кг|метр\pL*|километр\pL*|минут\pL*|час(?:а|у|ов|ам|ами|ах|ик|ика)?|секунд\pL*|день|дн(?:я|ю|и|ей|ям|ями|ях)|недел\pL*|подписчик\pL*|просмотр\pL*|штук\pL*)$`)
	ruSumUnits    = []ruSumUnit{
		{regexp.MustCompile(`^(?:тысяч[аиу]?|тыс|тыщ[аиу]?|косар(?:ь|я|ей))$`), " thousand"},
		{regexp.MustCompile(`^(?:миллион(?:а|ов)?|млн|лям(?:а|ов)?)$`), " million"},
		{regexp.MustCompile(`^(?:миллиард(?:а|ов)?|млрд)$`), " billion"},
		{regexp.MustCompile(`^(?:доллар(?:а|ов|ы)?|бакс(?:а|ов|ы)?)$`), " dollars"},
	}
	ruSumWords = map[string]int{}
	ruSumRunRe *regexp.Regexp
	ruBareRe   = regexp.MustCompile(`(?i)^(?:(?:тысяч|тыщ)[ау]|миллион|миллиард|косарь|лям)$`)
	ruOneInRe  = regexp.MustCompile(`(?i)(?:^|\PL)(?:один|одна|выгляд\pL+)\s+на\s+миллион$`)
	ruBareIfRe = regexp.MustCompile(`(?i)(?:^|\PL)дай(?:те)?(?:\s+\pL+)?\s*$`)
	ruSaidEnd  = regexp.MustCompile(`^\s*(?:[.!?…,;:)"»*]|$)`)
	ruDigitRe  = regexp.MustCompile(`\d\s*$`)
	ruDollarRe = regexp.MustCompile(`(?i)^\s+(?:доллар|бакс)`)
	ruAtHourRe = regexp.MustCompile(`(?i)(?:^|\PL)(?:во?|ко?|до|со?|после)\s+$`)
	ruNthRe    = regexp.MustCompile(`(?i)^\s+(?:перв|втор|трет|четв[её]рт|пят|шест|седьм|восьм|девят|\pL*десят|\pL+дцат|сороков|девяност|\pL*сот|\pL*тысячн)(?:ый|ий|ой|ая|ья|ое|ье|ого|его|ому|ему|ом|ем|ым|им|ую|ые|ых)(?:\PL|$)`)

	ruDayWeek = []struct{ stem, en string }{{"понедельник", "monday"}, {"вторник", "tuesday"}, {"сред[ауы]", "wednesday"}, {"четверг", "thursday"},
		{"пятниц", "friday"}, {"суббот", "saturday"}, {"воскресень", "sunday"}}
	ruTimeNums = map[string]float64{"": 1, "один": 1, "одну": 1, "одного": 1, "два": 2, "две": 2, "двух": 2, "двум": 2, "пару": 2, "полтора": 1.5, "несколько": 3,
		"три": 3, "трех": 3, "трем": 3, "четыре": 4, "четырех": 4, "четырем": 4, "пять": 5, "пяти": 5, "шесть": 6, "шести": 6, "семь": 7, "семи": 7,
		"восемь": 8, "восьми": 8, "девять": 9, "девяти": 9, "десять": 10, "десяти": 10, "одиннадцать": 11, "одиннадцати": 11,
		"двенадцать": 12, "двенадцати": 12, "пятнадцать": 15, "двадцать": 20, "тридцать": 30, "сорок": 40}
	ruTimeInRe   = regexp.MustCompile(`(?:^|\PL)(?:через|in)\s+(?:(\d+(?:[.,]\d+)?|\pL+)\s+)?(полчаса|час(?:а|ов|ик|ика)?|минут\pL*|мин|день|дня|дней|недел[юи])(?:\PL|$)`)
	ruTimeWordRe = regexp.MustCompile(`((?:^|\PL)(?:в|к|около)\s+)(\pL+)(\s+(?:час\pL*|утра|дня|вечера|ночи)|\s*(?:[.,!?]|$))`)
	ruTimeHourRe = regexp.MustCompile(`(?:^|[^\pL\d])час (дня|ночи)`)
	ruClockRe    = regexp.MustCompile(`(?:^|[^\pL\d:.,])(?:(\pL+)\s+)?(\d{1,2})(?:([:.])(\d{2}))?(?:\s*(?:час(?:а|ов|ам)?|ч))?(?:\s+(утра|дня|вечера|ночи))?\s*(?:([.,!?)])|(\pL+)|$)`)
	ruClockEnRe  = regexp.MustCompile(`(?:at|around|by) \d{1,2}(?::\d{2})?(?: ?[ap]m)?(?:\PL|$)`)
	ruDayPartRe  = regexp.MustCompile(`(?:^|\PL)(утром|днем|вечером|ночью|обеда)(?:\PL|$)`)
	ruClockNext  = regexp.MustCompile(`^(?:у|на|возле|около|в|и|я|мы|сегодня|завтра|послезавтра|вечером|утром|днем|встретимся|увидимся|приеду|приду|заеду|буду|жди|давай|там|ок|или|дома)$`)
	ruClockPreps = map[string]bool{"в": true, "во": true, "к": true, "около": true}
	ruClockSpans = map[string]bool{"до": true, "с": true, "после": true}
)

func init() {
	var all []string
	for n, words := range map[int]string{
		1: "один одна одну одного одной", 2: "два две двух", 3: "три трёх трех", 4: "четыре четырёх четырех", 5: "пять пяти", 6: "шесть шести", 7: "семь семи", 8: "восемь восьми", 9: "девять девяти",
		10: "десять десяти", 11: "одиннадцать одиннадцати", 12: "двенадцать двенадцати", 13: "тринадцать тринадцати", 14: "четырнадцать четырнадцати", 15: "пятнадцать пятнадцати",
		16: "шестнадцать шестнадцати", 17: "семнадцать семнадцати", 18: "восемнадцать восемнадцати", 19: "девятнадцать девятнадцати", 20: "двадцать двадцати", 30: "тридцать тридцати",
		40: "сорок сорока", 50: "пятьдесят пятидесяти", 60: "шестьдесят шестидесяти", 70: "семьдесят семидесяти", 80: "восемьдесят восьмидесяти", 90: "девяносто девяноста",
		100: "сто ста", 200: "двести двухсот", 300: "триста трёхсот трехсот", 400: "четыреста четырёхсот четырехсот", 500: "пятьсот пятисот", 600: "шестьсот шестисот", 700: "семьсот семисот",
		800: "восемьсот восьмисот", 900: "девятьсот девятисот",
	} {
		for _, w := range strings.Fields(words) {
			ruSumWords[w] = n
			all = append(all, w)
		}
	}
	word := `(?:` + strings.Join(all, "|") + `|полтор[аы]|полутора|пар[ауы]|сотн[яюи]|сотен|пол[ -](?:тысячи|тыщи|миллиона|миллиарда|ляма|косаря)|полтысячи|полмиллиона|полмиллиарда|четверт(?:ь|и)|с половиной|с четвертью|тысяч[аиу]?|тыщ[аиу]?|косар(?:ь|я|ей)|миллион(?:а|ов)?|миллиард(?:а|ов)?|лям(?:а|ов)?)`
	ruSumRunRe = regexp.MustCompile(`(?i)(?:^|\PL)(` + word + `(?:\s+` + word + `)*)(?:\PL|$)`)
}

// ruSumOf returns the sum a run of number words names, and whether it holds a word for a thousand, a million or a billion. The sum is 0
// where the words do not make one number, as in a time of day.
func ruSumOf(run string) (sum int, scaled bool) {
	part, last, open := 0.0, 1<<62, false
	for _, w := range strings.Fields(strings.NewReplacer("пол-", "пол ", "с половиной", "половиной", "с четвертью", "четвертью").Replace(strings.ToLower(run))) {
		n, had, scale := ruSumWords[w], int(part), 0
		switch {
		case n >= 100 && had == 0, n >= 10 && n < 100 && had%100 == 0, n > 0 && n < 10 && had%10 == 0 && had%100 != 10:
			part += float64(n)
			continue
		case n > 0:
			return 0, false
		case had == 0 && strings.HasPrefix(w, "пар"):
			part, open = 2, true
			continue
		case had == 0 && (strings.HasPrefix(w, "полтор") || w == "полутора"):
			part, open = 1.5, true
			continue
		case part > 0 && !open && w == "половиной":
			part, open = part+0.5, true
			continue
		case part > 0 && !open && w == "четвертью":
			part, open = part+0.25, true
			continue
		case had == 0 && scaled && w == "половиной":
			sum += last / 2
			last = 0
			continue
		case had == 0 && scaled && w == "четвертью":
			sum += last / 4
			last = 0
			continue
		case (part == 0 || part == 3 && w == "четверти") && strings.HasPrefix(w, "четверт"):
			part, open = max(part, 1)/4, true
			continue
		case part == 0 && w == "пол":
			part, open = 0.5, true
			continue
		case had < 10 && strings.HasPrefix(w, "сот") && (had > 0 || w == "сотня" || w == "сотню"):
			part, open = max(part, 1)*100, false
			continue
		case had == 0 && w == "полтысячи":
			scale = 500
		case had == 0 && w == "полмиллиона":
			scale = 500000
		case had == 0 && w == "полмиллиарда":
			scale = 500000000
		case part == 0 && !ruBareRe.MatchString(w):
			return 0, false
		case ruSumUnits[0].re.MatchString(w):
			scale = 1000
		case ruSumUnits[1].re.MatchString(w):
			scale = 1000000
		case ruSumUnits[2].re.MatchString(w):
			scale = 1000000000
		}
		if scale == 0 || scale >= last {
			return 0, false
		}
		if part == 0 {
			part = 1
		}
		sum += int(part * float64(scale))
		part, last, open, scaled = 0, scale, false, true
	}
	if open {
		return 0, false
	}
	return sum + int(part), scaled
}

// ruSumsInWords returns the line with each sum said in Russian words in digits, a sum of thousands or millions as dollars.
// Words for a time of day and words before an ordinal number stay. So does "тысяча" or "миллион" alone, unless dollars or
// the end of what is said follows it, or a word for paying stands before it. Words right after digits stay too.
func ruSumsInWords(line string) string {
	var out strings.Builder
	done := 0
	for _, m := range ruSumRunRe.FindAllStringSubmatchIndex(line, -1) {
		run, before, after := line[m[2]:m[3]], line[:m[2]], line[m[3]:]
		sum, scaled := ruSumOf(run)
		dollars := ruDollarRe.MatchString(after)
		if sum == 0 || ruDigitRe.MatchString(before) || ruNthRe.MatchString(after) || !dollars && ruOneInRe.MatchString(before+run) || !scaled && !dollars && sum <= 24 && ruAtHourRe.MatchString(before) {
			continue
		}
		if ruBareRe.MatchString(run) && !dollars && !ruSaidEnd.MatchString(after) && !paidBefore(before) && !ruBareIfRe.MatchString(before) {
			continue
		}
		out.WriteString(line[done:m[2]] + strconv.Itoa(sum))
		if scaled && !dollars {
			out.WriteString(" долларов")
		}
		done = m[3]
	}
	return out.String() + line[done:]
}

// ruMoney returns the line with its Russian sums in the form amountSaid reads: sums in words in digits, digit groups
// joined, and the words for thousand, million and dollars in English, a sum of billions as dollars. A clock time, a house
// number, and a number that counts people, times or units of time or length, is dropped. A line with letters and no Cyrillic
// only has the digit groups joined that dots separate, where no word for a thousand or more follows. A line of digits alone
// with such groups is a sum in dollars, and one with a dollar sign keeps a single dot as a decimal point.
func ruMoney(line string) string {
	numOnly, dollar := ruNumOnlyRe.MatchString(line), strings.Contains(line, "$")
	line = ruSumDotRe.ReplaceAllStringFunc(line, func(s string) string {
		m := ruSumDotRe.FindStringSubmatch(s)
		unit := strings.ToLower(strings.TrimSpace(m[3]))
		switch {
		case ruSumScaleRe.MatchString(unit), numOnly && dollar && strings.Count(m[2], ".") == 1:
			return s
		case slices.ContainsFunc(ruSumUnits[:3], func(u ruSumUnit) bool { return u.re.MatchString(unit) }):
			return m[1] + strings.Replace(m[2], ".", ",", 1) + m[3]
		case numOnly && !dollar:
			m[1] += "$"
		}
		return m[1] + strings.ReplaceAll(m[2], ".", "") + m[3]
	})
	if !strings.ContainsFunc(line, isCyrillic) && !numOnly {
		return line
	}
	line = ruSumAfterRe.ReplaceAllString(line, "$1$3$2")
	line = ruSumHalfRe.ReplaceAllStringFunc(line, func(s string) string {
		m := ruSumHalfRe.FindStringSubmatch(s)
		if strings.EqualFold(m[2], "половиной") {
			return m[1] + ",5" + m[3]
		}
		return m[1] + ",25" + m[3]
	})
	line = ruHouseRe.ReplaceAllString(ruClockOnlyRe.ReplaceAllString(ruSumsInWords(line), ""), " ")
	line = ruSumGroupRe.ReplaceAllStringFunc(line, func(s string) string {
		m := ruSumGroupRe.FindStringSubmatch(s)
		return m[1] + m[2] + strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "").Replace(m[3]) + m[4]
	})
	return ruSumUnitRe.ReplaceAllStringFunc(line, func(s string) string {
		m := ruSumUnitRe.FindStringSubmatch(s)
		unit, next := strings.ToLower(m[3]), strings.ToLower(m[5])
		if ruCountedRe.MatchString(unit) || ruCountedRe.MatchString(next) {
			return m[3] + m[4] + m[5]
		}
		en := ""
		if unit == "к" && m[2] == "" {
			en = "k"
		}
		for _, u := range ruSumUnits {
			if u.re.MatchString(unit) {
				en = u.en
			}
		}
		if en == "" {
			return s
		}
		num := m[1]
		if i := strings.IndexByte(num, ','); en != " dollars" && i >= 0 && strings.Count(num, ",") == 1 {
			num = num[:i] + "." + num[i+1:]
		}
		if v, err := strconv.ParseFloat(num, 64); err == nil && en == " billion" {
			num, en = strconv.Itoa(int(math.Round(v*1e9))), " dollars"
			if ruSumUnits[3].re.MatchString(next) {
				return num + en
			}
		}
		return num + en + m[4] + m[5]
	})
}

// ruPrice returns a price the AI wrote in the form parsePrice reads: a comma that exactly three digits do not follow as a
// decimal point, and the rest as ruMoney gives it, a sum in dollars as digits alone.
func ruPrice(s string) string {
	if ruNumOnlyRe.MatchString(s) {
		s = strings.ReplaceAll(s, "$", "")
	}
	return strings.TrimSuffix(ruMoney(ruSumCommaRe.ReplaceAllString(s, "$1.$2$3")), " dollars")
}

// ruWhen returns s with its Russian words for a day and a time rewritten to the English ones parseWhen reads, counting days
// from now. A text without Cyrillic, or with no such words, is returned unchanged. A text about yesterday, or whose only time
// starts or ends a span, gives an empty string.
func ruWhen(s string, now time.Time) string {
	if !strings.ContainsFunc(s, isCyrillic) {
		return s
	}
	l := strings.NewReplacer("ё", "е", "днем рожден", "", "днём рожден", "").Replace(strings.ToLower(s))
	has := func(re string) bool { return regexp.MustCompile(`(?:^|\PL)(?:` + re + `)(?:\PL|$)`).MatchString(l) }
	if has(`вчера|позавчера|сегодня утром`) {
		return ""
	}
	day := ""
	if m := ruTimeInRe.FindStringSubmatch(l); m != nil {
		n, known := ruTimeNums[m[1]]
		if v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64); err == nil {
			n, known = v, true
		}
		switch {
		case !known:
			return ""
		case m[2] == "полчаса":
			return "in 0.5 hours"
		case strings.HasPrefix(m[2], "час"):
			return fmt.Sprintf("in %g hours", n)
		case strings.HasPrefix(m[2], "мин"):
			return fmt.Sprintf("in %g minutes", n)
		case strings.HasPrefix(m[2], "недел"):
			n *= 7
		}
		if n < 1 || n > 7 || m[2] == "день" && m[1] == "" {
			return ""
		}
		day = strings.ToLower(now.AddDate(0, 0, int(n)).Weekday().String())
		if n == 7 {
			day = "next " + day
		}
	}
	switch {
	case day != "":
	case has(`послезавтра`):
		day = strings.ToLower(now.AddDate(0, 0, 2).Weekday().String())
	case has(`завтра`):
		day = "tomorrow"
	default:
		for _, d := range ruDayWeek {
			if has(d.stem + `\pL{0,3}`) {
				day = d.en
				if has(`следующ\pL+`) {
					day = "next " + day
				}
				break
			}
		}
	}
	clock, span := ruClock(l)
	if clock == "" {
		clock = strings.TrimSpace(ruClockEnRe.FindString(l))
	}
	part := ""
	switch {
	case clock == "" && has(`полдень|полудню|обед|обеду`):
		clock = "at noon"
	case clock == "" && has(`полночь|полуночи`):
		clock = "at midnight"
	case has(`вечером`):
		part = "this evening"
	case has(`ночью`):
		part = "tonight"
	case clock == "" && has(`днем|после обеда`):
		clock = "at 3:00 pm"
	case has(`утром`) && clock == "":
		part = "morning"
	case day == "" && clock == "" && !span && has(`позже|попозже`) && !has(`не позже`):
		part = "later"
	}
	out := strings.Join(strings.Fields(day+" "+part+" "+clock), " ")
	if out == "" && !span {
		return s
	}
	return out
}

func ruClock(l string) (clock string, span bool) {
	l = ruTimeHourRe.ReplaceAllString(l, " 1 $1")
	l = ruTimeWordRe.ReplaceAllStringFunc(l, func(s string) string {
		m := ruTimeWordRe.FindStringSubmatch(s)
		if n := ruTimeNums[m[2]]; n >= 1 && n <= 12 && n != 1.5 {
			return m[1] + strconv.Itoa(int(n)) + m[3]
		}
		return s
	})
	for i := 0; i < len(l); {
		m := ruClockRe.FindStringSubmatchIndex(l[i:])
		if m == nil {
			break
		}
		g := func(k int) string {
			if m[2*k] < 0 {
				return ""
			}
			return l[i+m[2*k] : i+m[2*k+1]]
		}
		prep, sep, mins, part, next := g(1), g(3), g(4), g(5), g(7)
		h, _ := strconv.Atoi(g(2))
		i += m[5]
		if ruClockSpans[prep] {
			span = true
			continue
		}
		sure := sep == ":" || part != "" && part != "дня"
		if h > 23 || !sure && !(ruClockPreps[prep] && (part != "" || next == "" || ruClockNext.MatchString(next))) {
			continue
		}
		if mins == "" {
			mins = "00"
		}
		if part == "" {
			said := l[:i-m[5]+m[4]]
			said = said[strings.LastIndexAny(said, ".,!?;")+1:]
			if w := ruDayPartRe.FindAllStringSubmatch(said, -1); w != nil {
				part = w[len(w)-1][1]
			} else if w := ruDayPartRe.FindStringSubmatch(next); w != nil {
				part = w[1]
			}
		}
		ap := ""
		switch {
		case h > 12 || h == 0:
		case part == "утра", part == "утром" && h < 12, part == "днем" && h > 6 && h < 12, (part == "ночи" || part == "ночью") && (h < 6 || h == 12), (part == "вечера" || part == "вечером") && h == 12:
			ap = " am"
		case part != "":
			ap = " pm"
		}
		return fmt.Sprintf("at %d:%s%s", h, mins, ap), span
	}
	return "", span
}
