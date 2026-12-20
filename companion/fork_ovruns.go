package main

import (
	"strconv"
	"strings"
)

// ovPiece is one run of an overlay text item: ordinary text, emoji, *roleplay*, or a name run in its own colour.
type ovPiece struct {
	rs    []rune
	emoji bool
	rp    bool
	name  bool
	col   uint32
}

// ovSplit splits an overlay text item into runs. A name run is the byte 0x03, eight hex digits RRGGBBAA, its text and
// the byte 0x04; its text is not parsed for *. A leading 0x02 marks typed text, whose asterisks are drawn as they are.
// Elsewhere only a complete pair of asterisks is roleplay, and the asterisks are not drawn. isEmoji picks the emoji runs.
func ovSplit(txt string, isEmoji func(rune) bool) []ovPiece {
	var out []ovPiece
	cur, curE, rp := []rune{}, false, false
	flush := func() {
		if len(cur) > 0 {
			out = append(out, ovPiece{rs: cur, emoji: curE, rp: rp})
			cur = []rune{}
		}
	}
	rs := []rune(txt)
	raw := len(rs) > 0 && rs[0] == 0x02
	if raw {
		rs = rs[1:]
	}
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r == 0x03 && i+9 < len(rs) {
			if end := strings.IndexRune(string(rs[i+9:]), 0x04); end >= 0 {
				if col, err := strconv.ParseUint(string(rs[i+1:i+9]), 16, 32); err == nil {
					flush()
					name := []rune(string(rs[i+9:])[:end])
					if len(name) > 0 {
						out = append(out, ovPiece{rs: name, name: true, col: uint32(col)})
					}
					i += 9 + len(name)
					continue
				}
			}
		}
		if r == '*' && !raw {
			if rp || strings.ContainsRune(string(rs[i+1:]), '*') {
				flush()
				rp = !rp
			}
			continue
		}
		e := isEmoji(r)
		if (r == 0xFE0F || r == 0x200D) && len(cur) > 0 {
			e = curE
		}
		if e != curE {
			flush()
			curE = e
		}
		cur = append(cur, r)
	}
	flush()
	return out
}

// ovPlace returns where each run starts, given the runs' measured widths: the runs follow one another from x, which is
// their left edge, centre or right edge as align is 0, 1 or 2.
func ovPlace(x, align int, widths []int32) []int {
	var tw int32
	for _, w := range widths {
		tw += w
	}
	switch align {
	case 1:
		x -= int(tw) / 2
	case 2:
		x -= int(tw)
	}
	xs := make([]int, len(widths))
	for i, w := range widths {
		xs[i] = x
		x += int(w)
	}
	return xs
}

const ovPinkRGB = 0xF7B2D2

// ovPieceRGB returns the colour a run is drawn in, in a pass of colour c: c's in a dark pass, else the name run's own,
// light pink for roleplay, or c's.
func ovPieceRGB(p ovPiece, c uint32) (uint32, uint32, uint32) {
	r, g, b := c>>24, (c>>16)&0xFF, (c>>8)&0xFF
	switch {
	case r+g+b < 0x60:
	case p.name:
		return p.col >> 24, (p.col >> 16) & 0xFF, (p.col >> 8) & 0xFF
	case p.rp:
		return ovPinkRGB >> 16, (ovPinkRGB >> 8) & 0xFF, ovPinkRGB & 0xFF
	}
	return r, g, b
}
