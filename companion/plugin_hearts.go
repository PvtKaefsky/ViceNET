package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Vice Hearts (1.22, after M.A.R.A.S. for SkyrimNet; rebuilt on ViceNet's own systems in 2.2.66, hearts_romance.go):
// romance, dating, marriage, affairs and couples for Vice City. This file is the plugin: its settings, the actions
// people take in conversation, what goes into a prompt (a short fact, only when there is one), and a check once a
// minute of the few romances there are.

// hrtState: all Vice Hearts keeps for itself (romance.json).
type hrtState struct {
	Version   int                 `json:"version"`
	Desire    map[string]float64  `json:"attraction,omitempty"`  // "a|b": how attracted a is to b, where flirting moved it
	Prefs     map[string]romPrefs `json:"preferences,omitempty"` // set by hand
	LastMatch time.Time           `json:"last_match,omitzero"`
	Log       []string            `json:"log,omitempty"`
}

var (
	hrtMu    sync.Mutex
	hrt      = hrtState{Desire: map[string]float64{}, Prefs: map[string]romPrefs{}}
	hrtChain string
	hrtDirty bool
)

func hrtFile() string    { return filepath.Join(chainDir(), "romance.json") }
func hrtOldFile() string { return filepath.Join(chainDir(), "plugin_hearts.json") }

// hrtLoad: this save chain's, with the old plugin's data moved over the first time (hrtMu held).
func hrtLoad() {
	if hrtChain == chainDir() {
		return
	}
	hrtChain = chainDir()
	hrt = hrtState{}
	if b, err := os.ReadFile(hrtFile()); err == nil {
		_ = json.Unmarshal(b, &hrt)
	}
	if hrt.Desire == nil {
		hrt.Desire = map[string]float64{}
	}
	if hrt.Prefs == nil {
		hrt.Prefs = map[string]romPrefs{}
	}
	if hrt.Version >= romVersion {
		return
	}
	if _, err := os.Stat(hrtOldFile()); err == nil {
		n, c, err := romMigrate(hrtOldFile())
		if err != nil { // nothing is marked done: tried again at the next start
			docWrite("hearts", "the old Vice Hearts data couldn't be moved over (it's untouched): "+err.Error())
			return
		}
		docWrite("hearts", fmt.Sprintf("%d relationships moved into ViceNet's bonds (%d where the bond on record was kept); a copy is in before_vicehearts_2.2.66", n, c))
		hrt.Version = romVersion
		hrtSave()
		_ = os.Rename(hrtOldFile(), hrtOldFile()+".moved")
		return
	}
	hrt.Version = romVersion
}

func hrtSave() {
	hrtDirty = false
	b, _ := json.MarshalIndent(hrt, "", " ")
	_ = os.MkdirAll(chainDir(), 0o755)
	if os.WriteFile(hrtFile()+".tmp", b, 0o644) == nil {
		_ = os.Rename(hrtFile()+".tmp", hrtFile())
	}
}

func hrtName(key string) string {
	if key == "player" {
		return playerName()
	}
	if n, ok := personaByKey(key); ok {
		return n.Name
	}
	return key
}

func hrtLogLine(s string) { // hrtMu held
	hrt.Log = append(hrt.Log, time.Now().Format("Jan 2 15:04")+"  "+s)
	if len(hrt.Log) > 40 {
		hrt.Log = hrt.Log[len(hrt.Log)-40:]
	}
	hrtDirty = true
}

func hrtNote(s string) {
	hrtMu.Lock()
	hrtLoad()
	hrtLogLine(s)
	hrtSave()
	hrtMu.Unlock()
	publish("action", "Vice Hearts", s, nil)
}

func init() {
	registerPlugin(&Plugin{
		ID: "hearts", Name: "Vice Hearts", Inspired: "M.A.R.A.S.",
		Description: "Romance with anyone, and between the people of Vice City: flirting, dating, a committed relationship, engagement, marriage, separation and breaking up. It works on ViceNet's own relationships, bonds, homes, gifts and hangouts: how someone feels about you is how they see you anyway, a date is a hangout, moving in is a shared home. Nobody is exclusive until you both agree to it, jealousy needs something they really saw or were told, and nothing ever advances by itself.",
		Settings: []PluginSetting{
			{Key: "player_romance", Label: "Romance with the player", Type: "bool", Default: true},
			{Key: "orientation", Label: "People have an orientation", Help: "Everyone has their own (never guessed from how they look; set it on their World tab). Off: anyone can be into anyone.", Type: "bool", Default: true},
			{Key: "npc_couples", Label: "Some pairs the game puts together are couples", Type: "bool", Default: true},
			{Key: "matchmaking", Label: "People who know each other can get together, and couples move on or split", Type: "bool", Default: true},
			{Key: "match_min", Label: "Look at that every (real minutes)", Type: "number", Default: 90.0, Min: 10, Max: 600, Step: 5},
			{Key: "affairs", Label: "Affairs and getting caught", Help: "Only where two people agreed to be exclusive, and only for what someone saw or was told.", Type: "bool", Default: true},
			{Key: "decay", Label: "A partner you neglect likes you less", Help: "2 affinity a game day once you've had no contact for the hours below.", Type: "bool", Default: true},
			{Key: "decay_h", Label: "Neglected after this many real hours without contact", Type: "number", Default: 8.0, Min: 1, Max: 72, Step: 1},
			{Key: "ultimatum_days", Label: "A partner who can't stand it any more leaves after (game days)", Type: "number", Default: 3.0, Min: 1, Max: 14, Step: 1},
			{Key: "settlements", Label: "Divorce settlements", Help: "A divorced spouse asks for a share; with Enterprises, Debts, Extortion on it's a debt they collect.", Type: "bool", Default: true},
			{Key: "banter", Label: "Couples near you talk to each other (Game Master)", Type: "bool", Default: true},
		},
		Actions: hrtActions, Tick: hrtTick, Context: hrtContext, Status: hrtStatus,
		Command: func(p *Plugin, cmd string, args map[string]string) (any, error) {
			switch cmd {
			case "match_now":
				hrtMu.Lock()
				hrtLoad()
				hrt.LastMatch, hrtNext = time.Time{}, time.Time{}
				hrtMu.Unlock()
				return "looked at in a moment", nil
			case "reset":
				n := 0
				for _, p := range romList("") {
					removeRomance(p.A, p.B)
					n++
				}
				return fmt.Sprintf("%d romances removed (family and other bonds stay)", n), nil
			}
			return nil, fmt.Errorf("unknown command %q", cmd)
		},
	})
}

func removeRomance(a, b string) {
	bondMu.Lock()
	defer bondMu.Unlock()
	bondLoadLocked()
	var keep []*Bond
	for _, x := range bondData.Bonds {
		if isRomBond(x) && ((x.A == a && x.B == b) || (x.A == b && x.B == a)) {
			continue
		}
		keep = append(keep, x)
	}
	bondData.Bonds = keep
	bondSaveLocked()
}

// ---- actions (said in conversation; the speaker is the NPC). ViceNet's action retrieval offers the few that fit
// what's being said; these say who could take them at all.

func hrtActions() []*ActionDef {
	pl := pluginByID("hearts")
	with := func(n NPC) romPair { p, _ := romGet(n.Key, "player"); return p }
	stage := func(n NPC) string { return romWith(n.Key, "player") }
	open := func(n NPC) bool { return pl.on("player_romance") && romFits(n.Key, "player") == nil }
	near := func(pd Ped, s *Snapshot) bool { return s != nil && s.distToPlayer(pd) < 25 && !sitInDanger(pd.ID) }
	in := func(st string, l ...string) bool { return indexOf(l, st) >= 0 }
	do := func(n NPC, prm map[string]string, to, why string) string {
		if _, err := romSet(n.Key, "player", to, why); err != nil {
			if prm != nil {
				prm["_failed"] = err.Error()
			}
			return ""
		}
		return "" // (2.3.6) no full-screen message for it
	}
	end := func(n NPC, prm map[string]string, how string) string {
		if _, err := romEnd(n.Key, "player", how); err != nil {
			prm["_failed"] = err.Error()
			return ""
		}
		return ""
	}
	// they ask, out loud (their line); (2.3.6) the player answers the same way: their next line to them, yes or no
	// (no panel on the screen)
	ask := func(n NPC, title, question, yes, no string, agreed func()) string {
		heartsAskOpen(n, question, no, agreed)
		return ""
	}
	return []*ActionDef{
		{Name: "ExpressRomanticInterest", Category: "Romance", Description: "Flirt back or let the player know you're into them, and mean it (nothing is agreed by it).",
			Effect: "your interest in them grows a little", When: "they flirt with you or you really like them", // (Flirt and ExpressRomanticInterest in one)
			eligible: func(pd Ped, n NPC, s *Snapshot) bool { return open(n) && near(pd, s) && in(stage(n), "", "former") },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				romFlirted(n.Key)
				return ""
			}},
		{Name: "AskForDate", Category: "Romance", Params: `{"activity": "coffee, dinner, the beach at sunset, a movie, shopping, a night out...", "time": "a game time, or empty for now"}`,
			Description: "Ask the player out on a date, or say yes and pick what you'll do when they ask you out: a real outing, just the two of you.",
			Effect:      "the date is planned as a hangout", When: "you're together, or you're into each other", // a hangout like any other: ViceNet's planner, steps, rewards
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				_, busy := activeHangoutOf(n.Key)
				return open(n) && near(pd, s) && !busy && !pd.Combat && hangoutOK(n) && (with(n).Active() || romInterested(n.Key, "player"))
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string { return romPlanDate(n, prm) }},
		{Name: "AgreeToHookUp", Category: "Romance", Description: "Agree to (or suggest) a casual, no-strings thing with the player: lovers, not a couple.",
			Effect: "you become casual lovers", When: "you're into the player and neither wants more",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool { return open(n) && near(pd, s) && in(stage(n), "", "former") },
			run:      func(s *Snapshot, n NPC, prm map[string]string) string { return do(n, prm, "casual", "agreed") }},
		{Name: "AgreeToDate", Category: "Romance", Description: "Say yes to seeing each other: from now on you two are dating (not yet a couple, nothing exclusive).",
			Effect: "you start dating the player", When: "they ask you out and you want to",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				return open(n) && near(pd, s) && in(stage(n), "", "former", "casual")
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string { return do(n, prm, "dating", "agreed") }},
		{Name: "AskPlayerOut", Category: "Romance", Description: "Ask the player to be your boyfriend or girlfriend: a real relationship (they answer yes or no).",
			Effect: "the player gets the question", When: "you're dating or lovers and you want more",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				return open(n) && near(pd, s) && in(stage(n), "casual", "dating")
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				return ask(n, "", n.Name+" wants to be together for real.", "you're a couple now", "they don't want a relationship with you", func() { do(n, nil, "committed", n.Name+" asked") })
			}},
		{Name: "AgreeToRelationship", Category: "Romance", Description: "Say yes when the player asks you to be together for real (their girlfriend or boyfriend).",
			Effect: "you're a couple", When: "they ask you for a relationship and you want it",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				return open(n) && near(pd, s) && in(stage(n), "casual", "dating")
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string { return do(n, prm, "committed", "agreed") }},
		{Name: "AgreeToExclusivity", Category: "Romance", Description: "You and the player just agreed to see only each other.",
			Effect: "you're exclusive: seeing someone else is cheating now", When: "you've both said it",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				p := with(n)
				return p.Active() && near(pd, s) && !p.R.Exclusive
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				romAgree(n.Key, "player", true, false)
				uiToast("Exclusive with " + n.Name)
				return ""
			}},
		{Name: "OpenRelationship", Category: "Romance", Description: "You and the player just agreed to an open relationship: you can both see other people.",
			Effect: "seeing others isn't cheating", When: "you've both said it",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				p := with(n)
				return p.Active() && near(pd, s) && !p.R.Open && romPrefsOf(n).Exclusivity != "exclusive"
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				romAgree(n.Key, "player", false, true)
				uiToast("Open relationship with " + n.Name)
				return ""
			}},
		{Name: "DiscussRelationship", Category: "Romance", Params: `{"settled": "yes if it's really cleared up between you, no if you only talked about it"}`,
			Description: "You and the player have talked about what's between you (a missed date, a fight, trust): it's been said, you don't need to bring it up again.",
			Effect:      "the matter is talked through", When: "something is between you and you've just talked about it",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool { p := with(n); return p.R.Concern != "" && !p.R.Discussed },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				romTalked(n.Key, "player", strings.HasPrefix(strings.ToLower(prm["settled"]), "y"))
				return ""
			}},
		{Name: "ProposeToPlayer", Category: "Romance", Description: "Propose marriage to the player (they answer).",
			Effect: "the player gets the proposal", When: "you're a couple and you want to marry them",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				if !open(n) || !near(pd, s) || stage(n) != "committed" {
					return false
				}
				o, _ := romOdds(n, "engaged")
				return o >= 0.5
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				return ask(n, "", n.Name+" is proposing to you.", "you're engaged", "they won't marry you", func() { do(n, nil, "engaged", n.Name+" proposed") })
			}},
		{Name: "AcceptProposal", Category: "Romance", Description: "Say yes when the player proposes marriage.",
			Effect: "you're engaged", When: "they propose and you want to",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				return open(n) && near(pd, s) && in(stage(n), "dating", "committed")
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string { return do(n, prm, "engaged", "said yes") }},
		{Name: "DeclineProposal", Category: "Romance", Description: "Say no when the player proposes marriage (you stay as you are).",
			Effect: "you're not engaged", When: "they propose and you don't want to",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				return near(pd, s) && in(stage(n), "casual", "dating", "committed")
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				addMemory(n.Key, playerName()+" asked you to marry them and you said no.")
				hrtNote(n.Name + " said no to the proposal")
				return ""
			}},
		{Name: "Marry", Category: "Romance", Description: "Get married to the player, here and now (you're engaged, and you both want it).",
			Effect: "you're married", When: "engaged for a game day or more",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				p := with(n)
				t, ok := gameNowT()
				return open(n) && near(pd, s) && p.Stage() == "engaged" && ok && !p.R.StageGame.IsZero() && t.Sub(p.R.StageGame) >= 24*time.Hour
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string { return do(n, prm, "married", "the wedding") }},
		{Name: "SuggestMovingIn", Category: "Romance", Params: `{"where": "mine (your place) or player's (theirs)"}`, Description: "Ask the player to live with you, or say yes when they ask you: from now on you share a home.",
			Effect: "you live together at that home; nobody comes to own anything", When: "you're a couple and you want to live together",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				h := householdOf(n.Key)
				return near(pd, s) && in(stage(n), "committed", "engaged", "married") && (h == nil || indexOf(h.Members, "player") < 0)
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				move := func() {
					where, err := romMoveIn(npcSnapshot(n.ID), prm["where"])
					if err != nil {
						noticeInfo("", "Vice Hearts", err.Error())
						return
					}
					addMemory(n.Key, "You and "+playerName()+" live together now, at "+where+".")
					hrtNote(n.Name + " and " + playerName() + " live together at " + where)
					uiToast("You live with " + n.Name + " now")
				}
				if t, at := lastPlayerLineTo(n.ID); time.Since(at) < 2*time.Minute && romMoveRe.MatchString(t) { // the player's own idea
					move()
					return ""
				}
				return ask(n, "", n.Name+" wants the two of you to live together.", "you're moving in together", "they don't want to live together", move)
			}},
		{Name: "BreakUp", Category: "Romance", Description: "End it with the player: you two are not together any more.",
			Effect: "you split up", When: "you want out",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				return in(stage(n), "casual", "dating", "committed", "separated") && with(n).Kind != "spouse"
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string { return end(n, prm, "broke up") }},
		{Name: "CallOffEngagement", Category: "Romance", Description: "Call off your engagement to the player.",
			Effect: "the engagement is off and you're not together", When: "engaged to the player",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool { return stage(n) == "engaged" },
			run:      func(s *Snapshot, n NPC, prm map[string]string) string { return end(n, prm, "engagement called off") }},
		{Name: "TakeABreak", Category: "Romance", Description: "Separate from the player for now: not together, not over either.",
			Effect: "you're separated", When: "you're together and need distance",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool { return in(stage(n), "committed", "engaged", "married") },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				if _, err := romSet(n.Key, "player", "separated", "took a break"); err != nil {
					prm["_failed"] = err.Error()
					return ""
				}
				return ""
			}},
		{Name: "GetBackTogether", Category: "Romance", Description: "Make up with the player after a separation or a breakup: you're together again, as you were.",
			Effect: "you're together again", When: "you were together, you've talked, and you both want it",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				p := with(n)
				return open(n) && near(pd, s) && (p.Stage() == "separated" || (p.Stage() == "former" && p.R.Ended != "died"))
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				p := with(n)
				to := "committed"
				if p.Stage() == "separated" {
					to = firstNonEmpty(p.R.Was, "committed")
				} else if p.R.Was == "casual" {
					to = "dating"
				}
				return do(n, prm, to, "made up")
			}},
		{Name: "Divorce", Category: "Romance", Description: "Divorce the player.", Effect: "you're divorced (and you may want a settlement)", When: "married to the player",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				return in(stage(n), "married", "separated") && with(n).Kind == "spouse"
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				end(n, prm, "divorced")
				if prm["_failed"] == "" {
					hrtSettle(n)
				}
				return ""
			}},
		{Name: "ConfessAffair", Category: "Romance", Description: "Confess to your partner that you've been seeing someone behind their back.", Effect: "your partner learns about it", When: "you're having a secret affair",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool { return pl.on("affairs") && hrtHasSecret(n.Key) },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				romTell(n.Key, "", "were told")
				return ""
			}},
		{Name: "ExposeAffair", Category: "Romance", Description: "Tell someone that their partner is cheating on them, when you know it for a fact.", Effect: "the secret's out", When: "you know about someone's affair",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool { return pl.on("affairs") && near(pd, s) && hrtKnowsSecret(n.Key) },
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				romTell("", n.Key, "were told")
				return ""
			}},
		{Name: "ForgiveAffair", Category: "Romance", Description: "Forgive your partner (the player) for seeing someone else, and stay together.", Effect: "you stay together, hurt", When: "you found out the player cheated on you",
			eligible: func(pd Ped, n NPC, s *Snapshot) bool {
				p := with(n)
				return p.Active() && p.R.ConcernOf == n.Key && strings.HasPrefix(p.R.Concern, "found out ") && !p.R.Discussed
			},
			run: func(s *Snapshot, n NPC, prm map[string]string) string {
				romTalked(n.Key, "player", true)
				addMemory(n.Key, "You forgave "+playerName()+" for cheating on you. You haven't forgotten.")
				return ""
			}},
	}
}

