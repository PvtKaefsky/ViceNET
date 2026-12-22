package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	ruSumGroupRe  = regexp.MustCompile(`(^|[^\d:.,+-])([1-9]\d{0,2})((?:[ .\x{a0}\x{202f}]\d{3})+)(\s*(?:[^\d\s-]|$))`)
	ruSumUnitRe   = regexp.MustCompile(`(\d+(?:[.,]\d+)*)(\s*)(\pL+)\.?(?:(\s+)(\pL+))?`)
	ruHouseRe     = regexp.MustCompile(`(?i)(?:^|\PL)(?:дом(?:а|е|у)?|корпус(?:а|е)?|квартир[аеуы])\s*№?\s*\d{1,3}\s?к(?:\PL|$)`)
	ruClockOnlyRe = regexp.MustCompile(`\d{1,2}:\d{2}`)
	ruNumOnlyRe   = regexp.MustCompile(`^[\s\d$.,\x{a0}\x{202f}]*$`)
	ruCountedRe   = regexp.MustCompile(`^(?:раза?|людей|лет|года?|человека?|км|кг|метр\pL*|километр\pL*|минут\pL*|час(?:а|у|ов|ам|ами|ах|ик|ика)?|секунд\pL*|день|дн(?:я|ю|и|ей|ям|ями|ях)|недел\pL*|подписчик\pL*|просмотр\pL*|штук\pL*)$`)
	ruSumUnits    = []struct {
		re *regexp.Regexp
		en string
	}{
		{regexp.MustCompile(`^(?:тысяч[аиу]?|тыс|тыщ[аиу]?|косар(?:ь|я|ей))$`), " thousand"},
		{regexp.MustCompile(`^(?:миллион(?:а|ов)?|млн|лям(?:а|ов)?)$`), " million"},
		{regexp.MustCompile(`^(?:доллар(?:а|ов|ы)?|бакс(?:а|ов|ы)?)$`), " dollars"},
	}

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

// ruMoney returns the line with its Russian sums in the form amountSaid reads: digit groups joined, and the words for
// thousand, million and dollars in English. A clock time, a house number, and a number that counts people, times or units of time or length, is dropped. A line
// with letters and no Cyrillic is returned unchanged.
func ruMoney(line string) string {
	numOnly := ruNumOnlyRe.MatchString(line)
	if !strings.ContainsFunc(line, isCyrillic) && !numOnly {
		return line
	}
	line = ruHouseRe.ReplaceAllString(ruClockOnlyRe.ReplaceAllString(line, ""), " ")
	line = ruSumGroupRe.ReplaceAllStringFunc(line, func(s string) string {
		m := ruSumGroupRe.FindStringSubmatch(s)
		if numOnly && strings.Contains(m[3], ".") {
			return s
		}
		return m[1] + m[2] + strings.NewReplacer(" ", "", ".", "", "\u00a0", "", "\u202f", "").Replace(m[3]) + m[4]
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
		return num + en + m[4] + m[5]
	})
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
