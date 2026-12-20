package main

import (
	"unicode"
	"unicode/utf8"
)

func upFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func reembedZero(m *Memory) {
	if m.EmbedModel != "" && m.EmbedModel != "local-hash-384" || len(m.Embedding) != localEmbedDim {
		return
	}
	if !allZero(m.Embedding) {
		return
	}
	if v := localEmbed(m.Content); !allZero(v) {
		m.Embedding, m.EmbedModel = v, "local-hash-384"
		memDirty = true
	}
}

func allZero(v []float32) bool {
	for _, f := range v {
		if f != 0 {
			return false
		}
	}
	return true
}
