package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_COMP_16_UninstallRemovesTheFonts(t *testing.T) {
	bat, err := os.ReadFile(filepath.Join("..", "package", "uninstall.bat"))
	if err != nil {
		t.Fatal(err)
	}
	remove := string(bat[bytes.Index(bat, []byte("\r\n:remove\r\n")):])
	remove = remove[:strings.Index(remove, "goto done")]
	for _, want := range []string{`"%SD%\vicenet_fonts\vicenet.ttf"`, `"%SD%\vicenet_fonts\vicenet_ru.ttf"`, `rmdir "%SD%\vicenet_fonts"`} {
		if !strings.Contains(remove, want) {
			t.Errorf("uninstall.bat does not remove %s", want)
		}
	}
	if bytes.Count(bat, []byte("\n")) != bytes.Count(bat, []byte("\r\n")) {
		t.Error("uninstall.bat has a line that does not end in CRLF")
	}
	txt, err := os.ReadFile(filepath.Join("..", "package", "INSTALL.txt"))
	if err != nil {
		t.Fatal(err)
	}
	_, hand, _ := strings.Cut(string(txt), "By hand:")
	if !strings.Contains(strings.SplitN(hand, "\n\n", 2)[0], `scripts\vicenet_fonts`) {
		t.Error("INSTALL.txt does not name the fonts folder among what to delete by hand")
	}
}
