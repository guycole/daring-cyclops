package session

import (
	"context"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type weaponOrder struct {
	player, id      string
	request, result proto.Message
}

func weaponError(reason pb.WeaponOrderFailure_Reason) error {
	code := codes.FailedPrecondition
	switch reason {
	case pb.WeaponOrderFailure_INVALID_REQUEST:
		code = codes.InvalidArgument
	case pb.WeaponOrderFailure_QUEUE_FULL:
		code = codes.ResourceExhausted
	case pb.WeaponOrderFailure_CANCELLED:
		code = codes.Aborted
	}
	st := status.New(code, reason.String())
	if detail, err := st.WithDetails(&pb.WeaponOrderFailure{Reason: reason}); err == nil {
		return detail.Err()
	}
	return st.Err()
}

func (svc *Service) SetShields(ctx context.Context, r *pb.ShieldRequest) (*pb.ShieldResponse, error) {
	switch r.GetAction() {
	case pb.ShieldRequest_UP, pb.ShieldRequest_DOWN:
		if r.Units != 0 {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	case pb.ShieldRequest_TRANSFER:
		if r.Units == 0 {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	default:
		return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
	}
	result, err := svc.weaponCommand(ctx, r.GetSessionId(), r.GetPlayerName(), r.GetRequestId(), r)
	if err != nil {
		return nil, err
	}
	return result.(*pb.ShieldResponse), nil
}

func (svc *Service) FireTorpedoes(ctx context.Context, r *pb.TorpedoRequest) (*pb.TorpedoResponse, error) {
	if len(r.GetTargets()) == 0 {
		return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
	}
	for _, p := range r.Targets {
		if p == nil {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	}
	result, err := svc.weaponCommand(ctx, r.GetSessionId(), r.GetPlayerName(), r.GetRequestId(), r)
	if err != nil {
		return nil, err
	}
	return result.(*pb.TorpedoResponse), nil
}

func (svc *Service) weaponCommand(ctx context.Context, id, name, key string, request proto.Message) (proto.Message, error) {
	if id == "" || name == "" || key == "" || len(key) > 128 {
		return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
	}
	gs, ok := svc.registry.get(id)
	if !ok {
		return nil, status.Error(codes.NotFound, "session not found")
	}
	gs.mu.Lock()
	o, err := gs.submitWeapon(name, key, request)
	gs.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, status.FromContextError(ctx.Err()).Err()
	case <-o.done:
		if o.err != nil {
			return nil, o.err
		}
		return proto.Clone(o.weapon.result), nil
	}
}

func (gs *GameSession) submitWeapon(name, id string, request proto.Message) (*order, error) {
	history := gs.receipts[name]
	if history != nil {
		if previous := history.byID[id]; previous != nil {
			if previous.weapon == nil || !proto.Equal(previous.weapon.request, request) {
				return nil, status.Error(codes.AlreadyExists, "request ID reused with different command")
			}
			return previous, nil
		}
	}
	s := gs.ships[name]
	if gs.State != SessionStateActive || gs.clock.stopped || s == nil {
		return nil, weaponError(pb.WeaponOrderFailure_NOT_ACTIVE)
	}
	if len(s.queue) >= queueLimit {
		return nil, weaponError(pb.WeaponOrderFailure_QUEUE_FULL)
	}
	if history == nil {
		history = &movementHistory{byID: make(map[string]*order)}
		gs.receipts[name] = history
	}
	o := &order{done: make(chan struct{}), weapon: &weaponOrder{player: name, id: id, request: proto.Clone(request)}}
	history.byID[id] = o
	gs.players[name].lastActivity = int64(gs.CurrentStardate)
	s.queue = append(s.queue, o)
	if len(s.queue) == 1 {
		gs.startNext(s)
	}
	return o, nil
}

func (gs *GameSession) startWeapon(s *ship, o *order) bool {
	switch r := o.weapon.request.(type) {
	case *pb.RepairShipRequest:
		return gs.beginRepair(s, o, r)
	case *pb.TractorRequest:
		o.weapon.result, o.err = gs.executeTractor(s, r)
		gs.finish(s, nil, nil)
		return false
	case *pb.ShieldRequest:
		o.weapon.result, o.err = gs.setShields(s, r)
		gs.finish(s, nil, nil)
		return false
	case *pb.TorpedoRequest:
		return gs.beginBurst(s, o, r)
	case *pb.RadioRequest:
		o.weapon.result, o.err = gs.executeRadio(s, r)
		gs.finish(s, nil, nil)
		return false
	case *pb.PlanetActionRequest:
		return gs.beginPlanetAction(s, o, r)
	case *pb.DropMineRequest:
		return gs.beginDrop(s, o, r)
	default:
		panic("unknown weapon command")
	}
}

func (gs *GameSession) setShields(s *ship, r *pb.ShieldRequest) (*pb.ShieldResponse, error) {
	cfg := gs.rules
	response := &pb.ShieldResponse{CompletedTick: int64(gs.CurrentStardate)}
	switch r.Action {
	case pb.ShieldRequest_UP:
		if !s.shields {
			cost := cfg.ShipEnergy.Raise
			if s.energy == 0 || s.energy < cost {
				return nil, weaponError(pb.WeaponOrderFailure_NO_ENERGY)
			}
			if s.shieldEnergy == 0 || !gs.deviceCheck(s, pb.SubsystemReport_DEFLECTOR_SHIELDS) {
				return nil, weaponError(pb.WeaponOrderFailure_DEVICE_DISABLED)
			}
			s.energy -= cost
			gs.releaseTow(s)
			s.shields = true
			s.cloaked = false
			response.EnergyDebited = int64(cost)
		}
	case pb.ShieldRequest_DOWN:
		s.shields = false
	case pb.ShieldRequest_TRANSFER:
		caps := cfg.ShipEnergy.Profiles[s.profile]
		n := int64(r.Units)
		if n > 0 {
			n = min(n, int64(s.energy), int64(caps.ShieldCapacity-s.shieldEnergy))
		} else {
			n = -min(-n, int64(s.shieldEnergy), int64(caps.ShipCapacity-s.energy))
		}
		s.energy -= int(n)
		s.shieldEnergy += int(n)
		if s.shieldEnergy == 0 {
			s.shields = false
		}
		response.UnitsTransferred = n
	}
	response.Raised = s.shields
	response.ShipEnergy = int64(s.energy)
	response.ShieldEnergy = int64(s.shieldEnergy)
	return response, nil
}

func (gs *GameSession) deviceCheck(s *ship, device pb.SubsystemReport_Device) bool {
	damage := s.damage[device]
	critical := gs.rules.Subsystems.Critical
	if damage == 0 {
		return true
	}
	return damage < critical && gs.rng.IntN(critical) < critical-damage
}
