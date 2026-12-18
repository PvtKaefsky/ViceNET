package main

import (
	"strings"
	"testing"
	"time"
)

func TestAmountSaid(t *testing.T) {
	for line, want := range map[string]int{
		"Here baby girl, for you to get yaself smt nice *I pick my phone and buck her 10000*": 10000,
		"sent you $2,500":            2500,
		"here's 10k":                 10000,
		"take 5 grand":               5000,
		"$15 for the cab":            15,
		"give me 2 minutes":          0,
		"nothing about money here":   0,
		"I'll buck you 1.5k tonight": 1500,
	} {
		if got := amountSaid(line); got != want {
			t.Errorf("%q: got %d, want %d", line, got, want)
		}
	}
	if !payOnce("x", 100) || payOnce("x", 100) || !payOnce("x", 200) {
		t.Error("payOnce: the same sum within 90 s should count once")
	}
}

func TestInlineAction(t *testing.T) {
	sp, a, p := splitAction(`*catches his wrist* Mm, you keep payin' by touch. I'm showin' up with twenty-five grand an' no story. AcceptBuck PARAMS: {"amount": 5000}`)
	if a != "AcceptBuck" || p["amount"] != "5000" || strings.Contains(sp, "PARAMS") || strings.Contains(sp, "AcceptBuck") {
		t.Errorf("got %q %q %v", sp, a, p)
	}
	if _, a, _ := splitAction(`I said Hello PARAMS: {"x": 1} to him`); a != "" {
		t.Errorf("an unknown name is not an action: %q", a)
	}
}

func TestPayWithoutEnoughMoney(t *testing.T) {
	for s, want := range map[string]int{`{"t":"pay","req":"r1","ok":0}`: payShort, `{"ok":1}`: payDone, `{"ok":-1}`: payLedger, `{"ok":-2}`: payFailed, `{}`: payFailed} {
		if got := payAnswer([]byte(s)); got != want {
			t.Errorf("%s: got %d, want %d", s, got, want)
		}
	}
	old := takeFromPlayer
	defer func() { takeFromPlayer = old }()
	id := "poor-test"
	npcMu.Lock()
	npcs[id] = &NPC{Key: id, Name: "Ana"}
	npcMu.Unlock()
	defer func() { npcMu.Lock(); delete(npcs, id); npcMu.Unlock() }()
	takeFromPlayer = func(int) int { return payFailed }
	if buck(id, 10000) == "" || npcSnapshot(id).Bucked != 0 {
		t.Error("nothing should reach them when the game never took the money")
	}
	takeFromPlayer = func(int) int { return payShort }
	if buck(id, 10000) == "" || npcSnapshot(id).Bucked != 0 {
		t.Error("nothing should reach them when the player can't pay")
	}
	if line, ok := parseCommand(id, "/buck 10000"); !ok || line != "" {
		t.Errorf("they shouldn't be told about money that wasn't sent: %q", line)
	}
	takeFromPlayer = func(int) int { return payDone }
	if buck(id, 10000) != "" || npcSnapshot(id).Bucked != 10000 {
		t.Error("the same amount should go through once the player has it")
	}
}

func TestBuckAmounts(t *testing.T) {
	for line, want := range map[string]int{
		"meet me at 400 Ocean Drive, I got you": 0, "I'm 25 and broke": 0, "I was born in 1995": 0, "I'm 5 m away": 0,
		"I'll give you a ride to 400 Ocean Drive": 0, "here's 500": 500, "sending you 300 now": 300, "15 dollars for the cab": 15, "$2m": 2000000,
	} {
		if got := amountSaid(line); got != want {
			t.Errorf("%q: got %d, want %d", line, got, want)
		}
	}
	for s, want := range map[string]int{"500": 500, "5": 5, "$10k": 10000, "10,000": 10000, "5000.00": 5000, "15 dollars": 15, "": 0, "-500": -1, "$-500": -1} {
		if got := amountParam(s); got != want {
			t.Errorf("param %q: got %d, want %d", s, got, want)
		}
	}
	n := NPC{Name: "Ana", History: []Line{{Speaker: playerName(), Text: "here, take $50"}, {Speaker: "Bruno", Text: "he owes me $9000"}}}
	if got := lastPlayerAmount(n); got != 50 {
		t.Errorf("someone else's sum: got %d, want 50", got)
	}
}

func TestBuckTypedTwice(t *testing.T) {
	old := takeFromPlayer
	defer func() { takeFromPlayer = old }()
	paid := 0
	takeFromPlayer = func(a int) int { paid += a; return payDone }
	id := "twice-test"
	npcMu.Lock()
	npcs[id] = &NPC{Key: id, Name: "Ana"}
	npcMu.Unlock()
	defer func() { npcMu.Lock(); delete(npcs, id); npcMu.Unlock() }()
	parseCommand(id, "/buck 500")
	buck(id, 500) // the NPC's AcceptBuck for it
	if paid != 500 {
		t.Errorf("a /buck and its AcceptBuck: paid %d, want 500", paid)
	}
	parseCommand(id, "/buck 500")
	if paid != 1000 || npcSnapshot(id).Bucked != 1000 {
		t.Errorf("typed twice: paid %d, ledger %d, want 1000", paid, npcSnapshot(id).Bucked)
	}
}

func TestAwaitPay(t *testing.T) {
	yes, no, ms := func() bool { return true }, func() bool { return false }, time.Millisecond
	ch := make(chan []byte, 1)
	if got := awaitPay(ch, 5*ms, ms, yes, yes); got != payFailed {
		t.Errorf("no answer: got %d", got)
	}
	if got := awaitPay(ch, time.Hour, ms, no, no); got != payFailed {
		t.Errorf("closed while paused: got %d", got)
	}
	go func() { time.Sleep(40 * ms); ch <- []byte(`{"ok":1}`) }()
	if got := awaitPay(ch, 5*ms, ms, no, yes); got != payDone {
		t.Errorf("answered after a long pause: got %d", got)
	}
	ch <- []byte(`{"ok":0}`)
	if got := awaitPay(ch, time.Hour, ms, yes, no); got != payShort {
		t.Errorf("answered just before it closed: got %d", got)
	}
}
