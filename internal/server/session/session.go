package session

import (
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"github.com/guycole/daring-cyclops/internal/server/records"
	"github.com/guycole/daring-cyclops/internal/server/settings"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ---------------------------------------------------------------------------
// Domain enumerations — mirror proto enums, no proto imports.
// ---------------------------------------------------------------------------

// SessionState tracks the lifecycle phase of a game session.
type SessionState int

const (
	SessionStateUnspecified SessionState = 0
	SessionStateWaiting     SessionState = 1 // created, no ship activated yet
	SessionStateActive      SessionState = 2 // at least one ship is active
	SessionStateEnded       SessionState = 3 // victory condition met
)

func (s SessionState) String() string {
	switch s {
	case SessionStateWaiting:
		return "WAITING"
	case SessionStateActive:
		return "ACTIVE"
	case SessionStateEnded:
		return "ENDED"
	default:
		return "UNSPECIFIED"
	}
}

// GameMode determines whether a session uses a fixed seed.
type GameMode int

const (
	GameModeUnspecified GameMode = 0
	GameModeRegular     GameMode = 1 // randomised game
	GameModeTournament  GameMode = 2 // seeded via tournament_name
)

// Side identifies which team a player belongs to.
type Side int

const (
	SideUnspecified Side = 0
	SideFederation  Side = 1
	SideEmpire      Side = 2
)

func (s Side) String() string {
	switch s {
	case SideFederation:
		return "FEDERATION"
	case SideEmpire:
		return "EMPIRE"
	default:
		return "UNSPECIFIED"
	}
}

// PlayerState represents what a player occupying a ship slot is doing.
type PlayerState int

const (
	PlayerStateUnoccupied PlayerState = 1 // slot has no player
	PlayerStateLobby      PlayerState = 2 // player connected, not yet active
	PlayerStateActive     PlayerState = 3 // ship is live in the game
	PlayerStateKillQueue  PlayerState = 4 // ship was destroyed; waiting to respawn
)

// ---------------------------------------------------------------------------
// Ship registry
// ---------------------------------------------------------------------------

type ShipType int

const (
	ShipTypeUnspecified ShipType = iota
	ShipTypeScout
	ShipTypeFighter
	ShipTypeMiner
	ShipTypeFlagship
)

type shipClass struct {
	kind               ShipType
	federation, empire [5]string
}

// Slot order is class first, then row within the manual's ship table.
var shipRegistry = [...]shipClass{
	{ShipTypeScout,
		[5]string{"Lazor", "Nike", "Rapier", "Saber", "Vanir"},
		[5]string{"Dirk", "Griffin", "Hornet", "Talon", "Wasp"}},
	{ShipTypeFighter,
		[5]string{"Levant", "Nimrod", "Ronin", "Scorpion", "Viper"},
		[5]string{"Demon", "Gargoyle", "Hunter", "Triton", "Wolf"}},
	{ShipTypeMiner,
		[5]string{"Lynx", "Napier", "Rigel", "Spartan", "Voyager"},
		[5]string{"Delphos", "Gibbet", "Hansen", "Tirade", "Wight"}},
	{ShipTypeFlagship,
		[5]string{"Lotus", "Nemesis", "Reliant", "Shogun", "Vega"},
		[5]string{"Dagon", "Gordon", "Hydra", "Tendril", "Welink"}},
}

const shipsPerSide = len(shipRegistry) * len(shipRegistry[0].federation)

// ---------------------------------------------------------------------------
// Session configuration
// ---------------------------------------------------------------------------

// SessionConfig holds immutable game options set by the first player.
type SessionConfig struct {
	GameMode          GameMode
	TournamentName    string
	TournamentSeed    int64
	AcheronEnabled    bool
	BlackHolesEnabled bool
	RespawnWaitTicks  int32
}

// ApplyDefaults fills in server-side defaults for zero-value fields.
func (c *SessionConfig) ApplyDefaults() {
	if c.GameMode == GameModeUnspecified {
		c.GameMode = GameModeRegular
	}
	if c.RespawnWaitTicks == 0 {
		c.RespawnWaitTicks = 120
	}
	if c.GameMode == GameModeTournament && c.TournamentName != "" {
		c.TournamentSeed = DeriveTournamentSeed(c.TournamentName)
	}
}

// DeriveTournamentSeed produces a deterministic int64 seed from a name using
// FNV-64a hashing so the raw seed is never accepted from clients.
func DeriveTournamentSeed(name string) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(strings.ToLower(strings.TrimSpace(name))))
	return int64(h.Sum64())
}

