package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ruSpeechLabelRe = regexp.MustCompile(`^(вслух|ш[её]потом|шепчет|шепча|прошептал[аи]?|сказал[аи]?|говорит|произносит|про себя|себе под нос|лично|тихо|тихонько|негромко|вполголоса|громко|сердито|зло|злобно|нервно|тревожно|испуганно|спокойно|грустно|печально|весело|радостно|взволнованно|раздраж[её]нно|саркастично|насмешливо|игриво|кокетливо|серь[её]зно|холодно|тепло|сухо|мягко|тв[её]рдо|нежно|смеясь|улыбаясь|плача|крича|бормоча|обеспокоенно|встревоженно|напряж[её]нно|возбужд[её]нно|невозмутимо|ухмыляясь|рыдая|кричит|ответ|реплика|тон|настроение|эмоция|диалог|речь)$`)
	ruPayWordRe     = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:вот[^\pL\pN]+|(держи|плачу|заплачу|заплатил[аи]?|плати|перев(?:[её]л[аи]?|ожу|еду)|дам|даю|дал[аи]?|отда(?:м|ю|л[аи]?)|скин(?:у|ул[аи]?)|кин(?:у|ул[аи]?)|отправ(?:ил[аи]?|лю|ляю)|оплат(?:ил[аи]?|ю)|оплачу)[^\pL\pN]+(?:\pL+[^\pL\pN]+){0,3})$`)
	ruIntroRe       = regexp.MustCompile(`(?i)(?:^|[^\pL])(меня зовут|меня звать|зови меня|зовите меня|мо[её] имя)\s+\pL`)
)

var (
	ruBeatVerbRe   = regexp.MustCompile(`(?:[аяуюеоы]ет|[а-яё]{2,}ёт|[жчшщ]ет|[а-яё]{2,}ит)(?:ся)?$|тся$|нул[аи]?(?:с[яь])?$|(?:пожа|покача|посмотре|взя|закати|обня|закури|засмея|рассмея|поцелова|прошепта|прищури|вытер|отв[её])л[аи]?(?:с[яь])?$`)
	ruBeatNotVerb  = regexp.MustCompile(`^(?:может|хочет|хватит|значит|кажется|нравится|бюджет|сюжет|паштет|(?:от|за|рас|по|пере|под|у)?ч[её]т|с?ч[её]т|(?:само|верто|пуле|вз|пере|по|на|при)?л[её]т|пулемёт|миномёт|кредит|бандит|аппетит|гранит|магнит|визит|лимит|транзит|профит|дефицит|алфавит|зенит|[а-яё-]*стрит|знает|кажет)$`)
	ruBeatSureRe   = regexp.MustCompile(`^(?:вздых|вздох|улыб[ан]|улыбкой|усме[хш]|ухмыл|сме[её]тся|смеясь|засме|рассме|хмур|нахмур|кива|кивн|пожима|пожал|пожав|покач|кача[еяв]|качн|маш[еу]т|махн|отвора|отверн|отвод|сад[ия]т|огляд|озира|накл[ао]н|доста[её]т|подмиг|закат|морщ|хихик|фырк|хмык|кашля|зева|зевн|ш[её]п|прищур|пауза|голов|рук|плеч|глаз|бров|взгляд|губ)`)
	ruBeatGerundRe = regexp.MustCompile(`[а-яё]{3,}[яа]сь$|вшись$|нув$|[бвгдзклмнпрстхчшжщ]ывая$|[гкхчщ]ивая$|^(?:по|при|в)?(?:пожим|кач|подним|опуск|вздых|кив|сжим|обним|потир|вытир)ая$|^(?:пожав|покачав|взяв|закатив|скрестив|обняв|прищурив|опустив|подняв|глядя|смотря|сидя|держа|поднося|шепча|крича|плача|морща)$`)
	ruBeatNounRe   = regexp.MustCompile(`^(?:пауза|вздох|вздохом|смешок|смешком|усмешка|усмешкой|ухмылка|ухмылкой|улыбкой|ш[её]потом|вполголоса)$`)
	ruBeatFirstRe  = regexp.MustCompile(`^(?:(?:вздыха|улыба|усмеха|ухмыля|хмур|пожима|покачива|отворачива|оглядыва|озира|наклоня|доста|подмигива|закатыва|хихика|фырка|хмыка|кашля|зева|прищурива|опуска|сжима|потира|вытира|закурива|скрещива|(?:по|при)?(?:кива|кача|поднима|обнима))ю(?:сь)?|целую|морщу(?:сь)?|смеюсь|сажусь|машу|отвожу|шепчу|смотрю|гляжу|сижу|держу|подношу|кричу|плачу)$`)
	ruBeatSpokenRe = regexp.MustCompile(`^(?:я|мы|ты|вы|мне|меня|мной|мой|моя|мо[её]|мои|мою|нам|нас|давай|давайте)$`)
	ruBeatAskRe    = regexp.MustCompile(`^(?:кто|что|как|где|куда|когда|почему|зачем|если|пусть)$`)
)

// ruBeat reports whether the words between two asterisks are a roleplay beat in Russian: four or more Russian words, or
// something done or shown, with a verb in the third person, a known verb in the first, a participle or a beat noun among
// the first three words. Spoken words, stress and names written with a capital in each word are not.
func ruBeat(words []string) bool {
	names := len(words) > 1
	var low []string
	russian := 0
	for _, w := range words {
		if strings.ContainsFunc(w, isCyrillic) {
			russian++
		}
		r, _ := utf8.DecodeRuneInString(w)
		names = names && unicode.IsUpper(r)
		w = strings.TrimFunc(strings.ToLower(w), func(r rune) bool { return !unicode.IsLetter(r) })
		if ruBeatSpokenRe.MatchString(w) {
			return false
		}
		low = append(low, w)
	}
	if names || ruBeatAskRe.MatchString(low[0]) || len(low) < 3 && low[0] == "не" {
		return false
	}
	return russian >= 4 || slices.ContainsFunc(low[:min(3, len(low))], func(w string) bool {
		return ruBeatFirstRe.MatchString(w) || ruBeatNounRe.MatchString(w) || ruBeatGerundRe.MatchString(w) || ruBeatVerbRe.MatchString(w) && !ruBeatNotVerb.MatchString(w)
	})
}

// ruStress returns s without the asterisks around Russian words that go on a sentence already begun, where they stress
// the words, unless the words hold a beat no one says, such as a sigh, a shrug or a move of the head.
func ruStress(s string) string {
	var out strings.Builder
	last := 0
	for _, m := range rpPairRe.FindAllStringIndex(s, -1) {
		before, _ := utf8.DecodeLastRuneInString(strings.TrimRight(s[:m[0]], " "))
		in := strings.TrimSpace(s[m[0]+1 : m[1]-1])
		if !unicode.IsLetter(before) && !unicode.IsDigit(before) || !strings.ContainsFunc(in, isCyrillic) ||
			slices.ContainsFunc(strings.Fields(strings.ToLower(in)), ruBeatSureRe.MatchString) {
			continue
		}
		out.WriteString(s[last:m[0]] + in)
		last = m[1]
	}
	return out.String() + s[last:]
}

func upFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func isSpeechLabel(lab string) bool {
	return speechLabelWords.MatchString(lab) || ruSpeechLabelRe.MatchString(lab) || normTone(lab) != ""
}

func paidBefore(prefix string) bool {
	return payWordRe.MatchString(prefix) || ruPayWordRe.MatchString(prefix)
}

func introducesSelf(line string) bool {
	return rpIntroRe.MatchString(line) || ruIntroRe.MatchString(line)
}

func reembedLocal(m *Memory) {
	if m.EmbedModel != "local-hash-384" && (m.EmbedModel != "" || !localEmbedder()) || len(m.Embedding) != localEmbedDim {
		return
	}
	if v := localEmbed(m.Content); !allZero(v) && !slices.Equal(v, m.Embedding) {
		m.Embedding, m.EmbedModel = v, "local-hash-384"
		memDirty = true
	}
}

func localEmbedder() bool {
	cfgMu.RLock()
	p := cfg.EmbeddingProvider
	cfgMu.RUnlock()
	return p == "" || p == "local"
}

func allZero(v []float32) bool {
	for _, f := range v {
		if f != 0 {
			return false
		}
	}
	return true
}
