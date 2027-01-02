package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func nativeMeaning(text string) NativeSpeechMeaning {
	return *classifyNativeSpeechMeaning(&NativeSpeech{Text: text, RecipientID: nsB, RecipientConfidence: "native"})
}

func checkIntent(t *testing.T, intent, english string, russian ...string) {
	t.Helper()
	want := nativeMeaning(english)
	if want.Intent != intent {
		t.Fatalf("%q: %s, want %s", english, want.Intent, intent)
	}
	want.Topics = nil
	for _, l := range russian {
		got := nativeMeaning(l)
		got.Topics = nil
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v, want %+v", l, got, want)
		}
	}
}

func Test_RUORD_123_RussianLineMeaning(t *testing.T) {
	checkIntent(t, "threat", "I'll kill you!", "Я тебя убью!", "Ты покойник.", "Последнее предупреждение.")
	checkIntent(t, "warning", "Back up.", "Отойди от меня.", "Не трогай меня!", "Оставь меня в покое.", "Назад!")
	checkIntent(t, "insult", "Asshole!", "Идиот!", "Пошёл на хуй.")
	checkIntent(t, "fear", "Don't shoot!", "Помогите!", "Не стреляй!", "Вызовите полицию!")
	checkIntent(t, "annoyance", "What are you looking at?", "Ты чё, охренел?", "Чего уставился?")
	checkIntent(t, "apology", "Sorry.", "Извини.", "Прости, не заметил.")
	checkIntent(t, "gratitude", "Thanks.", "Спасибо.")
	checkIntent(t, "compliment", "Nice car.", "Классная тачка.", "Отлично выглядишь.")
	checkIntent(t, "personal_disclosure", "I lost my job.", "Меня уволили с работы.", "Я так устала от этой работы.")
	checkIntent(t, "disagreement", "No way.", "Да ну, бред.")
	checkIntent(t, "humor", "Just kidding.", "Шучу.")
	checkIntent(t, "concern", "Are you okay?", "Ты в порядке?", "Что случилось?")
	checkIntent(t, "instruction", "Stop!", "Стой!")
	checkIntent(t, "farewell", "Bye.", "Пока.", "Увидимся.")
	checkIntent(t, "greeting", "Hi.", "Привет.", "Добрый вечер.")
	checkIntent(t, "question", "Which time?", "Который час?")
}

func Test_RUORD_124_RussianLookAlikes(t *testing.T) {
	for _, c := range []struct{ intent, said, alike string }{
		{"farewell", "Пока.", "Пока не знаю, посмотрим."},
		{"farewell", "Ну, пока!", "Я пока занята."},
		{"warning", "Назад!", "Поставь машину назад."},
		{"warning", "Все назад!", "Он вернулся назад."},
		{"threat", "Я убью тебя.", "Он убил время в баре."},
		{"apology", "Прости меня.", "Просто прости его."},
		{"apology", "Извиняюсь.", "Я не извиняюсь."},
		{"apology", "Сорри, брат.", "Не сорри."},
		{"apology", "Пардон.", "Не пардон."},
		{"apology", "Мне так жаль.", "Не мне жаль."},
		{"apology", "Ну извини.", "Не извини."},
		{"apology", "Простите!", "Простой вопрос."},
		{"compliment", "Красивая машина.", "Погода сегодня хорошая."},
		{"threat", "Убью тебя!", "Я тебя не убью."},
		{"humor", "Да я шучу.", "Я не шучу."},
		{"apology", "Это я виноват.", "Виноват он."},
		{"disagreement", "Это всё чушь.", "Это не ерунда."},
		{"disagreement", "Не думаю.", "Я не думаю о тебе."},
		{"farewell", "Пока, Джейсон!", "Это пока."},
		{"apology", "Моя вина.", "Это не моя вина."},
		{"apology", "Мой косяк.", "Не я виноват."},
		{"disagreement", "Ещё чего!", "Мне ещё чего-нибудь."},
		{"disagreement", "Это не так.", "Это не так сложно."},
		{"annoyance", "С дороги!", "Он свернул с дороги."},
		{"annoyance", "Ты обалдел?", "Я просто офигел от этого вида."},
		{"annoyance", "Чего смотришь?", "Он смотрит телевизор."},
		{"fear", "На помощь!", "Если что, зови на помощь."},
		{"fear", "Пожалуйста, нет!", "Пожалуйста, нет проблем."},
		{"compliment", "Ты отлично выглядишь.", "Ты не очень хорошо выглядишь."},
		{"personal_disclosure", "Меня вчера уволили.", "Меня не уволили."},
		{"greeting", "Как сам?", "Как сам видишь, пусто."},
		{"threat", "Тебе конец!", "А тебе конец фильма понравился."},
		{"threat", "Вам крышка.", "Мне нужна эта, а не то."},
	} {
		if got := nativeMeaning(c.said).Intent; got != c.intent {
			t.Errorf("%q: %s, want %s", c.said, got, c.intent)
		}
		if got := nativeMeaning(c.alike).Intent; got != "casual_conversation" {
			t.Errorf("%q: %s, want casual_conversation", c.alike, got)
		}
	}
}

func Test_RUORD_123_OtherRussianForms(t *testing.T) {
	checkIntent(t, "warning", "Careful.", "Аккуратнее!", "Поаккуратнее!", "Осторожнее!", "Эй, полегче!", "Не приближайтесь!", "Не прикасайтесь ко мне!")
	checkIntent(t, "instruction", "Put the gun down!", "Положи пушку!")
	checkIntent(t, "disagreement", "No way.", "Это не так, я там не был.", "Ничего подобного, я дома сидел.", "Ещё чего, сам неси!")
	checkIntent(t, "greeting", "Hi.", "Как сам, брат?")
	checkIntent(t, "compliment", "Nice car.", "Очень хорошо выглядишь!", "Отлично сегодня выглядишь.")
	checkIntent(t, "personal_disclosure", "I lost my job.", "Меня с работы уволили.")
	checkIntent(t, "annoyance", "What are you looking at?", "С ума сошёл?!", "Совсем охренел?")
	checkIntent(t, "question", "Which time?", "Хотите ещё чего-нибудь?", "А тебе конец фильма понравился?", "Что вы смотрите по телевизору?")
	checkIntent(t, "gratitude", "Thanks.", "Мне уже полегче, спасибо.", "Спасибо, что пришёл на помощь.")
}

func Test_RUORD_125_RussianTopics(t *testing.T) {
	for topic, l := range map[string]string{
		"work":      "Меня уволили с работы.",
		"money":     "У меня нет денег.",
		"police":    "Вызовите полицию!",
		"family":    "Моя жена ушла.",
		"going out": "Пойдём вечером в бар?",
		"violence":  "У него пистолет!",
	} {
		if got := nativeMeaning(l).Topics; !slices.Contains(got, topic) {
			t.Errorf("%q: %s, want %s", l, strings.Join(got, ", "), topic)
		}
	}
}