// ---------------------------------------------------------------------------
// Slot and player types
// ---------------------------------------------------------------------------

// ShipSlot represents a named ship and its current occupant.
type ShipSlot struct {
	SlotIndex   int
	Side        Side
	ShipName    string
	ShipType    ShipType
	PlayerName  string
	PlayerState PlayerState
}

// playerInfo tracks per-player metadata not visible in ShipSlot.
type playerInfo struct {
	gagged        map[string]bool
	lastActivity  int64
	replacement   bool
	side          Side
	priorSide     Side
	shipSlotIndex int
}

// KillQueueEntry records a destroyed player waiting to respawn.
type KillQueueEntry struct {
	PlayerName         string
	Side               Side
	ShipName           string
	KilledAtStardate   float64
	EligibleAtStardate float64
}

// ---------------------------------------------------------------------------
// GameSession — central domain object
// ---------------------------------------------------------------------------

// GameSession is the mutable state of one running game.
// Methods on GameSession are NOT goroutine-safe; callers must hold mu.
type GameSession struct {
	records          records.Storage
	startedAt        time.Time
	finalGame        *records.Game
	shutdownDeadline time.Time
	Galaxy           *galaxy.Map
	rules            *settings.Settings
	clock            timeline
	rng              *rand.Rand
	ships            map[string]*ship
	gates            []point
	combat           []combatRecord
	lastCombatID     uint64
	lastRadioID      uint64
	radioReceivers   map[*ship]*radioReceiver
	known            [3]map[point]bool
	mines            map[point]bool
	mineSources      map[point]combatSource
	scores           map[string]*combatScore
	teamScores       [3]scoreTotal
	rounds           []*sensorRound
	projectiles      []*torpedoFlight
	pendingNovas     map[point]bool
	pendingMines     map[point]bool
	acheron          *ship
	npc              acheronState
	reserved         map[point]string
	receipts         map[string]*movementHistory
	mu               sync.Mutex // guards all fields below

	ID              string
	State           SessionState
	Config          SessionConfig
	CreatedAt       time.Time
	CurrentStardate float64
	WinningSide     Side
	FederationSlots [shipsPerSide]ShipSlot
	EmpireSlots     [shipsPerSide]ShipSlot
	KillQueue       []KillQueueEntry
	Gripes          []string

	departures    map[string]departure
	emptyDeadline int64
	players       map[string]*playerInfo // player_name → internal info
}

var standardSettings = settings.Defaults()

// NewSession builds a standalone session with the packaged defaults.
func NewSession(id string, config SessionConfig) *GameSession {
	return newSession(id, config, standardSettings)
}

func newSession(id string, config SessionConfig, rules *settings.Settings) *GameSession {
	seed := uint64(config.TournamentSeed)
	if config.GameMode != GameModeTournament {
		seed = rand.Uint64()
	}
	gs := &GameSession{
		Galaxy:    rules.Layout.Generate(seed, config.BlackHolesEnabled),
		rules:     rules,
		rng:       rand.New(rand.NewPCG(seed, 2)),
		ships:     make(map[string]*ship),
		reserved:  make(map[point]string),
		receipts:  make(map[string]*movementHistory),
		ID:        id,
		State:     SessionStateWaiting,
		Config:    config,
		CreatedAt: time.Now(),
		players:   make(map[string]*playerInfo),
	}
	gs.departures = make(map[string]departure)
	gs.initializeGalaxy(seed)
	for classIndex, class := range shipRegistry {
		for row, name := range class.federation {
			i := classIndex*len(class.federation) + row
			gs.FederationSlots[i] = ShipSlot{SlotIndex: i, Side: SideFederation, ShipName: name, ShipType: class.kind, PlayerState: PlayerStateUnoccupied}
			gs.EmpireSlots[i] = ShipSlot{SlotIndex: i, Side: SideEmpire, ShipName: class.empire[row], ShipType: class.kind, PlayerState: PlayerStateUnoccupied}
		}
	}
	return gs
}

