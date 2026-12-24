package main

const rewriteTokens = 1024

// rewriteRoom is the least number of tokens to ask role for, so that a model that thinks first can still finish a short
// answer: rewriteTokens where the role still has the limit it ships with, and 0, which keeps the role's own limit,
// otherwise.
func rewriteRoom(role string) int {
	if d, ok := roleDef(role); ok && C().Roles[role].MaxTokens == d.Default.MaxTokens {
		return rewriteTokens
	}
	return 0
}

// rewriteTooShort reports whether what is said out loud in line is longer than twice that of out plus 40 characters,
// and out is not the end of line alone: out has to match the last piece of line and not the first, each piece 20
// characters longer than out. A line of 42 characters or fewer passes with any out that says something.
func rewriteTooShort(line, out string) bool {
	said, kept := []rune(spokenPart(line)), spokenPart(out)
	n := len([]rune(kept))
	if len(said) <= 2*n+40 {
		return false
	}
	first, last := string(said[:n+20]), string(said[len(said)-n-20:])
	return grSimilar(last, kept) < 0.5 || grSimilar(first, kept) >= 0.5
}

// stoppedAtLimit reports whether an answer ended at its token limit: the provider says so in finish, or it gives no
// reason and the answer used all of limit. A limit of 0 is no limit.
func stoppedAtLimit(finish string, used, limit int) bool {
	return finish == "length" || finish == "" && limit > 0 && used >= limit
}

// answerCut reports whether the newest logged answer text for who stopped at its token limit.
func answerCut(who, text string) bool {
	callMu.Lock()
	defer callMu.Unlock()
	for i := len(calls) - 1; i >= 0; i-- {
		if calls[i].Who == who && calls[i].Response == text {
			return calls[i].Cut
		}
	}
	return false
}
