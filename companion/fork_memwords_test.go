package main

import (
	"net/http"
	"regexp"
	"testing"
	"time"
)

func Test_MEM_7_RussianLinesAreWeighed(t *testing.T) {
	for _, c := range []struct {
		name    string
		re      **regexp.Regexp
		weight  int
		english string
		yes, no []string
	}{
		{"memRememberRe", &memRememberRe, 9, "remember this: the code is 4417",
			[]string{"Запомни это: никогда не ходи в доки ночью.", "Не забудь, в пять у причала.", "Имей это в виду.", "Помнишь меня?", "Запомните, я вас предупредил.", "Я тебя никогда не забуду."},
			[]string{"Я ничего не помню.", "Забудь.", "Помнишь, как мы ездили на пляж?"}},
		{"memThreatRe", &memThreatRe, 6, "I'll kill you if you come back",
			[]string{"Пошла вон отсюда!", "Я вас всех перестреляю.", "Я тебя убью, если проболтаешься.", "Ты покойник.", "Он нас сдал.", "Ты меня подставил.", "Пошёл ты.", "Ты покойница.", "Она меня подставила.", "Вы нас предали.", "Я его пристрелю."},
			[]string{"Она пошла вон туда.", "Его убили вчера.", "Надо прибить её к стене.", "Я чуть не умер от смеха.", "Убери со стола.", "Сдай машину назад.", "Ты не пожалеешь.", "Подставь ему стул.", "Он передал тебе привет."}},
		{"memRomanceRe", &memRomanceRe, 6, "I love you",
			[]string{"Целую тебя.", "Я тебя люблю.", "Ты мне нравишься.", "Сходим на свидание?", "Она моя девушка.", "Я в тебя влюбилась.", "Выходи за меня."},
			[]string{"Я ждал тебя целую вечность.", "Выйди за меня на смену.", "Свободна девушка?", "Я люблю пиццу.", "Мне нравится эта машина.", "До свидания.", "Девушка, подождите.", "Мы ждали целую вечность."}},
		{"memNameRe", &memNameRe, 6, "hey, my name's Carla by the way",
			[]string{"Зови меня просто Рэй.", "Меня зовут Джейсон.", "Зови меня Джей.", "Моё имя Лусия.", "Можете звать меня Рэй."},
			[]string{"Меня зовут на вечеринку.", "Меня зовут обратно.", "Как тебя зовут?", "Позови меня, когда закончишь.", "Как меня зовут?"}},
		{"memJobRe", &memJobRe, 5, "you're hired",
			[]string{"Хочешь на меня работать?", "Я тебя найму.", "Хочешь работу? Работай на меня.", "Ты уволена.", "Я тебя нанимаю.", "Вы уволены.", "Работайте на нас."},
			[]string{"Найму квартиру.", "Телефон не работает.", "Я только с работы."}},
		{"memPromiseRe", &memPromiseRe, 5, "I promise I'll be there",
			[]string{"Ты мне должен пятьсот.", "Ты обещал.", "Обещаю, я приду.", "Клянусь.", "Договорились.", "Я тебе помогу.", "Ты мне должен.", "Встретимся завтра.", "Ты мне должна.", "Я должна тебе сто баксов.", "Завтра я тебе позвоню."},
			[]string{"Обещали дождь.", "Ты должен это попробовать.", "Обед скоро?", "Ты должен мне помочь.", "Я не приду."}},
		{"memMoneyRe", &memMoneyRe, 5, "here, $200 for your trouble",
			[]string{"Там 10к.", "Гони бабки.", "Отдай бабки.", "Бабки принёс?", "Вот тебе 500 долларов.", "Где мои деньги?", "Он вернул долг.", "Это тебе подарок.", "Сто баксов.", "Это для тебя.", "Я тебе кое-что купила."},
			[]string{"Приходи в 8 к Рэю.", "Бабки на лавочке сидят.", "Дорогая, ты дома?", "Долго ещё?", "Это тебе не игрушки."}},
		{"memPersonalRe", &memPersonalRe, 5, "my brother is away",
			[]string{"Я родом из деревни.", "Я болею уже год.", "Мой брат умер в прошлом году.", "Я работаю в баре.", "Я родилась в Вайс-Сити.", "У меня завтра день рождения.", "Я беременна.", "Я родился в Вайс-Сити.", "Работаю официанткой.", "Моего кузена посадили.", "У меня двое детей.", "Я из Лос-Сантоса.", "Меня вчера уволили."},
			[]string{"Я из бара звоню.", "Я болею за местных.", "Твой брат звонил.", "Я работаю над этим.", "Я из-за тебя опоздал.", "Он родился в Вайс-Сити."}},
		{"memFavourRe", &memFavourRe, 5, "do me a favour",
			[]string{"Мне нужна твоя помощь.", "Сделай одолжение.", "Выручи меня.", "Помогите мне с машиной.", "Можете мне помочь?"},
			[]string{"Помощь уже едет.", "Мне нужна машина.", "Чем могу помочь?"}},
		{"memTrivialRe", &memTrivialRe, 0, "hey man",
			[]string{"Привет, как дела?", "Ага.", "Спасибо, друг.", "Ладно, пока.", "Здравствуйте!", "Окей, bro", "Как ты, подруга?"},
			[]string{"Привет, ты видел Рэя?", "Спасибо, что спас меня вчера.", "Нет, это не ok.", "Красивая машина, man"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkLines(t, *c.re, true, append(c.yes, c.english)...)
			checkLines(t, *c.re, false, c.no...)
			for _, l := range append(c.yes, c.english) {
				if got, why := lineImportance(l); got != c.weight {
					t.Errorf("%q: %d (%s), want %d", l, got, why, c.weight)
				}
			}
		})
	}
	for _, l := range []string{"Красивая машина.", "Поехали.", "Сегодня жарко.", "Нет, это не ok."} {
		if got, why := lineImportance(l); got != 2 {
			t.Errorf("%q: %d (%s), want 2", l, got, why)
		}
	}
}

