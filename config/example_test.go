package config_test

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/guycole/daring-cyclops/config"
	"github.com/guycole/daring-cyclops/internal/server/session"
	"gopkg.in/yaml.v3"
)

// Check the operator example against the documented defaults and the
// compiled layout. This does not depend on a running server.
func TestExampleConfiguration(t *testing.T) {
	data, err := os.ReadFile("cyclops.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Simulation struct {
			Interval time.Duration `yaml:"tick_interval"`
			Wait     int32         `yaml:"respawn_wait_ticks"`
		}
		Galaxy       struct{ Layout string }
		Construction struct {
			Levels int `yaml:"maximum_planet_builds"`
		}
		Scoring struct {
			Build      []int                                      `yaml:"build_points"`
			Promotions struct{ Lieutenant, Captain, Admiral int } `yaml:"promotion_points"`
		}
		Persistence struct {
			Players    string `yaml:"players_file"`
			Chronicles string `yaml:"chronicles_file"`
		}
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	var defaults session.SessionConfig
	defaults.ApplyDefaults()
	if cfg.Simulation.Interval != time.Second || cfg.Simulation.Wait != defaults.RespawnWaitTicks {
		t.Errorf("simulation defaults = %+v, want 1s and %d ticks", cfg.Simulation, defaults.RespawnWaitTicks)
	}
	layout, err := os.ReadFile(cfg.Galaxy.Layout)
	if err != nil {
		t.Fatal(err)
	}
	if string(layout) != config.GalaxyYAML {
		t.Error("example layout differs from the embedded galaxy")
	}
	if len(cfg.Scoring.Build) != cfg.Construction.Levels+1 || !slices.Equal(cfg.Scoring.Build, []int{50, 100, 150, 200, 500}) {
		t.Errorf("BUILD awards including conversion = %v", cfg.Scoring.Build)
	}
	ranks := cfg.Scoring.Promotions
	if ranks.Lieutenant != 10000 || ranks.Captain != 100000 || ranks.Admiral != 500000 {
		t.Errorf("promotion thresholds = %+v", ranks)
	}
	if cfg.Persistence.Players != "/data/players.json" || cfg.Persistence.Chronicles != "/data/chronicles.jsonl" {
		t.Errorf("unexpected host-mounted paths: %+v", cfg.Persistence)
	}
}
