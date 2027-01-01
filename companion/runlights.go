package main

import (
	"regexp"
	"time"
)

// "Run the light": whoever drives you ignores the traffic lights from then on, until told to mind them again or the ride is over.
// Everything else stays the everyday driving: the same speed, still stopping for cars and people. A getaway never stops for lights anyway.

// lightsArg: for "drive_car" and "cruise" (plugin/src/vicenet.cpp).
func lightsArg(r *Ride) string {
	if r.noLights {
		return ",nolights"
	}
	return ""
}

func lightsWord(ignore bool) string {
	return map[bool]string{true: " ignores the traffic lights", false: " stops at the traffic lights again"}[ignore]
}

// rideLights: at once on the drive going on; while stopped, from when they drive on.
func rideLights(n NPC, ignore bool) string {
	if !drivesPlayer(currentWorld(), n.ID) {
		publish("action", n.Name, "not driving you: the traffic lights left as they are", nil)
		return ""
	}
	r := activeRide(n.Key)
	if r == nil {
		return ""
	}
	rideMu.Lock()
	if !ignore {
		unfloor(r) // a getaway doesn't stop at them
	}
	if r.noLights != ignore {
		r.noLights = ignore
		if r.State == "driving" || r.State == "cruising" {
			r.lastCmd = time.Time{} // the order again, in the other style
		}
	}
	rideMu.Unlock()
	return n.Name + lightsWord(ignore)
}

// lightsNote: for the driver's prompt.
func lightsNote(r *Ride) string {
	if r.noLights {
		return " You're running the red lights, as they asked (ObeyLights: stop at them again)."
	}
	return ""
}

const lightsWords = `(the |this |that |these |those |any |every |all )?(the )?((red|traffic|stop) ?)?(light|signal)s?\b`

var (
	lightsRunRe = regexp.MustCompile(`(?i)\b((run|ignore|skip|jump|blow|forget( about)?|fuck|screw) ((right |straight )?(through|past) )?|(go|drive|roll|blast) ((right|straight) )?(through|past) |(don'?t|do not|never|no need to|stop) (stop(ping)? (at|for)|wait(ing)? (at|for)|mind(ing)?|obey(ing)?) )` + lightsWords +
		`|\b(fura|furar|ignora|ignorar|ignore|passa|passe|avan[c\x{e7}]a) (o|os|no|nos|esse|este) (sinal|sinais|sem[a\x{e1}]foros?|far(ol|\x{f3}is))`)
	lightsMindRe = regexp.MustCompile(`(?i)\b((don'?t|do not|never|stop|quit|no more) (run|ignor|skip|jump|blow)(e|ing|ning|ping|in'?)? ((right |straight )?(through|past) )?|(stop|wait) (at|for) |(obey|respect|mind|watch) )` + lightsWords +
		`|\b(respeita|respeite|respeitar|obedece|para|pare) (o|os|no|nos) (sinal|sinais|sem[a\x{e1}]foros?|far(ol|\x{f3}is))`)
	lightsTalkRe = regexp.MustCompile(`(?i)\b(yesterday|last night|remember|earlier|were|was|did|why|who|someone|somebody|he|she|they|cops?)\b`)
	lightsNotRe  = regexp.MustCompile(`(?i)\b(don'?t|do not|never|no need to|stop) (stop|wait|mind|obey)`)
)

// lightsAsked: said to the one driving, in plain words. "" else.
func lightsAsked(said string) string {
	switch {
	case lightsTalkRe.MatchString(said):
	case lightsMindRe.MatchString(said) && !lightsNotRe.MatchString(said):
		return "ObeyLights"
	case lightsRunRe.MatchString(said):
		return "IgnoreLights"
	}
	return ""
}

func init() {
	at := func(p Ped, n NPC, s *Snapshot) bool { return p.Veh && p.Drv && p.Inpv && s.Player.Veh }
	actionDefs = append(actionDefs,
		&ActionDef{Name: "IgnoreLights", Category: "Rides", DefaultOn: true,
			Description: "You're driving and the player is your passenger: ignore the traffic lights from now on (\"run the light\", \"don't stop at the lights\"). Your speed and where you're going stay the same.",
			Effect:      "you no longer stop at red lights, still for cars and people", When: "you're driving, the player is in the car", eligible: at,
			run: func(s *Snapshot, n NPC, _ map[string]string) string { return wheelLate(n, "IgnoreLights") }},
		&ActionDef{Name: "ObeyLights", Category: "Rides", DefaultOn: true,
			Description: "You're driving and the player is your passenger: stop at red lights again (\"stop at the lights\", \"stop running lights\").",
			Effect:      "you stop at red lights again", When: "you're driving, the player is in the car", eligible: at,
			run: func(s *Snapshot, n NPC, _ map[string]string) string { return wheelLate(n, "ObeyLights") }})
}