var romMoveRe = regexp.MustCompile(`(?i)\b(move in|moving in|live (with|together)|living together|come live|share a (place|home|house|apartment))\b`)

// romAgree: exclusive, or open: only ever by both agreeing (an action after they've said it, the dashboard).
func romAgree(a, b string, exclusive, open bool) {
	romPut(a, b, func(_ *string, r *Romance) { r.Exclusive, r.Open = exclusive, open })
	hrtNote(hrtName(a) + " and " + hrtName(b) + ": " + map[bool]string{true: "exclusive", false: map[bool]string{true: "an open relationship", false: "nothing agreed"}[open]}[exclusive])
}

// romTalked: what was between them has been said. settled: and cleared up.
func romTalked(a, b string, settled bool) {
	romPut(a, b, func(_ *string, r *Romance) {
		r.Discussed = true
		if settled {
			r.Concern, r.ConcernOf, r.FedUpGame = "", "", time.Time{}
		}
	})
}

func hrtHasSecret(key string) bool {
	for _, p := range romPartners(key) {
		if p.R.Secret {
			return true
		}
	}
	return false
}

// hrtKnowsSecret: someone who isn't in it knows about an affair.
func hrtKnowsSecret(key string) bool {
	for _, p := range romPartners("") {
		if p.R.Secret && !p.has(key) && hrtIn(p.R.KnownBy, key) {
			return true
		}
	}
	return false
}

