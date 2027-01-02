package session

import (
	"context"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// Closing done publishes the immutable result to all waiting RPCs.
type order struct {
	intel        *pb.TeamIntelligenceRequest
	intelligence *pb.TeamIntelligenceResponse
	weapon       *weaponOrder
	quitPlayer   string
	phaser       *pb.FirePhaserRequest
	fired        *pb.FirePhaserResponse
	transfer     *pb.TransferEnergyRequest
	delivered    *pb.TransferEnergyResponse
	dock         *pb.DockShipRequest
	supply       *pb.DockShipResponse
	statusPlayer string
	report       *pb.GetShipStatusResponse
	scan         *pb.ScanRequest
	view         *pb.ScanResponse
	req          *pb.MoveShipRequest
	done         chan struct{}
	result       *pb.MoveShipResponse
	err          error
}
type movementHistory struct {
	byID      map[string]*order
	completed []string
}

const retryWindow = 128
const queueLimit = 64

func refuse(reason pb.MovementFailure_Reason, delay int) error {
	st := status.New(codes.FailedPrecondition, reason.String())
	with, err := st.WithDetails(&pb.MovementFailure{Reason: reason, RetryAfterTicks: int64(delay)})
	if err != nil {
		return st.Err()
	}
	return with.Err()
}

// MoveShip accepts a command exactly once within its retry window. Never
// hold the session mutex while a client waits for simulation time to pass.
func (s *Service) MoveShip(ctx context.Context, req *pb.MoveShipRequest) (*pb.MoveShipResponse, error) {
	if req.GetSessionId() == "" || req.GetPlayerName() == "" || req.GetRequestId() == "" || len(req.RequestId) > 128 {
		return nil, status.Error(codes.InvalidArgument, "require session, player and request ID (1-128 bytes)")
	}
	switch req.Mode {
	case pb.MovementMode_MOVEMENT_MODE_MOVE, pb.MovementMode_MOVEMENT_MODE_IMPULSE:
		if req.Destination == nil {
			return nil, status.Error(codes.InvalidArgument, "destination required")
		}
	case pb.MovementMode_MOVEMENT_MODE_GATE:
		if req.Destination != nil || req.Relative {
			return nil, status.Error(codes.InvalidArgument, "GATE takes no destination")
		}
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid movement mode")
	}
	gs, ok := s.registry.get(req.SessionId)
	if !ok {
		return nil, status.Error(codes.NotFound, "session not found")
	}
	gs.mu.Lock()
	o, err := gs.submit(req)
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
		return proto.Clone(o.result).(*pb.MoveShipResponse), nil
	}
}

func (gs *GameSession) submit(req *pb.MoveShipRequest) (*order, error) {
	name := req.PlayerName
	h := gs.receipts[name]
	if h != nil {
		if prev := h.byID[req.RequestId]; prev != nil {
			if !proto.Equal(prev.req, req) {
				return nil, status.Error(codes.AlreadyExists, "request ID reused with different command")
			}
			return prev, nil
		}
	}
	s := gs.ships[name]
	if gs.State != SessionStateActive || gs.clock.stopped || s == nil {
		return nil, refuse(pb.MovementFailure_NOT_ACTIVE, 0)
	}
	if len(s.queue) >= queueLimit {
		return nil, status.Error(codes.ResourceExhausted, "movement queue full")
	}
	if h == nil {
		h = &movementHistory{byID: make(map[string]*order)}
		gs.receipts[name] = h
	}
	o := &order{req: proto.Clone(req).(*pb.MoveShipRequest), done: make(chan struct{})}
	gs.players[name].lastActivity = int64(gs.CurrentStardate)
	h.byID[req.RequestId] = o
	s.queue = append(s.queue, o)
	if len(s.queue) == 1 {
		gs.startNext(s)
	}
	return o, nil
}

func (gs *GameSession) finish(s *ship, result *pb.MoveShipResponse, err error) {
	o := s.queue[0]
	s.queue[0] = nil
	s.queue = s.queue[1:]
	if o.quitPlayer != "" {
		if err != nil {
			o.err = status.Error(codes.Aborted, "quit cancelled")
		}
		close(o.done)
		return
	}
	if o.statusPlayer != "" {
		if err != nil {
			o.err = shipError(pb.ShipStatusFailure_CANCELLED)
		}
		close(o.done)
		return
	}
	if o.intel != nil {
		if err != nil {
			o.err = intelligenceError(pb.TeamIntelligenceFailure_CANCELLED)
		}
		close(o.done)
		return
	}
	if o.scan != nil {
		if err != nil {
			o.err = scanError(pb.ScanFailure_CANCELLED)
		}
		close(o.done)
		return
	}
	name, id := o.req.GetPlayerName(), o.req.GetRequestId()
	if o.weapon != nil {
		name, id = o.weapon.player, o.weapon.id
		if err != nil && o.err == nil {
			o.err = weaponError(pb.WeaponOrderFailure_CANCELLED)
		}
	} else if o.dock != nil {
		name, id = o.dock.PlayerName, o.dock.RequestId
		if err != nil && o.err == nil {
			o.err = dockError(pb.DockFailure_CANCELLED)
		}
	} else if o.phaser != nil {
		name, id = o.phaser.PlayerName, o.phaser.RequestId
		if err != nil && o.err == nil {
			o.err = phaserError(pb.PhaserFailure_CANCELLED)
		}
	} else if o.transfer != nil {
		name, id = o.transfer.PlayerName, o.transfer.RequestId
		if err != nil && o.err == nil {
			o.err = transferError(pb.TransferEnergyFailure_CANCELLED)
		}
	} else {
		o.result, o.err = result, err
	}
	h := gs.receipts[name]
	h.completed = append(h.completed, id)
	if len(h.completed) > retryWindow {
		delete(h.byID, h.completed[0])
		h.completed = h.completed[1:]
	}
	close(o.done)
}

