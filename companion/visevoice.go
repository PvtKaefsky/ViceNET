package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// (2.0.86) NPC voices through VISE 0.5's spatial audio (vise.audio.play_at): the line is written as a WAV under
// scripts\vicenet_voice\ and the game-start script plays it at the speaker's mouth, moving with them, with the
// camera as the ears: panned, quieter and duller with distance and behind you, by the game's own audio engine
// rather than ViceNet.exe's speakers mix. ViceNet still adds the room, the shout or whisper and walls in between.
// Without VISE 0.5 (or with the setting off) ViceNet.exe plays the voices itself, as before.

var visAudio atomic.Bool // the script reports it can play sounds in the world

var (
	vvMu sync.Mutex
	vvN  int
)

func viseVoiceOn() bool { return visAudio.Load() && C().VISESpatialVoices && gameConnected() }

// playVISE: the line from the speaker, through the game's script; waits for it to end (or the game to go).
func playVISE(pcm *PCM, id string, vol float64, kind string) bool {
	dir := filepath.Join(uiScriptsDir(), "vicenet_voice")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false
	}
	vvMu.Lock()
	vvN++
	n := vvN
	name := fmt.Sprintf("v%d.wav", n%16)
	vvMu.Unlock()
	if g, _ := occlusion(id); g > 0 && g < 1 {
		vol *= g // a wall or door in between (VISE does distance, direction and behind-you)
	}
	if vol > 4 {
		vol = 4
	}
	// (2.5.7) the volume setting is put into the samples (down: plain scaling; up: through a soft limiter, so a levelled
	// voice gets fuller and louder instead of clipping) and VISE plays every line at its volume 1.0. Before this,
	// VISE's volume was held at 1.25 and 130% to 300% sounded the same close by (only the carry changed); this way
	// the slider works whatever VISE does with its own volume value.
	if err := os.WriteFile(filepath.Join(dir, name), makeWAV(scaledPCM(pcm, vol)), 0o644); err != nil {
		return false
	}
	near, far := 2.0, 40.0
	switch kind {
	case "shout":
		near, far = 4, 70
	case "whisper":
		near, far = 0.8, 8
	case "self":
		near, far = 1.2, 18
	}
	// (2.1.95) the volume setting: above 125% the line isn't made louder sample by sample (an already levelled
	// voice just clipped: 260% sounded like 130%); it carries further instead: full volume over a bigger circle
	// around the speaker and a longer fade. Below that it's the loudness itself, as before.
	if vol > 1.25 {
		scale := vol / 1.25
		near *= scale
		far *= 1 + (scale-1)*0.6
	}
	vol = 1 // (2.5.7) the loudness is in the samples
	slot := n % 4
	sendCmd("VPLAY", fmt.Sprint(slot), id, "vicenet_voice/"+name, fmt.Sprintf("%.1f", near), fmt.Sprintf("%.1f", far), fmt.Sprintf("%.2f", vol))
	end := time.Now().Add(pcm.Duration())
	cut := speechCut.Load()
	for time.Now().Before(end) {
		if !gameConnected() {
			break
		}
		if speechCut.Load() != cut { // (2.1.35) the player spoke: stopped (cutForPlayer sent VSTOP)
			break
		}
		if dead, _ := speakerState(id); dead { // (2.2.11) they died mid-line: the line stops there
			sendCmd("VSTOP", fmt.Sprint(slot))
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

// scaledPCM (2.5.7): the samples times g; above 1 soft-limited past 60% of full scale (smooth, never past full scale).
func scaledPCM(p *PCM, g float64) *PCM {
	if p == nil || len(p.Data) == 0 || math.Abs(g-1) < 0.001 || g <= 0 {
		return p
	}
	if g < 1 {
		out := make([]int16, len(p.Data))
		for i, v := range p.Data {
			out[i] = int16(float64(v) * g)
		}
		q := *p
		q.Data = out
		return &q
	}
	const t = 0.6
	out := make([]int16, len(p.Data))
	for i, v := range p.Data {
		x := float64(v) / 32768 * g
		a := math.Abs(x)
		if a > t {
			a = t + (1-t)*math.Tanh((a-t)/(1-t))
		}
		if x < 0 {
			a = -a
		}
		out[i] = int16(math.Max(-32768, math.Min(32767, a*32767)))
	}
	q := *p
	q.Data = out
	return &q
}