// hrtSettle: a divorced spouse wants a share (a debt when that plugin is on, else a demand they remember).
func hrtSettle(n NPC) {
	if !pluginByID("hearts").on("settlements") || hrtClass(n) >= 3 { // well off: doesn't need your money
		return
	}
	amt := 500 + rand.Intn(10)*250
	romPut(n.Key, "player", func(_ *string, r *Romance) { r.Settle = amt })
	if pluginEnabled("sever") {
		svMu.Lock()
		svLoad()
		svAdd(n, "player", amt, "divorce settlement")
		svMu.Unlock()
	}
	addMemory(n.Key, fmt.Sprintf("You want $%d from %s as your divorce settlement.", amt, playerName()))
}

// ---- once a minute: the few romances there are

var hrtNext time.Time

func hrtTick(pl *Plugin) {
	if time.Now().Before(hrtNext) {
		return
	}
	hrtNext = time.Now().Add(time.Minute)
	s := currentWorld()
	if s == nil {
		return
	}
	hrtMu.Lock()
	hrtLoad()
	last := hrt.LastMatch
	hrtMu.Unlock()
	all := romPartners("")
	g, gok := gameNowT()
	for _, p := range all {
		if p.has("player") {
			romCheckUp(pl, p, g, gok)
		}
	}
	if pl.on("npc_couples") {
		for _, pr := range s.Buddies {
			hrtCouple(npcSnapshot(pr[0]), npcSnapshot(pr[1]))
		}
	}
	if pl.on("matchmaking") && time.Since(last) > time.Duration(pl.num("match_min")*float64(time.Minute)) {
		hrtMu.Lock()
		hrt.LastMatch = time.Now()
		hrtSave()
		hrtMu.Unlock()
		hrtMatch(g, gok)
	}
	if pl.on("banter") && rand.Intn(2) == 0 {
		hrtBanter(s, all)
	}
	hrtMu.Lock()
	if hrtDirty {
		hrtSave()
	}
	hrtMu.Unlock()
}

