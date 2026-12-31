package main

// (2.3.0) One coordinated inference layer around the existing chat/stream calls:
//
//   - Scheduling. Every AI call is admitted by priority: 0 a reply to the player, 1 something they're waiting on
//     (a visitor's purpose, a quest or business-visit talk, a companion reacting), 2 ordinary NPC talk, 3 background
//     work (memories, diaries, bios, IntelEngine planning). Background calls never start while the player is waiting
//     for a reply, and on a local server with one slot (LM Studio, Ollama, llama.cpp, KoboldCpp) they wait for a
//     real idle moment. A deadline never lets a background call jump the queue: it just stays deferred.
//   - Cancellation. Calls take a context: a superseded turn, a dead speaker, a newer line from the player or a
//     stalled route cancels the request and closes its stream.
//   - Routing. Each route (provider, model, upstream provider where OpenRouter reports one) keeps rolling numbers from
//     real calls only (time to first words, tokens a second, failures, 429s, stalls) and a health state: healthy,
//     degraded, cooldown, recovering. OpenRouter requests for dialogue ask for a fast upstream for the SAME model
//     (provider.sort, preferred latency/throughput, an optional price ceiling, and upstreams in cooldown ignored).
//   - Sequential failover for a turn. One request at a time: if it produces nothing usable by the first-words
//     timeout (adaptive to how that route usually does), or stalls mid-stream, it's cancelled and one replacement
//     goes out (the configured fallback route if there is one and it's healthy, else the same model with the slow
//     upstream ignored). Never two requests for the same turn at once; a turn has one attempt budget, shared with
//     guardrails, and one deadline.
//
// Nothing here goes into a prompt: health, timing and routing are the application's business, not the NPC's.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ---------------------------------------------------------------- priorities and the scheduler

const (
	PrioPlayer     = 0
	PrioImportant  = 1
	PrioNormal     = 2
	PrioBackground = 3
)

type inferCtxKey struct{}

// inferInfo: what the caller says about a call (carried in its context).
type inferInfo struct {
	Prio       int
	TurnID     string
	Attempt    int
	Foreground bool   // latency matters (a line someone's waiting to hear)
	Provider   string // a route override (failover)
	Model      string
	Ignore     []string // OpenRouter upstream slugs to skip for this call
	Reason     string   // why this attempt was made (failover reason)
	Task       string   // (2.5.5) the inference task (System Prefix scope; never the model routing)
	NPCKey     string   // (2.5.5) the person it's for
	firstAt    atomic.Int64
	lastAt     atomic.Int64
	chars      atomic.Int64
	upstream   atomic.Value // string
	cancelWhy  atomic.Value // string
}

func withInfer(ctx context.Context, in *inferInfo) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, inferCtxKey{}, in)
}

func inferOf(ctx context.Context) *inferInfo {
	if ctx == nil {
		return nil
	}
	in, _ := ctx.Value(inferCtxKey{}).(*inferInfo)
	return in
}

// rolePrio: the priority of a call nobody marked: background roles are background; everything else ordinary NPC
// talk. A reply to the player is never decided by its role: the dialogue path marks it.
func rolePrio(role string) int {
	switch strings.ToLower(strings.ReplaceAll(role, " ", "")) {
	case "memory", "diarygeneration", "characterprofilegeneration", "intelengine", "embedding":
		return PrioBackground
	}
	return PrioNormal
}

var sched = struct {
	mu       sync.Mutex
	cond     *sync.Cond
	inflight [4]int
	bg       int
	waiting  int
	deferred atomic.Int64
	admitted atomic.Int64
}{}

func init() {
	sched.cond = sync.NewCond(&sched.mu)
	go schedTick()
}

// schedTick: one ticker wakes waiting calls to re-check (never one goroutine per waiter).
func schedTick() {
	for {
		time.Sleep(250 * time.Millisecond)
		sched.mu.Lock()
		if sched.waiting > 0 {
			sched.cond.Broadcast()
		}
		sched.mu.Unlock()
	}
}

