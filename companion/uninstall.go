package main

// (2.2.61) Uninstalling from the dashboard (the zip has no uninstall.bat any more). With the game closed: ViceNet
// stops the local Whisper, then a small script it writes to the temp folder waits for ViceNet.exe to exit and
// removes ViceNet.asi, the Luau scripts ViceNet.asi wrote, and the plugins\ViceNet folder: moved to
// ViceNet-backup\ViceNet-removed-<date> next to the build (settings, keys, saves, voices kept), or deleted for good.
// VISE and the game aren't touched.

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// uninstallPaths: what an uninstall removes, worked out from where ViceNet.exe runs (plugins\ViceNet).
func uninstallPaths() (asi, pluginDir, scriptsDir, backupRoot string, err error) {
	pluginDir, err = filepath.Abs(baseDir)
	if err != nil {
		return
	}
	plugins := filepath.Dir(pluginDir) // the folder ViceNet.asi is in
	asi = filepath.Join(plugins, "ViceNet.asi")
	vd := ""
	for d, i := plugins, 0; i < 4; d, i = filepath.Dir(d), i+1 {
		if _, e := os.Stat(filepath.Join(d, "vise_core.dll")); e == nil {
			vd = d
			break
		}
	}
	if vd == "" {
		vd = filepath.Dir(plugins)
	}
	scriptsDir = filepath.Join(vd, "scripts")
	backupRoot = vd
	if strings.EqualFold(filepath.Base(vd), "bin") {
		backupRoot = filepath.Dir(vd)
	}
	backupRoot = filepath.Join(backupRoot, "ViceNet-backup")
	return
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// uninstallScript: the PowerShell that does it after ViceNet.exe has exited.
func uninstallScript(keep bool) (string, error) {
	asi, dir, sd, bk, err := uninstallPaths()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "$ErrorActionPreference = 'SilentlyContinue'\n$p = %d\n", os.Getpid())
	b.WriteString("for ($i = 0; $i -lt 60 -and (Get-Process -Id $p -ErrorAction SilentlyContinue); $i++) { Start-Sleep -Milliseconds 500 }\n")
	b.WriteString("Get-Process whisper-server -ErrorAction SilentlyContinue | Stop-Process -Force\n")
	fmt.Fprintf(&b, "Remove-Item -LiteralPath %s -Force\n", psQuote(asi))
	for _, f := range []string{"vicenet_ui.luau", "vicenet_apps.luau", filepath.Join("lib", "vicenet_phone_screen.luau"), filepath.Join(".data", "vicenet_ui.json"), filepath.Join(".data", "vicenet_apps.json")} {
		fmt.Fprintf(&b, "Remove-Item -LiteralPath %s -Force\n", psQuote(filepath.Join(sd, f)))
	}
	fmt.Fprintf(&b, "Get-ChildItem -LiteralPath %s -Filter 'vicenet_fork_*' | Remove-Item -Force\n", psQuote(filepath.Join(sd, "lib")))
	fonts := psQuote(filepath.Join(sd, "vicenet_fonts"))
	fmt.Fprintf(&b, "Get-ChildItem -LiteralPath %s -Filter 'vicenet*.ttf' | Remove-Item -Force\nif (-not (Get-ChildItem -LiteralPath %s -Force)) { Remove-Item -LiteralPath %s -Force }\n", fonts, fonts, fonts)
	if keep {
		stamp := time.Now().Format("2006-01-02_150405")
		fmt.Fprintf(&b, "New-Item -ItemType Directory -Force -Path %s | Out-Null\n", psQuote(bk))
		fmt.Fprintf(&b, "Remove-Item -LiteralPath %s -Force\n", psQuote(filepath.Join(dir, "ViceNet.exe")))
		fmt.Fprintf(&b, "Move-Item -LiteralPath %s -Destination %s\n", psQuote(dir), psQuote(filepath.Join(bk, "ViceNet-removed-"+stamp)))
	} else {
		fmt.Fprintf(&b, "Remove-Item -LiteralPath %s -Recurse -Force\n", psQuote(dir))
	}
	b.WriteString("Remove-Item -LiteralPath $MyInvocation.MyCommand.Path -Force\n")
	return b.String(), nil
}

func apiUninstall(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/uninstall", func(w http.ResponseWriter, r *http.Request) {
		asi, dir, sd, bk, err := uninstallPaths()
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		ok(w, map[string]any{"asi": asi, "folder": dir, "scripts": sd, "backup": bk, "gameRunning": isConnected(), "windows": runtime.GOOS == "windows"})
	})
	mux.HandleFunc("POST /api/uninstall", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Keep    bool   `json:"keep"`
			Confirm string `json:"confirm"`
		}
		if readJSON(r, &in) != nil || in.Confirm != "UNINSTALL" {
			fail(w, 400, "confirm with \"UNINSTALL\"")
			return
		}
		if isConnected() {
			fail(w, 409, "close the game first: ViceNet.asi is loaded while it runs")
			return
		}
		if runtime.GOOS != "windows" {
			fail(w, 400, "uninstalling from the dashboard is for the Windows build")
			return
		}
		script, err := uninstallScript(in.Keep)
		if err != nil {
			fail(w, 500, err.Error())
			return
		}
		f := filepath.Join(os.TempDir(), fmt.Sprintf("vicenet-uninstall-%d.ps1", time.Now().Unix()))
		if err := os.WriteFile(f, []byte(script), 0o644); err != nil {
			fail(w, 500, err.Error())
			return
		}
		stopWhisper()
		cmd := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", f)
		hideWindow(cmd) // not bound to ViceNet's job: it has to outlive ViceNet.exe
		if err := cmd.Start(); err != nil {
			fail(w, 500, "couldn't start the uninstall: "+err.Error())
			return
		}
		logf("uninstall: started (keep settings: %v); ViceNet stops now", in.Keep)
		ok(w, map[string]any{"started": true, "keep": in.Keep})
		go func() {
			time.Sleep(1500 * time.Millisecond)
			os.Exit(0)
		}()
	})
}
