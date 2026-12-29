package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const saveAskTag = "tag:vnsave"

// saveAskWait is how long an answer to a groupAsk question is waited for. The game closes the choices itself after 60 s.
var saveAskWait = 75 * time.Second

// saveAskNotice shows the notice before the question a: what would be wiped, and where to answer.
func saveAskNotice(a rollbackAsk) {
	noticeInfo("", "ViceNet", fmt.Sprintf("ViceNet remembers what hasn't happened yet in this save: %d memories, %d diary entries, %d missions and hangouts, %d business visits. Answer on screen or on the dashboard.",
		a.Memories, a.Diaries, a.Quests, a.Visits))
}

// groupAskMu is held by the question that is on the screen, one at a time.
var groupAskMu sync.Mutex

// groupAsk asks question with the game's choices beside the player and waits for the end of them. The caller holds
// groupAskMu. It returns the number of the choice picked from 1 on, 0 where nothing was picked, and -1 where the game
// could not show them. The choices close within a second after open turns false.
func groupAsk(tag, question string, choices []string, open func() bool) int {
	picked := make(chan int, 1)
	guiMu.Lock()
	guiSeq++
	req := fmt.Sprintf("r%d", guiSeq)
	guiWaiting[req] = func(n int) { picked <- n }
	guiMu.Unlock()
	shown := make([]string, len(choices))
	for i, c := range choices {
		shown[i] = uiText(tr(c))
	}
	sendCmd("UI", UIGroup, uiText(tr(question)), "", "60", strings.Join(shown, "|"), "", tag+"/"+req)
	late := time.After(saveAskWait)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case n := <-picked:
			return n
		case <-tick.C:
			if open() {
				continue
			}
			groupAskClose(tag)
		case <-late:
		}
		guiMu.Lock()
		delete(guiWaiting, req)
		guiMu.Unlock()
		return 0
	}
}

func groupAskClose(tag string) {
	sendCmd("UI", "cancel", "", "", "0", "", "", tag)
}

// saveAskShow asks a with the game's choices beside the player, the one that keeps first, and waits for the end of them.
// It returns false where the game could not show them or another question is on the screen. Only a pick answers, and
// only while a is still open: after no pick, nothing is wiped and the dashboard goes on asking.
func saveAskShow(a rollbackAsk) bool {
	if !gameConnected() || !guiOK() || !groupAskMu.TryLock() {
		return false
	}
	defer groupAskMu.Unlock()
	n := groupAsk(saveAskTag, fmt.Sprintf("Wipe everything that hasn't happened yet in this save? It is at %s, but ViceNet has seen up to %s.", a.NowText, a.MaxText),
		[]string{"No, keep it", "Yes, wipe it"}, func() bool { return saveAskOpen(a) })
	if n >= 0 {
		logf("earlier save: the question in the game ended with %d (1 keep, 2 wipe, 0 no answer), still open: %v", n, saveAskOpen(a))
	}
	if n > 0 && saveAskOpen(a) {
		rollbackAnswer(n == 2)
	}
	return n >= 0
}

// saveAskClose takes the question off the screen, after the dashboard's answer.
func saveAskClose() { groupAskClose(saveAskTag) }

// saveAskOpen reports whether a is the question that waits for an answer.
func saveAskOpen(a rollbackAsk) bool {
	tlMu.Lock()
	defer tlMu.Unlock()
	return tlPending != nil && tlPending.GameNow == a.GameNow && tlPending.GameMax == a.GameMax
}
