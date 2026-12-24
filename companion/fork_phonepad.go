package main

import (
	"strings"
)

const (
	phCross  = 0xC3
	phCircle = 0xC4
	phSquare = 0xC5
	phR1     = 0xC7
	phL1     = 0xC8
	phUp     = 0xCB
	phDown   = 0xCC
	phRight  = 0xCE
	phFirst  = 0xC3
	phLast   = 0xD4
)

var phListKeys = map[int]int{phUp: vkUp, phDown: vkDown, phCross: vkReturn, phCircle: vkBack}

// forkPhoneKey works a phone page: keyboard keys as before, controller buttons as the phone's button table states.
func forkPhoneKey(p page, vk int, ch rune) {
	if p != pgThread {
		uiMu.Lock()
		questSel = -1
		uiMu.Unlock()
	}
	if vk < phFirst || vk > phLast {
		keyPhone(p, vk, ch)
		return
	}
	switch p {
	case pgThread:
		phoneThreadPad(vk)
		return
	case pgPhone:
		switch vk {
		case phSquare:
			keyPhone(p, vkDelete, 0)
			return
		case phRight:
			uiMu.Lock()
			i, rows := cursor[pgPhone], phoneRows
			uiMu.Unlock()
			if i >= 0 && i < len(rows) && isGroupKey(rows[i].Key) {
				openGroupEdit(strings.TrimPrefix(rows[i].Key, groupPrefix))
			}
			return
		}
	case pgGroup, pgAddNum:
		if vk == phCircle {
			keyPhone(p, vkEscape, 0)
			return
		}
	}
	if k, ok := phListKeys[vk]; ok {
		keyPhone(p, k, 0)
	}
}

// phoneThreadPad: a controller button in a conversation.
func phoneThreadPad(vk int) {
	uiMu.Lock()
	key, typed, mention := phoneKey, len(phoneTyped) > 0, mentionOn
	uiMu.Unlock()
	if mention {
		if k, ok := map[int]int{phUp: vkUp, phDown: vkDown, phCross: vkReturn, phCircle: vkEscape}[vk]; ok {
			keyPhone(pgThread, k, 0)
		}
		return
	}
	if !typed && questTextPad(key, vk) {
		return
	}
	switch vk {
	case phUp:
		suggestMove(key, -1)
	case phDown:
		suggestMove(key, 1)
	case phCross:
		if !typed {
			s := suggestPicked(key)
			if s == "" {
				return
			}
			uiMu.Lock()
			phoneTyped = []rune(s)
			uiMu.Unlock()
		}
		keyPhone(pgThread, vkReturn, 0)
	case phCircle:
		if typed {
			uiMu.Lock()
			phoneTyped = nil
			uiMu.Unlock()
			uiDirty()
			return
		}
		keyPhone(pgThread, vkEscape, 0)
	case phSquare:
		suggestRefresh(key)
	case phL1:
		keyPhone(pgThread, vkUp, 0)
	case phR1:
		keyPhone(pgThread, vkDown, 0)
	case phRight:
		keyPhone(pgThread, vkTab, 0)
	}
}

var phoneCtlOn bool

// phoneCtl tells the plugin that ViceNet's phone opened or closed, so the game phone's own controls are off meanwhile.
func phoneCtl(on bool) {
	uiMu.Lock()
	changed := phoneCtlOn != on
	phoneCtlOn = on
	uiMu.Unlock()
	if changed {
		sendCmd("PHONECTL", b01(on))
	}
}

// phoneCtlOff sends PHONECTL 0 when the menu closes while the game phone's controls are off, also where another
// page replaced the phone.
func phoneCtlOff() {
	phoneCtl(false)
}

// phoneOpenNow reports whether a phone page is open, and marks that page as drawn on the game phone when it is.
func phoneOpenNow() bool {
	uiMu.Lock()
	open := menuOpen && isPhonePage(cur())
	if open {
		phoneFromTile = true
	}
	uiMu.Unlock()
	if open {
		uiDirty()
	}
	return open
}

