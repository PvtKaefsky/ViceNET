package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	whCPUZip = "whisper-bin-x64.zip"
	whGPUZip = "whisper-bin-win-cuda-12.4.0-x64.zip"
)

type whisperToStub struct{ host string }

func (s whisperToStub) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Hostname() == "127.0.0.1" {
		return (&http.Transport{DisableKeepAlives: true}).RoundTrip(r)
	}
	r = r.Clone(r.Context())
	r.Header.Set("X-Stub-Host", r.URL.Host)
	r.URL.Scheme, r.URL.Host, r.Host = "http", s.host, s.host
	return (&http.Transport{DisableKeepAlives: true}).RoundTrip(r)
}

func whisperEmptyFolder(t *testing.T) {
	t.Helper()
	if baseDir != os.Getenv("VICENET_DOCS") {
		if os.Getenv("VN_REALCLOTH") != "" {
			t.Skip("VN_REALCLOTH points baseDir at a real game folder")
		}
		t.Fatalf("baseDir %q is not the test folder", baseDir)
	}
	dir := whisperDir()
	empty := func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	}
	empty()
	t.Cleanup(empty)
}

func whisperSandbox(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	t.Setenv("VICENET_WHISPER_TEST", "1")
	whisperEmptyFolder(t)
	oldCfg, oldTransport := C(), http.DefaultTransport
	updateConfig(func(c *Config) { c.WhisperModel, c.WhisperGPU, c.Language = whisperDefaultEN, false, "en" })
	srv := httptest.NewServer(h)
	http.DefaultTransport = whisperToStub{srv.Listener.Addr().String()}
	t.Cleanup(func() {
		whisperWarming.Wait()
		http.DefaultTransport = oldTransport
		srv.Close()
		updateConfig(func(c *Config) { *c = oldCfg })
		whMu.Lock()
		whErr, whState, whFails = "", "not installed", 0
		whMu.Unlock()
	})
}

