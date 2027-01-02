package session

import (
	"context"
	"strings"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
)

func (svc *Service) Tractor(ctx context.Context, r *pb.TractorRequest) (*pb.TractorResponse, error) {
	if r == nil {
		return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
	}
	switch action := r.Action.(type) {
	case *pb.TractorRequest_TargetShipName:
		if strings.TrimSpace(action.TargetShipName) == "" || len(action.TargetShipName) > 128 {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	case *pb.TractorRequest_Release:
		if !action.Release {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	default:
		return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
	}
	result, err := svc.weaponCommand(ctx, r.SessionId, r.PlayerName, r.RequestId, r)
	if err != nil {
		return nil, err
	}
	return result.(*pb.TractorResponse), nil
}

func (gs *GameSession) executeTractor(s *ship, r *pb.TractorRequest) (*pb.TractorResponse, error) {
	if r.GetRelease() {
		gs.releaseTow(s)
	} else if err := gs.attachTow(s, r.PlayerName, strings.TrimSpace(r.GetTargetShipName())); err != nil {
		return nil, err
	}
	return &pb.TractorResponse{CompletedTick: int64(gs.CurrentStardate), TowPartner: gs.towPartnerName(s)}, nil
}

// attachTow resolves the other ship at execution time and leaves both
// queues and positions untouched if the beam fails to acquire a lock.
func (gs *GameSession) attachTow(s *ship, player, shipName string) error {
	partner := gs.adjacentAlly(player, shipName)
	if partner == nil || s.shields || partner.shields {
		return weaponError(pb.WeaponOrderFailure_UNAVAILABLE)
	}
	if s.tow != nil {
		other, _ := s.tow.other(s)
		if other == partner {
			return nil
		}
		return weaponError(pb.WeaponOrderFailure_UNAVAILABLE)
	}
	if partner.tow != nil || len(partner.queue) > 0 || partner.transit != pb.MovementMode_MOVEMENT_MODE_UNSPECIFIED {
		return weaponError(pb.WeaponOrderFailure_UNAVAILABLE)
	}
	if !gs.deviceCheck(s, pb.SubsystemReport_TRACTOR_BEAM) {
		return weaponError(pb.WeaponOrderFailure_DEVICE_DISABLED)
	}
	var otherPlayer string
	for name, candidate := range gs.ships {
		if candidate == partner {
			otherPlayer = name
			break
		}
	}
	link := &towLink{a: s, b: partner, aPlayer: player, bPlayer: otherPlayer}
	s.tow, partner.tow = link, link
	return nil
}

func (gs *GameSession) towPartnerName(s *ship) string {
	if s.tow == nil {
		return ""
	}
	partner, player := s.tow.other(s)
	return gs.participant(player, partner).ShipName
}
