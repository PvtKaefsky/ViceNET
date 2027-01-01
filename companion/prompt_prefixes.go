package main

// (2.5.5) System Prefix Manager: the player's own standing instructions for the AI ("speak casually", "never say
// Florida, say Leonida"), written once on the dashboard (Prompts → System Prefixes) and added to the system
// message of every AI request they apply to. One place does it: chatWithSCtx, the call every chat request goes
// through, so it works the same for compact and legacy dialogue prompts, customized templates, streaming or not,
// any provider and any failover, exactly once per request.
//
// What a prefix applies to is decided from explicit facts, never by asking a model: the task the request is for
// (npc_dialogue, phone_message, action_evaluation...), the AI role, and the person it's for (by their persistent
// UUID, their classification, whether they're a companion now). A prefix that names no task applies to the tasks
// that produce words people say or write; a task that must answer in a fixed format (JSON picks, action choices,
// planning, memory, bios) only gets a prefix that names it, and then with a reminder that the format stays.
//
// Prefixes are application settings (system_prefixes.json next to config.json), never part of a save chain and
// never anyone's memory. They shape how the AI expresses things; they never change what happened, what anyone
// knows, or anyone's traits, relationships or experiences.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const systemPrefixSchema = 1

type SystemPrefix struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Priority    int    `json:"priority"`

	Type         string `json:"type"` // text (plain instructions, never run as a template) | template (prompts/prefixes/<name>.prompt)
	Instructions string `json:"instructions"`
	TemplateName string `json:"template_name,omitempty"`

	Roles     []string `json:"roles,omitempty"`      // AI roles (default, combat, memory...); empty: any
	Tasks     []string `json:"tasks,omitempty"`      // inference tasks; empty: every task that produces spoken or written words
	NPCUUIDs  []string `json:"npc_uuids,omitempty"`  // persistent people (their UUID); empty: anyone
	NPCGroups []string `json:"npc_groups,omitempty"` // classifications (companion, persistent, ambient, police, gang, male, female, or a relationship group)

	CompanionOnly bool `json:"companion_only,omitempty"`

	BannedTerms []BannedTerm `json:"banned_terms,omitempty"`

	Preset    string `json:"preset,omitempty"` // the built-in preset it came from (editable all the same)
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

type BannedTerm struct {
	Text          string `json:"text"`
	Replacement   string `json:"replacement,omitempty"`
	MatchMode     string `json:"match_mode"` // whole_word | phrase | substring
	CaseSensitive bool   `json:"case_sensitive"`
	Enforcement   string `json:"enforcement"` // prompt_only | replace | regenerate | block
}

type PrefixContext struct {
	Role         string
	Task         string
	NPCUUID      string
	NPCKey       string
	NPCName      string
	IsCompanion  bool
	NPCGroups    []string
	TargetUUID   string
	Participants []string
	TemplateName string
}

type PrefixApplicationReport struct {
	AppliedPrefixIDs []string          `json:"applied_prefix_ids"`
	AppliedNames     []string          `json:"applied_names"`
	Excluded         map[string]string `json:"excluded,omitempty"` // name -> why
	Revision         int64             `json:"revision"`
	Task             string            `json:"task"`
	EstimatedTokens  int               `json:"estimated_tokens"`
	OverBudget       bool              `json:"over_budget,omitempty"`
	VocabularyHits   int               `json:"vocabulary_hits"`
	Regenerated      bool              `json:"regenerated"`
	Errors           []string          `json:"errors,omitempty"`
}

// the inference tasks
var prefixTasks = []string{"npc_dialogue", "companion_dialogue", "ambient_dialogue", "gamemaster_planning", "gamemaster_dialogue",
	"agency_decision", "agency_dialogue", "phone_message", "phone_call", "group_chat", "reaction", "thought", "diary",
	"experience_appraisal", "experience_learning", "memory_consolidation", "biography_generation", "action_evaluation",
	"narration", "custom_mod_prompt", "utility", "translation"}

