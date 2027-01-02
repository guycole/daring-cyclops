package session

import (
	"context"
	"strings"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const radioBuffer = 32
const maxRadioBytes = 4096

type radioReceiver struct {
	context context.Context
	stopped chan struct{}
	events  chan *pb.RadioEvent
}

func (svc *Service) WatchRadio(r *pb.WatchRadioRequest, stream grpc.ServerStreamingServer[pb.RadioEvent]) error {
	if r.GetSessionId() == "" || r.GetPlayerName() == "" {
		return status.Error(codes.InvalidArgument, "require session and player")
	}
	gs, ok := svc.registry.get(r.SessionId)
	if !ok {
		return status.Error(codes.NotFound, "session not found")
	}
	gs.mu.Lock()
	s := gs.ships[r.PlayerName]
	if gs.State != SessionStateActive || gs.clock.stopped || s == nil {
		gs.mu.Unlock()
		return status.Error(codes.FailedPrecondition, "active ship required")
	}
	receiver, err := gs.openRadio(s, stream.Context())
	tick := int64(gs.CurrentStardate)
	gs.mu.Unlock()
	if err != nil {
		return err
	}
	defer func() {
		gs.mu.Lock()
		if gs.radioReceivers[s] == receiver {
			gs.closeRadio(s)
		}
		gs.mu.Unlock()
	}()
	if err := stream.Send(&pb.RadioEvent{Kind: pb.RadioEvent_READY, Tick: tick}); err != nil {
		return err
	}
	for {
		select {
		case <-stream.Context().Done():
			return stream.Context().Err()
		case <-receiver.stopped:
			return nil
		case event := <-receiver.events:
			select {
			case <-receiver.stopped:
				return nil
			case <-stream.Context().Done():
				return stream.Context().Err()
			default:
			}
			if err := stream.Send(event); err != nil {
				return err
			}
		}
	}
}

func (gs *GameSession) openRadio(s *ship, ctx context.Context) (*radioReceiver, error) {
	if previous := gs.radioReceivers[s]; previous != nil {
		if previous.context.Err() == nil {
			return nil, status.Error(codes.AlreadyExists, "radio already has a listener")
		}
		gs.closeRadio(s)
	}
	if gs.radioReceivers == nil {
		gs.radioReceivers = make(map[*ship]*radioReceiver)
	}
	receiver := &radioReceiver{context: ctx, stopped: make(chan struct{}), events: make(chan *pb.RadioEvent, radioBuffer)}
	gs.radioReceivers[s] = receiver
	return receiver, nil
}

func (gs *GameSession) closeRadio(s *ship) {
	if receiver := gs.radioReceivers[s]; receiver != nil {
		delete(gs.radioReceivers, s)
		close(receiver.stopped)
	}
}

func (svc *Service) RadioCommand(ctx context.Context, r *pb.RadioRequest) (*pb.RadioResponse, error) {
	switch r.GetAction() {
	case pb.RadioRequest_ON, pb.RadioRequest_OFF, pb.RadioRequest_DISTRESS:
		if len(r.Recipients) != 0 || r.Message != "" {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	case pb.RadioRequest_GAG, pb.RadioRequest_UNGAG:
		if len(r.Recipients) != 1 || r.Message != "" {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	case pb.RadioRequest_TELL:
		if len(r.Recipients) == 0 || len(r.Recipients) > 64 || strings.TrimSpace(r.Message) == "" || len(r.Message) > maxRadioBytes {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	default:
		return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
	}
	for _, name := range r.Recipients {
		if len(name) > 128 {
			return nil, weaponError(pb.WeaponOrderFailure_INVALID_REQUEST)
		}
	}
	result, err := svc.weaponCommand(ctx, r.SessionId, r.PlayerName, r.RequestId, r)
	if err != nil {
		return nil, err
	}
	return result.(*pb.RadioResponse), nil
}

// Resolve names against the complete registry, so the validity or ambiguity
// of an address never depends on who's currently playing or visible.
func (gs *GameSession) radioShipName(raw string) (string, bool) {
	prefix := strings.ToUpper(strings.TrimSpace(raw))
	if prefix == "" {
		return "", false
	}
	if prefix == strings.ToUpper(acheronName) {
		return acheronName, true
	}
	var match string
	count := 0
	for _, slots := range []*[shipsPerSide]ShipSlot{&gs.FederationSlots, &gs.EmpireSlots} {
		for _, slot := range slots {
			name := strings.ToUpper(slot.ShipName)
			if name == prefix {
				return slot.ShipName, true
			}
			if strings.HasPrefix(name, prefix) {
				match = slot.ShipName
				count++
			}
		}
	}
	return match, count == 1
}

type radioAddresses struct {
	names   map[string]bool
	sides   [3]bool
	acheron bool
}

func (gs *GameSession) resolveRadioAddresses(names []string, side Side) (radioAddresses, error) {
	addresses := radioAddresses{names: make(map[string]bool)}
	for _, name := range names {
		switch strings.ToUpper(strings.TrimSpace(name)) {
		case "ALL":
			addresses.sides[SideFederation], addresses.sides[SideEmpire] = true, true
		case "FRIENDLY":
			addresses.sides[side] = true
		case "ENEMY":
			addresses.sides[SideFederation+SideEmpire-side] = true
		case "FEDERATION":
			addresses.sides[SideFederation] = true
		case "EMPIRE":
			addresses.sides[SideEmpire] = true
		default:
			ship, ok := gs.radioShipName(name)
			if !ok {
				return addresses, status.Error(codes.InvalidArgument, "unknown or ambiguous radio address")
			}
			if ship == acheronName {
				addresses.acheron = true
			} else {
				addresses.names[ship] = true
			}
		}
	}
	return addresses, nil
}

func (gs *GameSession) executeRadio(s *ship, r *pb.RadioRequest) (*pb.RadioResponse, error) {
	info := gs.players[r.PlayerName]
	result := &pb.RadioResponse{CompletedTick: int64(gs.CurrentStardate), Result: pb.RadioResponse_SETTINGS_UPDATED, RadioEnabled: s.radioEnabled}
	switch r.Action {
	case pb.RadioRequest_ON, pb.RadioRequest_OFF:
		s.radioEnabled = r.Action == pb.RadioRequest_ON
		result.RadioEnabled = s.radioEnabled
		return result, nil
	case pb.RadioRequest_GAG, pb.RadioRequest_UNGAG:
		sender, ok := gs.radioShipName(r.Recipients[0])
		if !ok {
			return nil, status.Error(codes.InvalidArgument, "unknown or ambiguous radio address")
		}
		if r.Action == pb.RadioRequest_UNGAG {
			delete(info.gagged, sender)
		} else {
			if info.gagged == nil {
				info.gagged = make(map[string]bool)
			}
			info.gagged[sender] = true
		}
		return result, nil
	}
	distress := r.Action == pb.RadioRequest_DISTRESS
	var addresses radioAddresses
	if distress {
		addresses.sides[info.side] = true
	} else {
		var err error
		addresses, err = gs.resolveRadioAddresses(r.Recipients, info.side)
		if err != nil {
			return nil, err
		}
	}
	absentAcheron := addresses.acheron && gs.acheron == nil
	if absentAcheron && len(addresses.names) == 0 && !addresses.sides[SideFederation] && !addresses.sides[SideEmpire] {
		result.Result = pb.RadioResponse_ACHERON_UNAVAILABLE
		return result, nil
	}
	if !gs.deviceCheck(s, pb.SubsystemReport_SUBSPACE_RADIO) {
		result.Result = pb.RadioResponse_TRANSMISSION_FAILED
		return result, nil
	}
	result.Result = pb.RadioResponse_TRANSMITTED
	if absentAcheron {
		result.Result = pb.RadioResponse_ACHERON_UNAVAILABLE
	}
	name := gs.slots(info.side)[info.shipSlotIndex].ShipName
	event := &pb.RadioEvent{Kind: pb.RadioEvent_MESSAGE, SenderShipName: name, Message: r.Message}
	if distress {
		event.Kind = pb.RadioEvent_DISTRESS
		event.Distress = gs.distressReport(s)
	}
	gs.stampRadioEvent(event)
	for _, slots := range []*[shipsPerSide]ShipSlot{&gs.FederationSlots, &gs.EmpireSlots} {
		for _, slot := range slots {
			if slot.PlayerState != PlayerStateActive || slot.PlayerName == r.PlayerName || (!addresses.sides[slot.Side] && !addresses.names[slot.ShipName]) {
				continue
			}
			target := gs.ships[slot.PlayerName]
			if target == nil {
				continue
			}
			if distress {
				if s.cloaked || !s.inNormalSpace() || gs.Galaxy[s.pos.x][s.pos.y].Void && !target.device {
					continue
				}
			} else if gs.players[slot.PlayerName].gagged[name] {
				continue
			}
			gs.deliverRadio(target, event)
		}
	}
	if addresses.acheron && gs.acheron != nil && gs.deviceCheck(gs.acheron, pb.SubsystemReport_SUBSPACE_RADIO) {
		if !info.gagged[acheronName] {
			reply := &pb.RadioEvent{Kind: pb.RadioEvent_MESSAGE, SenderShipName: acheronName, Message: "Your transmission was received."}
			gs.stampRadioEvent(reply)
			gs.deliverRadio(s, reply)
		}
		gs.relocateAcheron(s.pos)
	}
	return result, nil
}

func (gs *GameSession) stampRadioEvent(event *pb.RadioEvent) {
	gs.lastRadioID++
	event.Id = gs.lastRadioID
	event.Tick = int64(gs.CurrentStardate)
}

func (gs *GameSession) deliverRadio(s *ship, event *pb.RadioEvent) {
	receiver := gs.radioReceivers[s]
	if receiver == nil || receiver.context.Err() != nil || !s.radioEnabled || !gs.deviceCheck(s, pb.SubsystemReport_SUBSPACE_RADIO) {
		return
	}
	select {
	case receiver.events <- event:
	default: // A slow or disconnected listener never stalls the simulation.
	}
}

func (gs *GameSession) distressReport(s *ship) *pb.DistressReport {
	caps := gs.shipCapacity(s)
	condition := pb.SubsystemReport_OPERATIONAL
	damage := s.damage[pb.SubsystemReport_WARP_ENGINES]
	if damage >= gs.rules.Subsystems.Critical {
		condition = pb.SubsystemReport_INOPERATIVE
	} else if damage > 0 {
		condition = pb.SubsystemReport_DEGRADED
	}
	report := &pb.DistressReport{Position: s.pos.proto(), Energy: store(s.energy, caps.ShipCapacity),
		HullDamage: int64(s.hullDamage), HullCapacity: int64(caps.HullCapacity), ShieldFraction: float64(s.shieldEnergy) / float64(caps.ShieldCapacity),
		ShieldsRaised: s.shields, WarpCondition: condition,
	}
	if s.onEmergencyAir(gs.rules.Subsystems.Critical) {
		report.LifeSupportTicks = new(int64(s.lifeTicks))
	}
	return report
}
