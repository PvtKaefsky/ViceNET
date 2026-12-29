package main

import "regexp"

// The reply format used to say "FIRST line, how you say it:" above "TONE: oneword", and Gemma copied
// that heading into one reply in eight. It counted as the spoken line, so the bubble showed the heading and the real line
// was lost. The heading is gone from the prompt; a prompt file someone edited still has it, so it is dropped here too.
var labelEchoRe = regexp.MustCompile(`(?im)^[ \t*#>-]*(?:(?:first line,?[ \t]*)?how you say it|first line)[ \t]*:[ \t*]*(?:\n|$)`)

func noLabelEcho(s string) string { return labelEchoRe.ReplaceAllString(s, "") }
