package main

import (
	"strings"
	"testing"
)

func Test_TALK_16_MisheardNameReachesThePerson(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Bob Stone": "Боб Стоун", "Lucia Caminos": "Лючия Каминос", "Rachel Fox": "Рэйчел Фокс", "Rachel Green": "Рейчел Грин", "Kyle Wilson": "Кайл Уилсон"},
		"Bob Stone", "Lucia Caminos", "Rachel Fox", "Kyle Wilson")
	s := *currentWorld()
	s.Player.Aim = ids[0]
	setWorld(&s)
	for line, want := range map[string]int{
		"Лусия, иди сюда": 1, "Люсия, иди сюда": 1, "Лучия, иди сюда": 1, "Лючия, иди сюда": 1, "Люся, иди сюда": 1, "Луси, иди сюда": 1,
		"люся, иди сюда": 1, "Луси иди сюда": 1, "Люсей, иди сюда": 1, "Привет, Лусиа!": 1, "Рейчел, иди сюда": 2, "Эй, Рэчел, стой": 2, "Иди сюда": 0,
		"Кайл, стреляй в неё.": 3, "Кайл Уилсон, стреляй в неё.": 3, "Скажи Кайлу": 3,
	} {
		if got, why := selectTarget(line); got != ids[want] {
			t.Errorf("%q goes to %q (%s), want %q", line, npcName(got), why, npcName(ids[want]))
		}
	}
	for in, want := range map[string]string{
		"Скажи Люсе, что я жду":    "Скажи Lucia, что я жду",
		"Позови Рейчелу":           "Позови Rachel",
		"Кайл Уилсон, стой":        "Kyle Wilson, стой",
		"Лючия, где Рейчел?":       "Lucia, где Рейчел?",
		"Рейчел иди сюда":          "Рейчел иди сюда",
		"рейчел, иди сюда":         "рейчел, иди сюда",
		"РЕЙЧЕЛ, СТОЙ":             "РЕЙЧЕЛ, СТОЙ",
		"Это Рой, а Боба не видно": "Это Рой, а Bob не видно",
	} {
		if got := heardNames(in); got != want {
			t.Errorf("heardNames(%q) = %q, want %q", in, got, want)
		}
	}
}

func Test_TALK_16_ModelReadsTheStoredName(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Lucia Caminos": "Лючия Каминос"}, "Bob Stone", "Lucia Caminos")
	asked := ""
	talkAI(t, func(body string) string { asked = body; return "s2" })
	if got, why := selectTarget("Люся, иди сюда"); got != ids[1] || !strings.Contains(asked, `: Lucia, иди сюда`) {
		t.Errorf("goes to %q (%s), the model was asked %s", npcName(got), why, asked)
	}
}

func Test_TALK_16_NamesAreLearnedOnlyFromKnownForms(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Bob Stone": "Боб Стоун", "Lucia Caminos": "Лючия Каминос", "Jason": "Джейсон"}, "Bob Stone", "Lucia Caminos")
	withPlayerName(t, "")
	s := *currentWorld()
	s.Player.PC = pcJason
	setWorld(&s)
	for _, line := range []string{"Это Майкл Джексон", "Видел вчера Джексона?", "Я говорил с Люсей", "Позови Лусию"} {
		if got := latinNames(line); got != line {
			t.Errorf("latinNames(%q) = %q", line, got)
		}
		if got := heardNames(line); strings.Contains(got, "Jason") {
			t.Errorf("heardNames(%q) = %q", line, got)
		}
	}
	if got := heardNames("Позови Лусию"); got != "Позови Lucia" {
		t.Errorf("%q, near %v", got, ids)
	}
	noteNPCNamesHeard("player", "Я говорил с Люсей")
	if knowsNameOf(ids[0], ids[1]) {
		t.Error("a misheard form taught Lucia's name")
	}
	noteNPCNamesHeard("player", "Я говорил с Лючией")
	if !knowsNameOf(ids[0], ids[1]) {
		t.Error("the known form taught nobody")
	}
}

