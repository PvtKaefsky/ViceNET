package main

import "strings"

// (2.1.57) Under cover or out in the open. ViceNet.asi checks straight up from each person's head (30 m: roofs,
// awnings, bridges, tree canopies where the game gives them collision). Out in the open in the rain, they're
// getting wet; in a clear daytime sky, they're in the sun; under something, they're sheltered from both.

func coverText(cov *int, indoors, inVeh bool, s *Snapshot) string {
	if cov == nil || indoors || inVeh || s == nil {
		return ""
	}
	w, raining := weatherNow(s)
	h := s.Clock.H
	day := h >= 7 && h < 19
	lw := strings.ToLower(w)
	sunny := day && !raining && (strings.Contains(lw, "clear") || strings.Contains(lw, "sun") || strings.Contains(lw, "thin") || strings.Contains(lw, "smog") || strings.Contains(lw, "haz"))
	if *cov == 1 {
		switch {
		case raining:
			return "under cover (something overhead): sheltered from the rain, staying dry"
		case sunny:
			return "under cover (something overhead): in the shade, out of the sun"
		}
		return "under cover (something overhead)"
	}
	switch {
	case raining:
		return "out in the open with nothing overhead: getting rained on"
	case sunny:
		return "out in the open with nothing overhead: standing in the direct sun"
	}
	return "out in the open (nothing overhead)"
}
