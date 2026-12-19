package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"
)

// (2.1.60) What your businesses make. Each day (when the game's day changes):
//   - employed and partners make money: what they make a day (set when hired; worked out from the pay when left
//     blank) times their training (+25% a level, up to level 5);
//   - sworn staff (butlers, maids, janitors) make nothing;
//   - now and then a bad day at a place costs part of it, with a reason written to fit the place and an entry in
//     the work log of the people it happened to (not everyone, not every day);
//   - partners get their cut (%) of what they made, onto their balance;
//   - the rest stays with the manager of the place (the ledger), until you go to them and collect it
//     (CollectEarnings: a form, then it goes into your bank).
// TrainEmployee: training costs $500 times their level and raises what they make.

type Ledger struct {
	Place   string        `json:"place"`
	Balance int           `json:"balance"`
	Entries []LedgerEntry `json:"entries"`
}

type LedgerEntry struct {
	Day    string `json:"day"`
	Kind   string `json:"kind"` // made | loss | cut | collected
	Amount int    `json:"amount"`
	Note   string `json:"note"`
}

type WorkEntry struct {
	Day   string `json:"day"`
	Key   string `json:"key"`
	Name  string `json:"name"`
	Place string `json:"place"`
	Text  string `json:"text"`
	Loss  int    `json:"loss"`
}

func termsLabel(t string) string {
	switch t {
	case "partner":
		return "Partnership"
	case "sworn":
		return "Sworn"
	}
	return "Employed"
}

func termsKey(label string) string {
	switch strings.ToLower(label) {
	case "partnership", "partner":
		return "partner"
	case "sworn":
		return "sworn"
	}
	return "employed"
}

// makesADay: what they make a day now (0 for sworn).
func (e Employee) makesADay() int {
	if e.Terms == "sworn" {
		return 0
	}
	base := e.Output
	if base <= 0 {
		if e.Terms == "partner" {
			base = 400
		} else {
			base = int(math.Max(150, float64(e.Pay*2)))
		}
	}
	lv := e.Level
	if lv < 1 {
		lv = 1
	}
	return int(float64(base) * (1 + 0.25*float64(lv-1)))
}

func ledgerLocked(place string) *Ledger {
	k := strings.ToLower(place)
	l := staff.Ledgers[k]
	if l == nil {
		l = &Ledger{Place: place}
		staff.Ledgers[k] = l
	}
	return l
}

func (l *Ledger) add(day, kind string, amt int, note string) {
	l.Entries = append(l.Entries, LedgerEntry{day, kind, amt, note})
	if len(l.Entries) > 300 {
		l.Entries = l.Entries[len(l.Entries)-300:]
	}
}

// placeManager: the manager of a place (the one marked; else the first hired there).
func placeManager(place string) (Employee, bool) {
	var first *Employee
	for _, e := range activeEmployees() {
		if !strings.EqualFold(e.WorkName, place) {
			continue
		}
		if e.Manager {
			return e, true
		}
		if first == nil || e.HiredAt.Before(first.HiredAt) {
			c := e
			first = &c
		}
	}
	if first == nil {
		return Employee{}, false
	}
	return *first, true
}

// setManager: they manage their place; nobody else there does.
func setManagerLocked(key string) {
	e := staff.Employees[key]
	if e == nil {
		return
	}
	for _, x := range staff.Employees {
		if strings.EqualFold(x.WorkName, e.WorkName) {
			x.Manager = x.Key == key
		}
	}
}

