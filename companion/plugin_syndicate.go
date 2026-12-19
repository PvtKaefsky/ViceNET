package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Crime Syndicate support (2.0.21), for the VIper mod "Crime Syndicate" (github.com/viper-mods/mod-crime-syndicate).
//
// Works only while that mod runs in the game (its slot on the VIper bus). What ViceNet gets from it:
//   - the mod's saved state, <game>\mods\viper-crime-syndicate\store.txt (re-read when it changes): Rep, criminal
//     alignment, the Syndicate Safe, the soldier roster (codenames, stats, who's in jail or away on a job), the
//     managers, running jobs and the Ops Log (the crew's group chat). New recruits, losses, finished jobs and new
//     Ops Log lines become events; the numbers go into the context of crew members and of the player's people;
//   - in the world: a soldier with you is a ped in the player's relationship group (the mod puts its crew there)
//     whose model matches a roster entry: ViceNet names them by their codename and they know who they are.
//   - actions, by pressing the mod's own hotkeys for the player (the mod reads the keyboard): a crew member can call
//     for backup (I) and send the backup home (U); anyone can be recruited (the scan key twice: O O).
// Honest limit: the mod's recruit key takes the best prospect it scans within 12 m (it ranks them itself), not a
// person ViceNet picks; ViceNet checks afterwards who actually joined and says so.

const syndicatePkg = "viper-crime-syndicate"
const playerGroupHash = 0x6F0783F5 // joaat("PLAYER"): the mod's crew is put in the player's relationship group

type synSoldier struct {
	ID                     int
	Codename               string
	Elite                  bool
	Combat, Stealth, Drive int
	Cut                    int
	Model                  uint64
	Missions               int
	Status                 int   // 0 available, 1 jail, 2 on a job
	Bail                   int64 // (2.1.58) in jail: the bail
}

type synState struct {
	mu        sync.Mutex
	path      string
	mod       time.Time
	loaded    bool
	rep       int
	alignment int
	safe      int64
	earned    int64
	ops       int
	soldiers  []synSoldier
	managers  []string
	active    []string
	log       []string
	morale    int            // (2.1.58) 0-100, -1 unknown
	fallen    []string       // (2.1.58) fallen veterans' codenames
	crewPeds  map[string]int // ped id -> soldier id
	lastRecr  time.Time
}

var syn = synState{crewPeds: map[string]int{}, morale: -1}

func init() {
	schema("syndicate", "Crime syndicate news", "News from the Crime Syndicate mod (recruits, arrests, releases, losses, jobs back, morale, Rep, the Ops Log) (2.0.21; kind 2.1.58).", true, 30*time.Minute, "{{ text }}",
		sf("news", "string", "the news"), sf("kind", "string", "recruit, arrest, released, job_back, loss, morale, rep, ops_log, other"))
	exampleTriggers = append(exampleTriggers, Trigger{Name: "vicenet_syndicate_loss_thought", Description: "Your companions take it hard when the crime syndicate loses someone (Crime Syndicate mod).",
		RawCriteria: map[string]any{"eventType": "syndicate", "schemaConditions": []any{map[string]any{"fieldPath": "kind", "operator": "equals", "value": "loss"}}},
		Response:    TriggerResponse{Type: "npc_thought", Content: "{{ event_json.news }} The crew lost one of its own.", TargetScope: "followers"},
		Audience:    "followers", Enabled: true, Probability: pf(1), CooldownSeconds: 120, Priority: 1})
	registerPlugin(&Plugin{
		ID: "syndicate", Name: "Crime Syndicate (VIper mod)", Inspired: "Crime Syndicate by viper-mods",
		Description: "Support for the Crime Syndicate mod: works only when that mod is installed and running (the badge says which). Your soldiers are known by their codenames and know the crew: who's free, away on a job or locked up (and the bail), the fallen, morale, Rep, money and jobs. Your companions know you run a crew. The crew's news (recruits, arrests, releases, losses, jobs back, morale, the Ops Log) becomes events (\"syndicate\", with a kind for triggers), and a soldier with you (or a companion) reacts to the big ones. By talking: recruit someone (JoinSyndicate), have a soldier or a companion call in backup or send it home. What the mod only does from its own menu or phone (jobs, payday, bail, garage, investments, managers) can't be done by talking: it has no way for another mod to ask, only its keys (recruit, backup, send home).",
		Settings: []PluginSetting{
			{Key: "key_scan", Label: "The mod's Scan / Recruit key", Help: "Same as in the mod's key bindings (default O; pressed twice recruits).", Type: "text", Default: "O"},
			{Key: "key_backup", Label: "The mod's Call Backup key", Type: "text", Default: "I"},
			{Key: "key_dismiss", Label: "The mod's Send Backup Home key", Type: "text", Default: "U"},
			{Key: "key_menu", Label: "The mod's menu key", Help: "Only named in ViceNet's notices (where to pick someone in its menu). Default F7.", Type: "text", Default: "F7"},
			{Key: "store_path", Label: "The mod's store.txt (only if ViceNet can't find it)", Help: "Normally <game folder>\\mods\\viper-crime-syndicate\\store.txt, found on its own.", Type: "text", Default: ""},
			{Key: "events", Label: "Crew news as events (recruits, losses, jobs, Ops Log)", Type: "bool", Default: true},
		},
		Actions: syndicateActions, Tick: syndicateTick, Context: syndicateContext, Status: syndicateStatus, Conn: syndicateConn,
	})
}

