package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- Fish Audio (s3-pro / s2-pro)
// Self-contained Fish Audio integration:
//   - Synthesis: POST /v1/tts (model: s3-pro default, WAV output, [bracket] emotion/audio tags)
//   - Cloning:   POST /model (multipart WAV -> private voice model _id, cached in clones.json)
//   - Public voice library: GET /model (searches English male/female public voices, cached on disk
//     in voices\fishaudio_public.json and classified for voiceguard.go)

func fishAudioBase() string {
	if p, ok := providerByID("fishaudio"); ok && p.BaseURL != "" {
		return strings.TrimRight(p.BaseURL, "/")
	}
	return "https://api.fish.audio"
}

func fishAudioKey() string {
	return ttsKey("fishaudio")
}

func fishAudioModel(c Config) string {
	if m := strings.TrimSpace(c.FishAudioModel); m != "" {
		return m
	}
	return "s3-pro"
}

// ---------------------------------------------------------------- Audio tags & stage-direction mapping

// fishToneTag maps a ViceNet tone name to a Fish Audio S3 Pro [bracket] cue.
func fishToneTag(t *toneDef) string {
	if t == nil {
		return ""
	}
	switch t.Name {
	case "tired":
		return "[sigh]"
	case "annoyed":
		return "[annoyed]"
	case "angry":
		return "[angry]"
	case "shouting":
		return "[shouting]"
	case "threatening":
		return "[low menacing tone]"
	case "suspicious":
		return "[suspicious]"
	case "sarcastic":
		return "[sarcastic]"
	case "amused":
		return "[chuckle]"
	case "happy":
		return "[happy]"
	case "excited":
		return "[excited]"
	case "flirty":
		return "[flirty]"
	case "nervous":
		return "[nervous]"
	case "scared":
		return "[scared]"
	case "sad":
		return "[sad]"
	case "disgusted":
		return "[disgusted]"
	case "surprised":
		return "[surprised]"
	case "whispering":
		return "[whispering]"
	case "drunk":
		return "[drunk]"
	case "pleading":
		return "[pleading]"
	default:
		if strings.Contains(t.Name, "whisper") {
			return "[whispering]"
		}
		return t.Inworld
	}
}

type fishStageRule struct {
	re  *regexp.Regexp
	tag string
}

var fishStageRules = []fishStageRule{
	{regexp.MustCompile(`(?i)\b(giggles?|giggling)\b`), "[giggle]"},
	{regexp.MustCompile(`(?i)\b(chuckles?|chuckling)\b`), "[chuckle]"},
	{regexp.MustCompile(`(?i)\b(laughs?|laughing|cracks up)\b`), "[laugh]"},
	{regexp.MustCompile(`(?i)\b(snickers?|snickering)\b`), "[snicker]"},
	{regexp.MustCompile(`(?i)\b(moans?|moaning)\b`), "[moan]"},
	{regexp.MustCompile(`(?i)\b(groans?|groaning)\b`), "[groan]"},
	{regexp.MustCompile(`(?i)\b(sighs?|sighing)\b`), "[sigh]"},
	{regexp.MustCompile(`(?i)\b(gasps?|gasping)\b`), "[gasp]"},
	{regexp.MustCompile(`(?i)\b(pants?|panting|breathless)\b`), "[panting]"},
	{regexp.MustCompile(`(?i)\b(sobs?|sobbing|crying|cries)\b`), "[sobbing]"},
	{regexp.MustCompile(`(?i)\b(scoffs?|scoffing)\b`), "[scoff]"},
	{regexp.MustCompile(`(?i)\b(snorts?|snorting)\b`), "[snort]"},
	{regexp.MustCompile(`(?i)\b(coughs?|coughing)\b`), "[cough]"},
	{regexp.MustCompile(`(?i)\b(clears? (?:his|her|their) throat)\b`), "[clearing throat]"},
	{regexp.MustCompile(`(?i)\b(yawns?|yawning)\b`), "[yawn]"},
	{regexp.MustCompile(`(?i)\b(whispers?|whispering)\b`), "[whispering]"},
}

var fishBracketRe = regexp.MustCompile(`^\s*\[[^\]]+\]`)

