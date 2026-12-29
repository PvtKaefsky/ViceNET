package main

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	reembedPerMinute = 60
	reembedMaxFails  = 3
	reembedRetry     = 5 * time.Minute
	offlineModel     = "local-hash-384"
)

var (
	ruStopWords = wordSet(`и в во не что он на я с со как а то все она так его но да ты к у же вы за бы по только ее мне было вот от меня еще нет о из ему когда даже ну ли если уже или ни быть был него до вас нибудь опять уж вам ведь там потом себя ничего ей они тут где есть надо ней для мы тебя их чем была сам чтоб без будто чего раз тоже себе под будет ж тогда кто этот того потому этого какой ним здесь этом мой тем чтобы нее были куда зачем всех при об хоть после над больше тот через эти нас про них какая много разве эту моя свою этой перед иногда лучше чуть том такой им более всего это сказал сказала говорит`)
	ruEndingRe  = regexp.MustCompile(`^([^аеиоуыэюя]*[аеиоуыэюя].*?)(?:иями|ями|ами|ией|иям|ием|иях|ах|ях|ам|ям|ом|ем|ов|ев|ей|ой|ий|ый|ою|ею|ию|ия|ие|ии|ью|ья|ье|[аоуыиеёюяйь])$`)
	reembedWait = map[*Memory]time.Time{}
)

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

func ruStem(t string) string {
	if t[0] < utf8.RuneSelf {
		return t
	}
	t = strings.ReplaceAll(t, "ё", "е")
	for m := ruEndingRe.FindStringSubmatch(t); m != nil; m = ruEndingRe.FindStringSubmatch(t) {
		t = m[1]
	}
	return strings.TrimSuffix(t, "ь")
}

// matchTokens returns the tokens that memories are matched by: tokens without common Russian words, and Russian
// nouns without their endings. A text of common words alone keeps them.
func matchTokens(s string) []string {
	all := tokens(s)
	out := make([]string, 0, len(all))
	for _, t := range all {
		if !ruStopWords[strings.ReplaceAll(t, "ё", "е")] {
			out = append(out, ruStem(t))
		}
	}
	if len(out) == 0 {
		return all
	}
	return out
}

func runReembed() {
	for range time.Tick(time.Minute) {
		reembedStale()
	}
}

// offlineMemory reports whether embedFor keeps m on the offline embedder while a remote provider is configured.
func offlineMemory(m *Memory) bool {
	return m.Source == "thought" || m.Importance < 0.4 || slices.ContainsFunc(m.Tags, func(t string) bool {
		return t == "mood" || t == "goal" || t == "opinion"
	})
}

// reembedStale gives memories saved with another model than the configured one a vector of that model, and those of
// offlineMemory an offline one. A remote provider is asked for the newest ones first, those that failed before after
// them, at most reembedPerMinute times, and not again after reembedMaxFails failures in a row. A memory that failed
// stays as it is and waits for reembedRetry.
func reembedStale() {
	switch embedJob()["state"] {
	case "downloading", "testing", "re-embedding":
		return
	}
	c := C()
	local, want := localEmbedder(), c.EmbeddingModel
	if local {
		want = offlineModel
	}
	type job struct {
		m    *Memory
		text string
	}
	var jobs []job
	now, waiting := time.Now(), map[*Memory]time.Time{}
	memMu.Lock()
	for _, l := range memories {
		for _, m := range l {
			if m.EmbedModel == want && len(m.Embedding) > 0 {
				continue
			}
			if until, ok := reembedWait[m]; ok {
				waiting[m] = until
			}
			if local || offlineMemory(m) {
				if m.EmbedModel != offlineModel || len(m.Embedding) == 0 {
					m.Embedding, m.EmbedModel, memDirty = localEmbed(m.Content), offlineModel, true
				}
			} else if now.After(waiting[m]) {
				jobs = append(jobs, job{m, m.Content})
			}
		}
	}
	memMu.Unlock()
	reembedWait = waiting
	if len(jobs) == 0 || aiGate("") != nil {
		return
	}
	slices.SortFunc(jobs, func(a, b job) int {
		return cmp.Or(waiting[a.m].Compare(waiting[b.m]), cmp.Compare(b.m.ID, a.m.ID))
	})
	switched := func() bool {
		n := C()
		return n.EmbeddingProvider != c.EmbeddingProvider || n.EmbeddingModel != c.EmbeddingModel || n.SaveChain != c.SaveChain
	}
	fails := 0
	for _, j := range jobs[:min(len(jobs), reembedPerMinute)] {
		if switched() {
			return
		}
		v, err := remoteEmbed(c.EmbeddingProvider, want, j.text)
		if err != nil || len(v) == 0 {
			reembedWait[j.m] = time.Now().Add(reembedRetry)
			if fails++; fails == reembedMaxFails {
				return
			}
			continue
		}
		fails = 0
		delete(reembedWait, j.m)
		memMu.Lock()
		if j.m.Content == j.text && !switched() {
			j.m.Embedding, j.m.EmbedModel, memDirty = v, want, true
		}
		memMu.Unlock()
	}
}