func whisperPut(t *testing.T, size int64, parts ...string) {
	t.Helper()
	p := filepath.Join(append([]string{whisperDir()}, parts...)...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
}

func whisperBuildFrom(t *testing.T, url string) {
	t.Helper()
	if err := os.WriteFile(whisperBuildURLFile(filepath.Join(whisperDir(), "bin")), []byte(url), 0o644); err != nil {
		t.Fatal(err)
	}
}

func whisperStubServer(t *testing.T, script string) {
	t.Helper()
	whisperPut(t, 1, "bin", "whisper-server")
	exe := filepath.Join(whisperDir(), "bin", "whisper-server")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(exe, 0o755); err != nil {
		t.Fatal(err)
	}
}

func whisperZip(t *testing.T, gpu bool) []byte {
	t.Helper()
	names := []string{"Release/whisper-server", "Release/whisper-server.exe", "Release/ggml.dll"}
	if gpu {
		names = append(names, "Release/ggml-cuda.dll")
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, n := range names {
		w, err := z.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(n))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func whisperSum(b []byte) string {
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

func whisperReleases(t *testing.T, digests map[string]string) []byte {
	t.Helper()
	assets := []map[string]string{}
	for _, n := range []string{whCPUZip, whGPUZip} {
		if d, ok := digests[n]; ok {
			assets = append(assets, map[string]string{"name": n, "browser_download_url": "https://github.com/stub/" + n, "digest": d})
		}
	}
	b, err := json.Marshal([]map[string]any{
		{"tag_name": "v1.9.6", "assets": []any{}},
		{"tag_name": "b5907", "prerelease": true, "assets": assets},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func whisperInstallAndWait(t *testing.T, model string, gpu bool) string {
	t.Helper()
	if err := installWhisper(model, gpu); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		whMu.Lock()
		busy, msg := whInstalling, whErr
		whMu.Unlock()
		if !busy && msg != "" {
			return msg
		}
	}
	t.Fatal("the install did not end")
	return ""
}

func whisperLeftovers(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, p := range []string{"*.zip", "*.part", "bin.*", "models/*.part"} {
		m, _ := filepath.Glob(filepath.Join(whisperDir(), p))
		out = append(out, m...)
	}
	return out
}

func Test_WHIS_1_SwitchInstallsTheGPUBuild(t *testing.T) {
	builds := map[string][]byte{whCPUZip: whisperZip(t, false), whGPUZip: whisperZip(t, true)}
	early := false
	whisperSandbox(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/releases") {
			_, _ = w.Write(whisperReleases(t, map[string]string{whCPUZip: whisperSum(builds[whCPUZip]), whGPUZip: whisperSum(builds[whGPUZip])}))
			return
		}
		early = early || C().WhisperGPU
		_, _ = w.Write(builds[filepath.Base(r.URL.Path)])
	})
	whisperPut(t, 1, "bin", "Release", "whisper-server")
	whisperPut(t, 1, "bin", "Release", "only-in-cpu.dll")
	whisperPut(t, 11<<20, "models", whisperDefaultEN)
	whisperInstallAndWait(t, whisperDefaultEN, true)
	if early {
		t.Error("whisper_gpu was true before the download ended")
	}
	if !C().WhisperGPU || !whisperHasGPU() {
		t.Errorf("whisper_gpu %v, GPU build installed %v", C().WhisperGPU, whisperHasGPU())
	}
	if fileExists(filepath.Join(whisperDir(), "bin", "Release", "only-in-cpu.dll")) {
		t.Error("files of the CPU build are left in the GPU build")
	}
	if l := whisperLeftovers(t); len(l) != 0 {
		t.Errorf("left behind: %v", l)
	}
	whisperInstallAndWait(t, whisperDefaultEN, false)
	if C().WhisperGPU || whisperHasGPU() {
		t.Errorf("back to the CPU: whisper_gpu %v, GPU build installed %v", C().WhisperGPU, whisperHasGPU())
	}
}

func Test_WHIS_1_NoChoiceKeepsTheBuild(t *testing.T) {
	whisperSandbox(t, http.NotFound)
	whisperPut(t, 1, "bin", "Release", "whisper-server")
	whisperPut(t, 1, "bin", "Release", "ggml-cuda.dll")
	whisperPut(t, 11<<20, "models", whisperDefaultEN)
	if whisperStatus()["gpu"] != true {
		t.Error("the dashboard does not show the installed GPU build")
	}
	whisperInstallAndWait(t, "", false)
	if !whisperHasGPU() || !C().WhisperGPU {
		t.Error("an install without a choice left the GPU build")
	}
}

func Test_WHIS_2_FailedSwitchKeepsTheCPUBuild(t *testing.T) {
	downloads, failing := 0, whGPUZip
	gpu := whisperZip(t, true)
	whisperSandbox(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/releases") {
			_, _ = w.Write(whisperReleases(t, map[string]string{whGPUZip: whisperSum(gpu)}))
			return
		}
		downloads++
		if filepath.Base(r.URL.Path) != failing {
			_, _ = w.Write(gpu)
			return
		}
		http.Error(w, "no", http.StatusBadGateway)
	})
	whisperPut(t, 1, "bin", "Release", "whisper-server")
	whisperPut(t, 11<<20, "models", whisperDefaultEN)
	whisperPut(t, 11<<20, "models", "ggml-small.bin")
	for try, model := range []string{"ggml-small.bin", "ggml-small.bin", "ggml-base.bin", "ggml-base.bin"} {
		if try == 2 {
			failing = model
		}
		before := downloads
		msg := whisperInstallAndWait(t, model, true)
		if !strings.Contains(msg, failing) || whisperStatus()["error"] != msg {
			t.Errorf("try %d: error %q, shown %q", try, msg, whisperStatus()["error"])
		}
		if downloads == before {
			t.Errorf("try %d downloaded nothing", try)
		}
		if C().WhisperGPU || whisperHasGPU() || C().WhisperModel != whisperDefaultEN || !whisperInstalled() {
			t.Errorf("try %d: whisper_gpu %v, model %s, installed %v", try, C().WhisperGPU, C().WhisperModel, whisperInstalled())
		}
	}
}

func Test_WHIS_2_BadBuildKeepsTheCPUBuild(t *testing.T) {
	whisperSandbox(t, http.NotFound)
	whisperPut(t, 1, "bin", "Release", "whisper-server")
	p := filepath.Join(whisperDir(), "x.zip")
	var b bytes.Buffer
	if err := zip.NewWriter(&b).Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := whisperSwapBuild(p, "x"); err == nil || !strings.Contains(err.Error(), "whisper-server") {
		t.Errorf("error: %v", err)
	}
	if whisperExe() == "" {
		t.Error("the installed build is gone")
	}
}

func Test_WHIS_4_DamagedDownloadIsNotInstalled(t *testing.T) {
	whisperSandbox(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/releases") {
			_, _ = w.Write(whisperReleases(t, map[string]string{whCPUZip: whisperSum([]byte("good"))}))
			return
		}
		_, _ = w.Write([]byte("damaged"))
	})
	whisperPut(t, 11<<20, "models", whisperDefaultEN)
	msg := whisperInstallAndWait(t, whisperDefaultEN, false)
	if !strings.Contains(msg, whCPUZip) || !strings.Contains(msg, "damaged") || whisperExe() != "" {
		t.Errorf("build: error %q, exe %q", msg, whisperExe())
	}
	whisperPut(t, 1, "bin", "Release", "whisper-server")
	msg = whisperInstallAndWait(t, "ggml-small.bin", false)
	if !strings.Contains(msg, "ggml-small.bin") || !strings.Contains(msg, "damaged") || fileExists(whisperModelFile("ggml-small.bin")) {
		t.Errorf("model: error %q", msg)
	}
	if l := whisperLeftovers(t); len(l) != 0 {
		t.Errorf("left behind: %v", l)
	}
}

