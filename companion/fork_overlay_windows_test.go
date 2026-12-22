package main

import "testing"

func Test_DASH_3_ResizeFreesFonts(t *testing.T) {
	getObjectType := gdi32.NewProc("GetObjectType")
	var s ovSurface
	t.Cleanup(s.free)
	var old []uintptr
	for i := range 10 {
		if !s.ensure(320+i, 200+i) {
			t.Fatal("no drawing surface")
		}
		for _, f := range old {
			if kind, _, _ := getObjectType.Call(f); kind != 0 {
				t.Errorf("resize %d: a font of the size before is still allocated", i)
			}
		}
		old = []uintptr{s.font(20), s.emojiFont(20), s.italicFont(20)}
		for _, f := range old {
			if f == 0 {
				t.Fatal("no font")
			}
		}
	}
}