// businessDay: the day's earnings at every place (called once per game day, after the wages).
func businessDay(day string) {
	byPlace := map[string][]Employee{}
	for _, e := range activeEmployees() {
		if e.makesADay() > 0 {
			byPlace[e.WorkName] = append(byPlace[e.WorkName], e)
		}
	}
	for place, es := range byPlace {
		made := 0
		for _, e := range es {
			made += e.makesADay()
		}
		if made <= 0 {
			continue
		}
		// a bad day now and then
		loss, reason := 0, ""
		var hit []Employee
		if rand.Float64() < 0.18 {
			loss = int(float64(made) * (0.15 + rand.Float64()*0.45))
			n := 1 + rand.Intn(2)
			perm := rand.Perm(len(es))
			for i := 0; i < n && i < len(perm); i++ {
				hit = append(hit, es[perm[i]])
			}
			reason = badDayReason(place, es, hit, loss)
		}
		keep := float64(made-loss) / float64(made)
		staffMu.Lock()
		l := ledgerLocked(place)
		l.add(day, "made", made, fmt.Sprintf("%d working", len(es)))
		if loss > 0 {
			l.add(day, "loss", -loss, reason)
		}
		net := made - loss
		var cuts []struct {
			key string
			amt int
		}
		for _, e := range es {
			if e.Terms == "partner" && e.Cut > 0 {
				c := int(float64(e.makesADay()) * keep * float64(e.Cut) / 100)
				if c > 0 {
					net -= c
					l.add(day, "cut", -c, e.Name+"'s "+strconv.Itoa(e.Cut)+"% (partner)")
					cuts = append(cuts, struct {
						key string
						amt int
					}{e.Key, c})
				}
			}
		}
		l.Balance += net
		for _, h := range hit {
			staff.WorkLog = append(staff.WorkLog, WorkEntry{Day: day, Key: h.Key, Name: h.Name, Place: place, Text: reason, Loss: loss / len(hit)})
		}
		if len(staff.WorkLog) > 400 {
			staff.WorkLog = staff.WorkLog[len(staff.WorkLog)-400:]
		}
		saveStaffLocked()
		staffMu.Unlock()
		for _, c := range cuts {
			amt := c.amt
			withNPC(c.key, func(x *NPC) { x.Bucked += amt })
			addMemory(c.key, fmt.Sprintf("Your partner's cut for the day came in: $%d.", amt))
		}
		for _, h := range hit {
			addMemory(h.Key, "A bad day at work at "+place+": "+reason)
		}
		if loss > 0 {
			noticeInfo("", place, fmt.Sprintf("A bad day: $%d lost (%s).", loss, truncate(reason, 90)))
		}
		docWrite("staff", fmt.Sprintf("%s %s: made $%d, lost $%d, kept $%d", day, place, made, loss, net))
	}
}

// badDayReason: why the money was lost, written to fit the place and the people it happened to.
func badDayReason(place string, es, hit []Employee, loss int) string {
	var roles, who []string
	for _, e := range es {
		roles = append(roles, e.Role+" ("+e.Desc+")")
	}
	for _, h := range hit {
		who = append(who, h.Name+" the "+h.Role)
	}
	prompt := fmt.Sprintf(`A business in Vice City (GTA VI): %s. The staff: %s. Today something went wrong there that cost $%d, and it involved %s. Write the reason, specific and believable for this kind of place and these people (a supplier shorted them, a fight scared customers off, a cop shakedown, equipment broke, someone skimmed, bad weather, a rival undercut them...). One sentence, plain, no quotes. Answer only JSON: {"reason":"..."}`,
		place, strings.Join(roles, "; "), loss, strings.Join(who, " and "))
	out, err := chat("default", withLang([]Msg{{Role: "user", Content: prompt}}), "IntelEngine")
	if err == nil {
		var r struct {
			Reason string `json:"reason"`
		}
		if json.Unmarshal([]byte(looseJSON(out)), &r) == nil && strings.TrimSpace(r.Reason) != "" {
			return strings.TrimSpace(r.Reason)
		}
	}
	fallback := []string{"a delivery came up short and had to be paid for anyway", "a fight out front scared the customers off for the night", "equipment broke down and the place lost half the day", "someone's register came up short at closing"}
	return who[0] + ": " + fallback[rand.Intn(len(fallback))]
}

// giveToPlayer: money into the player's bank (PAYIN); the same answers as takeFromPlayer.
var giveToPlayer = func(amount int) int {
	for !gameActive() {
		if !isConnected() {
			return payFailed
		}
		time.Sleep(200 * time.Millisecond)
	}
	req, ch := newReq()
	sendCmd("PAYIN", req, strconv.Itoa(amount))
	return awaitPay(ch, 30*time.Second, 200*time.Millisecond, gameActive, func() bool {
		worldMu.RLock()
		defer worldMu.RUnlock()
		return connected
	})
}

func collectForm(n NPC) {
	e, ok := employeeOf(n.ID)
	if !ok {
		return
	}
	staffMu.Lock()
	bal := ledgerLocked(e.WorkName).Balance
	staffMu.Unlock()
	f := &formDef{
		Title: "Collect from " + e.WorkName,
		Fields: []formField{
			{Key: "info", Label: "Kept by", Kind: "info", Value: e.Name + " (manager)"},
			{Key: "bal", Label: "Takings", Kind: "info", Value: fmt.Sprintf("$%d", bal)},
		},
		OnDone: func(btn int, _ *formDef) {
			if btn == 2 {
				return
			}
			if btn == 1 {
				addMemory(e.Key, playerName()+" came for the takings, then left them with you for now.")
				return
			}
			staffMu.Lock()
			l := ledgerLocked(e.WorkName)
			amt := l.Balance
			staffMu.Unlock()
			if amt <= 0 {
				noticeInfo("", e.WorkName, "Nothing to collect.")
				return
			}
			r := giveToPlayer(amt)
			if r != payDone && r != payLedger {
				noticeInfo("", e.WorkName, fmt.Sprintf("The $%d couldn't be put in your bank: it stays with %s.", amt, e.Name))
				return
			}
			day := ""
			if s := currentWorld(); s != nil {
				day = fmt.Sprintf("%04d-%02d-%02d", s.Clock.Yr, s.Clock.Mon, s.Clock.Day)
			}
			staffMu.Lock()
			l = ledgerLocked(e.WorkName)
			l.Balance -= amt
			l.add(day, "collected", -amt, "collected by "+playerName()+" from "+e.Name)
			saveStaffLocked()
			staffMu.Unlock()
			addMemory(e.Key, fmt.Sprintf("You handed %s the takings from %s: $%d.", playerName(), e.WorkName, amt))
			where := "into your bank"
			if r == payLedger {
				where = "(ViceNet's ledger: this game build's money can't be changed)"
			}
			noticeInfo("", e.WorkName, fmt.Sprintf("$%d collected from %s %s.", amt, e.Name, where))
		},
	}
	openForm(f)
}

