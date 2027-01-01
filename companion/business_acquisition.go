package main

// (2.3.6) Buying a business in conversation. The owner (or a manager allowed to) names a price with
// OfferBusinessForSale; the player says yes in their own words; SellBusiness closes it through the quest money
// system (moneyTxn: one recorded transaction, the player paying, the seller paid, never twice); and once the payment
// is verified the business is the player's (the building too only when that was part of the deal and the seller
// owned it). The records it changes are the World Registry's (the business in its property) and Sever's books: no
// second registry, no second money system, no AI call. A crash after the payment and before the change finishes it
// on the next start without charging again.

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// WRAcquisition: one sale of a business to the player, from the offer to the finished purchase.
type WRAcquisition struct {
	ID               string            `json:"acquisitionId"`
	BusinessID       string            `json:"businessId"`
	BusinessName     string            `json:"businessName"`
	PropertyID       string            `json:"propertyId"`
	SellerID         string            `json:"sellerId"`     // the business's owner: the one who's paid
	NegotiatorVN     string            `json:"negotiatorId"` // who offered it (the owner or the manager)
	AuthorizedBy     string            `json:"authorizedBy"` // owner | manager_mandate | owner_approved
	OperatorID       string            `json:"operatorId"`   // "player"
	ManagerID        string            `json:"managerId,omitempty"`
	BuildingOwnerID  string            `json:"buildingOwnerId,omitempty"`
	AgreedPrice      int               `json:"agreedPrice"`
	IncludesProperty bool              `json:"includesProperty"`
	Status           string            `json:"status"` // offered, accepted, paying, completed, declined, expired, failed
	PlayerAccepted   bool              `json:"playerAccepted"`
	OfferedAt        string            `json:"offeredAt"`
	AgreedUntil      string            `json:"agreedUntil"`
	Transaction      *QuestTransaction `json:"transaction,omitempty"`
	PaymentStatus    string            `json:"paymentStatus,omitempty"` // native (the game took the cash) | ledger (this build can't move money)
	GameDate         string            `json:"gameDate,omitempty"`
	CompletedAt      string            `json:"completedAt,omitempty"`
	PrevOwnerID      string            `json:"previousOwnerId,omitempty"`
	QuestID          string            `json:"questId,omitempty"` // when an IntelEngine purchase job closed it
	Why              string            `json:"why,omitempty"`
	EnterpriseDone   bool              `json:"enterpriseRecorded,omitempty"`
	Notified         bool              `json:"notified,omitempty"`
	OnScreen         bool              `json:"confirmedOnScreen,omitempty"` // (2.4.2) confirmed on the purchase pop-up (no money taken for now)
}

const saleOfferLife = 24 * time.Hour

func acqLive(a *WRAcquisition) bool {
	if a == nil || (a.Status != "offered" && a.Status != "accepted") {
		return false
	}
	t, err := time.Parse(time.RFC3339, a.AgreedUntil)
	return err != nil || time.Now().Before(t)
}

// openSaleLocked: the business's offer that's still open, if any.
func openSaleLocked(bid string) *WRAcquisition {
	ids := make([]string, 0, len(wr.Acquisitions))
	for id := range wr.Acquisitions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if a := wr.Acquisitions[id]; a.BusinessID == bid && acqLive(a) {
			return a
		}
	}
	return nil
}

// businessValue: what the business is fairly worth (and with the building), deterministic.
func businessValue(b WRBusinessRef, p WRProperty, withProperty bool) int {
	v := askingPrice(p) * (30 + int(seeded(chainSeed()+b.ID, "bizvalue")%25)) / 100 / 1000 * 1000
	if v < 15000 {
		v = 15000
	}
	if withProperty {
		v += askingPrice(p)
	}
	return v
}

// reconcileAcqs: on load, a payment left half-done (the game or ViceNet closed in the middle) is uncertain: never
// paid again on its own.
func reconcileAcqs(st *worldStore) {
	for _, a := range st.Acquisitions {
		if a.Transaction != nil && a.Transaction.Status == "pending" {
			a.Transaction.Status = "uncertain"
		}
	}
}

// acqTxn / putAcqTxn: the quest transaction store for an acquisition (moneyTxn's records: putTxn and questTxn
// send IDs starting "acq-" here).
func acqTxn(id string) (QuestTransaction, bool) {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	if a := wr.Acquisitions[id]; a != nil && a.Transaction != nil {
		return *a.Transaction, true
	}
	return QuestTransaction{}, false
}

func putAcqTxn(t QuestTransaction) {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	if a := wr.Acquisitions[t.QuestID]; a != nil {
		c := t
		a.Transaction = &c
		saveWorldLocked()
	}
}

func isAcqID(id string) bool { return strings.HasPrefix(id, "acq-") }

// ---------------------------------------------------------------- the offer