// expressiveTasks: words someone says or writes: a prefix that names no task applies to these only.
var expressiveTasks = map[string]bool{"npc_dialogue": true, "companion_dialogue": true, "ambient_dialogue": true, "gamemaster_dialogue": true,
	"agency_dialogue": true, "phone_message": true, "phone_call": true, "group_chat": true, "reaction": true, "thought": true,
	"diary": true, "narration": true}

var prefixGroups = []string{"companion", "persistent", "ambient", "police", "gang", "male", "female"}

type prefixStore struct {
	Version   int            `json:"version"`
	Order     []string       `json:"order"` // explicit order (ties in priority go by this)
	Prefixes  []SystemPrefix `json:"prefixes"`
	UpdatedAt int64          `json:"updated_at"`
}

var (
	prefMu       sync.RWMutex
	prefList     []SystemPrefix // in effective order
	prefRev      atomic.Int64
	prefPath     string
	prefReadOnly string // why the file on disk isn't written (newer or damaged: kept as it is)
	prefSaveMu   sync.Mutex
	prefLoaded   bool
)

func prefixFile() string { return filepath.Join(baseDir, "system_prefixes.json") }

func prefixTemplateDir() string { return filepath.Join(baseDir, "prompts", "prefixes") }

// loadSystemPrefixes: the registry from system_prefixes.json (or its backup). A file that can't be read (damaged,
// or written by a newer ViceNet) is left exactly as it is, never overwritten with an empty list; ViceNet starts
// regardless. No file yet: the built-in presets, all switched off.
func loadSystemPrefixes() {
	path := prefixFile()
	_ = os.MkdirAll(prefixTemplateDir(), 0o755)
	var st prefixStore
	why := ""
	b, err := os.ReadFile(path)
	switch {
	case os.IsNotExist(err):
		st = prefixStore{Version: systemPrefixSchema, Prefixes: builtinPrefixPresets()}
	case err != nil:
		why = err.Error()
	default:
		if e := json.Unmarshal(b, &st); e != nil {
			why = "damaged: " + e.Error()
			if bb, e2 := os.ReadFile(path + ".bak"); e2 == nil && json.Unmarshal(bb, &st) == nil && st.Version <= systemPrefixSchema {
				logf("system_prefixes.json is damaged (%v): using system_prefixes.json.bak (the damaged file is kept as it is)", e)
				why = "" // the backup is good: it's what's used (and saved over the damaged file only after an edit)
				_ = os.WriteFile(path+".damaged", b, 0o600)
			}
		} else if st.Version > systemPrefixSchema {
			why = fmt.Sprintf("written by a newer ViceNet (schema %d)", st.Version)
			st = prefixStore{}
		}
	}
	if why != "" {
		logf("system prefixes: %s: none are used, and the file isn't changed", why)
		st = prefixStore{}
	}
	list := orderPrefixes(st.Prefixes, st.Order)
	prefMu.Lock()
	prefPath, prefList, prefReadOnly, prefLoaded = path, list, why, true
	prefMu.Unlock()
	prefRev.Add(1)
	if os.IsNotExist(err) {
		_ = saveSystemPrefixes()
	}
}

func ensurePrefixesLoaded() {
	prefMu.RLock()
	ok := prefLoaded && prefPath == prefixFile()
	prefMu.RUnlock()
	if !ok {
		loadSystemPrefixes()
	}
}

