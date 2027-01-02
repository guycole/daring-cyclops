package session

import (
	"context"
	"github.com/guycole/daring-cyclops/internal/server/records"
	"log"
	"sort"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type combatSource struct {
	player  string
	side    Side
	percent int64
	npc     bool
}

type scoreTotal struct{ damage, destruction, objectives int64 }

func (s scoreTotal) proto() *pb.GetCombatScoresResponse_Total {
	return &pb.GetCombatScoresResponse_Total{DamageTenths: s.damage, DestructionTenths: s.destruction, ObjectivesTenths: s.objectives, TotalTenths: s.damage + s.destruction + s.objectives}
}

type combatScore struct {
	scoreTotal
	side      Side
	rank      pb.GetCombatScoresResponse_Rank
	remainder int64
	automated bool
	stats     records.Stats
}

func (gs *GameSession) sourceAtLaunch(name string) combatSource {
	percent := int64(gs.rules.Scoring.Cadet)
	if gs.playerRank(name) > pb.GetCombatScoresResponse_CADET {
		percent = 100
	}
	return combatSource{player: name, side: gs.players[name].side, percent: percent}
}

func (gs *GameSession) ensureScore(name string, side Side) *combatScore {
	if gs.scores == nil {
		gs.scores = make(map[string]*combatScore)
	}
	if gs.scores[name] == nil {
		gs.scores[name] = &combatScore{side: side, rank: pb.GetCombatScoresResponse_CADET}
	}
	return gs.scores[name]
}

func (gs *GameSession) creditCombat(source combatSource, damage, destruction int64) {
	gs.creditScore(source, damage, destruction, 0)
}

func (gs *GameSession) creditScore(source combatSource, damage, destruction, objectives int64) int64 {
	if source.npc {
		gs.npc.score.damage += damage
		gs.npc.score.destruction += destruction
		return 0
	}
	if source.player == "" || damage == 0 && destruction == 0 && objectives == 0 {
		return 0
	}
	score := gs.ensureScore(source.player, source.side)
	adjust := func(remainder *int64) {
		adjustOne := func(points int64) int64 {
			if points <= 0 {
				return points
			}
			scaled := points*source.percent + *remainder
			*remainder = scaled % 100
			return scaled / 100
		}
		damage, destruction, objectives = adjustOne(damage), adjustOne(destruction), adjustOne(objectives)
	}
	if gs.records != nil {
		profile, err := gs.records.Update(source.player, func(p *records.Profile) {
			adjust(&p.Remainder)
			p.Tenths += damage + destruction + objectives
			p.Rank = max(p.Rank, int32(gs.earnedRank(p.Tenths)))
		})
		if err != nil {
			log.Printf("session %s: save points for %q: %v", gs.ID, source.player, err)
		}
		score.rank = pb.GetCombatScoresResponse_Rank(profile.Rank)
	} else {
		adjust(&score.remainder)
	}
	score.damage += damage
	score.destruction += destruction
	score.objectives += objectives
	gs.teamScores[source.side].damage += damage
	gs.teamScores[source.side].destruction += destruction
	gs.teamScores[source.side].objectives += objectives
	if gs.records == nil {
		score.rank = max(score.rank, gs.earnedRank(score.damage+score.destruction+score.objectives))
	}

	return objectives
}

func (gs *GameSession) scoreShipHit(source combatSource, target string, victim *ship, hull, subsystem int64, killed bool) {
	if (!source.npc && source.player == "") || (victim.isAcheron() && source.npc) || (!victim.isAcheron() && !source.npc && source.player == target) {
		return
	}
	damage, destruction := gs.rules.Scoring.Damage.EnemyShip, gs.rules.Scoring.Destruction.EnemyShip
	if victim.isAcheron() {
		damage, destruction = gs.rules.Scoring.Damage.Acheron, gs.rules.Scoring.Destruction.Acheron
	} else if !source.npc && gs.players[target].side == source.side {
		damage, destruction = gs.rules.Scoring.Damage.FriendlyShip, gs.rules.Scoring.Destruction.FriendlyShip
	}
	if !killed {
		destruction = 0
	}
	gs.creditCombat(source, int64(damage)*(hull+subsystem), 10*int64(destruction))
	if killed && !source.npc {
		stats := &gs.ensureScore(source.player, source.side).stats
		switch {
		case victim.isAcheron():
			stats.Acherons++
		case gs.players[target].side == source.side:
			stats.FriendlyShips++
		default:
			stats.EnemyShips++
		}
	}
}

func (gs *GameSession) scoreBaseHit(source combatSource, side Side, damage int64, killed bool) {
	rate, destruction := gs.rules.Scoring.Damage.EnemyBase, gs.rules.Scoring.Destruction.EnemyBase
	if source.side == side {
		rate, destruction = gs.rules.Scoring.Damage.FriendlyBase, gs.rules.Scoring.Destruction.FriendlyBase
	}
	if !killed {
		destruction = 0
	}
	gs.creditCombat(source, int64(rate)*damage, 10*int64(destruction))
	if killed && source.player != "" {
		gs.ensureScore(source.player, source.side).stats.Starbases++
	}
}

func (svc *Service) GetCombatScores(_ context.Context, r *pb.GetCombatScoresRequest) (*pb.GetCombatScoresResponse, error) {
	if r.GetSessionId() == "" {
		return nil, status.Error(codes.InvalidArgument, "session ID required")
	}
	gs, ok := svc.registry.get(r.SessionId)
	if !ok {
		return nil, status.Error(codes.NotFound, "session not found")
	}
	gs.mu.Lock()
	defer gs.mu.Unlock()
	return gs.combatScores(), nil
}

func (gs *GameSession) combatScores() *pb.GetCombatScoresResponse {
	out := &pb.GetCombatScoresResponse{Federation: gs.teamScores[SideFederation].proto(), Empire: gs.teamScores[SideEmpire].proto(), Acheron: gs.npc.score.proto()}
	names := make([]string, 0, len(gs.scores))
	for name := range gs.scores {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		score := gs.scores[name]
		out.Players = append(out.Players, &pb.GetCombatScoresResponse_Player{PlayerName: name, Side: pb.Side(score.side), Rank: gs.playerRank(name), Score: score.proto()})
	}
	return out
}

func subsystemIncrease(before, after [pb.SubsystemReport_SENSORS + 1]int) int64 {
	var damage int64
	for device, value := range after {
		damage += int64(max(0, value-before[device]))
	}
	return damage
}
