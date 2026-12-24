package main

import (
	"strings"
	"testing"
)

func TestPairedCatalog(t *testing.T) {
	updateConfig(func(c *Config) { c.PairedAnims = defaultPairedAnims })
	l := pairedAnims()
	if len(l) != 37 {
		t.Fatalf("catalog: %d anims", len(l))
	}
	if l[0].Name != "hug" || animHash(l[0].DictA) != joaat("scripted@non_interactive_events@interaction@close_goodbye@warm-embrace@generic@stand@1m_1f") || animHash(l[0].ClipB) != joaat("action_ped_00") || l[0].Ms != 0 || l[0].Fwd != 0.51 || l[0].Hdg != 180 {
		t.Fatalf("hug: %+v", l[0])
	}
	// the PR's own file format, pasted as it is
	got := pairedFromCatalogLine("sidehug = 0x65d46c10, 0xabb1be67, 0x9f257afb, 4333, 0.65, 0")
	if got != "sidehug | 0x65d46c10 | 0xabb1be67 | 0x65d46c10 | 0x9f257afb | 0.65 | 0 | 0 | 0 | 4333" {
		t.Fatalf("converted: %q", got)
	}
	// a list you changed keeps your entries and gains the rest
	m := mergePairedCatalog("hug | a | b | a | c | 1 | 0 | 180 | 0 | 0\nmy thing | x | y | x | z | 1 | 0 | 180 | 0 | 0")
	if !strings.HasPrefix(m, "hug | a | b") || strings.Count(m, "\nhug |") != 0 || !strings.Contains(m, "my thing") || !strings.Contains(m, "pushup |") {
		t.Fatalf("merge: %s", m)
	}
}

// The six gestures that are clips for the face alone (both people in a T-pose, back to back) are never offered, not even from a
// list saved before they went.
func TestFaceOnlyGesturesAreGone(t *testing.T) {
	broken := map[string]string{
		"cheer": "0x90a9c8c9 | 0x23c53301", "laugh": "0x6a4221f8 | 0x1c261747", "flirt": "0x00bf847a | 0x7ffa8a3d",
		"shrug": "0x85205e2a | 0x228ab117", "cry": "0x5e28e226 | 0x6cb353cb", "smoke": "0x8dff3e68 | 0x6826b5a4",
	}
	for _, a := range pairedList(defaultPairedAnims) {
		if broken[a.Name] != "" {
			t.Errorf("%s is still in the list", a.Name)
		}
	}
	saved := "wave | 0x6f5ae843 | 0xcd852836 | 0x6f5ae843 | 0xcd852836 | 1.60 | 0 | 180 | 0 | 2567"
	for name, clip := range broken {
		saved += "\n" + name + " | " + clip + " | " + clip + " | 1.40 | 0 | 180 | 0 | 2000"
	}
	if l := pairedList(saved); len(l) != 1 || l[0].Name != "wave" {
		t.Errorf("from a saved list: %v", l)
	}
	if l := pairedList("cheer | my_dict | my_clip | my_dict | my_clip | 1 | 0 | 180 | 0 | 0"); len(l) != 1 {
		t.Error("a cheer of your own, with other clips, stays")
	}
}
