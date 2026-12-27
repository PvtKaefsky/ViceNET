package main

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

// Scene inventory (1.5): a second vision pass lists the objects, goods and readable prices around the player
// (counters, shelves, machines, menus, rental boards...). Kept per spot (an interior, or a 60 m cell outside)
// and merged over visits, so NPCs know what's around them: "Things around here".

type SceneItem struct {
	Name  string `json:"name"`
	What  string `json:"what"`
	Use   string `json:"use"`
	Price string `json:"price"`
}

type sceneInv struct {
	Items []SceneItem
	Signs []string
	At    time.Time
	Place string
}

var (
	invMu   sync.Mutex
	invs    = map[string]*sceneInv{}
	invBusy bool
)

func spotKey(x, y float64, interior int64) string {
	if interior != 0 {
		return fmt.Sprintf("int:%d", interior)
	}
	return fmt.Sprintf("%d:%d", int(math.Floor(x/60)), int(math.Floor(y/60)))
}

// inventoryScene (2.2.61): no request of its own any more: the inventory comes from OmniSight's one structured
// answer (ingestFrameInventory). Kept for callers: it takes the newest frame in.
func inventoryScene(_ []byte, _ string, _ bool) {
	if f, ok := latestFrame(); ok {
		ingestFrameInventory(f)
	}
}

// sceneItemsFor: what an NPC standing here knows is around them (for prompts).
func sceneItemsFor(id string) string {
	s := currentWorld()
	if s == nil {
		return ""
	}
	x, y, in := s.Player.X, s.Player.Y, s.Player.Interior
	if p, ok := s.ped(id); ok {
		x, y = p.X, p.Y
		if p.Int != nil && *p.Int > 0 {
			in = *p.Int
		}
		if math.Hypot(p.X-s.Player.X, p.Y-s.Player.Y) > 90 {
			in = 0
		}
	}
	invMu.Lock()
	defer invMu.Unlock()
	inv := invs[spotKey(x, y, in)]
	if inv == nil || len(inv.Items) == 0 {
		return ""
	}
	var b strings.Builder
	var buy, rest []string
	for _, it := range inv.Items {
		t := it.Name
		if it.What != "" {
			t += " (" + it.What + ")"
		}
		if it.Price != "" {
			t += " " + it.Price
		}
		if it.Use == "buy" || it.Use == "rent" || it.Price != "" {
			buy = append(buy, t+" ["+firstNonEmpty(it.Use, "buy")+"]")
		} else {
			rest = append(rest, t)
		}
	}
	if len(buy) > 0 {
		b.WriteString("For sale or rent here: " + strings.Join(buy, "; ") + ".\n")
	}
	if len(rest) > 0 {
		b.WriteString("Around you: " + strings.Join(rest, "; ") + ".\n")
	}
	if len(inv.Signs) > 0 {
		b.WriteString("Signs you can see: " + strings.Join(inv.Signs, " | ") + ".\n")
	}
	return strings.TrimSpace(b.String())
}

func sceneInventoryStatus() []map[string]any {
	invMu.Lock()
	defer invMu.Unlock()
	var out []map[string]any
	for k, v := range invs {
		out = append(out, map[string]any{"spot": k, "place": v.Place, "items": v.Items, "signs": v.Signs, "at": v.At})
	}
	return out
}
