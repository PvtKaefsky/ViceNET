package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_COMP_16_UninstallRemovesTheForksFiles(t *testing.T) {
	txt, err := os.ReadFile(filepath.Join("..", "package", "INSTALL.txt"))
	if err != nil {
		t.Fatal(err)
	}
	_, hand, _ := strings.Cut(string(txt), "By hand:")
	hand = strings.SplitN(hand, "\n\n", 2)[0]
	for _, want := range []string{`vicenet_fork_`, `vicenet_fonts`} {
		if !strings.Contains(hand, want) {
			t.Errorf("INSTALL.txt does not name %s among what to delete by hand", want)
		}
	}
}

func Test_COMP_20_UninstallScriptKeepsOtherScripts(t *testing.T) {
	_, _, sd, _, err := uninstallPaths()
	if err != nil {
		t.Fatal(err)
	}
	fonts := psQuote(filepath.Join(sd, "vicenet_fonts"))
	for _, keep := range []bool{true, false} {
		script, err := uninstallScript(keep)
		if err != nil {
			t.Fatal(err)
		}
		var inScripts []string
		for _, l := range strings.Split(script, "\n") {
			if strings.Contains(l, sd) {
				inScripts = append(inScripts, l)
			}
		}
		for _, want := range []string{
			"Get-ChildItem -LiteralPath " + psQuote(filepath.Join(sd, "lib")) + " -Filter 'vicenet_fork_*' | Remove-Item -Force",
			"Get-ChildItem -LiteralPath " + fonts + " -Filter 'vicenet*.ttf' | Remove-Item -Force",
			"if (-not (Get-ChildItem -LiteralPath " + fonts + " -Force)) { Remove-Item -LiteralPath " + fonts + " -Force }",
		} {
			if strings.Count(script, want+"\n") != 1 {
				t.Errorf("keep %v: no line %s in\n%s", keep, want, script)
			}
		}
		for _, l := range inScripts {
			if !strings.Contains(l, "vicenet_") {
				t.Errorf("keep %v: a line that reaches files of others: %s", keep, l)
			}
		}
	}
}
