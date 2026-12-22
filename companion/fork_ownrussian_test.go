package main

import (
	"slices"
	"testing"
)

func Test_TEXT_9_EveryPlaceName(t *testing.T) {
	lookupsPlaces(t)
	for _, p := range places {
		for _, name := range []string{p.Name, p.District} {
			if !alreadyRussian("МЕТКА: " + name) {
				t.Errorf("a notice about %q goes to the translator", name)
			}
		}
	}
}

func Test_TEXT_9_RussianNoticeStays(t *testing.T) {
	withLanguage(t, "ru", map[string]string{})
	for text, sent := range map[string]bool{
		"МЕТКА: Ocean Beach":       false,
		"МЕТКА: Port of Vice City": false,
		"СКАНЕР VCPD: погоня, район Little Haiti, звёзд розыска: #": false,
		"WEAZEL NEWS: взрыв, район Little Haiti":                    false,
		"Мария sent a message":                                      true,
		"МАРИЯ sent a message":                                      true,
		"CALLING МАРИЯ":                                             true,
		"Мария Is Here":                                             true,
		"New message from Мария: привет, заедешь ко мне сегодня вечером": true,
		"A pursuit in Little Haiti": true,
	} {
		if got := tr(text); got != text {
			t.Errorf("%q became %q", text, got)
		}
		if got := slices.Contains(queued(), text); got != sent {
			t.Errorf("%q sent to the translator %v, want %v", text, got, sent)
		}
	}
}
