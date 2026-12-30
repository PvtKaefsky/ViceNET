package main

// (2.2.56) The World Registry: one persistent, linked set of records for who owns what, which organizations
// exist (government, departments, parties, corporations, gangs, the player's crew), who holds which office,
// who belongs to what, gang territory, how organizations stand with each other, and official vehicle profiles.
//
// It's plain data: no AI call builds or reads it. Records are made deterministically (seeded by their ID),
// lazily where they can be (a property's owner when someone asks; a politician's full character only when they
// have to appear), and kept per save chain in world_registry.json. Everything is reachable through the external
// mod API, and mods change records field by field (overrides), never by replacing them, so removing a mod puts
// back exactly what was there.
//
// Precedence of a field's value, lowest to highest: procedural default < core ViceNet definition < a mod's
// override (by its priority) < a mod the player made authoritative for that record or domain < the player's own
// dashboard change.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------- records

// WRProperty: a building or piece of land. The legal owner, who manages it, who's responsible for it, who lives
// or works in it, and who has influence over it are separate.
type WRProperty struct {
	ID                string   `json:"propertyId"`
	Name              string   `json:"name"`
	Type              string   `json:"propertyType"` // government_office, police_station, courthouse, residence, commercial, warehouse...
	OwnerType         string   `json:"ownerType"`    // individual, family, business, corporation, government, government_department, political_organization, public_institution, nonprofit, gang, player, unknown
	OwnerID           string   `json:"ownerId"`
	ManagedBy         string   `json:"managedBy"`          // organization ID
	ResponsibleID     string   `json:"responsibleActorId"` // the official or person responsible (not the owner)
	ManagerID         string   `json:"propertyManagerId"`
	OccupantIDs       []string `json:"occupantIds"`
	OccupyingOrgID    string   `json:"occupyingOrganizationId"`
	InfluenceOrgIDs   []string `json:"influencingOrganizationIds"`
	BusinessID        string   `json:"associatedBusinessId"`
	Access            string   `json:"access"` // public, restricted, authorized_only, private_residence (context only: never game trespassing)
	X                 float64  `json:"x"`
	Y                 float64  `json:"y"`
	Z                 float64  `json:"z"`
	District          string   `json:"district"`
	Place             string   `json:"place"` // the game place name it was made from
	Source            string   `json:"source"`
	Persistent        bool     `json:"persistent"`
	PublicKnownOwner  bool     `json:"publicKnownOwner"` // the owner is common knowledge (government buildings)
	OwnerConfirmed    bool     `json:"ownerConfirmed"`   // set by the player, a mod or the core definitions (not a procedural guess)
	CreatedAt         string   `json:"createdAt"`
	Revision          int      `json:"revision"`
	ProviderRemovedBy string   `json:"providerRemoved,omitempty"`
	// (2.2.58) how the owner was set: procedural, player_confirmed, purchase:<questId>, mod:<name>, core
	OwnershipSource string `json:"ownershipSource,omitempty"`
	// (2.2.58) the businesses in the building (one building can have several; the player's business can rent)
	Businesses []WRBusinessRef `json:"businesses,omitempty"`
	// (2.3.6) the game's interior ID for it, learned when the player stood inside it as its owner (0: not known)
	InteriorID int64 `json:"interiorId,omitempty"`
	// (2.4.1) who owned the building before its owner was last changed (the dashboard, a sale): it goes back to them
	PrevOwnerID   string `json:"previousOwnerId,omitempty"`
	PrevOwnerType string `json:"previousOwnerType,omitempty"`
	// (2.4.4) what the player uses it for (a private residence, a headquarters...) and how, in their words: what
	// ViceNet goes by, over the game's name and kind of place
	Designation     string `json:"designation,omitempty"`
	DesignationNote string `json:"designationDescription,omitempty"`
	// (2.4.4) the building's money: what the player paid, when, the value now, the rent it brings in
	AcquiredPrice int    `json:"acquiredPrice,omitempty"`
	AcquiredAt    string `json:"acquiredAt,omitempty"`
	AcquiredDay   string `json:"acquiredDay,omitempty"` // (2.4.5) the game day (YYYY-MM-DD): for its value over time
	// (2.4.6) the place it came from in the location catalogue (locations.txt), and that place's flags
	CatalogueID    string `json:"catalogueId,omitempty"`
	CatalogueFlags string `json:"catalogueFlags,omitempty"`
	// (2.4.9) the same place registered twice under the game's name and the place list's name ("Mezzasega
	// Espresso - Tequesta" and "Mezzasega Espresso"): this one is kept as it was, but counts as the other one
	AliasOf string `json:"aliasOf,omitempty"`
	// (2.5.0) its permanent identity: the other names it's known by, the source records it was matched to
	// ("catalogue:L4868", "runtime:restaurants_and_bars:287D8848") and how ViceNet first came to know it (catalogue,
	// native_runtime, automatic_building, dashboard, external_mod, existing_legacy: not who owns it)
	Aliases         []string `json:"aliases,omitempty"`
	SourceKeys      []string `json:"sourceKeys,omitempty"`
	DiscoverySource string   `json:"discoverySource,omitempty"`
	// (2.5.1) where the player walked in (learned when its interior was found from inside): its map marker
	DoorX       float64 `json:"doorX,omitempty"`
	DoorY       float64 `json:"doorY,omitempty"`
	DoorZ       float64 `json:"doorZ,omitempty"`
	RentDaily   int     `json:"rentDaily,omitempty"`  // per game day from each tenant business (0: worked out)
	RentEarned  int     `json:"rentEarned,omitempty"` // lifetime
	RentPaidDay string  `json:"rentPaidDay,omitempty"`
	// (2.4.5) rent waiting to be paid in (the game didn't take it yet), the payment under way, the last days paid
	RentPending  int         `json:"rentPending,omitempty"`
	RentInFlight int         `json:"rentInFlight,omitempty"`
	RentLog      []WRRentDay `json:"rentLog,omitempty"`
	// (2.4.5) what it's worth now (worked out once a game day) and its sales
	EstValue     int         `json:"estimatedValue,omitempty"`
	ValuedDay    string      `json:"valuedDay,omitempty"`
	Transactions []WRPropTxn `json:"transactions,omitempty"`
}