// slots returns a pointer to the slot array for the given side.
func (gs *GameSession) slots(side Side) *[shipsPerSide]ShipSlot {
	if side == SideEmpire {
		return &gs.EmpireSlots
	}
	return &gs.FederationSlots
}

// CountActive returns the number of ACTIVE players on a side.
func (gs *GameSession) CountActive(side Side) int {
	n := 0
	for _, s := range *gs.slots(side) {
		if s.PlayerState == PlayerStateActive {
			n++
		}
	}
	return n
}

// CountLobby returns the number of LOBBY players on a side.
func (gs *GameSession) CountLobby(side Side) int {
	n := 0
	for _, s := range *gs.slots(side) {
		if s.PlayerState == PlayerStateLobby {
			n++
		}
	}
	return n
}

// Team membership includes lobby, active and queued players, independent of ship inventory.
const maxPlayersPerSide = 5

// CountOccupied returns the number of slots not in UNOCCUPIED state on a side.
func (gs *GameSession) CountOccupied(side Side) int {
	n := 0
	for _, s := range *gs.slots(side) {
		if s.PlayerState != PlayerStateUnoccupied {
			n++
		}
	}
	return n
}

// LookupPriorSide returns the side a returning player was on, if known.
func (gs *GameSession) LookupPriorSide(playerName string) (Side, bool) {
	if info, ok := gs.players[playerName]; ok {
		return info.priorSide, true
	}
	if d, ok := gs.departures[playerName]; ok {
		return d.side, true
	}
	return SideUnspecified, false
}

// AddPlayerToLobby assigns the first available UNOCCUPIED slot on side to the
// player and transitions it to LOBBY.  Returns an error if the side is full.
func (gs *GameSession) AddPlayerToLobby(playerName string, side Side) error {
	return gs.addPlayerToLobby(playerName, side, false)
}

func (gs *GameSession) addPlayerToLobby(playerName string, side Side, automated bool) error {
	if _, exists := gs.players[playerName]; exists {
		return fmt.Errorf("player %q is already in this session", playerName)
	}
	if gs.CountOccupied(side) >= maxPlayersPerSide {
		return fmt.Errorf("side %s is full (%d players)", side, maxPlayersPerSide)
	}
	ss := gs.slots(side)
	for i := range ss {
		if ss[i].PlayerState == PlayerStateUnoccupied {
			if gs.records != nil {
				now := time.Now().UTC()
				if _, err := gs.records.Update(playerName, func(p *records.Profile) {
					if p.FirstLogin.IsZero() {
						p.FirstLogin = now
					}
					p.LastLogin = now
				}); err != nil {
					return status.Errorf(codes.Unavailable, "save login: %v", err)
				}
			}
			ss[i].PlayerName = playerName
			ss[i].PlayerState = PlayerStateLobby
			gs.emptyDeadline = 0
			score := gs.ensureScore(playerName, side)
			if score.stats.Commissioned == 0 {
				score.automated = automated
			}
			gs.players[playerName] = &playerInfo{
				lastActivity:  int64(gs.CurrentStardate),
				replacement:   gs.departures[playerName].replacement,
				side:          side,
				priorSide:     side,
				shipSlotIndex: i,
			}
			gs.reconcileAcheron()
			return nil
		}
	}
	return fmt.Errorf("no free ship slot on side %s", side)
}

