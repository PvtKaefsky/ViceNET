package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

func canObservePerson(s *Snapshot, speaker, target Ped) bool {
	return s != nil && speaker.ID != "" && target.ID != "" && !target.Dead && (target.Los == nil || *target.Los) &&
		math.Abs(speaker.Z-target.Z) <= 3 && intOf(speaker) == intOf(target) &&
		seesSpot(speaker, target.X, target.Y, intOf(target))
}

func observedHangoutGuest(s *Snapshot, speaker, guest NPC) (Ped, bool) {
	if s == nil {
		return Ped{}, false
	}
	viewer, haveViewer := s.ped(firstNonEmpty(speaker.ID, entOf(speaker.Key)))
	p, present := s.ped(firstNonEmpty(guest.ID, entOf(guest.Key)))
	return p, haveViewer && present && canObservePerson(s, viewer, p)
}

var guestAppearanceClaim = regexp.MustCompile(`(?i)\b(wear(?:s|ing)?|dressed|outfit|looks? like|hair|eyes|skin|tall|short|blond(?:e)?|brunette|redhead|one in the|shirt|dress|jacket|skirt|pants|heels|boots|tattoos?|in (?:red|black|white|blue|green|pink|yellow|purple|orange|brown|gr[ae]y))\b`)
var guestArrivalClaim = regexp.MustCompile(`(?i)\b(parked|arrived|pulled up|walked in|just got here|already here|standing there|sitting there|inside now|at the table|right there|just texted|already textin(?:g)?|messaged me)\b`)
var guestSentence = regexp.MustCompile(`[^.!?\n]+[.!?]*`)

func groundedGuestSpeech(s *Snapshot, speaker NPC, guests []NPC, speech string) (string, bool) {
	if len(guests) == 0 {
		return speech, false
	}
	removed := false
	var keep []string
	for _, sentence := range guestSentence.FindAllString(speech, -1) {
		claim := guestAppearanceClaim.MatchString(sentence)
		place := guestArrivalClaim.MatchString(sentence)
		block := false
		for _, guest := range guests {
			if !nameInFold(sentence, guest.Name) && (guest.First == "" || !nameInFold(sentence, guest.First)) && !guestNamed(sentence, guest.Name, guest.First != "") {
				continue
			}
			_, visible := observedHangoutGuest(s, speaker, guest)
			if !visible && (claim || place) {
				block = true
				break
			}
			if visible && claim && !strings.ContainsFunc(sentence, isCyrillic) {
				// Use the current game's clothing pieces. A cached outfit from
				// a different encounter cannot establish what they're wearing.
				wornID := wornKey(guest.Key)
				wornMu.Lock()
				report := worn[wornID]
				wornMu.Unlock()
				observed := ""
				if time.Since(report.At) <= 15*time.Second {
					observed = strings.Join(report.Names, ", ")
				}
				if observed == "" || !topicCarried(observed, sentence) {
					block = true
					break
				}
			}
		}
		if block {
			removed = true
		} else {
			keep = append(keep, strings.TrimSpace(sentence))
		}
	}
	if !removed {
		return speech, false
	}
	if len(keep) == 0 {
		return npcTextLocal("I can't tell from here."), true
	}
	return strings.Join(keep, " "), true
}

func activeGuestSpeech(n NPC, speech string) string {
	if !guestAppearanceClaim.MatchString(speech) && !guestArrivalClaim.MatchString(speech) {
		return speech
	}
	var guests []NPC
	listed := map[string]bool{n.Key: true}
	if q, ok := activeHangoutOf(n.Key); ok && q.Hangout != nil {
		for _, key := range append([]string{q.Hangout.Organizer}, q.Hangout.Participants...) {
			if listed[key] {
				continue
			}
			if guest, ok := personaByKey(key); ok {
				guests = append(guests, guest)
				listed[key] = true
			}
		}
	}
	for _, person := range personasAll() {
		if person.Name == "" || listed[person.Key] || !nameInFold(speech, person.Name) && !guestNamed(speech, person.Name, false) {
			continue
		}
		guests = append(guests, person)
	}
	line, removed := groundedGuestSpeech(currentWorld(), n, guests, speech)
	if removed {
		docWrite("guardrail", fmt.Sprintf("%s: unsupported appearance or arrival claim removed", n.Name))
	}
	return line
}