// offerBusinessForSale: the seller side's offer (n is the business's owner or its manager), checked against the
// registry: who they are to the business, whether they may sell it (and the building), and a sane price.
func offerBusinessForSale(n NPC, price int, includesProperty bool) (*WRAcquisition, error) {
	b, p, role, ok := bizRoleOf(n)
	if !ok {
		return nil, errors.New(n.Name + " doesn't own or manage a business")
	}
	if b.OwnerID == "player" {
		return nil, errors.New(b.Name + " is already " + playerName() + "'s")
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	if propertyBizOverriddenLocked(p.ID) {
		return nil, errors.New("another mod controls " + b.Name + "'s records")
	}
	if !actorAliveLocked(b.OwnerID) {
		return nil, errors.New("the owner of " + b.Name + " is dead")
	}
	if includesProperty {
		if p.OwnerID != b.OwnerID {
			bw := ownerWordsLocked(p)
			return nil, fmt.Errorf("the building belongs to %s, not to the business: only the business can be sold", bw)
		}
		if m := propertyOwnerOverriddenLocked(p.ID); m != "" {
			return nil, errors.New("the building's ownership is controlled by " + m)
		}
	}
	value := businessValue(b, p, includesProperty)
	if price <= 0 {
		return nil, errors.New("no price named")
	}
	// (2.5.2) whatever price they named stands: no "not a believable price", no owner refusing a manager's price.
	// Once it comes to a price, the purchase pop-up comes up (the player decides there)
	_ = value
	auth := "owner"
	if role == "manager" {
		auth = "owner_approved"
		if b.ManagerCanSell {
			auth = "manager_mandate"
		}
	}
	if a := openSaleLocked(b.ID); a != nil { // the same deal again: the one offer, its price now
		if a.AgreedPrice != price || a.IncludesProperty != includesProperty {
			a.AgreedPrice, a.IncludesProperty, a.PlayerAccepted, a.Status = price, includesProperty, false, "offered"
			a.AgreedUntil = time.Now().Add(saleOfferLife).Format(time.RFC3339)
			saveWorldLocked()
		}
		c := *a
		return &c, nil
	}
	wr.Next++
	a := &WRAcquisition{ID: fmt.Sprintf("acq-%05d", wr.Next), BusinessID: b.ID, BusinessName: b.Name, PropertyID: p.ID, SellerID: b.OwnerID,
		NegotiatorVN: n.VNID, AuthorizedBy: auth, OperatorID: "player", ManagerID: b.ManagerID, BuildingOwnerID: p.OwnerID,
		AgreedPrice: price, IncludesProperty: includesProperty, Status: "offered", OfferedAt: bizNow(),
		AgreedUntil: time.Now().Add(saleOfferLife).Format(time.RFC3339)}
	wr.Acquisitions[a.ID] = a
	saveWorldLocked()
	c := *a
	go worldEvent("business.sale_offered", map[string]any{"businessId": b.ID, "propertyId": p.ID, "acquisitionId": a.ID, "sellerId": b.OwnerID,
		"negotiatorId": n.VNID, "price": price, "includesProperty": includesProperty, "authorizedBy": auth},
		fmt.Sprintf("%s offered %s %s for $%s", n.Name, playerName(), b.Name, commas(price)))
	return &c, nil
}

// declineBusinessOffer: the open offer is off (nothing changes hands).
func declineBusinessOffer(n NPC, why string) error {
	b, _, _, ok := bizRoleOf(n)
	if !ok {
		return errors.New(n.Name + " doesn't own or manage a business")
	}
	wrMu.Lock()
	a := openSaleLocked(b.ID)
	if a == nil {
		wrMu.Unlock()
		return errors.New("no offer is open")
	}
	a.Status, a.Why = "declined", why
	saveWorldLocked()
	id := a.ID
	wrMu.Unlock()
	worldEvent("business.sale_declined", map[string]any{"businessId": b.ID, "acquisitionId": id, "by": n.VNID, "why": why}, n.Name+": the sale of "+b.Name+" is off")
	return nil
}

// a yes: a deal phrase anywhere, or a plain yes word opening the line ("I'm not sure" is no yes)
var bizAcceptRe = regexp.MustCompile(`(?i)\b(it'?s a deal|you('ve| have) got (yourself )?a deal|deal\W*$|i'?ll take it|i'?ll buy it|we have a deal|i accept|let'?s do (it|this))\b|^\W*(deal|yes|yeah|yep|sure|ok(ay)?|agreed|sold|sounds good|alright)\b`)
var bizRefuseRe = regexp.MustCompile(`(?i)\b(no deal|not a deal|no thanks|no thank you|too (much|high|steep|expensive|rich)|i'?ll pass|forget it|not interested|no way|can'?t afford|not for that)\b|^\W*(no|nah|nope|pass)\b`)

// bizOfferHeard: the player's line to someone with an open offer: a plain yes (with no other price in it) is the
// player's acceptance; a plain no turns it down. Returns true when it settled something.
func bizOfferHeard(target, heard string) bool {
	if target == "" || target == "player" || strings.TrimSpace(heard) == "" || !C().WorldRegistry {
		return false
	}
	n := npcSnapshot(target)
	b, _, _, ok := bizRoleOf(n)
	if !ok {
		return false
	}
	wrMu.Lock()
	a := openSaleLocked(b.ID)
	if a == nil || a.PlayerAccepted {
		wrMu.Unlock()
		return false
	}
	h := strings.ReplaceAll(heard, "’", "'")
	switch {
	case bizRefuseRe.MatchString(h):
		a.Status, a.Why = "declined", "the player said no"
		saveWorldLocked()
		id := a.ID
		wrMu.Unlock()
		worldEvent("business.sale_declined", map[string]any{"businessId": b.ID, "acquisitionId": id, "by": "player"}, playerName()+" turned down "+b.Name)
		return true
	case bizAcceptRe.MatchString(h) || bizPayRe.MatchString(h):
		if amt := priceSaid(h); amt > 0 && amt < a.AgreedPrice { // less than asked: a counter-offer, not a yes
			wrMu.Unlock()
			return false
		}
		a.PlayerAccepted, a.Status = true, "accepted"
		saveWorldLocked()
		price, name, acqID := a.AgreedPrice, b.Name, a.ID
		wrMu.Unlock()
		docWrite("world", fmt.Sprintf("%s accepted %s's offer: %s for $%s", playerName(), n.Name, name, commas(price)))
		// (2.4.2) a yes, or the money: the purchase pop-up (Purchase / Cancel) closes it
		purchasePopup(acqID, n)
		return true
	}
	// already accepted: handing over the money brings the pop-up back
	if a.PlayerAccepted && a.Status == "accepted" && bizPayRe.MatchString(h) {
		id := a.ID
		wrMu.Unlock()
		purchasePopup(id, n)
		return true
	}
	wrMu.Unlock()
	return false
}

// bizPayRe: the player paying ("here's the money", "take the cash", "I have the money right here", "hand over the
// ownership", "*gives him the bag*").
var bizPayRe = regexp.MustCompile(`(?i)\b(here('s| is)? (the|your) (money|cash|payment)|here you go|take (the|this|your) (money|cash|bag)|(i|we) (have|got) (the|your)? ?(money|cash|\$?[\d.,]+ ?(k|m|million|grand)?)( in cash)? (right )?here|in cash right here|pay(ing)? you( now)?|hand(s|ing)? (it|the (bag|money|cash)) (over|to)|gives? (him|her|them) the (money|cash|bag)|wire (it|the money)|send(ing)? (you )?the money|(shows?|showing|puts?|putting|lays?|laying|places?|placing|sets?|setting|counts?|counting|slides?|sliding) (out )?(him|her|them|you)? ?(the|my|our)? ?(cash|money|bag|stack|stacks|briefcase)|i have the (full )?(cash|money|amount)|(cash|money) (is )?(right )?here)\b`)

// ---------------------------------------------------------------- the sale

// sellBusiness: checks everything before any money moves, then pays through moneyTxn (in the background: the
// game answers the payment) and finalizes. Returns why not, when it can't go ahead.
func sellBusiness(n NPC) error {
	b, p, _, ok := bizRoleOf(n)
	if !ok {
		return errors.New(n.Name + " doesn't own or manage a business")
	}
	wrMu.Lock()
	a := openSaleLocked(b.ID)
	switch {
	case a == nil:
		wrMu.Unlock()
		return errors.New("no offer is open (make one first)")
	case !a.PlayerAccepted:
		wrMu.Unlock()
		return errors.New(playerName() + " hasn't accepted the offer")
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
	case a.Transaction != nil && a.Transaction.Status == "uncertain":
		wrMu.Unlock()
		return errors.New("a payment for this may already have gone through: settle it on the dashboard (World > Businesses)")
	}
	a.Status = "paying"
	if a.GameDate == "" {
		a.GameDate = gameDateWords()
	}
	saveWorldLocked()
	acq := *a
	wrMu.Unlock()
	go payForBusiness(acq)
	return nil
}

// payForBusiness: the seller is paid by the player (moneyTxn: recorded first, sent once), then the purchase
// finishes. A short wallet or a refused payment leaves everything as it was.
func payForBusiness(a WRAcquisition) {
	vn, err := wrResolveActor(a.SellerID, "selling "+a.BusinessName+" to "+playerName())
	seller, ok := apiPerson(vn)
	if err != nil || !ok {
		acqFail(a.ID, "the seller couldn't be reached")
		uiToast("Business purchase: the seller couldn't be reached (nothing was paid)")
		return
	}
	q := Quest{ID: a.ID, Title: "buying " + a.BusinessName}
	o := QuestObjective{ID: "payment", Type: "TransferMoney", Params: map[string]any{"amount": float64(a.AgreedPrice)}}
	done, msg := moneyTxn(q, o, seller, false, "buying "+a.BusinessName)
	if !done {
		wrMu.Lock()
		if x := wr.Acquisitions[a.ID]; x != nil && x.Status == "paying" {
			x.Status = "accepted" // still open: they can pay once they have it
			saveWorldLocked()
		}
		wrMu.Unlock()
		uiToast("Business purchase: " + firstNonEmpty(msg, "the game didn't take the payment (nothing changed hands; the offer is still open)"))
		docWrite("world", fmt.Sprintf("%s: no payment for %s (%s): nothing changed hands", a.ID, a.BusinessName, firstNonEmpty(msg, "the game didn't take it")))
		return
	}
	if _, err := finalizeBusinessAcquisition(a.ID); err != nil {
		docWrite("world", a.ID+": "+err.Error())
		uiToast("Business purchase: paid, but not finished yet (" + err.Error() + "): it finishes on its own, without paying again")
	}
}

func acqFail(id, why string) {
	wrMu.Lock()
	if a := wr.Acquisitions[id]; a != nil && a.Status != "completed" {
		a.Status, a.Why = "failed", why
		saveWorldLocked()
	}
	wrMu.Unlock()
	docWrite("world", id+": "+why)
}

// finalizeBusinessAcquisition: the verified payment makes the business the player's: the registry first (saved),
// then Sever's books (saved), then what the people there know, the events, and the one notice. Idempotent: a
// finished one does nothing; one paid and not finished (a crash between) finishes without paying again.
func finalizeBusinessAcquisition(id string) (bool, error) {
	worldEnsure()
	wrMu.Lock()
	a := wr.Acquisitions[id]
	if a == nil {
		wrMu.Unlock()
		return false, errors.New("no such acquisition")
	}
	if a.Status == "completed" && a.EnterpriseDone && a.Notified {
		wrMu.Unlock()
		return false, nil
	}
	t := a.Transaction
	if t == nil || !txnDone(t.Status) || t.Kind != "money" || t.SenderID != "player" || t.Amount != a.AgreedPrice {
		wrMu.Unlock()
		return false, errors.New("no verified payment of the agreed price by " + playerName())
	}
	p, b := businessByIDLocked(a.BusinessID)
	if b == nil {
		wrMu.Unlock()
		return false, errors.New("the business is gone from the registry")
	}
	if !a.EnterpriseDone && a.Status != "completed" {
		if b.OwnerID == "player" && b.AcquisitionID != "" && b.AcquisitionID != a.ID {
			wrMu.Unlock()
			return false, errors.New(b.Name + " was already bought (" + b.AcquisitionID + ")")
		}
		prev := b.OwnerID
		a.PrevOwnerID = prev
		b.PrevOwnerID, b.OwnerID, b.Operator = prev, "player", "player"
		b.AcquisitionID, b.AcquiredGameDate, b.AcquiredTxID, b.PurchasePrice, b.IncludesProperty = a.ID, a.GameDate, t.ID, a.AgreedPrice, a.IncludesProperty
		b.ManagerCanSell = false
		if b.ManagerID == prev && prev != "" { // the seller ran it themselves: they're gone now
			b.PrevManagerIDs = appendUniq(b.PrevManagerIDs, prev)
			b.ManagerID, b.ManagerSource = "", "acquisition"
		}
		if a.IncludesProperty && p.OwnerID != "player" {
			a.BuildingOwnerID = p.OwnerID
			p.OwnerID, p.OwnerType, p.OwnerConfirmed, p.OwnershipSource = "player", "player", true, "purchase:"+a.ID
			p.AcquiredPrice, p.AcquiredAt = a.AgreedPrice, a.GameDate                                            // (2.4.4) for the portfolio
			noteOwnershipTxnLocked(p, "bought", "business+building", a.AgreedPrice, a.BuildingOwnerID, "player") // (2.4.5)
			if b.ManagerID != "" {
				p.ManagerID = b.ManagerID
			}
		}
		p.Revision++
		a.PaymentStatus = map[bool]string{true: "ledger", false: "native"}[t.Status == "ledger"]
		a.Status, a.CompletedAt = "completed", bizNow()
		saveWorldLocked()
	}
	acq, biz, prop := *a, *b, *p
	wrMu.Unlock()

	if !acq.EnterpriseDone {
		recordAcquiredEnterprise(acq, biz, prop)
		wrMu.Lock()
		if x := wr.Acquisitions[id]; x != nil {
			x.EnterpriseDone = true
			saveWorldLocked()
		}
		wrMu.Unlock()
	}
	if acq.Notified {
		return true, nil
	}
	clearTrespassNear(prop.X, prop.Y, 60)
	acquisitionMemories(acq, biz, prop)
	seller := ""
	if v, ok := actorView(acq.PrevOwnerID); ok {
		seller = v.Name
		if v.VN != "" {
			if sn, ok := personaByID(v.VN); ok {
				addMemory(sn.Key, fmt.Sprintf("You sold %s to %s for $%s.", biz.Name, playerName(), commas(acq.AgreedPrice)))
			}
		}
	}
	notePurchaseDone(acq, biz, prop, seller) // (2.4.2) the people there and the one who sold it know at once
	worldEvent("business.acquired", map[string]any{"businessId": biz.ID, "propertyId": prop.ID, "previousOwnerId": acq.PrevOwnerID, "ownerId": "player",
		"managerId": biz.ManagerID, "price": acq.AgreedPrice, "includesProperty": acq.IncludesProperty, "transactionId": biz.AcquiredTxID,
		"paymentStatus": acq.PaymentStatus, "acquisitionId": acq.ID, "gameDate": acq.GameDate},
		fmt.Sprintf("%s bought %s from %s for $%s", playerName(), biz.Name, seller, commas(acq.AgreedPrice)))
	worldEvent("business.owner_changed", map[string]any{"businessId": biz.ID, "propertyId": prop.ID, "ownerId": "player", "previousOwnerId": acq.PrevOwnerID, "how": "purchase:" + acq.ID}, "")
	if acq.IncludesProperty {
		worldEvent("property.owner_changed", map[string]any{"propertyId": prop.ID, "previousOwnerId": acq.BuildingOwnerID, "ownerId": "player", "how": "purchase:" + acq.ID}, playerName()+" now owns "+prop.Name)
	}
	ledger := ""
	if acq.OnScreen {
		ledger = " (confirmed on screen: no money taken from your balance for now)"
	} else if acq.PaymentStatus == "ledger" {
		ledger = " (ledger payment: this game build's cash can't be changed)"
	}
	landlord := "" // (2.4.0) who you rent from now, by name
	if !acq.IncludesProperty && prop.OwnerID != "player" {
		wrMu.Lock()
		if nm := ownerWordsLocked(prop); nm != "" && nm != "someone nobody seems to know" {
			landlord = " The building is " + nm + "'s: you rent from them."
		}
		wrMu.Unlock()
	}
	uiToast(fmt.Sprintf("Business Acquired: %s purchased for $%s%s. Added to your Enterprises.%s", biz.Name, commas(acq.AgreedPrice), ledger, landlord))
	wrMu.Lock()
	if x := wr.Acquisitions[id]; x != nil {
		x.Notified = true
		saveWorldLocked()
	}
	wrMu.Unlock()
	return true, nil
}

// recordAcquiredEnterprise: Sever's side: the place reopens if it was closed before, and its books start (a note
// of the purchase, no money in or out of the business's own balance: no invented income).
func recordAcquiredEnterprise(a WRAcquisition, b WRBusinessRef, p WRProperty) {
	loadStaff()
	staffMu.Lock()
	k := strings.ToLower(strings.TrimSpace(b.Name))
	delete(staff.Closed, k)
	if staff.Ledgers == nil {
		staff.Ledgers = map[string]*Ledger{}
	}
	l := ledgerLocked(b.Name)
	note := fmt.Sprintf("bought for $%s (%s; %s; transaction %s)", commas(a.AgreedPrice), map[bool]string{true: "business and building", false: "business only"}[a.IncludesProperty], a.PaymentStatus, b.AcquiredTxID)
	seen := false
	for _, e := range l.Entries {
		seen = seen || e.Kind == "acquired" && strings.Contains(e.Note, b.AcquiredTxID)
	}
	if !seen {
		day := a.GameDate
		if s := currentWorld(); s != nil {
			day = gameDayKey(s)
		}
		l.add(day, "acquired", 0, note)
	}
	saveStaffLocked()
	staffMu.Unlock()
}

// acquisitionMemories: one fact for each worker ViceNet knows there (deduplicated by business, transaction and
// person; written from the record, in-game date): never a biography change, never a second one.
func acquisitionMemories(a WRAcquisition, b WRBusinessRef, p WRProperty) {
	for _, n := range personas() {
		if n.Key == "" || n.Deceased || n.VNID == "" {
			continue
		}
		w, ok := npcWorkplaceOwner(n, nil)
		if !ok || w.business.ID != b.ID || w.role == "owner" {
			continue
		}
		giveAcquisitionMemory(n, b)
	}
}

// giveAcquisitionMemory: the one fact, once (also for a worker found later).
func giveAcquisitionMemory(n NPC, b WRBusinessRef) {
	if b.AcquisitionID == "" || n.VNID == "" || b.OwnerID != "player" {
		return
	}
	key := "business-acquisition:" + b.ID + ":" + b.AcquiredTxID + ":" + n.VNID
	wrMu.Lock()
	if wr.MemoryKeys[key] != "" {
		wrMu.Unlock()
		return
	}
	wr.MemoryKeys[key] = bizNow()
	saveWorldLocked()
	wrMu.Unlock()
	when := ""
	if b.AcquiredGameDate != "" {
		when = " on " + b.AcquiredGameDate
	}
	addMemory(n.Key, fmt.Sprintf("%s bought %s%s. You work for %s there now.", playerName(), b.Name, when, playerName()))
}

// acqUnfinished: a purchase that was paid and not finished (checked on the store as it's loaded).
func acqUnfinished(st *worldStore) bool {
	for _, a := range st.Acquisitions {
		if a.Transaction != nil && txnDone(a.Transaction.Status) && (a.Status != "completed" || !a.EnterpriseDone || !a.Notified) {
			return true
		}
	}
	return false
}

// resumeAcquisitions: on start: any purchase that was paid but not finished is finished (no new payment).
func resumeAcquisitions() {
	worldEnsure()
	wrMu.Lock()
	var ids []string
	for id, a := range wr.Acquisitions {
		if a.Transaction != nil && txnDone(a.Transaction.Status) && (a.Status != "completed" || !a.EnterpriseDone || !a.Notified) {
			ids = append(ids, id)
		}
	}
	wrMu.Unlock()
	sort.Strings(ids)
	for _, id := range ids {
		if _, err := finalizeBusinessAcquisition(id); err != nil {
			docWrite("world", id+": not finished: "+err.Error())
		}
	}
}

// settleAcquisition (the dashboard): an uncertain payment the player checked: paid (finish it) or not (open again).
func settleAcquisition(id string, paid bool) error {
	worldEnsure()
	wrMu.Lock()
	a := wr.Acquisitions[id]
	if a == nil || a.Transaction == nil || a.Transaction.Status != "uncertain" {
		wrMu.Unlock()
		return errors.New("nothing to settle")
	}
	if paid {
		a.Transaction.Status = "completed"
	} else {
		a.Transaction.Status = "failed"
		if a.Status == "paying" {
			a.Status = "accepted"
		}
	}
	saveWorldLocked()
	wrMu.Unlock()
	if paid {
		_, err := finalizeBusinessAcquisition(id)
		return err
	}
	return nil
}

// questBusinessPurchase (from completePurchase): an IntelEngine purchase job about a business: its verified
// payment finishes the same way (the building only when the job's deal included it).
func questBusinessPurchase(q Quest, t QuestTransaction) error {
	wc := q.WorldCtx
	b, p, ok := businessByID(wc.BusinessID)
	if !ok {
		return errors.New("no business " + wc.BusinessID)
	}
	worldEnsure()
	wrMu.Lock()
	id := "acq-q-" + q.ID
	a := wr.Acquisitions[id]
	if a == nil {
		a = &WRAcquisition{ID: id, BusinessID: b.ID, BusinessName: b.Name, PropertyID: p.ID, SellerID: firstNonEmpty(wc.SellerID, b.OwnerID),
			AuthorizedBy: "owner", OperatorID: "player", ManagerID: firstNonEmpty(wc.ManagerID, b.ManagerID), BuildingOwnerID: p.OwnerID,
			AgreedPrice: t.Amount, IncludesProperty: wc.IncludesProperty && p.OwnerID == b.OwnerID, Status: "paying", PlayerAccepted: true,
			OfferedAt: bizNow(), QuestID: q.ID, GameDate: gameDateWords()}
		c := t
		a.Transaction = &c
		wr.Acquisitions[id] = a
		saveWorldLocked()
	}
	wrMu.Unlock()
	_, err := finalizeBusinessAcquisition(id)
	return err
}

// parsePrice (2.3.6): the price the model gave: a number in any JSON form (2400000, 2.4e+06, "2,400,000"), or
// words ("$2.4 million", "85k"). A JSON number arrived as "2.4e+06" and was read as $2.
func parsePrice(s string) int {
	s = ruPrice(s)
	t := strings.TrimSpace(strings.TrimLeft(strings.ReplaceAll(strings.ReplaceAll(s, ",", ""), "_", ""), "$ "))
	if v, err := strconv.ParseFloat(t, 64); err == nil && v > 0 && v < 1e10 {
		return int(v + 0.5)
	}
	if v := amountSaid("$" + t); v > 0 {
		return v
	}
	return priceSaid(s)
}

// parseBool: "true", "yes", "1".
func parseBoolWord(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	if b, err := strconv.ParseBool(s); err == nil {
		return b
	}
	return s == "yes" || s == "y" || strings.Contains(s, "building") || strings.Contains(s, "property")
}

// ---------------------------------------------------------------- the actions

func businessActions() []*ActionDef {
	return []*ActionDef{
		{Name: "CallWorkplaceManager", Category: "Work", DefaultOn: true,
			Description: "The player wants your manager (\"can I speak to your manager?\", \"who's in charge here?\"): call them over. The manager's name is in your notes.",
			Effect:      "the manager comes over (walks over if close, else arrives out of sight and walks up); asking again doesn't send anyone new", When: "at work, not fighting",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return !p.Combat && workplaceLeaderCallable(n, s, "manager") },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				phoneCallEmote(n)
				msg, err := inviteWorkplaceLeader(s, n, "manager")
				if err != nil {
					prm["_failed"] = err.Error()
					uiToast("Calling the manager: " + err.Error())
					return ""
				}
				return msg
			}},
		{Name: "CallWorkplaceOwner", Category: "Work", DefaultOn: true,
			Description: "The player wants the owner of the business you work at (to meet them, to make an offer): call them. The owner's name is in your notes.",
			Effect:      "the owner comes (a visit); asking again doesn't send anyone new", When: "at work, not fighting",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return !p.Combat && workplaceLeaderCallable(n, s, "owner") },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				phoneCallEmote(n)
				msg, err := inviteWorkplaceLeader(s, n, "owner")
				if err != nil {
					prm["_failed"] = err.Error()
					uiToast("Calling the owner: " + err.Error())
					return ""
				}
				return msg
			}},
		{Name: "OfferBusinessForSale", Category: "Work", DefaultOn: true,
			Params:      `{"price": "the asking price in dollars, e.g. 85000", "includesProperty": "true only if the building is yours and goes with it; else false"}`,
			Description: "The player wants to buy the business you own (or manage, when your notes say you may sell or the owner agrees): name your price.",
			Effect:      "the offer is recorded (nothing is paid yet); the player answers it", When: "you own or manage a business, not fighting",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return !p.Combat && businessSaleOpen(n) },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				price := parsePrice(prm["price"])
				if price <= 0 { // (2.5.2) the price in their line when the parameter didn't have it
					price = priceSaid(prm["_line"])
				}
				withB := parseBoolWord(prm["includesProperty"])
				a, err := offerBusinessForSale(n, price, withB)
				if err != nil && withB { // a building that isn't theirs to sell: the business only
					a, err = offerBusinessForSale(n, price, false)
				}
				if err != nil {
					prm["_failed"] = err.Error()
					uiToast("Business purchase: " + err.Error())
					return ""
				}
				if priceSaid(prm["_line"]) != a.AgreedPrice { // (2.4.2) the price is said out loud, not only shown
					sayPriceAloud(n, *a)
				}
				purchasePopup(a.ID, n)
				return ""
			}},
		{Name: "SellBusiness", Category: "Work", DefaultOn: true,
			Description: "The player accepted your offer for the business: close the sale now (they confirm the purchase on their screen).",
			Effect:      "the player's purchase confirmation comes up; once they confirm, the business is theirs (and the building, if it was part of the deal)", When: "the player accepted your offer",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return !p.Combat && businessOfferAccepted(n) },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				// (2.4.2) closed by the player on the purchase pop-up
				b, _, _, ok := bizRoleOf(n)
				if !ok {
					prm["_failed"] = n.Name + " doesn't own or manage a business"
					return ""
				}
				wrMu.Lock()
				a := openSaleLocked(b.ID)
				wrMu.Unlock()
				if a == nil {
					prm["_failed"] = "no offer is open"
					return ""
				}
				purchasePopup(a.ID, n)
				return ""
			}},
		{Name: "DeclineBusinessOffer", Category: "Work", DefaultOn: true,
			Description: "Call off the sale you offered (you changed your mind, or the player wants a price you won't take). Nothing changes hands.",
			Effect:      "the offer is withdrawn", When: "an offer of yours is open",
			eligible: func(p Ped, n NPC, s *Snapshot) bool { return !p.Combat && businessOfferOpen(n) },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				if err := declineBusinessOffer(n, "withdrawn by "+n.Name); err != nil {
					prm["_failed"] = err.Error()
					uiToast("Business purchase: " + err.Error())
					return ""
				}
				uiToast(n.Name + " called off the sale")
				return ""
			}},
	}
}