// orderPrefixes: by priority (higher first), then the stored order, then the id: always the same order.
func orderPrefixes(l []SystemPrefix, order []string) []SystemPrefix {
	pos := map[string]int{}
	for i, id := range order {
		if _, ok := pos[id]; !ok {
			pos[id] = i
		}
	}
	out := make([]SystemPrefix, 0, len(l))
	for _, p := range l {
		out = append(out, copyPrefix(p))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		pi, oki := pos[out[i].ID]
		pj, okj := pos[out[j].ID]
		if oki && okj && pi != pj {
			return pi < pj
		}
		if oki != okj {
			return oki
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func copyPrefix(p SystemPrefix) SystemPrefix {
	p.Roles = append([]string(nil), p.Roles...)
	p.Tasks = append([]string(nil), p.Tasks...)
	p.NPCUUIDs = append([]string(nil), p.NPCUUIDs...)
	p.NPCGroups = append([]string(nil), p.NPCGroups...)
	p.BannedTerms = append([]BannedTerm(nil), p.BannedTerms...)
	return p
}

// saveSystemPrefixes: atomically (a temp file of its own, renamed over), with the previous version kept as .bak.
func saveSystemPrefixes() error {
	prefMu.RLock()
	if prefReadOnly != "" {
		why := prefReadOnly
		prefMu.RUnlock()
		return errors.New("system_prefixes.json isn't written: " + why + " (fix or move the file, then reload)")
	}
	st := prefixStore{Version: systemPrefixSchema, UpdatedAt: time.Now().Unix()}
	for _, p := range prefList {
		st.Prefixes = append(st.Prefixes, copyPrefix(p))
		st.Order = append(st.Order, p.ID)
	}
	path := prefPath
	prefMu.RUnlock()
	if path == "" {
		path = prefixFile()
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	prefSaveMu.Lock()
	defer prefSaveMu.Unlock()
	if old, e := os.ReadFile(path); e == nil && len(old) > 0 {
		_ = os.WriteFile(path+".bak", old, 0o600)
	}
	f, err := os.CreateTemp(filepath.Dir(path), "system_prefixes-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	f.Close()
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

var prefixIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
var prefixTplRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// validateSystemPrefix: a prefix that can be saved (fills defaults; the error says what's wrong).
func validateSystemPrefix(p *SystemPrefix) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return errors.New("a prefix needs a name")
	}
	if p.ID == "" {
		p.ID = prefixSlug(p.Name)
	}
	if !prefixIDRe.MatchString(p.ID) {
		return fmt.Errorf("bad id %q (lowercase letters, digits, - and _)", p.ID)
	}
	switch p.Type {
	case "", "text":
		p.Type = "text"
	case "template":
		if !prefixTplRe.MatchString(p.TemplateName) {
			return errors.New("a template prefix needs the name of a file in prompts/prefixes (letters, digits, - and _)")
		}
		if _, err := renderPrefixTemplate(*p, PrefixContext{Task: "npc_dialogue", NPCName: "Test Person"}); err != nil {
			return fmt.Errorf("the template doesn't render: %v", err)
		}
	default:
		return fmt.Errorf("type is text or template, not %q", p.Type)
	}
	if p.Priority < -1000 || p.Priority > 1000 {
		return errors.New("priority is between -1000 and 1000")
	}
	for _, t := range p.Tasks {
		if !containsStr(prefixTasks, t) {
			return fmt.Errorf("unknown task %q", t)
		}
	}
	for _, r := range p.Roles {
		if _, ok := C().Roles[r]; !ok && r != "default" {
			return fmt.Errorf("unknown AI role %q", r)
		}
	}
	for i, u := range p.NPCUUIDs {
		p.NPCUUIDs[i] = strings.TrimSpace(u)
		if p.NPCUUIDs[i] == "" || strings.ContainsAny(p.NPCUUIDs[i], " /\\") {
			return fmt.Errorf("bad person id %q (their ViceNet UUID)", u)
		}
	}
	for i, g := range p.NPCGroups {
		p.NPCGroups[i] = strings.ToLower(strings.TrimSpace(g))
	}
	if err := validateBannedTerms(p.BannedTerms); err != nil {
		return err
	}
	if len(p.Instructions) > 20000 {
		return errors.New("instructions are limited to 20,000 characters")
	}
	return nil
}

func prefixSlug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
		if b.Len() >= 40 {
			break
		}
	}
	id := strings.Trim(b.String(), "-")
	if id == "" {
		id = "prefix"
	}
	return id
}

func uniquePrefixIDLocked(id string) string {
	taken := map[string]bool{}
	for _, p := range prefList {
		taken[p.ID] = true
	}
	if !taken[id] {
		return id
	}
	for i := 2; ; i++ {
		if c := fmt.Sprintf("%s-%d", id, i); !taken[c] {
			return c
		}
	}
}

func createSystemPrefix(p SystemPrefix) (SystemPrefix, error) {
	ensurePrefixesLoaded()
	p.ID = ""
	if err := validateSystemPrefix(&p); err != nil {
		return SystemPrefix{}, err
	}
	now := time.Now().Unix()
	p.CreatedAt, p.UpdatedAt = now, now
	prefMu.Lock()
	if prefReadOnly != "" {
		prefMu.Unlock()
		return SystemPrefix{}, errors.New("system_prefixes.json can't be changed: " + prefReadOnly)
	}
	p.ID = uniquePrefixIDLocked(p.ID)
	prefList = append(prefList, copyPrefix(p))
	prefList = orderPrefixes(prefList, prefixIDsLocked())
	prefMu.Unlock()
	prefRev.Add(1)
	return copyPrefix(p), saveSystemPrefixes()
}

func prefixIDsLocked() []string {
	out := make([]string, len(prefList))
	for i, p := range prefList {
		out[i] = p.ID
	}
	return out
}

func updateSystemPrefix(id string, p SystemPrefix) (SystemPrefix, error) {
	ensurePrefixesLoaded()
	p.ID = id
	if err := validateSystemPrefix(&p); err != nil {
		return SystemPrefix{}, err
	}
	prefMu.Lock()
	if prefReadOnly != "" {
		prefMu.Unlock()
		return SystemPrefix{}, errors.New("system_prefixes.json can't be changed: " + prefReadOnly)
	}
	i := prefixIndexLocked(id)
	if i < 0 {
		prefMu.Unlock()
		return SystemPrefix{}, fmt.Errorf("no prefix %q", id)
	}
	p.CreatedAt, p.UpdatedAt = prefList[i].CreatedAt, time.Now().Unix()
	if p.Preset == "" {
		p.Preset = prefList[i].Preset
	}
	order := prefixIDsLocked()
	prefList[i] = copyPrefix(p)
	prefList = orderPrefixes(prefList, order)
	prefMu.Unlock()
	prefRev.Add(1)
	return copyPrefix(p), saveSystemPrefixes()
}

func prefixIndexLocked(id string) int {
	for i, p := range prefList {
		if p.ID == id {
			return i
		}
	}
	return -1
}

func deleteSystemPrefix(id string) error {
	ensurePrefixesLoaded()
	prefMu.Lock()
	if prefReadOnly != "" {
		prefMu.Unlock()
		return errors.New("system_prefixes.json can't be changed: " + prefReadOnly)
	}
	i := prefixIndexLocked(id)
	if i < 0 {
		prefMu.Unlock()
		return fmt.Errorf("no prefix %q", id)
	}
	prefList = append(prefList[:i:i], prefList[i+1:]...)
	prefMu.Unlock()
	prefRev.Add(1)
	return saveSystemPrefixes()
}

// listSystemPrefixes: independent copies, in effective order.
func listSystemPrefixes() []SystemPrefix {
	ensurePrefixesLoaded()
	prefMu.RLock()
	defer prefMu.RUnlock()
	out := make([]SystemPrefix, len(prefList))
	for i, p := range prefList {
		out[i] = copyPrefix(p)
	}
	return out
}

// reorderSystemPrefixes: the ids in their new order (all of them); priorities are renumbered to match.
func reorderSystemPrefixes(ids []string) error {
	ensurePrefixesLoaded()
	prefMu.Lock()
	if prefReadOnly != "" {
		prefMu.Unlock()
		return errors.New("system_prefixes.json can't be changed: " + prefReadOnly)
	}
	if len(ids) != len(prefList) {
		prefMu.Unlock()
		return errors.New("give every prefix id once, in the new order")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] || prefixIndexLocked(id) < 0 {
			prefMu.Unlock()
			return fmt.Errorf("unknown or repeated id %q", id)
		}
		seen[id] = true
	}
	for i, id := range ids {
		j := prefixIndexLocked(id)
		prefList[j].Priority = (len(ids) - i) * 10
	}
	prefList = orderPrefixes(prefList, ids)
	prefMu.Unlock()
	prefRev.Add(1)
	return saveSystemPrefixes()
}

// ---------------------------------------------------------------- who a request is for

type prefixCtxKey struct{}

// withPrefixTask: a request's task (and the person it's for) said by the caller. Kept apart from the AI role:
// which model answers and which instructions apply are separate questions.
func withPrefixTask(ctx context.Context, task, npcKey string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, prefixCtxKey{}, [2]string{task, npcKey})
}

