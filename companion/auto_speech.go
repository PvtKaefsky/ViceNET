package main

import (
	"context"
	"math"
	"sync/atomic"
	"time"
)

const (
	micRate     = 16000
	speechFrame = micRate / 50 // 20 ms of mono PCM
	preRoll     = 15           // keep 300 ms for quiet initial consonants
	endSilence  = 35           // 700 ms
	maxFrames   = 20 * 50
)

// A local level gate owned by the capture thread.
// The noise estimate moves on quiet frames only, never during an utterance.
type speechDetector struct {
	noise         float64
	buf           []int16
	voiced, quiet int
	waitQuiet     bool
}

// Three consecutive loud frames start a line. Once started, pauses don't
// reset the voiced count until the whole line ends.
func (d *speechDetector) talking() bool { return d.voiced >= 3 }

func (d *speechDetector) push(frame []int16) []int16 {
	var power float64
	for _, sample := range frame {
		power += float64(sample) * float64(sample)
	}
	level := math.Sqrt(power / speechFrame)
	threshold := max(320.0, 3*d.noise)
	if d.talking() {
		threshold *= 0.65
	}
	loud := level >= threshold
	if loud {
		d.quiet = 0
	} else {
		d.quiet++
	}
	if d.waitQuiet {
		d.waitQuiet = d.quiet < endSilence
		return nil
	}
	if !d.talking() {
		if !loud {
			d.noise += (level - d.noise) * 0.04
			d.voiced = 0
		}
		if len(d.buf) == preRoll*speechFrame {
			copy(d.buf, d.buf[speechFrame:])
			d.buf = d.buf[:len(d.buf)-speechFrame]
		}
	}
	d.buf = append(d.buf, frame...)
	if loud {
		d.voiced++
	}
	if !d.talking() || (d.quiet < endSilence && len(d.buf) < maxFrames*speechFrame) {
		return nil
	}

	// Bound continuous noise to one clip, then require silence to re-arm.
	audio, voiced := d.buf, d.voiced
	trim := max(0, d.quiet-8) * speechFrame
	*d = speechDetector{noise: d.noise, waitQuiet: d.quiet < endSilence}
	if voiced < 10 { // ignore clicks and short bumps
		return nil
	}
	return audio[:len(audio)-trim]
}

var autoMuteUntil atomic.Int64

type autoMic struct {
	ctx      context.Context
	cancel   context.CancelFunc
	detector speechDetector
	busy     atomic.Bool
}

func autoSpeechReady() bool {
	cfgMu.RLock()
	on := cfg.AutoSpeech && cfg.AIOn && cfg.STTProvider != ""
	cfgMu.RUnlock()
	if !on || !gameActive() {
		return false
	}
	// gameActive alone intentionally allows a windowed game in the background.
	s := currentWorld()
	if s == nil || s.FG == nil || !*s.FG {
		return false
	}
	uiMu.Lock()
	open := menuOpen
	uiMu.Unlock()
	return !open
}

// frame runs on the waveIn reader. Never wait for a provider here or queue
// microphone audio behind another request.
func (m *autoMic) frame(samples []int16) {
	if m.ctx.Err() != nil || time.Now().UnixNano() < autoMuteUntil.Load() || !autoSpeechReady() {
		m.detector = speechDetector{}
		return
	}
	if m.busy.Load() {
		return
	}
	data := m.detector.push(samples)
	if data == nil {
		return
	}
	m.busy.Store(true)
	go func() {
		defer m.busy.Store(false)
		ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
		defer cancel()
		text, err := transcribeContext(ctx, &PCM{Rate: micRate, Data: data}, nameHints())
		if m.ctx.Err() == nil && autoSpeechReady() {
			deliverVoice(ctx, text, err)
		}
	}()
}

// Caller holds inputMu. Discard partial speech and cancel pending transcription.
func stopAutoMic() {
	if micCur != nil && micCur.auto != nil {
		micCur.auto.cancel()
		micStop()
		uiTip("auto-mic", "", 0)
	}
}

func runAutoSpeech() {
	if !runtimeIsWindows {
		return
	}
	var retry time.Time
	// Focus changes, menus and push-to-talk can reopen the mic many times.
	announced := false
	for now := range time.Tick(100 * time.Millisecond) {
		inputMu.Lock()
		if !autoSpeechReady() {
			stopAutoMic()
		} else if micCur == nil && !now.Before(retry) {
			ctx, cancel := context.WithCancel(context.Background())
			if err := micStart(&autoMic{ctx: ctx, cancel: cancel}); err != nil {
				cancel()
				retry = now.Add(30 * time.Second)
				notify("ViceNet auto mic: " + err.Error())
			} else if !announced {
				uiTip("auto-mic", "Auto mic on", 3)
				announced = true
			}
		}
		inputMu.Unlock()
	}
}
