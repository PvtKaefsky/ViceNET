package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func Test_STORE_29_EmptyLists(t *testing.T) {
	withChain(t, "store29")
	knowMu.Lock()
	entries := knowledge
	knowledge = nil
	knowMu.Unlock()
	defer func() {
		knowMu.Lock()
		knowledge = entries
		knowMu.Unlock()
	}()
	mux := http.NewServeMux()
	webV2(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/fw/memory", nil))
	var page map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"npcs", "knowledge"} {
		if got := string(page[name]); got != "[]" {
			t.Errorf("%s: %s", name, got)
		}
	}
}