func Test_WHIS_5_UnknownSHAIsNotInstalled(t *testing.T) {
	asked := map[string]bool{}
	whisperSandbox(t, func(w http.ResponseWriter, r *http.Request) {
		asked[r.URL.Path] = true
		if strings.HasSuffix(r.URL.Path, "/releases") {
			_, _ = w.Write(whisperReleases(t, map[string]string{whCPUZip: ""}))
			return
		}
		http.NotFound(w, r)
	})
	whisperPut(t, 11<<20, "models", whisperDefaultEN)
	msg := whisperInstallAndWait(t, whisperDefaultEN, false)
	if !strings.Contains(msg, whCPUZip+": no SHA-256") || whisperExe() != "" || asked["/stub/"+whCPUZip] {
		t.Errorf("build: error %q, asked %v", msg, asked)
	}
	whisperPut(t, 1, "bin", "Release", "whisper-server")
	msg = whisperInstallAndWait(t, "ggml-other.bin", false)
	if !strings.Contains(msg, "ggml-other.bin model: no SHA-256") || asked["/ggerganov/whisper.cpp/resolve/main/ggml-other.bin"] {
		t.Errorf("model: error %q", msg)
	}
	hash := regexp.MustCompile(`^[0-9a-f]{64}$`)
	for _, m := range whisperModels {
		if !hash.MatchString(m.SHA256) {
			t.Errorf("%s has no SHA-256", m.File)
		}
	}
	for _, d := range []string{"", "sha512:" + strings.Repeat("a", 64), "sha256:" + strings.Repeat("a", 63), "sha256:" + strings.Repeat("z", 64)} {
		if s := (whisperAsset{Digest: d}).sha(); s != "" {
			t.Errorf("digest %q read as %q", d, s)
		}
	}
}

func Test_WHIS_6_RussianGetsTheMultilingualDefault(t *testing.T) {
	whisperSandbox(t, http.NotFound)
	updateConfig(func(c *Config) { c.Language = "ru" })
	check := func(when, want string) {
		t.Helper()
		if got := whisperModelToInstall(""); got != whisperDefaultOther {
			t.Errorf("%s: to install %s", when, got)
		}
		if got := whisperModelToInstall(whisperDefaultEN); got != whisperDefaultOther {
			t.Errorf("%s: to install on the dashboard's click %s", when, got)
		}
		if got := filepath.Base(whisperModelPath()); got != want || whisperStatus()["selected_model"] != want {
			t.Errorf("%s: in use %s, shown %v, want %s", when, got, whisperStatus()["selected_model"], want)
		}
	}
	check("nothing installed", "ggml-base.bin")
	whisperPut(t, 11<<20, "models", "ggml-base.en.bin")
	check("base.en installed", "ggml-base.en.bin")
	whisperPut(t, 11<<20, "models", "ggml-base.bin")
	check("both installed", "ggml-base.bin")
}

func Test_WHIS_7_EnglishAndChosenModelsStay(t *testing.T) {
	whisperSandbox(t, http.NotFound)
	for _, c := range [][3]string{{"en", "ggml-base.en.bin", "ggml-base.en.bin"}, {"ru", "ggml-small.en.bin", "ggml-small.en.bin"}} {
		updateConfig(func(cfg *Config) { cfg.Language, cfg.WhisperModel = c[0], c[1] })
		if in, use := whisperModelToInstall(""), filepath.Base(whisperModelPath()); in != c[2] || use != c[2] {
			t.Errorf("%s with %s: to install %s, in use %s", c[0], c[1], in, use)
		}
	}
}

func Test_WHIS_7_EnglishKeepsAnInstalledMultilingualDefault(t *testing.T) {
	whisperSandbox(t, http.NotFound)
	whisperPut(t, 11<<20, "models", "ggml-base.bin")
	if use := whisperModelInUse(); use != "ggml-base.bin" {
		t.Errorf("in use %s", use)
	}
}

func Test_WHIS_1_RenameWaitsForAHeldFolder(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	time.AfterFunc(300*time.Millisecond, func() { _ = os.Mkdir(from, 0o755) })
	if err := whisperRename(from, to); err != nil || !fileExists(to) {
		t.Errorf("rename: %v", err)
	}
}

func Test_WHIS_8_PrereleaseBuildsAreSeen(t *testing.T) {
	whisperSandbox(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Stub-Host") != "api.github.com" {
			t.Errorf("asked %s", r.Header.Get("X-Stub-Host"))
		}
		_, _ = w.Write(whisperReleases(t, map[string]string{whCPUZip: "sha256:1", whGPUZip: "sha256:2"}))
	})
	for gpu, want := range map[bool]string{true: whGPUZip, false: whCPUZip} {
		if a := whisperAssetURL(gpu); a.Name != want || a.URL != "https://github.com/stub/"+want {
			t.Errorf("gpu %v: %+v", gpu, a)
		}
	}
}