func init() { actionDefs = append(actionDefs, businessActions()...) }

// workplaceLeaderCallable: they work at (or manage) a business whose manager / owner is someone else and alive.
func workplaceLeaderCallable(n NPC, s *Snapshot, role string) bool {
	if n.Key == "" || n.Deceased || !C().WorldRegistry || n.Police {
		return false
	}
	w, ok := npcWorkplaceOwner(n, s)
	if !ok || w.business.ID == "" || w.role == "owner" || (role == "manager" && w.role == "manager") {
		return false
	}
	id := w.business.ManagerID
	if role == "owner" {
		id = w.business.OwnerID
	}
	if id == "" || id == "player" || role == "manager" && id == w.business.OwnerID && w.business.OwnerID == "player" {
		return false
	}
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	return actorAliveLocked(id) && !sameVNLocked(id, n.VNID)
}

// businessSaleOpen: the owner or a manager of a business that isn't the player's yet.
func businessSaleOpen(n NPC) bool {
	b, _, _, ok := bizRoleOf(n)
	return ok && b.OwnerID != "player"
}

func businessOfferOpen(n NPC) bool {
	b, _, _, ok := bizRoleOf(n)
	if !ok {
		return false
	}
	wrMu.Lock()
	defer wrMu.Unlock()
	return openSaleLocked(b.ID) != nil
}