// RemovePlayer transitions the player's slot back to UNOCCUPIED and removes
// internal tracking.  It also removes any kill-queue entry for the player.
func (gs *GameSession) RemovePlayer(playerName string) {
	gs.cancelMovement(playerName)
	follower := gs.releaseTow(gs.ships[playerName])
	gs.releaseDocking(gs.ships[playerName])
	gs.closeRadio(gs.ships[playerName])
	delete(gs.ships, playerName)
	if info, ok := gs.players[playerName]; ok {
		ss := gs.slots(info.side)
		active := ss[info.shipSlotIndex].PlayerState == PlayerStateActive
		gs.departures[playerName] = departure{side: info.side, replacement: active || info.replacement}
		ss[info.shipSlotIndex].clearOccupant()
		delete(gs.players, playerName)
		gs.reconcileAcheron()
		if len(gs.players) == 0 && gs.State == SessionStateActive {
			gs.emptyDeadline = int64(gs.CurrentStardate) + gs.rules.Session.Grace
		}
	}
	// Remove kill-queue entry if present.
	for i, e := range gs.KillQueue {
		if e.PlayerName == playerName {
			gs.KillQueue = append(gs.KillQueue[:i], gs.KillQueue[i+1:]...)
			break
		}
	}
	if follower != nil {
		gs.startNext(follower)
	}
}

func (slot *ShipSlot) clearOccupant() {
	slot.PlayerName = ""
	slot.PlayerState = PlayerStateUnoccupied
}

// AssignShip transitions the player from LOBBY to ACTIVE.  If preferredName is
// non-empty and that ship slot is free (or belongs to the player already), they
// get that ship; otherwise they keep their current lobby slot.
func (gs *GameSession) AssignShip(playerName, preferredName string) (string, error) {
	info, ok := gs.players[playerName]
	if !ok {
		return "", fmt.Errorf("player %q not in session", playerName)
	}
	ss := gs.slots(info.side)
	if ss[info.shipSlotIndex].PlayerState != PlayerStateLobby {
		return "", fmt.Errorf("player %q is not in lobby state", playerName)
	}

	if info.replacement && !gs.hasHolding(info.side) {
		return "", fmt.Errorf("replacement requires a friendly planet or starbase")
	}
	target := info.shipSlotIndex
	rank := gs.playerRank(playerName)
	if gs.records != nil {
		target = -1
		if preferredName != "" {
			for i, slot := range ss {
				if !strings.EqualFold(slot.ShipName, preferredName) {
					continue
				}
				if needed := requiredRank(slot.ShipType); rank < needed {
					return "", insufficientRank(rank, needed)
				}
				if slot.PlayerState == PlayerStateUnoccupied || i == info.shipSlotIndex {
					target = i
				}
				break
			}
		}
		if target < 0 && rank >= requiredRank(ss[info.shipSlotIndex].ShipType) {
			target = info.shipSlotIndex
		}
		if target < 0 {
			for i, slot := range ss {
				if slot.PlayerState == PlayerStateUnoccupied && rank >= requiredRank(slot.ShipType) {
					target = i
					break
				}
			}
		}
		if target < 0 {
			return "", fmt.Errorf("no eligible ship available")
		}
	} else if preferredName != "" {
		for i := range ss {
			if ss[i].PlayerState == PlayerStateUnoccupied && strings.EqualFold(ss[i].ShipName, preferredName) {
				target = i
				break
			}
		}
	}
	if ss[target].ShipType == ShipTypeFlagship {
		for _, slot := range ss {
			if slot.ShipType == ShipTypeFlagship && slot.PlayerState == PlayerStateActive {
				return "", fmt.Errorf("%s already has an active flagship", info.side)
			}
		}
	}
	if err := gs.launch(playerName, ss[target].ShipType, gs.records != nil && rank == pb.GetCombatScoresResponse_CADET); err != nil {
		return "", err
	}
	if target != info.shipSlotIndex {
		ss[info.shipSlotIndex].clearOccupant()
		info.shipSlotIndex = target
		ss[target].PlayerName = playerName
	}
	info.lastActivity = int64(gs.CurrentStardate)
	info.replacement = false
	ss[info.shipSlotIndex].PlayerState = PlayerStateActive
	gs.ensureScore(playerName, info.side).stats.Commissioned++
	return ss[info.shipSlotIndex].ShipName, nil
}