func Test_WHIS_9_NoGPUBuildAsTheCPUOne(t *testing.T) {
	var assets []whisperAsset
	for _, n := range []string{whGPUZip, "whisper-cublas-12.4.0-bin-x64.zip", "whisper-bin-arm64-x64.zip"} {
		assets = append(assets, whisperAsset{Name: n, URL: n})
	}
	if a := pickWhisperAsset(assets, false); a.URL != "" {
		t.Errorf("CPU build: %s", a.Name)
	}
	if a := pickWhisperAsset([]whisperAsset{{Name: whCPUZip, URL: whCPUZip}}, true); a.URL != "" {
		t.Errorf("GPU build: %s", a.Name)
	}
}

func Test_WHIS_11_WizardKeepsTheGPUBuildAndTheModel(t *testing.T) {
	page, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`post\('/api/fw/whisper/install',(\{[^}]*\})\)[^"]*"[^>]*>Install local Whisper<`).FindSubmatch(page)
	if m == nil {
		t.Fatal("the wizard's button was not found")
	}
	const model = "ggml-large-v3-turbo-q5_0.bin"
	asked := make(chan string, 9)
	whisperSandbox(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/releases") {
			asked <- r.URL.Path
		}
		http.NotFound(w, r)
	})
	updateConfig(func(c *Config) { c.WhisperModel, c.WhisperGPU = model, true })
	whisperPut(t, 11<<20, "models", model)
	whisperPut(t, 1, "models", whisperVAD)
	whisperPut(t, 1, "bin", "ggml-cuda.dll")
	whisperPut(t, 1, "bin", "whisper-server")
	whisperBuildFrom(t, whisperPins[true].URL)
	var in struct {
		Model string `json:"model"`
		GPU   bool   `json:"gpu"`
	}
	if err := json.Unmarshal(m[1], &in); err != nil {
		t.Fatalf("%s: %v", m[1], err)
	}
	whisperInstallAndWait(t, in.Model, in.GPU)
	if c := C(); c.WhisperModel != model || !c.WhisperGPU || !whisperHasGPU() || len(asked) != 0 {
		t.Errorf("model %s, gpu %v, GPU build %v, %d downloads", c.WhisperModel, c.WhisperGPU, whisperHasGPU(), len(asked))
	}
}

func Test_WHIS_13_OneModelIsRecommended(t *testing.T) {
	whisperSandbox(t, http.NotFound)
	windows := t.TempDir()
	t.Setenv("SystemRoot", windows)
	check := func(pc, want, mark string) {
		t.Helper()
		var marked []string
		for _, m := range whisperStatus()["models"].([]WhisperModel) {
			if strings.Contains(m.Label, "recommended") {
				marked = append(marked, m.File)
				if !strings.HasSuffix(m.Label, mark) {
					t.Errorf("%s: %q does not end in %q", pc, m.Label, mark)
				}
			}
			if k := i18nNum.ReplaceAllString(fmt.Sprintf("%s (%d MB)", m.Label, m.SizeMB), "#"); forkRu[k] == "" {
				t.Errorf("%s: %q has no dictionary entry", pc, k)
			}
		}
		if !slices.Equal(marked, []string{want}) {
			t.Errorf("%s: marked %v, want %s", pc, marked, want)
		}
		for lang, def := range map[string]string{"en": "ggml-base.en.bin", "ru": "ggml-base.bin"} {
			updateConfig(func(c *Config) { c.Language = lang })
			if in, use := whisperModelToInstall(""), whisperModelInUse(); in != def || use != def {
				t.Errorf("%s in %s: to install %s, in use %s", pc, lang, in, use)
			}
		}
	}
	check("no NVIDIA driver", "ggml-small.bin", " - recommended")
	if err := os.Mkdir(filepath.Join(windows, "System32"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(windows, "System32", "nvcuda.dll"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	check("NVIDIA driver", "ggml-large-v3-turbo-q5_0.bin", " - recommended with the NVIDIA GPU build")
}

func Test_WHIS_12_StoppedServerSaysWhy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stub server is a shell script")
	}
	for _, gpu := range []bool{true, false} {
		whisperSandbox(t, http.NotFound)
		updateConfig(func(c *Config) { c.WhisperPort = 1 })
		whisperPut(t, 11<<20, "models", whisperDefaultEN)
		whisperPut(t, 1, "models", whisperVAD)
		if gpu {
			whisperPut(t, 1, "bin", "ggml-cuda.dll")
		}
		whisperStubServer(t, "echo out of video memory\nexit 3\n")
		whisperBuildFrom(t, whisperPins[gpu].URL)
		whisperInstallAndWait(t, "", false)
		msg := ""
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && !strings.Contains(msg, "out of video memory"); time.Sleep(20 * time.Millisecond) {
			msg, _ = whisperStatus()["error"].(string)
		}
		if !strings.Contains(msg, "out of video memory") || strings.Contains(msg, "go back to the CPU build") != gpu {
			t.Errorf("GPU build %v: error: %s", gpu, msg)
		}
	}
}

func Test_WHIS_15_LaterStopIsReported(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stub server is a shell script")
	}
	oldEarly := whisperEarlyStop
	whisperEarlyStop = 0
	t.Cleanup(func() { whisperEarlyStop = oldEarly })
	said := func(after int64) string {
		hubMu.Lock()
		defer hubMu.Unlock()
		for _, it := range feed {
			if it.ID > after && it.Kind == "system" && strings.Contains(it.Text, "whisper-server stopped") {
				return it.Text
			}
		}
		return ""
	}
	last := func() int64 {
		hubMu.Lock()
		defer hubMu.Unlock()
		return feedID
	}
	for _, gpu := range []bool{true, false} {
		whisperSandbox(t, http.NotFound)
		updateConfig(func(c *Config) { c.WhisperPort = 1 })
		whisperPut(t, 11<<20, "models", whisperDefaultEN)
		if gpu {
			whisperPut(t, 1, "bin", "ggml-cuda.dll")
		}
		whisperStubServer(t, "echo out of video memory\nexit 3\n")
		logMu.Lock()
		oldTail := logTail
		logTail = nil
		logMu.Unlock()
		t.Cleanup(func() {
			logMu.Lock()
			logTail = oldTail
			logMu.Unlock()
		})
		before := last()
		if err := startWhisper(); err == nil {
			t.Error("the stub server started")
		}
		msg := ""
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && msg == ""; time.Sleep(20 * time.Millisecond) {
			msg = said(before)
		}
		if !strings.Contains(msg, "out of video memory") || strings.Contains(msg, "go back to the CPU build") != gpu {
			t.Errorf("GPU build %v: Live Feed: %q", gpu, msg)
		}
		logMu.Lock()
		log := strings.Join(logTail, "\n")
		logMu.Unlock()
		if !strings.Contains(log, "local Whisper: whisper-server stopped") || !strings.Contains(log, "out of video memory") {
			t.Errorf("GPU build %v: log: %q", gpu, log)
		}
		if whisperHasGPU() != gpu {
			t.Errorf("GPU build %v: the build changed", gpu)
		}
	}
	whisperStubServer(t, "exec sleep 60\n")
	before := last()
	oldLimit := whisperReadyLimit
	whisperReadyLimit = 100 * time.Millisecond
	t.Cleanup(func() { whisperReadyLimit = oldLimit })
	_ = startWhisper()
	whMu.Lock()
	cmd := whCmd
	whMu.Unlock()
	if cmd == nil {
		t.Fatal("the stub server did not start")
	}
	stopWhisper()
	time.Sleep(500 * time.Millisecond)
	if msg := said(before); msg != "" {
		t.Errorf("a stop by ViceNet was reported: %q", msg)
	}
}

