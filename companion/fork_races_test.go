package main

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func Test_ENG_8_SettingsSentWhileSaved(t *testing.T) {
	engConfig(t)
	p := testPed("94", 2)
	g := withFakeGame(t, snap(p))
	updateConfig(func(c *Config) { c.VanillaMute = "talked" })
	var wg sync.WaitGroup
	for _, f := range []func(int){
		func(int) { sendGameSettings() },
		func(int) { sendMuteIDs() },
		func(int) { refreshModKeys() },
		func(int) { streetsSeen() },
		func(int) { emoteCheckDue() },
		func(i int) { updateConfig(func(c *Config) { c.KeyMenu = 60 + i; c.StreetLabels[fmt.Sprint(i)] = "x" }) },
	} {
		atOnce(&wg, func() {
			for i := range 20 {
				f(i)
			}
		})
	}
	wg.Wait()
	eventually(t, "the watched keys", 5*time.Second, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return slices.ContainsFunc(g.cmds, func(c string) bool { return strings.HasPrefix(c, "KEYS ") })
	})
}

func Test_EMOTE_CheckOnceIn20Seconds(t *testing.T) {
	setLast := func(at time.Time) { locked(&fixMu, func() { verifyAt = at })() }
	t.Cleanup(func() { setLast(time.Time{}) })
	setLast(time.Now().Add(-21 * time.Second))
	if !emoteCheckDue() || emoteCheckDue() {
		t.Error("want one check, then none for 20 seconds")
	}
}

func Test_EVT_6_CancelledRideStaysOver(t *testing.T) {
	engConfig(t)
	driver := testPed("95", 0)
	driver.Veh, driver.Drv, driver.Inpv = true, true, true
	observeNPCs(snap(driver))
	s := snap(driver)
	s.Player.Veh = true
	g := withFakeGame(t, s)
	n := npcSnapshot(driver.ID)
	r := &Ride{Key: n.Key, Driver: driver.ID, Name: n.Name, Passenger: "player", PassName: "you", State: "where_to", asked: true, lastHurry: time.Now()}
	locked := startTestRide(t, r)
	asked := func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		return slices.ContainsFunc(g.cmds, func(c string) bool { return strings.HasPrefix(c, "WPGET") })
	}
	eventually(t, "the driver looks for the marker", 5*time.Second, asked)
	g.mu.Lock()
	time.Sleep(1500 * time.Millisecond)
	locked(func() bool { r.State = "failed"; return true })
	g.marker = `{"active":true,"x":3000,"y":3000}`
	g.mu.Unlock()
	time.Sleep(500 * time.Millisecond)
	if !locked(func() bool { return r.State == "failed" }) {
		t.Errorf("the ride went on: %s to %s", r.State, r.DestName)
	}
}

func Test_EVT_6_DestinationChangedOnTheWay(t *testing.T) {
	engConfig(t)
	driver := testPed("96", 0)
	driver.Veh, driver.Drv, driver.Inpv = true, true, true
	observeNPCs(snap(driver))
	s := snap(driver)
	s.Player.Veh = true
	g := withFakeGame(t, s)
	n := npcSnapshot(driver.ID)
	r := &Ride{Key: n.Key, Driver: driver.ID, Name: n.Name, Passenger: "player", PassName: "you", State: "driving", DestName: "the beach", DX: 1000, HasDest: true, asked: true}
	locked := startTestRide(t, r)
	i := 0
	eventually(t, "the drive to a new destination", 8*time.Second, func() bool {
		i++
		locked(func() bool { r.DX, r.DestName, r.Own = float64(2000+i%2), "the pier", true; return true })
		g.mu.Lock()
		defer g.mu.Unlock()
		return slices.ContainsFunc(g.cmds, func(c string) bool { return strings.HasPrefix(c, "ACT drive_car "+driver.ID) })
	})
}
