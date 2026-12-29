package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type pathTraceEntry struct {
	ID          string    `json:"id"`
	Actor       string    `json:"actor,omitempty"`
	Name        string    `json:"name"`
	To          string    `json:"to,omitempty"`
	Owner       string    `json:"owner"`
	Event       string    `json:"event"`
	Task        string    `json:"task"`
	Request     uint32    `json:"request"`
	MS          int64     `json:"ms"`
	RouteResult int       `json:"routeResult"`
	Separated   int       `json:"separated"`
	X           float64   `json:"x"`
	Y           float64   `json:"y"`
	Z           float64   `json:"z"`
	GoalX       float64   `json:"goalX"`
	GoalY       float64   `json:"goalY"`
	GoalZ       float64   `json:"goalZ"`
	Speed       float64   `json:"speed"`
	At          time.Time `json:"at"`
}

var pathTrace = struct {
	sync.Mutex
	entries [4096]pathTraceEntry
	next    int
	count   int
}{}

func onPathTrace(line []byte) {
	var event pathTraceEntry
	if json.Unmarshal(line, &event) != nil || event.ID == "" || event.Owner == "" {
		return
	}
	n := npcSnapshot(event.ID)
	event.Actor, event.Name, event.At = n.Key, firstNonEmpty(n.Name, event.ID), time.Now()
	pathTrace.Lock()
	pathTrace.entries[pathTrace.next] = event
	pathTrace.next = (pathTrace.next + 1) % len(pathTrace.entries)
	pathTrace.count = min(pathTrace.count+1, len(pathTrace.entries))
	pathTrace.Unlock()
	if event.Event == "issue" {
		docWrite("path", fmt.Sprintf("%s %s/%s [%d] %.2f,%.2f,%.2f -> %.2f,%.2f,%.2f target=%s speed=%.2f route=%d separated=%t",
			event.Name, event.Owner, event.Task, event.Request, event.X, event.Y, event.Z, event.GoalX, event.GoalY, event.GoalZ, event.To, event.Speed, event.RouteResult, event.Separated != 0))
	}
}

func pathTraceEntries(query string) []pathTraceEntry {
	query = strings.ToLower(strings.TrimSpace(query))
	pathTrace.Lock()
	defer pathTrace.Unlock()
	out := make([]pathTraceEntry, 0, pathTrace.count)
	for i := 0; i < pathTrace.count; i++ {
		entry := pathTrace.entries[(pathTrace.next+len(pathTrace.entries)-1-i)%len(pathTrace.entries)]
		if query == "" || strings.Contains(strings.ToLower(entry.Name), query) ||
			strings.EqualFold(entry.ID, query) || strings.EqualFold(entry.Actor, query) ||
			strings.EqualFold(strings.TrimPrefix(entry.Actor, "vn:"), query) {
			out = append(out, entry)
		}
	}
	return out
}

func webPathTrace(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/navigation/trace", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("download") == "1" {
			w.Header().Set("Content-Disposition", `attachment; filename="vicenet-path-trace.json"`)
		}
		writeJSON(w, map[string]any{"entries": pathTraceEntries(r.URL.Query().Get("npc"))})
	})
}
