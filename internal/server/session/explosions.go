package session

import (
	"math"
	"slices"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

func (gs *GameSession) damagePlanet(p point, builds int, source combatSource) {
	tile := &gs.Galaxy[p.x][p.y]
	if tile.Object != galaxy.Planet {
		return
	}
	tile.Builds -= builds
	if tile.Builds < 0 {
		gs.creditCombat(source, 0, 10*int64(gs.rules.Scoring.Destruction.Planet))
		*tile = galaxy.Sector{Void: tile.Void}
	}
}

func (gs *GameSession) damageBase(p point, damage int, source combatSource) {
	tile := &gs.Galaxy[p.x][p.y]
	applied := min(max(0, tile.Shields), damage)
	tile.Shields -= applied
	gs.scoreBaseHit(source, Side(allegiance(tile.Object)), int64(applied), tile.Shields <= 0)
	if tile.Shields <= 0 {
		*tile = galaxy.Sector{Void: tile.Void}
	}
}

func (gs *GameSession) explodeStar(center point, source combatSource) {
	tile := &gs.Galaxy[center.x][center.y]
	if tile.Object != galaxy.Star || gs.pendingNovas[center] {
		return
	}
	cfg := gs.rules.Novas
	gs.creditCombat(source, 0, 10*int64(gs.rules.Scoring.Destruction.Star))
	gs.publishCombat(&pb.CombatEvent{Weapon: pb.CombatEvent_NOVA, Outcome: pb.CombatEvent_IMPACT, Hit: true, Impact: center.proto()}, nil, nil, nil)
	gs.blastShips(center, cfg.Radius, true, source, nil)
	area := window(center, point{cfg.Radius, cfg.Radius})
	for x := area.lo.x; x <= area.hi.x; x++ {
		for y := area.lo.y; y <= area.hi.y; y++ {
			p := point{x, y}
			if p == center {
				continue
			}
			victim := &gs.Galaxy[x][y]
			switch victim.Object {
			case galaxy.Gate:
				damage := gs.rules.Stargates.NovaDamage.Far
				if p.distance(center) == 1 {
					damage = gs.rules.Stargates.NovaDamage.Near
				}
				gs.changeGateIntegrity(p, -gs.rollDamage(damage))
			case galaxy.Planet:
				gs.damagePlanet(p, cfg.Builds, source)
			case galaxy.FederationBase, galaxy.EmpireBase:
				gs.damageBase(p, cfg.Bases.Min+gs.rng.IntN(cfg.Bases.Max-cfg.Bases.Min+1), source)
			}
			if gs.mines[p] {
				gs.explodeMine(p, source, nil)
			}
		}
	}
	*tile = galaxy.Sector{Void: tile.Void, Object: galaxy.BlackHole}
	neighbors := window(center, point{1, 1})
	for x := neighbors.lo.x; x <= neighbors.hi.x; x++ {
		for y := neighbors.lo.y; y <= neighbors.hi.y; y++ {
			p := point{x, y}
			if gs.Galaxy[x][y].Object != galaxy.Star || gs.pendingNovas[p] || gs.rng.IntN(100) >= cfg.Ignition {
				continue
			}
			if gs.pendingNovas == nil {
				gs.pendingNovas = make(map[point]bool)
			}
			gs.pendingNovas[p] = true
			_ = gs.schedule(int64(gs.CurrentStardate)+int64(cfg.Delay), func() {
				delete(gs.pendingNovas, p)
				gs.explodeStar(p, source)
			})
		}
	}
}

func (gs *GameSession) explodeMine(center point, source combatSource, arriving ...*ship) {
	if !gs.mines[center] || gs.pendingMines[center] {
		return
	}
	gs.removeMine(center)
	cfg := gs.rules.Mines
	gs.publishCombat(&pb.CombatEvent{Weapon: pb.CombatEvent_MINE, Outcome: pb.CombatEvent_IMPACT, Hit: true, Impact: center.proto()}, nil, nil, nil)
	gs.blastShips(center, cfg.Radius, false, source, arriving...)
	neighbors := window(center, point{1, 1})
	for x := neighbors.lo.x; x <= neighbors.hi.x; x++ {
		for y := neighbors.lo.y; y <= neighbors.hi.y; y++ {
			p := point{x, y}
			tile := &gs.Galaxy[x][y]
			if tile.Object == galaxy.Gate {
				gs.changeGateIntegrity(p, -gs.rollDamage(gs.rules.Stargates.MineDamage))
			}
			if !gs.mines[p] || gs.pendingMines[p] || gs.rng.IntN(100) >= cfg.Chance {
				continue
			}
			if gs.pendingMines == nil {
				gs.pendingMines = make(map[point]bool)
			}
			gs.pendingMines[p] = true
			_ = gs.schedule(int64(gs.CurrentStardate)+int64(cfg.Delay), func() {
				delete(gs.pendingMines, p)
				gs.explodeMine(p, source, nil)
			})
		}
	}
}

func (gs *GameSession) blastShips(center point, radius int, nova bool, source combatSource, arriving ...*ship) {
	for _, slots := range []*[shipsPerSide]ShipSlot{&gs.FederationSlots, &gs.EmpireSlots} {
		for _, slot := range slots {
			gs.blastShip(slot.PlayerName, gs.ships[slot.PlayerName], center, radius, nova, source, arriving...)
		}
	}
	gs.blastShip(acheronName, gs.acheron, center, radius, nova, source, arriving...)
}

func (gs *GameSession) blastShip(name string, s *ship, center point, radius int, nova bool, source combatSource, arriving ...*ship) {
	if s == nil || !s.inNormalSpace() || s.pos.distance(center) > radius || !nova && s.profile == "miner" {
		return
	}
	caps := gs.shipCapacity(s)
	if s.hullDamage >= caps.HullCapacity || gs.Galaxy[s.pos.x][s.pos.y].Object == galaxy.BlackHole {
		return
	}
	before := s.damage
	var hull, shield int64
	weapon := pb.CombatEvent_MINE
	if nova {
		weapon = pb.CombatEvent_NOVA
		damage := gs.rules.Novas.Hull.Far
		if s.pos.distance(center) <= 1 {
			damage = gs.rules.Novas.Hull.Near
		}
		hull = int64(min(damage, max(0, caps.HullCapacity-s.hullDamage)))
		s.hullDamage += int(hull)
		if s.shields {
			cfg := gs.rules.Shields.NovaLoss
			fraction := float64(cfg.Min+gs.rng.IntN(cfg.Max-cfg.Min+1)) / 100
			shield = min(int64(s.shieldEnergy), int64(math.Round(float64(caps.ShieldCapacity)*fraction)))
			s.shieldEnergy -= int(shield)
			if s.shieldEnergy == 0 {
				s.shields = false
			}
		}
	} else {
		damage := float64(gs.rollDamage(gs.rules.Torpedoes.Impact)) * float64(gs.rules.Mines.Equivalents)
		hull, shield = gs.applyShipHit(s, damage)
	}
	s.redUntil = int64(gs.CurrentStardate) + int64(gs.rules.Alerts.Red)
	destroyed := s.hullDamage >= caps.HullCapacity
	gs.scoreShipHit(source, name, s, hull, subsystemIncrease(before, s.damage), destroyed)
	event := &pb.CombatEvent{Weapon: weapon, Outcome: pb.CombatEvent_IMPACT, Hit: true, Impact: center.proto(), Target: gs.participant(name, s)}
	gs.addHitDetails(event, s, hull, shield, destroyed)
	gs.publishCombat(event, nil, s, nil)
	if destroyed && !slices.Contains(arriving, s) {
		gs.destroyCombatShip(name, s)
	}
}

func (gs *GameSession) changeGateIntegrity(p point, delta int) {
	cfg := gs.rules.Stargates
	gate := &gs.Galaxy[p.x][p.y]
	wasReady := gate.Integrity >= cfg.Minimum
	gate.Integrity = int(max(0, min(int64(cfg.Integrity), int64(gate.Integrity)+int64(delta))))
	ready := gate.Integrity >= cfg.Minimum
	if ready == wasReady {
		return
	}
	outcome := pb.CombatEvent_GATE_DISABLED
	if ready {
		outcome = pb.CombatEvent_GATE_RESTORED
	}
	gs.publishCombat(&pb.CombatEvent{Outcome: outcome, Impact: p.proto()}, nil, nil, nil)
}
