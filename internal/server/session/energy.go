package session

import (
	"context"
	"strings"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// transferAmounts finds the smallest debit that delivers the maximum amount
// allowed by the requested amount, the donor's balance and the receiver's room.
func transferAmounts(requested, available, room int64, loss int) (sent, received int64) {
	efficiency := int64(100 - loss)
	received = min(max(0, room), min(requested, available)*efficiency/100)
	sent = (received*100 + efficiency - 1) / efficiency
	return sent, received
}

func (gs *GameSession) adjacentAlly(playerName, shipName string) *ship {
	actor := gs.ships[playerName]
	if actor == nil || actor.cloaked || !actor.inNormalSpace() {
		return nil
	}
	side := gs.players[playerName].side
	for _, slot := range gs.slots(side) {
		if slot.PlayerState != PlayerStateActive || slot.PlayerName == playerName || !strings.EqualFold(slot.ShipName, shipName) {
			continue
		}
		target := gs.ships[slot.PlayerName]
		if target == nil || target.cloaked || !target.inNormalSpace() || actor.pos.distance(target.pos) != 1 {
			return nil
		}
		if gs.Galaxy[target.pos.x][target.pos.y].Void && !actor.device || gs.Galaxy[actor.pos.x][actor.pos.y].Void && !target.device {
			return nil
		}
		return target
	}
	return nil
}

func (s *ship) isDocked() bool {
	return s.dockAt != nil || s.dockCarrier != nil
}

func (gs *GameSession) releaseDocking(s *ship) {
	if s == nil {
		return
	}
	s.dockAt = nil
	s.dockCarrier = nil
	for _, visitor := range gs.ships {
		if visitor.dockCarrier == s {
			visitor.dockCarrier = nil
		}
	}
}

type fleetSupply struct {
	shipEnergy, torpedoes, mines int
}

// supplyFromFlagship transfers existing stores between two distinct,
// validated ships. The ready magazine stays with the Flagship.
func (gs *GameSession) supplyFromFlagship(visitor, carrier *ship) fleetSupply {
	limits := gs.rules.Docking
	capacity := gs.rules.ShipEnergy.Profiles[visitor.profile]
	magazine := gs.magazine(visitor.profile)
	deliver := func(source, dest *int, headroom, limit int) int {
		amount := max(0, min(*source, headroom, limit))
		*source -= amount
		*dest += amount
		return amount
	}
	result := fleetSupply{
		shipEnergy: deliver(&carrier.energy, &visitor.energy, capacity.ShipCapacity-visitor.energy, limits.FlagshipShip),
		torpedoes:  deliver(&carrier.stores.reserveTorpedoes, &visitor.stores.ready, magazine.ready-visitor.stores.ready, gs.rules.Torpedoes.Limits.Flagship),
	}
	if visitor.profile == "miner" {
		result.mines = deliver(&carrier.stores.reserveMines, &visitor.stores.mines, magazine.mines-visitor.stores.mines, limits.FlagshipMines)
	}
	visitor.dockAt = nil
	visitor.dockCarrier = carrier
	visitor.lifeTicks = gs.rules.Subsystems.LifeSupport.Ticks
	return result
}

func transferError(reason pb.TransferEnergyFailure_Reason) error {
	code := codes.FailedPrecondition
	switch reason {
	case pb.TransferEnergyFailure_INVALID_REQUEST:
		code = codes.InvalidArgument
	case pb.TransferEnergyFailure_QUEUE_FULL:
		code = codes.ResourceExhausted
	case pb.TransferEnergyFailure_CANCELLED:
		code = codes.Aborted
	}
	st := status.New(code, reason.String())
	if detailed, err := st.WithDetails(&pb.TransferEnergyFailure{Reason: reason}); err == nil {
		return detailed.Err()
	}
	return st.Err()
}

func (svc *Service) TransferEnergy(ctx context.Context, r *pb.TransferEnergyRequest) (*pb.TransferEnergyResponse, error) {
	if r.GetSessionId() == "" || r.GetPlayerName() == "" || r.GetRequestId() == "" || len(r.RequestId) > 128 ||
		strings.TrimSpace(r.GetRecipientShipName()) == "" || r.GetEnergyRequested() <= 0 {
		return nil, transferError(pb.TransferEnergyFailure_INVALID_REQUEST)
	}
	gs, ok := svc.registry.get(r.SessionId)
	if !ok {
		return nil, status.Error(codes.NotFound, "session not found")
	}
	gs.mu.Lock()
	o, err := gs.submitTransfer(r)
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
		return proto.Clone(o.delivered).(*pb.TransferEnergyResponse), nil
	}
}

func (gs *GameSession) submitTransfer(r *pb.TransferEnergyRequest) (*order, error) {
	name := r.PlayerName
	history := gs.receipts[name]
	if history != nil {
		if previous := history.byID[r.RequestId]; previous != nil {
			if !proto.Equal(previous.transfer, r) {
				return nil, status.Error(codes.AlreadyExists, "request ID reused with different command")
			}
			return previous, nil
		}
	}
	s := gs.ships[name]
	if gs.State != SessionStateActive || gs.clock.stopped || s == nil {
		return nil, transferError(pb.TransferEnergyFailure_NOT_ACTIVE)
	}
	if len(s.queue) >= queueLimit {
		return nil, transferError(pb.TransferEnergyFailure_QUEUE_FULL)
	}
	if history == nil {
		history = &movementHistory{byID: make(map[string]*order)}
		gs.receipts[name] = history
	}
	o := &order{transfer: proto.Clone(r).(*pb.TransferEnergyRequest), done: make(chan struct{})}
	history.byID[r.RequestId] = o
	gs.players[name].lastActivity = int64(gs.CurrentStardate)
	s.queue = append(s.queue, o)
	if len(s.queue) == 1 {
		gs.startNext(s)
	}
	return o, nil
}

func (gs *GameSession) executeTransfer(s *ship, r *pb.TransferEnergyRequest) (*pb.TransferEnergyResponse, error) {
	recipient := gs.adjacentAlly(r.PlayerName, r.RecipientShipName)
	if recipient == nil {
		return nil, transferError(pb.TransferEnergyFailure_UNAVAILABLE)
	}
	room := gs.rules.ShipEnergy.Profiles[recipient.profile].ShipCapacity - recipient.energy
	sent, received := transferAmounts(r.EnergyRequested, int64(s.energy), int64(room), gs.rules.EnergyTransfer.Loss)
	if received == 0 {
		return nil, transferError(pb.TransferEnergyFailure_NO_DELIVERY)
	}
	s.energy -= int(sent)
	recipient.energy += int(received)
	return &pb.TransferEnergyResponse{CompletedTick: int64(gs.CurrentStardate), EnergyDebited: sent, EnergyReceived: received}, nil
}