// WRRentDay (2.4.5): a game day's rent from a building.
type WRRentDay struct {
	Day     string `json:"day"`
	Amount  int    `json:"amount"`
	Tenants int    `json:"tenants"`
}

// WRPropTxn (2.4.5): a building or business changing hands: bought, sold, given back.
type WRPropTxn struct {
	Kind  string `json:"kind"` // bought | sold | owner_set
	What  string `json:"what"` // building | business | business+building
	Price int    `json:"price,omitempty"`
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"`
	Day   string `json:"day,omitempty"`
	At    string `json:"at"`
}

// WRBusinessRef (2.2.58): a business operating in a property: who runs it (not the same as who owns the building).
type WRBusinessRef struct {
	ID        string `json:"businessId"`
	Name      string `json:"name"`
	Operator  string `json:"operatorId"` // "player" for the player's business
	ManagerID string `json:"managerId,omitempty"`
	// (2.3.6) the business's own leadership, kept apart from the building's owner (WRProperty.OwnerID): who owns
	// the business, who manages it now (one manager), whether the manager may sell it, and who held either before
	OwnerID        string   `json:"ownerId,omitempty"` // an actor, a ViceNet person or "player"
	Category       string   `json:"category,omitempty"`
	PropertyID     string   `json:"propertyId,omitempty"`
	ManagerCanSell bool     `json:"managerCanSell,omitempty"`
	ManagerSource  string   `json:"managerSource,omitempty"` // procedural, owner, sever, succession, acquisition, dashboard, mod:<name>
	PrevOwnerID    string   `json:"previousOwnerId,omitempty"`
	PrevManagerIDs []string `json:"previousManagerIds,omitempty"`
	CreatedAt      string   `json:"createdAt,omitempty"`
	// (2.3.6) bought by the player: the finalized acquisition (its record is in the registry's acquisitions)
	AcquisitionID    string `json:"acquisitionId,omitempty"`
	AcquiredGameDate string `json:"acquiredGameDate,omitempty"` // the in-game date ("December 28")
	AcquiredTxID     string `json:"acquisitionTransactionId,omitempty"`
	PurchasePrice    int    `json:"purchasePrice,omitempty"`
	IncludesProperty bool   `json:"includesProperty,omitempty"`
	// (2.5.0) the other names this business is known by, and the source records it was matched to
	Aliases    []string `json:"aliases,omitempty"`
	SourceKeys []string `json:"sourceKeys,omitempty"`
}

// WROrg: any organization: government, department, party, campaign, corporation, gang, crew, institution.
type WROrg struct {
	ID             string            `json:"organizationId"`
	Name           string            `json:"name"`
	Type           string            `json:"type"`
	LeaderID       string            `json:"leaderId"`
	LeaderSource   string            `json:"leaderSource"` // native_game, procedural, player, mod:<name>, core
	ParentID       string            `json:"parentOrganizationId"`
	Jurisdiction   string            `json:"jurisdiction"`
	WealthTier     string            `json:"wealthTier"`
	Source         string            `json:"source"` // core, native_game, procedural, player, mod:<name>
	NativeGroups   []string          `json:"nativeGroupIds"`
	NativeModels   []string          `json:"nativeModels"`
	VehicleProfile string            `json:"vehicleProfileId"`
	Roles          map[string]string `json:"roles"`         // actor -> role in it (leader, lieutenant, member, chair...)
	Publicly       bool              `json:"publiclyKnown"` // the public knows it exists (governments, parties, known gangs)
	Vacant         bool              `json:"leadershipVacant"`
	Description    string            `json:"description"`
	Revision       int               `json:"revision"`
	// (2.5.4) who owns it (shareholders), apart from who leads it (LeaderID) and who's in it (Roles)
	Owners []WROrganizationOwner `json:"owners,omitempty"`
}

// WROrganizationOwner (2.5.4): one person's stake in an organization. OwnershipBPS in basis points (10000 = 100%);
// Unspecified: a record that says they own part of it without saying how much (not the same as 0).
type WROrganizationOwner struct {
	ActorID       string `json:"actorId"`
	OwnershipBPS  int    `json:"ownershipBasisPoints"`
	Unspecified   bool   `json:"percentageUnspecified,omitempty"`
	Role          string `json:"role"`   // shareholder, founding_partner, managing_partner, heir...
	Source        string `json:"source"` // procedural, player, mod:<name>, succession
	AcquiredAt    string `json:"acquiredAt"`
	EndedAt       string `json:"endedAt,omitempty"`
	EndedWhy      string `json:"endedWhy,omitempty"`
	PubliclyKnown bool   `json:"publiclyKnown"`
}