var phonePadHints = map[string]string{
	"Up/Down choose · Enter open · Del remove · Backspace close":          "D-pad choose · Cross open · Square remove · Circle close",
	"Enter: add/remove - type the name - Backspace: back":                 "Cross: add/remove - Circle: back",
	"Numbers only - Enter: save - Backspace: back":                        "Numbers only - Cross: save - Circle: back",
	"Enter send · @ mention · Tab members · /l location · Backspace back": "D-pad pick · Cross send · Square new replies · D-pad Right members · Circle back",
	"Enter send · Up/Down scroll · /l your location · Backspace back":     "D-pad pick · Cross send · Square new replies · L1/R1 scroll · Circle back",
	"Enter: open  -  Del: remove  -  Backspace: close":                    "Cross: open  -  Square: remove  -  Circle: close",
	"Enter: send  -  Up/Down: scroll  -  Backspace: back":                 "Cross: send  -  L1/R1: scroll  -  Circle: back",
	"Left/Right: Accept / Deny / Deny (Silent) · Enter choose":            "D-pad pick · Cross choose · L1/R1 scroll · Circle back",
	"Left/Right: pick Accept / Deny / Deny (Silent) - Enter":              "D-pad: pick  -  Cross: choose  -  L1/R1: scroll  -  Circle: back",
	"@: mention - Tab: name & members - /name X":                          "Cross: send - D-pad Right: name & members",
}

// phoneHint returns the controller form of a phone hint while the companion reports a controller, else hint.
func phoneHint(hint string) string {
	if _, on := padState(); on {
		if h, ok := phonePadHints[hint]; ok {
			return h
		}
	}
	return hint
}

// stampClock is the time layout of phone stamps: the 24-hour clock in Russian, else 12-hour.
func stampClock() string {
	if curLang().Code == "ru" {
		return "15:04"
	}
	return "3:04 PM"
}

// phoneLast returns a contact's last message for the list, with the "You: " it may start with in the language.
func phoneLast(s string) string {
	if rest, ok := strings.CutPrefix(s, "You: "); ok {
		return tr("You:") + " " + rest
	}
	return s
}

var phonePseudo = map[string]bool{"newgroup": true, "addnum": true, "archived": true, "archback": true}

// phoneRowName returns a phone list row's name: fixed rows in the language, people's display names, and groups' names as
// they are.
func phoneRowName(c Contact) string {
	switch {
	case phonePseudo[c.Key]:
		return tr(c.Name)
	case isGroupKey(c.Key):
		return c.Name
	}
	return displayName(c.Name)
}

// pvLocal translates the fixed and composed fields of the native phone's items: buttons, notes, the group name row,
// placeholders, stamps and plan lines. Names, messages and notes stay as they are.
func pvLocal(items []string) {
	for i, it := range items {
		f := strings.Split(it, "\x1F")
		switch {
		case len(f) < 2:
			continue
		case f[0] == "b" || f[0] == "B" || f[0] == "n":
			f[1] = tr(f[1])
		case (f[0] == "r" || f[0] == "R") && strings.HasPrefix(f[1], "Name: "):
			f[1] = hudText(f[1])
		case (f[0] == "f" || f[0] == "i") && len(f) > 2:
			f[2] = tr(f[2])
		case f[0] == "m<" || f[0] == "m>":
			for j := 2; j < len(f) && j < 4; j++ {
				f[j] = hudText(f[j])
			}
		default:
			continue
		}
		items[i] = strings.Join(f, "\x1F")
	}
}

// phoneSub returns a contact row's subtitle in the language: typing, the last message with places under the names the
// phone shows, or its label and relation level.
func phoneSub(c Contact) string {
	switch {
	case c.Typing:
		return tr("typing...")
	case c.Last != "":
		if s, ok := phoneNoteSaved(c.Key, c.LastTime, c.Last); ok {
			return phoneNoteText(phoneText(s))
		}
		return phoneLast(placesShown(phoneText(c.Last)))
	}
	return hudText(c.Label + " - " + c.Level)
}

// phoneState names the game phone app's state for the log: ready, put away while the HUD draws, or what its tile and its overlay need.
func phoneState(phone, hud bool) string {
	switch {
	case phone:
		return "ready"
	case hud:
		return "the game phone is put away"
	}
	return "opens from its tile on the game phone, if VISE's game_ui library and ViceNet's phone-screen library are installed. Drawing ViceNet's HUD and hotkey phone inside the game needs enable_overlay = true in VISE's vise.ini and, with frame generation, frame_gen_compat = off, which switches frame generation off"
}
