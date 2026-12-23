package main

import (
	"context"
	"sync"
	"time"
)

const (
	thinkRoom   = 1024
	searchWaitS = 3
)

type modelAt struct{ provider, model string }

var thinkers sync.Map

// withThinkRoom is the token limit to send for a caller's limit: thinkRoom more for a model that gaveNoAnswer named in
// this run, and the limit itself otherwise. A limit of 0 is no limit and stays 0.
func withThinkRoom(provider, model string, limit int) int {
	if _, ok := thinkers.Load(modelAt{provider, model}); ok && limit > 0 {
		return limit + thinkRoom
	}
	return limit
}

// gaveNoAnswer notes that a model used its whole limit before it answered, and returns the whole seconds left until
// ctx's deadline for asking it again. ctx must have a deadline.
func gaveNoAnswer(ctx context.Context, provider, model string) int {
	thinkers.Store(modelAt{provider, model}, true)
	end, _ := ctx.Deadline()
	return int(time.Until(end) / time.Second)
}

// searchQuery asks the meta role for the words to search a person's memories by. It waits searchWaitS seconds at most, or
// the role's own time limit where that is shorter.
func searchQuery(msgs []Msg, who string) (string, error) {
	r := C().Roles["meta"]
	wait := searchWaitS
	if r.TimeoutS > 0 {
		wait = min(wait, r.TimeoutS)
	}
	return chatWith("meta", r.Provider, modelFor("meta", r, who), r.MaxTokens, wait, msgs, who)
}
