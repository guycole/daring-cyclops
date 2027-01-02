package session

import (
	"context"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func intelligenceError(reason pb.TeamIntelligenceFailure_Reason) error {
	code := codes.FailedPrecondition
	switch reason {
	case pb.TeamIntelligenceFailure_INVALID_REQUEST:
		code = codes.InvalidArgument
	case pb.TeamIntelligenceFailure_QUEUE_FULL:
		code = codes.ResourceExhausted
	case pb.TeamIntelligenceFailure_CANCELLED:
		code = codes.Aborted
	}
	st := status.New(code, reason.String())
	if detail, err := st.WithDetails(&pb.TeamIntelligenceFailure{Reason: reason}); err == nil {
		return detail.Err()
	}
	return st.Err()
}

func (svc *Service) GetTeamIntelligence(ctx context.Context, r *pb.TeamIntelligenceRequest) (*pb.TeamIntelligenceResponse, error) {
	if !validIntelligenceRequest(r) {
		return nil, intelligenceError(pb.TeamIntelligenceFailure_INVALID_REQUEST)
	}
	gs, ok := svc.registry.get(r.SessionId)
	if !ok {
		return nil, status.Error(codes.NotFound, "session not found")
	}
	gs.mu.Lock()
	o, err := gs.submitIntelligence(r)
	gs.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, status.FromContextError(ctx.Err()).Err()
	case <-o.done:
		return o.intelligence, o.err
	}
}

func validIntelligenceRequest(r *pb.TeamIntelligenceRequest) bool {
	if r.GetSessionId() == "" || r.GetPlayerName() == "" || len(r.Sections) > 4 || r.MaxDistance != nil && *r.MaxDistance < 0 {
		return false
	}
	if r.InstallationSide != nil && (*r.InstallationSide < pb.Side_SIDE_UNSPECIFIED || *r.InstallationSide > pb.Side_SIDE_EMPIRE) {
		return false
	}
	if p := r.InstallationPosition; p != nil && !(point{int(p.X), int(p.Y)}).valid() {
		return false
	}
	for _, section := range r.Sections {
		if section < pb.TeamIntelligenceRequest_PLANETS || section > pb.TeamIntelligenceRequest_SUMMARY {
			return false
		}
	}
	return true
}

func (gs *GameSession) submitIntelligence(r *pb.TeamIntelligenceRequest) (*order, error) {
	s := gs.ships[r.PlayerName]
	if gs.State != SessionStateActive || gs.clock.stopped || s == nil {
		return nil, intelligenceError(pb.TeamIntelligenceFailure_NOT_ACTIVE)
	}
	if len(s.queue) >= queueLimit {
		return nil, intelligenceError(pb.TeamIntelligenceFailure_QUEUE_FULL)
	}
	o := &order{intel: proto.Clone(r).(*pb.TeamIntelligenceRequest), done: make(chan struct{})}
	gs.players[r.PlayerName].lastActivity = int64(gs.CurrentStardate)
	s.queue = append(s.queue, o)
	if len(s.queue) == 1 {
		gs.startNext(s)
	}
	return o, nil
}

