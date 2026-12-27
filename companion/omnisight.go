package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Omnisight (SkyrimNet's name): every few seconds a screenshot of the game window goes to the vision LLM,
// which describes the place (not the people, who are known from the game). NPCs get the description as
// "what it looks like around here".

var (
	omniMu    sync.Mutex
	omniDesc  string
	omniAt    time.Time
	omniJPEG  []byte
	omniErr   string
	omniForce = make(chan struct{}, 1)
	omniPos   [3]float64 // (2.2.11) where the player was for it: x, y, interior
)

func omnisightNow() {
	select {
	case omniForce <- struct{}{}:
	default:
	}
}

func sceneDescription() (string, time.Time) {
	omniMu.Lock()
	defer omniMu.Unlock()
	// (2.2.11) only for where it was seen: employees at Rico's in Rockridge talked about "the pump" because the last
	// picture was of the gas station in La Perle, minutes and miles earlier
	if s := currentWorld(); s != nil && omniDesc != "" {
		if math.Hypot(s.Player.X-omniPos[0], s.Player.Y-omniPos[1]) > 60 || float64(s.Player.Interior) != omniPos[2] {
			return "", omniAt
		}
	}
	return omniDesc, omniAt
}

// sceneDescriptionRaw (2.2.61): the last description whatever the player has done since, and whether it's still
// about where they are (the dashboard shows it either way; NPCs only get it while it is).
func sceneDescriptionRaw() (string, time.Time, bool) {
	omniMu.Lock()
	d, at, pos := omniDesc, omniAt, omniPos
	omniMu.Unlock()
	here := true
	if s := currentWorld(); s != nil && d != "" {
		here = math.Hypot(s.Player.X-pos[0], s.Player.Y-pos[1]) <= 60 && float64(s.Player.Interior) == pos[2]
	}
	return d, at, here
}

func runOmnisight() {
	t := time.NewTicker(5 * time.Second)
	last := time.Time{}
	for {
		forced := false
		select {
		case <-t.C:
		case <-omniForce:
			forced = true
		}
		c := C()
		if !forced && (c.OmnisightInterval <= 0 || time.Since(last) < time.Duration(c.OmnisightInterval)*time.Second) {
			continue
		}
		if !isConnected() || !roleUsable("vision") {
			continue
		}
		// (2.0.15) never while paused / on the map or with the game's phone out: a screen grab makes Windows read
		// the game's frame back from the GPU, a stall that heavy UI transitions feel
		if !forced {
			if s := currentWorld(); s == nil || !gameActive() || s.Player.Phone {
				continue
			}
		}
		uiMu.Lock()
		menu := menuOpen
		uiMu.Unlock()
		if menu && !forced {
			continue // don't describe our own menu
		}
		last = time.Now()
		if err := omnisightOnce(); err != nil {
			omniMu.Lock()
			omniErr = err.Error()
			omniMu.Unlock()
			logf("omnisight: %v", err)
		}
	}
}

func omnisightOnce() error { return omnisightCapture(false) }

var omniFrameSeq int

// omnisightCapture (2.2.61): one screenshot, one vision request, one structured frame: the scene description (as
// before, for everything that reads sceneDescription), the scene inventory and the centre object from the same
// answer, and the frame into the perception cache. Nothing is asked again if the answer is incomplete.
func omnisightCapture(forced bool) error {
	img, err := captureGame()
	if err != nil {
		return err
	}
	img = downscale(img, 1024)
	b := img.Bounds()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		return err
	}
	s := currentWorld()
	capAt := time.Now()
	cap := captureState(s, b.Dx(), b.Dy()) // what the game said at the moment of the picture
	place, indoors, weather, tm := "Vice City", false, "", ""
	var pos [3]float64
	lookMK := unknownLook(s)
	if s != nil {
		pos = [3]float64{s.Player.X, s.Player.Y, float64(s.Player.Interior)}
		place = describeLocation(s.Player.X, s.Player.Y, s.Player.Interior)
		indoors = s.Player.Interior != 0
		weather, _ = weatherNow(s) // (2.0.88)
		tm = clockText(s)
	}
	visCount("captures", 1)
	visCount("requests", 1)
	before := 1 // the old way: the scene, then the inventory and the centre object as their own requests
	if C().OmnisightItems {
		before++
	}
	if lookMK != "" {
		before++
	}
	visCount("avoided", before-1)
	prompt := omniFramePrompt(place, indoors, tm, weather)
	out, err := chat("vision", []Msg{{Role: "user", Content: []Part{
		{Type: "text", Text: prompt},
		{Type: "image_url", ImageURL: &ImageURL{URL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())}},
	}}}, "Omnisight")
	if err != nil {
		return err
	}
	f := parseOmniFrame(out)
	omniFrameSeq++
	f.ID, f.CapturedAt, f.AnsweredAt, f.Chain, f.Place, f.LookMK, f.cap = omniFrameSeq, capAt, time.Now(), C().SaveChain, place, lookMK, cap
	f.Player = [3]float64{cap.Player.X, cap.Player.Y, cap.Player.Z}
	f.Interior = cap.Interior
	f.Reason = map[bool]string{true: "forced", false: "scheduled"}[forced]
	if r, ok := C().Roles["vision"]; ok && len(r.Models) > 0 {
		f.Model = r.Models[0].Name
	}
	bindPeople(&f)
	desc := strings.TrimSpace(f.Scene.Desc)
	if desc == "" {
		desc = strings.TrimSpace(out)
		if f.Structured {
			desc = "" // a structured answer without a description: keep the last description rather than JSON
		}
	}
	omniMu.Lock()
	if desc != "" {
		omniDesc, omniAt, omniPos = desc, time.Now(), pos
	}
	omniJPEG, omniErr = buf.Bytes(), ""
	omniMu.Unlock()
	if docDir != "" {
		_ = os.WriteFile(filepath.Join(docDir, docSession+"-omnisight-latest.jpg"), buf.Bytes(), 0o644)
	}
	if desc != "" {
		publish("omnisight", "Omnisight", desc, nil)
	}
	if C().OmnisightItems {
		if n := ingestFrameInventory(f); n > 0 {
			docWrite("omnisight", fmt.Sprintf("%d things listed around %s (same picture, no extra request)", n, place))
		}
	}
	frameCenterName(f)
	absorbFrame(f)
	return nil
}

// nameLookedObject (1.16; 2.2.61): no request of its own any more: the centre object comes from OmniSight's one
// structured answer. Kept for callers.
func nameLookedObject(_ []byte, mk string) {
	if f, ok := latestFrame(); ok && f.LookMK == mk {
		frameCenterName(f)
	}
}

func downscale(src image.Image, maxW int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxW {
		return src
	}
	nw, nh := maxW, h*maxW/w
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		sy := b.Min.Y + y*h/nh
		for x := 0; x < nw; x++ {
			dst.Set(x, y, src.At(b.Min.X+x*w/nw, sy))
		}
	}
	return dst
}
