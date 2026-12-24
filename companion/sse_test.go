package main

import (
	"strings"
	"testing"
)

func TestReadSSE(t *testing.T) {
	in := "data: {\"choices\":[{\"delta\":{\"content\":\"TONE: amused\\n\"}}]}\n\n" +
		"data: {\"choices\":[{\"delta\":{\"content\":\"Yeah.\\nTHOUGHT: ok\"}}]}\n\n" +
		": keepalive\n\n" +
		"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5}}\n\n" +
		"data: [DONE]\n\n"
	var early string
	text, pt, ot, _, _, err := readSSE(strings.NewReader(in), func(s string) {
		if e, ok := lineReady(s); ok && early == "" {
			early = e
		}
	})
	if err != nil || text != "TONE: amused\nYeah.\nTHOUGHT: ok" || pt != 10 || ot != 5 {
		t.Fatalf("got %q %d %d %v", text, pt, ot, err)
	}
	if early != "TONE: amused\nYeah." {
		t.Fatalf("early %q", early)
	}
}
