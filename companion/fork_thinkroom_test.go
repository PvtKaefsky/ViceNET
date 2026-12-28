package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

type thinkReply struct {
	text, finish string
	hang, pieces bool
	after        time.Duration
}

const (
	thinkAsk  = "Which memories fit?"
	thinkLine = "still got that red boat?"
)

var (
	thoughtOnly = thinkReply{finish: "length"}
	searchWords = thinkReply{text: "ferry, Leon", finish: "stop"}
)

type thinkServer struct {
	mu      sync.Mutex
	replies []thinkReply
	bodies  []string
}

func (s *thinkServer) asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.bodies...)
}

func (s *thinkServer) fields(t *testing.T, name string) []any {
	t.Helper()
	var out []any
	for _, b := range s.asked() {
		in := map[string]any{}
		if err := json.Unmarshal([]byte(b), &in); err != nil {
			t.Fatal(err)
		}
		out = append(out, in[name])
	}
	return out
}

// withThinkServer answers the chat requests that hold thinkAsk or thinkLine, to every provider in ids, with replies in
// turn, the last one again and again. It refuses any other request, and forgets which models think first.
func withThinkServer(t *testing.T, ids []string, replies ...thinkReply) *thinkServer {
	t.Helper()
	s := &thinkServer{replies: replies}
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), thinkAsk) && !strings.Contains(string(b), thinkLine) {
			http.Error(w, "a request another test left behind", http.StatusTeapot)
			return
		}
		s.mu.Lock()
		reply := s.replies[min(len(s.bodies), len(s.replies)-1)]
		s.bodies = append(s.bodies, string(b))
		s.mu.Unlock()
		time.Sleep(reply.after)
		if reply.hang {
			select {
			case <-done:
			case <-r.Context().Done():
			}
			return
		}
		if reply.pieces {
			w.Header().Set("Content-Type", "text/event-stream")
			b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": reply.text}, "finish_reason": reply.finish}}})
			_, _ = io.WriteString(w, "data: "+string(b)+"\n\ndata: [DONE]\n\n")
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": reply.text}, "finish_reason": reply.finish}}})
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(done) })
	thinkers.Clear()
	t.Cleanup(thinkers.Clear)
	old := C()
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = old }) })
	updateConfig(func(c *Config) {
		for _, id := range ids {
			for i := range c.Providers {
				if c.Providers[i].ID == id {
					c.Providers[i].BaseURL, c.Providers[i].APIKey = srv.URL+"/v1", "key"
				}
			}
		}
	})
	return s
}

func setThinkRole(role, provider, model string, limit, timeoutS int) {
	updateConfig(func(c *Config) {
		c.Roles[role] = Role{Provider: provider, Models: []ModelParam{{model, 0.7}}, MaxTokens: limit, TimeoutS: timeoutS}
	})
}

