package main

import (
	"strings"
	"testing"
	"time"
)

type waitCase struct {
	ask, answer, action string
	setup               func(*NPC)
	veh                 bool
}

func waitTalk(t *testing.T, c waitCase) {
	t.Helper()
	id := numPeople(t, "Mia Torres")[0]
	s := *currentWorld()
	s.Peds = []Ped{{ID: id, Human: true, HP: 200, X: 2, Veh: c.veh}}
	g := withFakeGame(t, &s)
	worldMu.Lock()
	lastSnapAt, lastGTMove = time.Now(), time.Now()
	worldMu.Unlock()
	speechQ = make(chan *utterance, 8)
	updateConfig(func(cf *Config) { cf.MemorySummaries = false })
	withNPC(id, func(n *NPC) {
		n.Following, n.Waiting = true, false
		if c.setup != nil {
			c.setup(n)
		}
	})
	was := npcSnapshot(id).Waiting
	t.Cleanup(func() {
		withNPC(id, func(n *NPC) { n.Following, n.Waiting, n.PCHash = false, false, "" })
		companionPackages(id, false, false)
	})
	numTalk(t, id, c.ask, c.answer)
	select {
	case u := <-speechQ:
		close(u.started)
	case <-time.After(5 * time.Second):
		t.Fatal("no reply")
	}
	commands := func() string {
		g.mu.Lock()
		defer g.mu.Unlock()
		return strings.Join(g.cmds, "\n")
	}
	if c.action == "" {
		time.Sleep(500 * time.Millisecond)
		if n := npcSnapshot(id); n.Waiting != was || strings.Contains(commands(), "hold_here") || strings.Contains(commands(), "board_last_car") {
			t.Errorf("waiting %v, the game got %q", n.Waiting, commands())
		}
		return
	}
	eventually(t, c.action, 5*time.Second, func() bool { return strings.Contains(commands(), c.action) })
	eventually(t, "the record of the wait", 5*time.Second, func() bool {
		return npcSnapshot(id).Waiting == (c.action == "hold_here" || c.action == "board_last_car")
	})
}

func Test_WAIT_7_AgreedInWordsOnly(t *testing.T) {
	for _, c := range []waitCase{
		{ask: "Подожди здесь.", answer: "Ладно, стою. Только не долго, ясно? Мент вон там ходит, мне светиться ни к чему.", action: "hold_here"},
		{ask: "Wait here", answer: "Sure, I'll be right here.", action: "hold_here"},
	} {
		t.Run(c.ask, func(t *testing.T) { waitTalk(t, c) })
	}
}

func Test_WAIT_8_AgreedInWordsOnlyInACar(t *testing.T) {
	for _, c := range []waitCase{
		{ask: "Подожди здесь.", answer: "Ладно, сижу.", action: "board_last_car", veh: true},
		{ask: "Жди меня в машине", answer: "Ладно.", action: "board_last_car"},
	} {
		t.Run(c.ask, func(t *testing.T) { waitTalk(t, c) })
	}
	mia, line := NPC{Name: "Mia Torres"}, playerName()+` says to you: "Wait here"`
	if got := agreesToWait(mia, Ped{Veh: true}, line, "Okay.", []*ActionDef{{Name: "WaitHere"}}); got != "WaitHere" {
		t.Errorf("without WaitInCar on offer: %q", got)
	}
}

func Test_WAIT_9_NothingToRepair(t *testing.T) {
	for name, c := range map[string]waitCase{
		"declines":       {ask: "Подожди здесь.", answer: "Не могу, я с тобой."},
		"not following":  {ask: "Подожди здесь.", answer: "Ладно, стою…", setup: func(n *NPC) { n.Following = false }},
		"already waits":  {ask: "Подожди здесь.", answer: "Ладно, стою…", setup: func(n *NPC) { n.Waiting = true }},
		"no order":       {ask: "Стой, не бей его", answer: "Ладно, стою…"},
		"story lead":     {ask: "Подожди здесь.", answer: "Ладно, стою…", setup: func(n *NPC) { n.PCHash = luciaHash }},
		"its own action": {ask: "Подожди здесь.", answer: "Ладно, стою…\nACTION: HandsUp", action: "hands_up"},
	} {
		t.Run(name, func(t *testing.T) { waitTalk(t, c) })
	}
}

