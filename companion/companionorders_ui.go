package main

// (2.5.3) F3 > Companion Orders: every companion (near or far, in another car, out of the menu's reach), the order
// they're on and how far it got, where they are, and every order with why it can't be done now. Picked by the
// companion's record (key / VNID), never by a game handle. The rows are worked out outside the drawing (it never
// waits on the game) and kept here.

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

var (
	ordUIRows     []orderRow
	ordUIText     []string
	ordUIPickKey  string
	ordUIPickName string
	ordUIPick     []OrderAvailability
	ordUICancel   bool // the pick page's last row cancels their order
	ordUIPickText []string
	ordUIBusy     atomic.Bool
	ordUIAt       atomic.Int64
)

func orderDistWords(m float64) string {
	ft := m * 3.28084
	if ft < 528 {
		return fmt.Sprintf("%.0f ft", ft)
	}
	return fmt.Sprintf("%.1f mi", m/1609.34)
}

// refreshOrderRows: worked out now (outside uiMu: it may ask the game).
func refreshOrderRows() {
	rows := orderCompanions()
	var text []string
	for _, r := range rows {
		what := "no order"
		if r.Order != nil {
			what = orderLabel[r.Order.Type]
			if r.Order.Phase != "" {
				what += ": " + r.Order.Phase
			}
		}
		where := firstNonEmpty(r.Where, "not around")
		if r.Dist >= 0 {
			where = orderDistWords(r.Dist)
		}
		text = append(text, fmt.Sprintf("%s  -  %s  -  %s", r.Name, what, where))
	}
	uiMu.Lock()
	key := ordUIPickKey
	uiMu.Unlock()
	var pick []OrderAvailability
	var ptext []string
	cancel, name := false, ""
	if key != "" {
		pick = availableCompanionOrders(key)
		for _, a := range pick {
			if a.Available {
				ptext = append(ptext, a.Label)
			} else {
				ptext = append(ptext, a.Label+"  (can't: "+shortWhy(a.Why)+")")
			}
		}
		if o, ok := getCompanionOrder(key); ok {
			cancel = true
			ptext = append(ptext, "Cancel: "+orderLabel[o.Type])
		}
		if n, ok := personaByKey(key); ok {
			name = n.Name
		}
	}
	uiMu.Lock()
	ordUIRows, ordUIText = rows, text
	ordUIPick, ordUIPickText, ordUICancel, ordUIPickName = pick, ptext, cancel, name
	for _, p := range []page{pgOrders, pgOrderPick} {
		n := len(ordUIText)
		if p == pgOrderPick {
			n = len(ordUIPickText)
		}
		if cursor[p] >= n && n > 0 {
			cursor[p] = n - 1
		}
	}
	uiMu.Unlock()
	ordUIAt.Store(time.Now().UnixMilli())
	uiDirty()
}

// refreshOrderRowsSoon: from the snapshots, every 2 s at most, in the background.
func refreshOrderRowsSoon() {
	if time.Since(time.UnixMilli(ordUIAt.Load())) < 2*time.Second || !ordUIBusy.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer ordUIBusy.Store(false)
		refreshOrderRows()
	}()
}

// orderRowsText: the rows of either page (caller holds uiMu).
func orderRowsText(p page) []string {
	if p == pgOrderPick {
		return ordUIPickText
	}
	if len(ordUIText) == 0 {
		return []string{"Nobody is with you right now"}
	}
	return ordUIText
}

func keyOrders(p page, vk int) {
	uiMu.Lock()
	n := len(ordUIText)
	if p == pgOrderPick {
		n = len(ordUIPickText)
	}
	uiMu.Unlock()
	keyList(p, n, vk, func(i int) {
		if p == pgOrders {
			uiMu.Lock()
			key := ""
			if i < len(ordUIRows) {
				key = ordUIRows[i].Key
			}
			ordUIPickKey = key
			cursor[pgOrderPick] = 0
			uiMu.Unlock()
			if key != "" {
				refreshOrderRows()
				push(pgOrderPick)
			}
			return
		}
		uiMu.Lock()
		key, pick, cancel := ordUIPickKey, ordUIPick, ordUICancel
		uiMu.Unlock()
		switch {
		case i < len(pick):
			a := pick[i]
			if !a.Available {
				uiToast(a.Label + ": " + shortWhy(a.Why))
				break
			}
			if _, err := startCompanionOrder(key, a.Type, OrderParameters{Source: "f3"}); err != nil {
				uiToast(a.Label + ": " + shortWhy(err.Error()))
			}
		case i == len(pick) && cancel:
			if cancelCompanionOrder(key, "cancelled from the F3 menu") {
				uiToast("Order cancelled")
			}
		}
		go refreshOrderRows()
	})
}

// drawOrders: the panel above the text box (caller holds uiMu). Returns its top.
func drawOrders(f *frame, p page, bx, bw, by float64) float64 {
	rows := orderRowsText(p)
	title, hint := "Companion Orders", "Enter: their orders  -  Backspace: back"
	if p == pgOrderPick {
		title, hint = "Orders: "+firstNonEmpty(ordUIPickName, "?"), "Enter: do it  -  Backspace: back"
	}
	n := len(rows)
	if n == 0 {
		n = 1
	}
	top := by - 0.036 - 0.045 - float64(n)*rowH - 0.012
	f.rect(bx, top, bw, 0.045, colHeader)
	f.rect(bx, top+0.045-0.003, bw, 0.003, colAccent)
	f.textB(bx+0.012, top+0.010, 0.022, 0xFFFFFFFF, 0, title)
	f.text(bx+bw-0.012, top+0.013, smallS, 0xFFFFFFFF, 2, hint)
	y := top + 0.045
	f.rect(bx, y, bw, float64(n)*rowH+0.012, colBody)
	for i, r := range rows {
		ry := y + 0.006 + float64(i)*rowH
		if cursor[p] == i {
			f.rect(bx, ry, bw, rowH, colSel)
		}
		c := uint32(colText)
		if strings.Contains(r, "(can't:") {
			c = colDim
		}
		f.text(bx+0.012, ry+0.006, txtSz, c, 0, truncate(r, 96))
	}
	return top
}