func syndicateOn() bool { return pluginEnabled("syndicate") && viperModInstalled(syndicatePkg) }

func synUnescape(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func synSplit(raw string) []string {
	var out []string
	for _, x := range strings.Split(raw, ";") {
		if strings.TrimSpace(x) != "" {
			out = append(out, x)
		}
	}
	return out
}

// syndicateRead: re-reads store.txt when it changed; returns what changed, as event lines.
func syndicateRead(p *Plugin) []string {
	path := viperModFile(p.str("store_path"), syndicatePkg, "store.txt")
	if path == "" {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil
	}
	syn.mu.Lock()
	same := syn.path == path && st.ModTime().Equal(syn.mod)
	syn.mu.Unlock()
	if same {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	kv := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "\t"); ok {
			kv[synUnescape(k)] = synUnescape(v)
		}
	}
	num := func(k string) int64 { n, _ := strconv.ParseInt(strings.TrimSpace(kv[k]), 10, 64); return n }
	var sold []synSoldier
	for _, e := range synSplit(kv["syndicate.soldiers"]) {
		f := strings.Split(e, "|")
		if len(f) < 11 {
			continue
		}
		at := func(i int) int { n, _ := strconv.Atoi(f[i]); return n }
		m, _ := strconv.ParseUint(f[7], 16, 64)
		bail, _ := strconv.ParseInt(f[10], 10, 64)
		sold = append(sold, synSoldier{ID: at(0), Codename: f[1], Elite: f[2] == "1", Combat: at(3), Stealth: at(4), Drive: at(5), Cut: at(6), Model: m, Missions: at(8), Status: at(9), Bail: bail})
	}
	var mgr []string
	for _, e := range synSplit(kv["syndicate.managers"]) {
		if f := strings.Split(e, "|"); len(f) >= 2 {
			mgr = append(mgr, f[1])
		}
	}
	var act []string
	for _, e := range synSplit(kv["syndicate.active_ops"]) {
		if f := strings.Split(e, "|"); len(f) >= 3 {
			act = append(act, fmt.Sprintf("a job at %s (%d soldier(s))", strings.TrimSpace(f[1]), len(strings.Split(f[2], ","))))
		}
	}
	logl := synSplit(kv["syndicate.ops_log"])

	syn.mu.Lock()
	defer syn.mu.Unlock()
	var news []string
	if syn.loaded {
		old := map[int]synSoldier{}
		for _, s := range syn.soldiers {
			old[s.ID] = s
		}
		now := map[int]bool{}
		for _, s := range sold {
			now[s.ID] = true
			o, had := old[s.ID]
			switch {
			case !had:
				news = append(news, fmt.Sprintf("%s joined the crew as a soldier.", s.Codename))
			case o.Status != 1 && s.Status == 1:
				news = append(news, fmt.Sprintf("%s got locked up: in jail, bail to be paid.", s.Codename))
			case o.Status == 1 && s.Status != 1:
				news = append(news, fmt.Sprintf("%s is out of jail.", s.Codename))
			case o.Status == 2 && s.Status == 0:
				news = append(news, fmt.Sprintf("%s is back from a job.", s.Codename))
			}
		}
		for id, s := range old {
			if !now[id] {
				news = append(news, fmt.Sprintf("%s is no longer in the crew (killed, or gone).", s.Codename))
			}
		}
		seen := map[string]bool{}
		for _, l := range syn.log {
			seen[l] = true
		}
		for _, l := range logl {
			if !seen[l] {
				news = append(news, "Ops Log: "+l)
			}
		}
		if r := int(num("syndicate.rep")); r != syn.rep && r-syn.rep >= 10 {
			news = append(news, fmt.Sprintf("The crew's Rep went up to %d.", r))
		}
		// (2.1.58) morale crossing a line, and new fallen veterans
		if _, ok := kv["syndicate.morale"]; ok && syn.morale >= 0 {
			m := int(num("syndicate.morale"))
			switch {
			case syn.morale >= 30 && m < 30:
				news = append(news, fmt.Sprintf("The crew's morale dropped to %d: they're unhappy, and some may walk after the next job.", m))
			case syn.morale < 30 && m >= 30:
				news = append(news, fmt.Sprintf("The crew's morale is back up to %d.", m))
			case syn.morale < 80 && m >= 80:
				news = append(news, fmt.Sprintf("The crew's morale is high (%d): they're fired up.", m))
			}
		}
		was := map[string]bool{}
		for _, f := range syn.fallen {
			was[f] = true
		}
		for _, f := range strings.Split(kv["syndicate.fallen"], "|") {
			if f = strings.TrimSpace(f); f != "" && !was[f] {
				news = append(news, f+" is remembered among the crew's fallen.")
			}
		}
	}
	syn.morale = -1
	if _, ok := kv["syndicate.morale"]; ok {
		syn.morale = int(num("syndicate.morale"))
	}
	syn.fallen = nil
	for _, f := range strings.Split(kv["syndicate.fallen"], "|") {
		if f = strings.TrimSpace(f); f != "" {
			syn.fallen = append(syn.fallen, f)
		}
	}
	syn.path, syn.mod, syn.loaded = path, st.ModTime(), true
	syn.rep, syn.alignment, syn.safe, syn.earned, syn.ops = int(num("syndicate.rep")), int(num("syndicate.alignment")), num("syndicate.safe"), num("syndicate.total_earned"), int(num("syndicate.total_ops"))
	syn.soldiers, syn.managers, syn.active, syn.log = sold, mgr, act, logl
	if len(news) > 8 {
		news = news[:8]
	}
	return news
}