func businessOfferAccepted(n NPC) bool {
	b, _, _, ok := bizRoleOf(n)
	if !ok {
		return false
	}
	wrMu.Lock()
	defer wrMu.Unlock()
	a := openSaleLocked(b.ID)
	return a != nil && a.PlayerAccepted
}

// ---------------------------------------------------------------- (2.3.9) prices in words, and offers as said

var wordNums = map[string]float64{"zero": 0, "a": 1, "an": 1, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9,
	"ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15, "sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19,
	"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90}

var priceWordsRe = regexp.MustCompile(`(?i)\b((?:half a|(?:a|an|one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen|twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety|hundred|and|point|[-\s])+?))\s*(million|mil|grand|thousand|k)\b`)

// priceSaid: a price in a line: digits ("$4 million", "$85,000", "85k") or words ("four million", "two point four
// million", "eighty-five thousand", "half a million").
func priceSaid(line string) int {
	if v := amountSaid(line); v > 0 {
		return v
	}
	m := priceWordsRe.FindStringSubmatch(line)
	if m == nil {
		return 0
	}
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(m[1], "-", " ")))
	unit := 1000.0
	if u := strings.ToLower(m[2]); u == "million" || u == "mil" {
		unit = 1e6
	}
	if strings.Join(words, " ") == "half a" {
		return int(unit / 2)
	}
	val, frac, inFrac, scale := 0.0, 0.0, false, 0.1
	for _, w := range words {
		switch {
		case w == "and":
		case w == "point":
			inFrac = true
		case w == "hundred":
			val *= 100
		default:
			n, ok := wordNums[w]
			if !ok {
				continue
			}
			if inFrac {
				frac += n * scale
				scale /= 10
			} else {
				val += n
			}
		}
	}
	v := (val + frac) * unit
	if v <= 0 || v > 1e8 {
		return 0
	}
	return int(v + 0.5)
}

