package session

import (
	"context"
	"log"
	"sort"
	"time"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/records"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func (gs *GameSession) playerRank(name string) pb.GetCombatScoresResponse_Rank {
	if gs.records != nil {
		return max(pb.GetCombatScoresResponse_CADET, pb.GetCombatScoresResponse_Rank(gs.records.Profile(name).Rank))
	}
	if score := gs.scores[name]; score != nil {
		return score.rank
	}
	return pb.GetCombatScoresResponse_CADET
}

func (gs *GameSession) earnedRank(tenths int64) pb.GetCombatScoresResponse_Rank {
	promotion := gs.rules.Scoring.Promotions
	switch {
	case tenths >= 10*int64(promotion.Admiral):
		return pb.GetCombatScoresResponse_ADMIRAL
	case tenths >= 10*int64(promotion.Captain):
		return pb.GetCombatScoresResponse_CAPTAIN
	case tenths >= 10*int64(promotion.Lieutenant):
		return pb.GetCombatScoresResponse_LIEUTENANT
	default:
		return pb.GetCombatScoresResponse_CADET
	}
}

func requiredRank(kind ShipType) pb.GetCombatScoresResponse_Rank {
	switch kind {
	case ShipTypeScout:
		return pb.GetCombatScoresResponse_LIEUTENANT
	case ShipTypeMiner:
		return pb.GetCombatScoresResponse_CAPTAIN
	case ShipTypeFlagship:
		return pb.GetCombatScoresResponse_ADMIRAL
	default:
		return pb.GetCombatScoresResponse_CADET
	}
}
func insufficientRank(current, required pb.GetCombatScoresResponse_Rank) error {
	st := status.Newf(codes.FailedPrecondition, "%s rank required to activate that ship", required)
	if detail, err := st.WithDetails(&pb.ActivationFailure{CurrentRank: current, RequiredRank: required}); err == nil {
		return detail.Err()
	}
	return st.Err()
}

func (gs *GameSession) finishGame(outcome string, side Side) {
	if gs.State != SessionStateActive {
		return
	}
	if gs.records != nil {
		started := gs.startedAt
		if started.IsZero() {
			started = gs.CreatedAt
		}
		game := &records.Game{
			ID: gs.ID, Started: started, Ended: time.Now().UTC(), Outcome: outcome, WinningSide: int(side),
			Ships:  [3]int{0, gs.CountActive(SideFederation), gs.CountActive(SideEmpire)},
			Scores: [3]int64{gs.npc.score.proto().TotalTenths, gs.teamScores[SideFederation].proto().TotalTenths, gs.teamScores[SideEmpire].proto().TotalTenths},
		}
		names := make([]string, 0, len(gs.scores))
		for name := range gs.scores {
			names = append(names, name)
		}
		sort.Strings(names)
		var best int64
		for _, name := range names {
			score := gs.scores[name]
			total := score.proto().TotalTenths
			if score.stats.Commissioned > 0 && (game.Highest == "" || total > best) {
				game.Highest, best = name, total
			}
			game.Players = append(game.Players, records.Participant{
				Name: name, Side: int(score.side), Tenths: total, Rank: int32(gs.playerRank(name)), Automated: score.automated, Stats: score.stats,
			})
		}
		gs.finalGame = game
		if err := gs.records.Finalize(*game); err != nil {
			log.Printf("session %s: finalize game: %v", gs.ID, err)
		}
	}
	gs.State = SessionStateEnded
	gs.WinningSide = side
	gs.stopClock()
}

func validController(c pb.ControllerType) bool {
	return c >= pb.ControllerType_CONTROLLER_TYPE_UNSPECIFIED && c <= pb.ControllerType_CONTROLLER_TYPE_AUTOMATED
}
func controllerType(automated bool) pb.ControllerType {
	if automated {
		return pb.ControllerType_CONTROLLER_TYPE_AUTOMATED
	}
	return pb.ControllerType_CONTROLLER_TYPE_HUMAN
}
func honorEntry(r records.Entry) *pb.HonorEntry {
	return &pb.HonorEntry{PlayerName: r.Name, Side: pb.Side(r.Side), ScoreTenths: r.Tenths, EndedAt: timestamppb.New(r.At), ControllerType: controllerType(r.Automated)}
}
func (r *Registry) recordHolder() *pb.HonorEntry {
	entries := r.records.HonorRoll(1)
	if len(entries) == 0 {
		return nil
	}
	return honorEntry(entries[0])
}
func (svc *Service) GetHonorRoll(_ context.Context, _ *pb.HonorRollRequest) (*pb.HonorRollResponse, error) {
	result := &pb.HonorRollResponse{}
	for _, entry := range svc.registry.records.HonorRoll(svc.registry.rules.Leaderboard.Entries) {
		result.Entries = append(result.Entries, honorEntry(entry))
	}
	return result, nil
}
func (svc *Service) GetChronicles(_ context.Context, r *pb.ChroniclesRequest) (*pb.ChroniclesResponse, error) {
	limit := int(r.GetLimit())
	if limit == 0 {
		limit = 20
	}
	if limit > 200 {
		return nil, status.Error(codes.InvalidArgument, "chronicles limit must be at most 200")
	}
	out := &pb.ChroniclesResponse{}
	for _, game := range svc.registry.records.Chronicles(limit) {
		result := &pb.ChronicleGame{
			SessionId: game.ID, StartedAt: timestamppb.New(game.Started), EndedAt: timestamppb.New(game.Ended), WinningSide: pb.Side(game.WinningSide),
			FederationTenths: game.Scores[SideFederation], EmpireTenths: game.Scores[SideEmpire], AcheronTenths: game.Scores[SideUnspecified],
			FederationShips: int32(game.Ships[SideFederation]), EmpireShips: int32(game.Ships[SideEmpire]), HighestScorer: game.Highest,
		}
		switch game.Outcome {
		case records.Conquest:
			result.Outcome = pb.ChronicleGame_CONQUEST
		case records.Draw:
			result.Outcome = pb.ChronicleGame_DRAW
		case records.Abandoned:
			result.Outcome = pb.ChronicleGame_ABANDONED
		case records.Interrupted:
			result.Outcome = pb.ChronicleGame_INTERRUPTED
		}
		for _, entry := range game.Players {
			stats := entry.Stats
			result.Players = append(result.Players, &pb.ChroniclePlayer{
				PlayerName: entry.Name, Side: pb.Side(entry.Side), ScoreTenths: entry.Tenths, Rank: pb.GetCombatScoresResponse_Rank(entry.Rank),
				ControllerType: controllerType(entry.Automated), Statistics: &pb.GameStatistics{
					ShipsCommissioned: int32(stats.Commissioned), ShipsLost: int32(stats.Lost), EnemyShipsDestroyed: int32(stats.EnemyShips),
					FriendlyShipsDestroyed: int32(stats.FriendlyShips), AcheronsDestroyed: int32(stats.Acherons), StarbasesDestroyed: int32(stats.Starbases),
					PlanetsCaptured: int32(stats.Captures), StarbasesBuilt: int32(stats.Builds),
				}})
		}
		out.Games = append(out.Games, result)
	}
	return out, nil
}