// KillPlayer transitions the player from ACTIVE to KILL_QUEUE and records the
// entry.  Returns an error if the player is not in ACTIVE state.
func (gs *GameSession) KillPlayer(playerName string) error {
	info, ok := gs.players[playerName]
	if !ok {
		return fmt.Errorf("player %q not in session", playerName)
	}
	ss := gs.slots(info.side)
	if ss[info.shipSlotIndex].PlayerState != PlayerStateActive {
		return fmt.Errorf("player %q is not in active state", playerName)
	}
	gs.cancelMovement(playerName)
	follower := gs.releaseTow(gs.ships[playerName])
	gs.releaseDocking(gs.ships[playerName])
	gs.closeRadio(gs.ships[playerName])
	delete(gs.ships, playerName)
	gs.ensureScore(playerName, info.side).stats.Lost++
	info.replacement = true
	ss[info.shipSlotIndex].PlayerState = PlayerStateKillQueue

	entry := KillQueueEntry{
		PlayerName:         playerName,
		Side:               info.side,
		ShipName:           ss[info.shipSlotIndex].ShipName,
		KilledAtStardate:   gs.CurrentStardate,
		EligibleAtStardate: gs.CurrentStardate + float64(gs.Config.RespawnWaitTicks),
	}
	gs.enqueueKill(entry)
	if entry.EligibleAtStardate > gs.CurrentStardate {
		// A stale deadline must never release a new occupant or a later death.
		_ = gs.schedule(int64(entry.EligibleAtStardate), func() {
			if gs.players[playerName] != info {
				return
			}
			for _, e := range gs.KillQueue {
				if e == entry {
					_ = gs.RespawnToLobby(playerName)
					return
				}
			}
		})
	}
	if follower != nil {
		gs.startNext(follower)
	}
	return nil
}

// enqueueKill adds an entry to the kill queue, capped at 10 entries by evicting
// the oldest entry when the queue is full.
func (gs *GameSession) enqueueKill(entry KillQueueEntry) {
	if len(gs.KillQueue) >= 10 {
		old := gs.KillQueue[0]
		if info := gs.players[old.PlayerName]; info != nil {
			gs.slots(info.side)[info.shipSlotIndex].PlayerState = PlayerStateLobby
		}
		gs.KillQueue = gs.KillQueue[1:]
	}
	gs.KillQueue = append(gs.KillQueue, entry)
}