// localSingleSlot: a provider that runs on the player's own machine (one queue, whatever the HTTP says).
func localSingleSlot(provider string) bool {
	switch provider {
	case "lmstudio", "ollama", "llamacpp", "koboldcpp":
		return true
	}
	if p, ok := providerByID(provider); ok {
		u := strings.ToLower(p.BaseURL)
		return strings.Contains(u, "localhost") || strings.Contains(u, "127.0.0.1")
	}
	return false
}

var lastP0Done atomic.Int64 // unix ms a reply-to-the-player AI call last finished

// playerWaiting: the player is waiting on a reply's AI call: one is running, or they've just spoken and it hasn't
// run yet. (Not the whole reply turn: an action the reply runs afterwards may itself need a background call, and
// it must not wait on its own turn.)
func playerWaiting() bool {
	sched.mu.Lock()
	n := sched.inflight[PrioPlayer]
	sched.mu.Unlock()
	if n > 0 {
		return true
	}
	h := replyHold.Load()
	if h == 0 || time.Now().UnixMilli() >= h {
		return false
	}
	holdStart := h - 45000
	return lastP0Done.Load() < holdStart
}

// admit: wait for this call's turn by priority; returns the release func and how long it waited.
func admit(ctx context.Context, prio int, provider string) (func(), time.Duration, error) {
	t0 := time.Now()
	if prio < 0 || prio > 3 {
		prio = PrioNormal
	}
	local := localSingleSlot(provider)
	bgMax := C().BackgroundAIConcurrency
	if bgMax <= 0 {
		bgMax = 1
	}
	blocked := func() bool {
		switch prio {
		case PrioPlayer, PrioImportant:
			return false
		case PrioNormal:
			// ordinary NPC talk never runs alongside the player's reply being written
			return sched.inflight[PrioPlayer] > 0 || (local && sched.inflight[PrioImportant] > 0)
		default:
			if sched.inflight[PrioPlayer]+sched.inflight[PrioImportant] > 0 || playerWaitingLocked() {
				return true
			}
			if local && sched.inflight[PrioNormal] > 0 {
				return true
			}
			return sched.bg >= bgMax
		}
	}
	stop := context.AfterFunc(ctx, func() { sched.mu.Lock(); sched.cond.Broadcast(); sched.mu.Unlock() })
	defer stop()
	sched.mu.Lock()
	counted := false
	for blocked() {
		if !counted {
			sched.deferred.Add(1)
			counted = true
		}
		if ctx.Err() != nil {
			sched.mu.Unlock()
			return func() {}, time.Since(t0), ctx.Err()
		}
		// re-checked every 250 ms too (schedTick): "the player is waiting" can end without a broadcast (a hold expiring)
		sched.waiting++
		sched.cond.Wait()
		sched.waiting--
	}
	sched.inflight[prio]++
	if prio == PrioBackground {
		sched.bg++
	}
	sched.admitted.Add(1)
	sched.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			if prio == PrioPlayer {
				lastP0Done.Store(time.Now().UnixMilli())
			}
			sched.mu.Lock()
			sched.inflight[prio]--
			if prio == PrioBackground {
				sched.bg--
			}
			sched.cond.Broadcast()
			sched.mu.Unlock()
		})
	}, time.Since(t0), nil
}

// playerWaitingLocked: playerWaiting with sched.mu held.
func playerWaitingLocked() bool {
	if sched.inflight[PrioPlayer] > 0 {
		return true
	}
	h := replyHold.Load()
	if h == 0 || time.Now().UnixMilli() >= h {
		return false
	}
	return lastP0Done.Load() < h-45000
}

// waitForegroundIdle: background work that's about to start (and isn't an AI call yet) waits for the player's
// reply to be done. No time limit: a deadline never lets it go ahead while the player waits (replaces the old
// waitPlayerFirst timeout).
func waitForegroundIdle() {
	for playerWaiting() {
		time.Sleep(150 * time.Millisecond)
	}
}

// ---------------------------------------------------------------- route health

