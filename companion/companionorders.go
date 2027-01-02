package main

// (2.5.3) Companion orders: one coordinator for what you tell a companion to go and do. The Companion menu
// (Orders), the F3 menu (Companion Orders), the AI's actions and the API all start, check and cancel orders here, so
// each order is done one way. The orders use what ViceNet already has: following in their car is runCarFollow
// (companionmoves.go), taking the wheel is the drive_us task (DriveUsThere), getting into your car is take_car
// (DrivePlayerCar), coming back is come_along / followOnFoot / the guarded restore (session.go). A companion on an
// order stays your companion (following / bodyguard are never taken away); the order holds them with the
// companion loop's own "busy" (free within a leash) and ViceNet_CompanionOrderPackage, and gives them back after.
//
// Orders the game can't do for a companion in this build are listed, and say why, and never pretend: Grab the Loot,
// Store the Bags, Drive to the Fence, Car to Sell and Order My Car (Scooter Bros). There is no game command ViceNet
// can give another person for looting a shop's displays, putting a bag in a trunk, selling to a fence or the car
// buyer, or ordering a Scooter Bros delivery (and the membership and deliveries left can't be read), so nothing is
// taken, stored, sold, paid or delivered by them. Your own car is never sold, whatever any flag says.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	OrderGrabLoot     = "GrabLoot"
	OrderStoreBags    = "StoreBags"
	OrderBringMyCar   = "BringMyCar"
	OrderOrderMyCar   = "OrderMyCar"
	OrderFollowByCar  = "FollowMeByCar"
	OrderDriveToFence = "DriveToFence"
	OrderSellCar      = "SellStolenCar"
	OrderTakeWheel    = "TakeTheWheel"
	OrderComeBack     = "ComeBackToMe"
	OrderMingle       = "Mingle"  // (2.5.8) companionactivities_mingle.go
	OrderSandbox      = "Sandbox" // (2.5.8) companionactivities_sandbox.go

	OrdQueued    = "Queued"
	OrdAcquiring = "Acquiring"
	OrdExecuting = "Executing"
	OrdAwaiting  = "AwaitingNativeConfirmation"
	OrdReturning = "Returning"
	OrdPaused    = "Paused"
	OrdCanceling = "Cancelling"
	OrdDone      = "Completed"
	OrdFailed    = "Failed"
	OrdCanceled  = "Cancelled"

	CompanionOrderPackage = "ViceNet_CompanionOrderPackage"

	orderTick      = 1500 * time.Millisecond
	bringCarMaxM   = 400.0 // how far your car may be for Bring My Car (they walk there)
	orderLeashM    = 5000  // the companion loop's leash while on an order (its "busy")
	carNearWheelM  = 60.0  // Take the Wheel on foot: your car this close (as DrivePlayerCar)
	parkNearPlayer = 12.0
)

var orderTypes = []string{OrderGrabLoot, OrderStoreBags, OrderDriveToFence, OrderBringMyCar, OrderOrderMyCar, OrderSellCar,
	OrderFollowByCar, OrderTakeWheel, OrderComeBack, OrderMingle, OrderSandbox}

// orderLabel: the menu's words for each.
var orderLabel = map[string]string{
	OrderGrabLoot: "Grab the Loot", OrderStoreBags: "Store the Bags", OrderDriveToFence: "Drive to the Fence",
	OrderBringMyCar: "Bring My Car", OrderOrderMyCar: "Order My Car", OrderSellCar: "Car to Sell",
	OrderFollowByCar: "Follow Me by Car", OrderTakeWheel: "Take the Wheel", OrderComeBack: "Come Back to Me",
	OrderMingle: "Mingle", OrderSandbox: "Sandbox",
}

// unsupportedWhy: the orders the game can't do for a companion in this build, and why (shown as it is).
var unsupportedWhy = map[string]string{
	OrderGrabLoot:     "not possible in this game build: looting a shop's displays is the player's own interaction, and there is no game command for a companion to do it or to put what they take in a bag. Nothing is taken.",
	OrderStoreBags:    "not possible in this game build: there is no game command for a companion to put a bag in a car's trunk. The bag stays with them (Take Bag gets it back).",
	OrderDriveToFence: "not possible in this game build: selling to a fence is a transaction only the player can make. Nothing is sold or paid.",
	OrderSellCar:      "not possible in this game build: the car buyer's sale is the player's own transaction, and the game doesn't say for sure whether a car is stolen or yours. Nothing is ever sold.",
	OrderOrderMyCar:   "not possible from here: ViceNet can't read your Scooter Bros membership or deliveries left, and there is no game command to order a delivery for you. Use Scooter Bros on your phone.",
}

