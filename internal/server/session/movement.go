package session

import (
	"fmt"
	"math"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

type point struct{ x, y int }

func (p point) valid() bool       { return p.x >= 0 && p.x < galaxy.Size && p.y >= 0 && p.y < galaxy.Size }
func (p point) add(q point) point { return point{p.x + q.x, p.y + q.y} }
func (p point) sub(q point) point { return point{p.x - q.x, p.y - q.y} }
func (p point) distance(q point) int {
	d := p.sub(q)
	return max(d.x, -d.x, d.y, -d.y)
}
func (p point) proto() *pb.Position { return &pb.Position{X: int32(p.x), Y: int32(p.y)} }

type ship struct {
	tow                                 *towLink
	pos                                 point
	damage                              [pb.SubsystemReport_SENSORS + 1]int
	shieldEnergy, hullDamage, lifeTicks int
	dockAt                              *point
	dockCarrier                         *ship
	radioEnabled                        bool
	redUntil                            int64
	recloakAt                           int64
	phaserReady                         []int64
	stores                              ammunition
	cloaked                             bool
	profile                             string
	energy                              int
	shields, device                     bool

	transit pb.MovementMode
	queue   []*order
}

func (gs *GameSession) initializeGalaxy(seed uint64) {
	// Settings validation guarantees enough eligible planets.
	if err := gs.Galaxy.PlaceDevices(seed, gs.rules.Galaxy.Devices); err != nil {
		panic(err)
	}
	for x := range gs.Galaxy {
		for y := range gs.Galaxy[x] {
			s := &gs.Galaxy[x][y]
			switch s.Object {
			case galaxy.Planet:
				s.Energy = gs.rules.Planets.Energy
			case galaxy.FederationBase, galaxy.EmpireBase:
				s.Energy = gs.rules.Starbases.Energy
				s.Shields = gs.rules.Starbases.Shield
			case galaxy.Gate:
				s.Energy = gs.rules.Stargates.Energy
				s.Integrity = gs.rules.Stargates.Integrity
				gs.gates = append(gs.gates, point{x, y})
			}
		}
	}
}

func (gs *GameSession) occupied(p point, except *ship) bool {
	return gs.occupiedExcept(p, except, nil)
}

func (gs *GameSession) occupiedExcept(p point, first, second *ship) bool {
	if _, ok := gs.reserved[p]; ok {
		return true
	}
	if a := gs.acheron; a != nil && a != first && a != second && a.pos == p {
		return true
	}
	for _, s := range gs.ships {
		// Keep a warp origin available in case a blocked path stops there.
		// A ship in gate transit has a reserved exit and cannot fall back.
		if s != first && s != second && s.pos == p && s.transit != pb.MovementMode_MOVEMENT_MODE_GATE {
			return true
		}
	}
	return false
}
func (s *ship) inNormalSpace() bool {
	return s.transit != pb.MovementMode_MOVEMENT_MODE_MOVE && s.transit != pb.MovementMode_MOVEMENT_MODE_GATE
}

func (gs *GameSession) launch(name string, kind ShipType, trainer bool) error {
	profile := [...]string{"", "scout", "fighter", "miner", "flagship"}[kind]
	if trainer {
		profile = "trainer"
	}
	var free []point
	for x := range gs.Galaxy {
		for y, sector := range gs.Galaxy[x] {
			p := point{x, y}
			if !sector.Void && sector.Object == galaxy.Empty && !gs.occupied(p, nil) {
				free = append(free, p)
			}
		}
	}
	if len(free) == 0 {
		return fmt.Errorf("no free ordinary-space sector")
	}
	gs.ships[name] = gs.commission(profile, free[gs.rng.IntN(len(free))])
	return nil
}

// Trace the grid line in order, rounding each minor-axis offset to the
// nearest sector. Return the last clear sector, or the first black hole.
func (gs *GameSession) trace(s *ship, to point) point {
	from := s.pos
	n := from.distance(to)
	last := from
	for i := 1; i <= n; i++ {
		p := courseStep(from, to, i, n)
		tile := gs.Galaxy[p.x][p.y]
		if tile.Void && !s.device || gs.occupied(p, s) {
			break
		}
		if tile.Object == galaxy.BlackHole {
			return p
		}
		if tile.Object != galaxy.Empty {
			break
		}
		last = p
	}
	return last
}

func courseStep(from, to point, index, distance int) point {
	delta := to.sub(from)
	step := func(axis int) int { return int(math.Round(float64(index*axis) / float64(distance))) }
	return from.add(point{step(delta.x), step(delta.y)})
}

func (gs *GameSession) navigation(s *ship, to point) point {
	threshold := gs.rules.Subsystems.Critical
	damage := min(s.damage[pb.SubsystemReport_COMPUTER], threshold)
	if damage == 0 || gs.rng.IntN(threshold) < threshold-damage {
		return to
	}
	length := s.pos.distance(to)
	limit := int(math.Ceil(float64(length*damage*gs.rules.Movement.Deviation) / float64(100*threshold)))
	var alternatives []point
	for x := max(0, to.x-limit); x <= min(galaxy.Size-1, to.x+limit); x++ {
		for y := max(0, to.y-limit); y <= min(galaxy.Size-1, to.y+limit); y++ {
			p := point{x, y}
			if p != to && p.distance(s.pos) == length {
				alternatives = append(alternatives, p)
			}
		}
	}
	if len(alternatives) == 0 {
		return to
	}
	return alternatives[gs.rng.IntN(len(alternatives))]
}

func (gs *GameSession) engage(s *ship, req *pb.MoveShipRequest) (point, int, error) {
	cfg := gs.rules.Movement
	if req.Mode == pb.MovementMode_MOVEMENT_MODE_GATE {
		if s.tow != nil {
			return point{}, 0, refuse(pb.MovementFailure_TOW_ACTIVE, 0)
		}
		exit, err := gs.gate(s, req.PlayerName)
		if err != nil {
			return point{}, 0, err
		}
		return exit, cfg.Duration.Gate, nil
	}
	dest := point{int(req.Destination.X), int(req.Destination.Y)}
	if req.Relative {
		dest = s.pos.add(dest)
	}
	if !dest.valid() {
		return point{}, 0, refuse(pb.MovementFailure_OFF_MAP, 0)
	}
	distance := s.pos.distance(dest)
	critical := gs.rules.Subsystems.Critical
	damage, duration, limit := s.damage[pb.SubsystemReport_IMPULSE_ENGINES], cfg.Duration.Impulse, 1
	if req.Mode == pb.MovementMode_MOVEMENT_MODE_MOVE {
		damage, duration = s.damage[pb.SubsystemReport_WARP_ENGINES], cfg.Duration.Move
		maximum := cfg.Range[s.profile].Maximum
		if s.isAcheron() {
			maximum = gs.rules.Acheron.MoveLimit
		}
		limit = deviceRange(maximum, damage, critical)
	}
	if distance == 0 || damage >= critical || distance > limit {
		return point{}, 0, refuse(pb.MovementFailure_OUT_OF_RANGE, 0)
	}
	multiplier := 1
	if link := s.tow; link != nil {
		other, _ := link.other(s)
		if len(other.queue) > 0 || other.transit != pb.MovementMode_MOVEMENT_MODE_UNSPECIFIED {
			return point{}, 0, refuse(pb.MovementFailure_TOW_PARTNER_BUSY, 0)
		}
		multiplier = cfg.TowingMultiplier
	} else if s.shields {
		multiplier = cfg.ShieldMultiplier
	}
	cost := int64(cfg.Energy) * int64(distance) * int64(distance)
	if s.isAcheron() {
		cost = 0
	}
	if cost > int64(s.energy/multiplier) {
		return point{}, 0, refuse(pb.MovementFailure_NO_ENERGY, 0)
	}
	if damage > 0 && gs.rng.IntN(critical) >= critical-damage {
		return point{}, cfg.Stall, refuse(pb.MovementFailure_ENGINE_STALL, 0)
	}
	s.energy -= int(cost) * multiplier
	if req.Mode == pb.MovementMode_MOVEMENT_MODE_MOVE && !s.isAcheron() {
		excess := distance - cfg.Range[s.profile].Safe
		if excess > 0 && gs.rng.IntN(100) < min(100, excess*cfg.OverdriveRisk) {
			s.damage[pb.SubsystemReport_WARP_ENGINES] += 1 + gs.rng.IntN(cfg.OverdriveMaxDamage)
		}
	}
	return gs.navigation(s, dest), duration, nil
}

func (gs *GameSession) gate(s *ship, name string) (point, error) {
	unavailable := refuse(pb.MovementFailure_GATE_UNAVAILABLE, 0)
	if s.shields {
		return point{}, refuse(pb.MovementFailure_SHIELDS_RAISED, 0)
	}
	if s.energy <= 0 {
		return point{}, refuse(pb.MovementFailure_NO_ENERGY, 0)
	}
	cfg := gs.rules.Stargates
	visible := func(p point) bool {
		sector := gs.Galaxy[p.x][p.y]
		return !sector.Void || (s.device && sector.Discovered)
	}
	var entrances []point
	for _, p := range gs.gates {
		if p.distance(s.pos) == 1 && visible(p) {
			entrances = append(entrances, p)
		}
	}
	if len(entrances) != 1 {
		return point{}, unavailable
	}
	entrance := entrances[0]
	dir := entrance.sub(s.pos)
	for n := 1; n <= min(cfg.Range, galaxy.Size); n++ {
		receiver := entrance.add(point{dir.x * n, dir.y * n})
		if !receiver.valid() {
			break
		}
		dst := &gs.Galaxy[receiver.x][receiver.y]
		if dst.Object != galaxy.Gate {
			continue
		}
		exit := receiver.add(dir)
		if !visible(receiver) || !exit.valid() || gs.occupied(exit, nil) {
			return point{}, unavailable
		}
		tile := gs.Galaxy[exit.x][exit.y]
		if tile.Void && !s.device || tile.Object != galaxy.Empty && tile.Object != galaxy.BlackHole {
			return point{}, unavailable
		}
		src := &gs.Galaxy[entrance.x][entrance.y]
		cost := cfg.Costs[s.profile]
		short := max(0, cost-min(src.Energy, dst.Energy))
		damage := max(0, cfg.Minimum-min(src.Integrity, dst.Integrity))
		wait := max((short+cfg.Recharge-1)/cfg.Recharge, (damage+cfg.Repair-1)/cfg.Repair)
		if wait > 0 {
			return point{}, refuse(pb.MovementFailure_GATE_REGENERATING, wait)
		}
		src.Energy -= cost
		dst.Energy -= cost
		gs.reserved[exit] = name
		return exit, nil
	}
	return point{}, unavailable
}
