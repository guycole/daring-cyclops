package session

import (
	"context"
	"math"
	"slices"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
)

// planRepair samples damage and docking at execution time. Automatic repairs
// continue while the explicit order waits for its fixed completion tick.
func (gs *GameSession) planRepair(s *ship, requested int64, all bool) (amount, duration int64, ok bool) {
	maximum := int64(slices.Max(s.damage[:]))
	if maximum == 0 {
		return 0, 0, true
	}
	cfg := gs.rules.Subsystems.Repairs
	base := int64(cfg.DefaultAmount)
	if s.isDocked() {
		base *= int64(cfg.DockedMultiplier)
	}
	amount = base
	if all {
		amount = maximum
	} else if requested > 0 {
		amount = requested
	}
	amount = min(amount, maximum)
	length := int64(cfg.DefaultDuration)
	if amount > math.MaxInt64/length {
		return 0, 0, false
	}
	work := length * amount
	duration = work / base
	if work%base != 0 {
		duration++
	}
	if duration > math.MaxInt64-int64(gs.CurrentStardate) {
		return 0, 0, false
	}
	return amount, duration, true
}

func applyRepair(s *ship, amount int64) int64 {
	var total int64
	for device, damage := range s.damage {
		points := min(int64(damage), amount)
		s.damage[device] -= int(points)
		total += points
	}
	return total
}

func (svc *Service) RepairShip(ctx context.Context, r *pb.RepairShipRequest) (*pb.RepairShipResponse, error) {
	if r == nil {
		return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
	}
	switch work := r.Work.(type) {
	case nil:
	case *pb.RepairShipRequest_Amount:
		if work.Amount <= 0 {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	case *pb.RepairShipRequest_All:
		if !work.All {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	}
	result, err := svc.weaponCommand(ctx, r.SessionId, r.PlayerName, r.RequestId, r)
	if err != nil {
		return nil, err
	}
	return result.(*pb.RepairShipResponse), nil
}

func (gs *GameSession) beginRepair(s *ship, o *order, r *pb.RepairShipRequest) bool {
	amount, duration, ok := gs.planRepair(s, r.GetAmount(), r.GetAll())
	if !ok {
		o.err = weaponError(pb.WeaponOrderFailure_UNAVAILABLE)
		gs.finish(s, nil, nil)
		return false
	}
	complete := func() {
		o.weapon.result = &pb.RepairShipResponse{
			CappedAmount: amount, PointsApplied: applyRepair(s, amount),
			CompletedTick: int64(gs.CurrentStardate), Subsystems: gs.subsystemReports(s),
		}
		gs.finish(s, nil, nil)
	}
	if duration == 0 {
		complete()
		return false
	}
	if err := gs.schedule(int64(gs.CurrentStardate)+duration, func() {
		if len(s.queue) == 0 || s.queue[0] != o {
			return
		}
		complete()
		gs.startNext(s)
	}); err != nil {
		o.err = weaponError(pb.WeaponOrderFailure_CANCELLED)
		gs.finish(s, nil, nil)
		return false
	}
	return true
}
