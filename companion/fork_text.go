package main

import (
	"regexp"
	"slices"
	"unicode"
	"unicode/utf8"
)

var (
	ruSpeechLabelRe = regexp.MustCompile(`^(вслух|ш[её]потом|шепчет|шепча|прошептал[аи]?|сказал[аи]?|говорит|произносит|про себя|себе под нос|лично|тихо|тихонько|негромко|вполголоса|громко|сердито|зло|злобно|нервно|тревожно|испуганно|спокойно|грустно|печально|весело|радостно|взволнованно|раздраж[её]нно|саркастично|насмешливо|игриво|кокетливо|серь[её]зно|холодно|тепло|сухо|мягко|тв[её]рдо|нежно|смеясь|улыбаясь|плача|крича|бормоча|обеспокоенно|встревоженно|напряж[её]нно|возбужд[её]нно|невозмутимо|ухмыляясь|рыдая|кричит|ответ|реплика|тон|настроение|эмоция|диалог|речь)$`)
	ruPayWordRe     = regexp.MustCompile(`(?i)(?:^|[^\pL])(?:вот[^\pL\pN]+|(держи|плачу|заплачу|заплатил[аи]?|плати|перев(?:[её]л[аи]?|ожу|еду)|дам|даю|дал[аи]?|отда(?:м|ю|л[аи]?)|скин(?:у|ул[аи]?)|кин(?:у|ул[аи]?)|отправ(?:ил[аи]?|лю|ляю)|оплат(?:ил[аи]?|ю)|оплачу)[^\pL\pN]+(?:\pL+[^\pL\pN]+){0,3})$`)
	ruIntroRe       = regexp.MustCompile(`(?i)(?:^|[^\pL])(меня зовут|меня звать|зови меня|зовите меня|мо[её] имя)\s+\pL`)
)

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
