package session

import (
	"context"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func dockError(reason pb.DockFailure_Reason) error {
	code := codes.FailedPrecondition
	switch reason {
	case pb.DockFailure_INVALID_REQUEST:
		code = codes.InvalidArgument
	case pb.DockFailure_QUEUE_FULL:
		code = codes.ResourceExhausted
	case pb.DockFailure_CANCELLED:
		code = codes.Aborted
	}
	st := status.New(code, reason.String())
	if detailed, err := st.WithDetails(&pb.DockFailure{Reason: reason}); err == nil {
		return detailed.Err()
	}
	return st.Err()
}

func (svc *Service) DockShip(ctx context.Context, r *pb.DockShipRequest) (*pb.DockShipResponse, error) {
	if r.GetSessionId() == "" || r.GetPlayerName() == "" || r.GetRequestId() == "" || len(r.RequestId) > 128 || (r.Installation == nil) == (r.FlagshipName == "") {
		return nil, dockError(pb.DockFailure_INVALID_REQUEST)
	}
	gs, ok := svc.registry.get(r.SessionId)
	if !ok {
		return nil, status.Error(codes.NotFound, "session not found")
	}
	gs.mu.Lock()
	o, err := gs.submitDock(r)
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
		return proto.Clone(o.supply).(*pb.DockShipResponse), nil
	}
}

func (gs *GameSession) submitDock(r *pb.DockShipRequest) (*order, error) {
	name := r.PlayerName
	h := gs.receipts[name]
	if h != nil {
		if previous := h.byID[r.RequestId]; previous != nil {
			if !proto.Equal(previous.dock, r) {
				return nil, status.Error(codes.AlreadyExists, "request ID reused with different command")
			}
			return previous, nil
		}
	}
	s := gs.ships[name]
	if gs.State != SessionStateActive || gs.clock.stopped || s == nil {
		return nil, dockError(pb.DockFailure_NOT_ACTIVE)
	}
	if len(s.queue) >= queueLimit {
		return nil, dockError(pb.DockFailure_QUEUE_FULL)
	}
	if h == nil {
		h = &movementHistory{byID: make(map[string]*order)}
		gs.receipts[name] = h
	}
	o := &order{dock: proto.Clone(r).(*pb.DockShipRequest), done: make(chan struct{})}
	h.byID[r.RequestId] = o
	gs.players[name].lastActivity = int64(gs.CurrentStardate)
	s.queue = append(s.queue, o)
	if len(s.queue) == 1 {
		gs.startNext(s)
	}
	return o, nil
}

func (gs *GameSession) dockSource(s *ship, side Side, p point) *galaxy.Sector {
	if !p.valid() || s.pos.distance(p) != 1 || s.cloaked {
		return nil
	}
	tile := &gs.Galaxy[p.x][p.y]
	if tile.Void && !s.device {
		return nil
	}
	owner := tile.Object
	if owner == galaxy.Planet {
		owner = tile.Owner
	}
	if allegiance(owner) != pb.Side(side) {
		return nil
	}
	return tile
}

// Supply energy first, then manufacture only whole rounds and mines.
func (gs *GameSession) resupply(s *ship, r *pb.DockShipRequest) (*pb.DockShipResponse, error) {
	if s.cloaked {
		return nil, dockError(pb.DockFailure_CLOAKED)
	}
	if r.FlagshipName != "" {
		carrier := gs.adjacentAlly(r.PlayerName, r.FlagshipName)
		if carrier == nil || carrier.profile != "flagship" || carrier.transit != pb.MovementMode_MOVEMENT_MODE_UNSPECIFIED || carrier.dockCarrier != nil {
			return nil, dockError(pb.DockFailure_UNAVAILABLE)
		}
		// Moving to a carrier releases any visitors docked with this ship.
		gs.releaseDocking(s)
		supply := gs.supplyFromFlagship(s, carrier)
		return &pb.DockShipResponse{FlagshipName: r.FlagshipName, CompletedTick: int64(gs.CurrentStardate), ShipEnergyReceived: int64(supply.shipEnergy), TorpedoesReceived: int64(supply.torpedoes), MinesReceived: int64(supply.mines)}, nil
	}
	p := point{int(r.Installation.X), int(r.Installation.Y)}
	tile := gs.dockSource(s, gs.players[r.PlayerName].side, p)
	if tile == nil {
		return nil, dockError(pb.DockFailure_UNAVAILABLE)
	}
	cfg := gs.rules
	limits, torpedoes, mines := cfg.Docking.Planet, cfg.Torpedoes.Limits.Planet, cfg.Mines.Limits.Planet
	if tile.Object != galaxy.Planet {
		limits, torpedoes, mines = cfg.Docking.Starbase, cfg.Torpedoes.Limits.Starbase, cfg.Mines.Limits.Starbase
	}
	supply := func(current *int, capacity, limit, cost int) int64 {
		units := min(max(0, capacity-*current), limit, tile.Energy/cost)
		*current += units
		tile.Energy -= units * cost
		return int64(units)
	}
	caps := cfg.ShipEnergy.Profiles[s.profile]
	ammo := gs.magazine(s.profile)
	result := &pb.DockShipResponse{Installation: p.proto(), CompletedTick: int64(gs.CurrentStardate)}
	result.ShipEnergyReceived = supply(&s.energy, caps.ShipCapacity, limits.Ship, 1)
	result.ShieldEnergyReceived = supply(&s.shieldEnergy, caps.ShieldCapacity, limits.Shield, 1)
	result.TorpedoesReceived = supply(&s.stores.ready, ammo.ready, torpedoes, cfg.Torpedoes.Cost)
	result.ReserveTorpedoesReceived = supply(&s.stores.reserveTorpedoes, ammo.reserveTorpedoes, torpedoes-int(result.TorpedoesReceived), cfg.Torpedoes.Cost)
	result.MinesReceived = supply(&s.stores.mines, ammo.mines, mines, cfg.Mines.Cost)
	result.ReserveMinesReceived = supply(&s.stores.reserveMines, ammo.reserveMines, mines-int(result.MinesReceived), cfg.Mines.Cost)
	s.dockAt = &p
	s.dockCarrier = nil
	s.lifeTicks = cfg.Subsystems.LifeSupport.Ticks
	return result, nil
}

func (gs *GameSession) rechargeInstallations() {
	if gs.Galaxy == nil {
		return
	}
	cfg := gs.rules
	for x := range gs.Galaxy {
		for y := range gs.Galaxy[x] {
			tile := &gs.Galaxy[x][y]
			switch tile.Object {
			case galaxy.Planet:
				tile.Energy = int(min(int64(cfg.Planets.Energy), int64(tile.Energy)+int64(cfg.Planets.Recharge)))
			case galaxy.FederationBase, galaxy.EmpireBase:
				tile.Energy = int(min(int64(cfg.Starbases.Energy), int64(tile.Energy)+int64(cfg.Starbases.Recharge)))
				tile.Shields = int(min(int64(cfg.Starbases.Shield), int64(tile.Shields)+int64(cfg.Starbases.ShieldRecharge)))
			}
		}
	}
}
