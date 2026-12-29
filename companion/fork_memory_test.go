package main

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func withEmbeddings(t *testing.T, model string, ok func(body string) bool) *[]string {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	withAI(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		asked = append(asked, string(b))
		mu.Unlock()
		if !ok(string(b)) {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"data":[{"embedding":[3,4]}]}`))
	})
	setEmbedding("lmstudio", model)
	reembedWait = map[*Memory]time.Time{}
	return &asked
}

func setEmbedding(provider, model string) {
	updateConfig(func(c *Config) { c.EmbeddingProvider, c.EmbeddingModel = provider, model })
}

func retryNow() {
	for m := range reembedWait {
		reembedWait[m] = time.Now().Add(-time.Second)
	}
}

func Test_STORE_1_ProviderComesBack(t *testing.T) {
	withChain(t, "store1")
	up := false
	withEmbeddings(t, "store1-model", func(string) bool { return up })
	m := storeMemory("x", "store1: we met at the pier", MemoryOpts{Source: "manual"})
	if m.EmbedModel != "local-hash-384" || !slices.Equal(m.Embedding, localEmbed(m.Content)) {
		t.Fatalf("saved with %q", m.EmbedModel)
	}
	reembedStale()
	if m.EmbedModel != "local-hash-384" {
		t.Fatal("the model name changed without a vector")
	}
	if d := time.Until(reembedWait[m]); d <= 0 || d > 9*time.Minute {
		t.Errorf("tried again after %v", d)
	}
	up = true
	retryNow()
	reembedStale()
	if m.EmbedModel != "store1-model" || !slices.Equal(m.Embedding, []float32{0.6, 0.8}) {
		t.Errorf("after the recovery: %q %v", m.EmbedModel, m.Embedding[:2])
	}
}

func Test_STORE_2_FailedOnesStay(t *testing.T) {
	withChain(t, "store2")
	broken := true
	asked := withEmbeddings(t, "store2-model", func(b string) bool { return !broken || !strings.Contains(b, "bad") })
	old := []float32{1, 0, 0}
	l := []*Memory{{ID: 1, Content: "good one", Importance: 0.6}, {ID: 2, Content: "bad one", Importance: 0.6}, {ID: 3, Content: "good two", Importance: 0.6}, {ID: 4, Content: "bad two", Importance: 0.6}}
	for _, m := range l {
		m.Embedding, m.EmbedModel = old, "older-model"
	}
	locked(&memMu, func() { memories["x"] = slices.Clone(l) })()
	reembedStale()
	if len(*asked) != 4 || len(memories["x"]) != 4 {
		t.Fatalf("%d calls, %d memories", len(*asked), len(memories["x"]))
	}
	for _, m := range l {
		if bad := strings.HasPrefix(m.Content, "bad"); bad != (m.EmbedModel == "older-model") || bad != slices.Equal(m.Embedding, old) {
			t.Errorf("%s: %s %v", m.Content, m.EmbedModel, m.Embedding)
		}
	}
	reembedStale()
	if len(*asked) != 4 {
		t.Error("a failed memory was tried again at once")
	}
	broken = false
	retryNow()
	reembedStale()
	for _, m := range l {
		if m.EmbedModel != "store2-model" {
			t.Errorf("%s still has %s", m.Content, m.EmbedModel)
		}
	}
}

func Test_STORE_2_NoBurstOfCalls(t *testing.T) {
	withChain(t, "store2b")
	up := false
	asked := withEmbeddings(t, "store2b-model", func(string) bool { return up })
	var l []*Memory
	for i := range 200 {
		l = append(l, &Memory{ID: int64(i + 1), Content: "memory " + strings.Repeat("a", i+1), Importance: 0.6, Embedding: []float32{1}, EmbedModel: "older-model"})
	}
	locked(&memMu, func() { memories["x"] = l })()
	reembedStale()
	if len(*asked) != reembedMaxFails {
		t.Errorf("%d calls to a provider that is down", len(*asked))
	}
	up, *asked = true, nil
	reembedStale()
	if len(*asked) != reembedPerMinute {
		t.Errorf("%d calls in one round", len(*asked))
	}
}

func Test_STORE_2_FailingOnesDoNotBlockOlderOnes(t *testing.T) {
	withChain(t, "store2c")
	withEmbeddings(t, "store2c-model", func(b string) bool { return !strings.Contains(b, "bad") })
	good := &Memory{ID: 1, Content: "good", Importance: 0.6, Embedding: []float32{1}, EmbedModel: "older-model"}
	l := []*Memory{good}
	for i := range 30 {
		l = append(l, &Memory{ID: int64(i + 2), Content: "bad", Importance: 0.6, Embedding: []float32{1}, EmbedModel: "older-model"})
	}
	locked(&memMu, func() { memories["x"] = l })()
	for range 11 {
		retryNow()
		reembedStale()
	}
	if good.EmbedModel != "store2c-model" {
		t.Error("the oldest memory was never tried")
	}
}

func Test_STORE_2_SwitchEndsTheRound(t *testing.T) {
	withChain(t, "store2d")
	asked := withEmbeddings(t, "store2d-model", func(string) bool {
		setEmbedding("lmstudio", "another-model")
		return true
	})
	l := []*Memory{{ID: 1, Content: "one", Importance: 0.6, EmbedModel: "older-model"}, {ID: 2, Content: "two", Importance: 0.6, EmbedModel: "older-model"}}
	locked(&memMu, func() { memories["x"] = l })()
	reembedStale()
	if len(*asked) != 1 || l[0].EmbedModel != "older-model" || l[1].EmbedModel != "older-model" {
		t.Errorf("%d calls, models %s and %s", len(*asked), l[0].EmbedModel, l[1].EmbedModel)
	}
}

func Test_STORE_3_BackToTheOfflineEmbedder(t *testing.T) {
	withChain(t, "store3")
	base := C()
	t.Cleanup(func() { updateConfig(func(c *Config) { *c = base }) })
	setEmbedding("local", "")
	addPerson(&NPC{Key: "x", Name: "Ana"})
	m := &Memory{ID: 1, Actor: "x", Content: "Джейсон подарил мне красную машину", Importance: 0.6, Time: time.Now().Add(-time.Hour), Source: "segment", Embedding: []float32{1, 0}, EmbedModel: "bge-m3"}
	locked(&memMu, func() { memories["x"] = []*Memory{m} })()
	reembedStale()
	if m.EmbedModel != "local-hash-384" || !slices.Equal(m.Embedding, localEmbed(m.Content)) {
		t.Fatalf("still %s", m.EmbedModel)
	}
	if got := recallMemories("x", "помнишь красную машину?", 5); len(got) != 1 {
		t.Errorf("recalled %v", got)
	}
}

func Test_STORE_5_RussianWordForms(t *testing.T) {
	for a, b := range map[string]string{"машина": "машину", "и деньги на столе": "деньги столе", "встреча у моря": "встречу у море", "ёлка": "елки", "остров": "острова", "музей": "музея", "альбом": "альбома"} {
		if !slices.Equal(localEmbed(a), localEmbed(b)) {
			t.Errorf("%q and %q differ: %q, %q", a, b, matchTokens(a), matchTokens(b))
		}
	}
	if slices.Equal(localEmbed("машина"), localEmbed("магазин")) || allZero(localEmbed("что ты")) {
		t.Error("different words are equal, or common words alone leave no vector")
	}
}

func Test_ENG_11_MalformedEmbeddingAddress(t *testing.T) {
	withAI(t, func(http.ResponseWriter, *http.Request) {})
	updateConfig(func(c *Config) {
		for i := range c.Providers {
			c.Providers[i].BaseURL = "http://localhost :1234/v1"
		}
	})
	if v, err := remoteEmbed("lmstudio", "m", "text"); err == nil {
		t.Errorf("got %v and no error", v)
	}
}

func Test_STORE_34_LateVectorOfAChangedMemory(t *testing.T) {
	withChain(t, "store34")
	embedCache.Clear()
	const id = 1
	withEmbeddings(t, "store34-model", func(b string) bool {
		if strings.Contains(b, "before") {
			editMemory(id, "store34 after")
		}
		return true
	})
	m := &Memory{ID: id, Content: "store34 before", Importance: 0.8, Embedding: localEmbed("store34 before"), EmbedModel: offlineModel}
	locked(&memMu, func() { memories["x"] = []*Memory{m} })()
	reembedLater("x", id, m.Content)
	if got := memoriesOf("x")[0]; got.Content != "store34 after" || got.EmbedModel != "" {
		t.Fatalf("%q has the vector of the old text, model %q", got.Content, got.EmbedModel)
	}
	reembedStale()
	if got := memoriesOf("x")[0]; got.EmbedModel != "store34-model" {
		t.Errorf("the present text has model %q", got.EmbedModel)
	}
	reembedLater("x", id, "store34 after")
	if got := memories["x"][0]; got == m || got.EmbedModel != "store34-model" {
		t.Errorf("an unchanged memory got no late vector: %q", got.EmbedModel)
	}
}

func Test_STORE_35_OfflineMemoriesStayOffline(t *testing.T) {
	withChain(t, "store35")
	embedCache.Clear()
	asked := withEmbeddings(t, "store35-model", func(string) bool { return true })
	kept := []*Memory{
		{ID: 1, Content: "store35 low", Importance: 0.3},
		{ID: 2, Content: "store35 thought", Importance: 0.8, Source: "thought"},
		{ID: 3, Content: "store35 mood", Importance: 0.8, Tags: []string{"mood"}},
		{ID: 4, Content: "store35 goal", Importance: 0.8, Tags: []string{"x", "goal"}},
		{ID: 5, Content: "store35 opinion", Importance: 0.8, Tags: []string{"opinion"}},
	}
	for _, m := range kept {
		if v, model, later := embedFor(m); model != offlineModel || later {
			t.Fatalf("embedFor sends %q to %s", m.Content, model)
		} else {
			m.Embedding, m.EmbedModel = v, model
		}
	}
	edited := &Memory{ID: 6, Content: "store35 edited", Importance: 0.3}
	older := &Memory{ID: 7, Content: "store35 older", Importance: 0.3, Embedding: []float32{1}, EmbedModel: "older-model"}
	sent := &Memory{ID: 8, Content: "store35 important", Importance: 0.8, Embedding: localEmbed("store35 important"), EmbedModel: offlineModel}
	locked(&memMu, func() { memories["x"], memDirty = append(slices.Clone(kept), edited, older, sent), true })()
	saveMemories()
	loadMemories()
	reembedStale()
	if len(*asked) != 1 || !strings.Contains((*asked)[0], sent.Content) {
		t.Errorf("sent to the provider: %q", *asked)
	}
	for _, m := range memories["x"] {
		want := offlineModel
		if m.ID == sent.ID {
			want = "store35-model"
		} else if !slices.Equal(m.Embedding, localEmbed(m.Content)) {
			t.Errorf("%q has another vector than the offline one", m.Content)
		}
		if m.EmbedModel != want {
			t.Errorf("%q has model %q, want %q", m.Content, m.EmbedModel, want)
		}
	}
	if offlineMemory(&Memory{Importance: 0.4}) {
		t.Error("a memory of importance 0.4 stays offline")
	}
	locked(&memMu, func() { memDirty = false })()
	if reembedStale(); memDirty {
		t.Error("a second round changed the memories")
	}
}