func askThinker(t *testing.T, role string) string {
	t.Helper()
	out, err := chat(role, []Msg{{Role: "user", Content: thinkAsk}}, "test")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func Test_ENG_19_CutEmptyAnswerIsAskedAgain(t *testing.T) {
	for _, c := range []struct {
		first thinkReply
		limit int
		want  []any
	}{
		{thoughtOnly, 100, []any{100.0, 1124.0}},
		{thoughtOnly, 1024, []any{1024.0, 2048.0}},
		{thinkReply{text: "<think>The ferry, or", finish: "length"}, 100, []any{100.0, 1124.0}},
	} {
		s := withThinkServer(t, []string{"lmstudio"}, c.first, searchWords)
		setThinkRole("meta", "lmstudio", "thinker", c.limit, 0)
		if got := askThinker(t, "meta"); got != searchWords.text {
			t.Errorf("limit %d, first %+v: answer %q", c.limit, c.first, got)
		}
		if got := s.fields(t, "max_tokens"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("limit %d, first %+v: asked for %v, want %v", c.limit, c.first, got, c.want)
		}
	}
}

func Test_ENG_19_BothRequestsShareTheTimeLimit(t *testing.T) {
	s := withThinkServer(t, []string{"lmstudio"}, thinkReply{finish: "length", after: 1200 * time.Millisecond}, thinkReply{hang: true})
	setThinkRole("meta", "lmstudio", "thinker", 100, 3)
	start := time.Now()
	out, err := chat("meta", []Msg{{Role: "user", Content: thinkAsk}}, "test")
	if took := time.Since(start); err == nil || took > 3500*time.Millisecond || len(s.asked()) != 2 {
		t.Errorf("%q, %v after %v and %d requests", out, err, took, len(s.asked()))
	}
	s = withThinkServer(t, []string{"lmstudio"}, thoughtOnly, searchWords)
	setThinkRole("meta", "lmstudio", "thinker", 100, 1)
	if got := askThinker(t, "meta"); got != "" || len(s.asked()) != 1 {
		t.Errorf("less than a second left: %q after %d requests", got, len(s.asked()))
	}
	if got := askThinker(t, "meta"); got != searchWords.text {
		t.Errorf("the next request: %q", got)
	}
}

func Test_ENG_20_RoomStaysWithTheModel(t *testing.T) {
	s := withThinkServer(t, []string{"lmstudio", "ollama"}, thoughtOnly, searchWords)
	setThinkRole("meta", "lmstudio", "thinker", 100, 0)
	setThinkRole("gamemaster_evaluation", "lmstudio", "thinker", 256, 0)
	setThinkRole("memory", "lmstudio", "quick", 256, 0)
	setThinkRole("combat", "ollama", "thinker", 256, 0)
	for _, role := range []string{"meta", "gamemaster_evaluation", "memory", "combat"} {
		if got := askThinker(t, role); got != searchWords.text {
			t.Errorf("%s: %q", role, got)
		}
	}
	if got, want := s.fields(t, "max_tokens"), []any{100.0, 1124.0, 1280.0, 256.0, 256.0}; !reflect.DeepEqual(got, want) {
		t.Errorf("asked for %v, want %v", got, want)
	}
}

func Test_ENG_20_ManyAskAtOnce(t *testing.T) {
	s := withThinkServer(t, []string{"lmstudio"}, thoughtOnly, thoughtOnly, thoughtOnly, thoughtOnly, thoughtOnly, thoughtOnly, searchWords)
	setThinkRole("meta", "lmstudio", "thinker", 100, 0)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = chat("meta", []Msg{{Role: "user", Content: thinkAsk}}, "test")
		}()
	}
	wg.Wait()
	if n := len(s.asked()); n < 5 || n > 8 {
		t.Errorf("%d requests for four questions", n)
	}
}

func Test_ENG_21_SecondEmptyAnswerEndsIt(t *testing.T) {
	s := withThinkServer(t, []string{"lmstudio"}, thoughtOnly)
	setThinkRole("meta", "lmstudio", "thinker", 100, 0)
	for i, want := range [][]any{{100.0, 1124.0}, {100.0, 1124.0, 1124.0}} {
		if got := askThinker(t, "meta"); got != "" {
			t.Errorf("question %d: %q", i+1, got)
		}
		if got := s.fields(t, "max_tokens"); !reflect.DeepEqual(got, want) {
			t.Errorf("after question %d: asked for %v, want %v", i+1, got, want)
		}
	}
}

func Test_ENG_22_OtherAnswersAreAskedOnce(t *testing.T) {
	for _, c := range []struct {
		name  string
		reply thinkReply
		limit int
	}{
		{"whole", searchWords, 100},
		{"cut with text", thinkReply{text: "ferry, Le", finish: "length"}, 100},
		{"empty, ended by the model", thinkReply{finish: "stop"}, 100},
		{"empty and cut, no limit", thoughtOnly, 0},
	} {
		s := withThinkServer(t, []string{"lmstudio"}, c.reply)
		setThinkRole("meta", "lmstudio", "thinker", c.limit, 0)
		want := `{"max_tokens":100,"messages":[{"content":"Which memories fit?","role":"user"}],"model":"thinker","temperature":0.7}`
		if c.limit == 0 {
			want = `{"messages":[{"content":"Which memories fit?","role":"user"}],"model":"thinker","temperature":0.7}`
		}
		for range 2 {
			if got := askThinker(t, "meta"); got != c.reply.text {
				t.Errorf("%s: %q", c.name, got)
			}
		}
		if got := s.asked(); !reflect.DeepEqual(got, []string{want, want}) {
			t.Errorf("%s: sent %q, want twice %q", c.name, got, want)
		}
	}
}