func (gs *GameSession) teamIntelligence(viewer *ship, r *pb.TeamIntelligenceRequest) *pb.TeamIntelligenceResponse {
	var sections [5]bool
	if len(r.Sections) == 0 {
		sections[pb.TeamIntelligenceRequest_PLANETS] = true
		sections[pb.TeamIntelligenceRequest_STARBASES] = true
		sections[pb.TeamIntelligenceRequest_FRIENDLY_SHIPS] = true
	}
	for _, section := range r.Sections {
		sections[section] = true
	}
	side := gs.players[r.PlayerName].side
	result := &pb.TeamIntelligenceResponse{Tick: int64(gs.CurrentStardate), ViewerSide: pb.Side(side)}
	var counts [3]*pb.TeamIntelligenceResponse_Counts
	if sections[pb.TeamIntelligenceRequest_SUMMARY] {
		for i := range counts {
			counts[i] = &pb.TeamIntelligenceResponse_Counts{Side: pb.Side(i)}
		}
		result.Summary = &pb.TeamIntelligenceResponse_Summary{Federation: counts[SideFederation], Empire: counts[SideEmpire], Neutral: counts[SideUnspecified]}
	}
	if result.Summary != nil || sections[pb.TeamIntelligenceRequest_PLANETS] || sections[pb.TeamIntelligenceRequest_STARBASES] {
		for x := range gs.Galaxy {
			for y, tile := range gs.Galaxy[x] {
				if tile.Void && !viewer.device {
					continue
				}
				var kind pb.TeamInstallation_Kind
				var allegianceSide pb.Side
				var wanted bool
				switch tile.Object {
				case galaxy.Planet:
					kind, wanted = pb.TeamInstallation_PLANET, sections[pb.TeamIntelligenceRequest_PLANETS]
					allegianceSide = allegiance(tile.Owner)
					if result.Summary != nil {
						counts[allegianceSide].Planets++
					}
				case galaxy.FederationBase, galaxy.EmpireBase:
					kind, wanted = pb.TeamInstallation_STARBASE, sections[pb.TeamIntelligenceRequest_STARBASES]
					allegianceSide = allegiance(tile.Object)
					if result.Summary != nil {
						counts[allegianceSide].Starbases++
					}
				default:
					continue
				}
				p := point{x, y}
				if !wanted || !gs.known[side][p] || r.InstallationSide != nil && *r.InstallationSide != allegianceSide ||
					r.InstallationPosition != nil && p != (point{int(r.InstallationPosition.X), int(r.InstallationPosition.Y)}) ||
					r.MaxDistance != nil && viewer.pos.distance(p) > int(*r.MaxDistance) {
					continue
				}
				installation := &pb.TeamInstallation{Position: p.proto(), Kind: kind, Side: allegianceSide}
				if kind == pb.TeamInstallation_PLANET {
					installation.Builds = new(int32(tile.Builds))
				}
				result.Installations = append(result.Installations, installation)
			}
		}
	}
	if result.Summary != nil || sections[pb.TeamIntelligenceRequest_FRIENDLY_SHIPS] {
		gs.addFleetIntelligence(result, viewer, side, r, sections[pb.TeamIntelligenceRequest_FRIENDLY_SHIPS], counts)
	}
	return result
}

func (gs *GameSession) addFleetIntelligence(result *pb.TeamIntelligenceResponse, viewer *ship, side Side, r *pb.TeamIntelligenceRequest, list bool, counts [3]*pb.TeamIntelligenceResponse_Counts) {
	sensors := deviceRange(gs.rules.Sensors.Maximum, viewer.damage[pb.SubsystemReport_SENSORS], gs.rules.Subsystems.Critical)
	var closest *pb.FriendlyShipReport
	closestDistance := galaxy.Size
	for _, slots := range []*[shipsPerSide]ShipSlot{&gs.FederationSlots, &gs.EmpireSlots} {
		for _, slot := range slots {
			if slot.PlayerState != PlayerStateActive {
				continue
			}
			target := gs.ships[slot.PlayerName]
			if target == nil || target != viewer && target.cloaked || gs.Galaxy[target.pos.x][target.pos.y].Void && !viewer.device {
				continue
			}
			if result.Summary != nil {
				counts[slot.Side].Ships++
			}
			if !list || slot.Side != side || target == viewer || !target.inNormalSpace() {
				continue
			}
			distance := viewer.pos.distance(target.pos)
			report := &pb.FriendlyShipReport{ShipName: slot.ShipName}
			switch {
			case distance <= sensors && sensors > 0:
				report.Source = pb.FriendlyShipReport_LOCAL_SENSORS
			case gs.receiveShipReport(target, viewer):
				report.Source = pb.FriendlyShipReport_RADIO
			}
			if report.Source != pb.FriendlyShipReport_UNAVAILABLE {
				report.Position = target.pos.proto()
				report.ShieldFraction = new(float64(target.shieldEnergy) / float64(gs.shipCapacity(target).ShieldCapacity))
			}
			if r.MaxDistance != nil && (report.Position == nil || distance > int(*r.MaxDistance)) {
				continue
			}
			if r.ClosestShip {
				if report.Position != nil && distance < closestDistance {
					closest, closestDistance = report, distance
				}
			} else {
				result.FriendlyShips = append(result.FriendlyShips, report)
			}
		}
	}
	if closest != nil {
		result.FriendlyShips = append(result.FriendlyShips, closest)
	}
}

func (gs *GameSession) receiveShipReport(sender, receiver *ship) bool {
	device := pb.SubsystemReport_SUBSPACE_RADIO
	critical := gs.rules.Subsystems.Critical
	if !sender.radioEnabled || !receiver.radioEnabled || sender.damage[device] >= critical || receiver.damage[device] >= critical {
		return false
	}
	return gs.deviceCheck(sender, device) && gs.deviceCheck(receiver, device)
}
