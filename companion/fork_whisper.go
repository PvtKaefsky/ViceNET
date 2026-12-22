package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	whisperDefaultEN    = "ggml-base.en.bin"
	whisperDefaultOther = "ggml-base.bin"
	whisperAdvisedGPU   = "ggml-large-v3-turbo-q5_0.bin"
	whisperAdvisedCPU   = "ggml-small.bin"
	whisperAdvised      = " - recommended"
	whisperSilentText   = "whisper-server didn't start; see whisper\\server.log"
	whisperVAD          = "ggml-silero-v6.2.0.bin"
	whisperVADURL       = "https://huggingface.co/ggml-org/whisper-vad/resolve/main/" + whisperVAD
	whisperVADSHA       = "2aa269b785eeb53a82983a20501ddf7c1d9c48e33ab63a41391ac6c9f7fb6987"
)

var (
	whisperReadyLimit   = 30 * time.Second
	whisperReadyRequest = 2 * time.Second
	whisperLateLimit    = 10 * time.Minute
	whisperSwapLimit    = 10 * time.Second
	whisperWarmLimit    = 2 * time.Minute
	whisperEarlyStop    = 20 * time.Second
	whSilent            *exec.Cmd
	whisperWarming      sync.WaitGroup
)

type whisperAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
}

var whisperPins = map[bool]whisperAsset{
	false: {Name: "whisper-bin-x64.zip", URL: whisperPinned + "whisper-bin-x64.zip",
		Digest: "sha256:ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b"},
	true: {Name: "whisper-bin-win-cuda-12.4.0-x64.zip", URL: whisperPinned + "whisper-bin-win-cuda-12.4.0-x64.zip",
		Digest: "sha256:34f872ce724ca1ff0a4afca481853e5ee74250f8cb22153e499f953562846039"},
}

// sha is the asset's published SHA-256 in hex, or "" where the release gives none.
func (a whisperAsset) sha() string {
	h, ok := strings.CutPrefix(strings.ToLower(a.Digest), "sha256:")
	if b, err := hex.DecodeString(h); !ok || err != nil || len(b) != 32 {
		return ""
	}
	return h
}

func whisperGPUName(n string) bool {
	return strings.Contains(n, "cuda") || strings.Contains(n, "cublas")
}

// whisperHasGPU reports whether the installed build is a CUDA one, by its ggml-cuda library.
func whisperHasGPU() bool {
	exe := whisperExe()
	if exe == "" {
		return false
	}
	files, _ := os.ReadDir(filepath.Dir(exe))
	return slices.ContainsFunc(files, func(f os.DirEntry) bool {
		return strings.HasPrefix(strings.ToLower(f.Name()), "ggml-cuda")
	})
}

func whisperBuildURLFile(bin string) string { return filepath.Join(bin, "build.url") }

func whisperBuildIsFrom(gpu bool, url string) bool {
	b, _ := os.ReadFile(whisperBuildURLFile(filepath.Join(whisperDir(), "bin")))
	return whisperExe() != "" && gpu == whisperHasGPU() && string(b) == url
}

// whisperUpdateBuild installs asset unless the installed build came from its URL. Where that fails and the installed
// build is of the wanted kind, it stays, the Live Feed says why, and the error is nil.
func whisperUpdateBuild(gpu bool, asset whisperAsset) error {
	if whisperBuildIsFrom(gpu, asset.URL) {
		return nil
	}
	usable := whisperExe() != "" && gpu == whisperHasGPU()
	err := whisperInstallBuild(gpu, asset)
	if err == nil || !usable || whisperExe() == "" {
		return err
	}
	logf("whisper: the installed build stays: %v", err)
	publish("system", "", "The installed Whisper build stays: "+err.Error(), nil)
	return nil
}

