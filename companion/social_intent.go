package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"
)

type socialRequest struct {
	guests int
	detail string
	at     time.Time
}

var socialRequests = struct {
	sync.Mutex
	byHost map[string]socialRequest
}{byHost: map[string]socialRequest{}}

var friendRequest = regexp.MustCompile(`(?i)\b(introduce|meet|invite|bring|get|call|text|round up|hang (out )?with)\b`)
var groupFriends = regexp.MustCompile(`(?i)\b(friends|people|coworkers|workmates|crew|group|everyone|girls|guys|buddies|mates)\b`)
var oneFriend = regexp.MustCompile(`(?i)\b(friend|buddy|coworker|one of|someone|somebody|anyone)\b`)
var groupFollowup = regexp.MustCompile(`(?i)\b(ones|girls|guys|friends|people|crew|coworkers|any (of them|are fine)|whichever|drinks?|coffee|dinner|lunch|bar|somewhere|where|when)\b`)
var groupCount = regexp.MustCompile(`(?i)\b(two|three|four|five|[2-5]|a couple)\s+(of |more )?(your |the )?(friends|people|coworkers|girls|guys|buddies|mates|of them)\b`)
var singleCount = regexp.MustCompile(`(?i)\b(just one|only one|one of|a single)\b`)
var singleJoin = regexp.MustCompile(`(?i)\b(call|invite|bring|ask) (?:[[:alpha:]][[:alpha:]'-]* ){1,3}(?:over|to join us|to come over)\b`)
var plainGroupYes = regexp.MustCompile(`(?i)^\s*(yes|yeah|sure|okay|ok|absolutely)[.! ]*\s*$`)

func classifySocialRequest(line string) int {
	line = answGuests(line)
	if !friendRequest.MatchString(line) && !singleJoin.MatchString(line) {
		return 0
	}
	if count := groupCount.FindStringSubmatch(strings.ToLower(line)); len(count) > 0 {
		return map[string]int{"two": 2, "three": 3, "four": 4, "five": 5, "2": 2, "3": 3, "4": 4, "5": 5, "a couple": 2}[count[1]]
	}
	if groupFriends.MatchString(line) && !singleCount.MatchString(line) {
		return 2
	}
	if oneFriend.MatchString(line) || singleJoin.MatchString(line) {
		return 1
	}
	return 0
}

func agreedToGroup(words string) bool {
	return !hangoutSaysNo(words) && (hangoutYesRe.MatchString(words) || plainGroupYes.MatchString(words))
}

func socialRequestFor(key, words string) socialRequest {
	if key == "" || words == "" {
		return socialRequest{}
	}
	socialRequests.Lock()
	defer socialRequests.Unlock()
	now := time.Now()
	prior := socialRequests.byHost[key]
	if hangoutSaysNo(words) {
		delete(socialRequests.byHost, key)
		return socialRequest{}
	}
	if guests := classifySocialRequest(words); guests > 0 {
		for k, request := range socialRequests.byHost {
			if now.Sub(request.at) > 3*time.Minute {
				delete(socialRequests.byHost, k)
			}
		}
		next := socialRequest{guests: guests, detail: truncate(words, 120), at: now}
		socialRequests.byHost[key] = next
		return next
	}
	if prior.guests > 1 && now.Sub(prior.at) < 3*time.Minute && groupFollowup.MatchString(words) {
		prior.detail = truncate(words, 120)
		socialRequests.byHost[key] = prior
		return prior
	}
	return socialRequest{}
}

func (r socialRequest) prompt(n NPC) string {
	if r.guests == 1 {
		return "This is an immediate introduction to one friend. Use BringFriend if willing; no event or hangout is requested."
	}
	if r.guests > 1 {
		return fmt.Sprintf("The player asked to meet %d of your friends (%q). Pick only people unfamiliar to the player, even if the player hasn't learned the name of someone who already knows them. Ask a short clarifying question, or propose a group meetup: who, where and when, then use PlanHangout with activity, place and time. Wait for agreement. Don't call a single friend or claim anyone is coming yet. %s",
			r.guests, r.detail, socialStyle(n))
	}
	return ""
}

