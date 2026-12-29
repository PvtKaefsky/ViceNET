package main

import "testing"

func Test_TALK_49_LineWithoutTurn(t *testing.T) {
	ids := talkPeople(t, map[string]string{"Bob Stone": "Боб Стоун", "Marcus Hill": "Маркус Хилл"}, "Bob Stone", "Marcus Hill")
	talkAI(t, func(string) string { return "SPEECH: Ложись!" })
	for name, c := range map[string]struct {
		target, trigger string
		chain           int
	}{
		"a shout in a fight":        {ids[1], "*You're in a fight next to this person; shout at them. One quick shout, at most eight words.*", 99},
		"the second line of a call": {"phone", "(Still on the same call. They said something back; answer, then maybe wrap it up.)", 1},
		"a shout to oneself":        {"self", "*Shooting and fighting all around. One quick shout, at most eight words.*", 99},
	} {
		t.Run(name, func(t *testing.T) {
			talkClear(t)
			npcRespond(ids[0], c.target, c.trigger, c.chain)
			if l := lastDLines(1); len(l) != 1 || l[0].SpeakerID != ids[0] || l[0].Text != "Ложись!" {
				t.Errorf("spoken: %+v", l)
			}
		})
	}
}