type routeStats struct {
	Key        string    `json:"route"`
	Provider   string    `json:"provider"`
	Model      string    `json:"model"`
	Upstream   string    `json:"upstream,omitempty"`
	State      string    `json:"state"` // healthy | degraded | cooldown | recovering
	Calls      int       `json:"calls"`
	Fails      int       `json:"fails"`
	Stalls     int       `json:"stalls"`
	Limited    int       `json:"rate_limited"`
	Cancelled  int       `json:"cancelled"`
	TTFTms     []int64   `json:"-"`
	TPS        []float64 `json:"-"`
	Until      time.Time `json:"cooldown_until,omitempty"`
	CooldownN  int       `json:"cooldowns"`
	Severe     []time.Time
	Consec     int       `json:"consecutive_severe"`
	Avoided    int       `json:"avoided"`
	LastOK     time.Time `json:"last_ok,omitempty"`
	RetryAfter time.Time `json:"retry_after,omitempty"`
}

var (
	rtMu    sync.Mutex
	rtStats = map[string]*routeStats{}
)

func routeKey(provider, model, upstream string) string {
	return strings.ToLower(provider + "|" + model + "|" + upstream)
}

func routeGet(provider, model, upstream string) *routeStats {
	k := routeKey(provider, model, upstream)
	r := rtStats[k]
	if r == nil {
		r = &routeStats{Key: k, Provider: provider, Model: model, Upstream: upstream, State: "healthy"}
		rtStats[k] = r
	}
	return r
}

func pushI(l []int64, v int64) []int64 {
	l = append(l, v)
	if len(l) > 30 {
		l = l[len(l)-30:]
	}
	return l
}

func pushF(l []float64, v float64) []float64 {
	l = append(l, v)
	if len(l) > 30 {
		l = l[len(l)-30:]
	}
	return l
}

func median64(l []int64) int64 {
	if len(l) == 0 {
		return 0
	}
	c := append([]int64(nil), l...)
	sort.Slice(c, func(i, j int) bool { return c[i] < c[j] })
	return c[len(c)/2]
}

func medianF(l []float64) float64 {
	if len(l) == 0 {
		return 0
	}
	c := append([]float64(nil), l...)
	sort.Float64s(c)
	return c[len(c)/2]
}

// routeOutcome: what one real call did, for its route (and its upstream's route when known).
type routeOutcome struct {
	Provider, Model, Upstream string
	TTFT                      time.Duration // 0: no words came
	TPS                       float64
	Err                       error
	Status                    int
	Stalled                   bool
	Cancelled                 bool // by us for a reason not the route's fault (a newer turn): not held against it
	RetryAfter                time.Duration
}

func noteRoute(o routeOutcome) {
	rtMu.Lock()
	defer rtMu.Unlock()
	keys := []*routeStats{routeGet(o.Provider, o.Model, "")}
	if o.Upstream != "" {
		keys = append(keys, routeGet(o.Provider, o.Model, o.Upstream))
	}
	now := time.Now()
	for _, r := range keys {
		r.Calls++
		if o.Cancelled && !o.Stalled {
			r.Cancelled++
			continue
		}
		severe := false
		switch {
		case o.Status == 429:
			r.Limited++
			severe = true
			ra := o.RetryAfter
			if ra <= 0 {
				ra = 20 * time.Second
			}
			r.RetryAfter = now.Add(ra)
		case o.Stalled:
			r.Stalls++
			severe = true
		case o.Err != nil:
			r.Fails++
			severe = true
		default:
			if o.TTFT > 0 {
				r.TTFTms = pushI(r.TTFTms, o.TTFT.Milliseconds())
			}
			if o.TPS > 0 {
				r.TPS = pushF(r.TPS, o.TPS)
			}
			slowStart := o.TTFT > time.Duration(C().InferFirstContentS*float64(time.Second))*2
			slowGen := o.TPS > 0 && o.TPS < 8
			if slowStart || slowGen {
				severe = true
			} else {
				r.LastOK = now
				r.Consec = 0
				if r.State == "recovering" || r.State == "degraded" {
					r.State = "healthy"
					if r.CooldownN > 0 {
						r.CooldownN--
					}
				}
			}
		}
		if !severe {
			continue
		}
		r.Consec++
		r.Severe = append(r.Severe, now)
		var keep []time.Time
		for _, t := range r.Severe {
			if now.Sub(t) < 5*time.Minute {
				keep = append(keep, t)
			}
		}
		r.Severe = keep
		switch {
		case len(r.Severe) >= 3:
			r.CooldownN++
			d := time.Duration(math.Min(15, 2*math.Pow(2, float64(r.CooldownN-1)))) * time.Minute
			r.State, r.Until, r.Severe = "cooldown", now.Add(d), nil
		case r.Consec >= 2 && r.State == "healthy":
			r.State = "degraded"
		case r.State == "recovering":
			r.CooldownN++
			d := time.Duration(math.Min(15, 2*math.Pow(2, float64(r.CooldownN-1)))) * time.Minute
			r.State, r.Until = "cooldown", now.Add(d)
		}
	}
}