func hearRussian(t *testing.T, line string) string {
	t.Helper()
	id := pid('m')
	withLanguage(t, "ru", nil)
	memWorld(t, Ped{ID: id, Human: true, HP: 200, X: 1})
	key := memKey(id)
	forget := func() {
		locked(&memMu, func() { delete(memories, key); delete(pending, key) })()
		clearDiaryNotes(key, time.Now())
	}
	forget()
	t.Cleanup(forget)
	memoryObserve(ev("dialogue_player", "player", id, line))
	return id
}

func memWriteWaiting(id string) {
	closeSegments(true)
	for len(segQueue) > 0 {
		sg := <-segQueue
		locked(&memMu, func() { segStats.Queued-- })()
		if sg.Actor == memKey(id) {
			generateMemory(sg)
		}
	}
}

func Test_MEM_8_RussianLineBecomesAMemory(t *testing.T) {
	const line = "Запомни это: я боюсь собак."
	withAI(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"content\":\"Джейсон боится собак.\",\"importance\":0.9}"}}]}`))
	})
	updateConfig(func(c *Config) {
		c.Roles["memory"] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}}
	})
	id := hearRussian(t, line)
	memWriteWaiting(id)
	if l := memoriesOf(id); len(l) != 1 || l[0].Content != "Джейсон боится собак." || l[0].Importance < 0.8 {
		t.Fatalf("stored %+v", l)
	}
}

func Test_MEM_9_RussianSmallTalkIsNotKept(t *testing.T) {
	for _, line := range []string{"Привет, как дела?", "Красивая машина."} {
		id := hearRussian(t, line)
		if o := pendingOf(id); len(o) != 0 {
			t.Errorf("%q waits to be remembered: %+v", line, o)
		}
		memWriteWaiting(id)
		if l, n := memoriesOf(id), diaryNotesOf(memKey(id)); len(l)+len(n) != 0 {
			t.Errorf("%q: memories %v, diary notes %v", line, l, n)
		}
	}
}

func Test_MEM_10_DiaryFindsRussianMemories(t *testing.T) {
	checkLines(t, diaryTagRe, true, "Рэя убили у причала.", "Он подарил мне часы.", "Мы подрались в баре.", "Кайла арестовали.", "Джейсон предложил мне работу.", "Он заплатил мне.", "Его задержали.", "Я расстаюсь с ней.", "Раненный в плечо, он уполз.", "Там лежал мертвец.", "Он связан с убийствами.",
		"Мы полюбили друг друга.", "Мы поссорились.", "Она обещала вернуться.", "He was killed.")
	checkLines(t, diaryTagRe, false, "Мы стояли у бара.", "Он расставил стулья.", "Мы сказали друг другу до свидания.", "Она села на кровать.")
}

func Test_MEM_10_RussianNewsCannotWait(t *testing.T) {
	const key = "mem10-news"
	t.Cleanup(locked(&memMu, func() { delete(memories, key) }))
	for line, want := range map[string]bool{
		"Рэй умер вчера.": true, "Кайла убили у причала.": true, "Она узнала о его смерти.": true,
		"В Рэя стреляли.": true, "Его подстрелили у бара.": true,
		"Джейсон ранен.": true, "Она сломала ногу.": true,
		"Рэй лежит в больнице.": true, "На неё напали двое.": true, "Он ударил меня.": true,
		"Была драка в баре.": true, "Они подрались.": true, "He was shot.": true,
		"Бандиты напали.": true, "На него вчера напали.": true, "На Рэя и Кайла напали.": true, "Рэй ударил Кайла.": true, "Рэй стреляет по прохожим.": true,
		"Банду обстреляли.": true, "Он получил пулю в живот.": true, "Он травмирован.": true, "У Рэя сломана нога.": true, "Рэю сломали два ребра.": true,
		"Кайл скончался.": true, "Рэя пырнули ножом.": true, "Раненный в плечо, он уполз.": true, "Рэй при смерти.": true, "Там лежал мертвец.": true,
		"Началась перестрелка.": true, "Его зарезали.": true, "Трое погибли.": true, "Кайл мёртв.": true, "Полиция атаковала склад.": true,
		"Было нападение на бар.": true, "Кайл пострадал.": true, "Рэя увезли в госпиталь.": true, "Был выстрел.": true, "Рэя избили.": true,
		"Причина смерти Рэя неизвестна.": true, "Полиция занялась убийствами в порту.": true, "У него сломанная нога.": true,
		"Он подарил мне часы.": false, "Мы поссорились.": false, "Она смертельно устала.": false, "Он испугался до смерти.": false,
		"Рэй ударил по тормозам.": false, "Она убрала со стола.": false, "Он встал раненько.": false, "Рэй рубил дрова.": false, "Она перепутала нумерацию.": false, "Платье убийственно красивое.": false, "Он пулей вылетел из бара.": false,
	} {
		locked(&memMu, func() { memories[key] = []*Memory{{ID: 1, Content: line, Importance: 0.7}} })()
		if sig, _, urgent := diaryNews(NPC{Key: key}); len(sig) != 1 || urgent != want {
			t.Errorf("%q: %d memories, urgent %v, want %v", line, len(sig), urgent, want)
		}
	}
}
