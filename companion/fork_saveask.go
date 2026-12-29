package main

import (
	"fmt"
	"time"
)

const saveAskTag = "tag:vnsave"

// saveAskWait is how long an answer is waited for. The game closes the choices itself after 60 s.
var saveAskWait = 75 * time.Second

// saveAskNotice shows the notice before the question a: what would be wiped, and where to answer.
func saveAskNotice(a rollbackAsk) {
	noticeInfo("", "ViceNet", fmt.Sprintf("ViceNet remembers what hasn't happened yet in this save: %d memories, %d diary entries, %d missions and hangouts, %d business visits. Answer on screen or on the dashboard.",
		a.Memories, a.Diaries, a.Quests, a.Visits))
}

// saveAskShow asks a with the game's choices beside the player, the one that keeps first, and waits for the end of them.
// It returns false where the game could not show them. Only a pick answers, and only while a is still open: after no
// pick, nothing is wiped and the dashboard goes on asking.
func saveAskShow(a rollbackAsk) bool {
	if !gameConnected() || !guiOK() {
		return false
	}
	picked := make(chan int, 1)
	guiMu.Lock()
	guiSeq++
	req := fmt.Sprintf("r%d", guiSeq)
	guiWaiting[req] = func(n int) { picked <- n }
	guiMu.Unlock()
	sendCmd("UI", UIGroup, uiText(tr(fmt.Sprintf("Wipe everything that hasn't happened yet in this save? It is at %s, but ViceNet has seen up to %s.", a.NowText, a.MaxText))), "",
		"60", uiText(tr("No, keep it"))+"|"+uiText(tr("Yes, wipe it")), "", saveAskTag+"/"+req)
	n := 0
	select {
	case n = <-picked:
	case <-time.After(saveAskWait):
		guiMu.Lock()
		delete(guiWaiting, req)
		guiMu.Unlock()
	}
	if n >= 0 {
		logf("earlier save: the question in the game ended with %d (1 keep, 2 wipe, 0 no answer), still open: %v", n, saveAskOpen(a))
	}
	if n > 0 && saveAskOpen(a) {
		rollbackAnswer(n == 2)
	}
	return n >= 0
}

// saveAskClose takes the question off the screen, after the dashboard's answer.
func saveAskClose() {
	sendCmd("UI", "cancel", "", "", "0", "", "", saveAskTag)
}

// saveAskOpen reports whether a is the question that waits for an answer.
func saveAskOpen(a rollbackAsk) bool {
	tlMu.Lock()
	defer tlMu.Unlock()
	return tlPending != nil && tlPending.GameNow == a.GameNow && tlPending.GameMax == a.GameMax
}
