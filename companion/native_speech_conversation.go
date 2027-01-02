package main

// (2.5.10) Native Speech Recognition: native lines that belong together become one exchange ("You been working
// here long?" / "About three years." / "That's longer than I expected."), not three loose events. Lines join a
// conversation when the same people are in it (a confirmed pair, or an answer to its last speaker), it's still
// going (15 s since the last line; 30 s for scripted dialogue) and it's the same spot (within 20 m). Unrelated
// talk close by stays apart. Also here: when the game is running a conversation, ViceNet waits its turn.

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

var nsrConvMu sync.Mutex // conversations and turn reservations (never held together with nsm.mu)

func nativeConvTimeout(scripted bool) time.Duration {
	if scripted {
		return 30 * time.Second
	}
	return 15 * time.Second
}

func (c *NativeConversation) has(id string) bool {
	for _, p := range c.Participants {
		if p == id {
			return true
		}
	}
	return false
}

// lastPartnerOf: the other participant who spoke most recently (for "who is X answering")
func (c *NativeConversation) lastPartnerOf(id string) string {
	for i := len(c.lines) - 1; i >= 0; i-- {
		if who := strings.SplitN(c.lines[i], "\x00", 2)[0]; who != id && who != "" {
			return who
		}
	}
	return ""
}

// findNativeConversation: the running conversation this line continues (nil: none)
func findNativeConversation(sp *NativeSpeech) *NativeConversation {
	var best *NativeConversation
	for _, id := range nsm.convOrder {
		c := nsm.conversations[id]
		if c == nil || !c.Active || c.Session != sp.Session || c.Chain != sp.Chain {
			continue
		}
		if time.Since(c.LastSpeechAt) > nativeConvTimeout(c.Scripted) || hypot2(c.x, c.y, sp.X, sp.Y) > 20 {
			continue
		}
		joins := false
		switch {
		case c.has(sp.SpeakerID) && (sp.RecipientID == "" || c.has(sp.RecipientID) || !confirmedRecipient(sp.RecipientConfidence)):
			joins = true // the same person again (to the same people, or to nobody in particular)
		case sp.RecipientID != "" && c.has(sp.RecipientID) && c.lastPartnerOf("") == sp.RecipientID:
			joins = true // an answer to whoever spoke last
		}
		if joins && (best == nil || c.LastSpeechAt.After(best.LastSpeechAt)) {
			best = c
		}
	}
	return best
}

func createNativeConversation(sp *NativeSpeech) *NativeConversation {
	nsm.convSeq++
	c := &NativeConversation{ID: fmt.Sprintf("conv-%s-%d", sp.Session, nsm.convSeq), Session: sp.Session, Chain: sp.Chain,
		StartedAt: sp.StartedAt, LastSpeechAt: sp.StartedAt, Location: sp.Location, Active: true, Scripted: sp.IsScripted, x: sp.X, y: sp.Y}
	nsm.conversations[c.ID] = c
	nsm.convOrder = append(nsm.convOrder, c.ID)
	if len(nsm.convOrder) > 120 { // bounded: the oldest finished ones go
		old := nsm.convOrder[0]
		nsm.convOrder = nsm.convOrder[1:]
		delete(nsm.conversations, old)
	}
	return c
}

// attachSpeechToConversation: the line into its conversation (a new one if none is running); its ID
func attachSpeechToConversation(sp *NativeSpeech) string {
	nsrConvMu.Lock()
	defer nsrConvMu.Unlock()
	c := findNativeConversation(sp)
	if c == nil {
		c = createNativeConversation(sp)
	}
	for _, id := range []string{sp.SpeakerID, sp.RecipientID} {
		if id != "" && !c.has(id) && (id == sp.SpeakerID || confirmedRecipient(sp.RecipientConfidence) || sp.RecipientConfidence == string(RecipientContext)) {
			c.Participants = append(c.Participants, id)
		}
	}
	c.Audience = unionIDs(c.Audience, sp.AudienceIDs)
	c.SpeechIDs = append(c.SpeechIDs, sp.ID)
	c.lines = append(c.lines, sp.SpeakerID+"\x00"+npcNameOrPlayer(sp.SpeakerID)+": \""+truncate(sp.Text, 120)+"\"")
	if len(c.lines) > 12 {
		c.lines = c.lines[len(c.lines)-12:]
	}
	c.LastSpeechAt = sp.StartedAt
	c.Scripted = c.Scripted || sp.IsScripted
	if m := sp.Meaning; m != nil && m.Importance > c.Importance {
		c.Importance = m.Importance
	}
	c.Summary = summarizeNativeConversation(c)
	return c.ID
}

// summarizeNativeConversation: a local write-up of the lines (no AI): `A: "..." / B: "..."`
func summarizeNativeConversation(c *NativeConversation) string {
	parts := make([]string, 0, len(c.lines))
	for _, l := range c.lines {
		if p := strings.SplitN(l, "\x00", 2); len(p) == 2 {
			parts = append(parts, p[1])
		}
	}
	return strings.Join(parts, " / ")
}

