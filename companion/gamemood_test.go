package main

import (
	"testing"
	"time"
)

func TestReadGameMood(t *testing.T) {
	s := &Snapshot{}
	s.Player.Aim, s.Player.Armed = "p1", true
	st := &gameMoodState{}
	if m, _ := readGameMood(s, Ped{ID: "p1", Human: true}, st, nil, nil); m != "threatened" {
		t.Fatal(m)
	}
	if m, _ := readGameMood(s, Ped{ID: "p2", Human: true, Wr: true}, st, nil, nil); m != "in pain" {
		t.Fatal(m)
	}
	if m, _ := readGameMood(s, Ped{ID: "p2", Human: true, Hitv: true}, st, nil, nil); m != "" {
		t.Fatal("a sticky hit-by-car flag alone isn't a new hit", m)
	}
	st.hitvAt = time.Now()
	if m, _ := readGameMood(s, Ped{ID: "p2", Human: true}, st, nil, nil); m != "shocked" {
		t.Fatal(m)
	}
	st = &gameMoodState{}
	if m, _ := readGameMood(s, Ped{ID: "p3", Human: true, X: 5}, st, [][2]float64{{0, 0}}, nil); m != "scared" {
		t.Fatal(m)
	}
	if gameMoodTone("nobody", "happy") != "happy" {
		t.Fatal()
	}
}

func TestReadStateMood(t *testing.T) {
	s := &Snapshot{}
	s.Player.Speed = 54 // unsafe even for a passenger who enjoys a fast ride
	st := &gameMoodState{}
	if m, _ := readGameMood(s, Ped{ID: "a", Human: true, Inpv: true}, st, nil, nil); m != "scared" {
		t.Fatal(m)
	}
	if m, _ := readGameMood(s, Ped{ID: "b", Human: true, Cow: true}, st, nil, nil); m != "terrified" {
		t.Fatal(m)
	}
	if m, _ := readGameMood(s, Ped{ID: "c", Human: true, Ph: true}, st, nil, nil); m != "distracted" || !quietMoods[m] {
		t.Fatal(m)
	}
	if m, _ := readGameMood(s, Ped{ID: "d", Human: true, Rel: 5}, st, nil, nil); m != "hostile" {
		t.Fatal(m)
	}
	for m := range quietMoods {
		if _, ok := gmoodTon[m]; ok {
			t.Fatal("quiet mood with a forced tone", m)
		}
	}
}
