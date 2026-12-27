package main

// (2.2.71) An answer to the player that's slow to start is asked for a second time in parallel, and whichever answer
// starts first is the one used. A call to the model usually starts answering within 2-4 s; now and then the same
// call sits for 15 s or more (Hana's answer took 15.8 s at 5 tokens a second, then a guardrail asked again: 24 s in
// all). After DialogueHedgeS seconds with no words yet, the same request goes out once more (a provider like
// OpenRouter usually sends it down another route), and the first to produce the line wins; the other is left to
// finish on its own and ignored. Only for lines answering what the player just said; nothing else is doubled.

import (
	"sync"
	"time"
)

func chatStreamHedged(role string, msgs []Msg, who string, after time.Duration, onDelta func(sofar string)) (string, error) {
	if after <= 0 {
		return chatStream(role, msgs, who, onDelta)
	}
	type res struct {
		text string
		err  error
		n    int
	}
	var mu sync.Mutex
	winner := 0 // the stream whose words are used (0: none has spoken yet)
	started := make(chan struct{}, 2)
	done := make(chan res, 2)
	run := func(n int) {
		t, e := chatStream(role, msgs, who, func(sofar string) {
			mu.Lock()
			if winner == 0 {
				winner = n
				started <- struct{}{}
			}
			mine := winner == n
			mu.Unlock()
			if mine {
				onDelta(sofar)
			}
		})
		done <- res{t, e, n}
	}
	go run(1)
	select {
	case <-started: // words came in time: no second request
		for r := range done {
			if r.n == 1 {
				return r.text, r.err
			}
		}
	case r := <-done: // finished (or failed) before the hedge time
		return r.text, r.err
	case <-time.After(after):
		docWrite("turn", who+": no words after "+after.String()+": the same request goes out again, the first to answer is used")
		go run(2)
	}
	var first *res
	for i := 0; i < 2; i++ {
		r := <-done
		mu.Lock()
		w := winner
		mu.Unlock()
		if r.err == nil && (w == 0 || w == r.n) {
			if w == 0 { // finished without streaming: this one wins
				mu.Lock()
				winner = r.n
				mu.Unlock()
			}
			return r.text, nil
		}
		if first == nil {
			rr := r
			first = &rr
		}
		if r.err == nil && w != r.n { // the loser finished first: wait for the winner
			continue
		}
	}
	if first != nil {
		return first.text, first.err
	}
	return "", nil
}
