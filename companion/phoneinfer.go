package main

import (
	"fmt"
	"regexp"
	"strings"
)

// (2.2.68) A text that agrees to or offers a meet-up must actually set one up. Yaneisy texted "I'm at Barilotti's,
// pull up", then "I'll be outside", "I'm by the valet", "I said I'm here": no ACTION line on any of them, so
// nothing was set up. She wasn't anywhere, and Jason's "tonight at 7PM?" was never even considered. Now:
//   - when nothing is set up between them, the text prompt says so plainly (they aren't waiting anywhere and
//     haven't gone anywhere unless the action that sends them is added)
//   - a reply with no action, to a text about meeting, coming over, hanging out or a time, or one that itself talks
//     like a meet-up ("I'm at...", "pull up", "see you at 7"), gets one short follow-up call. It picks the phone
//     action those texts agreed to (or none), so what they said happens.

var (
	meetAskRe   = regexp.MustCompile(`(?i)\b(hang ?out|meet( ?up)?|link up|come (over|through|by|get me)|pull up|swing by|get together|pick me up|visit|see you|where (are|r) (you|u)|i ?don'?t see you|on my way|omw|i'?ll be there|tonight|tomorrow|later|\d{1,2} ?(:\d\d)? ?(am|pm)\b|\d{1,2} ?o'?clock|noon|organi[sz]e|schedule|plan)\b`)
	meetReplyRe = regexp.MustCompile(`(?i)\b(i'?m at|i'?m (outside|here|by|on the|in front)|meet (me|you|up)|pull up|come (through|over|by)|i'?ll be (outside|there|waiting|at)|see you (at|there|tonight|then|soon|in)|on my way|omw|be there|waiting (for you|outside|out front)|come get me|i'?ll pick you up|swing by|let'?s (do|grab|go|hit|meet))\b`)
)

// phoneNothingSetNote: the truth when no meet-up, visit, ride or outing is set up with them.
func phoneNothingSetNote(key string) string {
	if pendingMeeting(key) != nil || activeRide(key) != nil {
		return ""
	}
	if v := visitOf(key); v != nil && v.State != "arrived" && v.State != "failed" {
		return ""
	}
	if _, ok := activeHangoutOf(key); ok {
		return ""
	}
	return "Nothing is set up between you and " + playerName() + " right now: you are NOT waiting for them anywhere and you haven't gone anywhere to meet them. Never text that you're somewhere waiting, outside, by the door or on your way unless this text sets it up with its ACTION line (MeetPlayer, VisitPlayer, PickUpPlayer or PlanHangout); that's what actually sends you. If they asked for a time later on, agree to that time in the action, or say no."
}

// inferPhoneAction: the phone action a reply with none agreed to, or "" (none fits / not about meeting).
func inferPhoneAction(n NPC, last, reply string, actLines []string) (string, map[string]string) {
	if !meetAskRe.MatchString(last) && !meetReplyRe.MatchString(reply) {
		return "", nil
	}
	prompt := fmt.Sprintf(`%s and %s are texting. The latest texts:
%s
%s just replied: %q

Did that reply agree to, offer or set up one of these? If it did, answer with ONE line:
ACTION: Name PARAMS: {...}
using the time and place the texts settled on (the player's suggestion counts if the reply goes along with it; "now" when it's for right now). If the reply said no, only asked a question, or isn't about meeting at all, answer exactly: NONE

%s`, n.Name, playerName(), phoneThreadText(n.Key, 8), n.Name, truncate(reply, 300), strings.Join(actLines, "\n"))
	out, err := chat("action_evaluation", []Msg{{Role: "user", Content: prompt}}, n.Name+" (text action check)")
	if err != nil {
		return "", nil
	}
	out = stripThinking(out)
	if strings.EqualFold(strings.Trim(strings.TrimSpace(out), " .*"), "none") {
		return "", nil
	}
	_, action, params := splitAction(out)
	if action == "" {
		return "", nil
	}
	ok := false
	for _, a := range eligiblePhoneActions(n) {
		if strings.EqualFold(a.Name, action) {
			action, ok = a.Name, true
		}
	}
	if !ok {
		return "", nil
	}
	return action, params
}