func synAlignmentWord(a int) string {
	switch {
	case a <= -60:
		return "ruthless"
	case a <= -20:
		return "leaning ruthless"
	case a >= 60:
		return "professional"
	case a >= 20:
		return "leaning professional"
	}
	return "somewhere between ruthless and professional"
}

func syndicateTick(p *Plugin) {
	refreshModKeys()
	if !viperModInstalled(syndicatePkg) {
		return
	}
	if news := syndicateRead(p); len(news) > 0 && p.on("events") {
		for _, n := range news {
			emitEvent("syndicate", map[string]any{"news": n, "kind": synNewsKind(n)}, "player", "", EmitOpts{Text: "Crime syndicate: " + n, Importance: 3, ShortLived: true, TTL: 30 * time.Minute, Source: "plugin:syndicate"})
			docWrite("syndicate", n)
		}
		synReact(news) // (2.1.58) someone of the crew (or your companion) says something about it
	}
	// soldiers around the player: the mod's crew is in the player's relationship group; the model says who
	s := currentWorld()
	if s == nil {
		return
	}
	syn.mu.Lock()
	used := map[int]bool{}
	for pid, sid := range syn.crewPeds {
		if _, ok := s.ped(pid); ok {
			used[sid] = true
		} else {
			delete(syn.crewPeds, pid)
		}
	}
	var named []struct {
		id string
		s  synSoldier
	}
	for _, q := range s.Peds {
		if !q.Human || q.Dead || q.Follower || uint32(q.Grp) != playerGroupHash || q.ID == s.Player.ID {
			continue
		}
		if _, ok := syn.crewPeds[q.ID]; ok {
			continue
		}
		mk, _ := strconv.ParseUint(q.MK, 16, 64)
		for _, so := range syn.soldiers {
			if so.Model == mk && !used[so.ID] && so.Status == 0 {
				syn.crewPeds[q.ID] = so.ID
				used[so.ID] = true
				named = append(named, struct {
					id string
					s  synSoldier
				}{q.ID, so})
				break
			}
		}
	}
	syn.mu.Unlock()
	for _, x := range named {
		so := x.s
		withNPC(x.id, func(n *NPC) {
			if n.Name != so.Codename {
				n.Name, n.First = so.Codename, so.Codename
			}
			rank := "soldier"
			if so.Elite {
				rank = "elite soldier"
			}
			n.Occupation = rank + " in " + playerName() + "'s crime syndicate (goes by " + so.Codename + ")"
		})
		docWrite("syndicate", fmt.Sprintf("crew member with you: %s (%s)", so.Codename, x.id))
	}
}