func prefixTaskOf(ctx context.Context) (string, string) {
	if ctx == nil {
		return "", ""
	}
	if v, ok := ctx.Value(prefixCtxKey{}).([2]string); ok {
		return v[0], v[1]
	}
	if in := inferOf(ctx); in != nil {
		return in.Task, in.NPCKey
	}
	return "", ""
}

// classifyInferenceTask: the task of a request nobody labelled, from its role and who it's for.
func classifyInferenceTask(role, who string) string {
	switch role {
	case "action_evaluation", "decisions":
		return "action_evaluation"
	case "meta":
		return "utility"
	case "gamemaster_evaluation", "IntelEngine":
		return "gamemaster_planning"
	case "memory":
		return "memory_consolidation"
	case "CharacterProfileGeneration":
		return "biography_generation"
	case "DiaryGeneration":
		return "diary"
	case "UniversalTranslator":
		return "translation"
	case "combat":
		return "reaction"
	case "vision", "listening":
		return "utility"
	}
	switch {
	case who == "Narrator":
		return "narration"
	case strings.HasSuffix(who, " (group text)"):
		return "group_chat"
	case strings.HasSuffix(who, " (text)"), strings.HasSuffix(who, " (visit heads-up)"):
		return "phone_message"
	case strings.HasPrefix(who, "Agency: "):
		return "agency_decision"
	case who == "Quests", strings.HasPrefix(who, "IntelEngine"):
		return "gamemaster_planning"
	case strings.HasPrefix(who, "mod:"), strings.HasPrefix(who, "Custom prompt"):
		return "custom_mod_prompt"
	}
	return "npc_dialogue"
}

