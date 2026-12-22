package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func Test_ENG_1_OldCallLogsPruned(t *testing.T) {
	old, oldFile := baseDir, callFile
	baseDir, callFile = t.TempDir(), nil
	t.Cleanup(func() {
		if callFile != nil {
			callFile.Close()
		}
		baseDir, callFile = old, oldFile
	})
	logs := filepath.Join(baseDir, "logs")
	if err := os.Mkdir(logs, 0o700); err != nil {
		t.Fatal(err)
	}
	day := func(n int) string { return "ai_calls-" + time.Now().AddDate(0, 0, -n).Format("2006-01-02") + ".jsonl" }
	keep := []string{day(0), day(14), "vicenet.log", "ai_calls-notes.jsonl", "ai_calls-2020-01-01.jsonl.bak"}
	for _, n := range append(keep, day(15), "ai_calls-2020-01-01.jsonl") {
		if err := os.WriteFile(filepath.Join(logs, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	initCallLog()
	ents, err := os.ReadDir(logs)
	if err != nil {
		t.Fatal(err)
	}
	left := map[string]bool{}
	for _, e := range ents {
		left[e.Name()] = true
	}
	for _, n := range keep {
		if !left[n] {
			t.Errorf("%s was deleted", n)
		}
	}
	if len(left) != len(keep) {
		t.Errorf("left %v, want %v", left, keep)
	}
}