func synSoldierOf(id string) (synSoldier, bool) {
	syn.mu.Lock()
	defer syn.mu.Unlock()
	sid, ok := syn.crewPeds[id]
	if !ok {
		return synSoldier{}, false
	}
	for _, s := range syn.soldiers {
		if s.ID == sid {
			return s, true
		}
	}
	return synSoldier{}, false
}

func syndicateContext(p *Plugin, id string) []string {
	if !synInstalled() {
		return nil
	}
	so, crew := synSoldierOf(id)
	if !crew {
		// (2.1.58) the player's own companions know the boss runs a crew (the basics, not the books)
		n := npcSnapshot(id)
		if !(n.Following || n.Guard) {
			return nil
		}
		syn.mu.Lock()
		defer syn.mu.Unlock()
		if !syn.loaded || len(syn.soldiers) == 0 {
			return nil
		}
		return []string{fmt.Sprintf("%s runs a crime syndicate (a gang): %d soldier(s), Rep %d%s. You're not one of the soldiers; you know about it because you're with %s. If %s wants you in it, they can ask you to join (JoinSyndicate); a soldier with you can call in backup.",
			playerName(), len(syn.soldiers), syn.rep, synMoraleText(syn.morale), playerName(), playerName())}
	}
	syn.mu.Lock()
	defer syn.mu.Unlock()
	me := playerName()
	out := []string{fmt.Sprintf("[CREW] You're %s, a soldier in %s's crime syndicate (combat %d/10, stealth %d/10, driving %d/10, %d job(s) done, your cut %d%%). %s is your boss: you're loyal, you follow and you fight for them.",
		so.Codename, me, so.Combat, so.Stealth, so.Drive, so.Missions, so.Cut, me)}
	// (2.1.58) the roster: who's around, who's locked up (and the bail), who's away on a job, the fallen
	var avail, jail, away []string
	for _, x := range syn.soldiers {
		if x.ID == so.ID {
			continue
		}
		switch x.Status {
		case 1:
			b := x.Codename
			if x.Bail > 0 {
				b += fmt.Sprintf(" (bail $%d)", x.Bail)
			}
			jail = append(jail, b)
		case 2:
			away = append(away, x.Codename)
		default:
			avail = append(avail, x.Codename)
		}
	}
	cap8 := func(l []string) string {
		if len(l) > 8 {
			return strings.Join(l[:8], ", ") + fmt.Sprintf(" and %d more", len(l)-8)
		}
		return strings.Join(l, ", ")
	}
	var r []string
	if len(avail) > 0 {
		r = append(r, "free: "+cap8(avail))
	}
	if len(away) > 0 {
		r = append(r, "away on jobs: "+cap8(away))
	}
	if len(jail) > 0 {
		r = append(r, "locked up: "+cap8(jail))
	}
	if len(r) > 0 {
		out = append(out, "Your crewmates: "+strings.Join(r, "; ")+".")
	}
	if syn.morale >= 0 {
		out = append(out, "The crew's mood"+synMoraleText(syn.morale)+".")
	}
	if len(syn.fallen) > 0 {
		out = append(out, "The crew's fallen, remembered: "+strings.Join(syn.fallen, ", ")+".")
	}
	out = append(out, "What you can do for the boss by talking: call in backup (up to 3 armed soldiers), send the backup home. Jobs, payday, bail, the garage and investments the boss runs from the Crime Syndicate menu or phone, not you.")
	line := fmt.Sprintf("The crew: %d soldier(s)", len(syn.soldiers))
	if len(syn.managers) > 0 {
		line += ", managers " + strings.Join(syn.managers, ", ")
	}
	line += fmt.Sprintf("; Rep %d; the boss's style is %s; $%d in the Syndicate Safe, $%d earned over %d job(s).", syn.rep, synAlignmentWord(syn.alignment), syn.safe, syn.earned, syn.ops)
	out = append(out, line)
	if len(syn.active) > 0 {
		out = append(out, "Running right now: "+strings.Join(syn.active, "; ")+".")
	}
	if len(syn.log) > 0 {
		n := min(3, len(syn.log))
		out = append(out, "Latest in the crew chat (Ops Log): "+strings.Join(syn.log[:n], " / "))
	}
	return out
}

