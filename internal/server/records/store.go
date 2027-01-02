// Package records stores durable player profiles and game history.
package records

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"
)

const version = 1

type Stats struct {
	Commissioned  int `json:"commissioned"`
	Lost          int `json:"lost"`
	EnemyShips    int `json:"enemy_ships"`
	FriendlyShips int `json:"friendly_ships"`
	Acherons      int `json:"acherons"`
	Starbases     int `json:"starbases"`
	Captures      int `json:"captures"`
	Builds        int `json:"starbases_built"`
}

func (s *Stats) add(v Stats) {
	s.Commissioned += v.Commissioned
	s.Lost += v.Lost
	s.EnemyShips += v.EnemyShips
	s.FriendlyShips += v.FriendlyShips
	s.Acherons += v.Acherons
	s.Starbases += v.Starbases
	s.Captures += v.Captures
	s.Builds += v.Builds
}

type Best struct {
	Tenths    int64     `json:"tenths"`
	At        time.Time `json:"at"`
	Automated bool      `json:"automated"`
}
type Profile struct {
	FirstLogin time.Time `json:"first_login"`
	LastLogin  time.Time `json:"last_login"`
	Tenths     int64     `json:"tenths"`
	Remainder  int64     `json:"fractional_credit"`
	Rank       int32     `json:"rank"`
	Best       [3]*Best  `json:"best_by_side"`
	Played     int       `json:"played"`
	Wins       int       `json:"wins"`
	Losses     int       `json:"losses"`
	Draws      int       `json:"draws"`
	Stats      Stats     `json:"stats"`
}
type Participant struct {
	Name      string `json:"name"`
	Side      int    `json:"side"`
	Automated bool   `json:"automated"`
	Tenths    int64  `json:"tenths"`
	Rank      int32  `json:"rank"`
	Stats     Stats  `json:"stats"`
}
type Game struct {
	Version     int           `json:"version"`
	ID          string        `json:"id"`
	Started     time.Time     `json:"started"`
	Ended       time.Time     `json:"ended"`
	Outcome     string        `json:"outcome"`
	WinningSide int           `json:"winning_side"`
	Scores      [3]int64      `json:"scores"`
	Ships       [3]int        `json:"ships"`
	Highest     string        `json:"highest_scorer,omitempty"`
	Players     []Participant `json:"players"`
}

const (
	Conquest    = "conquest"
	Draw        = "draw"
	Abandoned   = "abandoned"
	Interrupted = "interrupted"
)

type Entry struct {
	Name string
	Side int
	Best
}

// Storage serializes lifetime updates across all games in one server.
type Storage interface {
	Profile(string) Profile
	Update(string, func(*Profile)) (Profile, error)
	Finalize(Game) error
	HonorRoll(int) []Entry
	Chronicles(int) []Game
	Flush() error
}

type snapshot struct {
	Committed map[string]bool    `json:"committed_game_ids,omitempty"`
	Version   int                `json:"version"`
	Players   map[string]Profile `json:"players"`
	Pending   map[string]Game    `json:"pending_chronicles,omitempty"`
}

type Store struct {
	mu                   sync.Mutex
	playerPath, gamePath string
	data                 snapshot
	games                []Game
	written              map[string]bool
	dirty                bool
	chronicleReady       bool
}

func Memory() *Store {
	return &Store{data: snapshot{Version: version, Players: make(map[string]Profile), Pending: make(map[string]Game), Committed: make(map[string]bool)}, written: make(map[string]bool)}
}

