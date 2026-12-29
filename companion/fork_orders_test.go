package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func ruActionOffered(t *testing.T, action string, n NPC, line string) bool {
	t.Helper()
	orderMu.Lock()
	orderText = ""
	orderMu.Unlock()
	numAskMu.Lock()
	numAskAt = time.Time{}
	numAskMu.Unlock()
	switch action {
	case "AttackTarget":
		notePlayerOrder(line)
		return attackOrdered() != ""
	case "StandDown":
		return noteCalmOrder(line)
	}
	n.History = append(slices.Clone(n.History), Line{Speaker: "player", Text: line, Time: time.Now()})
	return numberTalkOK(n)
}

func Test_RUORD_1_OrdersOffered(t *testing.T) {
	for action, lines := range map[string][]string{
		"AttackTarget": {"Стреляй в него!", "стреляйте", "Убей его", "Атакуй!", "Врежь ему", "Замочи их", "Нападай на него", "Открывай огонь!", "Мочи этого гада!", "Кончай его", "Бей эту тварь", "Завали её!", "shoot him", "Не бойся, стреляй в него!"},
		"StandDown": {"Успокойтесь, хватит драться!", "Хватит, прекратите", "Прекратите!", "Не стреляй!", "Опусти пистолет", "Уберите оружие", "Оставь его в покое", "Ну всё, хватит!",
			"calm down"},
		"GiveContactToPlayer": {"Дай свой номер", "Дашь мне свой номерок?", "Можно твой номер телефона?", "Какой у тебя номер?", "Оставь телефончик", "Обменяемся номерами?", "give me your number"},
	} {
		for _, l := range lines {
			if !ruActionOffered(t, action, NPC{Name: "Mia"}, l) {
				t.Errorf("%s not offered after %q", action, l)
			}
		}
	}
}

func Test_RUORD_2_OnlyLooksLikeAnOrder(t *testing.T) {
	for action, lines := range map[string][]string{
		"AttackTarget": {"Не стреляй!", "Не надо стрелять в него", "Он стрелял в меня", "Какой у дома номер?", "Хватит, не бей его", "Если он нападёт, стреляй", "Стреляй, только если он нападёт", "Не убивай меня",
			"Убей меня", "Кто его убил?", "Перестань, не атакуй", "Никогда не стреляй в людей", "Хоть убей, не помню", "Убей время", "Вали отсюда", "Кончай болтать", "Бей в барабан", "Убейся", "Убей, не помню, где ключи", "Убей бог, не знаю", "Убей, я не помню", "Кончай пугать людей", "Кончай доставать девушку", "Вали к девушке", "Вали отсюда мужик", "Вали мужик", "Кончай эту истерику!", "Кончай эту болтовню", "Кончай их слушать", "Замочи эту рубашку", "Замочи их в тазу",
			"Прикончи эту бутылку", "Завали их вопросами", "Избей эту подушку", "Огонь на поражение не открывать", "Огонь на поражение запрещён", "Открывай огонь только по команде", "Стреляй у него сигарету", "don't shoot"},
		"StandDown":           {"Мне этого не хватит", "Хватит?", "Денег хватит на всё", "Стреляй!", "Он не прекратит", "Мы пошли"},
		"GiveContactToPlayer": {"Не стреляй!", "Он стрелял в меня", "Какой у дома номер?", "Дай номер дома", "Это был смертельный номер", "Дай пройти"},
	} {
		for _, l := range lines {
			if ruActionOffered(t, action, NPC{Name: "Mia"}, l) {
				t.Errorf("%s offered after %q", action, l)
			}
		}
	}
}