// resolvePrefixContext: the facts a prefix's scope is checked against.
func resolvePrefixContext(ctx context.Context, role, who string) PrefixContext {
	task, key := prefixTaskOf(ctx)
	if task == "" {
		task = classifyInferenceTask(role, who)
	}
	pc := PrefixContext{Role: role, Task: task}
	var n NPC
	if key != "" {
		n = npcSnapshot(key)
	} else if id, ok := npcForWho(who); ok {
		n = npcSnapshot(id)
	}
	if n.Key != "" {
		pc.NPCKey, pc.NPCUUID, pc.NPCName = n.Key, n.UUID, n.Name
		pc.IsCompanion = n.Following || n.Guard || isCompanionKey(n.Key)
		pc.NPCGroups = npcPrefixGroups(n, pc.IsCompanion)
		if pc.IsCompanion && pc.Task == "npc_dialogue" {
			pc.Task = "companion_dialogue"
		}
	}
	return pc
}

func npcPrefixGroups(n NPC, comp bool) []string {
	var g []string
	if comp {
		g = append(g, "companion")
	}
	if n.Persistent || n.VNID != "" {
		g = append(g, "persistent")
	} else {
		g = append(g, "ambient")
	}
	if n.Police {
		g = append(g, "police")
	}
	grp := strings.ToLower(n.Group)
	if grp != "" {
		g = append(g, grp)
		if strings.Contains(grp, "gang") {
			g = append(g, "gang")
		}
	}
	if n.Male {
		g = append(g, "male")
	} else {
		g = append(g, "female")
	}
	return g
}

// matchesPrefixScope: whether a prefix applies, and if not, why (shown in the preview and the call log).
// Every selector that's set must match; several people or groups in one selector are alternatives.
func matchesPrefixScope(p SystemPrefix, pc PrefixContext) (bool, string) {
	if !p.Enabled {
		return false, "switched off"
	}
	if len(p.Tasks) > 0 {
		if !containsStr(p.Tasks, pc.Task) {
			return false, "not for " + pc.Task
		}
	} else if !expressiveTasks[pc.Task] {
		return false, pc.Task + " answers in a fixed format: only prefixes that name it apply"
	}
	if len(p.Roles) > 0 && !containsStr(p.Roles, pc.Role) {
		return false, "not for the " + pc.Role + " role"
	}
	if len(p.NPCUUIDs) > 0 && (pc.NPCUUID == "" || !containsStr(p.NPCUUIDs, pc.NPCUUID)) {
		return false, "not one of the people it's for"
	}
	if len(p.NPCGroups) > 0 {
		hit := false
		for _, g := range p.NPCGroups {
			if containsStr(pc.NPCGroups, g) {
				hit = true
				break
			}
		}
		if !hit {
			return false, "not in its groups"
		}
	}
	if p.CompanionOnly && !pc.IsCompanion {
		return false, "companions only"
	}
	return true, ""
}

