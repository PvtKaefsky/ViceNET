package main

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"
)

type suggestSet struct {
	sig  string
	gen  int
	list []string
	pick int
	busy bool
}

var (
	suggestMu sync.Mutex
	suggests  = map[string]*suggestSet{}
)

// suggestSig names the state of a conversation, its length and its last message's time, and tells whether the last text
// in it is the player's own, notes aside.
func suggestSig(key string) (string, bool) {
	th := thread(key)
	if len(th) == 0 {
		return "0", false
	}
	mine := false
	for _, m := range th {
		if m.From != "event" {
			mine = m.From == "player"
		}
	}
	return fmt.Sprint(len(th), " ", th[len(th)-1].Time.UnixNano()), mine
}

// suggestFor returns the conversation's suggestions and the picked one. It asks the meta role for new ones when the
// conversation changed since the last ask and its last text is not the player's own, and returns none while it waits,
// when only the player has written since the last ask, or when no AI provider is set up. While a job offer waits in the
// conversation, it asks for nothing and returns the offer's answers, or none where the message field holds text. uiMu is held.
func suggestFor(key string) ([]string, int) {
	if l, pick, ok := questTextAnswers(key); ok {
		return l, pick
	}
	if !roleUsable("meta") {
		return nil, 0
	}
	sig, mine := suggestSig(key)
	suggestMu.Lock()
	defer suggestMu.Unlock()
	s := suggests[key]
	if s == nil {
		s = &suggestSet{}
		suggests[key] = s
	}
	if s.sig != sig && !s.busy && !mine {
		suggestStart(key, s, sig)
	}
	if s.sig != sig || s.busy {
		return nil, 0
	}
	return s.list, s.pick
}

// suggestStart asks for new suggestions for the conversation at sig. suggestMu is held.
func suggestStart(key string, s *suggestSet, sig string) {
	s.sig, s.list, s.pick, s.busy = sig, nil, 0, true
	s.gen++
	go suggestAsk(key, s.gen)
}

// suggestAsk writes the suggestions of ask gen and stores them, none where the answer was cut, unless a later ask
// replaced it.
func suggestAsk(key string, gen int) {
	out, err := chatMin("meta", withPlaces(withLang([]Msg{{Role: "user", Content: suggestPrompt(key)}})), "phone suggestions", max(300, rewriteRoom("meta")))
	var list []string
	if err != nil {
		logf("phone suggestions: %v", err)
	} else if answerCut("phone suggestions", out) {
		logf("phone suggestions: the answer stopped at the token limit")
	} else {
		list = suggestAskPlace(key, suggestParse(out))
	}
	suggestMu.Lock()
	if s := suggests[key]; s != nil && s.gen == gen {
		s.list, s.busy = list, false
	}
	suggestMu.Unlock()
	uiDirty()
}

// suggestAskPlace returns the first of the suggestions l and the two questions about a place, where l has any, the
// language is ru and the contact's last text in a one-person conversation names a place. Else it returns l.
func suggestAskPlace(key string, l []string) []string {
	if len(l) == 0 || curLang().Code != "ru" || strings.HasPrefix(key, groupPrefix) {
		return l
	}
	for _, m := range slices.Backward(thread(key)) {
		if m.From != "npc" {
			continue
		}
		if !mentionsPlace(m.Text) {
			break
		}
		where := placeAskWhere
		if p := pendingMeeting(key); p != nil && (p.Kind == "" || p.Kind == "meet") {
			where = placeAskWhereTo
		}
		return []string{l[0], tr(where), tr(placeAskMarker)}
	}
	return l
}

