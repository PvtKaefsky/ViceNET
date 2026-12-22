package main

import (
	"slices"
	"testing"
)

func Test_STORE_14_RussianWordsFindTheLore(t *testing.T) {
	withChain(t, "store14")
	withLanguage(t, "ru", nil)
	addPerson(&NPC{Key: "x", Name: "Ana", Occupation: "bartender"})
	quiet := knowledgeFor("x", "hey")
	for en, ru := range map[string]string{
		"what about the cops, money and the hurricane?": "что там с копами, деньгами и ураганом?",
		"the police took the gun":                       "полиция забрала пистолет",
		"party at the club":                             "тусовка в клубе",
		"how much is it?":                               "сколько стоит?",
	} {
		want, got := knowledgeFor("x", en), knowledgeFor("x", ru)
		if !slices.Equal(got, want) || len(want) <= len(quiet) {
			t.Errorf("%q\n got %q\nwant %q", ru, got, want)
		}
		text := knowledgeForText("x", ru)
		if want := knowledgeForText("x", en); !slices.Equal(text, want) {
			t.Errorf("texts, %q\n got %q\nwant %q", ru, text, want)
		}
	}
	for _, plain := range []string{"я копаю яму", "он закончил платье", "до свидания, дорога долгая", "погоди, сколько тебе лет", "дождись меня", "несколько столов", "сколько сторон", "с кайфом помогу", "я тебя не дождался",
		"он из украины", "красивые украшения", "отправь голосовое", "голосовая почта", "грабли в сарае", "канализация забилась", "потопали", "переведи на русский"} {
		if got := loreContext(plain); got != plain {
			t.Errorf("loreContext(%q) = %q", plain, got)
		}
	}
}
