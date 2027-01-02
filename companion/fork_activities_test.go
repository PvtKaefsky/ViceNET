package main

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func subtitled(text string) bool {
	uiMu.Lock()
	defer uiMu.Unlock()
	for _, s := range subs {
		if s.text == text {
			return true
		}
	}
	return false
}

func Test_MENU_16_ActivityPickIsSaidInRussian(t *testing.T) {
	g := lifeGame(t)
	withLanguage(t, "ru", nil)
	var answered atomic.Int32
	talkAI(t, func(string) string {
		answered.Add(1)
		return "Ладно."
	})
	setCfg(t, func(c *Config) { c.CompanionActivityAutoInitiate = false })
	a := lifePerson(t, g, "Act Nika", "1048f469dbfdc7f1", true, true)
	n := npcSnapshot(a.Key)
	p := Ped{ID: n.ID, Human: true, Follower: true, HP: 200, X: 1}
	setWorld(snap(p))
	for _, c := range []struct{ pick, said, kind string }{
		{menuMingle, "Может, пообщаешься с людьми вокруг?", OrderMingle},
		{menuSandbox, "Займись пока своими делами, только будь рядом.", OrderSandbox},
		{menuMakePlan, "Чем займёмся дальше? Придумай нам план.", ""},
		{menuInvite, "Может, позовёшь к нам кого-нибудь из друзей?", ""},
	} {
		requestCompanionActivity(n, c.pick)
		eventually(t, c.pick+": the line in the conversation", 5*time.Second, func() bool {
			said, _ := lastPlayerLineTo(n.ID)
			return said == c.said
		})
		if !subtitled(c.said) {
			t.Errorf("%s: no subtitle %q", c.pick, c.said)
		}
		if c.kind != "" && !activityAllowedFor(p, npcSnapshot(a.Key), currentWorld(), c.kind) {
			t.Errorf("%s: %s is not offered after %q", c.pick, c.kind, c.said)
		}
	}
	eventually(t, "the four answers", 10*time.Second, func() bool { return answered.Load() >= 4 && !dialogueBusy() })
}

func Test_RUORD_116_YesAndNo(t *testing.T) {
	n := NPC{Key: "vn:ru116", Name: "Dee"}
	for _, kind := range []struct{ menu, action string }{{menuMingle, "Mingle"}, {menuSandbox, "Sandbox"}} {
		req := &CompanionActivityRequest{ID: "r116", Activity: kind.menu, ExpectedAction: kind.action}
		for _, l := range []string{"Ладно, пойду поболтаю с кем-нибудь", "Хорошо, скоро вернусь", "Почему бы и нет", "Договорились", "Я не против"} {
			for _, act := range []string{"", kind.action} {
				if got, _ := activityDecide(req, n, l, act, nil); got != kind.action {
					t.Errorf("%q with %q: %q", l, act, got)
				}
			}
		}
		for _, l := range []string{"Нет, я лучше с тобой останусь", "Не сейчас", "Не хочется"} {
			for _, act := range []string{"", kind.action} {
				if got, _ := activityDecide(req, n, l, act, nil); got != "" {
					t.Errorf("%q with %q started %q", l, act, got)
				}
			}
		}
	}
	checkLines(t, activityYesRe, false, "Мне и здесь хорошо")
	for _, l := range []string{"Да нет", "Да нет, спасибо", "Конечно нет", "Да ну, не стоит", "Да ни за что", "Ага, щас", "Ага, разбежался", "Да ну тебя", "Давай потом", "Ладно, потом", "Давай не будем", "Хорошо, но нет", "Можно я с тобой побуду?"} {
		if activityAgreed(l) {
			t.Errorf("%q agrees", l)
		}
	}
	checkLines(t, activityNoRe, true, "Ни за что", "Не-а", "Нетушки", "Отстань", "Даже не подумаю", "Как-нибудь потом")
	checkLines(t, activityNoRe, false, "Почему бы и нет", "Нет проблем, пойду", "Не скучай, скоро вернусь")
}

func Test_RUORD_117_PlayerSuggests(t *testing.T) {
	mingle := []string{"Пообщайся с людьми", "Познакомься с кем-нибудь", "Пойди потусуйся с народом"}
	sandbox := []string{"Займись своими делами", "Осмотрись тут", "Погуляй пока сам", "Делай что хочешь, я рядом"}
	none := []string{"Я пообщался с людьми", "Познакомься, это Мария", "Не занимайся своими делами", "Займись делом", "Не тусуйся с народом", "Не делай что хочешь"}
	checkLines(t, mingleAskRe, true, mingle...)
	checkLines(t, mingleAskRe, false, sandbox...)
	checkLines(t, sandboxAskRe, true, sandbox...)
	checkLines(t, sandboxAskRe, false, mingle...)
	checkLines(t, mingleAskRe, false, none...)
	checkLines(t, sandboxAskRe, false, none...)
}

