// Package settings resolves a server's immutable startup settings.
package settings

import (
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/guycole/daring-cyclops/config"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"gopkg.in/yaml.v3"
)

type WarpRange struct{ Safe, Maximum int }
type Profile struct {
	ShieldCapacity int `yaml:"shield_capacity"`
	HullCapacity   int `yaml:"hull_capacity"`
	ShipCapacity   int `yaml:"ship_capacity"`
}
type Movement struct {
	TowingMultiplier   int                               `yaml:"towing_multiplier"`
	OverdriveRisk      int                               `yaml:"overdrive_risk_per_sector_percent"`
	OverdriveMaxDamage int                               `yaml:"overdrive_max_damage"`
	Energy             int                               `yaml:"energy_per_distance_squared"`
	ShieldMultiplier   int                               `yaml:"shields_up_multiplier"`
	Duration           struct{ Move, Impulse, Gate int } `yaml:"duration_ticks"`
	Range              map[string]WarpRange              `yaml:"warp_range"`
	Stall              int                               `yaml:"engine_stall_ticks"`
	Deviation          int                               `yaml:"maximum_deviation_percent"`
}
type DamageRange struct{ Minimum, Maximum int }
type Gates struct {
	TorpedoDamage DamageRange `yaml:"torpedo_damage"`
	MineDamage    DamageRange `yaml:"mine_damage"`
	NovaDamage    struct {
		Near DamageRange `yaml:"distance_1"`
		Far  DamageRange `yaml:"distance_2"`
	} `yaml:"nova_damage"`
	Range     int            `yaml:"range_sectors"`
	Energy    int            `yaml:"energy_capacity"`
	Recharge  int            `yaml:"energy_regeneration_per_tick"`
	Integrity int            `yaml:"integrity_capacity"`
	Repair    int            `yaml:"integrity_regeneration_per_tick"`
	Minimum   int            `yaml:"minimum_operating_integrity"`
	Costs     map[string]int `yaml:"transfer_cost"`
}
type DockLimits struct {
	Ship   int `yaml:"ship_energy"`
	Shield int `yaml:"shield_energy"`
}

type PhaserSettings struct {
	Banks  int
	Range  int `yaml:"maximum_range"`
	Energy struct {
		Minimum, Default, Maximum int
		Surcharge                 int `yaml:"shields_raised_surcharge"`
	}
	Attenuation struct {
		Minimum int `yaml:"minimum_percent"`
		Maximum int `yaml:"maximum_percent"`
	}
	Unshielded int `yaml:"unshielded_damage_multiplier"`
	Degraded   int `yaml:"damaged_system_effectiveness_percent"`
	Cooldown   struct {
		Base   int `yaml:"base_ticks"`
		Damage int `yaml:"damage_per_additional_tick"`
	}
	Overheating struct {
		Enabled   bool
		Threshold int
		Excess    int `yaml:"excess_per_damage_point"`
	}
}

type CombatScoreValues struct {
	EnemyShip    int `yaml:"enemy_ship"`
	EnemyBase    int `yaml:"enemy_starbase"`
	FriendlyShip int `yaml:"friendly_ship"`
	FriendlyBase int `yaml:"friendly_starbase"`
	Acheron      int
	Star         int
	Planet       int
}
type AcheronSettings struct {
	Hull           int `yaml:"hull_capacity"`
	Shield         int `yaml:"shield_capacity"`
	MoveLimit      int `yaml:"max_move_sectors"`
	MoveInterval   int `yaml:"move_interval_ticks"`
	AttackRange    int `yaml:"attack_range"`
	AttackInterval int `yaml:"attack_interval_ticks"`
	Power          int `yaml:"phaser_energy"`
	PhaserChance   int `yaml:"phaser_selection_percent"`
	Burst          int `yaml:"torpedo_burst_size"`
	Recharge       int `yaml:"shield_regeneration_per_tick"`
	InitialDelay   int `yaml:"initial_spawn_delay_ticks"`
	WarningRadius  int `yaml:"spawn_warning_radius"`
	RespawnDelay   int `yaml:"respawn_ticks_per_player"`
	Retry          int `yaml:"respawn_retry_ticks"`
	RespawnChance  int `yaml:"respawn_probability_percent"`
	TellRelocation int `yaml:"tell_relocation_percent"`
}

