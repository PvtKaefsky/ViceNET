package main

// (2.2.48) Business visits that go somewhere: the plan's outcomes carry a "follow_up" (meet their boss at the
// marina tonight, take the first envelope to a contact, hear it from the man himself at a bar). When the visit ends
// that way (bizprep.go, 2.2.67: made ready beforehand, whoever they came for), the follow-up becomes a real mission from the visit's leader (made persistent for it), taken on at once
// since it was agreed face to face: places from the game's list, new people where it needs them, the usual quest
// steps, blips and notices. A refusal that turns into a beating has no follow-up; leaving without an answer has none.

import "strings"

// bizFollowFor: the follow-up written for that ending ("" = none).
func bizFollowFor(ev *bizEvent, outcome string) string {
	if ev == nil {
		return ""
	}
	for _, o := range ev.Outcomes {
		if o.ID == outcome {
			f := strings.TrimSpace(o.FollowUp)
			if f == "" || len(strings.Fields(f)) < 4 || strings.EqualFold(f, "none") {
				return ""
			}
			return f
		}
	}
	return ""
}
