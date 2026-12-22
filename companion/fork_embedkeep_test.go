package main

import (
	"slices"
	"strings"
	"testing"
)

func Test_STORE_2_SwitchKeepsMemoriesOfAFailingProvider(t *testing.T) {
	withChain(t, "store2d")
	defer manualAI.Add(-1)
	manualAI.Add(1)
	withEmbeddings(t, "older-model", func(b string) bool { return !strings.Contains(b, "bad") })
	old := []float32{1, 0, 0}
	good, bad := &Memory{ID: 1, Content: "a good one"}, &Memory{ID: 2, Content: "a bad one"}
	for _, m := range []*Memory{good, bad} {
		m.Embedding, m.EmbedModel = old, "older-model"
	}
	locked(&memMu, func() { memories["x"] = []*Memory{good, bad} })()
	switchEmbedding("lmstudio", "store2d-model")
	if j := embedJob(); j["state"] != "done" {
		t.Fatalf("job %v", j)
	}
	if good.EmbedModel != "store2d-model" {
		t.Errorf("the good one has %s", good.EmbedModel)
	}
	if bad.EmbedModel != "older-model" || !slices.Equal(bad.Embedding, old) {
		t.Errorf("the failed one has %s %v", bad.EmbedModel, bad.Embedding)
	}
	switchEmbedding("local", "")
	if bad.EmbedModel != "local-hash-384" {
		t.Errorf("offline: %s", bad.EmbedModel)
	}
}
