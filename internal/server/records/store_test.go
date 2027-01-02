package records

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func testGame(id string, finish time.Time, outcome string, points int64, automated bool) Game {
	game := Game{ID: id, Started: finish.Add(-time.Minute), Ended: finish, Outcome: outcome,
		Players: []Participant{{Name: "Viper", Side: 1, Automated: automated, Tenths: points, Rank: 3, Stats: Stats{Commissioned: 1, Lost: 1, EnemyShips: 2}}},
	}
	if outcome == Conquest {
		game.WinningSide = 1
	}
	return game
}

func TestRestartHistoryRankAndBestController(t *testing.T) {
	dir := t.TempDir()
	players, games := filepath.Join(dir, "players.json"), filepath.Join(dir, "chronicles.jsonl")
	store, err := Open(players, games)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC()
	if _, err := store.Update("Viper", func(p *Profile) { p.Rank = 3; p.Tenths = -100; p.Remainder = 50; p.FirstLogin = at }); err != nil {
		t.Fatal(err)
	}
	for _, game := range []Game{
		testGame("bot-best", at, Conquest, 6000, true),
		testGame("human-later", at.Add(time.Second), Draw, 4000, false),
		testGame("interrupted", at.Add(2*time.Second), Interrupted, 10000, false),
	} {
		if err := store.Finalize(game); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := Open(players, games)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.Finalize(testGame("bot-best", at, Conquest, 6000, true)); err != nil {
		t.Fatal(err)
	}
	if p := reopened.Profile("Viper"); p.Rank != 3 || p.Tenths != -100 || p.Remainder != 50 || p.Wins != 1 || p.Draws != 1 || p.Losses != 0 || p.Stats.Lost != 3 {
		t.Fatal(p)
	}
	if reopened.Profile("viper").Rank != 0 {
		t.Fatal("profile was case folded")
	}
	roll := reopened.HonorRoll(10)
	if len(roll) != 1 || !roll[0].Automated || roll[0].Tenths != 6000 {
		t.Fatal(roll)
	}
	history := reopened.Chronicles(0)
	if len(history) != 3 || history[0].ID != "interrupted" || history[2].ID != "bot-best" {
		t.Fatal(history)
	}
}

func TestFinalizationRecoversUnpublishedChronicle(t *testing.T) {
	dir := t.TempDir()
	players, games := filepath.Join(dir, "players.json"), filepath.Join(dir, "chronicles.jsonl")
	s, err := Open(players, games)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(games); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(games, 0700); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC()
	game := testGame("recover", at, Conquest, 6000, true)
	if err := s.Finalize(game); err == nil {
		t.Fatal("expected failed chronicle replacement")
	}
	if err := os.Remove(games); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(players, games)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.Finalize(game); err != nil {
		t.Fatal(err)
	}
	if history := reopened.Chronicles(10); len(history) != 1 || history[0].ID != game.ID || reopened.Profile("Viper").Wins != 1 {
		t.Fatal(history, reopened.Profile("Viper"))
	}
}

func TestConcurrentUpdatesAndInvalidFile(t *testing.T) {
	dir := t.TempDir()
	players, games := filepath.Join(dir, "players.json"), filepath.Join(dir, "chronicles.jsonl")
	store, err := Open(players, games)
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range 2 {
		group.Go(func() {
			for range 10 {
				if _, err := store.Update("Pilot", func(p *Profile) { p.Tenths++ }); err != nil {
					t.Error(err)
				}
			}
		})
	}
	group.Wait()
	reopened, err := Open(players, games)
	if err != nil || reopened.Profile("Pilot").Tenths != 20 {
		t.Fatal(reopened, err)
	}
	malformed := []byte("{\"version\":999,\"players\":{}}\n")
	if err := os.WriteFile(players, malformed, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(players, games); err == nil {
		t.Fatal("unsupported file accepted")
	}
	if got, err := os.ReadFile(players); err != nil || string(got) != string(malformed) {
		t.Fatal("invalid profile file overwritten", err)
	}
}
