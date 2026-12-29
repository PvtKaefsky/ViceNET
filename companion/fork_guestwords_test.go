package main

import (
	"strings"
	"testing"
)

func guestTalk(t *testing.T, seen bool) (NPC, NPC) {
	t.Helper()
	ids := talkPeople(t, map[string]string{"Flor Reyes": "Флор Рейес"}, "Ray Stone", "Flor Reyes")
	withNPC(ids[1], func(n *NPC) { n.First, n.Last, n.VNID = "Flor", "Reyes", "vn-9301" })
	peds := []Ped{{ID: ids[0], Human: true, HP: 200, X: 2}}
	if seen {
		peds = append(peds, Ped{ID: ids[1], Human: true, HP: 200, X: 3})
	}
	setWorld(snap(peds...))
	return npcSnapshot(ids[0]), npcSnapshot(ids[1])
}

func guestSays(t *testing.T, speaker, guest NPC, line, want string) {
	t.Helper()
	if got, _ := groundedGuestSpeech(currentWorld(), speaker, []NPC{guest}, line); got != want {
		t.Errorf("%q: %q, want %q", line, got, want)
	}
}

var guestClaims = []string{
	"Флор в красном платье.", "У Флор светлые волосы.", "Флор уже здесь.", "Флор приехала.", "Вижу Флор Рейес, она за столиком.", "Флор вся в чёрном.", "Флор высокая такая.", "Флор только что вошла в бар.",
	"Вон там Флор.", "Флор стоит там, у входа.", "Флор мне пишет.", "Флор одета как на свадьбу.", "Флор похожа на актрису.", "Жду, Флор уже припарковалась.", "Flor уже здесь.", "Флор та, что в шляпе.",
	"Флор и Рэй пришли.", "Флор приехала из-за тебя.", "Флор уже там.", "У Флор карие глаза.", "У Флор глаза зелёные.", "Флор в сером пальто.", "Флор высокого роста.", "Флор пришла к нам.", "Приехала Флор.", "Флор подъехала к бару.", "Флор приехала на вечеринку.", "Флор приехала на новой красной машине.", "Флор пришла за тобой.", "Флор приехала час назад.", "Встретил Флор с голубыми глазами.", "Они с Флор пришли.", "Флор подъехала к клубу.", "Флор приехала за мной.", "Флор приехала недавно.", "Флор приехала на байке.", "Флор пришла на встречу.", "У Флор серые глаза.", "У Флор синие глаза.", "У Флор голубые глаза.",
	"Флор только что написала.", "Флор уже пишет, подожди.", "Флор написала мне адрес.", "Мне пишет Флор.", "Вон она, Флор.", "Флор сейчас внутри.", "Флор теперь брюнетка.", "Флор блондинка.", "Флор рыжая.", "Флор тёмноволосая.", "Флор в новом наряде.", "Флор выглядит как звезда.", "У Флор загорелая кожа.", "У Флор тату.",
}

var guestTalkOnly = []string{
	"Флор ещё не приехала.", "Флор приедет позже.", "Позвони Флор.", "Флор приехала из Майами.", "У Флор высокая ставка.", "Флор в чёрном списке.", "Рэй уже здесь.", "флора здесь уже цветёт, на ней глаза отдыхают.",
	"Пришли Флор адрес.", "Пришли сюда Флор.", "Зашли Флор деньги.", "Пришла посылка от Флор.", "Флор вызвала наряд полиции.", "Наряду с Флор есть и другие.", "Флор уже там не работает.", "Флор пришла к выводу, что ты прав.", "Позвони Флор, тот в курсе.",
	"Смотри за Флор в оба глаза.", "Я своими глазами видел, что Флор врёт.", "Флор держат не за красивые глаза.", "Флор, адрес мне потом пришли.", "Флор, пришёл час платить.", "Пришла СМС от Флор.", "Позвони Флор и мне пришли адрес.", "Уже пришли Флор адрес.", "Не все пришли, нет даже Флор.", "Флор уже пришли деньги.", "Флор, мы уже пришли к выводу.", "Флор стоит там дорого.", "Припарковаться негде, скажи Флор.", "Я уже там был, спроси Флор.", "Ставка у Флор высокая.",
}

func Test_RUORD_93_UnseenGuest(t *testing.T) {
	speaker, guest := guestTalk(t, false)
	for _, line := range guestClaims {
		guestSays(t, speaker, guest, line, "Мне отсюда не видно.")
	}
	for _, worn := range strings.Fields("рубашке футболке куртке пиджаке жакете кепке юбке костюме платье джинсах брюках штанах туфлях сапогах ботинках") {
		guestSays(t, speaker, guest, "Флор ходит в "+worn+".", "Мне отсюда не видно.")
	}
	guestSays(t, speaker, guest, "Флор на каблуках.", "Мне отсюда не видно.")
	for _, line := range guestTalkOnly {
		guestSays(t, speaker, guest, line, line)
	}
	guestSays(t, speaker, guest, "Сейчас узнаю. Флор уже здесь. Жди.", "Сейчас узнаю. Жди.")
	guestSays(t, speaker, guest, "Flor is wearing a red dress.", "Мне отсюда не видно.")
	if got := activeGuestSpeech(speaker, "Я видел Флор Рейес в красном платье."); got != "Мне отсюда не видно." {
		t.Errorf("a person known to the game only: %q", got)
	}
	if got := activeGuestSpeech(speaker, "Встретил Флор, она в красном платье."); got != "Встретил Флор, она в красном платье." {
		t.Errorf("a first name of nobody invited: %q", got)
	}
}

func Test_RUORD_93_SeenGuest(t *testing.T) {
	speaker, guest := guestTalk(t, true)
	if _, ok := observedHangoutGuest(currentWorld(), speaker, guest); !ok {
		t.Fatal("the speaker does not see the guest")
	}
	for _, line := range append(guestClaims, guestTalkOnly...) {
		guestSays(t, speaker, guest, line, line)
	}
	guestSays(t, speaker, guest, "Flor is wearing a red dress.", "Мне отсюда не видно.")
}

func Test_RUORD_93_GuestNamedInItsCases(t *testing.T) {
	guestTalk(t, false)
	i18nMu.Lock()
	d := i18nLoadLocked("ru")
	d[nameFormKey+"Marina Lopez"], d[nameFormKey+"Kart Stone"] = "Марина Лопес", "Карт Стоун"
	i18nMu.Unlock()
	for line, want := range map[string][2]bool{
		"Марина Лопес тут": {true, true}, "Я у Марины Лопес": {true, true}, "Позвони Марине": {true, false}, "с Мариной и Лопес": {true, false}, "марина у пирса": {}, "Лопес тут": {}, "Марина, Марина Лопес тут": {true, true},
	} {
		if got := [2]bool{guestNamed(line, "Marina Lopez", true), guestNamed(line, "Marina Lopez", false)}; got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
	if guestNamed("Карта лежит тут", "Kart Stone", true) || !guestNamed("Видел Карта", "Kart Stone", true) || guestNamed("Рэй тут", "Ray Stone", true) {
		t.Error("an ordinary word, a case or a name with no cached form is read wrongly")
	}
}

func Test_RUORD_93_EnglishGame(t *testing.T) {
	speaker, guest := guestTalk(t, false)
	updateConfig(func(c *Config) { c.Language = "en" })
	if guestNamed("Флор тут", "Flor Reyes", true) {
		t.Error("the Russian form names a guest in an English game")
	}
	guestSays(t, speaker, guest, "Flor is wearing a red dress.", "I can't tell from here.")
	guestSays(t, speaker, guest, "Flor has not called.", "Flor has not called.")
}