func (gs *GameSession) cancelMovement(name string) {
	if s := gs.ships[name]; s != nil {
		for len(s.queue) > 0 {
			gs.finish(s, nil, refuse(pb.MovementFailure_CANCELLED, 0))
		}
		s.transit = pb.MovementMode_MOVEMENT_MODE_UNSPECIFIED
	}
	for p, owner := range gs.reserved {
		if owner == name {
			delete(gs.reserved, p)
		}
	}
}

// Gameplay validation and relative coordinate resolution happen only at
// the head of the queue. An invalid move consumes no simulation time.
func (gs *GameSession) startNext(s *ship) {
	for !s.waitingForTow() && len(s.queue) > 0 {
		o := s.queue[0]
		if o.quitPlayer != "" {
			gs.executeQuit(s, o)
			continue
		}
		if o.statusPlayer != "" {
			o.report = gs.shipReport(o.statusPlayer, s)
			gs.finish(s, nil, nil)
			continue
		}
		if o.intel != nil {
			o.intelligence = gs.teamIntelligence(s, o.intel)
			gs.finish(s, nil, nil)
			continue
		}
		if o.scan != nil {
			o.view, o.err = gs.snapshot(s, o.scan)
			gs.finish(s, nil, nil)
			continue
		}
		if o.dock != nil {
			o.supply, o.err = gs.resupply(s, o.dock)
			gs.finish(s, nil, nil)
			continue
		}
		if o.transfer != nil {
			o.delivered, o.err = gs.executeTransfer(s, o.transfer)
			gs.finish(s, nil, nil)
			continue
		}
		if o.phaser != nil {
			if gs.processPhaser(s, o) {
				return
			}
			continue
		}
		if o.weapon != nil {
			if gs.startWeapon(s, o) {
				return
			}
			continue
		}
		dest, duration, err := gs.engage(s, o.req)
		if duration == 0 {
			gs.finish(s, nil, err)
			continue
		}
		if err == nil {
			gs.releaseDocking(s)
			s.transit = o.req.Mode
			if link := s.tow; link != nil {
				follower, _ := link.other(s)
				link.leader = s
				follower.transit = s.transit
				gs.releaseDocking(follower)
			}
		}
		due := int64(gs.CurrentStardate) + int64(duration)
		if scheduleErr := gs.schedule(due, func() {
			if len(s.queue) == 0 || s.queue[0] != o {
				return
			}
			if err != nil {
				gs.finish(s, nil, err)
			} else {
				gs.arrive(s, o.req.PlayerName, dest)
			}
			gs.startNext(s)
		}); scheduleErr != nil {
			gs.releaseTow(s)
			gs.cancelMovement(o.req.PlayerName)
		}
		return
	}
}

func (gs *GameSession) arrive(s *ship, name string, dest point) {
	if link := s.tow; link != nil && link.leader == s {
		gs.arriveTow(s, name, dest, link)
		return
	}
	if s.transit == pb.MovementMode_MOVEMENT_MODE_GATE {
		delete(gs.reserved, dest)
		s.pos = dest
	} else {
		s.pos = gs.trace(s, dest)
	}
	s.transit = pb.MovementMode_MOVEMENT_MODE_UNSPECIFIED
	dead := gs.arrivalDestroyed(s)
	result := &pb.MoveShipResponse{Position: s.pos.proto(), CompletedTick: int64(gs.CurrentStardate), Obstructed: !dead && s.pos != dest, Destroyed: dead}
	if !dead {
		result.ShipEnergy = int64(s.energy)
	}
	gs.finish(s, result, nil)
	if dead {
		_ = gs.KillPlayer(name)
	}
}

func (gs *GameSession) executeQuit(s *ship, o *order) {
	if int64(gs.CurrentStardate) < s.redUntil {
		st := status.New(codes.FailedPrecondition, "ship is under red alert")
		if detail, err := st.WithDetails(&pb.QuitFailure{Reason: pb.QuitFailure_RED_ALERT}); err == nil {
			st = detail
		}
		o.err = st.Err()
		gs.finish(s, nil, nil)
		return
	}
	name := o.quitPlayer
	gs.finish(s, nil, nil)
	gs.RemovePlayer(name)
	departure := gs.departures[name]
	departure.rejoinAt = int64(gs.CurrentStardate) + int64(gs.Config.RespawnWaitTicks)
	gs.departures[name] = departure
}