func Test_WHIS_14_OldBuildOfTheSameKindIsReplaced(t *testing.T) {
	build := whisperZip(t, false)
	chosen := "https://github.com/stub/" + whCPUZip
	oldPin := whisperPins[false]
	t.Cleanup(func() { whisperPins[false] = oldPin })
	pin := "https://github.com/stub/pin/" + whCPUZip
	whisperPins[false] = whisperAsset{Name: whCPUZip, URL: pin, Digest: whisperSum(build)}
	for _, c := range []struct {
		from, missing, then string
		zips                int
	}{
		{"", "none", chosen, 1},
		{"https://github.com/stub/old/" + whCPUZip, "none", chosen, 1},
		{chosen, "none", chosen, 0},
		{"", ".zip", "", 2},
		{"", "/stub/" + whCPUZip, pin, 2},
		{pin, "/stub/" + whCPUZip, pin, 1},
	} {
		zips := make(chan string, 9)
		whisperSandbox(t, func(w http.ResponseWriter, r *http.Request) {
			switch {
			case strings.HasSuffix(r.URL.Path, "/releases"):
				_, _ = w.Write(whisperReleases(t, map[string]string{whCPUZip: whisperSum(build)}))
			case strings.HasSuffix(r.URL.Path, ".zip"):
				zips <- r.URL.Path
				if strings.HasSuffix(r.URL.Path, c.missing) {
					http.NotFound(w, r)
					return
				}
				_, _ = w.Write(build)
			default:
				http.NotFound(w, r)
			}
		})
		whisperPut(t, 11<<20, "models", whisperDefaultEN)
		whisperPut(t, 1, "bin", "Release", "whisper-server")
		whisperPut(t, 1, "bin", "Release", "old.dll")
		if c.from != "" {
			whisperBuildFrom(t, c.from)
		}
		hubMu.Lock()
		before := feedID
		hubMu.Unlock()
		msg := whisperInstallAndWait(t, whisperDefaultEN, false)
		if gone := !fileExists(filepath.Join(whisperDir(), "bin", "Release", "old.dll")); gone != (c.from != c.then) || whisperExe() == "" {
			t.Errorf("%+v: replaced %v, exe %q", c, gone, whisperExe())
		}
		if len(zips) != c.zips {
			t.Errorf("%+v: asked for %d zips", c, len(zips))
		}
		if b, _ := os.ReadFile(whisperBuildURLFile(filepath.Join(whisperDir(), "bin"))); string(b) != c.then {
			t.Errorf("%+v: build.url holds %q", c, b)
		}
		if strings.Contains(msg, "HTTP 404") {
			t.Errorf("%+v: the install failed: %s", c, msg)
		}
		hubMu.Lock()
		said := feedID > before && strings.HasPrefix(feed[len(feed)-1].Text, "The installed Whisper build stays: ")
		hubMu.Unlock()
		if said != (c.then != chosen && c.from == c.then) {
			t.Errorf("%+v: the Live Feed says that the build stays: %v", c, said)
		}
	}
}