func Test_GUN_7_PutTheGunAway(t *testing.T) {
	for line, want := range map[string]bool{
		"Убери свой ствол": true, "убери свою пушку": true, "спрячь пушку": true, "Убери дробовик": true, "опусти автомат": true, "Спрячь свою винтовку": true, "убери этот револьвер": true, "Убери стволы": true, "спрячьте пушки": true, "Убери оружие": true, "Put the gun away": true, "Kyle, put it away": true, "put the guns down": true, "Put your gun away": false, "Kyle, put that gun away": false, "holster your weapon": false, "Could you put your gun down, please?": false,
		"Где твоя пушка?": false, "Убери машину": false, "Не убирай пушку": false, "Не убирай дробовик": false, "Где твой дробовик?": false, "put your gun on the table": false, "I put my gun away": false, "don't put your gun away": false, "Never holster your weapon": false,
	} {
		if got := ruActionOffered(t, "StandDown", NPC{Name: "Mia"}, line); got != want {
			t.Errorf("%q: %v", line, got)
		}
	}
}

func Test_RUORD_19_PlansCount(t *testing.T) {
	n := NPC{Name: "Mia"}
	for range 3 {
		n.History = append(n.History, Line{Speaker: "Mia", Text: "Да уж.", Time: time.Now()}, Line{Speaker: "player", Text: "Ну как ты?", Time: time.Now()})
	}
	for line, want := range map[string]bool{"Давай встретимся завтра": true, "let's meet up tomorrow": true, "Погуляем на выходных?": true, "Красивый город": false} {
		if got := ruActionOffered(t, "GiveContactToPlayer", n, line); got != want {
			t.Errorf("%q: %v", line, got)
		}
	}
}

func Test_RUORD_4_RussianSums(t *testing.T) {
	for line, want := range map[string]int{
		"отправлю 100 000": 100000, "держи 5 тысяч": 5000, "50 тысяч": 50000, "100к": 100000, "50 000 долларов": 50000, "2 миллиона": 2000000,
		"держи 1,5 тысячи": 1500, "держи 100 баксов": 100, "дам 5 тыс. баксов": 5000, "отправлю 1,500 долларов": 1500, "Держи 100К!": 100000, "$100 000": 100000, "$100.000": 100000,
		"Держи 1\u00a0000\u00a0000 долларов": 1000000, "3 лям": 3000000, "buck her 10000": 10000, "5 grand": 5000, "$10k": 10000, "$1,234.50": 1234,
		"дам 500 часть долга, потом 1000": 500, "держи 1.000 долларов": 1000, "он в доме 12к": 0, "встретимся у дома 12к": 0, "звони 8 900 123 45 67": 0, "дай мне 30 минут": 0, "дам тебе 50 метров форы": 0, "у меня 100 тысяч подписчиков": 0, "держи в 21:00 дверь": 0, "держи 5 к вечеру": 0, "встретимся в 20 домах отсюда": 0,
	} {
		if got := amountSaid(line); got != want {
			t.Errorf("%q: %d, want %d", line, got, want)
		}
	}
}

