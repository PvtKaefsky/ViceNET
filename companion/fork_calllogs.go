package main

import (
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const callLogDays = 14

var callLogName = regexp.MustCompile(`^ai_calls-(\d{4}-\d{2}-\d{2})\.jsonl$`)

// pruneCallLogs deletes the AI call logs in dir whose date is more than callLogDays before now.
func pruneCallLogs(dir string, now time.Time) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		logf("AI call logs: %v", err)
		return
	}
	oldest := now.AddDate(0, 0, -callLogDays).Format("2006-01-02")
	for _, e := range ents {
		if m := callLogName.FindStringSubmatch(e.Name()); m != nil && m[1] < oldest {
			if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
				logf("AI call logs: %v", err)
			}
		}
	}
}
