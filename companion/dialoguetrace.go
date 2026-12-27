package main

// (2.2.28) Dialogue profiling: every NPC line is timed stage by stage (from the moment the line was asked for:
// the prompt built, the first words from the model, the line shown, the voice asked for), kept for the last 300
// lines, with median / p90 / p95 per stage. GET /api/v1/dialogue/traces; the dashboard's Diagnostics page shows it.

import (
	"net/http"
	"sort"
	"sync"
	"time"
)

type turnTrace struct {
	ID      int64              `json:"id"`
	Speaker string             `json:"speaker"`
	Target  string             `json:"target"`
	Trigger string             `json:"trigger,omitempty"`
	Start   time.Time          `json:"start"`
	Stages  map[string]float64 `json:"stages_ms"` // stage -> ms since start
	order   []string
	Outcome string  `json:"outcome"` // spoken | dropped
	TotalMs float64 `json:"total_ms"`
	TurnID  string  `json:"turn_id,omitempty"` // (2.3.0) the inference turn (AI calls carry the same id)
	mu      sync.Mutex
}

var (
	traceMu   sync.Mutex
	traceID   int64
	traceRing []*turnTrace
)

// beginTrace: a line was asked for.
func beginTrace(speaker, target, trigger string) *turnTrace {
	traceMu.Lock()
	traceID++
	id := traceID
	traceMu.Unlock()
	return &turnTrace{ID: id, Speaker: npcName(speaker), Target: target, Trigger: truncate(trigger, 120), Start: time.Now(), Stages: map[string]float64{}}
}

// setTurn (2.3.0): the inference turn this line belongs to.
func (t *turnTrace) setTurn(id string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.TurnID = id
	t.mu.Unlock()
}

// mark: a stage was reached (the first time counts).
func (t *turnTrace) mark(stage string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, had := t.Stages[stage]; had {
		return
	}
	t.Stages[stage] = float64(time.Since(t.Start).Microseconds()) / 1000
	t.order = append(t.order, stage)
}

// finish: the turn is over; kept when it got as far as building a prompt (the early outs aren't lines).
func (t *turnTrace) finish() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.TotalMs = float64(time.Since(t.Start).Microseconds()) / 1000
	if _, ok := t.Stages["spoken"]; ok {
		t.Outcome = "spoken"
	} else {
		t.Outcome = "dropped"
	}
	_, built := t.Stages["prompt_built"]
	t.mu.Unlock()
	if !built {
		return
	}
	traceMu.Lock()
	traceRing = append(traceRing, t)
	if len(traceRing) > 300 {
		traceRing = traceRing[len(traceRing)-300:]
	}
	traceMu.Unlock()
}

type stageStat struct {
	N      int     `json:"n"`
	Median float64 `json:"median_ms"`
	P90    float64 `json:"p90_ms"`
	P95    float64 `json:"p95_ms"`
}

func pct(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	i := int(p*float64(len(v)-1) + 0.5)
	return v[i]
}

// traceStats: per stage, over the kept lines that were spoken.
func traceStats() map[string]stageStat {
	traceMu.Lock()
	ring := append([]*turnTrace(nil), traceRing...)
	traceMu.Unlock()
	vals := map[string][]float64{}
	for _, t := range ring {
		t.mu.Lock()
		if t.Outcome == "spoken" {
			for k, v := range t.Stages {
				vals[k] = append(vals[k], v)
			}
			vals["total"] = append(vals["total"], t.TotalMs)
		}
		t.mu.Unlock()
	}
	out := map[string]stageStat{}
	for k, v := range vals {
		sort.Float64s(v)
		out[k] = stageStat{N: len(v), Median: pct(v, .5), P90: pct(v, .9), P95: pct(v, .95)}
	}
	return out
}

func webDialogueTraces(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/dialogue/traces", func(w http.ResponseWriter, r *http.Request) {
		traceMu.Lock()
		n := len(traceRing)
		from := n - 50
		if from < 0 {
			from = 0
		}
		var recent []map[string]any
		for i := n - 1; i >= from; i-- {
			t := traceRing[i]
			t.mu.Lock()
			recent = append(recent, map[string]any{"id": t.ID, "speaker": t.Speaker, "target": t.Target, "trigger": t.Trigger,
				"start": t.Start, "stages_ms": t.Stages, "order": append([]string(nil), t.order...), "outcome": t.Outcome, "total_ms": t.TotalMs})
			t.mu.Unlock()
		}
		traceMu.Unlock()
		writeJSON(w, map[string]any{"stats": traceStats(), "recent": recent,
			"stages": []string{"prompt_built", "first_words", "spoken", "voice_requested", "total"}})
	})
}