func Test_WAIT_9_WhatIsAnOrder(t *testing.T) {
	both := []*ActionDef{{Name: "WaitHere"}, {Name: "WaitInCar"}}
	for line, want := range map[string]string{
		"Wait here": "WaitHere", "stay right here, okay?": "WaitHere", "Stay put.": "WaitHere", "Lucy, wait for me": "WaitHere", "Go wait in the car": "WaitInCar", "You wait here": "WaitHere", "Don't move, wait here": "WaitHere", "Wait here, I left my bag in the car": "WaitHere", "Подожди здесь, я схожу за сумкой в машине": "WaitHere", "Wait here. Is he alive or not?": "WaitHere", "I need you to wait here": "WaitHere", "Can you wait here?": "WaitHere", "I want you to stay here": "WaitHere",
		"No, wait here": "WaitHere", "You'll wait here.": "WaitHere", "Wait here. If they come, shoot.": "WaitHere", "Wait here for me when I go in": "WaitHere", "Wait in the car": "WaitInCar",
		"Подождите тут": "WaitHere", "Жди меня": "WaitHere", "Ждите здесь!": "WaitHere", "Стой здесь": "WaitHere", "Стойте пока тут": "WaitHere", "Постой": "WaitHere", "Мия, постой.": "WaitHere", "Оставайся здесь": "WaitHere",
		"Подожди меня здесь": "WaitHere", "Не ходи за мной, жди здесь": "WaitHere", "Жди меня у машины": "WaitHere", "Подожди в машине": "WaitInCar",
		"Стой": "", "Стой, не бей его": "", "Постой, не бей его": "", "Не жди здесь": "", "Не надо стой здесь": "", "Не стойте тут": "", "Я подожду здесь": "", "Когда приедем, жди здесь": "", "Если что, жди меня": "",
		"Подожди": "", "Подожди, кто здесь?": "", "Кто здесь?": "", "Don't wait here": "", "Don’t stay here": "", "Do not wait for me": "", "Never wait for me": "", "You can't just stay here": "", "I'll wait here": "", "I’ll just stay here": "",
		"We stay here": "", "Let's wait here": "", "Did you wait for me?": "", "You said you'd wait for me": "", "If they come, wait here": "", "Wait here if they come": "", "Жди здесь, если приедут копы": "", "Wait, who's here?": "", "Hold on": "", "Come here": "",
		"I am going to wait here": "", "Ill wait here": "", "Im gonna stay here": "", "No need to wait here": "", "Go on, no need to wait for me": "", "No point to stay here": "", "Why stay here?": "", "Why would you wait here?": "",
		"How long can you stay here?": "", "My friend will wait here": "", "Stop telling me to wait here": "", "Wait here or come with me?": "", "Подожди здесь или пойдёшь со мной?": "", "Come with me or wait here?": "", "Постой! Не бей его!": "", "Wait here. No, come with me.": "", "Жди здесь. Хотя нет, пошли со мной.": "", "Подожди здесь, не надо": "", "Stay here with me": "", "Жди здесь. Ладно, забудь.": "", "Wait here. Actually, no.": "", "Wait here. No, scratch that.": "", "Жди здесь. Или нет, поехали.": "",
		"Don't follow me. Wait here.": "WaitHere", "Wait here. Don't follow me.": "WaitHere",
	} {
		if got := agreesToWait(NPC{Name: "Mia Torres"}, Ped{}, playerName()+` says to you: "`+line+`"`, "Ладно.", both); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
	order := playerName() + ` says to you: "Wait here"`
	for reply, want := range map[string]string{
		"Ладно, стою…": "WaitHere", "No problem, boss.": "WaitHere", "Нет проблем.": "WaitHere", "*nods* Fine.": "WaitHere", "Okay, don't be long.": "WaitHere",
		"Нет.": "", "Нет уж.": "", "Ну уж нет!": "", "*качает головой* Нет, пошли вместе.": "", "Не буду я тут стоять.": "", "No, I'm coming.": "", "Nah, not today.": "", "I'm going with you.": "", "I won't.": "",
		"Жду.": "WaitHere", "Да, шеф.": "WaitHere", "I'll be right here.": "WaitHere", "Got it.": "WaitHere", "Хорошо, только недолго.": "WaitHere",
		"No way.": "", "Hell no, I'm coming.": "", "Forget it.": "", "Absolutely not.": "", "Not a chance.": "", "I ain't staying here.": "", "Okay, I'm coming.": "", "I am not leaving you.": "", "Yeah, right.": "",
		"Ещё чего!": "", "Фиг тебе.": "", "Да ни хрена.": "", "Не-а.": "", "Ладно, пошли вместе.": "", "Я иду за тобой.": "", "Не подожду.": "", "Ни в коем случае.": "", "Я тебя одного не оставлю.": "", "Да ладно, пойду.": "", "Зачем?": "",
		"Of course not.": "", "Конечно нет.": "", "Конечно, нет.": "", "Not okay.": "", "Не ладно.": "", "Это не ладно.": "", "Not sure about that.": "", "I'm not fine with that.": "", "Не понял?": "", "Не ясно зачем.": "", "Ok, but why?": "", "Are you sure?": "", "Ага, щас.": "", "Ага, разбежался.": "",
		"Fine, I'm out of here.": "", "Okay, bye. I'm heading home.": "", "Sure, whatever, I'm leaving.": "", "Okay, coming.": "", "Okay, let's go.": "", "Okay, I'll come.": "", "Okay, I'll follow you.": "", "Yes, but I'm right behind you.": "",
		"Ладно, идём.": "", "Хорошо, я следом.": "", "Понял, бегу следом.": "", "Ладно, я домой.": "", "Ок, я ухожу.": "", "Конечно, буду здесь.": "WaitHere", "Понял, жду.": "WaitHere", "Fine, I'll wait.": "WaitHere",
		"Ладно, стою. Только не долго, ясно? Мент вон там ходит, мне светиться ни к чему.": "WaitHere", "Ладно, стою. Только глаза не спускай, а то я сама себе не доверяю, блядь.": "WaitHere", "Ну и жди, раз сказал. Только я тебе не собака, чтоб по команде сидеть.": "",
		"Ясно. А с чего бы мне тут торчать?": "", "Понятно. И зачем мне это?": "", "Fine. Why should I?": "", "Ага. А ещё чего тебе?": "", "Ждать? Ладно.": "WaitHere", "Sure, boss. How long?": "WaitHere", "Хорошо?": "", "Ждать здесь?": "", "Okay?!": "", "Okay!?": "", "Okay…? I don't get it.": "", "Ладно. Пойдём вместе?": "", "Мент ходит. Ясно? Не нравится мне это.": "",
		"Fine, I'll walk.": "", "Ладно, я лучше прогуляюсь.": "", "Ладно, я пошла.": "", "Хорошо, я поехала.": "", "Ладно, я ушла.": "", "Ладно, я пошёл.": "", "Ага, как же.": "", "Конечно, размечтался.": "",
	} {
		if got := agreesToWait(NPC{Name: "Mia Torres"}, Ped{}, order, reply, both); got != want {
			t.Errorf("reply %q: %q, want %q", reply, got, want)
		}
	}
	for _, trigger := range []string{
		`Bob Stone just said: "Wait here"`,
		"(You are waiting. Wait here)",
		"(" + playerName() + ` says to Bob, Mia (you among them): "Let's go". Already answered, just now: Bob: "Wait here".)`,
	} {
		if got := agreesToWait(NPC{Name: "Mia Torres"}, Ped{}, trigger, "Okay.", both); got != "" {
			t.Errorf("%s: %q", trigger, got)
		}
	}
}

func Test_WAIT_9_TheOrderIsForSomebodyElse(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Mia Torres": "Мия Торрес", "Bob Stone": "Боб Стоун"}, "Mia Torres", "Bob Stone")
	both := []*ActionDef{{Name: "WaitHere"}, {Name: "WaitInCar"}}
	for line, want := range map[string][2]string{
		"Мия, за мной. Боб, жди здесь.":      {"", "WaitHere"},
		"Mia, come with me. Bob, wait here.": {"", "WaitHere"},
		"Мия, Боб, ждите здесь":              {"WaitHere", "WaitHere"},
		"Мия, за мной. Боб! Жди здесь.":      {"", "WaitHere"},
		"Боб, иди. Мия! Жди здесь.":          {"WaitHere", ""},
		"Боб, постой.":                       {"", "WaitHere"},
		"Ждите здесь":                        {"WaitHere", "WaitHere"},
	} {
		for i, id := range ids {
			if got := agreesToWait(npcSnapshot(id), Ped{}, playerName()+` says to you: "`+line+`"`, "Ладно.", both); got != want[i] {
				t.Errorf("%q, %s: %q, want %q", line, npcName(id), got, want[i])
			}
		}
	}
}
