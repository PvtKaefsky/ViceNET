package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func questTextCast(t *testing.T, code string) NPC {
	t.Helper()
	cache := map[string]string(nil)
	if code == "ru" {
		cache = map[string]string{nameFormKey + "Ray Reyes": "Рэй Рейес"}
	}
	resetTmplCache(t)
	withLanguage(t, code, cache)
	updateConfig(func(c *Config) {
		c.QuestsEnabled, c.QuestAutoTrack, c.QuestMaxPending, c.QuestMaxActive, c.QuestAllowMultipleActive = true, false, 10, 5, true
		c.QuestNotifications, c.GameNotices, c.NoticeInfo = true, true, "card"
	})
	before := currentWorld()
	key := phoneContacts(t, 1)[0]
	npcMu.Lock()
	npcs[key].Name = "Ray Reyes"
	npcMu.Unlock()
	questMu.Lock()
	quests := questByID
	questByID = map[string]*Quest{}
	questMu.Unlock()
	phoneMu.Lock()
	delete(phoneData.Threads, key)
	phoneMu.Unlock()
	t.Cleanup(func() {
		setWorld(before)
		questMu.Lock()
		questByID = quests
		questMu.Unlock()
	})
	return npcSnapshot(key)
}

func questTextModel(t *testing.T, answer func() string) {
	t.Helper()
	withAI(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"choices":[{"message":{"content":` + jsonQuote(answer()) + `}}]}`))
	})
	updateConfig(func(c *Config) { c.Roles["default"] = c.Roles["meta"] })
}

func questTextFollowUp(t *testing.T, n NPC, reply string) string {
	t.Helper()
	questTextModel(t, func() string { return reply })
	phoneMu.Lock()
	delete(phoneData.Threads, n.Key)
	phoneMu.Unlock()
	for range 60 {
		quietFollowUp(Quest{GiverKey: n.Key, Title: "Доставка"})
		if th := thread(n.Key); len(th) > 0 {
			return th[0].Text
		}
	}
	return ""
}

func Test_RUORD_43_FollowUpLimitCountsLetters(t *testing.T) {
	n := questTextCast(t, "ru")
	long := strings.Repeat("я", 299) + "."
	if got := questTextFollowUp(t, n, long); got != long {
		t.Errorf("a text of 300 letters: sent %q", got)
	}
	if got := questTextFollowUp(t, n, "я"+long); got != "" {
		t.Errorf("a text of 301 letters was sent: %q", got)
	}
}

func Test_TALK_30_FollowUpText(t *testing.T) {
	n := questTextCast(t, "ru")
	const said, english = "Ты там живой вообще?", "Are you even alive?"
	for reply, want := range map[string]string{notesLong + "\n\n" + said: said, english: english} {
		if got := questTextFollowUp(t, n, reply); got != want {
			t.Errorf("sent %q, want %q", got, want)
		}
	}
}

func Test_STORE_32_LateAnswerAfterChainSwitch(t *testing.T) {
	n := questTextCast(t, "ru")
	for _, switched := range []bool{false, true} {
		o := QuestObjective{ID: fmt.Sprint("persuade ", switched), Type: "PersuadeNPC", Params: map[string]any{"actorId": n.VNID, "goal": "leave town"}}
		q := Quest{ID: "quest_000001", GiverID: n.VNID}
		chain := C().SaveChain
		questTextModel(t, func() string {
			if switched {
				updateConfig(func(c *Config) { c.SaveChain = "другая" })
			}
			return "YES"
		})
		judgeStep(q, o, "Fine, I'll go.", "npc")
		updateConfig(func(c *Config) { c.SaveChain = chain })
		if sg := sigRead(&q, &o); sg.Agreed == switched || sg.judging {
			t.Errorf("chain switched %v: agreed %v, still judging %v", switched, sg.Agreed, sg.judging)
		}
	}
}