// romCheckUp: a partner of the player's: neglected (once a game day), or done with it.
func romCheckUp(pl *Plugin, p romPair, g time.Time, gok bool) {
	key := p.Other("player")
	n, ok := personaByKey(key)
	if !ok || n.Deceased || !gok || p.Stage() == "casual" {
		return
	}
	r := getRelation(key, "player")
	if pl.on("decay") && !n.Following && !n.Guard && !r.Last.IsZero() && time.Since(r.Last) > time.Duration(pl.num("decay_h")*float64(time.Hour)) {
		last := r.Last
		if _, fresh := applyRel(key, "neglect:"+key+":"+g.Format("2006-01-02"), "partner_neglect", "penalty", "you've hardly seen or talked to them lately", nil, RewardCtx{}); fresh {
			relMu.Lock() // being neglected isn't contact
			pk, _, _ := pairKey(key, "player")
			if x := rels[pk]; x != nil {
				x.Last = last
			}
			relMu.Unlock()
		}
	}
	switch {
	case r.Affinity <= -10 && p.R.FedUpGame.IsZero():
		romPut(key, "player", func(_ *string, x *Romance) {
			x.FedUpGame = g
			if x.Concern == "" {
				x.Concern, x.ConcernOf, x.ConcernAt, x.Discussed = "fed up with how things are between you", key, time.Now(), false
			}
		})
		addMemory(key, "You're fed up with "+playerName()+". If nothing changes in a few days, you're done.")
	case r.Affinity > 0 && !p.R.FedUpGame.IsZero():
		romPut(key, "player", func(_ *string, x *Romance) { x.FedUpGame = time.Time{} })
	case !p.R.FedUpGame.IsZero() && g.Sub(p.R.FedUpGame) > time.Duration(pl.num("ultimatum_days")*24)*time.Hour:
		if q, err := romEnd(key, "player", ""); err == nil {
			if q.R.Ended == "divorced" {
				go hrtSettle(n)
			}
		}
	}
}

