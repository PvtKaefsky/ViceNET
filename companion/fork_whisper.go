package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	whisperDefaultEN    = "ggml-base.en.bin"
	whisperDefaultOther = "ggml-base.bin"
	whisperSilentText   = "whisper-server didn't start; see whisper\\server.log"
)

var (
	whisperReadyLimit   = 30 * time.Second
	whisperReadyRequest = 2 * time.Second
	whisperLateLimit    = 10 * time.Minute
	whisperSwapLimit    = 10 * time.Second
	whSilent            *exec.Cmd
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

// whisperSwapBuild unpacks a build beside the installed one and puts it in its place. On an error the installed
// build stays.
func whisperSwapBuild(zipPath string) error {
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
		}
	}()
}
