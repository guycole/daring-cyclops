package session

import (
	"math"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

func (gs *GameSession) startDefenses() {
	gs.scheduleDefenseCycle(false)
	gs.scheduleDefenseCycle(true)
}

func (gs *GameSession) scheduleDefenseCycle(bases bool) {
	interval := gs.rules.Planets.Interval
	if bases {
		interval = gs.rules.Starbases.Interval
	}
	_ = gs.schedule(int64(gs.CurrentStardate)+int64(interval), func() {
		gs.defenseCycle(bases)
		gs.scheduleDefenseCycle(bases)
	})
}

func (gs *GameSession) defenseCycle(bases bool) {
	for x := range gs.Galaxy {
		for y := range gs.Galaxy[x] {
			tile := &gs.Galaxy[x][y]
			if bases {
				if tile.Object != galaxy.FederationBase && tile.Object != galaxy.EmpireBase {
					continue
				}
			} else if tile.Object != galaxy.Planet {
				continue
			}
			owner, radius := tile.Owner, gs.rules.Planets.Range
			if bases {
				owner, radius = tile.Object, gs.rules.Starbases.Range
			}
			if owner == galaxy.Empty && gs.rng.IntN(100) >= gs.rules.Planets.NeutralActivation {
				continue
			}
			p := point{x, y}
			for _, slots := range []*[shipsPerSide]ShipSlot{&gs.FederationSlots, &gs.EmpireSlots} {
				for _, slot := range slots {
					if slot.PlayerState != PlayerStateActive || allegiance(owner) == pb.Side(slot.Side) {
						continue
					}
					s := gs.ships[slot.PlayerName]
					if s == nil || s.cloaked || !s.inNormalSpace() || p.distance(s.pos) > radius {
						continue
					}
					if gs.Galaxy[s.pos.x][s.pos.y].Void && !tile.Void {
						continue
					}
					if gs.defensiveShot(p, tile, slot.PlayerName, s, owner, tile.Builds, false) {
						_ = gs.KillPlayer(slot.PlayerName)
					}
				}
			}
			if a := gs.acheron; a != nil && !a.cloaked && a.inNormalSpace() && p.distance(a.pos) <= radius && (!gs.Galaxy[a.pos.x][a.pos.y].Void || tile.Void) {
				if gs.defensiveShot(p, tile, acheronName, a, owner, tile.Builds, false) {
					gs.destroyAcheron()
				}
			}
		}
	}
}

// defensiveShot mutates the target and reports whether the caller should
// kill it. CAPTURE publishes its private result before ending a lost ship.
func (gs *GameSession) defensiveShot(p point, tile *galaxy.Sector, name string, target *ship, owner galaxy.Object, builds int, final bool) bool {
	isBase := tile.Object != galaxy.Planet
	power := int64(gs.rules.Planets.Power) + int64(gs.rules.Planets.PerBuild)*int64(builds)
	if isBase {
		power = int64(gs.rules.Starbases.Power)
	}
	if power > int64(tile.Energy) {
		return false
	}
	tile.Energy -= int(power)
	cfg := gs.rules.Phasers.Attenuation
	attenuation := (float64(cfg.Minimum) + gs.rng.Float64()*float64(cfg.Maximum-cfg.Minimum)) / 100
	damage := float64(power) * math.Pow(attenuation, float64(p.distance(target.pos)))
	hull, shield := gs.applyShipHit(target, damage)
	target.redUntil = int64(gs.CurrentStardate) + int64(gs.rules.Alerts.Red)
	destroyed := target.hullDamage >= gs.shipCapacity(target).HullCapacity
	event := &pb.CombatEvent{
		Weapon: pb.CombatEvent_INSTALLATION_PHASER, Outcome: pb.CombatEvent_IMPACT, Hit: true,
		Target: gs.participant(name, target), Impact: target.pos.proto(),
		Installation: &pb.InstallationDefense{Position: p.proto(), Side: allegiance(owner), Builds: int32(builds), Starbase: isBase, Power: power, FinalShot: final},
	}
	gs.addHitDetails(event, target, hull, shield, destroyed)
	gs.publishCombat(event, nil, target, nil)
	return destroyed
}
