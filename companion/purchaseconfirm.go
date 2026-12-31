package main

// (2.4.2) Buying a business is confirmed on screen. Whenever a price is named for a business (the owner's or the
// manager's offer, said or by OfferBusinessForSale), and again when the player says yes or that they have the money,
// a pop-up shows the deal: the business, who it's bought from (the owner, and the manager who offered it), whether
// the building goes with it, and the price, with Purchase and Cancel. Purchase makes it the player's at once; Cancel
// (or Esc) turns the offer down. For now no money leaves the player's balance: the price is noted on the
// business's books.

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"
)

var (
	purchaseMu    sync.Mutex
	purchaseShown = map[string]int{} // acquisition -> the price its pop-up showed (shown once per price)
)

// purchasePopup: the deal's pop-up (once per offer and price; again when asked after a yes). by: who offered it.
func purchasePopup(acqID string, by NPC) {
	go func() {
		time.Sleep(1500 * time.Millisecond) // after their line
		worldEnsure()
		wrMu.Lock()
		a := wr.Acquisitions[acqID]
		if a == nil || !acqLive(a) {
			wrMu.Unlock()
			return
		}
		acq := *a
		_, b := businessByIDLocked(a.BusinessID)
		p := canonicalPropertyLocked(a.PropertyID)
		seller := ownerNameLocked(a.SellerID)
		buildingOwner := ""
		if p != nil {
			buildingOwner = ownerNameLocked(p.OwnerID)
		}
		wrMu.Unlock()
		if b == nil {
			return
		}
		purchaseMu.Lock()
		if purchaseShown[acqID] == acq.AgreedPrice && !acq.PlayerAccepted {
			purchaseMu.Unlock()
			return
		}
		purchaseShown[acqID] = acq.AgreedPrice
		purchaseMu.Unlock()
		from := seller + " (the owner)"
		if by.VNID != "" && !sameVN(acq.SellerID, by.VNID) {
			from += ", offered by " + by.Name + " (" + map[bool]string{true: "the manager", false: "for the owner"}[acq.AuthorizedBy != "owner"] + ")"
		}
		building := "No: it stays " + firstNonEmpty(buildingOwner, "its owner") + "'s (you rent)"
		if acq.IncludesProperty {
			building = "Yes"
		}
		f := &formDef{Title: "Buy " + acq.BusinessName + "?", Buttons: []string{"Purchase", "Cancel"},
			Fields: []formField{
				{Key: "biz", Label: "Business", Kind: "info", Value: acq.BusinessName},
				{Key: "from", Label: "Bought from", Kind: "info", Value: from},
				{Key: "bld", Label: "With the building", Kind: "info", Value: building},
				{Key: "price", Label: "Price", Kind: "info", Value: "$" + commas(acq.AgreedPrice)},
				{Key: "note", Label: "Payment", Kind: "info", Value: "No money is taken from your balance for now"},
			},
			OnDone: func(btn int, _ *formDef) {
				if btn != 0 {
					purchaseCancelled(acqID)
					return
				}
				if err := purchaseConfirmed(acqID); err != nil {
					uiToast("Business purchase: " + err.Error())
				}
			}}
		for i := 0; i < 20 && !purchaseAsk(acq, f) && !openForm(f); i++ { // another pop-up is open: after it
			time.Sleep(time.Second)
		}
	}()
}

func sameVN(actorID, vn string) bool {
	wrMu.Lock()
	defer wrMu.Unlock()
	return sameVNLocked(actorID, vn)
}

func purchaseCancelled(id string) {
	wrMu.Lock()
	a := wr.Acquisitions[id]
	if a == nil || !acqLive(a) {
		wrMu.Unlock()
		return
	}
	a.Status, a.Why, a.PlayerAccepted = "declined", "the player cancelled the purchase", false
	bid, name := a.BusinessID, a.BusinessName
	saveWorldLocked()
	wrMu.Unlock()
	purchaseMu.Lock()
	delete(purchaseShown, id)
	purchaseMu.Unlock()
	worldEvent("business.sale_declined", map[string]any{"businessId": bid, "acquisitionId": id, "by": "player"}, playerName()+" decided not to buy "+name)
	uiToast("Purchase cancelled: " + name)
}