var bizBuyAsk = regexp.MustCompile(`(?i)\b(buy|buying|purchase|purchasing|sell (it|this|the place|me|you)|how much|what'?s the (cost|price)|asking price|the price|name (a|your) price|make (you|an) offer)\b`)
var bizWithBuildingRe = regexp.MustCompile(`(?i)\b(the building|building and all|property|real estate|the whole (thing|place|building)|lock, stock|land)\b`)

// noteSaleOffer (2.3.9): the owner or the manager named a price for the business, in words, to the player who
// asked to buy it: that's their offer (recorded as OfferBusinessForSale would, the same checks), so the player's
// yes and money close it. Before, a price said without the action ("the asking price is four million, cash")
// recorded nothing, and the player's "I have the cash" bought nothing. A building they can't sell: the business only.
func noteSaleOffer(speaker NPC, request, speech string) {
	if !C().WorldRegistry || npcRefuses(speech) || !businessSaleOpen(speaker) {
		return
	}
	price := priceSaid(speech)
	if price <= 0 {
		return
	}
	b, _, _, _ := bizRoleOf(speaker)
	wrMu.Lock()
	open := openSaleLocked(b.ID)
	wrMu.Unlock()
	if open == nil && !bizBuyAsk.MatchString(request) {
		return // a number in passing, not an answer to "how much"
	}
	if open != nil && open.AgreedPrice == price {
		return
	}
	withB := bizWithBuildingRe.MatchString(speech)
	a, err := offerBusinessForSale(speaker, price, withB)
	note := ""
	if err != nil && withB {
		if a, err = offerBusinessForSale(speaker, price, false); err == nil {
			note = " (the building isn't theirs to sell: the business only)"
		}
	}
	if err != nil {
		uiToast("Business purchase: " + err.Error())
		docWrite("world", speaker.Name+" named $"+commas(price)+" for "+b.Name+": not an offer ("+err.Error()+")")
		return
	}
	if note != "" {
		docWrite("world", a.BusinessName+": "+strings.TrimSpace(note))
	}
	purchasePopup(a.ID, speaker)
}

// sayPriceAloud (2.4.2): the offer's price, said by the one who made it (their line didn't have it).
func sayPriceAloud(n NPC, a WRAcquisition) {
	what := "the business only"
	if a.IncludesProperty {
		what = "the business and the building"
	}
	trig := fmt.Sprintf("(Say your price out loud now, plainly, in a number: $%s for %s, %s. One short line, in your own voice.)", commas(a.AgreedPrice), a.BusinessName, what)
	id := firstNonEmpty(n.ID, n.Key)
	go func() {
		time.Sleep(800 * time.Millisecond)
		requestSpeak(P4Continuation, "", trig, 0, func(t *SpeechTurn) { npcRespondT(id, "player", trig, 1, t) })
	}()
}