func Test_RUORD_5_RussianTimes(t *testing.T) {
	now := time.Date(2026, 7, 3, 14, 0, 0, 0, time.UTC)
	for s, want := range map[string]string{
		"завтра в 21:00": "4 21:00", "через 2 часа": "3 16:00", "в 9 вечера": "3 21:00",
		"через час": "3 15:00", "через полчаса": "3 14:30", "через полтора часа": "3 15:30", "через 40 минут": "3 14:40", "в девять вечера": "3 21:00", "к восьми": "3 20:00",
		"в час дня": "4 13:00", "завтра в час дня": "4 13:00", "в 7 утра": "4 07:00", "в 12 ночи": "4 00:00", "в полночь": "4 00:00", "завтра в полдень": "4 12:00", "послезавтра в 18:30": "5 18:30",
		"в понедельник в 10 утра": "6 10:00", "в субботу вечером": "4 21:00", "через неделю": "10 12:00", "завтра вечером": "4 21:00", "сегодня вечером": "3 21:00", "завтра утром": "4 09:00",
		"завтра": "4 12:00", "попозже": "3 16:00", "Приеду в 8 вечера, жди": "3 20:00", "в 2 часа ночи": "4 02:00", "в 11 вечера": "3 23:00", "at 9 pm": "3 21:00", "tomorrow at noon": "4 12:00", "in 20 минут": "3 14:20",
		"сейчас": "", "уже еду": "", "вчера в 21:00": "", "в 2 раза дороже": "", "в 5 домах отсюда": "", "до 21:00 я занят": "", "через дорогу": "", "после 9 вечера": "", "через 5 минут": "", "3 дня назад": "", "завтра днём в 3": "4 15:00", "сегодня днём в 5": "3 17:00", "днём в 2 часа": "4 14:00", "после обеда в 4": "3 16:00", "завтра после обеда": "4 15:00", "после обеда": "3 15:00", "завтра днём в 11": "4 11:00",
		"встретимся утром в 9": "4 09:00", "в 8:30 утром": "4 08:30", "сегодня ночью в 3": "4 03:00", "ночью в 11": "3 23:00", "ночью в 12": "4 00:00", "вечером в 8": "3 20:00", "вечером в 12": "4 00:00", "Утром не могу, давай вечером в 8": "3 20:00", "вечером в 8, не утром": "3 20:00", "Днем я работаю, приезжай в 8": "3 20:00", "ночью приеду в 2": "4 02:00", "утром приеду в 9": "4 09:00", "С днём рождения!": "", "С днем рожденья!": "", "дороже в 2.50 раза": "", "в 18.30": "3 18:30", "завтра at 9 pm": "4 21:00", "": "",
	} {
		at, ok := parseWhen(s, now)
		got := ""
		if ok {
			got = at.Format("2 15:04")
		}
		if got != want || ok && at.Month() != time.July {
			t.Errorf("%q: %q, want %q (%q)", s, got, want, ruWhen(s, now))
		}
	}
}

func Test_RUORD_6_RussianRefusal(t *testing.T) {
	for line, want := range map[string]bool{
		"Не, сегодня не могу.": true, "Извини, я занят.": true, "Не сегодня": true, "Не получится": true, "Я занята": true, "В другой раз": true, "Не хочу.": true, "Не могу прийти": true, "nah, can't make it": true,
		"Не могу в пятницу": true, "Не могу вечером": true, "Не могу с тобой встретиться": true, "Не хочу с тобой гулять": true, "Завтра занята, прости": true, "Машина не выйдет из строя, приеду": false, "Не хочу с тобой ссориться, приеду": false,
		"Да, могу, до встречи": false, "Я не занят, приезжай": false, "Не могу дождаться!": false, "Не хочу тебя терять, приезжай": false, "Буду через час": false, "Нет проблем, приеду": false,
	} {
		if got := soundsLikeDecline(line); got != want {
			t.Errorf("%q: %v", line, got)
		}
	}
}

func Test_RUORD_7_BioFollowsTheQuestion(t *testing.T) {
	n := NPC{Key: "ruord7", Name: "Mia", Bio: &Bio{Summary: "A nurse.", Background: "Grew up in Yorktown.", Appearance: "Short hair.", Skills: "Stitches.", Relationships: "Two sisters.", Aspirations: "Own a clinic.",
		Address: &Address{Text: "12 Palm Street"}, DateOfBirth: "May 1"}}
	updateConfig(func(c *Config) { c.BioBlocksPerLine = 1 })
	shown := func(line string) bool {
		bioRotMu.Lock()
		bioRotAt[n.Key] = 0
		bioRotMu.Unlock()
		return strings.Contains(bioTextFor(n, line), "12 Palm Street")
	}
	for line, want := range map[string]bool{"Где ты живёшь?": true, "Какой у тебя адрес?": true, "where do you live?": true, "Какая погода?": false} {
		if got := shown(line); got != want {
			t.Errorf("%q: %v", line, got)
		}
	}
}

