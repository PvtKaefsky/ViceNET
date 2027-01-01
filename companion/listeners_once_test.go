package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// inOwnProcess runs the calling test alone in a new process: a line of the player's starts a reply in the background,
// which would go on into the tests after it. True in that process, where the test does its work.
func inOwnProcess(t *testing.T) bool {
	t.Helper()
	if os.Getenv("VICENET_TEST_ALONE") == t.Name() {
		return true
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), "VICENET_TEST_ALONE="+t.Name())
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Fatalf("%v\n%s", err, out)
	}
	return false
}

// sayToSeveral: the player says line to the first of two companions while the decisions model answers every "who
// else is it for" question with choice. Returns how often it was asked and the other companion's id.
func sayToSeveral(t *testing.T, tag, line, choice string) (int32, string) {
	t.Helper()
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "Who else is ") {
			asked.Add(1)
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"content":"{\"choice\": \"%s\", \"confidence\": 0.9}"}}]}`, choice)
	}))
	defer srv.Close()
	var oldRole Role
	var oldBase string
	var oldUse bool
	updateConfig(func(c *Config) {
		oldRole, oldUse = c.Roles["decisions"], c.UseDecisions
		c.UseDecisions = true
		c.Roles["decisions"] = Role{Provider: "lmstudio", Models: []ModelParam{{"local-model", 0}}}
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				oldBase = c.Providers[i].BaseURL
				c.Providers[i].BaseURL = srv.URL + "/v1"
			}
		}
	})
	defer updateConfig(func(c *Config) {
		c.Roles["decisions"], c.UseDecisions = oldRole, oldUse
		for i := range c.Providers {
			if c.Providers[i].ID == "lmstudio" {
				c.Providers[i].BaseURL = oldBase
			}
		}
	})
	a := Ped{ID: strings.Repeat(tag, 31) + "1", X: 2, Male: true, Human: true, HP: 200, Follower: true}
	b := Ped{ID: strings.Repeat(tag, 31) + "2", X: 3, Human: true, HP: 200, Follower: true}
	s := snap(a, b)
	old := currentWorld()
	setWorld(s)
	defer setWorld(old)
	observeNPCs(s)
	playerSays(a.ID, line, "test")
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end) && asked.Load() == 0; {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(700 * time.Millisecond) // a second question would come right after the first answer
	return asked.Load(), b.ID
}

func heardTimes(id, line string) (plain, overheard int) {
	for _, m := range npcSnapshot(id).History {
		if strings.Contains(fmt.Sprint(m), line) {
			if strings.Contains(fmt.Sprint(m), line+" (to ") {
				overheard++
			} else {
				plain++
			}
		}
	}
	return
}

// The player's line asked the decisions model twice who else it was for, and the two answers could disagree.
func TestMoreListenersAskedOnce(t *testing.T) {
	if !inOwnProcess(t) {
		return
	}
	line := "Come on you two, the van is ready"
	n, other := sayToSeveral(t, "c", line, "s1")
	if n != 1 {
		t.Fatalf("asked who else the line is for %d times, want 1", n)
	}
	if plain, over := heardTimes(other, line); plain != 1 || over != 0 {
		t.Fatalf("addressed too: heard %d times as said to them, %d overheard; want 1 and 0", plain, over)
	}
}

func TestMoreListenersNoneStillOverhear(t *testing.T) {
	if !inOwnProcess(t) {
		return
	}
	line := "Are you two always this loud"
	n, other := sayToSeveral(t, "d", line, "none")
	if n != 1 {
		t.Fatalf("asked who else the line is for %d times, want 1", n)
	}
	if plain, over := heardTimes(other, line); plain != 0 || over != 1 {
		t.Fatalf("only overheard: heard %d times as said to them, %d overheard; want 0 and 1", plain, over)
	}
}

func TestLineToOneAsksNobody(t *testing.T) {
	if !inOwnProcess(t) {
		return
	}
	line := "Nice day for a drive"
	if n, _ := sayToSeveral(t, "e", line, "s1"); n != 0 {
		t.Fatalf("a line to one person asked %d times who else it is for, want 0", n)
	}
}
