package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"regexp"
	"strings"
	"sync"
	"time"
)

// (2.1.38) Is the player really undressed? A mod (Hot-CofVIeNet) can say the player is naked or topless, by its
// status tag or by its list of the pieces they wear. When the player gets dressed some other way (the game's
// wardrobe, a store, a cutscene) the mod doesn't always know, so NPCs went on seeing "naked" in a black suit.
// With "Read the player's outfit" (Vision) on, ViceNet checks with a screenshot whenever a mod says the player is
// revealing or naked, again at most every 2 minutes while it says so:
//   - the picture shows them dressed: the mod's naked/revealing words and its piece list are set aside, and NPCs
//     get what the picture shows, until the mod says something new about the player;
//   - the picture agrees: the mod's word stands (and "out naked in public" events fire only then).
//
// With Vision off, the mod's word is taken as before.
var (
	pcMu      sync.Mutex
	pcClaimAt time.Time // when a mod last said something about the player's clothes
	pcTry     time.Time
	pcAt      time.Time // when the picture was read
	pcCov     string    // dressed | revealing | topless | naked
	pcDesc    string    // what the picture shows
	pcNaked   bool      // the picture confirmed naked/revealing (for "dressed again")
)

// notePlayerClaim: a mod just said something about what the player wears.
func notePlayerClaim() {
	pcMu.Lock()
	pcClaimAt = time.Now()
	pcMu.Unlock()
}

func playerCoverCheckOn() bool { return C().PlayerOutfitVision && roleUsable("vision") }

// playerSeenDressed: the latest picture (taken after the mod's latest word) shows the player dressed.
func playerSeenDressed() (string, bool) {
	if !playerCoverCheckOn() {
		return "", false
	}
	pcMu.Lock()
	defer pcMu.Unlock()
	if pcCov == "dressed" && pcAt.After(pcClaimAt) {
		return pcDesc, true
	}
	return "", false
}

// playerPictureLevel: the revealing level the latest picture shows (taken after the mod's latest word), ok=false
// when there's no such picture yet.
func playerPictureLevel(male bool) (int, bool) {
	pcMu.Lock()
	defer pcMu.Unlock()
	if pcAt.IsZero() || !pcAt.After(pcClaimAt) {
		return 0, false
	}
	switch pcCov {
	case "naked":
		return 2, true
	case "revealing":
		return 1, true
	case "topless":
		if male {
			return 0, true
		}
		return 1, true
	}
	return 0, true
}

var revealWordsRe = regexp.MustCompile(`(?i)\b(naked|nude|nothing on|bottomless|topless|shirtless|undressed|in (his|her|their) underwear)\b`)

// dropRevealWords: the parts of a mod's status that say naked/topless/underwear, left out.
func dropRevealWords(tag string) string {
	var keep []string
	for _, p := range strings.Split(tag, "; ") {
		if strings.TrimSpace(p) == "" || revealWordsRe.MatchString(p) || revealingRe.MatchString(p) {
			continue
		}
		keep = append(keep, p)
	}
	return strings.Join(keep, "; ")
}

// rawPlayerClaimText: what the mods say about the player's clothes (pieces + status), unfiltered.
func rawPlayerClaimText() string {
	return strings.TrimSpace(wornNames("player") + " " + statusTagRaw("player"))
}

// watchPlayerCover runs with every snapshot: a picture when a mod says the player is revealing/naked and there's
// none since.
func watchPlayerCover(s *Snapshot) {
	if s == nil || !playerCoverCheckOn() {
		return
	}
	pl := s.Player
	if revealingLevel(rawPlayerClaimText(), pl.Male) == 0 {
		return
	}
	pcMu.Lock()
	fresh := pcAt.After(pcClaimAt) && time.Since(pcAt) < 2*time.Minute
	busy := time.Since(pcTry) < 45*time.Second
	pcMu.Unlock()
	if fresh || busy || pl.Veh || pl.Combat || pl.Shooting || pl.Speed > 2.5 || gameState() != "playing" {
		return
	}
	pcMu.Lock()
	pcTry = time.Now()
	pcMu.Unlock()
	go readPlayerCover(pl.Male)
}

func readPlayerCover(male bool) {
	asked := time.Now()
	img, err := captureGame()
	if err != nil {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	r := image.Rect(b.Min.X+w*30/100, b.Min.Y+h*22/100, b.Min.X+w*70/100, b.Min.Y+h*95/100)
	si, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return
	}
	var jb bytes.Buffer
	if jpeg.Encode(&jb, downscale(si.SubImage(r), 640), &jpeg.Options{Quality: 85}) != nil {
		return
	}
	prompt := "This is a third-person game view. Look only at the main character in the middle of the picture (the person the camera follows, usually seen from behind or the side). List what they are wearing (each garment with its colour, comma-separated, plain words), and say how covered they are: \"dressed\" (normal clothes on top and bottom), \"revealing\" (only swimwear or underwear), \"topless\" (nothing on top, bottoms on) or \"naked\" (no top and no bottoms). Nothing about their body or face. If no person is clearly in the middle, reply {\"outfit\": \"\", \"coverage\": \"\"}. Reply JSON only: {\"outfit\": \"...\", \"coverage\": \"dressed|revealing|topless|naked\"}"
	out, err := chat("vision", []Msg{{Role: "user", Content: []Part{
		{Type: "text", Text: prompt},
		{Type: "image_url", ImageURL: &ImageURL{URL: "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jb.Bytes())}},
	}}}, playerName()+" (clothes check)")
	if err != nil {
		return
	}
	var res struct {
		Outfit   string `json:"outfit"`
		Coverage string `json:"coverage"`
	}
	if m := appearanceJSONRe.FindString(out); m == "" || json.Unmarshal([]byte(m), &res) != nil {
		return
	}
	cov := strings.ToLower(strings.TrimSpace(res.Coverage))
	desc := strings.TrimSpace(res.Outfit)
	if visionRefusalRe.MatchString(desc) || len(desc) > 300 {
		desc = ""
	}
	switch cov {
	case "dressed", "revealing", "topless", "naked":
	default:
		return // nobody clearly in the middle, or an answer that isn't one of these
	}
	if cov == "dressed" && desc == "" {
		return
	}
	pcMu.Lock()
	if pcClaimAt.After(asked) { // the mod said something new meanwhile: this picture may be from before it
		pcMu.Unlock()
		return
	}
	wasNaked := pcNaked
	pcAt, pcCov, pcDesc = time.Now(), cov, desc
	pcNaked = cov != "dressed"
	pcMu.Unlock()
	claim := rawPlayerClaimText()
	if cov == "dressed" {
		docWrite("looks", fmt.Sprintf("a mod says %s is %q, but the picture shows them dressed (%s): going by the picture", playerName(), truncate(claim, 80), desc))
		if wasNaked {
			emitEvent("player_activity", map[string]any{"activity": "dressed", "detail": desc}, "player", "", EmitOpts{Text: playerName() + " has clothes on again: " + desc, ShortLived: true, Importance: 2})
		}
		return
	}
	docWrite("looks", fmt.Sprintf("the picture agrees: %s is %s (%s)", playerName(), cov, desc))
}
