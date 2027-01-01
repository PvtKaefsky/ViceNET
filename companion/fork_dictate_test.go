package main

import (
	"context"
	"testing"
	"time"
)

func withDictation(t *testing.T, text string) *int {
	t.Helper()
	heard := 0
	oldStart, oldStop, oldRec := dictStart, dictStop, dictRecognize
	dictStart = func() error { return nil }
	dictStop = func() *PCM { return &PCM{Rate: 16000, Data: make([]int16, 16000)} }
	dictRecognize = func(p *PCM) (string, error) { heard++; return text, nil }
	t.Cleanup(func() { dictStart, dictStop, dictRecognize, dictHeld = oldStart, oldStop, oldRec, false })
	withKeys(t, func(c *Config) { c.KeyPTT = vkTriangle })
	return &heard
}

func typedNow() string {
	uiMu.Lock()
	defer uiMu.Unlock()
	return string(phoneTyped)
}

func waitTyped(t *testing.T, want string) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if typedNow() == want {
			return
		}
	}
	t.Fatalf("message field %q, want %q", typedNow(), want)
}

func dictateInto(t *testing.T) string {
	t.Helper()
	keys := phoneContacts(t, 1)
	withPhone(t, false)
	openThread(keys[0])
	pad(vkTriangle, true)
	if pttHeld {
		t.Fatal("push-to-talk talked to nearby NPCs")
	}
	pad(vkTriangle, false)
	waitTyped(t, "I'm on my way")
	return keys[0]
}

func Test_PHONE_10_DictatedReply(t *testing.T) {
	heard := withDictation(t, "I'm on my way")
	key := dictateInto(t)
	if *heard != 1 || pttHeld {
		t.Fatalf("recognized %d times, push-to-talk held %v", *heard, pttHeld)
	}
	press(vkCross)
	waitPlayerText(t, key, "I'm on my way")
}

func Test_PHONE_11_DictatedReplyCleared(t *testing.T) {
	withDictation(t, "I'm on my way")
	key := dictateInto(t)
	press(vkCircle)
	uiMu.Lock()
	p, k := cur(), phoneKey
	uiMu.Unlock()
	if typedNow() != "" || p != pgThread || k != key {
		t.Fatalf("field %q, page %v, thread %q", typedNow(), p, k)
	}
}

func TestDictationLeavesTypingAlone(t *testing.T) {
	heard := withDictation(t, "x")
	withKeys(t, func(c *Config) { c.KeyPTT = 0x4E })
	keys := phoneContacts(t, 1)
	withPhone(t, false)
	openThread(keys[0])
	uiKey(0x4E, true, 'n')
	uiKey(0x4E, false, 0)
	if typedNow() != "n" || *heard != 0 {
		t.Fatalf("field %q, recognized %d times", typedNow(), *heard)
	}
}

func TestDictationStaysWithItsConversation(t *testing.T) {
	withDictation(t, "I'm on my way")
	keys := phoneContacts(t, 2)
	withPhone(t, false)
	openThread(keys[0])
	gate := make(chan struct{})
	dictRecognize = func(p *PCM) (string, error) { <-gate; return "I'm on my way", nil }
	pad(vkTriangle, true)
	pad(vkTriangle, false)
	openThread(keys[1])
	close(gate)
	time.Sleep(200 * time.Millisecond)
	if typedNow() != "" {
		t.Fatalf("text %q reached another conversation", typedNow())
	}
}

func TestDictationStopsAfterPhoneCloses(t *testing.T) {
	withDictation(t, "x")
	keys := phoneContacts(t, 1)
	withPhone(t, false)
	openThread(keys[0])
	pad(vkTriangle, true)
	closeMenu()
	pad(vkTriangle, false)
	if dictHeld || pttHeld {
		t.Fatalf("dictation held %v, push-to-talk held %v", dictHeld, pttHeld)
	}
}

func Test_PHONE_10_AutomaticRecorderGivesWayToDictation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	rec := &micRec{auto: &autoMic{ctx: ctx, cancel: cancel}, stop: make(chan struct{}), done: make(chan []int16, 1)}
	rec.done <- nil
	inputMu.Lock()
	old := micCur
	micCur = rec
	inputMu.Unlock()
	t.Cleanup(func() {
		inputMu.Lock()
		micCur = old
		inputMu.Unlock()
	})
	if p := dictMicStop(); p != nil || ctx.Err() != nil || micCur != rec {
		t.Error("a key release stopped automatic detection")
	}
	_ = dictMicStart()
	if ctx.Err() == nil || micCur == rec {
		t.Error("automatic detection keeps the microphone while the key is held")
	}
}