// suggestPrompt is the meta role's prompt: the context the contact's own reply gets, and the ask for three replies.
func suggestPrompt(key string) string {
	var b strings.Builder
	if g := groupByKey(key); g != nil {
		fmt.Fprintf(&b, "%s is texting in the group chat %q with %s.\n\nThe chat so far:\n%s\n", playerName(), g.Name,
			strings.Join(memberNames(g.Members), ", "), groupThreadText(key, 20))
	} else {
		n, _ := personaByKey(key)
		fmt.Fprintf(&b, "%s is texting %s.\n%s is to %s: %s\n", playerName(), n.Name, n.Name, playerName(), playerRelationWords(key))
		if r := relationText(key); r != "" {
			fmt.Fprintf(&b, "%s's relations: %s\n", n.Name, r)
		}
		if m := pendingMeeting(key); m != nil {
			fmt.Fprintf(&b, "They have a plan to meet at %s (%s).\n", m.Place, m.State)
		}
		if k := playerKnownText(n); k != "" {
			fmt.Fprintf(&b, "Notes from %s's side:\n%s\n", n.Name, k)
		}
		fmt.Fprintf(&b, "\nThe texts so far:\n%s\n", phoneThreadText(key, 20))
	}
	fmt.Fprintf(&b, "\nWrite 3 different short replies %s could send next, in their voice, each at most 6 words: one friendly, one neutral, one blunt. If the last text asks something, answer it. Answer with exactly 3 lines, one reply per line, and nothing else: no numbers, quotes or labels.", playerName())
	return b.String()
}

// suggestParse returns up to three replies from the model's answer, one per line, without numbering or quotes.
func suggestParse(out string) []string {
	var l []string
	for _, s := range strings.Split(stripThinking(out), "\n") {
		s = strings.TrimLeft(strings.TrimSpace(s), "0123456789.)-*• ")
		s = strings.TrimSpace(strings.Trim(s, `"“”«»`))
		if s != "" && !strings.Contains(s, "/") && utf8.RuneCountInString(s) <= 120 {
			l = append(l, s)
		}
		if len(l) == 3 {
			break
		}
	}
	return l
}

// suggestMove moves the pick by d within the conversation's suggestions.
func suggestMove(key string, d int) {
	suggestMu.Lock()
	if s := suggests[key]; s != nil && !s.busy && len(s.list) > 0 {
		s.pick = min(max(s.pick+d, 0), len(s.list)-1)
	}
	suggestMu.Unlock()
	uiDirty()
}

// suggestPicked returns the picked suggestion of the conversation, or "" where none is on the phone.
func suggestPicked(key string) string {
	if !roleUsable("meta") {
		return ""
	}
	sig, _ := suggestSig(key)
	suggestMu.Lock()
	defer suggestMu.Unlock()
	if s := suggests[key]; s != nil && !s.busy && s.sig == sig && s.pick < len(s.list) {
		return s.list[s.pick]
	}
	return ""
}

// suggestRefresh asks for new suggestions for the conversation now, where an AI provider is set up and no ask for the
// conversation as it is runs already. While a job offer waits in the conversation, it asks for nothing.
func suggestRefresh(key string) {
	if _, _, offer := liveOfferIn(key); offer || !roleUsable("meta") {
		return
	}
	sig, _ := suggestSig(key)
	suggestMu.Lock()
	s := suggests[key]
	if s == nil {
		s = &suggestSet{}
		suggests[key] = s
	}
	if !s.busy || s.sig != sig {
		suggestStart(key, s, sig)
	}
	suggestMu.Unlock()
	uiDirty()
}

// suggestItems returns the conversation's suggestions as APPPHONE items of kind s, S for the picked one.
func suggestItems(key string) []string {
	l, pick := suggestFor(key)
	out := make([]string, len(l))
	for i, s := range l {
		out[i] = pvItem(pvSel(i == pick, "s"), s)
	}
	return out
}

// drawSuggestions draws the open conversation's suggestions above the text bar at iy, each as phoneui.go draws a message
// of the player's, with a white border around the picked one. It returns their top. uiMu is held.
func drawSuggestions(f *frame, sx, sw, iy float64) float64 {
	l, pick := suggestFor(phoneKey)
	const lineH, sz = 0.023, 0.016
	y := iy
	for i := len(l) - 1; i >= 0; i-- {
		lines := wrap(l[i], 24)
		bw, bh := 0.0, lineH*float64(len(lines))+0.014
		for _, s := range lines {
			bw = max(bw, textW(s, sz)+0.018)
		}
		bx := sx + sw - 0.010 - bw
		y -= bh + 0.010
		if i == pick {
			f.rect(bx-0.0015, y-0.0027, bw+0.003, bh+0.0054, 0xFFFFFFFF)
		}
		f.rect(bx, y, bw, bh, 0x2B7BF0FF)
		for j, s := range lines {
			f.text(bx+0.009, y+0.007+lineH*float64(j), sz, 0xFFFFFFFF, 0, s)
		}
	}
	return y
}
