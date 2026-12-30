package main

import (
	"strings"
	"testing"
	"time"
)

func TestLightsAsked(t *testing.T) {
	for said, want := range map[string]string{
		"Run the light": "IgnoreLights", "run the red lights, man": "IgnoreLights", "Ignore the traffic lights": "IgnoreLights", "just go through the light": "IgnoreLights",
		"don't stop at the lights": "IgnoreLights", "Don't wait for the light": "IgnoreLights", "stop waiting for the lights": "IgnoreLights", "fuck the red light": "IgnoreLights",
		"fura o sinal": "IgnoreLights", "Ignora o semáforo": "IgnoreLights",
		"don't run the red lights": "ObeyLights", "Stop at the lights": "ObeyLights", "stop running red lights": "ObeyLights", "respeita o sinal": "ObeyLights",
		"why did you run that light?": "", "He ran the light": "", "turn on the lights": "", "nice lights": "", "stop here": "PullOver", "run it": "", "don't stop the car": "",
		"she would run the light": "", "": "",
	} {
		if got := wheelAsked(said, "Aight."); got != want {
			t.Errorf("%q gives %q, want %q", said, got, want)
		}
	}
	if wheelAsked("Run the light", "Hell no, not with you in here.") != "" {
		t.Error("a no")
	}
}

func TestRideLights(t *testing.T) {
	d := Ped{ID: "rl-horace", Human: true, HP: 200, Veh: true, Drv: true, Inpv: true, X: 1, Y: 1}
	s := wheelWorld(t, d, true)
	n := wheelNPC(d.ID, true)
	r := &Ride{Key: n.Key, Driver: d.ID, Name: n.Name, Passenger: "player", PassName: "V", State: "cruising", Own: true, Started: time.Now(), lastCmd: time.Now()}
	rideMu.Lock()
	rides[n.Key] = r
	rideMu.Unlock()
	last := func() string {
		c := ""
		for len(cmdCh) > 0 {
			if x := <-cmdCh; strings.HasPrefix(x, "ACT") {
				c = strings.TrimSpace(x)
			}
		}
		return c
	}
	last()
	if a := paceArg(r) + cruiseArg(r); a != "15" {
		t.Errorf("before: %q", a)
	}
	// said: at once, whoever answers; the same action with the answer changes nothing more
	wheelSaid("Run the light", groupTarget)
	if !r.noLights || !r.lastCmd.IsZero() {
		t.Fatal("not done")
	}
	rideLoose(r, s, d, true)
	if c := last(); !strings.HasSuffix(c, "\t15,nolights") {
		t.Errorf("cruising: %q", c)
	}
	if wheelLate(n, "IgnoreLights") == "" || r.lastCmd.IsZero() {
		t.Error("given twice")
	}
	if a := paceArg(r); a != ",nolights" {
		t.Errorf("to a place: %q", a)
	}
	if r.pace = 1; paceArg(r) != ",pace,25,nolights" || !strings.Contains(paceNote(r), "running the red lights") {
		t.Errorf("fast: %q %q", paceArg(r), paceNote(r))
	}
	r.pace, r.police = 0, polSeen // a getaway has its own style
	if strings.Contains(paceArg(r)+cruiseArg(r), "nolights") {
		t.Error("getaway")
	}
	r.police = polNone
	// waiting for a light is no reason to stand there any more
	s.Light, r.lastCmd, r.jam = true, time.Now(), trafficJam{x: 1, y: 1, at: time.Now().Add(-41 * time.Second)}
	if !rideJam(r, d, s, time.Now()) {
		t.Error("still waits for the light")
	}
	r.jam = trafficJam{}
	wheelSaid("stop at the lights", groupTarget)
	if r.noLights || cruiseArg(r) != "15" {
		t.Error("back to stopping")
	}
	d.Drv = false
	wheelWorld(t, d, true)
	if rideLights(n, true) != "" || r.noLights {
		t.Error("not at the wheel")
	}
}