func socialStyle(n NPC) string {
	t := traitsOf(n)
	switch {
	case t["extroverted"] >= 30:
		return "You enjoy bringing people together and readily suggest a group when you know them."
	case t["extroverted"] <= -30:
		return "You prefer small, familiar groups and quiet venues. You can counteroffer if a crowd is uncomfortable."
	default:
		return "Let how well you know the player shape how much effort you volunteer."
	}
}

func introduceVenue(s *Snapshot) (Place, bool) {
	if s == nil {
		return Place{}, false
	}
	best := math.Inf(1)
	var selected Place
	for _, place := range places {
		if !placeUsable(place) || offLimitsAt(place.X, place.Y, place.Name) != "" {
			continue
		}
		switch place.Category {
		case "Parks & Recreation", "Parks", "Beaches", "Landmarks", "Recreation", "Nature", "Nature & Landmarks":
		default:
			continue
		}
		if d := math.Hypot(place.X-s.Player.X, place.Y-s.Player.Y); d < best {
			selected, best = place, d
		}
	}
	return selected, selected.Name != ""
}

func validateGroupMeetup(q *Quest, organizer NPC, plan *hangoutPlan) error {
	for _, o := range q.Objectives {
		if o.Type == "GoToLocation" || o.Type == "VisitLocation" {
			continue
		}
		if o.Type != "MeetGroup" || o.Optional {
			break
		}
		place := q.Locations[pStr(o, "locationKey")]
		if place != nil && strings.EqualFold(place.Place, plan.MeetingPlace) {
			guests := map[string]bool{}
			for _, id := range pStrs(o, "participantIds") {
				if guest, ok := apiPerson(id); ok && guest.Key != "" && guest.Key != organizer.Key {
					if playerHasMet(guest) {
						return fmt.Errorf("%s already has a connection with the player; replace them with an unfamiliar guest", guest.Name)
					}
					guests[guest.Key] = true
				}
			}
			if len(guests) >= plan.GuestCount {
				return nil
			}
		}
		break
	}
	return fmt.Errorf("start with a required MeetGroup for at least %d distinct invited friends at %s", plan.GuestCount, plan.MeetingPlace)
}

// A group proposal must be spoken or texted and agreed before guests are scheduled.
func routeSocialReply(s *Snapshot, n NPC, request socialRequest, speech, action string, params map[string]string) (string, string, map[string]string) {
	if request.guests < 2 {
		if request.guests == 1 && (strings.EqualFold(action, "PlanHangout") || strings.EqualFold(action, "CreateHangoutQuest")) {
			return "Which friend would you like me to call over?", "", nil
		}
		return speech, action, params
	}
	canPlan := hangoutOK(n)
	declined := npcRefuses(speech) || soundsLikeDecline(speech)
	if !canPlan || declined {
		switch strings.ToLower(action) {
		case "planhangout", "bringfriend", "createhangoutquest", "invitefriendtohangout", "meetplayer", "visitplayer", "groupmeet":
			if !canPlan && !declined {
				return "I don't think I'm up for organizing that right now.", "", nil
			}
			return speech, "", nil
		}
		return speech, action, params
	}
	if strings.EqualFold(action, "PlanHangout") && params["activity"] != "" && params["place"] != "" {
		activity := params["activity"]
		_, venues, _ := hangoutPlaces(n, &hangoutPlan{Activity: activity, Prefs: params["place"]})
		for _, venue := range venues {
			if strings.EqualFold(venue.Name, params["place"]) {
				params["time"] = firstNonEmpty(params["time"], "now")
				return speech, "PlanHangout", params
			}
		}
		if len(venues) > 0 {
			params["place"], params["time"] = venues[0].Name, firstNonEmpty(params["time"], "now")
			return fmt.Sprintf("How about %s with %d of my friends at %s, %s?", activity, request.guests, params["place"], params["time"]), "PlanHangout", params
		}
	}
	if (action == "" || strings.EqualFold(action, "NONE")) && strings.Contains(speech, "?") {
		return speech, "", nil
	}
	if venue, ok := introduceVenue(s); ok {
		return fmt.Sprintf("How about we meet %d of my friends at %s now? If that works for you, I'll ask them.", request.guests, venue.Name), "PlanHangout",
			map[string]string{"activity": "meet my friends", "place": venue.Name, "time": "now"}
	}
	return "We could get a few of them together. Where and when would you like to meet them?", "", nil
}
