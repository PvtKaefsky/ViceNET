package main

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

// personaWritten waits until the goroutines persistNPC started have ended, so that none runs under a later test's settings.
func personaWritten(t *testing.T) {
	t.Helper()
	buf := make([]byte, 1<<20)
	eventually(t, "the new person's profile", 30*time.Second, func() bool {
		return !strings.Contains(string(buf[:runtime.Stack(buf, true)]), "vicenet.persistNPC")
	})
}