// hrtBanter: a couple standing together near the player has a moment (an ordinary Game Master exchange).
func hrtBanter(s *Snapshot, all []romPair) {
	for _, p := range all {
		if p.has("player") {
			continue
		}
		pa, oka := s.ped(entOf(p.A))
		pb, okb := s.ped(entOf(p.B))
		if oka && okb && s.distToPlayer(pa) < 30 && math.Hypot(pa.X-pb.X, pa.Y-pb.Y) < 8 && !sitInDanger(pa.ID) {
			topic := fmt.Sprintf("They're %s; a couple's talk: plans, a small fight, flirting, money, whatever fits them", romWords[p.Stage()])
			if p.R.Secret {
				topic = "They're having a secret affair; they talk low so nobody finds out"
			}
			go triggerGameMasterTopic(topic, pa.ID, pb.ID)
			return
		}
	}
}

// hrtIsCouple: whether two people the game put side by side are a couple: about a third are, and it's always the same
// answer for the same two (nothing is kept for the others).
func hrtIsCouple(a, b NPC) (stage string, ok bool) {
	if a.Key == "" || b.Key == "" || romFits(a.Key, b.Key) != nil {
		return "", false
	}
	x, y := romKey(firstNonEmpty(a.UUID, a.Key), firstNonEmpty(b.UUID, b.Key))
	h := hashStr("couple|" + x + "|" + y)
	aa, ab := ageOf(a), ageOf(b)
	if h%100 >= 33 || math.Abs(float64(aa-ab)) > 15 {
		return "", false
	}
	young := aa < 27 || ab < 27
	switch r := h >> 8 % 100; {
	case !young && r < 35:
		return "married", true
	case !young && r < 45:
		return "engaged", true
	case r < 65:
		return "committed", true
	case r < 85:
		return "dating", true
	}
	return "casual", true
}

