package main

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

const purchaseAskTag = "tag:vnbuy"

// purchaseDeal is an offer with the terms its question shows.
type purchaseDeal struct {
	id       string
	price    int
	building bool
}

var (
	purchaseAskMu sync.Mutex
	purchaseAsks  = map[purchaseDeal]bool{}
)

// purchaseAsk asks whether to buy with the game's choices beside the player, after a notice with the deal's details, and
// waits for the end of them. f is upstream's window for the same offer: its OnDone gets the pick, 0 for Purchase and 1
// for Cancel. It returns false where the game can't show choices, so that the caller opens f. A deal has one question at
// a time, and a pick counts only while the offer is open on the terms shown. Without a pick, and after 20 seconds of
// another question or form on the screen, the offer is open as before the player's yes.
func purchaseAsk(acq WRAcquisition, f *formDef) bool {
	if !gameConnected() || !guiOK() {
		return false
	}
	d := purchaseDeal{acq.ID, acq.AgreedPrice, acq.IncludesProperty}
	purchaseAskMu.Lock()
	asked := purchaseAsks[d]
	purchaseAsks[d] = true
	purchaseAskMu.Unlock()
	if asked {
		return true
	}
	defer func() {
		purchaseAskMu.Lock()
		delete(purchaseAsks, d)
		purchaseAskMu.Unlock()
	}()
	for i := 0; i < 20 && d.open(); i++ {
		if purchaseScreenTaken() || !groupAskMu.TryLock() {
			time.Sleep(time.Second)
			continue
		}
		purchaseAskNotice(acq, f)
		n := groupAsk(purchaseAskTag, fmt.Sprintf("Buy %s for $%s?", acq.BusinessName, commas(d.price)), f.Buttons, d.open)
		groupAskMu.Unlock()
		open := d.open()
		logf("purchase of %s: the question in the game ended with %d (1 buy, 2 cancel, 0 no answer, -1 not shown), still open: %v", acq.BusinessName, n, open)
		if n < 0 && open {
			return false
		}
		if n > 0 && open {
			f.OnDone(n-1, f)
			return true
		}
		break
	}
	d.putBack()
	return true
}

// purchaseAskNotice shows the details of the deal before the question, each time and whatever the notice settings are.
func purchaseAskNotice(acq WRAcquisition, f *formDef) {
	building := "The building is not included: you rent it."
	if acq.IncludesProperty {
		building = "The building is included."
	}
	text := fmt.Sprintf("Seller: %s. %s No money is taken from your balance for now.", strings.Replace(f.val("from"), " (the owner)", "", 1), building)
	sendCmd("UI", UICard, uiText(acq.BusinessName+", $"+commas(acq.AgreedPrice)), uiText(tr(text)), "6", "", "", "")
}

// purchaseScreenTaken reports whether a form, the companion menu or a companion's options are on the screen.
func purchaseScreenTaken() bool {
	nuiMu.Lock()
	options := ctxOptsFor != ""
	nuiMu.Unlock()
	menu := companionMenuUp()
	uiMu.Lock()
	defer uiMu.Unlock()
	return options || menu || menuOpen && cur() == pgForm
}

func (d purchaseDeal) offerLocked() *WRAcquisition {
	if a := wr.Acquisitions[d.id]; a != nil && acqLive(a) && a.AgreedPrice == d.price && a.IncludesProperty == d.building {
		return a
	}
	return nil
}

func (d purchaseDeal) open() bool {
	wrMu.Lock()
	defer wrMu.Unlock()
	return d.offerLocked() != nil
}

// putBack takes the player's yes off the offer, where it is open on these terms, so that the next yes asks again.
// Changed terms ask again as well.
func (d purchaseDeal) putBack() {
	wrMu.Lock()
	if a := d.offerLocked(); a != nil {
		a.PlayerAccepted, a.Status = false, "offered"
		saveWorldLocked()
	}
	wrMu.Unlock()
	purchaseMu.Lock()
	delete(purchaseShown, d.id)
	purchaseMu.Unlock()
}