// routeState: a route's state now (a finished cooldown becomes recovering: the next ordinary call tests it).
func routeState(provider, model, upstream string) string {
	rtMu.Lock()
	defer rtMu.Unlock()
	r := rtStats[routeKey(provider, model, upstream)]
	if r == nil {
		return "healthy"
	}
	if r.State == "cooldown" && time.Now().After(r.Until) {
		r.State = "recovering"
	}
	if time.Now().Before(r.RetryAfter) {
		return "cooldown"
	}
	return r.State
}

// ignoredUpstreams: OpenRouter upstreams of this model in cooldown (by their slug), for provider.ignore.
func ignoredUpstreams(provider, model string) []string {
	rtMu.Lock()
	defer rtMu.Unlock()
	var out []string
	now := time.Now()
	for _, r := range rtStats {
		if r.Upstream == "" || !strings.EqualFold(r.Provider, provider) || !strings.EqualFold(r.Model, model) {
			continue
		}
		if (r.State == "cooldown" && now.Before(r.Until)) || now.Before(r.RetryAfter) {
			r.Avoided++
			out = append(out, upstreamSlug(r.Upstream))
		}
	}
	return out
}

// upstreamSlug: OpenRouter's provider slug from the name it reports ("DeepInfra" -> "deepinfra",
// "Google Vertex" -> "google-vertex").
func upstreamSlug(name string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), " ", "-")
}

// typicalTTFT: how long this route usually takes to start answering (0: not known yet).
func typicalTTFT(provider, model string) time.Duration {
	rtMu.Lock()
	defer rtMu.Unlock()
	if r := rtStats[routeKey(provider, model, "")]; r != nil {
		return time.Duration(median64(r.TTFTms)) * time.Millisecond
	}
	return 0
}

func routeList() []map[string]any {
	rtMu.Lock()
	defer rtMu.Unlock()
	var out []map[string]any
	now := time.Now()
	for _, r := range rtStats {
		st := r.State
		if st == "cooldown" && now.After(r.Until) {
			st = "recovering"
		}
		left := 0.0
		if st == "cooldown" {
			left = math.Max(0, r.Until.Sub(now).Seconds())
		}
		errRate := 0.0
		if r.Calls > 0 {
			errRate = float64(r.Fails+r.Stalls+r.Limited) / float64(r.Calls)
		}
		out = append(out, map[string]any{"route": r.Key, "provider": r.Provider, "model": r.Model, "upstream": r.Upstream, "state": st,
			"calls": r.Calls, "fails": r.Fails, "stalls": r.Stalls, "rate_limited": r.Limited, "cancelled": r.Cancelled,
			"error_rate": math.Round(errRate*100) / 100, "ttft_ms": median64(r.TTFTms), "tokens_per_s": math.Round(medianF(r.TPS)*10) / 10,
			"cooldown_left_s": math.Round(left), "avoided": r.Avoided})
	}
	sort.Slice(out, func(i, j int) bool { return fmt.Sprint(out[i]["route"]) < fmt.Sprint(out[j]["route"]) })
	return out
}

