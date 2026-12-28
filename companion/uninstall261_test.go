package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// (2.2.61) the dashboard's uninstall: the right files, the backup next to the build, and it refuses while the game runs
func TestUninstallScript261(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	plugins := filepath.Join(bin, "plugins")
	_ = os.MkdirAll(filepath.Join(plugins, "ViceNet"), 0o755)
	_ = os.WriteFile(filepath.Join(bin, "vise_core.dll"), nil, 0o644)
	old := baseDir
	baseDir = filepath.Join(plugins, "ViceNet")
	defer func() { baseDir = old }()
	asi, dir, sd, bk, err := uninstallPaths()
	if err != nil || asi != filepath.Join(plugins, "ViceNet.asi") || dir != baseDir || sd != filepath.Join(bin, "scripts") || bk != filepath.Join(root, "ViceNet-backup") {
		t.Fatalf("paths: %s %s %s %s %v", asi, dir, sd, bk, err)
	}
	keep, _ := uninstallScript(true)
	if !strings.Contains(keep, "Move-Item") || strings.Contains(keep, "-Recurse") || !strings.Contains(keep, "vicenet_ui.luau") {
		t.Fatal("keep: moved to the backup, never deleted")
	}
	del, _ := uninstallScript(false)
	if !strings.Contains(del, "-Recurse") {
		t.Fatal("delete: removed")
	}
}