func Test_WHIS_10_SilentServerEndsTheWait(t *testing.T) {
	if most := whisperReadyLimit + whisperReadyRequest; most > 40*time.Second {
		t.Errorf("the wait can take %s", most)
	}
	if runtime.GOOS == "windows" {
		t.Skip("the stub server is a shell script")
	}
	whisperSandbox(t, http.NotFound)
	answer, warm := make(chan struct{}), make(chan bool, 1)
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			warm <- true
			return
		}
		select {
		case <-answer:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(silent.Close)
	u, err := url.Parse(silent.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, _ := strconv.Atoi(u.Port())
	http.DefaultTransport = &http.Transport{}
	updateConfig(func(c *Config) { c.WhisperPort = port })
	oldLimit, oldRequest := whisperReadyLimit, whisperReadyRequest
	whisperReadyLimit, whisperReadyRequest = 1500*time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() { whisperReadyLimit, whisperReadyRequest = oldLimit, oldRequest })
	whisperPut(t, 1, "models", whisperDefaultEN)
	exe := filepath.Join(whisperDir(), "bin", "whisper-server")
	whisperPut(t, 1, "bin", "ggml-cuda.dll")
	whisperPut(t, 1, "bin", "whisper-server")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexec sleep 60\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(exe, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stopWhisper)
	start := time.Now()
	if err := startWhisper(); err == nil || !strings.Contains(err.Error(), "didn't start") {
		t.Errorf("error: %v", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("the wait took %s", d)
	}
	if st := whisperStatus(); st["state"] != "the server did not start" || st["running"] != false || st["error"] == "" {
		t.Errorf("state %v, running %v, error %v", st["state"], st["running"], st["error"])
	}
	close(answer)
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && whisperStatus()["state"] != "running"; {
		time.Sleep(50 * time.Millisecond)
	}
	if st := whisperStatus(); st["state"] != "running" || st["error"] != "" {
		t.Errorf("after a late answer: state %v, error %v", st["state"], st["error"])
	}
	select {
	case <-warm:
	case <-time.After(10 * time.Second):
		t.Error("no warm-up after a late answer")
	}
}

func Test_WHIS_3_ServerGetsTheFlagsOfTheTable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stub server is a shell script")
	}
	threads := strconv.Itoa(min(max(runtime.NumCPU()/2, 2), 8))
	for name, c := range map[string]struct {
		gpu, vad bool
		want     string
	}{
		"CPU build":                 {vad: true, want: " --vad -vm VAD -vp 400"},
		"GPU build":                 {gpu: true, vad: true, want: " --vad -vm VAD -vp 400"},
		"no speech detection file":  {},
		"GPU build without it, too": {gpu: true},
	} {
		t.Run(name, func(t *testing.T) {
			whisperSandbox(t, http.NotFound)
			warm := make(chan string, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					f, h, err := r.FormFile("file")
					if err != nil {
						t.Error(err)
						return
					}
					f.Close()
					warm <- r.URL.Path + " vad=" + r.FormValue("vad") + " " + strconv.FormatInt(h.Size, 10)
				}
			}))
			t.Cleanup(srv.Close)
			http.DefaultTransport = &http.Transport{}
			u, err := url.Parse(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			port, _ := strconv.Atoi(u.Port())
			updateConfig(func(c *Config) { c.WhisperPort = port })
			whisperPut(t, 1, "models", whisperDefaultEN)
			vad := filepath.Join(whisperDir(), "models", "ggml-silero-v6.2.0.bin")
			if c.vad {
				whisperPut(t, 1, "models", "ggml-silero-v6.2.0.bin")
			}
			if c.gpu {
				whisperPut(t, 1, "bin", "ggml-cuda.dll")
			}
			whisperPut(t, 1, "bin", "whisper-server")
			exe := filepath.Join(whisperDir(), "bin", "whisper-server")
			if err := os.WriteFile(exe, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > args.tmp\nmv args.tmp args\nexec sleep 60\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(exe, 0o755); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(stopWhisper)
			if err := startWhisper(); err != nil {
				t.Fatal(err)
			}
			args := filepath.Join(whisperDir(), "bin", "args")
			for end := time.Now().Add(10 * time.Second); !fileExists(args) && time.Now().Before(end); {
				time.Sleep(20 * time.Millisecond)
			}
			b, err := os.ReadFile(args)
			if err != nil {
				t.Fatal(err)
			}
			want := "-m MODEL --host 127.0.0.1 --port " + u.Port() + " --inference-path /v1/audio/transcriptions -t " + threads + " -l auto" + c.want
			got := strings.NewReplacer("\n", " ", vad, "VAD", filepath.Join(whisperDir(), "models", whisperDefaultEN), "MODEL").Replace(strings.TrimSpace(string(b)))
			if got != want {
				t.Errorf("flags:\n%s\nwant:\n%s", got, want)
			}
			wait := 700 * time.Millisecond
			if c.gpu {
				wait = 10 * time.Second
			}
			select {
			case got := <-warm:
				if !c.gpu || got != "/v1/audio/transcriptions vad=false 32044" {
					t.Errorf("warm-up: %s", got)
				}
			case <-time.After(wait):
				if c.gpu {
					t.Error("no warm-up request")
				}
			}
		})
	}
}

