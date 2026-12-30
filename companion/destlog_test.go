package main

import (
	"strings"
	"testing"
	"time"
)

func TestDestLog(t *testing.T) {
	ownMarksMu.Lock()
	ownMarks = nil
	ownMarksMu.Unlock()
	now := time.Now()
	if by := markedBy(2137.4, 1461.4, now); !strings.HasPrefix(by, "not marked by ViceNet") {
		t.Fatal(by)
	}
	noteOwnMark(1586, 1314)
	if by := markedBy(1586.4, 1314, now.Add(4*time.Second)); by != "marked by ViceNet 4 s ago" {
		t.Fatal(by)
	}
	if by := markedBy(1572, 1304, now); !strings.HasPrefix(by, "not marked") {
		t.Fatal("another place 17 m off: ", by)
	}
	for i := 0; i < 50; i++ {
		noteOwnMark(float64(i*100), 0)
	}
	if len(ownMarks) != 16 {
		t.Fatal(len(ownMarks))
	}
	got := destLine("Horace", "Beach Please", 1572, 1304, 2137.4, 1461.4, "Ocean Drive", "by", "Check in")
	if got != `Horace: where to: from Beach Please (1572, 1304) to Ocean Drive (2137, 1461); by; the mission "Check in" is there` {
		t.Fatal(got)
	}
}
