package session

import (
	"context"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

func (svc *Service) PlanetAction(ctx context.Context, r *pb.PlanetActionRequest) (*pb.PlanetActionResponse, error) {
	if r.GetPlanet() == nil || r.GetAction() != pb.PlanetActionRequest_CAPTURE && r.GetAction() != pb.PlanetActionRequest_BUILD {
		return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
	}
	result, err := svc.weaponCommand(ctx, r.SessionId, r.PlayerName, r.RequestId, r)
	if err != nil {
		return nil, err
	}
	return result.(*pb.PlanetActionResponse), nil
}

func baseFor(side Side) galaxy.Object {
	if side == SideEmpire {
		return galaxy.EmpireBase
	}
	return galaxy.FederationBase
}

func (gs *GameSession) planetForAction(s *ship, p point, side Side, action pb.PlanetActionRequest_Action) (*galaxy.Sector, error) {
	if s.cloaked {
		return nil, weaponError(pb.WeaponOrderFailure_CLOAKED)
	}
	unavailable := weaponError(pb.WeaponOrderFailure_UNAVAILABLE)
	if !p.valid() || s.pos.distance(p) != 1 {
		return nil, unavailable
	}
	tile := &gs.Galaxy[p.x][p.y]
	if tile.Object != galaxy.Planet || tile.Void && !s.device {
		return nil, unavailable
	}
	friendly := tile.Owner == baseFor(side)
	if friendly != (action == pb.PlanetActionRequest_BUILD) {
		return nil, unavailable
	}
	if friendly && tile.Builds >= gs.rules.Construction.MaxBuilds && gs.baseCount(side) >= gs.rules.Construction.MaxBases {
		return nil, weaponError(pb.WeaponOrderFailure_BASE_LIMIT)
	}
	return tile, nil
}

func (gs *GameSession) baseCount(side Side) int {
	base := baseFor(side)
	count := 0
	for x := range gs.Galaxy {
		for _, tile := range gs.Galaxy[x] {
			if tile.Object == base {
				count++
			}
		}
	}
	return count
}

func (gs *GameSession) beginPlanetAction(s *ship, o *order, r *pb.PlanetActionRequest) bool {
	refuseAction := func(err error) bool { o.err = err; gs.finish(s, nil, nil); return false }
	p := point{int(r.Planet.X), int(r.Planet.Y)}
	if r.Relative {
		p = s.pos.add(p)
	}
	side := gs.players[r.PlayerName].side
	tile, err := gs.planetForAction(s, p, side, r.Action)
	if err != nil {
		return refuseAction(err)
	}
	cost, duration := int64(gs.rules.Construction.Energy), int64(gs.rules.Construction.Duration)
	if r.Action == pb.PlanetActionRequest_CAPTURE {
		capture := gs.rules.Capture
		cost = int64(capture.Energy) * int64(tile.Builds)
		duration = int64(capture.Base) + int64(capture.Extra)*int64(tile.Builds)
	}
	if cost > int64(s.energy) {
		return refuseAction(weaponError(pb.WeaponOrderFailure_NO_ENERGY))
	}
	revision, owner := tile.OwnershipRevision, tile.Owner
	source := gs.sourceAtLaunch(r.PlayerName)
	due := int64(gs.CurrentStardate) + duration
	err = gs.schedule(due, func() {
		if len(s.queue) == 0 || s.queue[0] != o {
			return
		}
		current, err := gs.planetForAction(s, p, side, r.Action)
		if err == nil && (current.OwnershipRevision != revision || current.Owner != owner) {
			err = weaponError(pb.WeaponOrderFailure_TARGET_CHANGED)
		}
		if err != nil {
			o.err = err
			gs.finish(s, nil, nil)
			gs.startNext(s)
			return
		}
		result := &pb.PlanetActionResponse{Position: p.proto(), CompletedTick: int64(gs.CurrentStardate), Owner: pb.Side(side), EnergyDebited: cost}
		if r.Action == pb.PlanetActionRequest_CAPTURE {
			gs.capturePlanet(s, r.PlayerName, p, current, source, result)
		} else {
			gs.buildPlanet(p, current, source, result)
		}
		o.weapon.result = result
		gs.finish(s, nil, nil)
		if result.ShipDestroyed {
			_ = gs.KillPlayer(r.PlayerName)
		}
		gs.startNext(s)
	})
	if err != nil {
		return refuseAction(weaponError(pb.WeaponOrderFailure_CANCELLED))
	}
	s.energy -= int(cost)
	return true
}

func (gs *GameSession) capturePlanet(s *ship, name string, p point, tile *galaxy.Sector, source combatSource, result *pb.PlanetActionResponse) {
	formerOwner, formerBuilds := tile.Owner, tile.Builds
	tile.Owner = baseFor(source.side)
	tile.OwnershipRevision++
	if gs.rules.Capture.ResetBuilds {
		tile.Builds = 0
	}
	if tile.Device && !s.device {
		tile.Device = false
		s.device = true
		result.DeviceDiscovered = true
	}
	result.Builds = int32(tile.Builds)
	result.PointsAwardedTenths = gs.creditScore(source, 0, 0, 10*int64(gs.rules.Scoring.Capture))
	gs.ensureScore(source.player, source.side).stats.Captures++
	gs.recordPlanetKnowledge(source.side, p)
	if gs.rules.Capture.FinalShot {
		result.ShipDestroyed = gs.defensiveShot(p, tile, name, s, formerOwner, formerBuilds, true)
	}
}

func (gs *GameSession) buildPlanet(p point, tile *galaxy.Sector, source combatSource, result *pb.PlanetActionResponse) {
	level := tile.Builds
	award := gs.rules.Scoring.Builds[level]
	if level == gs.rules.Construction.MaxBuilds {
		tile.Object = baseFor(source.side)
		tile.Builds = 0
		tile.Device = false
		tile.Shields = gs.rules.Starbases.Shield
		tile.Energy = min(tile.Energy, gs.rules.Starbases.Energy)
		result.Starbase = true
		gs.ensureScore(source.player, source.side).stats.Builds++
	} else {
		tile.Builds++
	}
	result.Builds = int32(tile.Builds)
	result.PointsAwardedTenths = gs.creditScore(source, 0, 0, 10*int64(award))
	gs.recordPlanetKnowledge(source.side, p)
}

func (gs *GameSession) recordPlanetKnowledge(side Side, p point) {
	if gs.known[side] == nil {
		gs.known[side] = make(map[point]bool)
	}
	gs.known[side][p] = true
}