// hrtCouple: a couple the game made, on record once ViceNet keeps both of them.
func hrtCouple(a, b NPC) {
	if a.VNID == "" || b.VNID == "" {
		return
	}
	if _, has := romGet(a.Key, b.Key); has || len(romPartners(a.Key)) > 0 || len(romPartners(b.Key)) > 0 {
		return
	}
	st, ok := hrtIsCouple(a, b)
	if !ok {
		return
	}
	h := int(hashStr("met|" + a.Key + b.Key))
	young := ageOf(a) < 27 || ageOf(b) < 27
	romPut(a.Key, b.Key, func(kind *string, r *Romance) {
		*kind = map[string]string{"married": "spouse", "casual": "other"}[st]
		if *kind == "" {
			*kind = "partner"
		}
		if st != "married" {
			r.Stage = st
		}
		r.StartedAt = time.Now()
		r.HowMet, r.Together = hrtHowMet(h, young), hrtTogether(h, st, young)
		r.Exclusive = st != "casual" && st != "dating" && romPrefsOf(a).Exclusivity != "open" && romPrefsOf(b).Exclusivity != "open"
	})
	if getRelation(a.Key, b.Key).Familiarity < 10 {
		bumpRelation(a.Key, b.Key, 12, 35, "a couple")
	}
}

// romNearby: who someone is with right now, when the two are a couple the game made that ViceNet doesn't keep.
func romNearby(n NPC) (NPC, string) {
	s := currentWorld()
	if s == nil || n.ID == "" {
		return NPC{}, ""
	}
	for _, pr := range s.Buddies {
		for i := range pr {
			if pr[i] == n.ID {
				if o := npcSnapshot(pr[1-i]); o.Key != "" {
					if st, ok := hrtIsCouple(n, o); ok {
						return o, st
					}
				}
			}
		}
	}
	return NPC{}, ""
}

// hrtMatch: a few people and the ones they already know: something may start between two who like each other. And
// couples on record may take the next step or split. Dice weighted by how they get on; never the whole city.
func hrtMatch(g time.Time, gok bool) {
	ps := personas()
	rand.Shuffle(len(ps), func(i, j int) { ps[i], ps[j] = ps[j], ps[i] })
	looked := 0
	for _, a := range ps {
		if looked >= 5 {
			break
		}
		if !romAdult(a) || len(romPartners(a.Key)) > 0 {
			continue
		}
		looked++
		started := false
		for i, rel := range relationsOf(a.Key, float64(C().AcquaintanceAt)) { // their own circle, closest first
			b, _ := rel["with"].(string)
			if i >= 8 || started {
				break
			}
			if b == "" || b == "player" || len(romPartners(b)) > 0 || romFits(a.Key, b) != nil {
				continue
			}
			if _, was := romGet(a.Key, b); was {
				continue
			}
			o, _ := personaByKey(b)
			r := getRelation(a.Key, b)
			fit := r.Affinity/150 + (romInterest(a.Key, b)+romInterest(b, a.Key)-60)/400
			if math.Abs(float64(ageOf(a)-ageOf(o))) > 12 {
				fit -= 0.2
			}
			if math.Abs(float64(hrtClass(a)-hrtClass(o))) >= 2 {
				fit -= 0.1
			}
			if r.Affinity >= 20 && rand.Float64() < fit*0.4 {
				st := "dating"
				if romPrefsOf(a).Seeks == "casual" && romPrefsOf(o).Seeks != "committed" {
					st = "casual"
				}
				_, err := romSet(a.Key, b, st, "they know each other")
				started = err == nil
			}
		}
		if started {
			break
		}
	}
	if !gok {
		return
	}
	for _, p := range romPartners("") {
		if p.has("player") {
			continue
		}
		aff := getRelation(p.A, p.B).Affinity
		age := 0.0
		if !p.R.StageGame.IsZero() {
			age = g.Sub(p.R.StageGame).Hours() / 24
		}
		na, oka := personaByKey(p.A)
		nb, okb := personaByKey(p.B)
		if !oka || !okb {
			continue
		}
		serious := romPrefsOf(na).Seeks != "casual" && romPrefsOf(nb).Seeks != "casual"
		switch st := p.Stage(); {
		case aff < -5 && rand.Float64() < 0.25:
			_, _ = romEnd(p.A, p.B, "")
		case st == "dating" && age > 3 && aff >= 20 && serious && rand.Float64() < 0.3:
			if _, err := romSet(p.A, p.B, "committed", "agreed"); err == nil && romPrefsOf(na).Exclusivity != "open" && romPrefsOf(nb).Exclusivity != "open" {
				romAgree(p.A, p.B, true, false)
			}
		case st == "committed" && age > 7 && aff >= 40 && serious && rand.Float64() < 0.12:
			_, _ = romSet(p.A, p.B, "engaged", "said yes")
		case st == "engaged" && age > 5 && aff >= 40 && rand.Float64() < 0.3:
			_, _ = romSet(p.A, p.B, "married", "the wedding")
		}
	}
}