// WRCommercialLink (2.5.4): a persisted acquaintance the ownership network made (an investor and an official,
// two investors): chosen once, deterministically, kept.
type WRCommercialLink struct {
	A      string `json:"a"`
	B      string `json:"b"`
	Kind   string `json:"kind"` // political_business_contact, district_investor
	Reason string `json:"reason"`
	Since  string `json:"since"`
}

// WROffice: a persistent position (one holder at a time when Unique).
type WROffice struct {
	ID              string `json:"officeId"`
	Title           string `json:"title"`
	OrgID           string `json:"organizationId"`
	HolderID        string `json:"holderId"`
	Jurisdiction    string `json:"jurisdiction"`
	Seat            string `json:"seat"`
	PropertyID      string `json:"officePropertyId"`
	VehicleProfile  string `json:"officialVehicleProfile"`
	SecurityProfile string `json:"securityProfile"`
	Kind            string `json:"kind"`   // elected, party, administration
	Unique          bool   `json:"unique"` // only one active holder
	Group           string `json:"group"`  // offices one actor can't hold together share no group... elected offices conflict with each other
	Public          bool   `json:"public"` // its holder is publicly known
	Occupation      string `json:"occupation"`
	Party           bool   `json:"partisan"` // the holder usually has a party
	Revision        int    `json:"revision"`
}

// WRActor: a lightweight person record: enough for others to know who the Governor is. A full ViceNet
// character is made only when they have to appear (ResolvedVN).
type WRActor struct {
	ID         string `json:"actorId"`
	First      string `json:"firstName"`
	Last       string `json:"lastName"`
	Male       bool   `json:"male"`
	Occupation string `json:"occupation"`
	OrgID      string `json:"organizationId"`
	OfficeID   string `json:"officeId"`
	WealthTier string `json:"wealthTier"`
	ResolvedVN string `json:"resolvedCharacterId"`
	Model      string `json:"pedModel"`
	Status     string `json:"status"` // active, dead, left
	Source     string `json:"source"`
	Revision   int    `json:"revision"`
}

func (a WRActor) Name() string { return strings.TrimSpace(a.First + " " + a.Last) }

// WRAffiliation: someone's membership (party, employer, gang, crew, organization).
type WRAffiliation struct {
	ID      string `json:"affiliationId"`
	ActorID string `json:"actorId"`
	OrgID   string `json:"organizationId"`
	Kind    string `json:"kind"` // party, employer, member, crew, gang
	Role    string `json:"role"`
	Since   string `json:"since"`
	Ended   string `json:"ended,omitempty"` // kept as history
	Source  string `json:"source"`
	// (2.2.65) why it ended: "died" (being revived opens it again), "moved" (another gang or department), "" by hand
	EndedWhy string `json:"endedWhy,omitempty"`
}

// WRTerritory: where an organization has influence (never legal ownership, never the game's hostility).
type WRTerritory struct {
	ID          string   `json:"territoryId"`
	OrgID       string   `json:"organizationId"`
	District    string   `json:"district"`
	Kind        string   `json:"kind"` // primary, shared, contested, limited, neutral
	Influence   int      `json:"influenceLevel"`
	PropertyIDs []string `json:"associatedPropertyIds"`
	X           float64  `json:"x"`
	Y           float64  `json:"y"`
	R           float64  `json:"radius"`
	Source      string   `json:"source"` // observed (ViceNet saw their people there), player, mod:<name>
	Revision    int      `json:"revision"`
}

// WRRel: how one organization stands with another (ViceNet's records, never the game's relationship groups).
type WRRel struct {
	Src    string `json:"sourceOrganizationId"`
	Tgt    string `json:"targetOrganizationId"`
	Rel    string `json:"relationship"` // allied, friendly, neutral, rival, hostile, commercial_partner, affiliated, subordinate, former_affiliate, unknown
	Value  int    `json:"relationshipValue"`
	Source string `json:"source"`
}

// WRVehProfile: an official or organization vehicle profile: models (checked against the game's own vehicle
// list when used), colours, condition and who comes with it.
type WRVehProfile struct {
	ID        string   `json:"profileId"`
	Name      string   `json:"name"`
	Models    []string `json:"models"`
	Colors    []string `json:"colors"`
	Condition string   `json:"condition"`
	Driver    bool     `json:"officialDriver"`
	Security  int      `json:"securityPersonnel"`
	Lights    bool     `json:"emergencyLights"`
	Source    string   `json:"source"`
	Revision  int      `json:"revision"`
}

// WROverride: a mod's (or the player's) field-level change to one record.
type WROverride struct {
	ID         string         `json:"overrideId"`
	ModID      string         `json:"modId"` // "dashboard" for the player
	RecordType string         `json:"recordType"`
	RecordID   string         `json:"recordId"`
	Fields     map[string]any `json:"fields"`
	Original   map[string]any `json:"original"`
	Priority   int            `json:"priority"`
	Persistent bool           `json:"persistent"`
	At         string         `json:"timestamp"`
	Revision   int            `json:"revision"`
}

// WRProvider: a mod that says it provides some domains of the world.
type WRProvider struct {
	ModID         string   `json:"modId"`
	Provides      []string `json:"provides"`
	Priority      int      `json:"priority"`
	Authoritative bool     `json:"authoritative"` // what the mod asked for
	Approved      bool     `json:"approved"`      // what the player allowed (Authoritative only counts when approved)
	At            string   `json:"registeredAt"`
	Removed       bool     `json:"removed"`
}