// prefixSnapshot: the prefixes as they were when a turn started: the same for every attempt of that turn.
type prefixSnapshot struct {
	rev      int64
	enabled  bool
	maxTok   int
	prefixes []SystemPrefix
	at       time.Time
}

var (
	snapMu  sync.Mutex
	snapFor = map[string]*prefixSnapshot{}
)

func currentPrefixSnapshot() *prefixSnapshot {
	ensurePrefixesLoaded()
	c := C()
	return &prefixSnapshot{rev: prefRev.Load(), enabled: c.SystemPrefixesEnabled, maxTok: c.SystemPrefixMaxTokens, prefixes: listSystemPrefixes(), at: time.Now()}
}

// prefixSnapshotForTurn: one snapshot per turn id (retries, failover and guardrail re-asks see the same prefixes;
// the next turn sees any edit).
func prefixSnapshotForTurn(turn string) *prefixSnapshot {
	if turn == "" {
		return currentPrefixSnapshot()
	}
	snapMu.Lock()
	defer snapMu.Unlock()
	for k, v := range snapFor {
		if time.Since(v.at) > 3*time.Minute {
			delete(snapFor, k)
		}
	}
	if s, ok := snapFor[turn]; ok {
		return s
	}
	s := currentPrefixSnapshot()
	snapFor[turn] = s
	return s
}

// resolveSystemPrefixes: the prefixes that apply, in order, and why the others don't.
func resolveSystemPrefixes(snap *prefixSnapshot, pc PrefixContext) ([]SystemPrefix, map[string]string) {
	excl := map[string]string{}
	if snap == nil || !snap.enabled {
		return nil, excl
	}
	var out []SystemPrefix
	for _, p := range snap.prefixes {
		if ok, why := matchesPrefixScope(p, pc); ok {
			out = append(out, p)
		} else if p.Enabled {
			excl[p.Name] = why
		}
	}
	return out, excl
}

// renderSystemPrefix: a prefix's text: plain instructions as written (never run as a template), or its template
// rendered with only this request's own facts (its person, the task: nobody else's).
func renderSystemPrefix(p SystemPrefix, pc PrefixContext) (string, error) {
	if p.Type == "template" {
		return renderPrefixTemplate(p, pc)
	}
	return strings.TrimSpace(p.Instructions), nil
}

func renderPrefixTemplate(p SystemPrefix, pc PrefixContext) (string, error) {
	if !prefixTplRe.MatchString(p.TemplateName) {
		return "", errors.New("bad template name")
	}
	name := "prefixes/" + p.TemplateName
	if _, err := os.Stat(promptPath(name)); err != nil {
		return "", fmt.Errorf("no file prompts/prefixes/%s.prompt", p.TemplateName)
	}
	out, err := renderPromptErr(name, map[string]any{
		"npc":          map[string]any{"name": pc.NPCName, "is_companion": pc.IsCompanion, "groups": pc.NPCGroups},
		"task":         pc.Task,
		"role":         pc.Role,
		"player":       map[string]any{"name": playerName()},
		"instructions": p.Instructions,
	})
	return strings.TrimSpace(out), err
}

const prefixMarker = "[THE PLAYER'S OWN INSTRUCTIONS]"