func routesClear() {
	rtMu.Lock()
	for _, r := range rtStats {
		r.State, r.Until, r.Severe, r.Consec, r.RetryAfter, r.CooldownN = "healthy", time.Time{}, nil, 0, time.Time{}, 0
	}
	rtMu.Unlock()
}

// openRouterPrefs: the provider-routing object for a dialogue request on OpenRouter (the same model, a fast
// upstream): sort, fallbacks between upstreams, latency/throughput preferences, a price ceiling, and upstreams in
// cooldown ignored. These are preferences OpenRouter applies when it can, not guarantees.
func openRouterPrefs(in *inferInfo) map[string]any {
	c := C()
	pr := map[string]any{}
	if c.ORRouting {
		switch c.ORSort {
		case "latency", "throughput", "price":
			pr["sort"] = c.ORSort
		}
		pr["allow_fallbacks"] = c.ORAllowFallbacks
		if c.ORMaxLatencyP90 > 0 {
			pr["preferred_max_latency"] = map[string]any{"p90": c.ORMaxLatencyP90}
		}
		if c.ORMinThroughputP90 > 0 {
			pr["preferred_min_throughput"] = map[string]any{"p90": c.ORMinThroughputP90}
		}
		if c.ORMaxPricePrompt > 0 || c.ORMaxPriceCompletion > 0 {
			mp := map[string]any{}
			if c.ORMaxPricePrompt > 0 {
				mp["prompt"] = c.ORMaxPricePrompt
			}
			if c.ORMaxPriceCompletion > 0 {
				mp["completion"] = c.ORMaxPriceCompletion
			}
			pr["max_price"] = mp
		}
	}
	if in != nil && len(in.Ignore) > 0 {
		pr["ignore"] = in.Ignore
	}
	return pr
}

// ---------------------------------------------------------------- a dialogue turn's budget

// dlgTurn: one line's inference: one id, one deadline, one attempt budget shared by everything that asks the model
// for this line (the first request, a failover, a guardrail asking again).
type dlgTurn struct {
	ID       string
	Deadline time.Time
	Budget   int
	used     atomic.Int32
	spoken   atomic.Bool // words of this turn are committed to speech: never started over
	Task     string      // (2.5.5) the inference task and the person (System Prefixes)
	NPCKey   string
	ctx      context.Context
	cancel   context.CancelFunc
}

var dlgTurnSeq atomic.Int64

func newDlgTurn(parent context.Context, foreground bool) *dlgTurn {
	total := time.Duration(C().InferTotalS * float64(time.Second))
	if total <= 0 {
		total = 12 * time.Second
	}
	if !foreground { // nobody's waiting on it: room for a slower answer
		total = max(total, 45*time.Second)
	}
	b := C().InferMaxAttempts
	if b <= 0 {
		b = 2
	}
	ctx, cancel := context.WithCancel(parent)
	t := &dlgTurn{ID: fmt.Sprintf("T%d", dlgTurnSeq.Add(1)), Deadline: time.Now().Add(total), Budget: b, ctx: ctx, cancel: cancel}
	return t
}

func (t *dlgTurn) take() bool {
	if t == nil {
		return true
	}
	if time.Now().After(t.Deadline) || t.ctx.Err() != nil {
		return false
	}
	return int(t.used.Add(1)) <= t.Budget
}

func (t *dlgTurn) left() int {
	if t == nil {
		return 1
	}
	return t.Budget - int(t.used.Load())
}

