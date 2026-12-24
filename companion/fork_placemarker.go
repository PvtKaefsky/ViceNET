package main

import (
	"regexp"
	"strings"
)

const (
	placeUnknown = " (not a place the game knows)"
	placeSent    = "Sent their location"
)

var (
	markerNoRe = orRussian(regexp.MustCompile(`(?i)\b(?:not (?:telling|sending|marking|giving)|won['’]?t (?:give|tell|send)|none of your|(?:find|look for) it yourself|figure it out|forget it|get lost|leave me alone)\b`),
		`не (?:дам|скажу|покажу|подскажу|пришлю|скину|кину|поставлю|отправлю|отмечу)|не (?:с?могу|хочу|буду|стану)(?: \pL+){0,3} (?:показ|подсказ|скин|скид|кид|присл|присыл|отправ|став|постав|отме)\pL*|не (?:хочу|буду|стану)(?: \pL+){0,3} (?:говорить|сказать)|`+
			`сам(?:а|и)? (?:ищи|найди|смотри|поищи)(?:те)?|(?:по)?ищи(?:те)? сам(?:а|и)?|найди(?:те)? сам(?:а|и)?|переб(?:ь[её]шься|ь[её]тесь)|перетопчешься|много хочешь|и не проси(?:те)?|отвянь(?:те)?|`+
			`отвали(?:те)?|отстань(?:те)?|обойд[её](?:шься|тесь)|ни за что|ещ[её] чего|нет уж|не[- ]а`,
		`^\PL*(?:ну )?(?:нет|не)\PL*$`)
	markerYesRe = orRussian(regexp.MustCompile(`(?i)\b(?:(?:here|there) you go|marked it|sent it|on your map)\b`),
		`лови(?:те)?|(?:с?кинул|отметил|поставил|отправил)а?|(?:с?кидываю|кидаю|отправляю|ставлю|отмечаю|шлю)|(?:с?кину|отправлю|пришлю|поставлю|отмечу)|держи(?:те)? (?:метк|точк|адрес|координат)\pL*`,
		`(?:^|\PL)держи(?:те)?`+ruTill)
	markerBusyRe = regexp.MustCompile(`(?i)(?:^|\PL)(?:не с?могу(?: \pL+){0,3} (?:говорить|сказать)(?:\PL|$)|не (?:буду|стану)` + ruTill + `)`)
	markerNotRe  = regexp.MustCompile(`(?i)(^|\PL)(?:не|кто(?: тебя| вас)?) \pL+`)
	markerEasyRe = regexp.MustCompile(`(?i)(?:^|\PL)не (?:дам(?: \pL+)? )?(?:заблуд|потеря|промахн)|\bcan['’]?t (?:miss|wait)\b`)
)

// markerAsked reports whether the player's text is the suggestion that asks for a marker, word for word. The phone offers
// it with the language ru only.
func markerAsked(player string) bool {
	return curLang().Code == "ru" && player == tr(placeAskMarker)
}

// markerAgain reports whether an action that sets a marker answers that suggestion in a conversation with one person, so
// that it runs also where the same action ran a moment ago.
func markerAgain(action string, params map[string]string) bool {
	return params["_group"] == "" && (strings.EqualFold(action, "GiveDirections") || strings.EqualFold(action, "ShareLocation")) && markerAsked(params["_player"])
}

// markerRefused reports whether an answer turns the request for a marker down, in Russian or English, and doesn't say
// that the marker is there. A "no" or "I'm busy" that names a place or says the way is easy is no refusal.
func markerRefused(reply string) bool {
	if markerYesRe.MatchString(markerNotRe.ReplaceAllString(reply, "$1")) {
		return false
	}
	if markerNoRe.MatchString(markerEasyRe.ReplaceAllString(reply, " ")) {
		return true
	}
	_, named := placeInText(reply)
	return !named && !markerEasyRe.MatchString(reply) && (markerBusyRe.MatchString(reply) || soundsLikeDecline(reply) || numRefused(reply))
}

// unknownPlace returns the action line of directions to a place the game doesn't know, "" where none was named.
func unknownPlace(name string) string {
	if name = strings.TrimSpace(name); name == "" {
		return ""
	}
	return "GiveDirections: " + name + placeUnknown
}

// markerAfterAsk returns the action line of n's reply to the player's text, act where nothing changes it. Where the text
// is the suggestion that asks for a marker and the reply neither set one nor refuses, it sets one. The line of another
// action stays. A marker set to a place ends the pin that follows a person.
func markerAfterAsk(n NPC, reply, player, act string) string {
	if !markerAsked(player) || strings.HasPrefix(act, placeSent) {
		return act
	}
	directions, unknown := strings.HasPrefix(act, "GiveDirections: "), strings.Contains(act, placeUnknown)
	if directions && !unknown {
		endPin()
		return act
	}
	if markerRefused(reply) {
		return act
	}
	if set := setAskedMarker(n, reply, player); set != "" && (act == "" || directions) {
		return set
	}
	return act
}

// setAskedMarker sets the marker to the place the reply names, else to the one n's last text names, else to the planned
// meeting, else to n, and returns its action line, "" where the game took no marker.
func setAskedMarker(n NPC, reply, player string) string {
	p, ok := placeInText(reply)
	if !ok {
		p, ok = placeInText(lastTextFrom(n.Key))
	}
	if !ok {
		p, ok = meetingPlace(n.Key)
	}
	if !ok {
		return runPhoneAction(n, "ShareLocation", map[string]string{"_reply": reply, "_player": player})
	}
	if err := setWaypoint(p.X, p.Y, p.Z); err != nil {
		publish("action", n.Name, "GiveDirections: the map marker couldn't be set ("+err.Error()+")", nil)
		return ""
	}
	endPin()
	addMemory(n.Key, "You gave "+playerName()+" directions to "+p.Name+".")
	return "GiveDirections: " + p.Name + " (on your map)"
}

func lastTextFrom(key string) string {
	th := thread(key)
	for i := len(th) - 1; i >= 0; i-- {
		if th[i].From == "npc" {
			return th[i].Text
		}
	}
	return ""
}

// meetingPlace returns the place of the meeting planned with a person, false where none is planned or it has no point yet
// and is to be where the player is.
func meetingPlace(key string) (Place, bool) {
	m := pendingMeeting(key)
	if m == nil || m.Kind != "" && m.Kind != "meet" {
		return Place{}, false
	}
	here := strings.HasPrefix(m.Place, "where ")
	if m.X != 0 || m.Y != 0 {
		p := Place{Name: m.Place, X: m.X, Y: m.Y, Z: m.Z}
		if here {
			at := locationAt(m.X, m.Y, 0, 0, 0)
			p.Name = firstNonEmpty(at.District, at.Region, m.Place)
		}
		return p, true
	}
	if here || hereWords[strings.ToLower(m.Place)] {
		return Place{}, false
	}
	if p, ok := placeByName(m.Place); ok {
		return p, true
	}
	return resolvePlace(m.Place, "")
}

func endPin() {
	pinMu.Lock()
	pinCur = nil
	pinMu.Unlock()
}