// ---- the prompt: a short fact from their own side, and only when there is one

var romTalkRe = regexp.MustCompile(`(?i)\b(date|dating|girlfriend|boyfriend|wife|husband|marry|marriage|married|engaged|propos\w+|wedding|love|kiss|single|seeing (anyone|someone|other people)|together|us two|break(ing)? up|broke up|divorc\w+|cheat\w*|affair|exclusive|move in|live with|sexy|beautiful|gorgeous|handsome|cute|flirt\w*|relationship|go out|partner|jealous|miss(ed)? (me|you))\b`)

func hrtContext(pl *Plugin, id string) []string {
	n := npcSnapshot(id)
	if n.Key == "" {
		return nil
	}
	said, at := lastPlayerLineTo(id)
	about := time.Since(at) < 90*time.Second && romTalkRe.MatchString(said)
	danger := sitInDanger(id)
	var out []string
	pn := playerName()
	hasPlayer := false
	for _, p := range romList(n.Key) {
		o := p.Other(n.Key)
		if o == "player" {
			hasPlayer = p.Active() || p.Stage() == "separated"
			if !hasPlayer {
				if about || p.R.Settle > 0 {
					l := pn + ": your " + romLabel(p, "player")
					if p.R.Settle > 0 {
						l += fmt.Sprintf("; you want a $%s settlement", commas(p.R.Settle))
					}
					out = append(out, l+".")
				}
				continue
			}
			out = append(out, romFact(p, n.Key, pn, danger))
			continue
		}
		if danger || !p.Active() {
			continue
		}
		// their own partner's name is in "Your people" already: here only what that doesn't say
		var x []string
		if p.R.Secret {
			x = append(x, "a secret affair: keep it quiet")
		} else if p.R.Exclusive && about {
			x = append(x, "exclusive")
		} else if p.R.Open && about {
			x = append(x, "open relationship")
		}
		if p.R.Concern != "" && p.R.ConcernOf == n.Key && !p.R.Discussed {
			x = append(x, "you "+p.R.Concern)
		}
		if about && p.R.HowMet != "" {
			x = append(x, "you "+p.R.HowMet)
		}
		if len(x) > 0 {
			out = append(out, hrtName(o)+": your "+romLabel(p, o)+"; "+strings.Join(x, "; ")+".")
		}
	}
	if danger {
		return out // the danger comes first
	}
	if o, st := romNearby(n); st != "" && len(romPartners(n.Key)) == 0 {
		out = append(out, "The one you're with is your "+romLabel(romPair{Kind: map[string]string{"married": "spouse", "casual": "other"}[st], R: Romance{Stage: st}, A: n.Key, B: o.Key}, o.Key)+".")
	}
	if !hasPlayer && pl.on("player_romance") {
		if about && romCan(n.Key, "player") == nil {
			if err := romFits(n.Key, "player"); err != nil {
				out = append(out, pn+" isn't your type (you're not into "+map[bool]string{true: "men", false: "women"}[playerMale()]+"): say so kindly or your own way.")
			} else {
				o, why := romOdds(n, "dating")
				lean := map[bool]string{true: "you'd likely say yes", false: "you'd likely say not yet, and could say what it would take"}[o >= 0.5]
				out = append(out, "If "+pn+" asks you out "+lean+map[bool]string{true: " (" + strings.Join(why, ", ") + ")", false: ""}[len(why) > 0]+".")
			}
		} else if romInterested(n.Key, "player") {
			out = append(out, "Interested in "+pn+"; relationship not established.")
		}
	} else if hasPlayer && about {
		if p, _ := romGet(n.Key, "player"); p.Stage() == "committed" || p.Stage() == "dating" {
			o, _ := romOdds(n, "engaged")
			out = append(out, "If "+pn+" proposed you'd "+map[bool]string{true: "say yes", false: "say it's too soon"}[o >= 0.5]+".")
		}
	}
	if about { // what they know about others, when it's the subject
		for _, p := range romPartners("") {
			if p.R.Secret && !p.has(n.Key) && hrtIn(p.R.KnownBy, n.Key) {
				out = append(out, "You know: "+hrtName(p.A)+" and "+hrtName(p.B)+" are having an affair.")
				break
			}
		}
		if !hasPlayer && getRelation(n.Key, "player").Familiarity > 0 {
			for _, p := range romPartners("player") {
				if !p.R.Secret && p.Stage() != "casual" {
					out = append(out, pn+" is with "+hrtName(p.Other("player"))+" ("+romWords[p.Stage()]+").")
					break
				}
			}
		}
	}
	return out
}

