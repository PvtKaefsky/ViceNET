package main

import (
	"strings"
	"time"
)

var (
	dictStart     = dictMicStart
	dictStop      = dictMicStop
	dictRecognize = playerSpeech
	dictHeld      bool
	dictKey       string
)

func dictMicStart() error {
	inputMu.Lock()
	defer inputMu.Unlock()
	stopAutoMic()
	return micStart(nil)
}

func dictMicStop() *PCM {
	inputMu.Lock()
	defer inputMu.Unlock()
	if micCur == nil || micCur.auto != nil {
		return nil
	}
	return micStop()
}

// dictateKey works push-to-talk in a conversation: held, it records, and released, it puts the recognized text into
// the message field. It takes only a key that types no character, so typing works as before, and reports whether it
// took the key.
func dictateKey(vk int, down bool, ch rune) bool {
	bind := C().KeyPTT
	if bind == 0 || ch != 0 || !(keyIs(vk, bind) || (dictHeld && vk == bind&0xFF)) {
		return false
	}
	if down {
		if !dictHeld {
			if err := dictStart(); err != nil {
				notify("ViceNet: " + err.Error())
				return true
			}
			dictHeld = true
			uiMu.Lock()
			dictKey = phoneKey
			uiMu.Unlock()
			setStatus("● Listening… (release to dictate)", 30*time.Second)
		}
		return true
	}
	if !dictHeld {
		return false
	}
	dictHeld = false
	p := dictStop()
	setStatus("", 0)
	if p != nil && p.Duration() >= 400*time.Millisecond {
		go dictateText(p, dictKey)
	}
	return true
}

// dictateText recognizes p and adds the text to the message field of conversation key while it is still open. No NPC
// hears it.
func dictateText(p *PCM, key string) {
	setStatus("Transcribing…", 15*time.Second)
	text, err := dictRecognize(p)
	setStatus("", 0)
	if err != nil {
		notify("ViceNet speech-to-text: " + truncate(err.Error(), 80))
		return
	}
	if text = strings.TrimSpace(text); text == "" {
		return
	}
	uiMu.Lock()
	if menuOpen && cur() == pgThread && phoneKey == key {
		if len(phoneTyped) > 0 {
			text = " " + text
		}
		phoneTyped = append(phoneTyped, []rune(text)...)
	}
	uiMu.Unlock()
	uiDirty()
}