// turnContextFor: turnContext, with two exceptions: a line someone walked over to say is said even if a more
// urgent one came meanwhile (2.2.59), so being superseded doesn't cancel it; and an answer to the player is cancelled
// when the player says something newer to the same person (that newer line gets its own answer).
func turnContextFor(turn *SpeechTurn, speaker string, cameOver, answering bool) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	chain := chainDir()
	start := time.Now()
	go func() {
		tk := time.NewTicker(100 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
				if turn.Cancelled() && !cameOver {
					cancel()
					return
				}
				if answering && lastPlayerLineAt().After(start.Add(50*time.Millisecond)) && replyTo() == speaker {
					cancel()
					return
				}
				if dead, out := speakerState(speaker); dead || out {
					cancel()
					return
				}
				if chainDir() != chain {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, cancel
}

// turnContext: a context cancelled when the speech turn is (a newer line from the player, a more urgent line), when
// the speaker dies or goes, or when the session changes.
func turnContext(turn *SpeechTurn, speaker string) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	chain := chainDir()
	go func() {
		tk := time.NewTicker(100 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
				if turn.Cancelled() {
					cancel()
					return
				}
				if dead, out := speakerState(speaker); dead || out {
					cancel()
					return
				}
				if chainDir() != chain {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, cancel
}

// ---------------------------------------------------------------- the dialogue call: one request at a time

var errStalled = errors.New("the route stalled")

// dialogueInfer: a line's reply, streamed. One request; if it gives nothing usable in time (or stops mid-stream
// before anything was spoken), it's cancelled and one replacement goes out, within the turn's budget and deadline.
// onDelta only ever sees the request whose words are being used.
func dialogueInfer(t *dlgTurn, prio int, role string, msgs []Msg, who string, onDelta func(string)) (string, error) {
	c := C()
	r, ok := c.Roles[role]
	if !ok {
		r = c.Roles["default"]
	}
	m := modelFor(role, r, who)
	type route struct {
		provider string
		model    ModelParam
		why      string
	}
	plan := []route{{r.Provider, m, ""}}
	if fp := strings.TrimSpace(c.InferFallbackProvider); fp != "" {
		fm := strings.TrimSpace(c.InferFallbackModel)
		if fm == "" && c.InferFallbackSameModel {
			fm = m.Name
		}
		if fm != "" {
			plan = append(plan, route{fp, ModelParam{Name: fm, Temperature: m.Temperature}, "the configured fallback"})
		}
	}
	// the main route in cooldown and a healthy fallback configured: the fallback first
	if len(plan) > 1 && routeState(plan[0].provider, plan[0].model.Name, "") == "cooldown" && routeState(plan[1].provider, plan[1].model.Name, "") != "cooldown" {
		plan[0], plan[1] = plan[1], plan[0]
		plan[0].why = "the main route is cooling down"
	}
	foreground := prio <= PrioImportant
	var lastErr error
	spoke := &t.spoken
	for attempt := 1; ; attempt++ {
		if !t.take() {
			if lastErr == nil {
				lastErr = errors.New("the turn's time or attempts ran out")
			}
			return "", lastErr
		}
		rt := plan[0]
		if attempt > 1 && len(plan) > 1 && routeState(plan[1].provider, plan[1].model.Name, "") != "cooldown" {
			rt = plan[1]
		}
		in := &inferInfo{Prio: prio, TurnID: t.ID, Attempt: attempt, Foreground: foreground, Provider: rt.provider, Model: rt.model.Name, Reason: rt.why, Task: t.Task, NPCKey: t.NPCKey}
		if attempt > 1 && rt.why == "" {
			in.Reason = fmt.Sprint(lastErr)
		}
		if strings.HasPrefix(rt.provider, "openrouter") {
			in.Ignore = ignoredUpstreams(rt.provider, rt.model.Name)
		}
		actx, acancel := context.WithCancel(t.ctx)
		actx = withInfer(actx, in)
		// the watchdog: nothing usable by the first-words time, or no progress for the stall time
		first := time.Duration(c.InferFirstContentS * float64(time.Second))
		if first <= 0 {
			first = 5 * time.Second
		}
		if typ := typicalTTFT(rt.provider, rt.model.Name); typ > 0 && typ*2 > first { // a route that's always slower to start gets its usual time
			first = max(first, min(typ*2, time.Until(t.Deadline)/2))
		}
		if !foreground {
			first = max(first, 20*time.Second)
		}
		stall := time.Duration(c.InferStallS * float64(time.Second))
		if stall <= 0 {
			stall = 3 * time.Second
		}
		start := time.Now()
		var stalled atomic.Bool
		wdDone := make(chan struct{})
		go func() {
			tk := time.NewTicker(200 * time.Millisecond)
			defer tk.Stop()
			for {
				select {
				case <-wdDone:
					return
				case <-actx.Done():
					return
				case <-tk.C:
					fa, la := in.firstAt.Load(), in.lastAt.Load()
					switch {
					case fa == 0 && ((time.Since(start) > first && t.left() > 0) || time.Now().After(t.Deadline)):
						stalled.Store(true)
						in.cancelWhy.Store(fmt.Sprintf("no words after %.1fs", time.Since(start).Seconds()))
						acancel()
						return
					case fa != 0 && !spoke.Load() && time.Since(time.UnixMilli(la)) > stall && t.left() > 0 && time.Now().Before(t.Deadline):
						// stopped mid-stream before a word was spoken: try again (once something is being spoken it runs on)
						stalled.Store(true)
						in.cancelWhy.Store(fmt.Sprintf("no progress for %.1fs", time.Since(time.UnixMilli(la)).Seconds()))
						acancel()
						return
					}
				}
			}
		}()
		text, err := chatStreamCtx(actx, role, rt.provider, rt.model, r, msgs, who, func(sofar string) {
			if strings.TrimSpace(sofar) == "" {
				return
			}
			now := time.Now().UnixMilli()
			in.firstAt.CompareAndSwap(0, now)
			in.lastAt.Store(now)
			if onDelta != nil {
				onDelta(sofar)
			}
		})
		close(wdDone)
		acancel()
		if err == nil && strings.TrimSpace(text) != "" {
			return text, nil
		}
		if spoke.Load() { // words already on their way: never start the line over; what came is kept
			if strings.TrimSpace(text) != "" {
				return text, nil
			}
			return text, err
		}
		if stalled.Load() {
			err = fmt.Errorf("%w: %v", errStalled, in.cancelWhy.Load())
		}
		lastErr = err
		if t.ctx.Err() != nil { // the turn itself was cancelled (a newer line): no replacement
			return "", t.ctx.Err()
		}
		if errors.Is(err, errAIOff) || errors.Is(err, errGameIdle) || (err != nil && strings.Contains(err.Error(), "API key")) {
			return "", err
		}
		docWrite("turn", fmt.Sprintf("%s: attempt %d (%s %s) gave nothing usable (%v)%s", who, attempt, rt.provider, rt.model.Name, err,
			map[bool]string{true: ": one more, in turn", false: ""}[t.left() > 0 && time.Now().Before(t.Deadline)]))
	}
}

// chatStreamCtx: one streamed request on a given route, with a context.
func chatStreamCtx(ctx context.Context, role, provider string, m ModelParam, r Role, msgs []Msg, who string, onDelta func(string)) (string, error) {
	return chatWithSCtx(ctx, role, provider, m, r.MaxTokens, r.TimeoutS, msgs, who, onDelta)
}

// ---------------------------------------------------------------- the dashboard

func schedStats() map[string]any {
	sched.mu.Lock()
	defer sched.mu.Unlock()
	return map[string]any{"in_flight": map[string]int{"player": sched.inflight[0], "important": sched.inflight[1], "npc": sched.inflight[2], "background": sched.inflight[3]},
		"deferred": sched.deferred.Load(), "admitted": sched.admitted.Load()}
}

func webInference(mux *http.ServeMux) {
	mux.HandleFunc("/api/v1/inference/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost || r.URL.Query().Get("clear") == "1" {
			routesClear()
			docWrite("ai", "route health penalties cleared from the dashboard")
		}
		writeJSON(w, map[string]any{"routes": routeList(), "scheduler": schedStats()})
	})
}

// cancelledErr (2.3.6): a request that was called off, not failed. The chat layer passes errors on as text, so a
// cancelled context is recognised by its words as well.
func cancelledErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errStalled) {
		return true
	}
	m := err.Error()
	return strings.Contains(m, "context canceled") || strings.Contains(m, "context deadline exceeded") || strings.Contains(m, "the route stalled")
}