// romFact: "Jason: your boyfriend; exclusive. You're upset: they stood you up."
func romFact(p romPair, me, pn string, danger bool) string {
	l := pn + ": your " + romLabel(p, "player")
	switch {
	case p.R.Secret:
		l += "; a secret affair"
	case p.R.Exclusive:
		l += "; exclusive"
	case p.R.Open:
		l += "; open relationship"
	}
	if p.Stage() == "engaged" {
		l += "; wedding not yet held"
	}
	if h := householdOf(me); h != nil && indexOf(h.Members, "player") >= 0 {
		l += "; you live together"
	}
	if !danger && p.R.Concern != "" && p.R.ConcernOf == me && !p.R.Discussed {
		l += ". You " + p.R.Concern
	}
	if !danger && !p.R.FedUpGame.IsZero() {
		l += ". You're close to leaving"
	}
	return l + "."
}

func hrtStatus(pl *Plugin) map[string]any {
	yours, couples := []map[string]any{}, []map[string]any{}
	for _, p := range romList("") {
		row := romView(p)
		if p.has("player") {
			v := relView(p.Other("player"))
			yours = append(yours, map[string]any{"with": hrtName(p.Other("player")), "stage": row["stage"], "agreed": row["agreed"], "affinity": v.Affinity, "trust": v.Trust, "romantic interest": v.Romantic, "since": ago(p.R.StartedAt), "concern": p.R.Concern})
		} else {
			couples = append(couples, map[string]any{"couple": hrtName(p.A) + " & " + hrtName(p.B), "stage": row["stage"], "agreed": row["agreed"], "how": firstNonEmpty(p.R.HowMet, "they know each other"), "since": firstNonEmpty(p.R.Together, ago(p.R.StartedAt))})
		}
	}
	hrtMu.Lock()
	defer hrtMu.Unlock()
	hrtLoad()
	return map[string]any{"your_relationships": yours, "couples": couples, "log": append([]string{}, hrt.Log...)}
}

// hrtHowMet / hrtTogether (1.31): a believable backstory for a couple the game made.
func hrtHowMet(h int, young bool) string {
	l := []string{"met at work", "met through friends", "met at a bar on Ocean Beach", "met on a dating app", "were neighbors who got talking",
		"met at the gym", "met at a friend's party", "met at church", "were high school sweethearts", "met at a wedding", "met on vacation in the Keys"}
	if young {
		l = append(l, "met at school", "met in college", "met at a club", "met online")
	}
	return l[h%len(l)]
}

func hrtTogether(h int, stage string, young bool) string {
	h /= 17
	switch stage {
	case "married":
		return fmt.Sprintf("married about %d years", 2+h%map[bool]int{true: 4, false: 22}[young])
	case "engaged":
		return fmt.Sprintf("together %d years, engaged", 1+h%4)
	case "committed", "dating":
		return []string{"a few months", "about a year", "two years", "a few weeks"}[h%4]
	}
	return "a few weeks, nothing official"
}

// (2.3.6) A question they asked out loud ("be with me for real?", "marry me?"): the player's next line to them
// answers it. Yes agrees; no turns them down; anything else leaves it open for a while (they can be asked about it
// again), then it lapses with nothing decided.
type heartsQ struct {
	question, no string
	agreed       func()
	until        time.Time
}

var (
	hqMu sync.Mutex
	hqs  = map[string]*heartsQ{}
)

var (
	hqYesRe = regexp.MustCompile(`(?i)^\W*(yes|yeah|yea|yep|yup|sure|of course|absolutely|definitely|i do|i will|i'd love|i would love|hell yes|hell yeah|let's do it|let's do this|okay|ok|alright|deal|why not|i'm in|count me in)\b`)
	hqNoRe  = regexp.MustCompile(`(?i)^\W*(no|nah|nope|not really|not now|not yet|i can't|i cannot|i don't|i'm not|i won't|hell no|never|maybe not|i'd rather not|i'll pass|pass)\b`)
)

func heartsAskOpen(n NPC, question, no string, agreed func()) {
	hqMu.Lock()
	hqs[n.Key] = &heartsQ{question: question, no: no, agreed: agreed, until: time.Now().Add(2 * time.Minute)}
	hqMu.Unlock()
	docWrite("hearts", n.Name+" asked: "+question+" (your next line to them answers it)")
}

// heartsAnswer: the player said this to them; true when it answered their open question.
func heartsAnswer(target, heard string) bool {
	n := npcSnapshot(target)
	if n.Key == "" {
		return false
	}
	hqMu.Lock()
	q := hqs[n.Key]
	if q != nil && time.Now().After(q.until) {
		delete(hqs, n.Key)
		q = nil
	}
	if q == nil {
		hqMu.Unlock()
		return false
	}
	yes, no := hqYesRe.MatchString(heard), hqNoRe.MatchString(heard)
	if yes == no { // neither (or both): not an answer yet
		hqMu.Unlock()
		return false
	}
	delete(hqs, n.Key)
	hqMu.Unlock()
	if yes {
		q.agreed()
		docWrite("hearts", n.Name+": you said yes ("+q.question+")")
	} else {
		addMemory(n.Key, playerName()+" turned you down: "+q.no+".")
		docWrite("hearts", n.Name+": you said no ("+q.question+")")
	}
	return true
}