func Open(players, chronicles string) (*Store, error) {
	s := Memory()
	var err error
	if s.playerPath, err = filepath.Abs(players); err != nil {
		return nil, err
	}
	if s.gamePath, err = filepath.Abs(chronicles); err != nil {
		return nil, err
	}
	if players == "" || chronicles == "" || s.playerPath == s.gamePath {
		return nil, fmt.Errorf("configure two distinct record file paths")
	}
	for _, path := range []string{s.playerPath, s.gamePath} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
	}
	if err := s.loadProfiles(); err != nil {
		return nil, err
	}
	if err := s.loadGames(); err != nil {
		return nil, err
	}
	for id := range s.data.Committed {
		if !s.written[id] {
			return nil, fmt.Errorf("chronicles is missing committed game %q", id)
		}
	}
	for id := range s.written {
		if !s.data.Committed[id] && s.data.Pending[id].ID == "" {
			return nil, fmt.Errorf("profiles is missing finalization for chronicle %q", id)
		}
	}
	// Establish both writable files at startup and recover any committed outbox.
	s.dirty = true
	if err := s.Flush(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) loadProfiles() error {
	f, err := os.Open(s.playerPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	var stored snapshot
	dec := json.NewDecoder(f)
	if err := dec.Decode(&stored); err != nil {
		return fmt.Errorf("read profiles: %w", err)
	}
	if dec.Decode(new(any)) != io.EOF || stored.Version != version || stored.Players == nil {
		return fmt.Errorf("invalid or unsupported profile file %s", s.playerPath)
	}
	for key, p := range stored.Players {
		if key == "" || p.Rank < 1 || p.Rank > 4 || p.Remainder < 0 || p.Remainder >= 100 {
			return fmt.Errorf("invalid player profile in %s", s.playerPath)
		}
	}
	if stored.Pending == nil {
		stored.Pending = make(map[string]Game)
	}
	for id, g := range stored.Pending {
		if id != g.ID || !validGame(g) {
			return fmt.Errorf("invalid pending game in %s", s.playerPath)
		}
	}
	if stored.Committed == nil {
		stored.Committed = make(map[string]bool)
	}
	s.data = stored
	return nil
}

func validGame(g Game) bool {
	if g.ID == "" || g.Version != version || g.Started.IsZero() || g.Ended.IsZero() || g.Ended.Before(g.Started) {
		return false
	}
	if g.Outcome == Conquest {
		if g.WinningSide != 1 && g.WinningSide != 2 {
			return false
		}
	} else if g.WinningSide != 0 || g.Outcome != Draw && g.Outcome != Abandoned && g.Outcome != Interrupted {
		return false
	}
	for _, p := range g.Players {
		if p.Name == "" || p.Side < 1 || p.Side > 2 || p.Rank < 1 || p.Rank > 4 {
			return false
		}
	}
	return true
}

func (s *Store) loadGames() error {
	f, err := os.Open(s.gamePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			var game Game
			if json.Unmarshal(line, &game) != nil || !validGame(game) || s.written[game.ID] {
				return fmt.Errorf("invalid or duplicate game in %s", s.gamePath)
			}
			s.games = append(s.games, game)
			s.written[game.ID] = true
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (s *Store) Profile(name string) Profile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Players[name]
}
func (s *Store) Update(name string, apply func(*Profile)) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.data.Players[name]
	if p.Rank == 0 {
		p.Rank = 1
	}
	apply(&p)
	s.data.Players[name] = p
	s.dirty = true
	return p, s.saveProfiles()
}
func (s *Store) Finalize(g Game) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.written[g.ID] {
		if _, exists := s.data.Pending[g.ID]; !exists {
			g.Version = version
			if !validGame(g) {
				return fmt.Errorf("invalid game record %q", g.ID)
			}
			s.applyGame(g)
			s.data.Pending[g.ID] = g
			s.dirty = true
		}
	}
	return s.flush()
}
func (s *Store) applyGame(g Game) {
	for _, entry := range g.Players {
		if entry.Stats.Commissioned == 0 {
			continue
		}
		p := s.data.Players[entry.Name]
		p.Rank = max(p.Rank, entry.Rank)
		p.Stats.add(entry.Stats)
		if g.Outcome != Interrupted {
			p.Played++
			switch g.Outcome {
			case Conquest:
				if entry.Side == g.WinningSide {
					p.Wins++
				} else {
					p.Losses++
				}
			case Draw:
				p.Draws++
			}
			if best := p.Best[entry.Side]; best == nil || entry.Tenths > best.Tenths {
				p.Best[entry.Side] = &Best{Tenths: entry.Tenths, At: g.Ended, Automated: entry.Automated}
			}
		}
		s.data.Players[entry.Name] = p
	}
}
func (s *Store) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.flush()
}
func (s *Store) saveProfiles() error {
	if !s.dirty {
		return nil
	}
	if s.playerPath != "" {
		if err := atomicWrite(s.playerPath, func(w io.Writer) error { return json.NewEncoder(w).Encode(s.data) }); err != nil {
			return err
		}
	}
	s.dirty = false
	return nil
}
func (s *Store) flush() error {
	if err := s.saveProfiles(); err != nil {
		return err
	}
	combined := slices.Clone(s.games)
	for id, g := range s.data.Pending {
		if !s.written[id] {
			combined = append(combined, g)
		}
	}
	sort.Slice(combined, func(i, j int) bool {
		if combined[i].Ended.Equal(combined[j].Ended) {
			return combined[i].ID < combined[j].ID
		}
		return combined[i].Ended.Before(combined[j].Ended)
	})
	if s.gamePath != "" && (!s.chronicleReady || len(combined) != len(s.games)) {
		if err := atomicWrite(s.gamePath, func(w io.Writer) error {
			encoder := json.NewEncoder(w)
			for _, g := range combined {
				if err := encoder.Encode(g); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	s.chronicleReady = true
	s.games = combined
	for id := range s.data.Pending {
		delete(s.data.Pending, id)
		s.written[id] = true
		s.data.Committed[id] = true
		s.dirty = true
	}
	return s.saveProfiles()
}
func (s *Store) Chronicles(limit int) []Game {
	s.mu.Lock()
	defer s.mu.Unlock()
	end := len(s.games)
	if limit > 0 {
		end = min(limit, end)
	}
	results := make([]Game, 0, end)
	for i := len(s.games) - 1; i >= len(s.games)-end; i-- {
		g := s.games[i]
		g.Players = slices.Clone(g.Players)
		results = append(results, g)
	}
	return results
}
func (s *Store) HonorRoll(limit int) []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var sides [3][]Entry
	for name, p := range s.data.Players {
		for side := 1; side <= 2; side++ {
			if best := p.Best[side]; best != nil {
				sides[side] = append(sides[side], Entry{Name: name, Side: side, Best: *best})
			}
		}
	}
	for side := 1; side <= 2; side++ {
		entries := sides[side]
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].Tenths == entries[j].Tenths {
				if entries[i].At.Equal(entries[j].At) {
					return entries[i].Name < entries[j].Name
				}
				return entries[i].At.Before(entries[j].At)
			}
			return entries[i].Tenths > entries[j].Tenths
		})
		if limit > 0 && len(entries) > limit {
			sides[side] = entries[:limit]
		}
	}
	a, b := sides[1], sides[2]
	if len(b) > 0 && (len(a) == 0 || b[0].Tenths > a[0].Tenths) {
		a, b = b, a
	}
	return append(a, b...)
}

func atomicWrite(path string, write func(io.Writer) error) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".cyclops-records-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := write(f); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
