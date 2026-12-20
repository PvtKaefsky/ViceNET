package main

import (
	"encoding/json"
	"math/bits"
	"strings"
	"sync"
)

const (
	padFirst = 0xC3
	padLast  = 0xD4
	padShift = 12
)

var padNames = [...][2]string{
	{"Cross", "A"}, {"Circle", "B"}, {"Square", "X"}, {"Triangle", "Y"},
	{"R1", "RB"}, {"L1", "LB"}, {"L2", "LT"}, {"R2", "RT"},
	{"D-pad Up", "D-pad Up"}, {"D-pad Down", "D-pad Down"}, {"D-pad Left", "D-pad Left"}, {"D-pad Right", "D-pad Right"},
	{"Options", "Menu"}, {"Create", "View"}, {"L3", "LS"}, {"R3", "RS"},
	{"PS", "Guide"}, {"Touchpad", "Touchpad"},
}

var (
	padHeld   int
	padDown   bool
	padMu     sync.Mutex
	padSeen   bool
	padOnline bool
)

func init() {
	for vk := padFirst; vk <= padLast; vk++ {
		bindKeys = append(bindKeys, vk)
	}
}

func isPad(bind int) bool {
	vk := bind & 0xFF
	return vk >= padFirst && vk <= padLast
}

func padMask(bind int) int { return bind >> padShift & (1<<len(padNames) - 1) }

func padCount(bind int) int { return bits.OnesCount(uint(padMask(bind))) + 1 }

// padTrack records a controller button's press or release, before the key event is matched.
func padTrack(vk int, down bool) {
	padDown = down
	if vk >= padFirst && vk <= padLast {
		bit := 1 << (vk - padFirst)
		if down {
			padHeld |= bit
		} else {
			padHeld &^= bit
		}
	}
}

// padIs reports whether the key event vk is the controller binding bind: on a press, its held buttons are down and no
// binding this press completes has more buttons; on a release, vk is its firing button.
func padIs(vk, bind int) bool {
	if vk != bind&0xFF {
		return false
	}
	if !padDown {
		return true
	}
	if padHeld&padMask(bind) != padMask(bind) {
		return false
	}
	c := C()
	for _, b := range []int{c.KeyMenu, c.KeyTalk, c.KeyPTT, c.KeyPhone, c.KeyContinue, c.KeyGameMenu, c.KeyNPCTalk} {
		if isPad(b) && b&0xFF == vk && padHeld&padMask(b) == padMask(b) && padCount(b) > padCount(bind) {
			return false
		}
	}
	return true
}

// padName names a button or combination: PlayStation names, then " / ", then Xbox names, held buttons first.
func padName(bind int) string {
	var ps, xb []string
	for i := range padNames {
		if padMask(bind)&(1<<i) != 0 {
			ps, xb = append(ps, padNames[i][0]), append(xb, padNames[i][1])
		}
	}
	n := padNames[bind&0xFF-padFirst]
	p, x := strings.Join(append(ps, n[0]), " + "), strings.Join(append(xb, n[1]), " + ")
	if p == x {
		return p
	}
	return p + " / " + x
}

// padReport reads the "pad" field of the apps script's status report: whether VISE reads a controller for ViceNet.
func padReport(line []byte) {
	var v struct {
		Pad *bool `json:"pad"`
	}
	if json.Unmarshal(line, &v) != nil || v.Pad == nil {
		return
	}
	padMu.Lock()
	changed := !padSeen || padOnline != *v.Pad
	padSeen, padOnline = true, *v.Pad
	if !*v.Pad {
		padHeld = 0
	}
	padMu.Unlock()
	if changed {
		logf("controller: %s", map[bool]string{true: "VISE reads a controller: buttons reach ViceNet", false: "VISE reads no controller: controller bindings do nothing (needs VISE 0.5.0 or later, its events, and a connected controller)"}[*v.Pad])
	}
}

func padState() (reported, on bool) {
	padMu.Lock()
	defer padMu.Unlock()
	return padSeen, padOnline
}