func Test_WHIS_3_SpeechDetectionFileIsOptional(t *testing.T) {
	asked := 0
	whisperSandbox(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ggml-org/whisper-vad/resolve/main/ggml-silero-v6.2.0.bin" {
			asked++
		}
		_, _ = w.Write([]byte("damaged"))
	})
	whisperPut(t, 11<<20, "models", whisperDefaultEN)
	whisperPut(t, 1, "bin", "whisper-server")
	if err := doInstallWhisper(whisperDefaultEN, false); err != nil || asked != 1 {
		t.Errorf("install: %v, asked %d times", err, asked)
	}
	if fileExists(filepath.Join(whisperDir(), "models", "ggml-silero-v6.2.0.bin")) || len(whisperLeftovers(t)) != 0 {
		t.Error("a damaged file was kept")
	}
	if b, err := os.ReadFile(whisperScript); err != nil || !strings.Contains(string(b), whisperVADSHA) {
		t.Errorf("the script lacks the file's SHA-256: %v", err)
	}
}

const whisperScript = "../package/install-whisper.ps1"

func whisperRunScript(t *testing.T, releases, zipBody, modelBody []byte, args ...string) (string, string, error) {
	t.Helper()
	shell, err := exec.LookPath("pwsh")
	if err != nil {
		if shell, err = exec.LookPath("powershell"); err != nil {
			t.Skip("no PowerShell here")
		}
	}
	dir := t.TempDir()
	for n, b := range map[string][]byte{"releases.json": releases, "zip": zipBody, "model": modelBody} {
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	script, err := filepath.Abs(whisperScript)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "Vice [RP]")
	cmd := exec.Command(shell, "-NoProfile", "-Command", `
function Invoke-RestMethod { Get-Content -Raw "$env:WH_STUB/releases.json" | ConvertFrom-Json }
function New-Object {
  [pscustomobject]@{} | Add-Member -PassThru ScriptMethod DownloadFile {
    Write-Host "GET $($args[0])"
    $from = if ($args[0] -like "*huggingface*") { "model" } else { "zip" }
    [IO.File]::Copy("$env:WH_STUB/$from", $args[1])
  }
}
if ($env:WH_BUILD_FROM) {
  $b = (New-Item -ItemType Directory -Force "$env:WH_STUB/Vice [RP]/whisper/bin").FullName
  Set-Content -LiteralPath "$b/whisper-server.exe" "old"
  [IO.File]::WriteAllText("$b/build.url", $env:WH_BUILD_FROM)
}
if ($env:WH_HAS_MODEL) {
  $f = [IO.File]::Create((New-Item -ItemType Directory -Force "$env:WH_STUB/Vice [RP]/whisper/models").FullName + "/ggml-base.en.bin")
  $f.SetLength(11MB); $f.Close()
}
& "$env:WH_SCRIPT" -ViceNetDir "$env:WH_STUB/Vice [RP]" `+strings.Join(args, " "))
	cmd.Env = append(os.Environ(), "WH_STUB="+dir, "WH_SCRIPT="+script)
	b, err := cmd.CombinedOutput()
	return filepath.Join(out, "whisper"), string(b), err
}

func Test_WHIS_4_ScriptRefusesDamagedDownloads(t *testing.T) {
	good := whisperZip(t, false)
	dir, out, err := whisperRunScript(t, whisperReleases(t, map[string]string{whCPUZip: whisperSum(good)}), []byte("damaged"), nil)
	if err == nil || !strings.Contains(out, whCPUZip+" is damaged") {
		t.Errorf("build: %v\n%s", err, out)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "bin", "*")); len(m) != 0 || fileExists(filepath.Join(dir, "whisper-bin.zip.part")) || fileExists(filepath.Join(dir, "whisper-bin.zip")) {
		t.Errorf("build: left %v", m)
	}
	dir, out, err = whisperRunScript(t, whisperReleases(t, map[string]string{whCPUZip: whisperSum(good)}), good, []byte("damaged"))
	if err == nil || !strings.Contains(out, whisperDefaultEN+" is damaged") {
		t.Errorf("model: %v\n%s", err, out)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "models", "*")); len(m) != 0 {
		t.Errorf("model: left %v", m)
	}
	if !fileExists(filepath.Join(dir, "bin", "Release", "whisper-server.exe")) || fileExists(filepath.Join(dir, "bin.old")) {
		t.Errorf("a good build was not installed\n%s", out)
	}
}

