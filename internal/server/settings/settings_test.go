package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func file(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "server.yaml")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStartupSettings(t *testing.T) {
	example, err := Load("../../../config/cyclops.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if example.Simulation.Interval != time.Second || example.Simulation.Respawn != 120 || example.Movement.Range["scout"].Maximum != 16 {
		t.Fatal("bad defaults")
	}
	custom, err := Load(file(t, `simulation:
  tick_interval: 250ms
  respawn_wait_ticks: 8
movement:
  duration_ticks: {move: 3}
  warp_range: {fighter: {safe: 5}}
`))
	if err != nil {
		t.Fatal(err)
	}
	if custom.Simulation.Interval != 250*time.Millisecond || custom.Simulation.Respawn != 8 ||
		custom.Movement.Duration.Move != 3 || custom.Movement.Duration.Gate != 2 ||
		custom.Movement.Range["fighter"] != (WarpRange{5, 8}) || custom.Server.Listen != "127.0.0.1:50051" {
		t.Fatalf("partial override failed: %+v", custom)
	}
}

func TestInvalidSettings(t *testing.T) {
	for _, tc := range []struct{ input, key string }{
		{"simulation: {tick_interval: 1}", "simulation.tick_interval"},
		{"simulation: {tick_interval: 0s}", "simulation.tick_interval"},
		{"simulation: {tick_interval: -1s}", "simulation.tick_interval"},
		{"simulation: {respawn_wait_ticks: 0}", "simulation.respawn_wait_ticks"},
		{"simulation: {respawn_wait_ticks: 2147483648}", "simulation.respawn_wait_ticks"},
		{"simulation: {tick_interval: 1s, tick_interval: 2s}", "tick_interval"},
		{"simulation: {tick_interva: 1s}", "simulation.tick_interva"},
		{"simulation: [", "yaml"},
		{"{}\n---\n{}", "document"},
		{"galaxy: {layout: missing.yaml}", "galaxy.layout"},
		{"galaxy: {acheron_device_count: 61}", "galaxy.acheron_device_count"},
		{"movement: {duration_ticks: {move: 0}}", "movement.duration_ticks.move"},
		{"movement: {warp_range: {fighter: {safe: 12}}}", "movement.warp_range.fighter.safe"},
		{"stargates: {transfer_cost: {fighter: 1001}}", "stargates.transfer_cost.fighter"},
		{"scoring: {promotion_points: {captain: 500000}}", "scoring.promotion_points"},
		{"scoring: {build_points: [100]}", "scoring.build_points"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			path := file(t, tc.input)
			if _, err := Load(path); err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("want path and %q, got %v", tc.key, err)
			}
		})
	}
	if _, err := Load(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing file accepted")
	}
}

func TestSensorOverrides(t *testing.T) {
	cfg, err := Load(file(t, "sensors: {maximum_range_sectors: 6, short_range_sectors: 3}\nplanets: {phaser_range: 1}\nstarbases: {phaser_range: 5}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Sensors.Maximum != 6 || cfg.Sensors.Short != 3 || cfg.Planets.Range != 1 || cfg.Starbases.Range != 5 {
		t.Fatal("ignored sensor settings")
	}
	if _, err := Load(file(t, "sensors: {short_range_sectors: 11}")); err == nil {
		t.Fatal("accepted short range above maximum")
	}
}

func TestShipReportSettings(t *testing.T) {
	cfg, err := Load(file(t, `ship_energy:
  yellow_alert_percent: 25
  profiles:
    miner: {shield_capacity: 3200, hull_capacity: 2700}
ammunition: {miner_torpedoes: 7, miner_mines: 15}
flagship: {reserve_mine_capacity: 42}
subsystems:
  life_support: {reserve_ticks: 8}
movement:
  warp_range:
    fighter: {maximum: 9}
`))
	if err != nil {
		t.Fatal(err)
	}
	miner := cfg.ShipEnergy.Profiles["miner"]
	if miner.ShieldCapacity != 3200 || miner.HullCapacity != 2700 || cfg.ShipEnergy.Yellow != 25 || cfg.Ammunition.Miner != 7 || cfg.Ammunition.Mines != 15 || cfg.Flagship.Mines != 42 || cfg.Subsystems.LifeSupport.Ticks != 8 || cfg.Movement.Range["trainer"].Maximum != 9 {
		t.Fatal("ship profile override missing")
	}
	if _, err := Load(file(t, "ammunition: {miner_mines: -1}")); err == nil {
		t.Fatal("negative magazine accepted")
	}
}