func Test_RUORD_118_FriendByRussianName(t *testing.T) {
	withLanguage(t, "ru", nil)
	g := lifeGame(t)
	maria := lifePerson(t, g, "Maria Lopez", "1048f469dbfdc811", false, true)
	leo := lifePerson(t, g, "Leo", "1048f469dbfdc7f1", false, false)
	other := lifePerson(t, g, "Maria Smith", "1048f469dbfdc811", false, false)
	withForm(t, "Maria Lopez", "Мария Лопес")
	withForm(t, "Maria Smith", "Мария Смит")
	withForm(t, "Leo", "Лео")
	setWorld(snap(Ped{ID: maria.ID, Human: true, HP: 200, X: 1}))
	host := NPC{Key: "vn:ru118", Name: "Dee", Numbers: []string{maria.Key, leo.Key}}
	req := &CompanionActivityRequest{ID: "r118", Activity: menuInvite}
	for l, want := range map[string]string{"Позвоню Марии": "Maria", "Напишу Марии": "Maria", "Приглашу Лео": "Leo", "Мария мне звонила": ""} {
		_, got := activityDecide(req, host, l, "", nil)
		if got["name"] != want {
			t.Errorf("%q: %q, want %q", l, got["name"], want)
		}
	}
	if msg, err := inviteKnownFriend(currentWorld(), host, "Марии", "r118"); err != nil || !strings.Contains(msg, "Maria Lopez") {
		t.Errorf("the AI's Russian name: %q %v", msg, err)
	}
	host = NPC{Key: "vn:ru118b", Name: "Dee", Numbers: []string{maria.Key, other.Key}}
	_, got := activityDecide(req, host, "Позвоню Марии", "", nil)
	if _, err := inviteKnownFriend(currentWorld(), host, got["name"], "r118"); err == nil || !strings.Contains(err.Error(), "more than one") {
		t.Errorf("two friends called Maria: %q %v", got["name"], err)
	}
}

func Test_RUORD_119_Plans(t *testing.T) {
	checkLines(t, planProposalRe, true, "Давай поедем на пляж", "Может, сходим в бар?")
	checkLines(t, planProposalRe, false, "Мы вчера ездили на пляж")
}

func Test_RUORD_116_AgreementWithNo(t *testing.T) {
	for _, l := range []string{"Да нет проблем!", "Конечно, нет проблем!", "Ладно, нет проблем, пойду", "Ладно, нет вопросов", "Ладно, потом вернусь, пойду"} {
		if !activityAgreed(l) {
			t.Errorf("%q does not agree", l)
		}
	}
}

func Test_RUORD_116_PutOffs(t *testing.T) {
	for _, l := range []string{"Давай позже", "Давай попозже", "Давай чуть позже", "Давай завтра", "Ладно, позже", "Давай без меня", "Можно я тут посижу?"} {
		if activityAgreed(l) || !activityNoRe.MatchString(l) {
			t.Errorf("%q is no put-off", l)
		}
	}
}

func Test_RUORD_116_PutOffsWithAComma(t *testing.T) {
	for _, l := range []string{"Давай позже, ладно?", "Давай потом, я устал.", "Давай попозже, хорошо?", "Давай чуть позже, а?", "Окей, только позже"} {
		if activityAgreed(l) || !activityNoRe.MatchString(l) {
			t.Errorf("%q is no put-off", l)
		}
	}
	for _, l := range []string{"Хорошо, только без меня не уезжай, пойду", "Пойду пройдусь, без меня не уезжай", "Ладно, пойду, не скучай тут без меня"} {
		if !activityAgreed(l) {
			t.Errorf("%q does not agree", l)
		}
	}
}

func Test_RUORD_116_LaterIGo(t *testing.T) {
	for _, l := range []string{"Давай попозже, ладно?", "Ладно, позже схожу"} {
		if activityAgreed(l) {
			t.Errorf("%q agrees", l)
		}
	}
}

func Test_RUORD_116_YesByTheDeed(t *testing.T) {
	for _, l := range []string{"Да, уже иду", "Хорошо, прогуляюсь", "Ладно, осмотрюсь тут", "Хорошо, пообщаюсь с народом"} {
		if !activityAgreed(l) {
			t.Errorf("%q does not agree", l)
		}
	}
}

func Test_RUORD_116_PutOffAfterAFollower(t *testing.T) {
	for _, l := range []string{"Ладно... потом.", "Ладно, давай в следующий раз", "Давай-ка потом"} {
		if activityAgreed(l) {
			t.Errorf("%q agrees", l)
		}
	}
}

func Test_RUORD_126_YesThatStartsWithNo(t *testing.T) {
	for _, l := range []string{"Ни за что не пропущу.", "Ни за что бы не пропустила!", "Нет, не могу устоять.",
		"Нет, ни за что не пропущу.", "Да ни за что не откажусь!", "Не пропущу ни за что.", "Нет, не могу дождаться!", "Нет, не откажусь.",
		"Ни за что в жизни не пропущу!", "Не пропущу это ни за что.", "Мы бы ни за что не пропустили."} {
		if activityDeclined(l) {
			t.Errorf("%q is a refusal", l)
		}
	}
	for _, l := range []string{"Ни за что.", "Не могу.", "Не хочу.", "Нет, не могу.", "Ни за что не пойду."} {
		if !activityDeclined(l) {
			t.Errorf("%q is no refusal", l)
		}
	}
}