type Settings struct {
	Persistence struct {
		Players    string `yaml:"players_file"`
		Chronicles string `yaml:"chronicles_file"`
	}
	Leaderboard struct {
		Entries int `yaml:"entries_per_team"`
	}
	Acheron AcheronSettings
	Capture struct {
		Base        int  `yaml:"base_duration_ticks"`
		Extra       int  `yaml:"additional_ticks_per_build"`
		Energy      int  `yaml:"energy_per_build"`
		FinalShot   bool `yaml:"final_defensive_shot"`
		ResetBuilds bool `yaml:"remove_existing_builds"`
	}
	Scoring struct {
		Damage      CombatScoreValues                          `yaml:"damage_tenths_per_unit"`
		Destruction CombatScoreValues                          `yaml:"destruction_points"`
		Capture     int                                        `yaml:"planet_capture"`
		Builds      []int                                      `yaml:"build_points"`
		Cadet       int                                        `yaml:"trainer_score_percent"`
		Promotions  struct{ Lieutenant, Captain, Admiral int } `yaml:"promotion_points"`
	}
	Phasers PhaserSettings
	Alerts  struct {
		Red int `yaml:"red_alert_ticks"`
	}
	Cloaking struct {
		Delay int `yaml:"recloak_cooldown_ticks"`
	}
	Weapons struct {
		Trainer int `yaml:"trainer_damage_percent"`
	}
	Shields struct {
		Absorption int                    `yaml:"absorption_energy_percent"`
		NovaLoss   struct{ Min, Max int } `yaml:"nova_loss_percent"`
		Minimum    int                    `yaml:"minimum_depletion_factor_percent"`
	}
	Session struct {
		Inactivity int64 `yaml:"inactivity_timeout_ticks"`
		Grace      int64 `yaml:"empty_game_grace_ticks"`
	}
	Server struct {
		Listen   string
		Shutdown int `yaml:"shutdown_countdown_seconds"`
	}
	Simulation struct {
		Interval time.Duration `yaml:"tick_interval"`
		Respawn  int32         `yaml:"respawn_wait_ticks"`
	}
	Galaxy struct {
		Layout  string
		Devices int `yaml:"acheron_device_count"`
	}
	Sensors struct {
		Maximum int `yaml:"maximum_range_sectors"`
		Short   int `yaml:"short_range_sectors"`
	}
	Movement   Movement
	Stargates  Gates
	ShipEnergy struct {
		Yellow   int `yaml:"yellow_alert_percent"`
		Raise    int `yaml:"raise_shields_cost"`
		Profiles map[string]Profile
	} `yaml:"ship_energy"`
	Ammunition struct {
		Scout   int `yaml:"scout_torpedoes"`
		Fighter int `yaml:"fighter_torpedoes"`
		Miner   int `yaml:"miner_torpedoes"`
		Mines   int `yaml:"miner_mines"`
	}
	Flagship struct {
		Ready     int `yaml:"ready_torpedo_capacity"`
		Torpedoes int `yaml:"reserve_torpedo_capacity"`
		Mines     int `yaml:"reserve_mine_capacity"`
	}
	Subsystems struct {
		LifeSupport struct {
			Ticks int `yaml:"reserve_ticks"`
		} `yaml:"life_support"`
		Critical     int `yaml:"critical_damage"`
		CriticalHits struct {
			Threshold int
			Offset    int `yaml:"random_offset_percent"`
			Device    int `yaml:"device_damage_percent"`
			Variance  int `yaml:"hull_variance"`
		} `yaml:"critical_hits"`
		Repairs struct {
			Automatic        int `yaml:"automatic_per_tick"`
			DefaultAmount    int `yaml:"default_underway"`
			DefaultDuration  int `yaml:"default_duration_ticks"`
			DockedMultiplier int `yaml:"docked_speed_multiplier"`
		}
	}
	EnergyTransfer struct {
		Loss int `yaml:"loss_percent"`
	} `yaml:"energy_transfer"`
	Docking struct {
		Planet, Starbase DockLimits
		FlagshipShip     int `yaml:"flagship_ship_energy"`
		FlagshipMines    int `yaml:"flagship_mines"`
	}
	Torpedoes struct {
		Range         int         `yaml:"range_sectors"`
		PerTick       int         `yaml:"sectors_per_tick"`
		BurstInterval int         `yaml:"burst_interval_ticks"`
		Impact        DamageRange `yaml:"impact_damage"`
		Accuracy      struct {
			Normal int `yaml:"normal_deviation_percent"`
			Damage int `yaml:"maximum_damage_deviation_percent"`
			Shield int `yaml:"maximum_shield_deviation_percent"`
		}
		Misfire struct {
			Chance       int  `yaml:"probability_percent"`
			Drift        int  `yaml:"additional_deviation_percent"`
			DamageChance int  `yaml:"tube_damage_chance_percent"`
			MinDamage    int  `yaml:"minimum_tube_damage"`
			MaxDamage    int  `yaml:"maximum_tube_damage"`
			Abort        bool `yaml:"abort_remaining_burst"`
		}
		Reload struct {
			Base   int `yaml:"ticks_per_torpedo"`
			Damage int `yaml:"damage_per_additional_tick"`
		}
		Deflection struct {
			Enabled bool
			Offset  int `yaml:"probability_offset_percent"`
			Loss    int `yaml:"shield_loss_scale_percent"`
		}
		Cost   int                                      `yaml:"manufacturing_energy_per_round"`
		Limits struct{ Starbase, Planet, Flagship int } `yaml:"replenishment_per_dock"`
	}
	Novas struct {
		Radius   int                    `yaml:"blast_radius_sectors"`
		Builds   int                    `yaml:"planet_build_damage"`
		Ignition int                    `yaml:"ignition_percent"`
		Delay    int                    `yaml:"cascade_delay_ticks"`
		Bases    struct{ Min, Max int } `yaml:"starbase_shield_damage"`
		Hull     struct {
			Near int `yaml:"distance_1"`
			Far  int `yaml:"distance_2"`
		} `yaml:"ship_hull_damage"`
	}
	Mines struct {
		Radius      int                            `yaml:"blast_radius_sectors"`
		Chance      int                            `yaml:"cascade_percent"`
		Delay       int                            `yaml:"cascade_delay_ticks"`
		Equivalents int                            `yaml:"damage_torpedo_equivalents"`
		Cost        int                            `yaml:"manufacturing_energy_per_mine"`
		Limits      struct{ Starbase, Planet int } `yaml:"replenishment_per_dock"`
	}
	Planets struct {
		Power             int `yaml:"base_phaser_power"`
		PerBuild          int `yaml:"phaser_power_per_build"`
		Interval          int `yaml:"firing_interval_ticks"`
		NeutralActivation int `yaml:"neutral_activation_percent"`
		Recharge          int `yaml:"energy_regeneration_per_tick"`
		Range             int `yaml:"phaser_range"`
		Energy            int `yaml:"energy_capacity"`
	}
	Starbases struct {
		Power          int `yaml:"phaser_power"`
		Interval       int `yaml:"firing_interval_ticks"`
		Recharge       int `yaml:"energy_regeneration_per_tick"`
		ShieldRecharge int `yaml:"shield_regeneration_per_tick"`
		Range          int `yaml:"phaser_range"`
		Energy         int `yaml:"energy_capacity"`
		Shield         int `yaml:"shield_capacity"`
	}
	Construction struct {
		Duration  int `yaml:"duration_ticks"`
		Energy    int `yaml:"energy_cost"`
		MaxBuilds int `yaml:"maximum_planet_builds"`
		MaxBases  int `yaml:"maximum_starbases_per_team"`
	}
	Layout *galaxy.Layout `yaml:"-"`
}

