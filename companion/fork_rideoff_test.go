package main

import (
	"net/http"
	"testing"
	"time"
)

func Test_EVT_16_CalledOffRideIsSilent(t *testing.T) {
	driver := testPed("67", 3)
	observeNPCs(snap(driver))
	withFakeGame(t, snap(driver))
	eventually(t, "the game runs", 5*time.Second, func() bool { return gameState() == "playing" })
	turnMu.Lock()
	oldQ := turnQ
	turnMu.Unlock()
	oldSpeech := speechQ
	speechQ = make(chan *utterance, 10)
	t.Cleanup(func() {
		turnMu.Lock()
		turnQ = oldQ
		turnMu.Unlock()
		speechQ = oldSpeech
	})
	n := npcSnapshot(driver.ID)
	for name, tc := range map[string]struct {
		line   string
		spoken bool
	}{
		"before it is asked for":      {"Off to the beach we go.", false},
		"while it is asked for again": {"Nice weather for a drive, isn't it?", false},
		"while it waits":              {"Hold tight, traffic looks awful tonight.", false},
		"while it is written":         {"Buckle up, my friend.", false},
		"ends by itself":              {"Nobody came, so goodbye.", true},
		"goes on":                     {"Nice weather for a drive, isn't it?", true},
	} {
		t.Run(name, func(t *testing.T) {
			r := &Ride{Key: n.Key, Driver: driver.ID, Name: n.Name, Passenger: "player", PassName: "you", State: "driving", DestName: "the beach", HasDest: true}
			callOff := locked(&rideMu, func() { r.State = "failed" })
			asked := 0
			withAI(t, func(w http.ResponseWriter, _ *http.Request) {
				asked++
				if name == "while it is written" || name == "while it is asked for again" && asked == 2 {
					callOff()
					time.Sleep(300 * time.Millisecond)
				}
				if asked == 2 {
					tc.line = "Seat belt, please."
				}
				if name == "while it is asked for again" && asked == 1 {
					http.Error(w, "overloaded", http.StatusInternalServerError)
					return
				}
				answerWith(w, tc.line)
			})
			updateConfig(func(c *Config) { c.AIOn, c.QuickBios, c.Roles["default"] = true, false, c.Roles["meta"] })
			withNPC(driver.ID, func(x *NPC) { x.History = nil })
			if name == "while it is asked for again" {
				addHistory(driver.ID, npcSnapshot(driver.ID).Name, tc.line)
			}
			turnMu.Lock()
			turnQ = nil
			turnMu.Unlock()
			if name == "before it is asked for" {
				callOff()
			}
			rideSay(r, "(You're driving there now. Say something.)", P1Directed)
			switch name {
			case "while it waits":
				callOff()
			case "ends by itself":
				runRide(r)
			}
			turnMu.Lock()
			q := turnQ
			turnMu.Unlock()
			for _, s := range q {
				s.run(&SpeechTurn{Mode: "directed", Merged: 1})
			}
			if name == "while it is asked for again" && asked < 2 {
				t.Error("the line was not asked for again")
			}
			if got := len(speechQ) > 0; got != tc.spoken {
				t.Errorf("spoken %v after %d requests, want %v", got, asked, tc.spoken)
			}
			for len(speechQ) > 0 {
				<-speechQ
			}
		})
	}
}