func syndicateStatus(p *Plugin) map[string]any {
	syn.mu.Lock()
	defer syn.mu.Unlock()
	return map[string]any{"mod_installed": synInstalled(), "mod_running": viperModRunning(syndicatePkg), "store": syn.path,
		"soldiers": len(syn.soldiers), "rep": syn.rep, "safe": syn.safe, "morale": syn.morale, "crew_with_you": len(syn.crewPeds)}
}

// synInstalled (2.1.58): the mod is installed (its DLL or folder in the game's mods folder), or it's on the VIper
// bus right now. Before, only the bus counted: with the game closed it always said not installed.
func synInstalled() bool {
	if viperModInstalled(syndicatePkg) {
		return true
	}
	for _, d := range gameDirs() {
		for _, rel := range []string{"mods/viper_crime_syndicate.dll", "mods/viper-crime-syndicate"} {
			if _, err := os.Stat(filepath.Join(d, filepath.FromSlash(rel))); err == nil {
				return true
			}
		}
	}
	return false
}

func syndicateConn() (string, string) {
	switch {
	case viperModRunning(syndicatePkg):
		return "on", "connected"
	case viperModInstalled(syndicatePkg):
		return "off", "installed, not running"
	case synInstalled():
		return "off", "installed (game not running)"
	case lastGameExe() == "":
		return "unknown", "not checked yet (start the game once)"
	}
	return "none", "not installed"
}

func synMoraleText(m int) string {
	switch {
	case m < 0:
		return ""
	case m < 30:
		return fmt.Sprintf(" (morale %d/100: unhappy, grumbling, some may walk)", m)
	case m < 60:
		return fmt.Sprintf(" (morale %d/100: so-so)", m)
	case m < 80:
		return fmt.Sprintf(" (morale %d/100: good)", m)
	}
	return fmt.Sprintf(" (morale %d/100: fired up)", m)
}

// synNewsKind: what kind of crew news a line is (for triggers: event "syndicate", field "kind").
func synNewsKind(n string) string {
	l := strings.ToLower(n)
	switch {
	case strings.Contains(l, "joined the crew"):
		return "recruit"
	case strings.Contains(l, "locked up"):
		return "arrest"
	case strings.Contains(l, "out of jail"):
		return "released"
	case strings.Contains(l, "back from a job"):
		return "job_back"
	case strings.Contains(l, "no longer in the crew"), strings.Contains(l, "fallen"):
		return "loss"
	case strings.Contains(l, "morale"):
		return "morale"
	case strings.Contains(l, "rep went up"):
		return "rep"
	case strings.HasPrefix(l, "ops log"):
		return "ops_log"
	}
	return "other"
}