func Defaults() *Settings {
	s, err := Load("")
	if err != nil {
		panic(err)
	}
	return s
}

func Load(path string) (*Settings, error) {
	s, err := load(path)
	if err != nil {
		if path == "" {
			path = "embedded defaults"
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func load(path string) (*Settings, error) {
	var values map[string]any
	if err := yaml.Unmarshal([]byte(config.ExampleYAML), &values); err != nil {
		return nil, err
	}
	layout := config.GalaxyYAML
	if path != "" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		dec := yaml.NewDecoder(f)
		var overrides map[string]any
		if err := dec.Decode(&overrides); err != nil && err != io.EOF {
			return nil, err
		}
		if overrides == nil {
			return nil, fmt.Errorf("expected a YAML mapping (use {} for defaults)")
		}
		if err := dec.Decode(new(any)); err != io.EOF {
			return nil, fmt.Errorf("expected one YAML document")
		}
		if err := merge(values, overrides, ""); err != nil {
			return nil, err
		}
		if g, ok := overrides["galaxy"].(map[string]any); ok {
			if name, ok := g["layout"].(string); ok {
				if !filepath.IsAbs(name) {
					name = filepath.Join(filepath.Dir(path), name)
				}
				data, err := os.ReadFile(name)
				if err != nil {
					return nil, fmt.Errorf("galaxy.layout: %w", err)
				}
				layout = string(data)
			}
		}
	}
	if err := validate(values, ""); err != nil {
		return nil, err
	}
	data, err := yaml.Marshal(values)
	if err != nil {
		return nil, err
	}
	s := new(Settings)
	if err := yaml.Unmarshal(data, s); err != nil {
		return nil, err
	}
	if _, _, err := net.SplitHostPort(s.Server.Listen); err != nil {
		return nil, fmt.Errorf("server.listen: %w", err)
	}
	s.Movement.Range["trainer"] = s.Movement.Range["fighter"]
	s.Layout, err = galaxy.Parse(layout)
	if err != nil {
		return nil, fmt.Errorf("galaxy.layout %s: %w", s.Galaxy.Layout, err)
	}
	if s.Galaxy.Devices > s.Layout.PlanetCount() {
		return nil, fmt.Errorf("galaxy.acheron_device_count exceeds planet count")
	}
	if s.Construction.MaxBases < s.Layout.BasesPerSide() {
		return nil, fmt.Errorf("construction.maximum_starbases_per_team below starting base count")
	}
	return s, nil
}

// Merge recursively so an override of one nested setting preserves siblings.
// The embedded example is also the schema for features not yet implemented.
func merge(dst, src map[string]any, prefix string) error {
	for k, v := range src {
		key := prefix + k
		old, ok := dst[k]
		if !ok {
			return fmt.Errorf("%s: unknown key", key)
		}
		if m, ok := old.(map[string]any); ok {
			child, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("%s: expected mapping", key)
			}
			if err := merge(m, child, key+"."); err != nil {
				return err
			}
			continue
		}
		if v == nil || reflect.TypeOf(v) != reflect.TypeOf(old) {
			return fmt.Errorf("%s: expected %T", key, old)
		}
		dst[k] = v
	}
	return nil
}

func validate(m map[string]any, prefix string) error {
	for k, v := range m {
		key := prefix + k
		switch x := v.(type) {
		case map[string]any:
			if err := validate(x, key+"."); err != nil {
				return err
			}
		case string:
			if strings.TrimSpace(x) == "" {
				return fmt.Errorf("%s: empty value", key)
			}
			if key == "simulation.tick_interval" {
				d, err := time.ParseDuration(x)
				if err != nil || d <= 0 {
					return fmt.Errorf("%s: expected positive duration with units", key)
				}
			}
			if key == "notifications.ship_combat_scope" && x != "global" {
				return fmt.Errorf("%s: expected global", key)
			}
		case int:
			lo, hi := 1, math.MaxInt32
			switch {
			case strings.HasSuffix(k, "_percent") || prefix == "shields.nova_loss_percent.":
				lo, hi = 0, 100
				if key == "energy_transfer.loss_percent" {
					hi = 99
				}
				if key == "movement.maximum_deviation_percent" || key == "ship_energy.yellow_alert_percent" {
					lo = 1
				}
			case strings.HasPrefix(prefix, "scoring.") && (strings.HasPrefix(k, "friendly_") || k == "star" || k == "planet"):
				lo, hi = math.MinInt32, 0
			case strings.HasPrefix(prefix, "scoring.") && prefix != "scoring.promotion_points.", strings.HasPrefix(prefix, "stargates.") && (k == "minimum" || k == "maximum"):
				lo = 0
			case k == "blast_radius_sectors":
				hi = galaxy.Size - 1
			default:
				switch key {
				case "server.shutdown_countdown_seconds", "session.inactivity_timeout_ticks",
					"ship_energy.raise_shields_cost", "subsystems.repairs.automatic_per_tick",
					"subsystems.critical_hits.hull_variance", "planets.phaser_power_per_build",
					"capture.additional_ticks_per_build", "capture.energy_per_build",
					"construction.energy_cost", "construction.maximum_planet_builds",
					"phasers.energy.shields_raised_surcharge", "phasers.overheating.threshold",
					"phasers.maximum_planet_build_damage", "torpedoes.misfire.minimum_tube_damage",
					"torpedoes.misfire.maximum_tube_damage":
					lo = 0
				}
			}
			if x < lo || x > hi {
				return fmt.Errorf("%s: expected integer in [%d,%d]", key, lo, hi)
			}
		}
	}
	for _, pair := range [][2]string{
		{"min", "max"}, {"minimum", "maximum"}, {"minimum_percent", "maximum_percent"},
		{"minimum_tube_damage", "maximum_tube_damage"}, {"safe", "maximum"},
		{"short_range_sectors", "maximum_range_sectors"},
		{"minimum_operating_integrity", "integrity_capacity"},
		{"minimum", "default"}, {"default", "maximum"},
	} {
		a, ok := m[pair[0]].(int)
		b, ok2 := m[pair[1]].(int)
		if ok && ok2 && a > b {
			return fmt.Errorf("%s%s exceeds %s", prefix, pair[0], pair[1])
		}
	}
	if prefix != "" {
		return nil
	}
	scoring := m["scoring"].(map[string]any)
	awards := scoring["build_points"].([]any)
	if len(awards) != m["construction"].(map[string]any)["maximum_planet_builds"].(int)+1 {
		return fmt.Errorf("scoring.build_points: need one value per level plus conversion")
	}
	for _, v := range awards {
		if n, ok := v.(int); !ok || n < 0 {
			return fmt.Errorf("scoring.build_points: expected nonnegative integers")
		}
	}
	ranks := scoring["promotion_points"].(map[string]any)
	if ranks["lieutenant"].(int) >= ranks["captain"].(int) || ranks["captain"].(int) >= ranks["admiral"].(int) {
		return fmt.Errorf("scoring.promotion_points: thresholds must increase")
	}
	gates := m["stargates"].(map[string]any)
	for name, cost := range gates["transfer_cost"].(map[string]any) {
		if cost.(int) > gates["energy_capacity"].(int) {
			return fmt.Errorf("stargates.transfer_cost.%s exceeds capacity", name)
		}
	}
	energy := m["phasers"].(map[string]any)["energy"].(map[string]any)
	power := m["acheron"].(map[string]any)["phaser_energy"].(int)
	if power < energy["minimum"].(int) || power > energy["maximum"].(int) {
		return fmt.Errorf("acheron.phaser_energy outside phaser limits")
	}
	return nil
}
