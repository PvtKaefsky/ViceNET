package main

// BuckMe takes the money from the player for real, and an AcceptBuck the model gives without an
// amount takes it from what the player said ("buck her 10000", "$10k", "5 grand").
//   - The plugin's PAY <dollars> takes the money itself (the game's inventory functions, as vise-menu reads and sets
//     it): from the Bank first, then the Wallet. All of it or nothing: without enough money nobody gets paid.
//   - The same amount to the same person within 90 s counts once (a /buck followed by the model's AcceptBuck).
//     A /buck typed again is a new payment.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	moneyRe = regexp.MustCompile(`(?i)\$?\s*(\d{1,3}(?:,\d{3})+|\d+(?:\.\d+)?)\s*(k\b|grand\b|thousand\b|m\b|mil\b|million\b|dollars?\b|bucks\b)?`)
	// a bare number is money only right after a word for paying: "buck her 10000", not "meet me at 400 Ocean Drive"
	payWordRe = regexp.MustCompile(`(?i)\b(buck(ed|ing)?|send(ing)?|sent|pay(ing)?|paid|giv(e|ing)|gave|transferr?(ed|ing)?|tip(ped)?|here(['’]?s)?)\W+(?:[a-z'’]+\W+){0,3}$`)
)

// amountSaid: the first sum of money in a line (0: none).
func amountSaid(line string) int {
	line = ruMoney(line)
	for _, m := range moneyRe.FindAllStringSubmatchIndex(line, -1) {
		unit := ""
		if m[4] >= 0 {
			unit = strings.ToLower(line[m[4]:m[5]])
		}
		dollar := strings.Contains(line[m[0]:m[2]], "$")
		v, err := strconv.ParseFloat(strings.ReplaceAll(line[m[2]:m[3]], ",", ""), 64)
		if err != nil || v <= 0 || unit == "m" && !dollar { // "5 m away"
			continue
		}
		switch unit {
		case "k", "grand", "thousand":
			v *= 1000
		case "m", "mil", "million":
			v *= 1000000
		}
		if unit == "" && !dollar && (v < 20 || !paidBefore(line[:m[2]])) {
			continue
		}
		if v > 100000000 {
			continue
		}
		return int(v)
	}
	return 0
}

// amountParam: the amount the model gave ("500", "$10k", "15 dollars"). 0: none given; below 0: not a payment.
func amountParam(s string) int {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(strings.TrimLeft(s, "$ "), "-") {
		return -1
	}
	return amountSaid("$" + strings.TrimLeft(s, "$ "))
}

// lastPlayerAmount: the sum in the player's latest line to this person (0: none).
func lastPlayerAmount(n NPC) int {
	for i := len(n.History) - 1; i >= 0 && i >= len(n.History)-6; i-- {
		if sp := n.History[i].Speaker; sp == playerName() || sp == "player" {
			return amountSaid(n.History[i].Text)
		}
	}
	return 0
}

var (
	paidMu   sync.Mutex
	paidLast = map[string]struct {
		amt int
		at  time.Time
	}{}
)

// payOnce: false when this same amount was already sent to this person in the last 90 s.
func payOnce(npcID string, amount int) bool {
	paidMu.Lock()
	defer paidMu.Unlock()
	if l, ok := paidLast[npcID]; ok && l.amt == amount && time.Since(l.at) < 90*time.Second {
		return false
	}
	paidLast[npcID] = struct {
		amt int
		at  time.Time
	}{amount, time.Now()}
	return true
}

// unpay: that payment didn't happen, so the same amount may be sent again.
func unpay(npcID string) {
	paidMu.Lock()
	delete(paidLast, npcID)
	paidMu.Unlock()
}

// What became of a payment: payDone (the game took the money), payLedger (this game build's money can't be changed:
// BuckMe stays a ledger), payShort (they have less than that) or payFailed (the game didn't take it, or it closed first).
const (
	payDone = iota
	payLedger
	payShort
	payFailed
)

// takeFromPlayer takes the amount from the player and waits for the game's answer. A paused game doesn't answer, so the
// order goes out once it's played again; once it's out, only the answer counts. It's never sent twice.
var takeFromPlayer = func(amount int) int {
	for !gameActive() {
		if !isConnected() {
			return payFailed
		}
		time.Sleep(200 * time.Millisecond)
	}
	req, ch := newReq()
	noteOwnMoney() // (2.2.9) not a purchase of the player's
	sendCmd("PAY", req, strconv.Itoa(amount))
	return awaitPay(ch, 30*time.Second, 200*time.Millisecond, gameActive, func() bool {
		worldMu.RLock()
		defer worldMu.RUnlock()
		return connected
	})
}

// awaitPay waits for the answer while the game is there: up to `most` of playing time, paused time not counted.
func awaitPay(ch chan []byte, most, step time.Duration, playing, up func() bool) int {
	for most > 0 {
		select {
		case b := <-ch:
			return payAnswer(b)
		case <-time.After(step):
		}
		if !up() {
			select {
			case b := <-ch: // it came just before the game closed
				return payAnswer(b)
			default:
				return payFailed
			}
		}
		if playing() {
			most -= step
		}
	}
	return payFailed
}

// payAnswer: the plugin's "ok": 1 taken, 0 not enough, -1 not on this game build, anything else not taken.
func payAnswer(b []byte) int {
	var r struct {
		OK *int `json:"ok"`
	}
	if json.Unmarshal(b, &r) == nil && r.OK != nil {
		switch *r.OK {
		case 1:
			return payDone
		case 0:
			return payShort
		case -1:
			return payLedger
		}
	}
	return payFailed
}

// buckRefused: what the NPC remembers of a payment that didn't happen.
func buckRefused(npcID string, amount int, why string) {
	addMemory(npcID, fmt.Sprintf("%s tried to send you $%d on BuckMe, but it didn't go through: %s. You got nothing.", playerName(), amount, why))
}

// An action the model wrote into the spoken line instead of on its own "ACTION:" line ("...no story.
// AcceptBuck PARAMS: {"amount": 5000}"): a known action name followed by PARAMS and a JSON object.
// Returned as actionLineRe's match indexes (whole, name, params).
var inlineActionRe = regexp.MustCompile(`(?i)(?:\bACTION\s*:\s*)?\b([A-Z][A-Za-z_]+)\s+PARAMS\s*:\s*(\{[^{}]*\})`)

func inlineAction(reply string) []int {
	for _, m := range inlineActionRe.FindAllStringSubmatchIndex(reply, -1) {
		if actionByName(reply[m[2]:m[3]]) != nil {
			return m
		}
	}
	return nil
}