func syndicateActions() []*ActionDef {
	key := func(k string) string {
		if p := pluginByID("syndicate"); p != nil {
			return p.str(k)
		}
		return ""
	}
	crewHere := func(n NPC) bool { _, ok := synSoldierOf(n.ID); return ok }
	return []*ActionDef{
		{Name: "SyndicateCallBackup", Category: "Crime syndicate", DefaultOn: true,
			Description: "Call in backup from the boss's syndicate (up to 3 armed soldiers come and follow the boss). Use when the boss asks you to get the crew / backup / the boys, or trouble's coming.",
			Effect:      "the Crime Syndicate mod sends armed soldiers to the player", When: "you're in the player's crime syndicate, or with the player (2.1.58)",
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				return syndicateOn() && viperModRunning(syndicatePkg) && (crewHere(n) || n.Following || n.Guard)
			},
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				if !pressModKey(key("key_backup"), 300) {
					return "no backup key set"
				}
				return n.Name + " called the crew for backup"
			}},
		{Name: "SyndicateSendBackupHome", Category: "Crime syndicate", DefaultOn: true,
			Description: "Send the syndicate's backup soldiers home (all of them at once; the mod can't send just one). Use when the boss tells the crew to go home, stand down or that they're done.",
			Effect:      "the Crime Syndicate mod sends the backup home", When: "you're in the player's crime syndicate, or with the player (2.1.58)",
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				return syndicateOn() && viperModRunning(syndicatePkg) && (crewHere(n) || ((n.Following || n.Guard) && synCrewWithYou() > 0))
			},
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				if !pressModKey(key("key_dismiss"), 300) {
					return "no send-home key set"
				}
				return n.Name + " and the backup head home"
			}},
		{Name: "SyndicateSendMeHome", Category: "Crime syndicate", DefaultOn: true,
			Description: "As one of the boss's backup soldiers with them: go home yourself (only you), when the boss tells YOU to go home or that they don't need you any more.",
			Effect:      "you alone leave: if you're the only backup soldier with the boss, the mod's send-home key; with others, the boss is told where to send just you home in the mod's menu", When: "you're one of the syndicate's backup soldiers with the player (2.1.59)",
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				return syndicateOn() && viperModRunning(syndicatePkg) && crewHere(n)
			},
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				so, _ := synSoldierOf(n.ID)
				// (2.1.59) the mod sends one soldier home only from its menu (Crew Roster → them → Send Home);
				// its key sends all of them. Alone with you: the key is the same as just them.
				if synCrewWithYou() <= 1 {
					if !pressModKey(key("key_dismiss"), 200) {
						return "no send-home key set"
					}
					return so.Codename + " heads home"
				}
				msg := fmt.Sprintf("To send only %s home: open Crime Syndicate (%s) → Crew → Crew Roster → %s → Send Home. (Its send-home key sends all of them.)", so.Codename, firstNonEmpty(key("key_menu"), "its menu key"), so.Codename)
				noticeInfo("", "Crime Syndicate", msg)
				docWrite("syndicate", msg)
				return so.Codename + " is ready to go home: send them from the Crew Roster"
			}},
		{Name: "JoinSyndicate", Category: "Crime syndicate", DefaultOn: true,
			Description: "Join the player's crime syndicate as a soldier: only when they ask you to join their crew (or you ask them) and you say yes.",
			Effect:      "the Crime Syndicate mod recruits (its own pick among the people within 12 m; ViceNet checks it was you)", When: "the player runs a crime syndicate, you're close and not a cop",
			eligible: func(p Ped, n NPC, s *Snapshot) bool {
				return syndicateOn() && viperModRunning(syndicatePkg) && !crewHere(n) && !n.Police && p.Human && !p.Dead && s.distToPlayer(p) < 8
			},
			run: func(s *Snapshot, n NPC, _ map[string]string) string {
				k := key("key_scan")
				id, name := n.ID, n.Name
				// (2.1.59) the mod's own way: a scan of the people within 12 m, then a pick. Its second scan
				// key press recruits only the top of its list, so: alone with them, scan twice (they're the
				// only one, so the top); with others around, one scan, then the pick is yours in its Scan &
				// Recruit list, by their distance (ViceNet can't choose a row in another mod's menu for you).
				others := 0
				for _, q := range s.Peds {
					if q.ID != id && q.Human && !q.Dead && !q.Follower && !q.Guard && q.Grp != 0xA49E591C && uint32(q.Grp) != playerGroupHash && s.distToPlayer(q) < 12.5 {
						others++
					}
				}
				p, _ := s.ped(id)
				dm := int(s.distToPlayer(p))
				if others > 0 {
					if !pressModKey(k, 200) {
						return "no recruit key set"
					}
					msg := fmt.Sprintf("Scanned %d people within 12 m. To recruit %s: open Crime Syndicate (%s) → Crew → Scan & Recruit and pick the row ending (%dm): that's them.", others+1, name, firstNonEmpty(key("key_menu"), "its menu key"), dm)
					noticeInfo("", "Crime Syndicate", msg)
					docWrite("syndicate", msg)
					return name + " is up for joining: pick them in the Scan & Recruit list (" + fmt.Sprint(dm) + " m away)"
				}
				if !pressModKey(k, 200) || !pressModKey(k, 900) {
					return "no recruit key set"
				}
				go func() {
					time.Sleep(3 * time.Second)
					w := currentWorld()
					if w == nil {
						return
					}
					q, ok := w.ped(id)
					var text string
					if ok && uint32(q.Grp) == playerGroupHash {
						text = name + " is in the crew now."
					} else {
						text = name + " agreed, but the syndicate's recruiter took someone else nearby (or nobody): " + name + " isn't in the crew yet."
					}
					emitEvent("syndicate", map[string]any{"news": text}, "player", id, EmitOpts{Text: "Crime syndicate: " + text, Importance: 3, ShortLived: true, Source: "plugin:syndicate"})
					docWrite("syndicate", text)
				}()
				return name + " joins the crew"
			}},
	}
}