func Test_TALK_17_MisheardNameFitsTwoOrAnother(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Bob Stone": "Боб Стоун", "Karina Reed": "Карина Рид", "Corina Fox": "Корина Фокс", "Molly Hill": "Молли Хилл", "Milly Bell": "Милли Белл",
		"Lucia Caminos": "Лючия Каминос", "Lucy Moon": "Люси Мун"},
		"Bob Stone", "Karina Reed", "Corina Fox", "Molly Hill", "Lucia Caminos")
	for _, line := range []string{"Керина, иди сюда", "Денис, иди сюда", "Милли, иди сюда", "Позови Керину", "Я говорил с Люси", "Марина, иди сюда"} {
		if got := heardNames(line); got != line {
			t.Errorf("heardNames(%q) = %q", line, got)
		}
		if got, _ := selectTarget(line); got != ids[0] {
			t.Errorf("%q goes to %q, want the nearest", line, npcName(got))
		}
	}
	if got := heardNames("Корина, иди сюда"); got != "Corina, иди сюда" {
		t.Error(got)
	}
}

func Test_TALK_18_OrdinaryWordIsNoMisheardName(t *testing.T) {
	forms := map[string]string{"Vernon Lee": "Вернон Ли", "Brandon Hall": "Брэндон Холл", "Brianna Day": "Брайан Дэй", "Dana Reed": "Дана Рид", "Troy King": "Трой Кинг", "Tina West": "Тина Уэст",
		"Lucia Caminos": "Лючия Каминос", "Sherene Cox": "Шерин Кокс", "Miller Tan": "Миллер Тан", "Cedric Poe": "Седрик По", "Andres Paz": "Андрес Пас", "Martin Ray": "Мартин Рэй", "Lucy Moon": "Люси Мун",
		"Paula Diaz": "Пола Диас", "Marina Cole": "Марина Коул", "Pasha Orr": "Паша Орр", "Marta Bell": "Марта Белл", "Slava Kim": "Слава Ким", "Lada Berg": "Лада Берг", "Mark Hill": "Марк Хилл", "Kurt Voss": "Курт Восс", "Carmen Ruiz": "Кармен Руис"}
	names := []string{"Bob Stone"}
	for n := range forms {
		names = append(names, n)
	}
	talkPeople(t, forms, names...)
	for _, line := range []string{"Верно, поехали", "Братан, стой", "Дама, подождите", "Твой?", "Типа, да", "Люди, стойте", "Лучше, чем вчера", "Шериф, не стреляйте", "Мистер, стойте",
		"Старик, подожди", "Адрес?", "Тише! Держи. Дай, пожалуйста", "Девушка, привет", "Парень, стой", "Дала, взяла, ушла", "Верно говоришь", "Люди говорят, что тут опасно", "Лучи, море, песок", "Пока!", "Эй, Пошли.", "Машина!", "Папа!", "Марка!", "Слова!", "Слива!", "Эй, Лапы.", "Где твоя Маска?", "Карта!", "Смотри, Карман.", "Слева!"} {
		if got := heardNames(line); got != line {
			t.Errorf("heardNames(%q) = %q", line, got)
		}
	}
}

func Test_RUORD_30_OrderNamesAPersonByAMisheardName(t *testing.T) {
	s := namedScene(t, pplPed("5", 2, true), pplPed("9", 9, true), pplPed("6", 12, false))
	withNPC(strings.Repeat("6", 32), func(n *NPC) { n.Name = "Lucia Caminos" })
	me, _ := s.ped(strings.Repeat("7", 32))
	for target, want := range map[string]string{"Люсю": "6", "Лусии": "6", "Луси": "6", "Гермонна": "9", "ту машину": "", "мужика в маске": "5", "маску": "", "карту": "", "того парня": "5", "девушку": "6"} {
		got := pplAttacked(t, s, target)
		g, _ := resolveGoTarget(s, npcSnapshot(me.ID), me, target)
		if got != want || (g.ped + " ")[:1] != (want + " ")[:1] {
			t.Errorf("%q: %q attacked, goes to %q, want %q", target, got, g.label, want)
		}
	}
}