// whisperInstallBuild downloads asset, or the pinned build where that fails and it is not the installed one, and puts it
// in place of the installed build.
func whisperInstallBuild(gpu bool, asset whisperAsset) error {
	zipPath := filepath.Join(whisperDir(), asset.Name)
	if err := whisperDownload(asset.URL, zipPath, "downloading "+asset.Name, asset.sha()); err != nil {
		pin := whisperPins[gpu]
		manual := fmt.Sprintf("Manual install: download %s from %s and unzip it into %s", pin.Name, pin.URL, filepath.Join(whisperDir(), "bin"))
		if asset.URL == pin.URL || whisperBuildIsFrom(gpu, pin.URL) {
			return fmt.Errorf("%v. %s", err, manual)
		}
		logf("whisper: %v; trying the pinned build", err)
		asset, zipPath = pin, filepath.Join(whisperDir(), pin.Name)
		if err2 := whisperDownload(pin.URL, zipPath, "downloading "+pin.Name+" (pinned build)", pin.sha()); err2 != nil {
			return fmt.Errorf("%v; %v. %s", err, err2, manual)
		}
	}
	defer os.Remove(zipPath)
	setProgress("unpacking "+filepath.Base(zipPath), 0, 0)
	return whisperSwapBuild(zipPath, asset.URL)
}

func whisperModelFile(m string) string {
	return filepath.Join(whisperDir(), "models", filepath.Base(m))
}

// whisperModelToInstall is the model file that an install of model downloads; "" stands for the configured one.
// The stored English default counts as no choice, so another language gets the multilingual default.
func whisperModelToInstall(model string) string {
	if model == "" {
		model = C().WhisperModel
	}
	if model == "" || filepath.Base(model) == whisperDefaultEN {
		if curLang().Code == "en" {
			return whisperDefaultEN
		}
		return whisperDefaultOther
	}
	return filepath.Base(model)
}

// whisperModelInUse is the model file the server loads. Where the language's default is not installed and the other
// default is, that one.
func whisperModelInUse() string {
	m := whisperModelToInstall("")
	if stored := C().WhisperModel; (stored != "" && filepath.Base(stored) != whisperDefaultEN) || fileExists(whisperModelFile(m)) {
		return m
	}
	for _, d := range []string{whisperDefaultEN, whisperDefaultOther} {
		if fileExists(whisperModelFile(d)) {
			return d
		}
	}
	return m
}

// whisperMarkedModels is whisperModels with the model recommended for this PC marked in its label: whisperAdvisedGPU
// where NVIDIA's driver is installed, whisperAdvisedCPU elsewhere.
func whisperMarkedModels() []WhisperModel {
	advised, mark := whisperAdvisedCPU, whisperAdvised
	if fileExists(filepath.Join(os.Getenv("SystemRoot"), "System32", "nvcuda.dll")) {
		advised, mark = whisperAdvisedGPU, whisperAdvised+" with the NVIDIA GPU build"
	}
	list := slices.Clone(whisperModels)
	for i := range list {
		list[i].Label = strings.TrimSuffix(list[i].Label, whisperAdvised)
		if list[i].File == advised {
			list[i].Label += mark
		}
	}
	return list
}

func whisperModelSHA(file string) string {
	for _, m := range whisperModels {
		if m.File == file {
			return m.SHA256
		}
	}
	return ""
}

// whisperDownload downloads url into dest and keeps it only when its SHA-256 is sha. An unknown sha is an error.
func whisperDownload(url, dest, step, sha string) error {
	if sha == "" {
		return fmt.Errorf("%s: no SHA-256 is known for this file, so it can't be checked and isn't installed", step)
	}
	return download(url, dest, step, sha)
}

// whisperInstallVAD downloads the speech detection file where it is missing. A failure is logged and stops nothing.
func whisperInstallVAD() {
	if p := whisperModelFile(whisperVAD); !fileExists(p) {
		if err := whisperDownload(whisperVADURL, p, "downloading "+whisperVAD, whisperVADSHA); err != nil {
			logf("whisper: no speech detection: %v", err)
		}
	}
}

// whisperFlags returns the server flags that the benchmark set: language detection, and speech detection where its
// file is installed.
func whisperFlags() []string {
	flags := []string{"-l", "auto"}
	vad := whisperModelFile(whisperVAD)
	if !fileExists(vad) {
		return flags
	}
	return append(flags, "--vad", "-vm", vad, "-vp", "400")
}

