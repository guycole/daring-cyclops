package session

import (
	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

// traceTow advances the two positions in lockstep. The follower moves
// into the leader's previous sector on each successful step.
func (gs *GameSession) traceTow(leader, follower *ship, to point) (point, point) {
	origin := leader.pos
	front, back := origin, follower.pos
	distance := origin.distance(to)
	for i := 1; i <= distance; i++ {
		next := courseStep(origin, to, i, distance)
		tile := gs.Galaxy[next.x][next.y]
		previous := gs.Galaxy[front.x][front.y]
		if tile.Void && !leader.device || previous.Void && !follower.device ||
			gs.occupiedExcept(next, leader, follower) || gs.occupiedExcept(front, leader, follower) ||
			tile.Object != galaxy.Empty && tile.Object != galaxy.BlackHole {
			break
		}
		front, back = next, front
		if tile.Object == galaxy.BlackHole {
			break
		}
	}
	return front, back
}

// A link is reciprocal. Only one end can engage a movement at a time.
type towLink struct {
	a, b             *ship
	aPlayer, bPlayer string
	leader           *ship
}

func (link *towLink) other(s *ship) (*ship, string) {
	if s == link.a {
		return link.b, link.bPlayer
	}
	return link.a, link.aPlayer
}

func (s *ship) waitingForTow() bool {
	return s.tow != nil && s.tow.leader != nil && s.tow.leader != s
}

// releaseTow returns a follower whose queue had been held by the departing
// leader. The caller restarts it once the leader's departure is complete.
func (gs *GameSession) releaseTow(s *ship) *ship {
	if s == nil || s.tow == nil {
		return nil
	}
	link := s.tow
	other, _ := link.other(s)
	s.tow, other.tow = nil, nil
	if link.leader == s {
		other.transit = 0
		return other
	}
	return nil
}

func (gs *GameSession) arriveTow(leader *ship, leaderName string, dest point, link *towLink) {
	follower, followerName := link.other(leader)
	leader.pos, follower.pos = gs.traceTow(leader, follower, dest)
	leader.transit = pb.MovementMode_MOVEMENT_MODE_UNSPECIFIED
	follower.transit = pb.MovementMode_MOVEMENT_MODE_UNSPECIFIED
	leaderDead := gs.arrivalDestroyed(leader, follower)
	followerDead := gs.arrivalDestroyed(follower, leader)
	leaderDead = leaderDead || leader.hullDamage >= gs.shipCapacity(leader).HullCapacity
	result := &pb.MoveShipResponse{
		Position: leader.pos.proto(), CompletedTick: int64(gs.CurrentStardate), Destroyed: leaderDead,
		Obstructed: !leaderDead && leader.pos != dest,
		Follower:   &pb.TowArrival{Position: follower.pos.proto(), ShipName: gs.towPartnerName(leader), Destroyed: followerDead},
	}
	if !leaderDead {
		result.ShipEnergy = int64(leader.energy)
	}
	link.leader = nil
	gs.finish(leader, result, nil)
	if leaderDead {
		_ = gs.KillPlayer(leaderName)
	}
	if followerDead {
		_ = gs.KillPlayer(followerName)
	} else {
		gs.startNext(follower)
	}
}