// purchaseConfirmed: Purchase on the pop-up: the same checks as a sale, then the business is the player's (the
// price on the books; nothing taken from the balance for now).
func purchaseConfirmed(id string) error {
	worldEnsure()
	wrMu.Lock()
	a := wr.Acquisitions[id]
	if a == nil {
		wrMu.Unlock()
		return errors.New("the offer is gone")
	}
	if a.Status == "completed" {
		wrMu.Unlock()
		return nil
	}
	p, b := businessByIDLocked(a.BusinessID)
	switch {
	case !acqLive(a) && a.Status != "paying":
		wrMu.Unlock()
		return errors.New("the offer isn't open any more")
	case b == nil:
		wrMu.Unlock()
		return errors.New("the business is gone from the registry")
	case b.OwnerID != a.SellerID || !actorAliveLocked(a.SellerID):
		a.Status, a.Why = "failed", "the owner changed"
		saveWorldLocked()
		wrMu.Unlock()
		return errors.New("the business changed hands since the offer")
	case a.IncludesProperty && (p.OwnerID != a.SellerID || propertyOwnerOverriddenLocked(p.ID) != ""):
		a.Status, a.Why = "failed", "the seller can no longer sell the building"
		saveWorldLocked()
		wrMu.Unlock()
		return errors.New("the seller can no longer sell the building")
	case propertyBizOverriddenLocked(p.ID):
		wrMu.Unlock()
		return errors.New("another mod controls " + b.Name + "'s records")
	}
	recip, recipName := a.NegotiatorVN, ""
	if v, ok := actorViewLocked(a.SellerID); ok {
		recipName = v.Name
		if v.VN != "" {
			recip = v.VN
		}
	}
	a.PlayerAccepted, a.Status, a.OnScreen = true, "paying", true
	if a.GameDate == "" {
		a.GameDate = gameDateWords()
	}
	a.Transaction = &QuestTransaction{ID: "tx-" + id + "-payment", QuestID: id, ObjectiveID: "payment", Kind: "money", SenderID: "player",
		SenderName: playerName(), RecipientID: recip, RecipName: recipName, Amount: a.AgreedPrice, Currency: "USD",
		Reason: "buying " + a.BusinessName + " (confirmed on screen)", Status: "ledger", At: time.Now()}
	name, price := a.BusinessName, a.AgreedPrice
	saveWorldLocked()
	wrMu.Unlock()
	docWrite("world", fmt.Sprintf("%s confirmed buying %s for $%s on screen", playerName(), name, commas(price)))
	if w := currentWorld(); w != nil && w.Player.Interior != 0 && !w.Player.Veh { // (2.4.2) bought standing in it: its floor
		wrMu.Lock()
		pp := wr.Props[p.ID]
		near := pp != nil && math.Hypot(pp.X-w.Player.X, pp.Y-w.Player.Y) < 40 && (pp.InteriorID == 0 || pp.InteriorID == w.Player.Interior)
		wrMu.Unlock()
		if near {
			learnPlaceZ(p.ID, w.Player.Z)
		}
	}
	_, err := finalizeBusinessAcquisition(id)
	return err
}

// ---------------------------------------------------------------- (2.4.2) everyone there knows it's sold

type recentPurchase struct {
	biz, seller, negotiatorKey, sellerKey string
	price                                 int
	x, y                                  float64
	building                              bool
	at                                    time.Time
}

var (
	recentBuysMu sync.Mutex
	recentBuys   []recentPurchase
)

// notePurchaseDone: a finished purchase, for the people there (the next 30 minutes) and the one who sold it.
func notePurchaseDone(a WRAcquisition, b WRBusinessRef, p WRProperty, seller string) {
	r := recentPurchase{biz: b.Name, seller: seller, price: a.AgreedPrice, x: p.X, y: p.Y, building: a.IncludesProperty, at: time.Now()}
	if n, ok := personaByID(a.NegotiatorVN); ok {
		r.negotiatorKey = n.Key
		if !sameVN(a.SellerID, a.NegotiatorVN) {
			addMemory(n.Key, fmt.Sprintf("You handled the sale of %s to %s for $%s: it's %s's now, and you work for %s.", b.Name, playerName(), commas(a.AgreedPrice), playerName(), playerName()))
		}
	}
	if v, ok := actorView(a.PrevOwnerID); ok && v.VN != "" {
		if n, ok := personaByID(v.VN); ok {
			r.sellerKey = n.Key
		}
	}
	recentBuysMu.Lock()
	recentBuys = append(recentBuys, r)
	if len(recentBuys) > 20 {
		recentBuys = recentBuys[len(recentBuys)-20:]
	}
	recentBuysMu.Unlock()
}

// recentPurchaseNote: someone there when the player bought the place (within 200 ft of it), or who sold it.
func recentPurchaseNote(n NPC) []string {
	recentBuysMu.Lock()
	l := append([]recentPurchase(nil), recentBuys...)
	recentBuysMu.Unlock()
	if len(l) == 0 || n.Key == "" {
		return nil
	}
	s := currentWorld()
	var out []string
	for i := len(l) - 1; i >= 0; i-- {
		r := l[i]
		if time.Since(r.at) > 30*time.Minute {
			continue
		}
		here := n.Key == r.negotiatorKey || n.Key == r.sellerKey
		if !here && s != nil {
			if p, ok := s.ped(n.ID); ok && math.Hypot(p.X-r.x, p.Y-r.y) <= 60 {
				here = true
			}
		}
		if !here {
			continue
		}
		what := r.biz + " (the business)"
		if r.building {
			what = r.biz + " and its building"
		}
		line := fmt.Sprintf("[JUST SOLD] %s just bought %s from %s for $%s, %s ago. It's done: it's %s's now (nothing is owed: no money, papers, wire or keys to wait for).",
			playerName(), what, firstNonEmpty(r.seller, "its owner"), commas(r.price), humanSince(r.at), playerName())
		switch {
		case n.Key == r.sellerKey:
			line += " You sold it to them."
		case n.Key == r.negotiatorKey:
			line += " You handled the sale; " + playerName() + " is your boss now."
		default:
			line += " You saw it happen here."
		}
		out = append(out, line)
		break
	}
	return out
}

func humanSince(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "moments"
	case d < 2*time.Minute:
		return "a minute"
	default:
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	}
}