// expireNativeConversations: conversations quiet past their timeout end; their witnesses may keep something of
// a meaningful one (recordNativeConversationExperience)
func expireNativeConversations() {
	var done []*NativeConversation
	nsrConvMu.Lock()
	for _, id := range nsm.convOrder {
		c := nsm.conversations[id]
		if c != nil && c.Active && time.Since(c.LastSpeechAt) > nativeConvTimeout(c.Scripted) {
			c.Active, c.EndedAt = false, time.Now()
			cp := *c
			cp.Participants = append([]string(nil), c.Participants...)
			cp.Audience = append([]string(nil), c.Audience...)
			done = append(done, &cp)
		}
	}
	now := time.Now()
	for k, t := range nsrTurns {
		if now.After(t) {
			delete(nsrTurns, k)
		}
	}
	nsrConvMu.Unlock()
	for _, c := range done {
		recordNativeConversationExperience(c)
	}
}

// getActiveNativeConversation: the running conversation this person is in (nil: none)
func getActiveNativeConversation(id string) *NativeConversation {
	nsrConvMu.Lock()
	defer nsrConvMu.Unlock()
	var best *NativeConversation
	for _, cid := range nsm.convOrder {
		c := nsm.conversations[cid]
		if c != nil && c.Active && c.has(id) && time.Since(c.LastSpeechAt) <= nativeConvTimeout(c.Scripted) && (best == nil || c.LastSpeechAt.After(best.LastSpeechAt)) {
			best = c
		}
	}
	if best == nil {
		return nil
	}
	cp := *best
	cp.lines = append([]string(nil), best.lines...)
	return &cp
}

// nativeConversationsHeardBy: the conversations (newest last) this person was in or heard, olderThan..within ago
func nativeConversationsHeardBy(id string, olderThan, within time.Duration) []NativeConversation {
	nsrConvMu.Lock()
	defer nsrConvMu.Unlock()
	var out []NativeConversation
	for _, cid := range nsm.convOrder {
		c := nsm.conversations[cid]
		if c == nil || time.Since(c.LastSpeechAt) > within || time.Since(c.LastSpeechAt) < olderThan || c.Summary == "" {
			continue
		}
		heard := c.has(id)
		for _, a := range c.Audience {
			if a == id {
				heard = true
			}
		}
		if heard {
			out = append(out, *c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastSpeechAt.Before(out[j].LastSpeechAt) })
	return out
}

func clearNativeSpeechConversations() {
	nsrConvMu.Lock()
	nsm.conversations = map[string]*NativeConversation{}
	nsm.convOrder = nil
	nsrTurns = map[string]time.Time{}
	nsrConvMu.Unlock()
}

// ---------------------------------------------------------------- whose turn it is

var nsrTurns = map[string]time.Time{} // person -> speaking in the game's own voice until (under nsrConvMu)

// reserveNativeConversationTurn: a native line started: the speaker is talking (for up to 12 s unless it ends)
func reserveNativeConversationTurn(id string) {
	nsrConvMu.Lock()
	nsrTurns[id] = time.Now().Add(12 * time.Second)
	nsrConvMu.Unlock()
}

// releaseNativeConversationTurn: their line ended; a short natural pause before ViceNet may speak for them
func releaseNativeConversationTurn(id string) {
	nsrConvMu.Lock()
	nsrTurns[id] = time.Now().Add(1500 * time.Millisecond)
	nsrConvMu.Unlock()
}

// nativeConversationOwnsTurn: this person is speaking (or just spoke) in the game's voice, or is in a game
// conversation still going (the last line under 4 s ago): ViceNet doesn't talk over it
func nativeConversationOwnsTurn(id string) bool {
	if id == "" {
		return false
	}
	nsrConvMu.Lock()
	t, ok := nsrTurns[id]
	nsrConvMu.Unlock()
	if ok && time.Now().Before(t) {
		return true
	}
	if c := getActiveNativeConversation(id); c != nil && time.Since(c.LastSpeechAt) < 4*time.Second {
		return true
	}
	return false
}

// shouldYieldToNativeConversation: this person's turn belongs to the game, or scripted game dialogue is running
// close to them (a scene: ViceNet never interrupts it)
func shouldYieldToNativeConversation(id string) bool {
	if nativeConversationOwnsTurn(id) {
		return true
	}
	s := currentWorld()
	if s == nil {
		return false
	}
	p, ok := s.ped(id)
	if !ok {
		return false
	}
	nsrConvMu.Lock()
	defer nsrConvMu.Unlock()
	for _, cid := range nsm.convOrder {
		c := nsm.conversations[cid]
		if c != nil && c.Active && c.Scripted && time.Since(c.LastSpeechAt) < 10*time.Second && hypot2(c.x, c.y, p.X, p.Y) < 30 {
			return true
		}
	}
	return false
}