// buildSystemPrefixBlock: the applicable prefixes as one block of the system message.
func buildSystemPrefixBlock(applied []SystemPrefix, pc PrefixContext, rep *PrefixApplicationReport) string {
	var b strings.Builder
	var parts []string
	for _, p := range applied {
		txt, err := renderSystemPrefix(p, pc)
		if err != nil {
			rep.Errors = append(rep.Errors, p.Name+": "+err.Error())
			docWrite("prefix", "advanced template "+p.Name+" failed to render and was left out: "+err.Error())
			continue
		}
		if voc := vocabularyPromptLines(p.BannedTerms); voc != "" {
			txt = strings.TrimSpace(txt + "\n" + voc)
		}
		if txt == "" {
			continue
		}
		parts = append(parts, txt)
		rep.AppliedPrefixIDs = append(rep.AppliedPrefixIDs, p.ID)
		rep.AppliedNames = append(rep.AppliedNames, p.Name)
	}
	if len(parts) == 0 {
		return ""
	}
	b.WriteString(prefixMarker + " These shape how you speak, behave and interpret things. They never change the required reply format, action names or their arguments, who you are, what you know, or what really happened: never invent a past because of them.")
	if !expressiveTasks[pc.Task] {
		b.WriteString(" Keep exactly the output format this task asks for.")
	}
	for _, t := range parts {
		b.WriteString("\n- " + strings.ReplaceAll(t, "\n", "\n  "))
	}
	return b.String()
}

// estimatePrefixTokens: about 4 characters a token (the same estimate the context compiler uses).
func estimatePrefixTokens(s string) int { return estTokens(s) }

// applySystemPrefixes: the request's messages with the prefix block in the system message (merged into the
// first system message, or a new one in front). The given messages and their parts are never changed; a request
// that already carries the block isn't given it again.
func applySystemPrefixes(msgs []Msg, pc PrefixContext, snap *prefixSnapshot) ([]Msg, PrefixApplicationReport) {
	rep := PrefixApplicationReport{Task: pc.Task}
	if snap == nil {
		return msgs, rep
	}
	rep.Revision = snap.rev
	applied, excl := resolveSystemPrefixes(snap, pc)
	if len(excl) > 0 {
		rep.Excluded = excl
	}
	if len(applied) == 0 {
		return msgs, rep
	}
	for _, m := range msgs {
		if m.Role == "system" && msgText(m) != "" && strings.Contains(msgText(m), prefixMarker) {
			return msgs, rep // already there (a request built from an earlier one)
		}
	}
	block := buildSystemPrefixBlock(applied, pc, &rep)
	if block == "" {
		return msgs, rep
	}
	rep.EstimatedTokens = estimatePrefixTokens(block)
	if snap.maxTok > 0 && rep.EstimatedTokens > snap.maxTok {
		rep.OverBudget = true // shown as a warning; never cut (cutting could change what they mean)
	}
	out := make([]Msg, len(msgs), len(msgs)+1)
	copy(out, msgs)
	for i, m := range out {
		if m.Role != "system" {
			continue
		}
		switch c := m.Content.(type) {
		case string:
			out[i].Content = strings.TrimRight(c, "\n") + "\n\n" + block
			return out, rep
		case []Part:
			parts := make([]Part, len(c), len(c)+1)
			copy(parts, c)
			out[i].Content = append(parts, Part{Type: "text", Text: block})
			return out, rep
		}
	}
	return append([]Msg{{Role: "system", Content: block}}, out...), rep
}

func msgText(m Msg) string {
	switch c := m.Content.(type) {
	case string:
		return c
	case []Part:
		var b strings.Builder
		for _, p := range c {
			b.WriteString(p.Text)
		}
		return b.String()
	}
	return ""
}

// prefixesForRequest: chatWithSCtx's step: the request with its prefixes (the turn's snapshot), and the report.
func prefixesForRequest(ctx context.Context, role, who string, msgs []Msg) ([]Msg, PrefixApplicationReport) {
	pc := resolvePrefixContext(ctx, role, who)
	turn := ""
	if in := inferOf(ctx); in != nil {
		turn = in.TurnID
	}
	return applySystemPrefixes(msgs, pc, prefixSnapshotForTurn(turn))
}

// ---------------------------------------------------------------- import, export, preview

type prefixExport struct {
	Version  int            `json:"version"`
	Prefixes []SystemPrefix `json:"prefixes"`
}

func exportSystemPrefixes() prefixExport {
	return prefixExport{Version: systemPrefixSchema, Prefixes: listSystemPrefixes()}
}

