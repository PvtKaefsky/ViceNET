package main

import (
	"slices"
	"strings"
	"testing"
)

func Test_RUORD_112_WhoseNumber(t *testing.T) {
	withLanguage(t, "ru", nil)
	g := lifeGame(t)
	maria := lifePerson(t, g, "Maria", "1048f469dbfdc811", false, false)
	withForm(t, "Maria", "Мария")
	if phoneOf(maria.Key) == "" {
		t.Fatal("no number for Maria")
	}
	has := NPC{Key: "vn:ru112", Name: "Hana Nguyen", Numbers: []string{maria.Key}}
	without := NPC{Key: "vn:ru112b", Name: "Hana Nguyen"}
	for _, l := range []string{"Вот номер Марии: 555-1234", "Вот номер Марии: (305) 555-1234"} {
		s, a, prm := fixNumberOwnership(has, l, "GiveContactToPlayer", nil)
		if a != "ShareNumber" || prm["whose"] != "Maria" {
			t.Errorf("with her number: %q %q %v", s, a, prm)
		}
		s, a, _ = fixNumberOwnership(without, l, "GiveContactToPlayer", nil)
		if a != "" || s != "Вот номер Марии. Вообще-то, этого номера у меня нет." {
			t.Errorf("without her number: %q %q", s, a)
		}
	}
	if got := numberOwnerInLine(without, "Мой номер 555-1234"); got != "" {
		t.Errorf("own number: %q", got)
	}
	if got := numberOwnerInLine(without, "Номер дома 555"); got != "" {
		t.Errorf("house number: %q", got)
	}
	checkLines(t, ownNumberRe, true, "Мой номер 555-1234")
	if got := noNumberLine("Держи —.", "Марии"); got != "Держи. Вообще-то, этого номера у меня нет." {
		t.Errorf("dangling: %q", got)
	}
	withLanguage(t, "en", nil)
	s, _, _ := fixNumberOwnership(without, "For Sherene? Sure, it's 555-123-4567.", "GiveContactToPlayer", nil)
	if !strings.HasSuffix(s, "Actually, I don't have Sherene's number on me.") {
		t.Errorf("English: %q", s)
	}
}

func Test_RUORD_113_PastWords(t *testing.T) {
	checkLines(t, pastQuestionRe, true, "Помнишь, что тогда было?")
	checkLines(t, pastQuestionRe, false, "Запомни это место")
	checkLines(t, pastClaimRe, true, "Помнишь, когда мы гуляли по пляжу?", "В прошлый раз ты обещал")
	for act, l := range map[string]string{
		"apology": "Прости меня, я виноват", "insult": "Ты идиот", "compliment": "Отличная работа", "reassurance": "Всё будет хорошо",
		"confession": "Должен тебе признаться", "disclosure": "Я вырос на этой улице", "promise": "Обещаю, что приду",
		"refusal": "Нет, спасибо", "invitation": "Хочешь выпить?", "concern": "Ты в порядке?",
		"agreement": "Ты прав", "disagreement": "Это неправда",
	} {
		if got := classifySpeechAct(l); !slices.Contains(got, act) {
			t.Errorf("%q: %v, want %s", l, got, act)
		}
	}
	for _, l := range []string{"Ты ни в чём не виноват"} {
		if slices.Contains(classifySpeechAct(l), "apology") {
			t.Errorf("%q is an apology", l)
		}
	}
	if slices.Contains(classifySpeechAct("Нет проблем, пойду"), "refusal") {
		t.Error("Нет проблем, пойду is a refusal")
	}
	for theme, l := range map[string]string{
		"kindness": "Он помог мне тогда", "generosity": "Она купила мне кофе", "betrayal": "Ты меня предал",
		"rejection": "Она меня отшила", "belonging": "Теперь ты один из нас", "achievement": "У нас всё получилось",
		"humiliation": "Он унизил меня при всех", "reconciliation": "Мы наконец помирились", "disappointment": "Он так и не пришёл",
		"affection": "Она обняла меня", "loss": "Мы потеряли нашего друга",
	} {
		if got := themesFromText(l); !slices.Contains(got, theme) {
			t.Errorf("%q: %v, want %s", l, got, theme)
		}
	}
}

func Test_RUORD_114_SupportViolenceOwners(t *testing.T) {
	withLanguage(t, "ru", nil)
	for _, c := range []struct {
		name    string
		match   func(string) bool
		yes, no []string
	}{
		{"support", sitSupportRe.MatchString, []string{"Ты в порядке?"}, []string{"Всё в порядке"}},
		{"violence", violentOutcome, []string{"Они громят заведение"}, []string{"Они гремят посудой"}},
		{"owners", commercialTalkRe.MatchString, []string{"Кому принадлежит это здание?"}, []string{"Кто это?"}},
		{"vip", vipWorkRe.MatchString, []string{"Адвокат", "Директор банка", "Риелтор"}, []string{"Всё в порядке", "Они гремят посудой", "Кто это?", "Пекарь"}},
	} {
		for _, l := range c.yes {
			if !c.match(l) {
				t.Errorf("%s: %q does not match", c.name, l)
			}
		}
		for _, l := range c.no {
			if c.match(l) {
				t.Errorf("%s: %q matches", c.name, l)
			}
		}
	}
}