func Test_ENG_23_SlowSearchDoesNotHoldTheReply(t *testing.T) {
	withChain(t, "eng23")
	setEmb := C()
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = setEmb }) })
	setEmbedding("local", "")
	updateConfig(func(c *Config) { c.MemorySearchQuery = true })
	addPerson(&NPC{Key: "x", Name: "test"})
	hang := thinkReply{hang: true}
	for _, c := range []struct {
		name           string
		replies        []thinkReply
		timeoutS, asks int
		atMost         time.Duration
	}{
		{"no answer", []thinkReply{hang}, 0, 1, 3 * time.Second},
		{"empty, then no answer", []thinkReply{thoughtOnly, hang}, 0, 2, 3 * time.Second},
		{"a shorter time limit of its own", []thinkReply{hang}, 1, 1, time.Second},
		{"a longer time limit of its own", []thinkReply{hang}, 30, 1, 3 * time.Second},
	} {
		s := withThinkServer(t, []string{"lmstudio"}, c.replies...)
		setThinkRole("meta", "lmstudio", "thinker", 100, c.timeoutS)
		m := &Memory{ID: 1, Actor: "x", Content: "Leon sold me a red boat at the ferry", Importance: 0.6, Time: time.Now().Add(-time.Hour), Source: "segment"}
		m.Embedding, m.EmbedModel = localEmbed(m.Content), "local-hash-384"
		locked(&memMu, func() { memories["x"] = []*Memory{m} })()
		start := time.Now()
		got := recallMemories("x", thinkLine, 5)
		if took := time.Since(start); took > c.atMost+500*time.Millisecond {
			t.Errorf("%s: the reply waited %v", c.name, took)
		}
		if len(got) != 1 || len(s.asked()) != c.asks {
			t.Errorf("%s: recalled %v after %d requests, want one memory after %d", c.name, got, len(s.asked()), c.asks)
		}
	}
}

func Test_ENG_24_ProviderSettingsForThinkingStay(t *testing.T) {
	s := withThinkServer(t, []string{"openai", "deepseek"}, searchWords)
	for _, c := range []struct{ provider, model, want string }{
		{"openai", "gpt-5", `{"max_completion_tokens":1124,"messages":[{"content":"Which memories fit?","role":"user"}],"model":"gpt-5","reasoning_effort":"minimal"}`},
		{"openai", "gpt-4.1-mini", `{"max_completion_tokens":100,"messages":[{"content":"Which memories fit?","role":"user"}],"model":"gpt-4.1-mini","temperature":0.7}`},
		{"deepseek", "deepseek-v4-flash", `{"max_tokens":100,"messages":[{"content":"Which memories fit?","role":"user"}],"model":"deepseek-v4-flash","temperature":0.7,"thinking":{"type":"disabled"}}`},
	} {
		setThinkRole("meta", c.provider, c.model, 100, 0)
		askThinker(t, "meta")
		if got := s.asked(); got[len(got)-1] != c.want {
			t.Errorf("%s %s: sent %s, want %s", c.provider, c.model, got[len(got)-1], c.want)
		}
	}
	if n := len(s.asked()); n != 3 {
		t.Errorf("%d requests, want 3", n)
	}
}

func Test_ENG_26_SecondRequestFollowsAnEmptyAnswer(t *testing.T) {
	for _, pieces := range []bool{false, true} {
		for _, prio := range []int{PrioPlayer, PrioNormal, PrioBackground} {
			s := withThinkServer(t, []string{"lmstudio"}, thinkReply{finish: "length", pieces: pieces}, searchWords)
			ask := func(prio int, onDelta func(string)) (string, error) {
				ctx, cancel := context.WithTimeout(withInfer(t.Context(), &inferInfo{Prio: prio}), 5*time.Second)
				defer cancel()
				return chatWithSCtx(ctx, "default", "lmstudio", ModelParam{"thinker", 0.7}, 100, 3, []Msg{{Role: "user", Content: thinkAsk}}, "test", onDelta)
			}
			start := time.Now()
			got, err := ask(prio, func(string) {})
			if took := time.Since(start); err != nil || got != searchWords.text || len(s.asked()) != 2 || took > 3*time.Second {
				t.Errorf("in pieces %v, priority %d: %q, %v after %v and %d requests", pieces, prio, got, err, took, len(s.asked()))
			}
			for _, next := range []int{PrioNormal, PrioBackground} {
				if got, err := ask(next, nil); err != nil || got != searchWords.text {
					t.Errorf("in pieces %v, priority %d: the next request, of priority %d: %q, %v", pieces, prio, next, got, err)
				}
			}
		}
	}
}
