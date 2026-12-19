package main

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Voice banks (2.1.65): which of the game's own voice banks a person speaks with, and that bank's reference
// recording for the voice clone.
//
// The game's line function gets a speaker id whose low 32 bits are the voice hash: the joaat of the voice bank's
// file name (VISE's ambient-speech notes for 1.0.2.1). ViceNet.asi hooks that function (VISE's hook API) and pairs
// each call with the ped whose line started at the same moment, only when it can't be anyone else (one line start,
// one call, within 0.4 s; the player never counts). Here each pairing is a vote: a voice is theirs once it has been
// heard from them twice and has at least two thirds of their votes. The old ambient-voice native isn't used (it
// returns a pointer on this build and crashed).
//
// voicebanks.csv (from the reference archive's lookup table) maps the voice hash to the bank, what kind of person it
// is, and the reference WAV's file name in the archive. The WAVs themselves aren't shipped: put npc_refs.rar (or its
// extracted WAVs) in ViceNet\voices\bank (or the folder set on the Voices page). A .rar there is unpacked once with
// Windows' own tar (Windows 11 reads RAR); if that can't, extract it there yourself.
//
// With a bank found and its WAV there, it's the reference the local engines clone (Qwen3-TTS, Pocket-TTS) before any
// recording ViceNet harvested of them.

//go:embed voicebanks.csv
var voiceBanksCSV []byte

type bankRow struct {
	Member, Bank, Role, Family, Label, Age, Area, Delivery string
	Seconds                                                float64
}

var (
	vbOnce  sync.Once
	vbRows  map[uint32]bankRow
	vbkMu   sync.Mutex
	vbFiles map[string]string // member file name (lower case) -> path on disk
	vbScan  time.Time
	vbUnrar bool
	vbHook  struct {
		On  bool
		Why string
		At  time.Time
	}
	vbStats struct{ Tied, Untied, Player int }
)

func voiceBanks() map[uint32]bankRow {
	vbOnce.Do(func() {
		vbRows = map[uint32]bankRow{}
		r := csv.NewReader(bytes.NewReader(voiceBanksCSV))
		rows, err := r.ReadAll()
		if err != nil || len(rows) < 2 {
			logf("voice banks: the lookup table can't be read (%v)", err)
			return
		}
		col := map[string]int{}
		for i, h := range rows[0] {
			col[h] = i
		}
		get := func(row []string, k string) string {
			if i, ok := col[k]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		for _, row := range rows[1:] {
			v, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(get(row, "native_voice")), "0x"), 16, 32)
			if err != nil || v == 0 {
				continue
			}
			sec, _ := strconv.ParseFloat(get(row, "seconds"), 64)
			vbRows[uint32(v)] = bankRow{Member: get(row, "member"), Bank: strings.TrimSuffix(get(row, "bank"), ".awc"), Role: get(row, "role"),
				Family: get(row, "family"), Label: get(row, "voice_label"), Age: get(row, "age_label"), Area: get(row, "area"), Delivery: get(row, "delivery"), Seconds: sec}
		}
	})
	return vbRows
}

func bankName(h uint32) string {
	if r, ok := voiceBanks()[h]; ok {
		d := r.Bank + " (" + r.Role
		if r.Label != "" {
			d += ", " + strings.ToLower(strings.TrimSpace(r.Age+" "+r.Label))
		}
		return d + ")"
	}
	return "not in the lookup table"
}

func voiceBankDir() string {
	if d := strings.TrimSpace(C().VoiceBankRefs); d != "" {
		if strings.HasSuffix(strings.ToLower(d), ".rar") {
			return filepath.Dir(d)
		}
		return d
	}
	return filepath.Join(voicesDir(), "bank")
}

// bankWAV: the reference recording of that voice bank on disk, or "".
func bankWAV(h uint32) string {
	r, ok := voiceBanks()[h]
	if !ok || r.Member == "" {
		return ""
	}
	vbkMu.Lock()
	defer vbkMu.Unlock()
	if vbFiles == nil || time.Since(vbScan) > 2*time.Minute {
		vbFiles = map[string]string{}
		vbScan = time.Now()
		dir := voiceBankDir()
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(strings.ToLower(p), ".wav") {
				vbFiles[strings.ToLower(d.Name())] = p
			}
			return nil
		})
		if len(vbFiles) == 0 && !vbUnrar {
			vbUnrar = true
			go unpackBankRar(dir)
		}
	}
	return vbFiles[strings.ToLower(r.Member)]
}