func synCrewWithYou() int {
	syn.mu.Lock()
	defer syn.mu.Unlock()
	return len(syn.crewPeds)
}

var synReactAt time.Time

// synReact (2.1.58): crew news that matters (an arrest, a release, a loss, a recruit, a job back, morale) gets a
// word from a soldier with you, or else from one of your companions: at most once a minute, one line.
func synReact(news []string) {
	if time.Since(synReactAt) < time.Minute {
		return
	}
	var pick string
	for _, n := range news {
		switch synNewsKind(n) {
		case "arrest", "released", "loss", "recruit", "job_back", "morale":
			pick = n
		}
	}
	if pick == "" {
		return
	}
	s := currentWorld()
	if s == nil {
		return
	}
	who, bd := "", 25.0
	syn.mu.Lock()
	for pid := range syn.crewPeds {
		if q, ok := s.ped(pid); ok && !q.Dead && s.distToPlayer(q) < bd {
			who, bd = pid, s.distToPlayer(q)
		}
	}
	syn.mu.Unlock()
	if who == "" {
		for _, q := range s.Peds {
			if (q.Follower || q.Guard) && !q.Dead && s.distToPlayer(q) < bd {
				who, bd = q.ID, s.distToPlayer(q)
			}
		}
	}
	if who == "" || spokeWithin(who, 15*time.Second) {
		return
	}
	synReactAt = time.Now()
	trig := "(Word from the crew just came in: " + pick + " React to it to " + playerName() + ", the way you would, in a line or two.)"
	requestSpeak(P3Reaction, "syndicate-news", trig, 0, func(t *SpeechTurn) { npcRespondT(who, "player", trig, 1, t) })
}
