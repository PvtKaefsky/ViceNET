package main

// (2.4.1) A line changed or deleted on the dashboard (an NPC profile's conversation) is changed or deleted
// everywhere ViceNet kept it, not only in that profile: the conversation log (the Conversations page, and "what was
// said around you" in everyone's prompts), the Live feed, the event history and working memory (what people saw
// happen), and the history of everyone who overheard it. A line is the same line when its words are the same and it
// was said within two minutes of the profile's copy. Memories and diary entries already written from it are the
// NPC's own (edit them on the profile's Memories and Diary).

import (
	"strings"
	"time"
)

const amendWindow = 2 * time.Minute

func amendClose(a, b time.Time) bool {
	d := a.Sub(b)
	return d < amendWindow && d > -amendWindow
}

// amendText: s with the old words replaced (true when they were there).
func amendText(s, old, new string) (string, bool) {
	if old == "" || !strings.Contains(s, old) {
		return s, false
	}
	return strings.Replace(s, old, new, 1), true
}

// amendLine: the line said at `at` with these words is now `new` (del: gone). skipKey: the profile already done.
// Returns how many copies changed.
func amendLine(skipKey string, at time.Time, old, new string, del bool) int {
	old = strings.TrimSpace(old)
	if old == "" {
		return 0
	}
	n := 0
	// the conversation log
	dlgMu.Lock()
	keep := dlg[:0:0]
	for _, d := range dlg {
		if amendClose(d.Time, at) && strings.TrimSpace(d.Text) == old {
			n++
			if del {
				continue
			}
			d.Text = new
		}
		keep = append(keep, d)
	}
	dlg = keep
	dlgMu.Unlock()
	// the event history (and the events' words in working memory)
	evMu.Lock()
	ek := events[:0:0]
	for _, e := range events {
		if amendClose(e.Time, at) {
			if t, ok := amendText(e.Text, old, new); ok {
				n++
				if del {
					continue
				}
				e.Text = t
				if e.Data != nil {
					if s, _ := e.Data["dialogue"].(string); strings.TrimSpace(s) == old {
						e.Data["dialogue"] = new
					}
				}
			}
		}
		ek = append(ek, e)
	}
	events = ek
	evMu.Unlock()
	wmMu.Lock()
	for k, l := range wm {
		out := l[:0:0]
		for _, x := range l {
			if amendClose(x.At, at) {
				if t, ok := amendText(x.Text, old, new); ok {
					n++
					if del {
						continue
					}
					x.Text = t
				}
			}
			out = append(out, x)
		}
		wm[k] = out
	}
	wmMu.Unlock()
	// the Live feed (its times are clock times of today)
	hubMu.Lock()
	fk := feed[:0:0]
	feedChanged := false
	for _, it := range feed {
		ft, err := time.ParseInLocation("15:04:05", it.Time, time.Local)
		near := err == nil
		if near {
			y, m, d := at.Date()
			ft = time.Date(y, m, d, ft.Hour(), ft.Minute(), ft.Second(), 0, time.Local)
			near = amendClose(ft, at)
		}
		if near {
			if t, ok := amendText(it.Text, old, new); ok {
				n++
				feedChanged = true
				if del {
					continue
				}
				it.Text = t
			}
		}
		fk = append(fk, it)
	}
	feed = fk
	hubMu.Unlock()
	if feedChanged {
		broadcast("feed_reset", nil) // open dashboards fetch the feed again
	}
	// everyone else who has it in their history (the people who overheard it: "... (to X)")
	match := func(l Line) bool {
		return amendClose(l.Time, at) && (strings.TrimSpace(l.Text) == old || strings.HasPrefix(l.Text, old+" (to "))
	}
	keys := npcKeysWhere(func(x *NPC) bool {
		if x.Key == skipKey {
			return false
		}
		for _, l := range x.History {
			if match(l) {
				return true
			}
		}
		return false
	})
	for _, k := range keys {
		withNPC(k, func(x *NPC) {
			out := x.History[:0:0]
			cut := 0
			for i, l := range x.History {
				if match(l) {
					n++
					if del {
						if i < x.Summarized {
							cut++
						}
						continue
					}
					l.Text = new + strings.TrimPrefix(l.Text, old)
				}
				out = append(out, l)
			}
			x.History = out
			x.Summarized -= cut
		})
	}
	if len(keys) > 0 {
		go saveNPCStore()
	}
	return n
}