func trainForm(n NPC) {
	e, ok := employeeOf(n.ID)
	if !ok {
		return
	}
	lv := e.Level
	if lv < 1 {
		lv = 1
	}
	if lv >= 5 {
		noticeInfo("", "Training", e.Name+" is fully trained already (level 5).")
		return
	}
	cost := 500 * lv
	nxt := e
	nxt.Level = lv + 1
	f := &formDef{
		Title: "Train " + e.Name,
		Fields: []formField{
			{Key: "info", Label: "Now", Kind: "info", Value: fmt.Sprintf("level %d, makes $%d a day", lv, e.makesADay())},
			{Key: "after", Label: "After", Kind: "info", Value: fmt.Sprintf("level %d, makes $%d a day", lv+1, nxt.makesADay())},
			{Key: "cost", Label: "Cost", Kind: "info", Value: fmt.Sprintf("$%d (from your money)", cost)},
		},
		OnDone: func(btn int, _ *formDef) {
			if btn != 0 {
				return
			}
			r := takeFromPlayer(cost)
			if r != payDone && r != payLedger {
				why := "the payment didn't go through"
				if r == payShort {
					why = "you don't have that much"
				}
				noticeInfo("", "Training", "Not trained: "+why+".")
				return
			}
			staffMu.Lock()
			if x := staff.Employees[e.Key]; x != nil {
				x.Level = lv + 1
				saveStaffLocked()
			}
			staffMu.Unlock()
			addMemory(e.Key, fmt.Sprintf("%s paid for your training: you're better at your job as %s now (level %d).", playerName(), e.Role, lv+1))
			noticeInfo("", "Training", fmt.Sprintf("%s is level %d: makes $%d a day now.", e.Name, lv+1, nxt.makesADay()))
		},
	}
	openForm(f)
}

func ledgerRows() []Ledger {
	staffMu.Lock()
	defer staffMu.Unlock()
	var out []Ledger
	for _, l := range staff.Ledgers {
		c := *l
		c.Entries = append([]LedgerEntry(nil), l.Entries...)
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Place < out[j].Place })
	return out
}

func workLogRows() []WorkEntry {
	staffMu.Lock()
	defer staffMu.Unlock()
	out := append([]WorkEntry(nil), staff.WorkLog...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Day > out[j].Day })
	return out
}

func init() {
	actionDefs = append(actionDefs,
		&ActionDef{Name: "CollectEarnings", Category: "Work", DefaultOn: true,
			Description: "As the manager of one of the player's places: the player asks you for the takings (\"what've we made?\", \"hand over the money\"). A form opens for them to take it.",
			Effect:      "the player gets the form to collect what you're keeping from the place; it goes into their bank", When: "you manage one of the player's places and are keeping money for it (2.1.60)",
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				e, ok := employeeOf(n.ID)
				if !ok {
					return false
				}
				m, ok := placeManager(e.WorkName)
				if !ok || m.Key != e.Key {
					return false
				}
				staffMu.Lock()
				defer staffMu.Unlock()
				l := staff.Ledgers[strings.ToLower(e.WorkName)]
				return l != nil && l.Balance > 0
			},
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				go collectForm(n)
				return "the form to collect the takings is open"
			}},
		&ActionDef{Name: "TrainEmployee", Category: "Work", DefaultOn: true,
			Description: "The player puts you through training to get better at your job (\"I'm sending you to get trained\", \"let's level you up\").",
			Effect:      "the player gets the training form ($500 times your level; you make more after)", When: "you work for the player, not as sworn staff, below level 5 (2.1.60)",
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				e, ok := employeeOf(n.ID)
				return ok && e.Terms != "sworn" && e.Level < 5
			},
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				go trainForm(n)
				return "the training form is open"
			}},
	)
}
