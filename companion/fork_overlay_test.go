package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func dashHintParts(t *testing.T, what, got string) {
	t.Helper()
	for _, want := range []string{"game_ui", "enable_overlay = true", "frame_gen_compat = off", "vise.ini"} {
		if !strings.Contains(got, want) {
			t.Errorf("%s lacks %q: %q", what, want, got)
		}
	}
}

func Test_DASH_1_PhoneHint(t *testing.T) {
	log := phoneState(false, false)
	dashHintParts(t, "the log", log)
	for _, want := range []string{"opens from its tile", "phone-screen library", "switches frame generation off"} {
		if !strings.Contains(log, want) {
			t.Errorf("the log lacks %q: %q", want, log)
		}
	}
	page, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "'"+strings.ReplaceAll(log, "'", `\'`)+"'") {
		t.Errorf("the dashboard's status line doesn't say what the log says")
	}
	raw, err := os.ReadFile("fork_i18n_ru.json")
	if err != nil {
		t.Fatal(err)
	}
	dict := map[string]string{}
	if err := json.Unmarshal(raw, &dict); err != nil {
		t.Fatal(err)
	}
	for _, kit := range []string{"on the Mods page", "not available (no UI kit)"} {
		ru := dict["Settings page: "+kit+" · phone app: "+log]
		dashHintParts(t, "the Russian line ("+kit+")", ru)
		_, phone, _ := strings.Cut(ru, " · ")
		for _, want := range []string{"открывается с плитки", "библиотека экрана телефона", "отключает генерацию кадров"} {
			if !strings.Contains(phone, want) {
				t.Errorf("the Russian line (%s) lacks %q: %q", kit, want, phone)
			}
		}
		if strings.Contains(phone, "недоступ") {
			t.Errorf("the Russian line (%s) calls the phone unavailable: %q", kit, phone)
		}
	}
	if strings.Contains(log, "not available") {
		t.Errorf("the log calls the phone unavailable: %q", log)
	}
}

func Test_DASH_2_HideReason(t *testing.T) {
	for _, c := range []struct {
		visible, found, front bool
		want                  string
	}{
		{true, true, true, ""},
		{false, false, false, "no game window"},
		{false, true, false, "not in front"},
		{false, true, true, "paused"},
	} {
		if got := ovHideReason(c.visible, c.found, c.front); got != c.want {
			t.Errorf("ovHideReason(%v, %v, %v) = %q, want %q", c.visible, c.found, c.front, got, c.want)
		}
	}
}

func Test_DASH_2_LoggedOncePerChange(t *testing.T) {
	logMu.Lock()
	oldTail := logTail
	logTail = nil
	logMu.Unlock()
	oldLast := ovHideLast
	ovHideLast = "paused"
	t.Cleanup(func() {
		logMu.Lock()
		logTail = oldTail
		logMu.Unlock()
		ovHideLast = oldLast
	})
	for _, why := range []string{"paused", "not in front", "not in front", "not in front", "", ""} {
		ovNoteHide(why)
	}
	logMu.Lock()
	defer logMu.Unlock()
	var got []string
	for _, l := range logTail {
		if strings.Contains(l, "overlay: ") {
			got = append(got, l)
		}
	}
	if len(got) != 2 || !strings.HasSuffix(got[0], "hidden: not in front") || !strings.HasSuffix(got[1], "nothing hides ViceNet's own window now") {
		t.Fatalf("want one line for not in front and one for none, got %q", got)
	}
}

func overlaySource(t *testing.T) (string, *ast.File, *token.FileSet) {
	t.Helper()
	raw, err := os.ReadFile("overlay_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	src := strings.ReplaceAll(string(raw), "\r\n", "\n")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "overlay_windows.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	return src, f, fset
}

func Test_DASH_2_EveryHidingBranchNamesAReason(t *testing.T) {
	src, f, fset := overlaySource(t)
	branches := 0
	ast.Inspect(f, func(n ast.Node) bool {
		b, ok := n.(*ast.BlockStmt)
		if !ok {
			return true
		}
		names := func(name string) bool {
			return slices.ContainsFunc(b.List, func(s ast.Stmt) bool {
				a, ok := s.(*ast.AssignStmt)
				if !ok || a.Tok != token.ASSIGN {
					return false
				}
				id, ok := a.Lhs[0].(*ast.Ident)
				return ok && id.Name == name
			})
		}
		if names("visible") {
			branches++
			if !names("why") {
				t.Errorf("%s hides the window and names no reason", fset.Position(b.Pos()))
			}
		}
		return true
	})
	if branches != 3 {
		t.Errorf("%d hiding branches, want 3", branches)
	}
	for _, want := range []string{
		"why := ovHideReason(visible, game != 0, fg == game || fg == hwnd)\n",
		"\n\t\tovNoteHide(why)\n\t\tif !visible {\n",
	} {
		if strings.Count(src, want) != 1 {
			t.Errorf("overlay_windows.go lacks %q", want)
		}
	}
}

func Test_DASH_3_FreeDeletesEveryFontMap(t *testing.T) {
	src, f, fset := overlaySource(t)
	var maps []string
	free := ""
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.TypeSpec:
			if st, ok := n.Type.(*ast.StructType); ok && n.Name.Name == "ovSurface" {
				for _, field := range st.Fields.List {
					if _, ok := field.Type.(*ast.MapType); ok {
						for _, name := range field.Names {
							maps = append(maps, name.Name)
						}
					}
				}
			}
		case *ast.FuncDecl:
			if n.Name.Name == "free" {
				free = src[fset.Position(n.Pos()).Offset:fset.Position(n.End()).Offset]
			}
		}
		return true
	})
	if len(maps) != 3 {
		t.Fatalf("font maps of ovSurface: %v, want 3", maps)
	}
	if !strings.Contains(free, "range set {\n\t\t\tpDeleteObject.Call(f)\n") {
		t.Error("free() doesn't delete the fonts of each map")
	}
	for _, m := range maps {
		if !regexp.MustCompile(`\bs\.` + m + `\b`).MatchString(free) {
			t.Errorf("free() leaves the fonts of s.%s allocated", m)
		}
	}
}
