package main

import (
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func buckBalanceNPC(t *testing.T) string {
	t.Helper()
	key := "buck-balance-" + t.Name()
	base := int64(50)
	npcMu.Lock()
	npcs[key] = &NPC{Key: key, ID: "entity-" + key, Name: "Test sender", CashBase: &base, Spoken: 1}
	byEntity["entity-"+key] = key
	npcMu.Unlock()
	t.Cleanup(func() {
		npcMu.Lock()
		delete(npcs, key)
		delete(byEntity, "entity-"+key)
		npcMu.Unlock()
	})
	return key
}

func TestBuckBalanceRejectsOverspendWithoutSuccessEvent(t *testing.T) {
	id := buckBalanceNPC(t)
	ch := subscribeEvents()
	defer unsubscribeEvents(ch)
	msg, why := npcBucksPlayer(id, 200)
	if msg != "" || !strings.Contains(why, "available $50") {
		t.Fatalf("overspend result: %q %q", msg, why)
	}
	if pocketCash(id) != 50 || npcSnapshot(id).Bucked != 0 {
		t.Fatal("failed transfer changed cash")
	}
	select {
	case e := <-ch:
		t.Fatalf("failed transfer emitted event: %s", e.Type)
	default:
	}
	for _, amount := range []int{0, -20} {
		if _, why := npcBucksPlayer(id, amount); why == "" {
			t.Fatal("invalid amount accepted")
		}
	}
	if _, why := npcBucksPlayer("missing-buck-sender", 10); why == "" {
		t.Fatal("untracked sender accepted")
	}
}

func TestBuckBalanceExactFundsAndIncomingCredit(t *testing.T) {
	id := buckBalanceNPC(t)
	if msg, why := npcBucksPlayer(id, 50); msg == "" || why != "" {
		t.Fatalf("exact balance rejected: %q %q", msg, why)
	}
	if pocketCash(id) != 0 {
		t.Fatal("exact payment did not empty balance")
	}
	if _, why := npcBucksPlayer(id, 1); why == "" {
		t.Fatal("empty balance accepted payment")
	}
	// The existing incoming-payment ledger must replenish spendable cash.
	withNPC(id, func(n *NPC) { n.Bucked += 30 })
	if pocketCash(id) != 30 || debitNPCBuck(id, 30) != "" || pocketCash(id) != 0 {
		t.Fatal("incoming credit was not spendable")
	}
}

func TestBuckBalanceConcurrentDebits(t *testing.T) {
	id := buckBalanceNPC(t)
	var successes atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if debitNPCBuck(id, 20) == "" {
				successes.Add(1)
			}
		}()
	}
	wg.Wait()
	if successes.Load() != 2 || pocketCash(id) != 10 {
		t.Fatalf("concurrent spending: %d successes, $%d left", successes.Load(), pocketCash(id))
	}
}

func TestBuckBalanceAliasesAndRestartPreserveFunds(t *testing.T) {
	id := buckBalanceNPC(t)
	n := npcSnapshot(id)
	// Simulate upgrading a legacy record: retain the currently displayed cached base.
	withNPC(id, func(n *NPC) { n.CashBase = nil })
	cashMu.Lock()
	cashCache[n.ID] = cashEntry{wealth: wealthOf(n, 0), base: 50}
	cashMu.Unlock()
	t.Cleanup(func() { cashMu.Lock(); delete(cashCache, n.ID); cashMu.Unlock() })
	if pocketCash(id) != 50 || pocketCash(n.ID) != 50 {
		t.Fatal("key and entity had different balances")
	}
	if why := debitNPCBuck(n.ID, 20); why != "" {
		t.Fatal(why)
	}
	data, err := json.Marshal(npcSnapshot(id))
	if err != nil {
		t.Fatal(err)
	}
	var restored NPC
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	restored.ID = "respawned-entity"
	npcMu.Lock()
	npcs[id] = &restored
	npcMu.Unlock()
	if restored.CashBase == nil || pocketCash(id) != 30 {
		t.Fatal("restart/respawn refilled or changed cash")
	}
}

func TestBuckBalanceActionsRejectWithoutCompletion(t *testing.T) {
	id := buckBalanceNPC(t)
	n := npcSnapshot(id)
	params := map[string]string{"amount": "200"}
	if result := actionByName("BuckPlayer").run(nil, n, params); result != "" || params["_failed"] == "" {
		t.Fatal("in-person overspend not marked failed")
	}
	pair, a, b := pairKey(id, "player")
	relMu.Lock()
	rels[pair] = &Relation{A: a, B: b, Affinity: 50}
	relMu.Unlock()
	t.Cleanup(func() { relMu.Lock(); delete(rels, pair); relMu.Unlock() })
	params = map[string]string{"amount": "200"}
	result := runPhoneAction(n, "BuckPlayer", params)
	if !strings.Contains(result, "failed") || params["_failed"] == "" {
		t.Fatalf("phone overspend: %q", result)
	}
	// A failed phone transfer must not prevent retry after receiving funds.
	phoneActMu.Lock()
	_, blocked := phoneActLast[actionSig(id, "BuckPlayer", params)]
	phoneActMu.Unlock()
	if blocked || pocketCash(id) != 50 {
		t.Fatal("failure consumed phone retry or cash")
	}
}

func TestBuckBalanceFailedLoanAndRepaymentPreserveDebt(t *testing.T) {
	id := buckBalanceNPC(t)
	n := npcSnapshot(id)
	svMu.Lock()
	oldDebts, oldLoaded := svDebts, svLoaded
	svDebts = map[string]*svDebt{id + "|npc": {Key: id, Name: n.Name, Owes: "npc", Amount: 200}}
	svLoaded = true
	svMu.Unlock()
	t.Cleanup(func() { svMu.Lock(); svDebts, svLoaded = oldDebts, oldLoaded; svMu.Unlock() })
	for _, action := range svActions() {
		if action.Name != "LendMoneyToPlayer" && action.Name != "RepayPlayer" {
			continue
		}
		params := map[string]string{"amount": "200"}
		if result := action.run(nil, n, params); result != "" || params["_failed"] == "" {
			t.Fatalf("%s did not reject insufficient funds", action.Name)
		}
	}
	svMu.Lock()
	debt := svDebts[id+"|npc"].Amount
	_, loanCreated := svDebts[id+"|player"]
	svMu.Unlock()
	if debt != 200 || loanCreated || pocketCash(id) != 50 {
		t.Fatal("failed payment changed loan, debt or cash")
	}
}