// fishAudioSpokenText converts vocal *roleplay* beats (like *laughs*, *giggles*, *moans*, *sighs*)
// into Fish Audio S3 Pro [bracket] tags while stripping non-vocal stage directions and preserving
// any inline [bracket] tags the LLM already emitted.
func fishAudioSpokenText(raw string) string {
	s := normalizeRP(raw)
	if strings.Contains(s, "*") {
		s = rpPairRe.ReplaceAllStringFunc(s, func(m string) string {
			in := strings.TrimSpace(m[1 : len(m)-1])
			for _, rule := range fishStageRules {
				if rule.re.MatchString(in) {
					return " " + rule.tag + " "
				}
			}
			return " "
		})
	}
	s = strings.ReplaceAll(s, "*", "")
	return strings.Join(strings.Fields(s), " ")
}

// ---------------------------------------------------------------- TTS synthesis

func fishAudioSpeech(c Config, text, voice string, t *toneDef) (*PCM, error) {
	key := fishAudioKey()
	if key == "" {
		return nil, errors.New("no Fish Audio API key (API Keys page)")
	}
	if voice == "" {
		if pool := fishAudioPool(true); len(pool) > 0 {
			voice = pool[0]
		}
	}
	if voice == "" {
		return nil, errors.New("no Fish Audio voice chosen for this line (check API key or fishaudio_male_voices)")
	}
	if t != nil {
		if tag := fishToneTag(t); tag != "" && !fishBracketRe.MatchString(text) {
			text = tag + " " + text
		}
	}
	payload := map[string]any{
		"text":         text,
		"reference_id": voice,
		"format":       "wav",
		"normalize":    true,
		"latency":      "balanced",
	}
	if t != nil && t.Rate > 0 && t.Rate != 1 {
		sp := t.Rate
		if sp < 0.5 {
			sp = 0.5
		}
		if sp > 2.0 {
			sp = 2.0
		}
		payload["prosody"] = map[string]any{"speed": sp}
	}
	body, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", fishAudioBase()+"/v1/tts", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("model", fishAudioModel(c))

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}
	return parseWAV(raw)
}

// ---------------------------------------------------------------- Voice cloning (POST /model)

func fishAudioFindVoice(name string) (string, error) {
	key := fishAudioKey()
	if key == "" {
		return "", nil
	}
	u := fishAudioBase() + "/model?self=true&page_size=20&title=" + url.QueryEscape(name)
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		return "", nil
	}
	var out struct {
		Items []struct {
			ID    string `json:"_id"`
			Title string `json:"title"`
		} `json:"items"`
	}
	_ = json.Unmarshal(raw, &out)
	for _, it := range out.Items {
		if strings.EqualFold(it.Title, name) && it.ID != "" {
			return it.ID, nil
		}
	}
	return "", nil
}

func fishAudioClone(name string, files []string) (string, error) {
	key := fishAudioKey()
	if key == "" {
		return "", errors.New("no Fish Audio API key (API Keys page)")
	}
	wav, secs, err := referenceWAV(files, 15)
	if err != nil {
		return "", err
	}
	if secs < 3 {
		return "", fmt.Errorf("only %.1f s of reference audio (Fish Audio needs 5-15 s)", secs)
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("type", "tts")
	_ = w.WriteField("title", name)
	_ = w.WriteField("description", "Cloned by ViceNet from GTA VI reference audio")
	_ = w.WriteField("train_mode", "fast")
	_ = w.WriteField("visibility", "private")
	part, err := w.CreateFormFile("voices", "reference.wav")
	if err != nil {
		return "", err
	}
	_, _ = part.Write(wav)
	_ = w.Close()

	req, _ := http.NewRequest("POST", fishAudioBase()+"/model", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+key)

	rec := &AICall{Time: time.Now(), Kind: "tts", Role: "voice_clone", Provider: "fishaudio", Model: name, Input: fmt.Sprintf("%.1f s reference", secs)}
	resp, err := httpClient.Do(req)
	if err != nil {
		rec.Error = err.Error()
		recordCall(rec)
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		e := fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(raw), 300))
		rec.Error = e.Error()
		rec.Status = resp.StatusCode
		recordCall(rec)
		return "", e
	}
	var out struct {
		ID string `json:"_id"`
	}
	_ = json.Unmarshal(raw, &out)
	if out.ID == "" {
		e := fmt.Errorf("Fish Audio didn't return a model _id: %s", truncate(string(raw), 200))
		rec.Error = e.Error()
		recordCall(rec)
		return "", e
	}
	rec.Response, rec.Status = out.ID, 200
	recordCall(rec)
	return out.ID, nil
}

// ---------------------------------------------------------------- Public voice library pool (GET /model)

