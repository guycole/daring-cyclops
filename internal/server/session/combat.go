package session

import (
	"context"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const combatHistoryLimit = 128

type combatRecord struct {
	id     uint64
	events map[*playerInfo]*pb.CombatEvent
}

func (gs *GameSession) participant(name string, s *ship) *pb.CombatParticipant {
	if s.isAcheron() {
		return &pb.CombatParticipant{ShipName: acheronName, Position: s.pos.proto()}
	}
	info := gs.players[name]
	return &pb.CombatParticipant{ShipName: gs.slots(info.side)[info.shipSlotIndex].ShipName, Position: s.pos.proto()}
}

func (gs *GameSession) publishPhaser(attackerName, targetName string, attacker, target *ship, hull, shield int64, destroyed bool) *pb.CombatEvent {
	event := &pb.CombatEvent{Weapon: pb.CombatEvent_PHASER, Hit: true, Outcome: pb.CombatEvent_IMPACT, Attacker: gs.participant(attackerName, attacker), Target: gs.participant(targetName, target)}
	gs.addHitDetails(event, target, hull, shield, destroyed)
	views := gs.publishCombat(event, attacker, target, nil)
	if attacker.isAcheron() {
		return nil
	}
	return views[gs.players[attackerName]]
}

func (gs *GameSession) addHitDetails(event *pb.CombatEvent, target *ship, hull, shield int64, destroyed bool) {
	capacity := gs.shipCapacity(target).ShieldCapacity
	event.HullDamage = new(hull)
	event.ShieldEnergyLost = new(shield)
	event.TargetDestroyed = new(destroyed)
	event.ShieldFractionRemaining = new(float64(target.shieldEnergy) / float64(capacity))
}

func (gs *GameSession) publishCombat(event *pb.CombatEvent, attacker, target *ship, only *playerInfo) map[*playerInfo]*pb.CombatEvent {
	gs.lastCombatID++
	event.Id = gs.lastCombatID
	event.Tick = int64(gs.CurrentStardate)
	record := combatRecord{id: event.Id, events: make(map[*playerInfo]*pb.CombatEvent, len(gs.players))}
	for name, info := range gs.players {
		if only != nil && only != info {
			continue
		}
		viewer := gs.ships[name]
		if event.Outcome == pb.CombatEvent_ACHERON_ACTIVITY {
			npc := gs.acheron
			if viewer == nil || npc == nil || viewer.pos.distance(npc.pos) > gs.rules.Acheron.WarningRadius ||
				gs.Galaxy[npc.pos.x][npc.pos.y].Void && !viewer.device {
				continue
			}
		}
		if event.Outcome == pb.CombatEvent_GATE_DISABLED || event.Outcome == pb.CombatEvent_GATE_RESTORED {
			p := event.GetImpact()
			tile := gs.Galaxy[p.X][p.Y]
			if tile.Void && (!tile.Discovered || viewer == nil || !viewer.device) {
				continue
			}
		}
		visiblePosition := func(p *pb.Position) bool {
			if p == nil {
				return true
			}
			return !gs.Galaxy[p.X][p.Y].Void || viewer != nil && viewer.device
		}
		visible := func(participant *pb.CombatParticipant, s *ship) bool {
			return (s == nil || viewer == s || !s.cloaked) && visiblePosition(participant.GetPosition())
		}
		attackerVisible, targetVisible := visible(event.Attacker, attacker), visible(event.Target, target)
		impactVisible := targetVisible && visiblePosition(event.Impact)
		view := event
		installationVisible := visiblePosition(event.Installation.GetPosition())
		if !attackerVisible || !targetVisible || !impactVisible || !installationVisible {
			view = proto.Clone(event).(*pb.CombatEvent)
			if !installationVisible {
				view.Installation = nil
			}
			if !attackerVisible {
				view.Attacker = nil
			}
			if !impactVisible {
				view.Impact = nil
			}
			if !targetVisible || !impactVisible {
				view.Target = nil
				view.HullDamage = nil
				view.ShieldEnergyLost = nil
				view.ShieldFractionRemaining = nil
				view.TargetDestroyed = nil
			}
		}
		record.events[info] = view
	}
	if len(gs.combat) == combatHistoryLimit {
		copy(gs.combat, gs.combat[1:])
		gs.combat[len(gs.combat)-1] = record
	} else {
		gs.combat = append(gs.combat, record)
	}
	return record.events
}

func (svc *Service) ListCombatEvents(_ context.Context, r *pb.ListCombatEventsRequest) (*pb.ListCombatEventsResponse, error) {
	if r.GetSessionId() == "" || r.GetPlayerName() == "" {
		return nil, status.Error(codes.InvalidArgument, "require session and player")
	}
	gs, ok := svc.registry.get(r.SessionId)
	if !ok {
		return nil, status.Error(codes.NotFound, "session not found")
	}
	gs.mu.Lock()
	defer gs.mu.Unlock()
	info := gs.players[r.PlayerName]
	if info == nil {
		return nil, status.Error(codes.PermissionDenied, "session membership required")
	}
	return gs.combatEvents(info, r.AfterId), nil
}

func (gs *GameSession) combatEvents(info *playerInfo, after uint64) *pb.ListCombatEventsResponse {
	response := &pb.ListCombatEventsResponse{LatestId: gs.lastCombatID}
	var latestShutdown uint64
	if !gs.shutdownDeadline.IsZero() {
		response.ShutdownSeconds = new(secondsUntil(gs.shutdownDeadline))
		for i := len(gs.combat) - 1; i >= 0; i-- {
			event := gs.combat[i].events[info]
			if event.GetOutcome() == pb.CombatEvent_SERVER_SHUTDOWN {
				latestShutdown = gs.combat[i].id
				break
			}
		}
	}
	if len(gs.combat) > 0 {
		response.HistoryTruncated = after < gs.combat[0].id-1
	}
	for _, record := range gs.combat {
		if event := record.events[info]; record.id > after && event != nil {
			if event.Outcome == pb.CombatEvent_SERVER_SHUTDOWN {
				if event.Id != latestShutdown {
					continue
				}
				current := response.GetShutdownSeconds()
				if current != event.GetShutdownSeconds() {
					continue
				}
			}
			response.Events = append(response.Events, proto.Clone(event).(*pb.CombatEvent))
		}
	}
	return response
}