func Test_RUORD_115_Sounds(t *testing.T) {
	for l, tag := range map[string]string{
		"хихикает": "giggle", "усмехается": "chuckle", "смеётся": "laugh", "ухмыляется": "snicker", "стонет": "moan",
		"кряхтит": "groan", "вздыхает": "sigh", "ахает": "gasp", "тяжело дышит": "panting", "всхлипывает": "sobbing",
		"хмыкает": "scoff", "фыркает": "snort", "кашляет": "cough", "прочищает горло": "clearing throat", "зевает": "yawn",
		"шепчет": "whispering",
	} {
		if got := fishAudioSpokenText("*" + l + "* Ладно."); got != "["+tag+"] Ладно." {
			t.Errorf("%q: %q", l, got)
		}
	}
}

func Test_RUORD_120_Arrest(t *testing.T) {
	for _, l := range []string{"Вы арестованы", "Ты арестован", "Руки на капот", "Поехали в участок", "Вызываю подкрепление", "Не двигайтесь, вы арестованы"} {
		if !copArrestLine(l) {
			t.Errorf("%q arrests nobody", l)
		}
	}
	for _, l := range []string{"Вы не арестованы", "Ещё раз, и я тебя арестую", "Стой, или вызову подкрепление", "Его вчера арестовали"} {
		if copArrestLine(l) {
			t.Errorf("%q arrests the player", l)
		}
	}
}

func Test_RUORD_113_114_LookalikeLines(t *testing.T) {
	withLanguage(t, "ru", nil)
	if got := numberOwnerInLine(NPC{Name: "Mia Torres"}, "Мой номер Триста пять, девять-семь-ноль, восемь-шесть-два-ноль."); got != "" {
		t.Errorf("a number word owns the number: %q", got)
	}
	for act, lines := range map[string][]string{
		"refusal":    {"Не буду спорить, ты прав", "Не могу дождаться!", "Нет, ну ты видел?"},
		"promise":    {"Не обещаю, что приду", "Я не клянусь"},
		"compliment": {"Я не молодец", "Это не отличная работа"},
	} {
		for _, l := range lines {
			if slices.Contains(classifySpeechAct(l), act) {
				t.Errorf("%q is read as %s", l, act)
			}
		}
	}
	for _, l := range []string{"Не стало лучше", "Я потерял мои ключи", "Никто не погиб"} {
		if slices.Contains(themesFromText(l), "loss") {
			t.Errorf("%q is a loss", l)
		}
	}
	for _, l := range []string{"Он разнесёт слухи по всему району", "Уйдёт с разбитым сердцем", "Переговоры сломаются, и он уйдёт", "Пожалуется избирателям", "Уйдёт молча, без драки", "Купит статуэтку дракона", "Они напали на след", "Они пнули мяч"} {
		if violentOutcome(l) {
			t.Errorf("%q is violent", l)
		}
	}
	for _, l := range []string{"Разнесёт бар", "Изобьёт охранника", "Они нападут ночью", "Сломает тебе руку", "Начнётся драка"} {
		if !violentOutcome(l) {
			t.Errorf("%q is not violent", l)
		}
	}
}

func Test_RUORD_120_NoArrest(t *testing.T) {
	for _, l := range []string{"Извините, что я вас задерживаю", "Я вас задерживаю ненадолго", "Я вас арестую, если не уйдёте", "Дёрнешься - ты арестован", "Попробуй только - я тебя арестую", "Положи руки на руль", "Вы арестованы?"} {
		if copArrestLine(l) {
			t.Errorf("%q is an arrest", l)
		}
	}
}

func Test_RUORD_114_120_EndingsAndWarnings(t *testing.T) {
	for _, l := range []string{"Он зарезервирует зал у конкурентов", "Он разнесёт всем, что вы жадный", "Он разнесёт эту новость по городу"} {
		if violentOutcome(l) {
			t.Errorf("%q is violent", l)
		}
	}
	for _, l := range []string{"Нападение на бар", "Дело дойдёт до драки", "Устроят погром", "Зарежу его", "Разнесут всё"} {
		if !violentOutcome(l) {
			t.Errorf("%q is not violent", l)
		}
	}
	for _, l := range []string{"Вы арестованы, и если будете сопротивляться, будет хуже", "Ты арестован, а если дёрнешься, я стреляю"} {
		if !copArrestLine(l) {
			t.Errorf("%q is no arrest", l)
		}
	}
}

func Test_RUORD_120_ArrestWithAQuestion(t *testing.T) {
	for _, l := range []string{"Вы арестованы, понятно?", "Ты арестован, ясно?", "Вы арестованы, и если дёрнетесь, я стреляю"} {
		if !copArrestLine(l) {
			t.Errorf("%q is no arrest", l)
		}
	}
}

func Test_RUORD_120_Threats(t *testing.T) {
	for _, l := range []string{"Ещё шаг - и ты арестован!", "Вы арестованы, если не уберётесь"} {
		if copArrestLine(l) {
			t.Errorf("%q is an arrest", l)
		}
	}
}

func Test_RUORD_113_NoFightComes(t *testing.T) {
	for _, l := range []string{"Дело не дойдёт до драки", "Уйдёт, не доводя до драки"} {
		if violentOutcomeRe.MatchString(l) {
			t.Errorf("%q is violent", l)
		}
	}
}