type fishPublicCache struct {
	FetchedAt time.Time `json:"fetched_at"`
	Male      []string  `json:"male"`
	Female    []string  `json:"female"`
}

var (
	fishPubMu       sync.Mutex
	fishPubLoaded   bool
	fishPubFetching bool
	fishPub         fishPublicCache
	fishPubSex      = map[string]string{} // reference_id -> "male" | "female"
)

func fishPublicCacheFile() string {
	return filepath.Join(voicesDir(), "fishaudio_public.json")
}

func loadFishPublicLocked() {
	if fishPubLoaded {
		return
	}
	fishPubLoaded = true
	b, err := os.ReadFile(fishPublicCacheFile())
	if err != nil {
		return
	}
	var pc fishPublicCache
	if json.Unmarshal(b, &pc) == nil {
		fishPub = pc
		for _, id := range pc.Male {
			fishPubSex[id] = "male"
		}
		for _, id := range pc.Female {
			fishPubSex[id] = "female"
		}
	}
}

func fetchFishPublicVoices(tag string) []string {
	key := fishAudioKey()
	if key == "" {
		return nil
	}
	u := fishAudioBase() + "/model?language=en&sort_by=score&page_size=40&tag=" + url.QueryEscape(tag)
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode/100 != 2 {
		return nil
	}
	var out struct {
		Items []struct {
			ID    string   `json:"_id"`
			Title string   `json:"title"`
			Type  string   `json:"type"`
			Tags  []string `json:"tags"`
		} `json:"items"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return nil
	}
	opposite := "female"
	if tag == "female" {
		opposite = "male"
	}
	var ids []string
	for _, it := range out.Items {
		if it.ID == "" || (it.Type != "" && it.Type != "tts") {
			continue
		}
		conflict := false
		for _, tg := range it.Tags {
			if strings.EqualFold(tg, opposite) {
				conflict = true
				break
			}
		}
		if conflict {
			continue
		}
		ids = append(ids, it.ID)
	}
	return ids
}

func refreshFishPublic(syncWait bool) {
	fishPubMu.Lock()
	if fishPubFetching {
		fishPubMu.Unlock()
		return
	}
	fishPubFetching = true
	fishPubMu.Unlock()

	run := func() {
		defer func() {
			fishPubMu.Lock()
			fishPubFetching = false
			fishPubMu.Unlock()
		}()
		male := fetchFishPublicVoices("male")
		female := fetchFishPublicVoices("female")
		if len(male) == 0 && len(female) == 0 {
			return
		}
		fishPubMu.Lock()
		if len(male) > 0 {
			fishPub.Male = male
			for _, id := range male {
				fishPubSex[id] = "male"
			}
		}
		if len(female) > 0 {
			fishPub.Female = female
			for _, id := range female {
				fishPubSex[id] = "female"
			}
		}
		fishPub.FetchedAt = time.Now()
		b, _ := json.MarshalIndent(fishPub, "", "  ")
		fishPubMu.Unlock()
		_ = os.WriteFile(fishPublicCacheFile(), b, 0o644)
		logf("Fish Audio public voice library: %d male, %d female voices cached", len(male), len(female))
	}

	if syncWait {
		run()
	} else {
		go run()
	}
}

// fishAudioPool returns configured Fish Audio voice IDs for the given sex, or fetches
// Fish Audio's English public voice library via GET /model and caches it locally.
func fishAudioPool(male bool) []string {
	c := C()
	if male && len(c.FishAudioMaleVoices) > 0 {
		return c.FishAudioMaleVoices
	}
	if !male && len(c.FishAudioFemaleVoices) > 0 {
		return c.FishAudioFemaleVoices
	}
	fishPubMu.Lock()
	loadFishPublicLocked()
	var pool []string
	if male {
		pool = append(pool, fishPub.Male...)
	} else {
		pool = append(pool, fishPub.Female...)
	}
	stale := fishPub.FetchedAt.IsZero() || time.Since(fishPub.FetchedAt) > 6*time.Hour
	fishPubMu.Unlock()

	if len(pool) == 0 && fishAudioKey() != "" {
		refreshFishPublic(true)
		fishPubMu.Lock()
		if male {
			pool = append(pool, fishPub.Male...)
		} else {
			pool = append(pool, fishPub.Female...)
		}
		fishPubMu.Unlock()
	} else if stale && fishAudioKey() != "" {
		refreshFishPublic(false)
	}
	return pool
}

// fishAudioVoiceClass classifies a Fish Audio reference_id for voiceguard.go.
func fishAudioVoiceClass(v string) string {
	c := C()
	for _, x := range c.FishAudioMaleVoices {
		if x == v {
			return "male"
		}
	}
	for _, x := range c.FishAudioFemaleVoices {
		if x == v {
			return "female"
		}
	}
	fishPubMu.Lock()
	loadFishPublicLocked()
	cl := fishPubSex[v]
	fishPubMu.Unlock()
	if cl != "" {
		return cl
	}
	// If user manually pasted a Fish Audio 32-hex reference_id in MaleVoices/FemaleVoices
	inM, inF := false, false
	for _, x := range c.MaleVoices {
		if x == v {
			inM = true
		}
	}
	for _, x := range c.FemaleVoices {
		if x == v {
			inF = true
		}
	}
	if inM && !inF {
		return "male"
	}
	if inF && !inM {
		return "female"
	}
	return ""
}

// ---------------------------------------------------------------- Voices & Cloning dashboard API

var fishAudioModels = []string{"s3-pro", "drama-3", "s2-pro", "s2.1-pro-free", "s1"}

func webFishAudio(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/voices/fishaudio", func(w http.ResponseWriter, r *http.Request) {
		c := C()
		fishPubMu.Lock()
		loadFishPublicLocked()
		pubM, pubF := len(fishPub.Male), len(fishPub.Female)
		fetched := fishPub.FetchedAt
		fishPubMu.Unlock()

		cloneMu.Lock()
		faClones := []map[string]string{}
		for k, v := range clones {
			if rest, ok := strings.CutPrefix(k, "fishaudio|"); ok {
				faClones = append(faClones, map[string]string{"sample": rest, "voice_id": v})
			}
		}
		cloneMu.Unlock()

		writeJSON(w, map[string]any{
			"active":       c.TTSEngine == "fishaudio",
			"has_key":      fishAudioKey() != "",
			"model":        fishAudioModel(c),
			"models":       fishAudioModels,
			"cloning":      c.VoiceCloning,
			"prefer_bank":  c.PreferBankVoice,
			"male":         c.FishAudioMaleVoices,
			"female":       c.FishAudioFemaleVoices,
			"public_male":  pubM,
			"public_female": pubF,
			"fetched_at":   fetched,
			"clones":       faClones,
		})
	})

	mux.HandleFunc("POST /api/voices/fishaudio", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Key        string   `json:"key"`
			Model      string   `json:"model"`
			Male       []string `json:"male"`
			Female     []string `json:"female"`
			Cloning    *bool    `json:"cloning"`
			PreferBank *bool    `json:"prefer_bank"`
			Use        bool     `json:"use"`
		}
		if readJSON(r, &in) != nil {
			fail(w, 400, "bad request")
			return
		}
		cleanList := func(xs []string) []string {
			var out []string
			for _, s := range xs {
				if s = strings.TrimSpace(s); s != "" {
					out = append(out, s)
				}
			}
			return out
		}
		key := cleanKey(in.Key)
		model := strings.TrimSpace(in.Model)
		updateConfig(func(c *Config) {
			if model != "" {
				c.FishAudioModel = model
			}
			if in.Male != nil {
				c.FishAudioMaleVoices = cleanList(in.Male)
			}
			if in.Female != nil {
				c.FishAudioFemaleVoices = cleanList(in.Female)
			}
			if in.Cloning != nil {
				c.VoiceCloning = *in.Cloning
			}
			if in.PreferBank != nil {
				c.PreferBankVoice = *in.PreferBank
			}
			if key != "" && !isMasked(key) {
				for i := range c.Providers {
					if c.Providers[i].ID == "fishaudio" {
						c.Providers[i].APIKey = key
					}
				}
			}
			if in.Use {
				c.TTSEngine = "fishaudio"
				c.TTSProvider = "fishaudio"
			}
		})
		writeJSON(w, map[string]any{"ok": true})
	})

	mux.HandleFunc("POST /api/voices/fishaudio/refresh", func(w http.ResponseWriter, r *http.Request) {
		if fishAudioKey() == "" {
			fail(w, 400, "paste your Fish Audio API key first")
			return
		}
		refreshFishPublic(true)
		fishPubMu.Lock()
		pubM, pubF := len(fishPub.Male), len(fishPub.Female)
		fishPubMu.Unlock()
		writeJSON(w, map[string]any{"ok": true, "public_male": pubM, "public_female": pubF})
	})
}