// RespawnToLobby moves a player from KILL_QUEUE back to LOBBY state.
// Returns an error if the player is not in the kill queue or is not yet eligible.
func (gs *GameSession) RespawnToLobby(playerName string) error {
	idx := -1
	for i, e := range gs.KillQueue {
		if e.PlayerName == playerName {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("player %q is not in the kill queue", playerName)
	}
	entry := gs.KillQueue[idx]
	if entry.EligibleAtStardate > gs.CurrentStardate {
		remaining := entry.EligibleAtStardate - gs.CurrentStardate
		return fmt.Errorf("player %q not yet eligible: %.0f ticks remaining", playerName, remaining)
	}

	// Remove from kill queue.
	gs.KillQueue = append(gs.KillQueue[:idx], gs.KillQueue[idx+1:]...)

	// Transition the slot back to LOBBY.
	info := gs.players[playerName]
	ss := gs.slots(info.side)
	info.lastActivity = int64(gs.CurrentStardate)
	ss[info.shipSlotIndex].PlayerState = PlayerStateLobby
	return nil
}

// CheckVictory evaluates both sides after all events for the tick. A draw
// has no winning side. A pending respawn requires a surviving holding.
func (gs *GameSession) CheckVictory() (bool, Side) {
	if gs.State != SessionStateActive {
		return false, SideUnspecified
	}
	fed := gs.CountActive(SideFederation) > 0 || gs.hasHolding(SideFederation)
	emp := gs.CountActive(SideEmpire) > 0 || gs.hasHolding(SideEmpire)
	switch {
	case fed && emp:
		return false, SideUnspecified
	case fed:
		return true, SideFederation
	case emp:
		return true, SideEmpire
	default:
		return true, SideUnspecified
	}
}

type departure struct {
	side        Side
	replacement bool
	rejoinAt    int64
}

func (gs *GameSession) hasHolding(side Side) bool {
	base := galaxy.FederationBase
	if side == SideEmpire {
		base = galaxy.EmpireBase
	}
	for x := range gs.Galaxy {
		for _, tile := range gs.Galaxy[x] {
			if tile.Object == base || tile.Object == galaxy.Planet && tile.Owner == base {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Lobby commands
// ---------------------------------------------------------------------------

// LobbyHelp returns the list of lobby commands.
func (gs *GameSession) LobbyHelp() string {
	return `Available lobby commands:
  help    - this help text
  news    - game news
  users   - show all connected players
  time    - display current stardate
  points  - show scoring summary
  summary - session overview
  gripe   - register a complaint
  quit    - leave the session`
}

// LobbyUsers returns a formatted list of all players in the session.
func (gs *GameSession) LobbyUsers() string {
	var sb strings.Builder
	sb.WriteString("Federation ships:\n")
	for _, s := range gs.FederationSlots {
		if s.PlayerState != PlayerStateUnoccupied {
			sb.WriteString(fmt.Sprintf("  %-15s  %-12s  %s\n", s.ShipName, s.PlayerName, playerStateLabel(s.PlayerState)))
		}
	}
	sb.WriteString("Empire ships:\n")
	for _, s := range gs.EmpireSlots {
		if s.PlayerState != PlayerStateUnoccupied {
			sb.WriteString(fmt.Sprintf("  %-15s  %-12s  %s\n", s.ShipName, s.PlayerName, playerStateLabel(s.PlayerState)))
		}
	}
	return sb.String()
}

func playerStateLabel(ps PlayerState) string {
	switch ps {
	case PlayerStateLobby:
		return "lobby"
	case PlayerStateActive:
		return "active"
	case PlayerStateKillQueue:
		return "killed"
	default:
		return "unknown"
	}
}

// LobbyTime returns the current simulated stardate.
func (gs *GameSession) LobbyTime() string {
	return fmt.Sprintf("Current stardate: %.2f", gs.CurrentStardate)
}

// LobbyPoints returns a brief scoring summary.
func (gs *GameSession) LobbyPoints() string {
	var sb strings.Builder
	fedActive := gs.CountActive(SideFederation)
	empActive := gs.CountActive(SideEmpire)
	fedLobby := gs.CountLobby(SideFederation)
	empLobby := gs.CountLobby(SideEmpire)
	sb.WriteString(fmt.Sprintf("Federation: %d active, %d in lobby\n", fedActive, fedLobby))
	sb.WriteString(fmt.Sprintf("Empire:     %d active, %d in lobby\n", empActive, empLobby))
	sb.WriteString(fmt.Sprintf("Kills in queue: %d\n", len(gs.KillQueue)))
	sb.WriteString(fmt.Sprintf("Combat points (tenths): Federation %d, Empire %d\n", gs.teamScores[SideFederation].proto().TotalTenths, gs.teamScores[SideEmpire].proto().TotalTenths))
	return sb.String()
}

// LobbyNews returns current news (static for now).
func (gs *GameSession) LobbyNews() string {
	return "No news. The galaxy is quiet. For now."
}

// LobbySummary returns an overview of the session configuration.
func (gs *GameSession) LobbySummary() string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Session: %s\n", gs.ID))
	sb.WriteString(fmt.Sprintf("State:   %s\n", gs.State))
	sb.WriteString(fmt.Sprintf("Mode:    %s\n", gameModeLabel(gs.Config.GameMode)))
	if gs.Config.GameMode == GameModeTournament {
		sb.WriteString(fmt.Sprintf("Tournament: %s\n", gs.Config.TournamentName))
	}
	sb.WriteString(fmt.Sprintf("Acheron: %v  Black holes: %v\n", gs.Config.AcheronEnabled, gs.Config.BlackHolesEnabled))
	sb.WriteString(fmt.Sprintf("Respawn wait: %d ticks\n", gs.Config.RespawnWaitTicks))
	return sb.String()
}

func gameModeLabel(gm GameMode) string {
	switch gm {
	case GameModeRegular:
		return "REGULAR"
	case GameModeTournament:
		return "TOURNAMENT"
	default:
		return "UNSPECIFIED"
	}
}

// LobbyGripe records a complaint and returns an acknowledgement.
func (gs *GameSession) LobbyGripe(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return "Gripe text is required."
	}
	gs.Gripes = append(gs.Gripes, text)
	return fmt.Sprintf("Gripe recorded: %q", text)
}
