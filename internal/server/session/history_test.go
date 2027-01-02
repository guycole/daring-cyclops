package session

import (
	"path/filepath"
	"testing"
	"time"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"github.com/guycole/daring-cyclops/internal/server/records"
	"github.com/guycole/daring-cyclops/internal/server/settings"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestGameAndRankSurviveRegistryRestart(t *testing.T) {
	dir := t.TempDir()
	path, logPath := filepath.Join(dir, "profiles.json"), filepath.Join(dir, "games.jsonl")
	store, err := records.Open(path, logPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update("Ace", func(p *records.Profile) { p.Tenths = 99500 }); err != nil {
		t.Fatal(err)
	}
	rules := settings.Defaults()
	rules.Simulation.Interval = time.Hour
	r := NewRegistryWithRecords(rules, store)
	svc := NewService(r)
	ctx := t.Context()
	game, err := svc.CreateSession(ctx, &pb.CreateSessionRequest{PlayerName: "Ace", ControllerType: pb.ControllerType_CONTROLLER_TYPE_AUTOMATED})
	if err != nil {
		t.Fatal(err)
	}
	activate := &pb.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Ace", PreferredShipName: "Lazor"}
	if _, err := svc.ActivateShip(ctx, activate); status.Code(err) != codes.FailedPrecondition ||
		status.Convert(err).Details()[0].(*pb.ActivationFailure).RequiredRank != pb.GetCombatScoresResponse_LIEUTENANT {
		t.Fatal(err)
	}
	activate.PreferredShipName = ""
	if ship, err := svc.ActivateShip(ctx, activate); err != nil || ship.GetShipName() != "Levant" {
		t.Fatal(ship, err)
	}
	gs, _ := r.get(game.SessionId)
	gs.mu.Lock()
	if gs.ships["Ace"].profile != "trainer" {
		t.Fatal("Cadet did not get a Trainer")
	}
	gs.creditScore(gs.sourceAtLaunch("Ace"), 0, 0, 1000)
	gs.creditCombat(gs.sourceAtLaunch("Ace"), 1, 0)
	if gs.playerRank("Ace") != pb.GetCombatScoresResponse_LIEUTENANT || gs.ships["Ace"].profile != "trainer" {
		t.Fatal("promotion changed current ship")
	}
	for x := range gs.Galaxy {
		for y, tile := range gs.Galaxy[x] {
			if tile.Object == galaxy.EmpireBase {
				gs.Galaxy[x][y] = galaxy.Sector{}
			}
		}
	}
	checkAndApplyVictory(gs)
	gs.mu.Unlock()
	if err := r.Shutdown(); err != nil {
		t.Fatal(err)
	}
	if err := r.Shutdown(); err != nil {
		t.Fatal(err)
	}
	reopened, err := records.Open(path, logPath)
	if err != nil {
		t.Fatal(err)
	}
	restored := NewRegistryWithRecords(rules, reopened)
	defer restored.Close()
	svc = NewService(restored)
	if len(restored.list()) != 0 {
		t.Fatal("live game restored")
	}
	if p := reopened.Profile("Ace"); p.Tenths != 100001 || p.Rank != 2 || p.Wins != 1 || p.Stats.Commissioned != 1 {
		t.Fatal(p)
	}
	games, err := svc.GetChronicles(ctx, &pb.ChroniclesRequest{})
	if err != nil || len(games.Games) != 1 || games.Games[0].Outcome != pb.ChronicleGame_CONQUEST || games.Games[0].HighestScorer != "Ace" {
		t.Fatal(games, err)
	}
	roll, err := svc.GetHonorRoll(ctx, &pb.HonorRollRequest{})
	if err != nil || len(roll.Entries) != 1 || roll.Entries[0].ControllerType != pb.ControllerType_CONTROLLER_TYPE_AUTOMATED || roll.Entries[0].ScoreTenths != 501 {
		t.Fatal(roll, err)
	}
	next, err := svc.CreateSession(ctx, &pb.CreateSessionRequest{PlayerName: "Ace"})
	if err != nil || next.RecordHolder.GetControllerType() != pb.ControllerType_CONTROLLER_TYPE_AUTOMATED {
		t.Fatal(next, err)
	}
	activate.SessionId, activate.PreferredShipName = next.SessionId, "Lazor"
	if ship, err := svc.ActivateShip(ctx, activate); err != nil || ship.GetShipName() != "Lazor" {
		t.Fatal(ship, err)
	}
	if score, err := svc.GetCombatScores(ctx, &pb.GetCombatScoresRequest{SessionId: next.SessionId}); err != nil || score.GetFederation().GetTotalTenths() != 0 {
		t.Fatal(score, err)
	}
}

func TestShutdownRecordsOnlyActiveGamesAndRejectsNewSessions(t *testing.T) {
	store := records.Memory()
	rules := settings.Defaults()
	rules.Simulation.Interval = time.Hour
	r := NewRegistryWithRecords(rules, store)
	svc := NewService(r)
	ctx := t.Context()
	active, err := svc.CreateSession(ctx, &pb.CreateSessionRequest{PlayerName: "Pilot"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ActivateShip(ctx, &pb.ActivateShipRequest{SessionId: active.SessionId, PlayerName: "Pilot"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateSession(ctx, &pb.CreateSessionRequest{PlayerName: "Waiting"}); err != nil {
		t.Fatal(err)
	}
	gs, _ := r.get(active.SessionId)
	gs.mu.Lock()
	gs.creditCombat(gs.sourceAtLaunch("Pilot"), 101, 0)
	gs.mu.Unlock()
	r.BeginShutdown(time.Now().Add(time.Minute))
	if _, err := svc.CreateSession(ctx, &pb.CreateSessionRequest{PlayerName: "Late"}); status.Code(err) != codes.Unavailable {
		t.Fatal(err)
	}
	events, err := svc.ListCombatEvents(ctx, &pb.ListCombatEventsRequest{SessionId: gs.ID, PlayerName: "Pilot"})
	if err != nil || events.ShutdownSeconds == nil || len(events.Events) != 1 || events.Events[0].Outcome != pb.CombatEvent_SERVER_SHUTDOWN {
		t.Fatal(events, err)
	}
	if err := r.Shutdown(); err != nil {
		t.Fatal(err)
	}
	histories := store.Chronicles(0)
	if len(histories) != 1 || histories[0].Outcome != records.Interrupted || histories[0].ID != gs.ID || len(store.HonorRoll(10)) != 0 {
		t.Fatal(histories)
	}
	if p := store.Profile("Pilot"); p.Tenths != 50 || p.Remainder != 50 || p.Wins != 0 || p.Losses != 0 || p.Draws != 0 {
		t.Fatal(p)
	}
}

func TestAbandonmentAndDrawFinalizeOnce(t *testing.T) {
	for _, outcome := range []string{records.Abandoned, records.Draw} {
		t.Run(outcome, func(t *testing.T) {
			gs, _ := flight(t)
			gs.records = records.Memory()
			if outcome == records.Draw {
				gs.RemovePlayer("Kirk")
				gs.Galaxy = &galaxy.Map{}
			} else {
				gs.RemovePlayer("Kirk")
				gs.emptyDeadline = 1
			}
			gs.advance()
			gs.advance()
			recordsList := gs.records.Chronicles(0)
			if len(recordsList) != 1 || recordsList[0].Outcome != outcome {
				t.Fatal(recordsList)
			}
		})
	}
}