// whisperStopHint tells the player of the GPU build how to get back to the CPU build. It is "" on the CPU build.
func whisperStopHint() string {
	if !whisperHasGPU() {
		return ""
	}
	return ". To go back to the CPU build, clear the CUDA checkbox on the Whisper page and install again"
}

// whisperSayStopped reports a server that ran for a while and then stopped by itself.
func whisperSayStopped(why string) {
	logf("local Whisper: %s", why)
	publish("system", "", "Local Whisper: "+why, nil)
}

// whisperWarmUp sends the GPU build one silent second with speech detection off, so that the model runs once before
// the player speaks. It does not wait for the answer, which whisperWarming tracks, and does nothing on the CPU build.
func whisperWarmUp() {
	if !whisperHasGPU() {
		return
	}
	whisperWarming.Add(1)
	go func() {
		defer whisperWarming.Done()
		whisperSendSilence(whisperURL() + "/v1/audio/transcriptions")
	}()
}

func whisperSendSilence(url string) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("vad", "false")
	fw, _ := mw.CreateFormFile("file", "silence.wav")
	_, _ = fw.Write(makeWAV(&PCM{Rate: 16000, Data: make([]int16, 16000)}))
	_ = mw.Close()
	start := time.Now()
	resp, err := (&http.Client{Timeout: whisperWarmLimit}).Post(url, mw.FormDataContentType(), &body)
	if err != nil {
		logf("local Whisper warm-up: %v", err)
		return
	}
	resp.Body.Close()
	logf("local Whisper warm-up: HTTP %d after %.1f s", resp.StatusCode, time.Since(start).Seconds())
}

// whisperSwapBuild unpacks the build that came from url beside the installed one and puts it in its place. On an error
// the installed build stays.
func whisperSwapBuild(zipPath, url string) error {
	bin := filepath.Join(whisperDir(), "bin")
	next, old := bin+".new", bin+".old"
	defer os.RemoveAll(next)
	if err := os.RemoveAll(next); err != nil {
		return err
	}
	if err := unzip(zipPath, next); err != nil {
		return err
	}
	if whisperExeIn(next) == "" {
		return fmt.Errorf("%s has no whisper-server.exe (the release layout changed?)", filepath.Base(zipPath))
	}
	if err := os.WriteFile(whisperBuildURLFile(next), []byte(url), 0o644); err != nil {
		return err
	}
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	stopWhisper()
	if err := whisperRename(bin, old); err != nil {
		return err
	}
	if err := whisperRename(next, bin); err != nil {
		if back := whisperRename(old, bin); back != nil {
			return fmt.Errorf("%v; the previous build is in %s: %v", err, old, back)
		}
		return err
	}
	_ = os.RemoveAll(old)
	return nil
}

func whisperRename(from, to string) error {
	deadline := time.Now().Add(whisperSwapLimit)
	for {
		err := os.Rename(from, to)
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// whisperAnswers waits until the server at url answers an HTTP request, done closes, or limit passes.
func whisperAnswers(done <-chan struct{}, url string, limit time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cl := &http.Client{Timeout: whisperReadyRequest}
	for {
		select {
		case <-done:
			return false
		case <-ctx.Done():
			return false
		case <-time.After(500 * time.Millisecond):
		}
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			return false
		}
		if resp, err := cl.Do(req); err == nil {
			resp.Body.Close()
			return true
		}
	}
}

// whisperNotReady marks a server that is running and does not answer, and clears the mark if it answers later, as
// after a slow first load of a model onto the GPU.
func whisperNotReady(cmd *exec.Cmd, done <-chan struct{}, url string) {
	whMu.Lock()
	defer whMu.Unlock()
	select {
	case <-done:
		return
	default:
	}
	if whCmd != cmd {
		return
	}
	whSilent, whErr = cmd, whisperSilentText
	go func() {
		if !whisperAnswers(done, url, whisperLateLimit) {
			return
		}
		whMu.Lock()
		defer whMu.Unlock()
		if whSilent == cmd {
			whSilent = nil
			if whErr == whisperSilentText {
				whErr = ""
			}
			logf("local Whisper running on %s", url)
			whisperWarmUp()
		}
	}()
}