func Test_RUORD_8_PatternVariables(t *testing.T) {
	is := func(yes *regexp.Regexp, no ...*regexp.Regexp) func(string) bool {
		return func(l string) bool {
			return yes.MatchString(l) && !slices.ContainsFunc(no, func(r *regexp.Regexp) bool { return r.MatchString(l) })
		}
	}
	for _, c := range []struct {
		name         string
		match        func(string) bool
		yes, no      string
		english      string
		more, noMore []string
	}{
		{"provokeRe", is(provokeRe), "Я тебя убью", "Я тебя люблю", "fuck you", []string{"Заткнись!", "Пошёл вон"}, []string{"Он пошёл домой", "Я тебя найду красивой"}},
		{"backTalkRe", is(backTalkRe), "Ты об этом пожалеешь", "Я об этом не жалею", "watch your back", []string{"Ты за это заплатишь!", "Это ещё не конец"}, []string{"Ты заплатишь за обед?", "Ты не пожалеешь"}},
		{"jobOfferRe", isJobOffer, "Хочешь работать на меня?", "Я сегодня на работе", "want a job", []string{"Я хочу тебя нанять", "Будь моим телохранителем"}, []string{"Мне надо работать", "Он работает на меня"}},
		{"whisperRe", is(whisperRe), "*шёпотом* эй", "*кричит* эй", "*whispers* hey", []string{"(шепчет) иди сюда", "Шепотом: эй"}, []string{"Он говорил шёпотом"}},
		{"getOutRe", is(getOutRe, getOutNotRe), "Вылезай, приехали", "Не вылезай пока", "get out", []string{"Выходи из машины", "Мы на месте"}, []string{"Не выходи из машины", "Сиди в машине", "Выход там"}},
		{"driveNagRe", is(driveNagRe), "Помедленнее, ты нас угробишь!", "Красивая машина", "slow down", []string{"Ты проехал на красный!", "Не гони"}, []string{"Какой красный закат"}},
		{"redNagRe", is(redNagRe), "Ты проехал на красный!", "Мне идёт красный", "that was a red light", []string{"Там был красный свет"}, []string{"Помедленнее", "Красный диван"}},
		{"pfSelf with pfTopic", func(l string) bool { return pfSelf.MatchString(l) && pfTopic.MatchString(l) }, "Меня зовут Люсия", "Его зовут Марко", "My name is Lucia", []string{"Я работаю в банке"}, []string{"Я устал"}},
		{"kissRe", is(kissRe, beatNoRe), "*целует тебя*", "*отказывается целовать*", "*kisses you*", []string{"*целует её в щёку*", "Поцелуй меня"}, []string{"*отворачивается от поцелуя*", "Он выздоровел целым"}},
		{"hugRe", is(hugRe, beatNoRe), "*обнимает тебя*", "*не даёт себя обнять*", "*hugs you*", []string{"*крепко обняла*", "Обними меня"}, []string{"*отталкивает, не обнимая*"}},
		{"groupLineRe", is(groupLineRe), "Ребята, пошли", "Пошли", "guys, come here", []string{"Девушки, привет", "Вы двое, сюда"}, []string{"Все деньги там", "Красивые девушки"}},
		{"comeAlongAsk", is(comeAlongAsk), "Пойдём со мной", "Я пойду домой", "follow me", []string{"Иди за мной", "Пошли внутрь"}, []string{"Они пошли домой вчера", "Пошли его к чёрту", "Он пошёл"}},
		{"comeAlongYes", is(comeAlongYes, comeAlongNo), "Ладно, пошли", "Не пойду", "sure", []string{"Хорошо, веди"}, []string{"Ладно, но потом"}},
		{"comeAlongNo", is(comeAlongNo), "Нет, я останусь", "Ладно, пошли", "nah", []string{"В другой раз"}, []string{"Конечно, идём"}},
		{"flirtLineRe", is(flirtLineRe), "Ты такая красивая", "Какая сегодня погода", "you're gorgeous", []string{"Привет, красотка", "Поцелуй меня"}, []string{"Ты такой умный", "Горячая еда"}},
		{"hostileMemRe", is(hostileMemRe), "Он угрожал мне", "Он помог мне", "He threatened me", []string{"Он ударил меня", "Она украла деньги"}, []string{"Он купил мне еды", "Мы прибыли домой"}},
		{"gunHandRe", is(gunHandRe, gunRefuseRe), "Держи пистолет", "Нет, мне не нужен пистолет", "take this gun", []string{"Вот, возьми мой револьвер", "На, держи ствол"}, []string{"Он держит пистолет", "Где мой пистолет?", "Вот это пушка!", "Вот ствол дерева", "На оружие нужна лицензия", "На автомат не надейся", "Держи пистолет при себе", "Возьми свой пистолет и проваливай", "Возьми свой пистолет", "Так на пушку меня берёшь?", "Возьми автомат с кофе"}},
		{"gunWordRe", is(gunWordRe), "Держи пистолет", "Держи телефон", "take this gun", []string{"Дай винтовку"}, nil},
	} {
		for _, l := range append(c.more, c.yes, c.english) {
			if !c.match(l) {
				t.Errorf("%s: %q does not match", c.name, l)
			}
		}
		for _, l := range append(c.noMore, c.no) {
			if c.match(l) {
				t.Errorf("%s: %q matches", c.name, l)
			}
		}
	}
	if m := whisperRe.FindStringIndex("*шёпотом* эй"); m == nil || "*шёпотом* эй"[m[1]:] != "эй" {
		t.Errorf("the whisper mark is cut at %v", m)
	}
}

