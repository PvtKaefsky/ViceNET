package main

// (2.2.11) Custom map markers (VISE's map styles and sprites, docs/ui/map.md): missions get a gold "!" pin,
// each workplace a briefcase in its own colour (not the stock blue blip for everything). The pictures ship
// inside ViceNet.exe and are written once to scripts\vicenet_pics\ (VISE reads pictures from under scripts\).
// If the game build or VISE can't make custom sprites, the luau side falls back to coloured stock styles,
// then to plain coloured blips.

import (
	_ "embed"
	"os"
	"path/filepath"
)

//go:embed blips/blip_mission.png
var blipMissionPNG []byte

//go:embed blips/blip_work.png
var blipWorkPNG []byte

// workColors: the workplace colours (0xRRGGBB); each place gets one from its name (workColorFor).
var workColors = []uint32{0x2ECC71, 0xE67E22, 0x9B59B6, 0x1ABC9C, 0xE74C3C, 0x3498DB, 0xF1C40F, 0xFF66CC}

func writeBlipIcons() {
	dir := filepath.Join(uiScriptsDir(), "vicenet_pics")
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	for name, b := range map[string][]byte{"blip_mission.png": blipMissionPNG, "blip_work.png": blipWorkPNG} {
		dst := filepath.Join(dir, name)
		if st, err := os.Stat(dst); err != nil || st.Size() != int64(len(b)) {
			_ = os.WriteFile(dst, b, 0o644)
		}
	}
}