// unpackBankRar: the archive in the bank folder unpacked there once (Windows' tar reads RAR on Windows 11).
func unpackBankRar(dir string) {
	rar := strings.TrimSpace(C().VoiceBankRefs)
	if !strings.HasSuffix(strings.ToLower(rar), ".rar") {
		rar = ""
		if m, _ := filepath.Glob(filepath.Join(dir, "*.rar")); len(m) > 0 {
			rar = m[0]
		}
	}
	if rar == "" || !runtimeIsWindows {
		return
	}
	out := filepath.Join(dir, "refs")
	_ = os.MkdirAll(out, 0o755)
	cmd := exec.Command("tar", "-xf", rar, "-C", out)
	hideWindow(cmd)
	b, err := cmd.CombinedOutput()
	if err != nil {
		logf("voice banks: %s couldn't be unpacked with Windows' tar (%v: %s). Extract it into %s yourself.", filepath.Base(rar), err, truncate(strings.TrimSpace(string(b)), 160), out)
		return
	}
	logf("voice banks: %s unpacked into %s", filepath.Base(rar), out)
	vbkMu.Lock()
	vbFiles = nil
	vbkMu.Unlock()
}

// onVoiceBank: a line the game's line function voiced; id is who said it ("" when it couldn't be tied to one ped).
func onVoiceBank(id string, voice uint32, spkHi, key uint32, starts, calls int, player bool) {
	switch {
	case player:
		vbStats.Player++
		return
	case id == "":
		vbStats.Untied++
		if starts == 0 {
			return // nobody ViceNet follows started a line then (someone further off): nothing to say
		}
		docWrite("voicebank", fmt.Sprintf("voice %08X heard (%s), not tied to anyone: %d line starts and %d calls around it", voice, bankName(voice), starts, calls))
		return
	}
	vbStats.Tied++
	n := getNPC(id)
	if n.Key == "" {
		return
	}
	hx := fmt.Sprintf("%08X", voice)
	var was uint32
	votes, total, top, topN := 0, 0, uint32(0), 0
	withNPC(n.Key, func(x *NPC) {
		if x.BankVotes == nil {
			x.BankVotes = map[string]int{}
		}
		x.BankVotes[hx]++
		for k, c := range x.BankVotes {
			total += c
			if c > topN {
				v, _ := strconv.ParseUint(k, 16, 32)
				top, topN = uint32(v), c
			}
		}
		votes = x.BankVotes[hx]
		was = x.GameBank
		if topN >= 2 && topN*3 >= total*2 && x.GameBank != top {
			x.GameBank = top
			if C().TTSEngine == "qwen3tts" || C().TTSEngine == "pockettts" {
				x.FirstVoice = "" // their clone is made from the bank's recording from now on
			}
		}
	})
	docWrite("voicebank", fmt.Sprintf("%s: voice %08X (%s), heard from them %d time(s) [line key %08X, speaker %08X]", n.Name, voice, bankName(voice), votes, key, spkHi))
	if top != was && topN >= 2 && topN*3 >= total*2 {
		ref := "its recording isn't in " + voiceBankDir() + " yet"
		if p := bankWAV(top); p != "" {
			ref = "cloned from " + filepath.Base(p)
		}
		docWrite("voicebank", fmt.Sprintf("%s speaks with voice bank %08X: %s; %s", n.Name, top, bankName(top), ref))
		if was != 0 {
			docWrite("voicebank", fmt.Sprintf("%s: changed from %08X (heard more often as %08X)", n.Name, was, top))
		}
	}
}

func onVoiceBankHook(on bool, why string) {
	vbHook.On, vbHook.Why, vbHook.At = on, why, time.Now()
	if on {
		logf("voice banks: the speech line hook is on (which game voice each person speaks with is learned as they talk)")
	} else if why != "" {
		logf("voice banks: no speech line hook: %s", why)
	}
}

func sendVoiceBankSetting() {
	sendCmd("VBANK", map[bool]string{true: "1", false: "0"}[C().LearnVoiceBanks])
}

func voiceBankStatus() map[string]any {
	n := 0
	refs := 0
	for _, x := range allNPCs() {
		if x.GameBank != 0 {
			n++
			if bankWAV(x.GameBank) != "" {
				refs++
			}
		}
	}
	vbkMu.Lock()
	files := len(vbFiles)
	vbkMu.Unlock()
	return map[string]any{"hook": vbHook.On, "why": vbHook.Why, "tied": vbStats.Tied, "untied": vbStats.Untied, "player": vbStats.Player,
		"people": n, "with_ref": refs, "banks": len(voiceBanks()), "dir": voiceBankDir(), "wavs": files, "install": voiceBankInstallStatus()}
}