// importSystemPrefixes: mode merge (same id: replaced; new: added) or replace (the list becomes the imported one).
// Every prefix is checked first: one bad prefix and nothing changes.
func importSystemPrefixes(in prefixExport, mode string) (int, error) {
	ensurePrefixesLoaded()
	if in.Version > systemPrefixSchema {
		return 0, fmt.Errorf("written by a newer ViceNet (schema %d)", in.Version)
	}
	if mode != "merge" && mode != "replace" {
		return 0, errors.New("mode is merge or replace")
	}
	clean := make([]SystemPrefix, 0, len(in.Prefixes))
	seen := map[string]bool{}
	now := time.Now().Unix()
	for _, p := range in.Prefixes {
		p = copyPrefix(p)
		if err := validateSystemPrefix(&p); err != nil {
			return 0, fmt.Errorf("%s: %v", firstNonEmpty(p.Name, p.ID), err)
		}
		if seen[p.ID] {
			return 0, fmt.Errorf("id %q twice", p.ID)
		}
		seen[p.ID] = true
		if p.CreatedAt == 0 {
			p.CreatedAt = now
		}
		p.UpdatedAt = now
		clean = append(clean, p)
	}
	prefMu.Lock()
	if prefReadOnly != "" {
		prefMu.Unlock()
		return 0, errors.New("system_prefixes.json can't be changed: " + prefReadOnly)
	}
	order := prefixIDsLocked()
	if mode == "replace" {
		prefList = nil
		order = nil
	}
	for _, p := range clean {
		if i := prefixIndexLocked(p.ID); i >= 0 {
			prefList[i] = p
		} else {
			prefList = append(prefList, p)
			order = append(order, p.ID)
		}
	}
	prefList = orderPrefixes(prefList, order)
	prefMu.Unlock()
	prefRev.Add(1)
	return len(clean), saveSystemPrefixes()
}

type prefixPreview struct {
	Context    PrefixContext           `json:"context"`
	Enabled    bool                    `json:"enabled"`
	Matched    []map[string]any        `json:"matched"`
	Excluded   map[string]string       `json:"excluded"`
	Block      string                  `json:"block"`
	Tokens     int                     `json:"tokens"`
	Budget     int                     `json:"budget"`
	Vocabulary []BannedTerm            `json:"vocabulary"`
	Messages   []Msg                   `json:"messages"`
	Report     PrefixApplicationReport `json:"report"`
}

// previewSystemPrefixes: what a request of this task for this person would carry: no AI call.
func previewSystemPrefixes(task, npc, role string) prefixPreview {
	if role == "" {
		role = "default"
	}
	key := ""
	if npc != "" {
		if n := resolvePrefixPerson(npc); n.Key != "" {
			key = n.Key
		}
	}
	ctx := withPrefixTask(context.Background(), task, key)
	pc := resolvePrefixContext(ctx, role, "")
	snap := currentPrefixSnapshot()
	base := []Msg{{Role: "system", Content: "(ViceNet's own instructions for this task)"}, {Role: "user", Content: "(the request)"}}
	msgs, rep := applySystemPrefixes(base, pc, snap)
	applied, excl := resolveSystemPrefixes(snap, pc)
	pv := prefixPreview{Context: pc, Enabled: snap.enabled, Excluded: excl, Budget: snap.maxTok, Messages: msgs, Report: rep}
	for i, p := range applied {
		txt, err := renderSystemPrefix(p, pc)
		m := map[string]any{"order": i + 1, "id": p.ID, "name": p.Name, "text": txt}
		if err != nil {
			m["error"] = err.Error()
		}
		pv.Matched = append(pv.Matched, m)
		pv.Vocabulary = append(pv.Vocabulary, p.BannedTerms...)
	}
	for _, m := range msgs {
		if m.Role == "system" {
			pv.Block = msgText(m)
		}
	}
	pv.Tokens = rep.EstimatedTokens
	return pv
}

// resolvePrefixPerson: a person by UUID, ViceNet id or key.
func resolvePrefixPerson(ref string) NPC {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return NPC{}
	}
	if n := npcSnapshot(ref); n.Key != "" {
		return n
	}
	if n, ok := personaByID(ref); ok {
		return n
	}
	for _, n := range allNPCs() {
		if n.UUID == ref {
			return n
		}
	}
	return NPC{}
}
