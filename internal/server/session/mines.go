package session

import (
	"context"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

func (svc *Service) DropMine(ctx context.Context, r *pb.DropMineRequest) (*pb.DropMineResponse, error) {
	if r.GetDestination() == nil {
		return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
	}
	result, err := svc.weaponCommand(ctx, r.GetSessionId(), r.GetPlayerName(), r.GetRequestId(), r)
	if err != nil {
		return nil, err
	}
	return result.(*pb.DropMineResponse), nil
}

func (gs *GameSession) beginDrop(s *ship, o *order, r *pb.DropMineRequest) bool {
	reject := func(reason pb.WeaponOrderFailure_Reason) bool {
		o.err = weaponError(reason)
		gs.finish(s, nil, nil)
		return false
	}
	if s.tow != nil {
		return reject(pb.WeaponOrderFailure_UNAVAILABLE)
	}
	if s.profile != "miner" {
		return reject(pb.WeaponOrderFailure_NOT_MINER)
	}
	if s.stores.mines == 0 {
		return reject(pb.WeaponOrderFailure_NO_AMMUNITION)
	}
	origin := s.pos
	if gs.mines[origin] || gs.Galaxy[origin.x][origin.y].Object != galaxy.Empty {
		return reject(pb.WeaponOrderFailure_UNAVAILABLE)
	}
	movement := &pb.MoveShipRequest{Mode: pb.MovementMode_MOVEMENT_MODE_IMPULSE, Destination: r.Destination, Relative: r.Relative, PlayerName: r.PlayerName}
	dest, duration, err := gs.engage(s, movement)
	if duration == 0 {
		o.err = err
		gs.finish(s, nil, nil)
		return false
	}
	if err == nil {
		gs.releaseDocking(s)
		s.transit = pb.MovementMode_MOVEMENT_MODE_IMPULSE
	}
	credit := gs.sourceAtLaunch(r.PlayerName)
	due := int64(gs.CurrentStardate) + int64(duration)
	if scheduleErr := gs.schedule(due, func() {
		if len(s.queue) == 0 || s.queue[0] != o {
			return
		}
		if err != nil {
			o.err = err
		} else {
			s.pos = gs.trace(s, dest)
			s.transit = pb.MovementMode_MOVEMENT_MODE_UNSPECIFIED
			response := &pb.DropMineResponse{Position: s.pos.proto(), CompletedTick: int64(gs.CurrentStardate)}
			if s.pos != origin {
				gs.placeMine(origin, credit)
				s.stores.mines--
				response.MinePosition = origin.proto()
			}
			response.Destroyed = gs.arrivalDestroyed(s)
			response.RemainingMines = int32(s.stores.mines)
			o.weapon.result = response
		}
		gs.finish(s, nil, nil)
		if result, ok := o.weapon.result.(*pb.DropMineResponse); ok && result.Destroyed {
			_ = gs.KillPlayer(r.PlayerName)
		}
		gs.startNext(s)
	}); scheduleErr != nil {
		gs.cancelMovement(r.PlayerName)
	}
	return true
}

func (gs *GameSession) placeMine(p point, source combatSource) {
	if gs.mines == nil {
		gs.mines = make(map[point]bool)
	}
	if gs.mineSources == nil {
		gs.mineSources = make(map[point]combatSource)
	}
	gs.mines[p] = true
	gs.mineSources[p] = source
}

func (gs *GameSession) removeMine(p point) {
	delete(gs.mines, p)
	delete(gs.mineSources, p)
}

// Arrival resolves contact before the movement response and the next order.
// The arrival handler finishes its own result before queueing the fatality.
func (gs *GameSession) arrivalDestroyed(s *ship, otherArrivals ...*ship) bool {
	p := s.pos
	if gs.Galaxy[p.x][p.y].Object == galaxy.BlackHole {
		return true
	}
	if gs.mines[p] && !gs.pendingMines[p] {
		if s.profile == "miner" {
			gs.removeMine(p)
			if s.stores.mines < gs.magazine(s.profile).mines {
				s.stores.mines++
			}
		} else {
			gs.explodeMine(p, gs.mineSources[p], append(otherArrivals, s)...)
		}
	}
	return s.hullDamage >= gs.shipCapacity(s).HullCapacity
}