func Test_WHIS_3_ScriptAsksForSpeechDetection(t *testing.T) {
	good := whisperZip(t, false)
	t.Setenv("WH_HAS_MODEL", "1")
	dir, out, err := whisperRunScript(t, whisperReleases(t, map[string]string{whCPUZip: whisperSum(good)}), good, []byte("damaged"))
	if err != nil || !strings.Contains(out, "GET "+whisperVADURL) || !strings.Contains(out, "no speech detection") || !strings.Contains(out, "Local Whisper installed") {
		t.Errorf("%v\n%s", err, out)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "models", "*silero*")); len(m) != 0 {
		t.Errorf("a damaged file was kept: %v", m)
	}
}

func Test_WHIS_5_ScriptRefusesUnknownSHA(t *testing.T) {
	good := whisperZip(t, false)
	_, out, err := whisperRunScript(t, whisperReleases(t, map[string]string{whCPUZip: ""}), good, nil)
	if err == nil || !strings.Contains(out, whCPUZip+" has no known SHA-256") || strings.Contains(out, "GET ") {
		t.Errorf("build: %v\n%s", err, out)
	}
	_, out, err = whisperRunScript(t, whisperReleases(t, map[string]string{whCPUZip: whisperSum(good)}), good, nil, "-Model", "ggml-other.bin")
	if err == nil || !strings.Contains(out, "ggml-other.bin has no known SHA-256") || strings.Contains(out, "huggingface") {
		t.Errorf("model: %v\n%s", err, out)
	}
}

func Test_WHIS_5_ScriptKnowsTheSameFiles(t *testing.T) {
	b, err := os.ReadFile(whisperScript)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range whisperModels {
		if !strings.Contains(string(b), `"`+m.File+`" = "`+m.SHA256+`"`) {
			t.Errorf("the script lacks %s with its SHA-256", m.File)
		}
	}
	for _, a := range whisperPins {
		if !strings.Contains(string(b), `name = "`+a.Name+`"`) || !strings.Contains(string(b), a.Digest) {
			t.Errorf("the script lacks the pinned %s", a.Name)
		}
	}
	if !strings.Contains(string(b), whisperPinned) {
		t.Error("the script pins another release")
	}
}

func Test_WHIS_8_ScriptSeesPrereleaseBuilds(t *testing.T) {
	rel := whisperReleases(t, map[string]string{whCPUZip: "", whGPUZip: ""})
	for want, args := range map[string][]string{whGPUZip: {"-Gpu"}, whCPUZip: nil} {
		if _, out, _ := whisperRunScript(t, rel, nil, nil, args...); !strings.Contains(out, "b5907: "+want) {
			t.Errorf("%v:\n%s", args, out)
		}
	}
}

func Test_WHIS_9_ScriptTakesNoGPUBuildAsTheCPUOne(t *testing.T) {
	rel := bytes.ReplaceAll(whisperReleases(t, map[string]string{whCPUZip: "", whGPUZip: ""}), []byte(whCPUZip), []byte("whisper-bin-arm64-x64.zip"))
	_, out, _ := whisperRunScript(t, rel, nil, nil)
	if !strings.Contains(out, "GET "+whisperPins[false].URL) {
		t.Errorf("the pinned CPU build was not asked for:\n%s", out)
	}
}

func Test_WHIS_14_ScriptReplacesAnOldBuildOnly(t *testing.T) {
	good := whisperZip(t, false)
	chosen := "https://github.com/stub/" + whCPUZip
	t.Setenv("WH_HAS_MODEL", "1")
	for from, replaced := range map[string]bool{"": true, "https://github.com/stub/old/" + whCPUZip: true, chosen: false} {
		t.Setenv("WH_BUILD_FROM", from)
		dir, out, err := whisperRunScript(t, whisperReleases(t, map[string]string{whCPUZip: whisperSum(good)}), good, []byte("damaged"))
		if err != nil || strings.Contains(out, "GET "+chosen) != replaced {
			t.Errorf("%q: %v\n%s", from, err, out)
		}
		if b, _ := os.ReadFile(whisperBuildURLFile(filepath.Join(dir, "bin"))); string(b) != chosen {
			t.Errorf("%q: build.url holds %q", from, b)
		}
		if from != "" && fileExists(filepath.Join(dir, "bin", "whisper-server.exe")) == replaced {
			t.Errorf("%q: the old build was replaced: %v", from, !replaced)
		}
	}
}
