package main

import (
	"strconv"
	"strings"
	"time"
)

// (2.1.37) Three kinds of notice, each in a style of the game's own HUD you pick (Settings > Notices, with a
// test button for each):
//   - an action happened (someone follows, gets in, was given something...): the game's short white text
//     ("tip" by default);
//   - a message about someone, with their picture (a text, a number shared): the game's picture card;
//   - plain info and help (nobody heard you, a key reminder): the game's help text, no picture.
// One notice per thing: an action shows its notice once it has worked (or failed, when that matters to you),
// never one when it starts and another when it's done.

// noticeStyles: the HUD styles there are (value -> label).
var noticeStyles = [][2]string{
	{"help", "Help text (no picture)"}, {"tip", "Short white text"}, {"toast", "Toast"}, {"card", "Card with picture"},
	{"banner", "Banner"}, {"big", "Big message"}, {"hud3", "HUD type 3"}, {"hud6", "HUD type 6"}, {"hud8", "HUD type 8"}, {"off", "Don't show"},
}

func noticeStyleOK(s string) bool {
	for _, x := range noticeStyles {
		if x[0] == s {
			return true
		}
	}
	return false
}

// noticeAction: an action worked (or failed): the action style.
func noticeAction(text string) { showStyled(C().NoticeAction, "", text, "", 5) }

// noticePicture: about someone, with their picture.
func noticePicture(npc, title, text string) {
	showStyled(C().NoticePicture, title, text, avatarFor(npc), 6)
}

// noticeInfo: plain info, help.
func noticeInfo(icon, title, text string) {
	pic := ""
	if icon != "" {
		pic = uiIcon(icon)
	}
	showStyled(C().NoticeInfo, title, text, pic, 6)
}

func showStyled(style, title, body, pic string, secs float64) {
	if !noticeStyleOK(style) {
		style = "card"
	}
	switch style {
	case "off":
		return
	case "help":
		t := strings.TrimSpace(body)
		if title != "" && title != "ViceNet" && t != "" {
			t = title + ": " + t
		}
		text, _, _ := nhOK()
		if t == "" || text && (errorRepeat(t) || sameAsRecentNotice(t) || dupNotice("help\x00"+t)) {
			return
		}
		if text {
			lastNoticeNs.Store(time.Now().UnixNano())
			sendCmd("NHUD", "help", strconv.Itoa(int(secs)), uiText(tr(uiText(t))))
			return
		}
		gameUIx(UICard, title, body, secs, nil, "", nil, true) // the game's help text isn't there: a card without a picture
		return
	case "card":
		gameUIx(UICard, title, body, secs, nil, pic, nil, true)
		return
	}
	if strings.HasPrefix(style, "hud") || style == "tip" || style == "toast" || style == "banner" || style == "big" {
		if style == "tip" || style == "toast" || style == "big" {
			pic = "" // text only
		}
		gameUIx(style, title, body, secs, nil, pic, nil, true)
	}
}