type CompanionOrder struct {
	ID               string      `json:"id"`
	RequestID        string      `json:"request_id,omitempty"`
	CompanionKey     string      `json:"companion_key"`
	CompanionVNID    string      `json:"companion_vn_id,omitempty"`
	CompanionUUID    string      `json:"companion_uuid,omitempty"`
	CompanionName    string      `json:"companion_name"`
	EntityGeneration int         `json:"entity_generation"`
	SaveChain        string      `json:"save_chain"`
	GameSession      string      `json:"game_session,omitempty"`
	Type             string      `json:"type"`
	State            string      `json:"state"`
	Phase            string      `json:"phase,omitempty"`
	Source           string      `json:"source"` // menu | f3 | ai | api
	TargetVehicle    string      `json:"target_vehicle,omitempty"`
	Destination      *[3]float64 `json:"destination,omitempty"`
	DestinationName  string      `json:"destination_name,omitempty"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
	Deadline         time.Time   `json:"deadline,omitempty"`
	FailureReason    string      `json:"failure_reason,omitempty"`
	Result           string      `json:"result,omitempty"`
	// (2.5.8) Mingle / Sandbox: how long at most (real time), what they're at now, and what they really did
	ActivityDuration time.Duration `json:"activity_duration,omitempty"`
	ActivityUntil    time.Time     `json:"activity_until,omitempty"`
	ActivityKind     string        `json:"activity_kind,omitempty"`
	ActivityTarget   string        `json:"activity_target,omitempty"`
	ActivityCount    int           `json:"activity_count,omitempty"`
}

type OrderParameters struct {
	Vehicle          string
	Source           string
	RequestID        string
	ActivityDuration time.Duration // (2.5.8) Mingle / Sandbox: at most this long (real time)
}

var (
	ordMu      sync.Mutex
	ordActive  = map[string]*CompanionOrder{} // companion key -> their order now
	ordHistory []CompanionOrder               // the last 60 that ended
	ordRes     = map[string]string{}          // resource -> order id (a car, a seat)
	ordDir     string
	ordLoaded  bool
	ordSeq     atomic.Int64
	ordRecover []CompanionOrder // from the last run, ended at load: their companions are let go of the order at hello
)

func ordersFile() string { return filepath.Join(chainDir(), "companion_orders.json") }

func ordLoadLocked() {
	if ordLoaded && ordDir == chainDir() {
		return
	}
	ordLoaded, ordDir = true, chainDir()
	ordActive, ordHistory, ordRes = map[string]*CompanionOrder{}, nil, map[string]string{}
	var f struct {
		Active  []CompanionOrder `json:"active"`
		History []CompanionOrder `json:"history"`
	}
	if b, err := readSave(ordersFile()); err == nil && json.Unmarshal(b, &f) == nil {
		ordHistory = f.History
		for _, o := range f.Active {
			// an order still running when ViceNet.exe stopped: none of these sells, pays or hands anything over, so
			// there is nothing to settle; it ended with that run
			o.State, o.FailureReason, o.UpdatedAt = OrdCanceled, "ViceNet.exe stopped while it ran (nothing was lost)", time.Now()
			ordHistory = append(ordHistory, o)
			ordRecover = append(ordRecover, o)
		}
		if len(f.Active) > 0 {
			ordSaveLocked()
		}
	}
}

// ordSaveLocked: written whole to a temporary file, then renamed over the old one.
func ordSaveLocked() {
	if len(ordHistory) > 60 {
		ordHistory = ordHistory[len(ordHistory)-60:]
	}
	f := struct {
		Active  []CompanionOrder `json:"active"`
		History []CompanionOrder `json:"history"`
	}{History: ordHistory}
	for _, o := range ordActive {
		f.Active = append(f.Active, *o)
	}
	b, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(chainDir(), 0o755)
	_ = writeSave(ordersFile(), b)
}

// orderCompanion: the companion by key, VNID or entity, as their record is now.
func orderCompanion(who string) (NPC, bool) {
	if k := resolveCanonicalNPCKey(who); k != "" {
		return personaByKey(k)
	}
	return NPC{}, false
}

// getCompanionOrder: their order now.
func getCompanionOrder(who string) (CompanionOrder, bool) {
	n, ok := orderCompanion(who)
	if !ok {
		return CompanionOrder{}, false
	}
	ordMu.Lock()
	defer ordMu.Unlock()
	ordLoadLocked()
	if o := ordActive[n.Key]; o != nil {
		return *o, true
	}
	return CompanionOrder{}, false
}

// isCompanionOnOrder: for the other systems (a dropped companion isn't restored meanwhile). Takes a key or VNID.
func isCompanionOnOrder(who string) bool {
	key := who
	if strings.HasPrefix(who, "vn-") {
		key = "vn:" + who
	}
	ordMu.Lock()
	defer ordMu.Unlock()
	if !ordLoaded {
		return false
	}
	_, ok := ordActive[key]
	return ok
}

func orderByID(id string) (*CompanionOrder, bool) {
	for _, o := range ordActive {
		if o.ID == id {
			return o, true
		}
	}
	return nil, false
}

func reserveOrderResource(orderID, res string) bool {
	ordMu.Lock()
	defer ordMu.Unlock()
	ordLoadLocked()
	if o, ok := ordRes[res]; ok && o != orderID {
		if _, live := orderByID(o); live {
			return false
		}
	}
	ordRes[res] = orderID
	return true
}

func releaseOrderResource(orderID, res string) {
	ordMu.Lock()
	defer ordMu.Unlock()
	if ordRes[res] == orderID {
		delete(ordRes, res)
	}
}

func releaseOrderResourcesLocked(orderID string) {
	for r, o := range ordRes {
		if o == orderID {
			delete(ordRes, r)
		}
	}
}

// ---------------------------------------------------------------- availability

type OrderAvailability struct {
	Type      string `json:"type"`
	Label     string `json:"label"`
	Available bool   `json:"available"`
	Why       string `json:"why,omitempty"`
}

func playerLastCar() string {
	carViewMu.Lock()
	defer carViewMu.Unlock()
	return lastCarID
}

// isPlayerOwnedVehicle: the car you drive / last drove (ViceNet can't tell yours from one you took, so any car you
// were last in counts as yours for every refusal).
func isPlayerOwnedVehicle(veh string) bool {
	if veh == "" {
		return false
	}
	if veh == playerLastCar() {
		return true
	}
	if s := currentWorld(); s != nil {
		for _, v := range s.Vehs {
			if v.ID == veh && v.Mine {
				return true
			}
		}
	}
	return false
}

// isCompanionOwnedVehicle: one of ViceNet's people's own car.
func isCompanionOwnedVehicle(veh string) bool {
	if veh == "" {
		return false
	}
	for _, n := range personas() {
		if ownCarEnt(n) == veh {
			return true
		}
	}
	return false
}

// validateStolenVehicleSale: every check, then the build's own limit. Your car and a companion's are refused first.
func validateStolenVehicleSale(veh string) error {
	switch {
	case veh == "":
		return errors.New("no car named to sell")
	case isPlayerOwnedVehicle(veh):
		return errors.New("that's your own car: it's never sold")
	case isCompanionOwnedVehicle(veh):
		return errors.New("that's one of your companions' own cars: it's never sold")
	}
	return errors.New(unsupportedWhy[OrderSellCar])
}

// bringCarTarget: your car for Bring My Car: the car you were last in, with nobody at its wheel, near enough.
// errCarRightHere: nothing to bring. (2.5.14) Bring My Car then does Take the Wheel instead (bringAsWheel).
var errCarRightHere = errors.New("your car is right here")

// bringAsWheel (2.5.14): Bring My Car with your car right there (20 m) is Take the Wheel, when that can be done now.
func bringAsWheel(n NPC, typ string, prm OrderParameters) string {
	if typ != OrderBringMyCar {
		return typ
	}
	s := currentWorld()
	if s == nil {
		return typ
	}
	if _, _, err := bringCarTarget(s); errors.Is(err, errCarRightHere) && validateCompanionOrder(n, OrderTakeWheel, prm) == nil {
		return OrderTakeWheel
	}
	return typ
}

func bringCarTarget(s *Snapshot) (string, [3]float64, error) {
	id := playerLastCar()
	if id == "" {
		return "", [3]float64{}, errors.New("ViceNet doesn't know your car yet (drive it once this session)")
	}
	if s.Player.Veh {
		return "", [3]float64{}, errors.New("you're in a car right now")
	}
	e, ok := entityInfo(id)
	if !ok {
		return "", [3]float64{}, errors.New("the game didn't say where your car is")
	}
	if !e.Exists {
		return "", [3]float64{}, errors.New("your car isn't in the game any more (wrecked or removed): nothing is spawned in its place")
	}
	d := math.Hypot(e.X-s.Player.X, e.Y-s.Player.Y)
	switch {
	case e.Drv != "":
		return "", [3]float64{}, errors.New("somebody is at the wheel of your car")
	case d <= 20:
		return "", [3]float64{}, errCarRightHere
	case d > bringCarMaxM:
		return "", [3]float64{}, fmt.Errorf("your car is %.1f mi away: they walk up to 1/4 mi for it", d/1609.34)
	}
	return id, [3]float64{e.X, e.Y, e.Z}, nil
}

// validateCompanionOrder: may they do it now, and if not, why (in words for the player).
func validateCompanionOrder(n NPC, typ string, prm OrderParameters) error {
	if _, ok := orderLabel[typ]; !ok {
		return errors.New("no such order")
	}
	if n.Key == "" {
		return errors.New("nobody like that")
	}
	if n.Deceased {
		return errors.New(n.Name + " is dead")
	}
	if !(n.Following || n.Guard) {
		return errors.New(n.Name + " isn't with you")
	}
	if typ == OrderSellCar {
		return validateStolenVehicleSale(firstNonEmpty(prm.Vehicle, playerLastCar()))
	}
	if why, ok := unsupportedWhy[typ]; ok {
		return errors.New(why)
	}
	if typ == OrderComeBack {
		return nil // always: near or far, with a body or without (the guarded restore)
	}
	s := currentWorld()
	if s == nil || !isConnected() {
		return errors.New("the game isn't connected")
	}
	p, ok := s.ped(n.ID)
	if !ok {
		return errors.New(n.Name + " isn't around you right now (Come Back to Me brings them)")
	}
	if p.Dead {
		return errors.New(n.Name + " is down")
	}
	if p.Combat && typ != OrderBringMyCar { // (2.5.5) bringing your car is exactly what a fight can call for
		return errors.New("not in a fight")
	}
	if typ == OrderMingle || typ == OrderSandbox { // (2.5.8) every check of its own (companionactivities.go)
		return canStartCompanionActivity(s, n, typ)
	}
	if o, ok := getCompanionOrder(n.Key); ok && o.Type == typ {
		return errors.New(n.Name + " is already on it")
	}
	switch typ {
	case OrderFollowByCar:
		if carFollowing(n.Key) {
			return errors.New(n.Name + " is already following you in their car")
		}
	case OrderBringMyCar:
		if _, _, err := bringCarTarget(s); errors.Is(err, errCarRightHere) {
			return validateCompanionOrder(n, OrderTakeWheel, prm) // (2.5.14) done as Take the Wheel
		} else if err != nil {
			return err
		}
	case OrderTakeWheel:
		if s.Player.Veh {
			if !s.Player.Drv {
				return errors.New("you aren't the one driving")
			}
			if p.Inpv && p.Drv {
				return errors.New(n.Name + " is already driving")
			}
			// (2.5.8) riding with you, or not yet (on foot, or in another car): they come aboard first, and the seats
			// are swapped once the car stands
			return nil
		}
		if p.Veh && p.Vid != "" && p.Vid == playerLastCar() {
			// (2.5.4) already at the wheel of your car (they brought it): get in beside them; (2.5.8) or sitting in it
			// as a passenger after you got out: over to the driver's seat
			return nil
		}
		// (2.5.8) in another car: they get out of it and walk to yours (it has to be close by, as on foot)
		if _, ok := playerCarNear(s, p, carNearWheelM); !ok {
			return errors.New("your car isn't close by (or somebody is at its wheel)")
		}
	}
	return nil
}

// availableCompanionOrders: every order, and why the ones that can't be done now can't.
func availableCompanionOrders(who string) []OrderAvailability {
	n, _ := orderCompanion(who)
	var out []OrderAvailability
	for _, t := range orderTypes {
		a := OrderAvailability{Type: t, Label: orderLabel[t], Available: true}
		if err := validateCompanionOrder(n, t, OrderParameters{}); err != nil {
			a.Available, a.Why = false, err.Error()
		}
		out = append(out, a)
	}
	return out
}

// ---------------------------------------------------------------- start, advance, end

// startCompanionOrder: the one way an order begins (menu, F3, AI, API).
func startCompanionOrder(who, typ string, prm OrderParameters) (CompanionOrder, error) {
	n, ok := orderCompanion(who)
	if !ok {
		return CompanionOrder{}, errors.New("nobody like that")
	}
	if err := validateCompanionOrder(n, typ, prm); err != nil {
		return CompanionOrder{}, err
	}
	if t := bringAsWheel(n, typ, prm); t != typ { // (2.5.14) your car is right there: they take the wheel of it
		docWrite("orders", n.Name+": Bring My Car with your car right here: Take the Wheel instead")
		typ = t
	}
	dropStepOutQuietly(n.ID) // (2.5.9) an order has them now: stepping out of the car is over, without its "get back in"
	if typ == OrderComeBack {
		cancelCompanionActivityRequests(n.Key) // (2.5.11) a Mingle or Sandbox still being asked is called off too
	}
	if _, ok := getCompanionOrder(n.Key); ok { // the order they're on ends first (its own tasks only)
		cancelCompanionOrder(n.Key, "replaced by "+orderLabel[typ])
	}
	gs, _ := gameSess.Load().(string)
	o := &CompanionOrder{ID: fmt.Sprintf("ord-%d-%d", time.Now().UnixMilli()%1e9, ordSeq.Add(1)), RequestID: prm.RequestID,
		CompanionKey: n.Key, CompanionVNID: n.VNID, CompanionUUID: n.UUID, CompanionName: n.Name, EntityGeneration: entityGenOf(n.Key),
		SaveChain: chainDir(), GameSession: gs, Type: typ, State: OrdQueued, Source: firstNonEmpty(prm.Source, "api"),
		CreatedAt: time.Now(), UpdatedAt: time.Now()}
	switch typ {
	case OrderBringMyCar:
		v, _, err := bringCarTarget(currentWorld())
		if err != nil {
			return CompanionOrder{}, err
		}
		o.TargetVehicle, o.Deadline = v, time.Now().Add(5*time.Minute)
	case OrderTakeWheel:
		o.Deadline = time.Now().Add(10 * time.Minute)
		if s := currentWorld(); s != nil && !s.Player.Veh {
			if p, ok := s.ped(n.ID); ok {
				if p.Veh && p.Drv && p.Vid != "" && p.Vid == playerLastCar() {
					o.TargetVehicle = p.Vid // already at the wheel of your car
				} else if v, ok := playerCarNear(s, p, carNearWheelM); ok {
					o.TargetVehicle = v.ID
				}
			}
		} else if s != nil {
			o.TargetVehicle = playerVehEnt(s)
		}
	case OrderComeBack:
		o.Deadline = time.Now().Add(4 * time.Minute)
	case OrderMingle, OrderSandbox: // (2.5.8) an upper limit, not a wait: they may come back sooner
		d := prm.ActivityDuration
		if d <= 0 {
			d = requestedActivityDuration("", typ)
		}
		if typ == OrderSandbox {
			d = sandboxNoLimit // (2.5.12) until you're far away (sandboxReturnM), Come Back to Me, or danger: no clock
		}
		o.ActivityDuration, o.ActivityUntil = d, time.Now().Add(d)
		o.Deadline = o.ActivityUntil.Add(2 * time.Minute) // the executor ends it at ActivityUntil; this only catches a stuck one
	}
	if o.TargetVehicle != "" && !reserveOrderResource(o.ID, "veh:"+o.TargetVehicle) {
		return CompanionOrder{}, errors.New("another companion is already on an order with that car")
	}
	ordMu.Lock()
	ordLoadLocked()
	ordActive[n.Key] = o
	ordSaveLocked()
	snap := *o
	ordMu.Unlock()
	if typ != OrderFollowByCar && typ != OrderComeBack {
		registerPackage(n.ID, CompanionOrderPackage, 45, 0, false, "none", "player", o.ID)
	}
	what := orderStartWords(n, typ)
	orderEvent("companion_order_started", snap, n.Name+" "+what)
	if (o.Source == "menu" || o.Source == "f3") && !(o.Source == "menu" && (typ == OrderMingle || typ == OrderSandbox)) { // the AI's and the API's actions say it their own way; (2.5.8) an Activities choice is answered out loud
		uiToast(n.Name + " " + what)
	}
	go runCompanionOrder(o.ID, n.Key)
	return snap, nil
}

func orderStartWords(n NPC, typ string) string {
	return map[string]string{
		OrderFollowByCar: "follows you in their car",
		OrderComeBack:    "is coming back to you",
		OrderBringMyCar:  "goes to get your car",
		OrderTakeWheel:   "takes the wheel",
		OrderMingle:      "is socializing nearby",
		OrderSandbox:     "is spending time independently",
	}[typ]
}

func orderEvent(typ string, o CompanionOrder, text string) {
	id := ""
	if n, ok := personaByKey(o.CompanionKey); ok {
		id = n.ID
	}
	emitEvent(typ, map[string]any{"vn_id": o.CompanionVNID, "order_id": o.ID, "order_type": o.Type, "state": o.State,
		"phase": o.Phase, "reason": o.FailureReason, "result": o.Result}, firstNonEmpty(id, o.CompanionKey), "player", EmitOpts{Text: text})
}

// orderSet: a change to a running order, saved (nil when it isn't the one running any more).
func orderSet(id, key string, f func(o *CompanionOrder)) (CompanionOrder, bool) {
	ordMu.Lock()
	defer ordMu.Unlock()
	o := ordActive[key]
	if o == nil || o.ID != id {
		return CompanionOrder{}, false
	}
	before, wasState := o.Phase, o.State
	f(o)
	if o.Phase == before && o.State == wasState {
		return *o, true // nothing new: not saved or told again every tick
	}
	o.UpdatedAt = time.Now()
	ordSaveLocked()
	snap := *o
	switch {
	case snap.State == OrdPaused && wasState != OrdPaused:
		go orderEvent("companion_order_paused", snap, snap.CompanionName+": "+snap.Phase)
	case snap.Phase != before && snap.Phase != "":
		go orderEvent("companion_order_progress", snap, snap.CompanionName+": "+snap.Phase)
	}
	return snap, true
}

func orderPhase(id, key, state, phase string) bool {
	_, ok := orderSet(id, key, func(o *CompanionOrder) {
		if o.State != OrdCanceling {
			o.State, o.Phase = state, phase
		}
	})
	return ok
}

// completeCompanionOrder: the end of an order, verified by its executor. ok=false: failed (why in result).
func completeCompanionOrder(id, key string, ok bool, result string) {
	ordMu.Lock()
	o := ordActive[key]
	if o == nil || o.ID != id {
		ordMu.Unlock()
		return
	}
	delete(ordActive, key)
	releaseOrderResourcesLocked(id)
	o.UpdatedAt = time.Now()
	if ok {
		o.State, o.Result = OrdDone, result
	} else {
		o.State, o.FailureReason = OrdFailed, result
	}
	ordHistory = append(ordHistory, *o)
	ordSaveLocked()
	snap := *o
	ordMu.Unlock()
	n, _ := personaByKey(key)
	unregisterPackageOwned(n.ID, CompanionOrderPackage, id) // (2.5.8) only this order's (never a newer one's)
	if snap.Type == OrderMingle || snap.Type == OrderSandbox {
		releaseCompanionActivity(n, snap)
	}
	if ok {
		orderEvent("companion_order_completed", snap, n.Name+": "+result)
		switch snap.Type {
		case OrderBringMyCar:
			orderEvent("companion_vehicle_delivered", snap, n.Name+" brought your car")
			addMemory(key, "You went and got "+playerName()+"'s car and brought it to them.")
		case OrderComeBack:
			orderEvent("companion_returned", snap, n.Name+" is back with you")
		case OrderTakeWheel:
			addMemory(key, "You took the wheel of "+playerName()+"'s car and drove.")
		}
		if snap.Type != OrderFollowByCar && snap.Type != OrderComeBack {
			uiToast(n.Name + ": " + result)
		}
	} else {
		orderEvent("companion_order_failed", snap, n.Name+": "+result)
		uiToast(n.Name + ": " + result)
	}
}

// cancelCompanionOrder: their order stops; only its own tasks are undone, and they come back to you.
func cancelCompanionOrder(who, reason string) bool {
	n, ok := orderCompanion(who)
	if !ok {
		return false
	}
	ordMu.Lock()
	ordLoadLocked()
	o := ordActive[n.Key]
	if o == nil {
		ordMu.Unlock()
		return false
	}
	delete(ordActive, n.Key)
	releaseOrderResourcesLocked(o.ID)
	o.State, o.FailureReason, o.UpdatedAt = OrdCanceled, reason, time.Now()
	ordHistory = append(ordHistory, *o)
	ordSaveLocked()
	snap := *o
	ordMu.Unlock()
	unregisterPackageOwned(n.ID, CompanionOrderPackage, snap.ID) // (2.5.8) only this order's
	orderUndo(n, snap)
	orderEvent("companion_order_cancelled", snap, n.Name+": "+orderLabel[snap.Type]+" cancelled ("+reason+")")
	return true
}

// orderUndo: what the order started is stopped (nothing it can't take back: none of these hands anything over).
func orderUndo(n NPC, o CompanionOrder) {
	if n.ID == "" {
		return
	}
	switch o.Type {
	case OrderFollowByCar:
		if carFollowing(n.Key) {
			followOnFoot(n, "order cancelled")
		}
	case OrderMingle, OrderSandbox: // (2.5.8) their movement and conversation stop; following comes back
		releaseCompanionActivity(n, o)
	case OrderBringMyCar, OrderTakeWheel:
		if s := currentWorld(); s != nil {
			if p, ok := s.ped(n.ID); ok && p.Veh && p.Drv && !p.Inpv {
				sendCmd("ACT", "park", n.ID, noID, "")
			}
		}
		if cur, ok := personaByKey(n.Key); ok && (cur.Following || cur.Guard) {
			sendCmd("ACT", "unbusy", n.ID, noID, "")
			sendCmd("ACT", "come_along", n.ID, noID, "")
		}
	}
}

// orderBusy: the companion loop leaves them alone for the order (its own "busy", up to 5 km off you).
func orderBusy(n NPC, until time.Time) {
	ms := time.Until(until).Milliseconds()
	if ms < 5000 {
		ms = 5000
	}
	sendCmd("ACT", "busy", n.ID, noID, fmt.Sprintf("%d,%d", ms, orderLeashM))
}

// runCompanionOrder: the order's executor, one tick every 1.5 s, until it ends.
func runCompanionOrder(id, key string) {
	ordMu.Lock()
	o := ordActive[key]
	typ := ""
	if o != nil && o.ID == id {
		typ = o.Type
	}
	ordMu.Unlock()
	switch typ {
	case OrderFollowByCar:
		execFollowByCar(id, key)
	case OrderComeBack:
		execComeBack(id, key)
	case OrderBringMyCar:
		execBringMyCar(id, key)
	case OrderTakeWheel:
		execTakeWheel(id, key)
	case OrderMingle:
		execMingle(id, key)
	case OrderSandbox:
		execSandbox(id, key)
	}
}

// orderBusyWithin (2.5.8): the companion loop's own "busy" with a short leash (Mingle, Sandbox): free within
// leashM of you, pulled back past it. Not the 5 km of the car orders.
func orderBusyWithin(n NPC, until time.Time, leashM int) {
	ms := time.Until(until).Milliseconds()
	if ms < 5000 {
		ms = 5000
	}
	sendCmd("ACT", "busy", n.ID, noID, fmt.Sprintf("%d,%d", ms, max(10, leashM)))
}

// orderAlive: the order is still running, and its companion still with you and alive. Otherwise it is ended.
func orderAlive(id, key string) (NPC, CompanionOrder, bool) {
	ordMu.Lock()
	o := ordActive[key]
	if o == nil || o.ID != id {
		ordMu.Unlock()
		return NPC{}, CompanionOrder{}, false
	}
	snap := *o
	ordMu.Unlock()
	n, ok := personaByKey(key)
	switch {
	case !ok || n.Deceased:
		completeCompanionOrder(id, key, false, "they're dead")
		return NPC{}, snap, false
	case !(n.Following || n.Guard):
		completeCompanionOrder(id, key, false, "they're no longer with you")
		return NPC{}, snap, false
	case entityGenOf(key) != snap.EntityGeneration && snap.Type != OrderComeBack:
		completeCompanionOrder(id, key, false, "their body was replaced in the game meanwhile")
		return NPC{}, snap, false
	case !snap.Deadline.IsZero() && time.Now().After(snap.Deadline):
		completeCompanionOrder(id, key, false, "it didn't work out in time")
		orderUndo(n, snap)
		return NPC{}, snap, false
	}
	return n, snap, true
}

// ---- Follow Me by Car: runCarFollow, as FollowInCar always did

func followInCarStart(n NPC) {
	if r := activeRide(n.Key); r != nil { // (2.0.53) following you now, not driving you
		rideMu.Lock()
		r.State = "failed"
		r.Note = "follows you in their car instead"
		rideMu.Unlock()
	}
	forgetOverflow(n.Key) // (2.1.81) asked for: theirs to keep, not an overflow car that stops when you get out
	startCarFollow(n)
	addMemory(n.Key, "You're following "+playerName()+" in your own car.")
}

func execFollowByCar(id, key string) {
	n, _, ok := orderAlive(id, key)
	if !ok {
		return
	}
	followInCarStart(n)
	orderPhase(id, key, OrdExecuting, "following you in their car")
	for {
		time.Sleep(orderTick)
		if _, _, ok := orderAlive(id, key); !ok {
			return
		}
		if !carFollowing(key) {
			completeCompanionOrder(id, key, true, "stopped following you in their car")
			return
		}
	}
}

// ---- Come Back to Me

func execComeBack(id, key string) {
	n, _, ok := orderAlive(id, key)
	if !ok {
		return
	}
	s := currentWorld()
	p, here := Ped{}, false
	if s != nil {
		p, here = s.ped(n.ID)
	}
	switch {
	case here:
		if carFollowing(key) || p.Veh && !p.Inpv {
			followOnFoot(n, "come back to me") // out of their car, on foot with you (the follow loop seats them with you)
		}
		if n.Waiting {
			withNPC(key, func(x *NPC) { x.Waiting = false })
			unregisterPackage(n.ID, WaitPackage)
		}
		sendCmd("ACT", "unbusy", n.ID, noID, "")
		act("come_along", n, "", "")
	default:
		// not in the snapshot: their body may still be out there (they come on their own), or gone: the guarded
		// restore decides, never a second body
		if st, _ := queryEntityExistence(key, n.ID, entityGenOf(key)); st == EntityPresent {
			sendCmd("ACT", "unbusy", n.ID, noID, "")
			sendCmd("ACT", "come_along", n.ID, noID, "")
		} else if st == EntityAbsent || n.ID == "" {
			orderPhase(id, key, OrdReturning, "being brought back to you")
			if !restoreOne(n) {
				completeCompanionOrder(id, key, false, "couldn't be brought back right now")
				return
			}
		} else {
			completeCompanionOrder(id, key, false, "the game didn't say where they are: try again in a moment")
			return
		}
	}
	orderPhase(id, key, OrdReturning, "on the way back to you")
	for {
		time.Sleep(orderTick)
		n, o, ok := orderAlive(id, key)
		if !ok {
			return
		}
		if s := currentWorld(); s != nil {
			if p, ok := s.ped(n.ID); ok && s.distToPlayer(p) <= 25 {
				completeCompanionOrder(id, key, true, "back with you")
				return
			}
		}
		if time.Until(o.Deadline) < 2*time.Second {
			completeCompanionOrder(id, key, true, "on their way back (not beside you yet)")
			return
		}
	}
}

// ---- Bring My Car: the exact car, walked to, driven to you, parked. No theft memory, no spawned car.

func verifyVehicleDriver(n NPC, veh string) (bool, bool) {
	if s := currentWorld(); s != nil {
		if p, ok := s.ped(n.ID); ok && p.Vid != "" {
			return p.Veh && p.Drv && p.Vid == veh, p.Veh && p.Vid != veh
		}
	}
	e, ok := entityInfo(veh)
	if !ok || !e.Exists {
		return false, false
	}
	return e.Drv == n.ID, false
}

func execBringMyCar(id, key string) {
	n, o, ok := orderAlive(id, key)
	if !ok {
		return
	}
	veh := o.TargetVehicle
	if s := currentWorld(); s != nil {
		if p, ok := s.ped(n.ID); ok && (p.Combat || fightAroundNow(s)) {
			bringCarBreakOff(n) // (2.5.5) out of the fight first: the car is the job
		}
	}
	act("take_car", n, veh, "run")
	orderBusy(n, o.Deadline)
	orderPhase(id, key, OrdAcquiring, "going to your car")
	driving := false
	var lastDrive, nearSince, lastCalm time.Time
	retryAt := time.Now()
	for {
		time.Sleep(orderTick)
		n, o, ok := orderAlive(id, key)
		if !ok {
			return
		}
		e, known := entityInfo(veh)
		if known && !e.Exists {
			completeCompanionOrder(id, key, false, "your car is gone (wrecked or removed by the game)")
			orderUndo(n, o)
			return
		}
		s := currentWorld()
		if s == nil {
			continue
		}
		p, here := s.ped(n.ID)
		if here && p.Dead {
			completeCompanionOrder(id, key, false, "they went down")
			return
		}
		// (2.5.5) a fight doesn't stop it: they break off (no joining in, no reacting to threats for a while) and keep
		// going for the car; the step they were on is asked again right after
		if here && (p.Combat || fightAroundNow(s)) && time.Since(lastCalm) > 12*time.Second {
			lastCalm = time.Now()
			bringCarBreakOff(n)
			if driving {
				lastDrive = time.Time{}
			} else {
				act("take_car", n, veh, "run")
				orderBusy(n, o.Deadline)
				retryAt = time.Now()
			}
		}
		atWheel, wrong := verifyVehicleDriver(n, veh)
		if wrong {
			sendCmd("ACT", "leave_vehicle", n.ID, noID, "")
			completeCompanionOrder(id, key, false, "got into another car than yours")
			orderUndo(n, o)
			return
		}
		if !atWheel {
			if driving { // pulled out, or got out
				completeCompanionOrder(id, key, false, "isn't at the wheel of your car any more")
				orderUndo(n, o)
				return
			}
			// (2.5.4) the get-in asked again now and then; right by the car and still not in: seated at the wheel
			if here && !p.Veh && known && e.Drv == "" && math.Hypot(p.X-e.X, p.Y-e.Y) <= 12 {
				if nearSince.IsZero() {
					nearSince = time.Now()
				} else if time.Since(nearSince) > 12*time.Second {
					sendCmd("ACT", "wheel_in", n.ID, veh, "")
					nearSince = time.Now()
				}
			} else {
				nearSince = time.Time{}
			}
			if time.Since(retryAt) > 15*time.Second {
				retryAt = time.Now()
				act("take_car", n, veh, "run")
				orderBusy(n, o.Deadline)
			}
			continue
		}
		if !driving {
			driving = true
			orderPhase(id, key, OrdExecuting, "driving your car to you")
		}
		cx, cy := e.X, e.Y
		if here {
			cx, cy = p.X, p.Y
		}
		if math.Hypot(cx-s.Player.X, cy-s.Player.Y) <= parkNearPlayer {
			sendCmd("ACT", "park", n.ID, noID, "")
			orderPhase(id, key, OrdAwaiting, "parking")
			time.Sleep(3 * time.Second)
			if atWheel, _ := verifyVehicleDriver(n, veh); !atWheel {
				completeCompanionOrder(id, key, false, "isn't at the wheel of your car any more")
				return
			}
			// (2.5.4) they stay at the wheel, waiting (as WaitInCar), until told to follow again (Come Back to Me,
			// ComeAlong) or you get in beside them
			sendCmd("ACT", "board_last_car", n.ID, noID, "")
			withNPC(key, func(x *NPC) { x.Waiting = true })
			registerPackage(n.ID, WaitPackage, 35, 0, true, "none", "player", "BringMyCar")
			completeCompanionOrder(id, key, true, "brought your car: waiting at the wheel")
			return
		}
		if time.Since(lastDrive) > 6*time.Second {
			lastDrive = time.Now()
			sendCmd("ACT", "drive_car", n.ID, noID, fmt.Sprintf("%.1f,%.1f,%.1f,10,fast", s.Player.X, s.Player.Y, s.Player.Z))
			orderBusy(n, o.Deadline)
		}
	}
}

// acquireWheel (2.5.4): wait for them to be at the wheel of veh. The get-in is asked again every 10 s; standing
// right by the car (12 m) for a while and still not in (a cigarette in hand, a refused door animation): seated at
// the wheel (getting into a car is the one placement allowed). false: the order ended (failed or otherwise).
func acquireWheel(id, key, veh string, limit time.Duration) bool {
	t0, again, near := time.Now(), time.Now(), time.Time{}
	for {
		time.Sleep(orderTick)
		n, o, ok := orderAlive(id, key)
		if !ok {
			return false
		}
		atWheel, wrong := verifyVehicleDriver(n, veh)
		if atWheel {
			return true
		}
		if wrong {
			sendCmd("ACT", "leave_vehicle", n.ID, noID, "")
			completeCompanionOrder(id, key, false, "got into another car than yours")
			return false
		}
		close := false
		if s := currentWorld(); s != nil {
			if p, here := s.ped(n.ID); here && !p.Veh {
				if e, ok := entityInfo(veh); ok && e.Exists && e.Drv == "" {
					close = math.Hypot(p.X-e.X, p.Y-e.Y) <= 12
				}
			}
		}
		switch {
		case close && near.IsZero():
			near = time.Now()
		case !close:
			near = time.Time{}
		}
		if !near.IsZero() && time.Since(near) > 12*time.Second {
			sendCmd("ACT", "wheel_in", n.ID, veh, "")
			near = time.Now() // once more after another 12 s at most
		} else if time.Since(again) > 10*time.Second {
			again = time.Now()
			act("take_car", n, veh, "walk")
		}
		if time.Since(t0) > limit {
			completeCompanionOrder(id, key, false, "couldn't get in at the wheel of your car")
			orderUndo(n, o)
			return false
		}
	}
}

// ---- Take the Wheel: DriveUsThere's seat swap (car stopped) and drive, to your waypoint

func execTakeWheel(id, key string) {
	n, o, ok := orderAlive(id, key)
	if !ok {
		return
	}
	veh := o.TargetVehicle
	s := currentWorld()
	if n.Waiting { // (2.5.4) waiting at the wheel after bringing the car: that wait is over, the order goes on
		withNPC(key, func(x *NPC) { x.Waiting = false })
		unregisterPackage(n.ID, WaitPackage)
	}
	if s != nil && !s.Player.Veh && veh != "" {
		if p, here := s.ped(n.ID); here && p.Veh && !(p.Drv && p.Vid == veh) {
			takeWheelOutOfSeat(id, key, n, p, veh) // (2.5.8) sitting in a car: over to the wheel of yours, or out of theirs
		}
		if atWheel, _ := verifyVehicleDriver(n, veh); !atWheel {
			// on foot: into the driver's seat of your car first (DrivePlayerCar)
			releaseForAction(n.ID, 90*time.Second)
			act("take_car", n, veh, "walk")
			orderPhase(id, key, OrdAcquiring, "getting in at the wheel of your car")
			if !acquireWheel(id, key, veh, 60*time.Second) {
				return
			}
		}
		orderBusy(n, o.Deadline)
		orderPhase(id, key, OrdExecuting, "at the wheel: get in beside them")
	}
	said := ""
	var boardAsked time.Time
	for {
		time.Sleep(orderTick)
		n, o, ok = orderAlive(id, key)
		if !ok {
			return
		}
		s := currentWorld()
		if s == nil {
			continue
		}
		p, here := s.ped(n.ID)
		if !here {
			continue
		}
		if p.Combat {
			orderPhase(id, key, OrdPaused, "paused: a fight")
			continue
		}
		together := s.Player.Veh && p.Veh && p.Inpv
		if s.Player.Veh && p.Veh && !p.Inpv && time.Since(boardAsked) > 12*time.Second {
			// (2.5.8) you drive, they sit in another car: out of it, and the follow loop seats them with you
			boardAsked = time.Now()
			stopCarFollow(key)
			sendCmd("ACT", "leave_vehicle", n.ID, noID, "")
			orderPhase(id, key, OrdAcquiring, "getting out to ride with you")
			continue
		}
		if !together {
			orderPhase(id, key, OrdExecuting, "waiting for you to get in the car with them")
			continue
		}
		if s.Player.Speed > 4 {
			if said != "stop" {
				said = "stop"
				uiToast(n.Name + " will take the wheel: stop the car")
			}
			orderPhase(id, key, OrdExecuting, "waiting for you to stop the car")
			continue
		}
		x, y, z, wp := waypointNow()
		if !wp {
			if said != "wp" {
				said = "wp"
				uiToast(n.Name + " takes the wheel once you set a waypoint")
			}
			orderPhase(id, key, OrdExecuting, "waiting for a destination: set a waypoint")
			continue
		}
		if z == 0 {
			z = s.Player.Z
		}
		dest := destName(x, y)
		orderSet(id, key, func(o *CompanionOrder) { o.Destination, o.DestinationName = &[3]float64{x, y, z}, dest })
		act("drive_us", n, "", fmt.Sprintf("%.1f,%.1f,%.1f", x, y, z))
		orderPhase(id, key, OrdAwaiting, "swapping seats")
		for i := 0; i < 8; i++ {
			time.Sleep(time.Second)
			if w := currentWorld(); w != nil {
				if q, ok := w.ped(n.ID); ok && q.Veh && q.Drv && q.Inpv && w.Player.Veh && !w.Player.Drv {
					completeCompanionOrder(id, key, true, "driving you to "+dest)
					return
				}
			}
		}
		completeCompanionOrder(id, key, false, "the seat swap didn't happen (the game didn't do it)")
		orderUndo(n, o)
		return
	}
}

// takeWheelOutOfSeat (2.5.8): Take the Wheel with you on foot and them sitting in a car. In your car as a passenger:
// over to the driver's seat (the game's own seat change, as SwitchSeat); in another car: out of it first, so the
// walk to yours (take_car) can start. Waits up to 10 s; acquireWheel goes on from wherever they are then.
func takeWheelOutOfSeat(id, key string, n NPC, p Ped, veh string) {
	inYours := p.Vid == veh
	stopCarFollow(key) // not their own car's follow loop putting them back in at its wheel meanwhile
	if inYours {
		sendCmd("ACT", "to_driver", n.ID, noID, "")
		orderPhase(id, key, OrdAcquiring, "moving over to the wheel of your car")
	} else {
		sendCmd("ACT", "leave_vehicle", n.ID, noID, "")
		orderPhase(id, key, OrdAcquiring, "getting out to take the wheel of your car")
	}
	for i := 0; i < 10; i++ {
		time.Sleep(time.Second)
		if _, _, ok := orderAlive(id, key); !ok {
			return
		}
		w := currentWorld()
		if w == nil {
			continue
		}
		q, ok := w.ped(n.ID)
		if !ok {
			continue
		}
		if inYours && q.Veh && q.Drv && q.Vid == veh || !inYours && !q.Veh {
			return
		}
	}
	if inYours { // the seat change didn't take (the driver's door side blocked): out, and in at the wheel from outside
		sendCmd("ACT", "leave_vehicle", n.ID, noID, "")
		time.Sleep(3 * time.Second)
	}
}

// recoverCompanionOrders: at the game's hello: orders from before ViceNet.exe restarted ended with it (none
// can have sold, paid or delivered anything); their companions are let go of the order's hold.
func recoverCompanionOrders() {
	ordMu.Lock()
	ordLoadLocked()
	l := ordRecover
	ordRecover = nil
	ordMu.Unlock()
	for _, o := range l {
		n, ok := personaByKey(o.CompanionKey)
		if !ok || n.ID == "" || !(n.Following || n.Guard) {
			continue
		}
		if o.Type == OrderBringMyCar || o.Type == OrderTakeWheel || o.Type == OrderMingle || o.Type == OrderSandbox {
			sendCmd("ACT", "unbusy", n.ID, noID, "")
		}
		docWrite("companion", fmt.Sprintf("%s: %s ended when ViceNet.exe stopped (nothing was lost)", n.Name, orderLabel[o.Type]))
	}
}

// orderNote: for that companion's prompt while an order runs (nothing when there's none).
func orderNote(id string) []string {
	n := npcSnapshot(id)
	if n.Key == "" {
		return nil
	}
	ordMu.Lock()
	o := ordActive[n.Key]
	var snap CompanionOrder
	if o != nil {
		snap = *o
	}
	ordMu.Unlock()
	if o == nil {
		return nil
	}
	if snap.Type == OrderMingle || snap.Type == OrderSandbox { // (2.5.8)
		return companionActivityNote(snap)
	}
	l := "RIGHT NOW you're on an order " + playerName() + " gave you: " + strings.ToLower(orderLabel[snap.Type])
	if snap.Phase != "" {
		l += " (" + snap.Phase + ")"
	}
	if snap.DestinationName != "" {
		l += ", to " + snap.DestinationName
	}
	return []string{l + "."}
}

// ---------------------------------------------------------------- the companions, for F3 and the API

type orderRow struct {
	Key, VNID, Name string
	Order           *CompanionOrder
	Dist            float64 // -1: not around (last known position)
	Where           string
}

func orderCompanions() []orderRow {
	s := currentWorld()
	var out []orderRow
	for _, n := range allNPCs() {
		if n.Deceased || !(n.Following || n.Guard) {
			continue
		}
		r := orderRow{Key: n.Key, VNID: n.VNID, Name: n.Name, Dist: -1}
		if s != nil {
			if p, ok := s.ped(n.ID); ok {
				r.Dist = s.distToPlayer(p)
			}
		}
		if r.Dist < 0 && n.LastPos != [3]float64{} {
			r.Where = describeLocation(n.LastPos[0], n.LastPos[1], 0)
		}
		if o, ok := getCompanionOrder(n.Key); ok {
			r.Order = &o
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func apiCompanionOrders(h func(string, func(http.ResponseWriter, *http.Request))) {
	h("GET /api/v1/companion-orders", func(w http.ResponseWriter, r *http.Request) {
		var comps []map[string]any
		for _, c := range orderCompanions() {
			comps = append(comps, map[string]any{"key": c.Key, "vn_id": c.VNID, "name": c.Name, "order": c.Order,
				"distance_m": c.Dist, "last_known": c.Where, "available": availableCompanionOrders(c.Key)})
		}
		ordMu.Lock()
		ordLoadLocked()
		hist := append([]CompanionOrder{}, ordHistory...)
		ordMu.Unlock()
		ok(w, map[string]any{"companions": comps, "history": hist, "types": orderTypes})
	})
	h("POST /api/v1/companion-orders", func(w http.ResponseWriter, r *http.Request) {
		body, err := readMap(r)
		if err != nil {
			fail(w, 400, "bad JSON")
			return
		}
		str := func(k string) string { s, _ := body[k].(string); return strings.TrimSpace(s) }
		who := firstNonEmpty(str("vn_id"), str("companion"), str("key"))
		o, err := startCompanionOrder(who, str("type"), OrderParameters{Vehicle: str("vehicle"), Source: "api", RequestID: str("request_id")})
		if err != nil {
			fail(w, 409, err.Error())
			return
		}
		ok(w, o)
	})
	h("POST /api/v1/companion-orders/{id}/cancel", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		ordMu.Lock()
		ordLoadLocked()
		key := ""
		if o, found := orderByID(id); found {
			key = o.CompanionKey
		}
		ordMu.Unlock()
		if key == "" || !cancelCompanionOrder(key, "cancelled from the API") {
			fail(w, 404, "no running order with that id")
			return
		}
		ok(w, map[string]any{"cancelled": id})
	})
}

// ---------------------------------------------------------------- the AI's actions

func init() {
	pkgDescs[CompanionOrderPackage] = "[ON AN ORDER] the player sent you to do something (an order): you're doing that, still their companion, and you come back to them after"
	m := time.Minute
	for _, e := range [][3]string{
		{"companion_order_started", "Companion order started", "A companion started an order the player gave them (Companion menu, F3, AI, API)."},
		{"companion_order_progress", "Companion order progress", "A companion's order moved on to its next step."},
		{"companion_order_paused", "Companion order paused", "A companion's order waits (a fight)."},
		{"companion_order_completed", "Companion order completed", "A companion finished an order (checked in the game)."},
		{"companion_order_failed", "Companion order failed", "A companion's order couldn't be done, and why."},
		{"companion_order_cancelled", "Companion order cancelled", "A companion's order was cancelled."},
		{"companion_returned", "Companion returned", "A companion told to come back is back with the player."},
		{"companion_vehicle_delivered", "Companion brought the car", "A companion drove the player's car to them (Bring My Car)."},
	} {
		schema(e[0], e[1], e[2], true, 5*m, "{{ text }}", sf("vn_id", "string", ""), sf("order_id", "string", ""), sf("order_type", "string", ""), sf("state", "string", ""))
		memTypeImportance[e[0]] = 0 // the order's memory is written once by the order itself
	}
	elig := func(p Ped, n NPC, s *Snapshot) bool { return (n.Following || p.Follower) && !p.Combat }
	eligAny := func(p Ped, n NPC, s *Snapshot) bool { return n.Following || p.Follower } // (2.5.5) Bring My Car: in a fight too
	orderAct := func(name, typ, desc, effect string) *ActionDef {
		return &ActionDef{Name: name, Category: "Companion", DefaultOn: true, Description: desc, Effect: effect,
			When: "following the player, not fighting", eligible: elig,
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				if _, err := startCompanionOrder(n.Key, typ, OrderParameters{Source: "ai"}); err != nil {
					prm["_failed"] = err.Error()
					return ""
				}
				return n.Name + " " + orderStartWords(n, typ)
			}}
	}
	cant := func(name, typ, what string) *ActionDef {
		return &ActionDef{Name: name, Category: "Companion", DefaultOn: true,
			Description: "The player asked you to " + what + ". You can't actually do that in this game: pick this and say in your line that it isn't something you can do here (" + unsupportedWhy[typ] + ")",
			Effect:      "nothing is done in the game: the order is refused with the reason", When: "following the player, not fighting", eligible: elig,
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				_, err := startCompanionOrder(n.Key, typ, OrderParameters{Source: "ai"})
				if err != nil {
					prm["_failed"] = err.Error()
				}
				return ""
			}}
	}
	bring := orderAct("CompanionBringMyCar", OrderBringMyCar, "The player asked you to go and get THEIR car and bring it to them (\"go get my car\", \"bring the car here\"): you walk to the car they last drove, drive it to them and park it next to them.",
		"walks to the player's last car (within 1/4 mi, nobody at its wheel), drives it to them and parks; never another car, never a spawned one; in a fight they break off and go for it")
	bring.eligible, bring.When = eligAny, "following the player (in a fight too)"
	actionDefs = append(actionDefs, bring,
		orderAct("CompanionTakeWheel", OrderTakeWheel, "The player wants you to drive their car with them riding (\"take the wheel\", \"you drive\"): riding with them, you swap seats once the car has stopped and drive to their waypoint; on foot, you get in at the wheel of their car first.",
			"the seat swap only with the car stopped (as DriveUsThere), then drives to the map waypoint; no waypoint: waits for one"),
		orderAct("CompanionComeBack", OrderComeBack, "The player told you to drop what you're doing and come back to them (\"come back\", \"get back here\", \"forget it, come with me\"): any order ends, you get out of your car and come to them.",
			"ends the order and following in their car, then follows the player again (come_along)"),
		cant("CompanionGrabLoot", OrderGrabLoot, "grab a bag and clear out a shop's loot"),
		cant("CompanionStoreBags", OrderStoreBags, "put bags in the trunk of their car"),
		cant("CompanionDriveToFence", OrderDriveToFence, "take the loot to a fence and sell it"),
		cant("CompanionSellStolenCar", OrderSellCar, "sell a stolen car"),
		cant("CompanionOrderMyCar", OrderOrderMyCar, "order their car through Scooter Bros"),
	)
	builtinRules["CompanionBringMyCar"] = "is_follower == true" // (2.5.5) in a fight too
	for _, a := range []string{"CompanionTakeWheel", "CompanionGrabLoot", "CompanionStoreBags", "CompanionDriveToFence", "CompanionSellStolenCar", "CompanionOrderMyCar"} {
		builtinRules[a] = "is_follower == true; is_in_combat == false"
	}
	builtinRules["CompanionComeBack"] = "is_follower == true; is_in_combat == false"
}

// bringCarBreakOff (2.5.5): a companion sent for your car in a fight stops fighting for 40 s (they don't join in or
// react to threats meanwhile; the order's busy hold keeps them on the job instead of pulled back to you).
func bringCarBreakOff(n NPC) {
	sendCmd("ACT", "calm_down", n.ID, noID, "40")
	docWrite("order", n.Name+": breaking off from the fight to bring your car")
}