func handleVoiceBankLine(line []byte) {
	var v struct {
		ID     string `json:"id"`
		Voice  int64  `json:"voice"`
		SpkHi  int64  `json:"spkhi"`
		Key    int64  `json:"key"`
		Starts int    `json:"starts"`
		Calls  int    `json:"calls"`
		Player bool   `json:"player"`
	}
	if json.Unmarshal(line, &v) == nil {
		onVoiceBank(v.ID, uint32(v.Voice), uint32(v.SpkHi), uint32(v.Key), v.Starts, v.Calls, v.Player)
	}
}

// ---- installing the reference recordings (2.1.66)

var vbInst struct {
	sync.Mutex
	Busy           bool
	Step, Err, Msg string
	Done, Total    int64
}

func vbSetProgress(step string, done, total int64) {
	vbInst.Lock()
	vbInst.Step, vbInst.Done, vbInst.Total = step, done, total
	vbInst.Unlock()
}

// installVoiceBanks: the reference recordings from an archive on this PC (a .zip, or a .rar that Windows' tar can
// read) or from a web address you give, unpacked into the bank folder. ViceNet doesn't host them.
func installVoiceBanks(src string) error {
	src = strings.Trim(strings.TrimSpace(src), "\"")
	if src == "" {
		return fmt.Errorf("give the path of npc_refs.zip / npc_refs.rar on this PC, or a web address to download it from")
	}
	vbInst.Lock()
	if vbInst.Busy {
		vbInst.Unlock()
		return fmt.Errorf("already installing")
	}
	vbInst.Busy, vbInst.Err, vbInst.Msg = true, "", ""
	vbInst.Unlock()
	go func() {
		err := doInstallVoiceBanks(src)
		vbInst.Lock()
		vbInst.Busy, vbInst.Step = false, ""
		if err != nil {
			vbInst.Err = err.Error()
			logf("voice banks: install failed: %v", err)
		}
		vbInst.Unlock()
	}()
	return nil
}

func doInstallVoiceBanks(src string) error {
	dir := voiceBankDir()
	out := filepath.Join(dir, "refs")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	arch := src
	if strings.HasPrefix(strings.ToLower(src), "http://") || strings.HasPrefix(strings.ToLower(src), "https://") {
		ext := ".zip"
		if strings.Contains(strings.ToLower(src), ".rar") {
			ext = ".rar"
		}
		arch = filepath.Join(dir, "download"+ext)
		if err := downloadP(src, arch, "Downloading the voice bank recordings", "", vbSetProgress); err != nil {
			return err
		}
		defer os.Remove(arch)
	} else if !fileExists(arch) {
		return fmt.Errorf("%s isn't there", arch)
	}
	vbSetProgress("Unpacking", 0, 0)
	if strings.HasSuffix(strings.ToLower(arch), ".zip") {
		if err := unzip(arch, out); err != nil {
			return fmt.Errorf("unpacking: %v", err)
		}
	} else {
		cmd := exec.Command("tar", "-xf", arch, "-C", out)
		hideWindow(cmd)
		if b, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("Windows' tar couldn't unpack it (%v: %s); use a .zip, or extract it into %s yourself", err, truncate(strings.TrimSpace(string(b)), 160), out)
		}
	}
	vbkMu.Lock()
	vbFiles, vbUnrar = nil, true
	vbkMu.Unlock()
	found := 0
	for h := range voiceBanks() {
		if bankWAV(h) != "" {
			found++
		}
	}
	msg := fmt.Sprintf("%d of %d voice bank recordings installed in %s", found, len(voiceBanks()), out)
	vbInst.Lock()
	vbInst.Msg = msg
	vbInst.Unlock()
	logf("voice banks: %s", msg)
	if found == 0 {
		return fmt.Errorf("no recordings with the expected names were in it")
	}
	return nil
}

func voiceBankInstallStatus() map[string]any {
	vbInst.Lock()
	defer vbInst.Unlock()
	return map[string]any{"busy": vbInst.Busy, "step": vbInst.Step, "done": vbInst.Done, "total": vbInst.Total, "error": vbInst.Err, "msg": vbInst.Msg}
}