func Test_RUORD_9_CommonWords(t *testing.T) {
	a, b := "Я сейчас просто может устал", "Она сейчас просто может спит"
	if n := sharedContentWords(a, b); n != 0 {
		t.Errorf("%d shared content words", n)
	}
	if grSharedRun("Я не знаю что сказать", "Правда, я не знаю что делать", 4) {
		t.Error("a common run counts as a repeat")
	}
	if n := sharedContentWords("Мой корабль утонул", "Твой корабль утонул"); n != 2 {
		t.Errorf("%d shared content words, want 2", n)
	}
}

func ruSaveTrigger(t *testing.T, name string) int {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"yaml": "name: '" + name + "'\neventCriteria:\n  eventType: '*'\nresponse:\n  type: notification\n  content: hi\n"})
	mux, w := http.NewServeMux(), httptest.NewRecorder()
	webV2(mux)
	r := httptest.NewRequest("POST", "/api/fw/triggers/save", strings.NewReader(string(b)))
	r.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Log(name, w.Body)
	}
	return w.Code
}

func Test_RUORD_12_CyrillicSaveNames(t *testing.T) {
	var dirs []string
	old := C().SaveChain
	t.Cleanup(func() { updateConfig(func(c *Config) { c.SaveChain = old }) })
	for _, name := range []string{"Лючия", "Прохождение 2", "Сейв 2"} {
		if err := switchChain(name); err != nil {
			t.Fatal(err)
		}
		if C().SaveChain != name || filepath.Base(chainDir()) != name || slices.Contains(dirs, chainDir()) {
			t.Errorf("%q is saved as %q in %s", name, C().SaveChain, chainDir())
		}
		dirs = append(dirs, chainDir())
	}
	if code := ruSaveTrigger(t, "Приветствие"); code != 200 {
		t.Errorf("the trigger is answered with %d", code)
	}
	if _, err := os.Stat(filepath.Join(triggersDir(), "Приветствие.yaml")); err != nil {
		t.Error(err)
	}
}

func Test_RUORD_13_NamesStayInTheirFolder(t *testing.T) {
	old := C().SaveChain
	t.Cleanup(func() { updateConfig(func(c *Config) { c.SaveChain = old }) })
	for _, name := range []string{"../x", `..\x`} {
		if err := switchChain(name); err != nil || C().SaveChain != "x" || chainDir() != filepath.Join(baseDir, "saves", "x") {
			t.Errorf("%q: chain %q in %s, %v", name, C().SaveChain, chainDir(), err)
		}
	}
	if _, err := os.Stat(filepath.Join(baseDir, "x")); err == nil {
		t.Error("a folder outside saves")
	}
	for _, name := range []string{"../x", `..\x`, "Папка/x"} {
		if code := ruSaveTrigger(t, name); code != 400 {
			t.Errorf("the trigger %q is answered with %d", name, code)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(triggersDir()), "x.yaml")); err == nil {
		t.Error("a trigger outside its folder")
	}
}