type WRHistory struct {
	At   string `json:"at"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	Org  string `json:"organizationId,omitempty"`
}

type worldStore struct {
	Version     int                       `json:"version"`
	Seeded      int                       `json:"seeded"` // the seed version applied
	Next        int                       `json:"next"`
	Props       map[string]*WRProperty    `json:"properties"`
	Orgs        map[string]*WROrg         `json:"organizations"`
	Offices     map[string]*WROffice      `json:"offices"`
	Actors      map[string]*WRActor       `json:"actors"`
	Affils      map[string]*WRAffiliation `json:"affiliations"`
	Terrs       map[string]*WRTerritory   `json:"territories"`
	Rels        map[string]*WRRel         `json:"relationships"`
	VehProfiles map[string]*WRVehProfile  `json:"vehicleProfiles"`
	Overrides   map[string]*WROverride    `json:"overrides"`
	Providers   map[string]*WRProvider    `json:"providers"`
	Authority   map[string]string         `json:"authoritative"` // "type:id" or a domain -> the mod the player made authoritative
	History     []WRHistory               `json:"history"`
	Identified  map[string]string         `json:"identified"`  // ViceNet person -> the gang the game put them in (noted once)
	EventQuests map[string]string         `json:"eventQuests"` // quest id -> the world event it is (political, government, property, gang)
	FollowUps   map[string]*WRFollowUp    `json:"followUps"`   // (2.2.58) parent quest id -> the opportunity that came of it
	// (2.3.6) business sales to the player: offers, accepted deals, payments and finalized acquisitions
	Acquisitions map[string]*WRAcquisition `json:"acquisitions"`
	// (2.3.6) one-time facts already given to someone (business-acquisition:<businessId>:<transactionId>:<npcId>)
	MemoryKeys map[string]string `json:"memoryKeys"`
	// (2.4.6) the location catalogue's homes registered for this revision of the catalogue (once per save chain)
	ResidentialSeeded string `json:"residentialSeeded,omitempty"`
	// (2.5.0) permanent identities: the identity migration applied, retired business IDs -> the business they are
	// now, and pairs of properties the player said are different places ("prop_a|prop_b", the lower ID first)
	PropertyIdentityVersion int               `json:"propertyIdentityVersion,omitempty"`
	BusinessAliases         map[string]string `json:"businessAliases,omitempty"`
	RejectedPropertyMatches map[string]bool   `json:"rejectedPropertyMatches,omitempty"`
	// (2.5.0) properties found to be the same place whose records disagree (two purchases, two authoritative
	// owners...): waiting for the player on the dashboard
	PropertyConflicts map[string]*PropertyConflict `json:"propertyConflicts,omitempty"`
	// (2.5.4) corporate ownership: the migration applied, and the acquaintances the network made
	CorporateOwnershipVersion int                `json:"corporateOwnershipVersion,omitempty"`
	CommercialLinks           []WRCommercialLink `json:"commercialLinks,omitempty"`
	// (2.5.4) commercial acquaintances that ended (a sale, a new manager): "a|b" -> how they knew each other
	FormerCommercial map[string]string `json:"formerCommercial,omitempty"`
}

var (
	wrMu    sync.Mutex
	wr      = newWorldStore()
	wrDirty bool
	wrPath  string
	wrCache = map[string]any{} // "type:id" -> the effective record (cleared on any change)
)

func newWorldStore() *worldStore {
	return &worldStore{Version: 1, Props: map[string]*WRProperty{}, Orgs: map[string]*WROrg{}, Offices: map[string]*WROffice{},
		Actors: map[string]*WRActor{}, Affils: map[string]*WRAffiliation{}, Terrs: map[string]*WRTerritory{}, Rels: map[string]*WRRel{},
		VehProfiles: map[string]*WRVehProfile{}, Overrides: map[string]*WROverride{}, Providers: map[string]*WRProvider{}, Authority: map[string]string{}}
}

func worldFile() string { return filepath.Join(chainDir(), "world_registry.json") }

// loadWorld: the registry of the current save chain (made and seeded the first time).
func loadWorld() {
	p := worldFile()
	wrMu.Lock()
	if wrPath == p && wr.Seeded > 0 {
		wrMu.Unlock()
		return
	}
	st := newWorldStore()
	if b, err := os.ReadFile(p); err == nil {
		if json.Unmarshal(b, st) != nil {
			st = newWorldStore()
		}
	}
	fixMaps(st)
	reconcileAcqs(st) // (2.3.6) a purchase payment cut off by a crash: uncertain, never paid twice
	resume := acqUnfinished(st)
	wr, wrPath, wrCache, bizIdx, accessIdx = st, p, map[string]any{}, nil, nil
	propIdx, comIdx = nil, nil
	rebuildIdentitySnapshotLocked() // (2.5.0)
	rebuildGangCacheLocked()
	wrMu.Unlock()
	seedWorld()
	// (2.5.0) records registered twice made one, before anything else uses the registry (purchases resumed below
	// included); the staff's references follow (identityStaffPass: at start from main, else in the background)
	wrMu.Lock()
	identityRegistryPassLocked()
	corporateOwnershipMigrationLocked() // (2.5.4) after the identities: every company that owns a building has its owners
	wrMu.Unlock()
	if identityStarted.Load() {
		go identityStaffPass() // (quick when there's nothing to do)
	}
	if resume {
		go resumeAcquisitions() // (2.3.6) paid and not finished (a crash between): finished now, no new payment
	}
}

func fixMaps(st *worldStore) {
	if st.Props == nil {
		st.Props = map[string]*WRProperty{}
	}
	if st.Orgs == nil {
		st.Orgs = map[string]*WROrg{}
	}
	if st.Offices == nil {
		st.Offices = map[string]*WROffice{}
	}
	if st.Actors == nil {
		st.Actors = map[string]*WRActor{}
	}
	if st.Affils == nil {
		st.Affils = map[string]*WRAffiliation{}
	}
	if st.Terrs == nil {
		st.Terrs = map[string]*WRTerritory{}
	}
	if st.Rels == nil {
		st.Rels = map[string]*WRRel{}
	}
	if st.VehProfiles == nil {
		st.VehProfiles = map[string]*WRVehProfile{}
	}
	if st.Overrides == nil {
		st.Overrides = map[string]*WROverride{}
	}
	if st.Providers == nil {
		st.Providers = map[string]*WRProvider{}
	}
	if st.Authority == nil {
		st.Authority = map[string]string{}
	}
	if st.Identified == nil {
		st.Identified = map[string]string{}
	}
	if st.EventQuests == nil {
		st.EventQuests = map[string]string{}
	}
	if st.FollowUps == nil {
		st.FollowUps = map[string]*WRFollowUp{}
	}
	if st.Acquisitions == nil {
		st.Acquisitions = map[string]*WRAcquisition{}
	}
	if st.MemoryKeys == nil {
		st.MemoryKeys = map[string]string{}
	}
	if st.BusinessAliases == nil { // (2.5.0)
		st.BusinessAliases = map[string]string{}
	}
	if st.RejectedPropertyMatches == nil {
		st.RejectedPropertyMatches = map[string]bool{}
	}
	if st.PropertyConflicts == nil {
		st.PropertyConflicts = map[string]*PropertyConflict{}
	}
	if st.FormerCommercial == nil { // (2.5.4)
		st.FormerCommercial = map[string]string{}
	}
}

// worldLocked: the store, loaded (caller holds wrMu after this returns).
func worldEnsure() {
	wrMu.Lock()
	ok := wrPath == worldFile() && wr.Seeded > 0
	wrMu.Unlock()
	if !ok {
		loadWorld()
	}
}

func saveWorldLocked() {
	wrDirty = false
	colDirty.Store(true) // (2.2.65) who knows whom through their organizations
	wrCache = map[string]any{}
	bizIdx, accessIdx = nil, nil // (2.3.6) who leads which business: rebuilt on the next look
	propIdx = nil                // (2.5.0) the identity index: rebuilt on the next look
	comIdx = nil                 // (2.5.4) the commercial network: rebuilt on the next look
	rebuildIdentitySnapshotLocked()
	invalidateListCache() // (2.4.6) the dashboard's paged lists
	rebuildGangCacheLocked()
	b, err := json.MarshalIndent(wr, "", " ")
	if err != nil {
		return
	}
	if wrPath == "" {
		wrPath = worldFile()
	}
	_ = os.MkdirAll(filepath.Dir(wrPath), 0o755)
	tmp := wrPath + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, wrPath)
	}
}

func saveWorld() {
	wrMu.Lock()
	saveWorldLocked()
	wrMu.Unlock()
}

func wrNow() string { return time.Now().Format(time.RFC3339) }

// wrNewID: a new record ID with a prefix ("prop", "wa", "aff"...).
func wrNewIDLocked(prefix string) string {
	wr.Next++
	return fmt.Sprintf("%s_%05d", prefix, wr.Next)
}

func wrHistLocked(kind, org, text string) {
	wr.History = append(wr.History, WRHistory{At: wrNow(), Kind: kind, Text: text, Org: org})
	if len(wr.History) > 400 {
		wr.History = wr.History[len(wr.History)-400:]
	}
}

// ---------------------------------------------------------------- record types, generically

var wrTypes = []string{"property", "organization", "government_office", "actor", "affiliation", "territory", "org_relationship", "vehicle_profile"}

// wrBaseLocked: the base record (before overrides) of a type, as a pointer, or nil.
func wrBaseLocked(typ, id string) any {
	switch typ {
	case "property":
		if v := wr.Props[id]; v != nil {
			return v
		}
	case "organization":
		if v := wr.Orgs[id]; v != nil {
			return v
		}
	case "government_office":
		if v := wr.Offices[id]; v != nil {
			return v
		}
	case "actor":
		if v := wr.Actors[id]; v != nil {
			return v
		}
	case "affiliation":
		if v := wr.Affils[id]; v != nil {
			return v
		}
	case "territory":
		if v := wr.Terrs[id]; v != nil {
			return v
		}
	case "org_relationship":
		if v := wr.Rels[id]; v != nil {
			return v
		}
	case "vehicle_profile":
		if v := wr.VehProfiles[id]; v != nil {
			return v
		}
	}
	return nil
}

func toMap(v any) map[string]any {
	b, _ := json.Marshal(v)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	return m
}

// overrideRank: where an override stands (higher wins).
func overrideRankLocked(o *WROverride) int {
	if o.ModID == "dashboard" {
		return 4
	}
	if a := wr.Authority[o.RecordType+":"+o.RecordID]; strings.EqualFold(a, o.ModID) {
		return 3
	}
	for dom, a := range wr.Authority {
		if strings.EqualFold(a, o.ModID) && domainCovers(dom, o.RecordType) {
			return 3
		}
	}
	if p := wr.Providers[strings.ToLower(o.ModID)]; p != nil && p.Authoritative && p.Approved {
		for _, d := range p.Provides {
			if domainCovers(d, o.RecordType) {
				return 3
			}
		}
	}
	return 2
}

// domainCovers: a provider domain ("government.offices", "property.ownership") covers a record type.
func domainCovers(domain, typ string) bool {
	d := strings.ToLower(domain)
	switch typ {
	case "property":
		return strings.HasPrefix(d, "property") || d == "corporate.ownership"
	case "government_office":
		return strings.HasPrefix(d, "government.offices") || d == "government.leadership" || d == "institutional.leadership"
	case "organization":
		return strings.HasPrefix(d, "organization") || strings.HasPrefix(d, "politics") || d == "government.leadership" || d == "institutional.leadership" || d == "corporate.ownership" || strings.HasPrefix(d, "gangs")
	case "affiliation":
		return strings.HasPrefix(d, "politics.affiliation") || strings.HasPrefix(d, "organization.membership") || d == "political.affiliation"
	case "vehicle_profile":
		return strings.HasPrefix(d, "vehicle")
	case "territory":
		return strings.HasPrefix(d, "territor") || strings.HasPrefix(d, "property.boundaries")
	case "actor":
		return d == "government.leadership" || d == "institutional.leadership"
	}
	return false
}

// overridesForLocked: the live overrides of a record, lowest precedence first.
func overridesForLocked(typ, id string) []*WROverride {
	var l []*WROverride
	for _, o := range wr.Overrides {
		if o.RecordType == typ && o.RecordID == id {
			if p := wr.Providers[strings.ToLower(o.ModID)]; p != nil && p.Removed {
				continue
			}
			l = append(l, o)
		}
	}
	sort.SliceStable(l, func(i, j int) bool {
		ri, rj := overrideRankLocked(l[i]), overrideRankLocked(l[j])
		if ri != rj {
			return ri < rj
		}
		if l[i].Priority != l[j].Priority {
			return l[i].Priority < l[j].Priority
		}
		return l[i].At < l[j].At
	})
	return l
}

// effectiveLocked: the record with its overrides applied, into out (a pointer to the record's type).
func effectiveLocked(typ, id string, out any) bool {
	if typ == "property" { // (2.5.0) an old ID is the property it's now part of: one record, one cache entry
		if id = canonicalPropertyIDLocked(id); id == "" {
			return false
		}
	}
	base := wrBaseLocked(typ, id)
	if base == nil {
		return false
	}
	ck := typ + ":" + id
	if c, ok := wrCache[ck]; ok {
		b, _ := json.Marshal(c)
		return json.Unmarshal(b, out) == nil
	}
	ovs := overridesForLocked(typ, id)
	if len(ovs) == 0 {
		b, _ := json.Marshal(base)
		_ = json.Unmarshal(b, out)
		wrCache[ck] = base
		return true
	}
	m := toMap(base)
	for _, o := range ovs {
		for k, v := range o.Fields {
			m[k] = v
		}
	}
	b, _ := json.Marshal(m)
	if json.Unmarshal(b, out) != nil {
		b, _ = json.Marshal(base)
		_ = json.Unmarshal(b, out)
	}
	wrCache[ck] = m
	return true
}

// effectivePropLocked: effectiveLocked for a property that is only looked at under wrMu. Without overrides it is
// the record itself, not a copy through JSON (looks through every property did that for each one): never change it.
func effectivePropLocked(id string) (*WRProperty, bool) {
	id = canonicalPropertyIDLocked(id) // an old ID is the property it's now part of, as in effectiveLocked
	base := wr.Props[id]
	if base == nil {
		return nil, false
	}
	ck := "property:" + id
	c, ok := wrCache[ck]
	if !ok && len(overridesForLocked("property", id)) == 0 {
		c = base
		wrCache[ck] = base
	}
	if p, ok := c.(*WRProperty); ok {
		return p, true
	}
	var e WRProperty
	if !effectiveLocked("property", id, &e) {
		return nil, false
	}
	return &e, true
}

// recordFieldsOK: the fields an override names all exist on the record (and aren't its ID): a mod can't add or
// rename fields by accident.
func recordFieldsOK(typ string, base any, fields map[string]any) error {
	m := toMap(base)
	idKey := map[string]string{"property": "propertyId", "organization": "organizationId", "government_office": "officeId", "actor": "actorId",
		"affiliation": "affiliationId", "territory": "territoryId", "vehicle_profile": "profileId"}[typ]
	if len(fields) == 0 {
		return fmt.Errorf("no fields")
	}
	for k := range fields {
		if k == idKey || k == "revision" || (typ == "property" && propertyIdentityField[k]) {
			return fmt.Errorf("%s can't be overridden", k)
		}
		if _, ok := m[k]; !ok && !structHasJSONField(base, k) { // (2.4.4) a field left out when empty is still a field
			return fmt.Errorf("%s has no field %q", typ, k)
		}
	}
	// the values must fit the record's types
	for k, v := range fields {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	probe := map[string]func() any{"property": func() any { return &WRProperty{} }, "organization": func() any { return &WROrg{} },
		"government_office": func() any { return &WROffice{} }, "actor": func() any { return &WRActor{} }, "affiliation": func() any { return &WRAffiliation{} },
		"territory": func() any { return &WRTerritory{} }, "org_relationship": func() any { return &WRRel{} }, "vehicle_profile": func() any { return &WRVehProfile{} }}[typ]
	if probe == nil {
		return fmt.Errorf("unknown record type %q", typ)
	}
	if err := json.Unmarshal(b, probe()); err != nil {
		return fmt.Errorf("a value doesn't fit its field: %v", err)
	}
	return nil
}

// setOverride: a mod's or the player's field-level change. Same mod, same record: merged into its override.
func wrSetOverride(modID, typ, id string, fields map[string]any, priority int, persistent bool) (*WROverride, error) {
	worldEnsure()
	modID = strings.TrimSpace(modID)
	if modID == "" {
		return nil, fmt.Errorf("modId is needed")
	}
	wrMu.Lock()
	defer wrMu.Unlock()
	if typ == "property" { // (2.5.0) a change through an old ID goes to the property it's now part of
		if c := canonicalPropertyIDLocked(id); c != "" {
			id = c
		}
	}
	base := wrBaseLocked(typ, id)
	if base == nil {
		return nil, fmt.Errorf("no %s %q", typ, id)
	}
	if err := recordFieldsOK(typ, base, fields); err != nil {
		return nil, err
	}
	if err := wrValidateRefsLocked(typ, fields); err != nil {
		return nil, err
	}
	if typ == "government_office" {
		if h, ok := fields["holderId"].(string); ok && h != "" {
			if err := officeConflictLocked(id, h); err != nil {
				return nil, err
			}
		}
	}
	oid := strings.ToLower(modID) + "|" + typ + "|" + id
	o := wr.Overrides[oid]
	orig := toMap(base)
	if o == nil {
		o = &WROverride{ID: oid, ModID: modID, RecordType: typ, RecordID: id, Fields: map[string]any{}, Original: map[string]any{}}
		wr.Overrides[oid] = o
	}
	for k, v := range fields {
		if _, had := o.Original[k]; !had {
			o.Original[k] = orig[k]
		}
		o.Fields[k] = v
	}
	o.Priority, o.Persistent, o.At = priority, persistent, wrNow()
	o.Revision++
	bumpRevisionLocked(typ, id)
	saveWorldLocked()
	go worldEvent("world.record_overridden", map[string]any{"modId": modID, "recordType": typ, "recordId": id, "fields": wrKeys(fields)},
		fmt.Sprintf("%s changed %s %s (%s)", modID, typ, id, strings.Join(wrKeys(fields), ", ")))
	if typ == "property" {
		go worldEvent("property.external_override_applied", map[string]any{"propertyId": id, "modId": modID}, "")
	}
	c := *o
	return &c, nil
}

func wrKeys(m map[string]any) []string {
	var l []string
	for k := range m {
		l = append(l, k)
	}
	sort.Strings(l)
	return l
}

// removeOverride: one mod's change to a record taken back (the record as it was underneath).
func wrRemoveOverride(modID, typ, id string) bool {
	worldEnsure()
	wrMu.Lock()
	defer wrMu.Unlock()
	if typ == "property" { // (2.5.0)
		if c := canonicalPropertyIDLocked(id); c != "" {
			id = c
		}
	}
	oid := strings.ToLower(modID) + "|" + typ + "|" + id
	if wr.Overrides[oid] == nil {
		return false
	}
	delete(wr.Overrides, oid)
	bumpRevisionLocked(typ, id)
	saveWorldLocked()
	go worldEvent("world.record_restored", map[string]any{"modId": modID, "recordType": typ, "recordId": id}, "")
	if typ == "property" {
		go worldEvent("property.external_override_removed", map[string]any{"propertyId": id, "modId": modID}, "")
	}
	return true
}

func bumpRevisionLocked(typ, id string) {
	switch typ {
	case "property":
		if v := wr.Props[id]; v != nil {
			v.Revision++
		}
	case "organization":
		if v := wr.Orgs[id]; v != nil {
			v.Revision++
		}
	case "government_office":
		if v := wr.Offices[id]; v != nil {
			v.Revision++
		}
	case "actor":
		if v := wr.Actors[id]; v != nil {
			v.Revision++
		}
	case "territory":
		if v := wr.Terrs[id]; v != nil {
			v.Revision++
		}
	case "vehicle_profile":
		if v := wr.VehProfiles[id]; v != nil {
			v.Revision++
		}
	}
	delete(wrCache, typ+":"+id)
}

// wrValidateRefsLocked: IDs an override points at must exist (an actor, an organization, a property, an office).
func wrValidateRefsLocked(typ string, fields map[string]any) error {
	chk := func(k string, ok func(string) bool) error {
		if s, isS := fields[k].(string); isS && s != "" && !ok(s) {
			return fmt.Errorf("%s %q doesn't exist", k, s)
		}
		return nil
	}
	org := func(s string) bool { return wr.Orgs[s] != nil }
	prop := func(s string) bool { return wr.Props[s] != nil }
	act := func(s string) bool { return actorExistsLocked(s) }
	owner := func(s string) bool { return actorExistsLocked(s) || org(s) }
	if typ == "organization" { // (2.5.4) its owners: real people, each once, sensible shares
		if err := validateOwnersFieldLocked(fields["owners"]); err != nil {
			return err
		}
	}
	for k, f := range map[string]func(string) bool{"ownerId": owner, "managedBy": org, "responsibleActorId": act, "propertyManagerId": act,
		"occupyingOrganizationId": org, "leaderId": act, "parentOrganizationId": org, "organizationId": org, "holderId": act,
		"officePropertyId": prop, "actorId": act} {
		if err := chk(k, f); err != nil {
			return err
		}
	}
	return nil
}

// actorExistsLocked: a lazy actor, a ViceNet person (vn-...), or the player.
func actorExistsLocked(id string) bool {
	if id == "player" || wr.Actors[id] != nil {
		return true
	}
	if strings.HasPrefix(id, "vn-") || strings.HasPrefix(id, "vn:") {
		_, ok := personaByID(strings.TrimPrefix(id, "vn:"))
		return ok
	}
	return false
}

// ---------------------------------------------------------------- providers

func registerProvider(p WRProvider) (*WRProvider, error) {
	worldEnsure()
	k := strings.ToLower(strings.TrimSpace(p.ModID))
	if k == "" || k == "dashboard" {
		return nil, fmt.Errorf("modId is needed (and can't be \"dashboard\")")
	}
	wrMu.Lock()
	old := wr.Providers[k]
	p.At = wrNow()
	if old != nil {
		p.Approved = old.Approved // the player's say stays
	}
	p.Removed = false
	wr.Providers[k] = &p
	saveWorldLocked()
	wrMu.Unlock()
	worldEvent("world.provider_registered", map[string]any{"modId": p.ModID, "provides": p.Provides, "authoritative": p.Authoritative}, "")
	c := p
	return &c, nil
}

// removeProvider: the mod is gone: its overrides stop applying (kept unless purge, so turning it back on restores
// them), and the records underneath show again.
func removeProvider(modID string, purge bool) bool {
	worldEnsure()
	k := strings.ToLower(strings.TrimSpace(modID))
	wrMu.Lock()
	p := wr.Providers[k]
	found := p != nil
	if p == nil {
		p = &WRProvider{ModID: modID}
		wr.Providers[k] = p
	}
	p.Removed = true
	n := 0
	for id, o := range wr.Overrides {
		if strings.EqualFold(o.ModID, modID) {
			n++
			found = true
			if purge {
				delete(wr.Overrides, id)
			}
		}
	}
	for _, pr := range wr.Props {
		if pr.Source == "mod:"+modID {
			pr.ProviderRemovedBy = modID
		}
	}
	wrCache, bizIdx, accessIdx = map[string]any{}, nil, nil
	saveWorldLocked()
	wrMu.Unlock()
	if found {
		worldEvent("world.provider_removed", map[string]any{"modId": modID, "overrides": n, "purged": purge}, "")
	}
	return found
}

// setAuthority: the player makes a mod authoritative for a record ("type:id") or a domain; mod "" clears it.
func setAuthority(key, modID string) {
	worldEnsure()
	wrMu.Lock()
	if modID == "" {
		delete(wr.Authority, key)
	} else {
		wr.Authority[key] = modID
	}
	saveWorldLocked()
	wrMu.Unlock()
}

// ---------------------------------------------------------------- events

// worldEvent: a structured event on ViceNet's bus for mods and triggers. Administrative: no memories, no
// relationship changes, no AI call (only a trigger someone wrote for it would do anything).
func worldEvent(typ string, data map[string]any, text string) {
	if data == nil {
		data = map[string]any{}
	}
	if text == "" {
		b, _ := json.Marshal(data)
		text = typ + " " + string(b)
	}
	data["text"] = text
	evMu.Lock()
	evID++
	e := Event{ID: evID, Time: time.Now(), Kind: typ, Type: typ, Data: data, Importance: 1, Expires: time.Now().Add(10 * time.Minute), Text: text, Source: "world_registry"}
	evMu.Unlock()
	busMu.Lock()
	for ch := range busSubs {
		select {
		case ch <- e:
		default:
		}
	}
	busMu.Unlock()
	logBus(e)
	docWrite("world", text)
	go fireTriggers(e)
}

// worldEventTypes: every event the registry sends (registered so the Triggers page and mods see them).
var worldEventTypes = []string{
	"property.registered", "property.owner_changed", "property.occupant_added", "property.occupant_removed", "property.management_changed",
	"property.classification_changed", "property.external_override_applied", "property.external_override_removed",
	"organization.created", "organization.registered", "organization.native_detected", "organization.leader_changed", "organization.leadership_vacant",
	"organization.member_joined", "organization.member_left", "organization.member_died", "organization.member_identified", "organization.member_role_changed",
	"organization.property_acquired", "organization.property_released", "organization.relationship_changed", "organization.alliance_formed",
	"organization.alliance_ended", "organization.territory_registered", "organization.territory_influence_changed", "organization.territory_contested",
	"organization.event_started", "organization.event_completed",
	"government.office_created", "government.official_assigned", "government.official_removed", "government.department_changed",
	"government.property_assigned", "government.official_visit_started", "government.official_visit_completed",
	"politics.party_registered", "politics.party_membership_changed", "politics.party_leader_changed", "politics.official_appointed",
	"politics.campaign_event_started", "politics.campaign_event_completed", "politics.public_announcement",
	"vehicle.official_profile_assigned", "vehicle.official_transport_spawned", "vehicle.official_transport_arrived",
	"world.provider_registered", "world.provider_removed", "world.record_overridden", "world.record_restored", "world.record_updated",
}

func init() {
	for _, t := range worldEventTypes {
		schema(t, strings.ReplaceAll(t, "_", " "), "(2.2.56) World Registry: "+strings.ReplaceAll(strings.ReplaceAll(t, ".", ": "), "_", " ")+". Administrative: no dialogue or memory comes of it by itself.", false, 10*time.Minute, "{{ text }}")
	}
}

// structHasJSONField (2.4.4): the record type has a field of that JSON name (empty ones are left out of its JSON).
func structHasJSONField(v any, name string) bool {
	t := reflect.TypeOf(v)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return false
	}
	for i := 0; i < t.NumField(); i++ {
		if tag := strings.Split(t.Field(i).Tag.Get("json"), ",")[0]; tag == name {
			return true
		}
	}
	return false
}
