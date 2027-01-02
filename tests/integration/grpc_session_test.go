package integration_test

import (
	"context"
	"net"
	"testing"
	"time"

	sessionv1 "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/records"
	sessionserver "github.com/guycole/daring-cyclops/internal/server/session"
	"github.com/guycole/daring-cyclops/internal/server/settings"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
)

// ---------------------------------------------------------------------------
// T039: gRPC integration test — full session lifecycle over bufconn
// ---------------------------------------------------------------------------

func TestGRPCSessionFullLifecycle(t *testing.T) {
	client := newSessionBufconnClient(t)
	ctx := context.Background()

	// 1. Create a session.
	createResp, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{
		PlayerName: "Kirk",
		Config: &sessionv1.SessionConfig{
			GameMode:         sessionv1.GameMode_GAME_MODE_REGULAR,
			AcheronEnabled:   new(true),
			RespawnWaitTicks: 0, // instant respawn for testing
		},
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	sessionID := createResp.GetSessionId()
	if sessionID == "" {
		t.Fatal("expected non-empty session_id")
	}

	// 2. List sessions — should find our new session.
	listResp, err := client.ListSessions(ctx, &sessionv1.ListSessionsRequest{})
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(listResp.GetSessions()) == 0 {
		t.Fatal("expected at least one session in list")
	}
	found := false
	for _, s := range listResp.GetSessions() {
		if s.GetSessionId() == sessionID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("session %q not found in list", sessionID)
	}

	// 3. Join the session as a second player.
	joinResp, err := client.JoinSession(ctx, &sessionv1.JoinSessionRequest{
		SessionId:     sessionID,
		PlayerName:    "Spock",
		PreferredSide: sessionv1.Side_SIDE_FEDERATION,
	})
	if err != nil {
		t.Fatalf("JoinSession: %v", err)
	}
	if joinResp.GetAssignedSide() != sessionv1.Side_SIDE_FEDERATION {
		t.Errorf("assigned_side = %v; want FEDERATION", joinResp.GetAssignedSide())
	}

	// 4. Execute a lobby command (help).
	lobbyResp, err := client.LobbyCommand(ctx, &sessionv1.LobbyCommandRequest{
		SessionId:  sessionID,
		PlayerName: "Kirk",
		Command:    sessionv1.LobbyCommand_LOBBY_COMMAND_HELP,
	})
	if err != nil {
		t.Fatalf("LobbyCommand help: %v", err)
	}
	if lobbyResp.GetOutput() == "" {
		t.Error("expected non-empty help output")
	}

	// 5. Activate Kirk's ship — should transition session to ACTIVE.
	activateResp, err := client.ActivateShip(ctx, &sessionv1.ActivateShipRequest{
		SessionId:  sessionID,
		PlayerName: "Kirk",
	})
	if err != nil {
		t.Fatalf("ActivateShip: %v", err)
	}
	if activateResp.GetShipName() == "" {
		t.Error("expected non-empty ship name")
	}
	if activateResp.GetSessionState() != sessionv1.SessionState_SESSION_STATE_ACTIVE {
		t.Errorf("session_state after first activation = %v; want ACTIVE", activateResp.GetSessionState())
	}

	// 6. Check Kirk's kill queue status — should not be in queue.
	kqResp, err := client.GetKillQueueStatus(ctx, &sessionv1.GetKillQueueStatusRequest{
		SessionId:  sessionID,
		PlayerName: "Kirk",
	})
	if err != nil {
		t.Fatalf("GetKillQueueStatus: %v", err)
	}
	if kqResp.GetInKillQueue() {
		t.Error("Kirk should not be in kill queue after activation")
	}

	// 7. Get full session status.
	statusResp, err := client.GetSessionStatus(ctx, &sessionv1.GetSessionStatusRequest{
		SessionId: sessionID,
	})
	if err != nil {
		t.Fatalf("GetSessionStatus: %v", err)
	}
	st := statusResp.GetStatus()
	if st.GetState() != sessionv1.SessionState_SESSION_STATE_ACTIVE {
		t.Errorf("status.state = %v; want ACTIVE", st.GetState())
	}
	if len(st.GetFederationSlots()) != 20 || len(st.GetEmpireSlots()) != 20 {
		t.Fatalf("ship counts = %d and %d, want 20 each", len(st.GetFederationSlots()), len(st.GetEmpireSlots()))
	}
	if st.FederationSlots[19].GetShipName() != "Vega" || st.EmpireSlots[19].GetShipName() != "Welink" {
		t.Error("status missing final flagship names")
	}

}

// ---------------------------------------------------------------------------
// T041: gRPC integration — concurrent session creation
// ---------------------------------------------------------------------------

func TestGRPCSessionConcurrentCreate(t *testing.T) {
	client := newSessionBufconnClient(t)
	ctx := context.Background()

	const n = 5
	type result struct {
		id  string
		err error
	}
	results := make(chan result, n)

	for i := 0; i < n; i++ {
		go func(i int) {
			resp, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{
				PlayerName: "player",
				Config:     &sessionv1.SessionConfig{GameMode: sessionv1.GameMode_GAME_MODE_REGULAR},
			})
			if err != nil {
				results <- result{err: err}
				return
			}
			results <- result{id: resp.GetSessionId()}
		}(i)
	}

	ids := make(map[string]bool)
	for i := 0; i < n; i++ {
		r := <-results
		if r.err != nil {
			t.Errorf("CreateSession goroutine error: %v", r.err)
			continue
		}
		if r.id == "" {
			t.Error("expected non-empty session_id")
			continue
		}
		if ids[r.id] {
			t.Errorf("duplicate session_id: %q", r.id)
		}
		ids[r.id] = true
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func newSessionBufconnClient(t *testing.T, overrides ...func(*settings.Settings)) sessionv1.SessionServiceClient {
	return newSessionBufconnClientWithStore(t, records.Memory(), overrides...)
}

func newSessionBufconnClientWithStore(t *testing.T, store records.Storage, overrides ...func(*settings.Settings)) sessionv1.SessionServiceClient {
	t.Helper()

	listener := bufconn.Listen(1024 * 1024)
	rules := settings.Defaults()
	rules.Simulation.Interval = 5 * time.Millisecond
	// Keep baseline command tests independent of randomly placed defenses.
	rules.Acheron.InitialDelay = 10000
	rules.Planets.Interval = 10000
	rules.Starbases.Interval = 10000
	for _, override := range overrides {
		override(rules)
	}
	registry := sessionserver.NewRegistryWithRecords(rules, store)
	t.Cleanup(registry.Close)
	grpcServer := grpc.NewServer()
	sessionv1.RegisterSessionServiceServer(grpcServer, sessionserver.NewService(registry))

	go func() {
		_ = grpcServer.Serve(listener)
	}()
	t.Cleanup(func() {
		grpcServer.Stop()
		_ = listener.Close()
	})

	conn, err := grpc.DialContext(
		context.Background(),
		"bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc.DialContext bufconn: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return sessionv1.NewSessionServiceClient(conn)
}

func TestAcheronSetting(t *testing.T) {
	client := newSessionBufconnClient(t)
	for _, tc := range []struct {
		name   string
		config *sessionv1.SessionConfig
		want   bool
	}{
		{"no config", nil, true},
		{"omitted", &sessionv1.SessionConfig{}, true},
		{"enabled", &sessionv1.SessionConfig{AcheronEnabled: new(true)}, true},
		{"disabled", &sessionv1.SessionConfig{AcheronEnabled: new(false)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			created, err := client.CreateSession(t.Context(), &sessionv1.CreateSessionRequest{PlayerName: "Alice", Config: tc.config})
			if err != nil {
				t.Fatal(err)
			}
			if created.GetConfig() == nil || created.Config.AcheronEnabled == nil || created.Config.GetAcheronEnabled() != tc.want {
				t.Fatalf("confirmed config = %v, want Acheron %v", created.GetConfig(), tc.want)
			}
			joined, err := client.JoinSession(t.Context(), &sessionv1.JoinSessionRequest{SessionId: created.GetSessionId(), PlayerName: "Bob", PreferredSide: sessionv1.Side_SIDE_EMPIRE})
			if err != nil {
				t.Fatal(err)
			}
			if joined.GetAcheronEnabled() != tc.want {
				t.Fatalf("join Acheron = %v, want %v", joined.GetAcheronEnabled(), tc.want)
			}
		})
	}
}

func TestTeamPopulationLimit(t *testing.T) {
	client := newSessionBufconnClient(t)
	ctx := t.Context()
	game, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "A"})
	if err != nil {
		t.Fatal(err)
	}
	fed, emp := sessionv1.Side_SIDE_FEDERATION, sessionv1.Side_SIDE_EMPIRE
	for i, name := range []string{"B", "C", "D", "E", "F", "G", "H", "I", "J", "K"} {
		side := fed
		if i%2 == 0 && i < 8 {
			side = emp
		}
		resp, err := client.JoinSession(ctx, &sessionv1.JoinSessionRequest{SessionId: game.GetSessionId(), PlayerName: name, PreferredSide: side})
		if i == 9 {
			if status.Code(err) != codes.ResourceExhausted {
				t.Fatalf("eleventh join: %v", err)
			}
		} else if err != nil {
			t.Fatal(err)
		} else if i == 8 && (!resp.GetSideRedirected() || resp.GetAssignedSide() != emp) {
			t.Fatalf("expected tenth player redirected to Empire, got %v", resp)
		}
	}
}

func TestMovementOverGRPC(t *testing.T) {
	client := newSessionBufconnClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	created, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Viper"})
	if err != nil {
		t.Fatal(err)
	}
	active, err := client.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: created.SessionId, PlayerName: "Viper"})
	if err != nil || active.GetPosition() == nil {
		t.Fatal(active, err)
	}
	dx := int32(1)
	if active.Position.X == 74 {
		dx = -1
	}
	req := &sessionv1.MoveShipRequest{SessionId: created.SessionId, PlayerName: "Viper", RequestId: "impulse-1", Mode: sessionv1.MovementMode_MOVEMENT_MODE_IMPULSE, Destination: &sessionv1.Position{X: dx}, Relative: true}
	result, err := client.MoveShip(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if result.CompletedTick < 2 || result.ShipEnergy != 4996 {
		t.Fatal(result)
	}
	if !result.Obstructed && result.Position.X != active.Position.X+dx {
		t.Fatal(result)
	}
	again, err := client.MoveShip(ctx, req)
	if err != nil || !proto.Equal(result, again) {
		t.Fatalf("retry %v: %v", again, err)
	}
	req.Destination.X = 90
	if _, err := client.MoveShip(ctx, req); status.Code(err) != codes.AlreadyExists {
		t.Fatal(err)
	}
	req.RequestId = "bad"
	_, err = client.MoveShip(ctx, req)
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("unexpected refusal: %v", err)
	}
	details := status.Convert(err).Details()
	if len(details) != 1 || details[0].(*sessionv1.MovementFailure).Reason != sessionv1.MovementFailure_OFF_MAP {
		t.Fatalf("missing typed failure: %v", details)
	}
}

func TestScanOverGRPC(t *testing.T) {
	c := newSessionBufconnClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	game, err := c.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	req := &sessionv1.ScanRequest{SessionId: game.SessionId, PlayerName: "Kirk", X: new(int32(0))}
	if _, err := c.Scan(ctx, req); status.Code(err) != codes.FailedPrecondition {
		t.Fatal(err)
	}
	active, err := c.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	v, err := c.Scan(ctx, req)
	if err != nil || !proto.Equal(v.Origin, active.Position) || len(v.Cells) != 1 || v.Cells[0].ShipName != active.ShipName || v.ViewerSide != active.Side {
		t.Fatal(v, err)
	}
	req.Direction = sessionv1.ScanRequest_CORNER
	_, err = c.Scan(ctx, req)
	if status.Code(err) != codes.InvalidArgument || status.Convert(err).Details()[0].(*sessionv1.ScanFailure).Reason != sessionv1.ScanFailure_SYNTAX {
		t.Fatal(err)
	}
	req.PlayerName = "Other"
	if v, err = c.Scan(ctx, req); v != nil || status.Code(err) != codes.FailedPrecondition {
		t.Fatal(v, err)
	}
}

func TestPrivateShipStatus(t *testing.T) {
	c := newSessionBufconnClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	game, err := c.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	req := &sessionv1.GetShipStatusRequest{SessionId: game.SessionId, PlayerName: "Kirk"}
	expectUnavailable := func() {
		t.Helper()
		r, err := c.GetShipStatus(ctx, req)
		if r != nil || status.Code(err) != codes.FailedPrecondition || status.Convert(err).Details()[0].(*sessionv1.ShipStatusFailure).Reason != sessionv1.ShipStatusFailure_NOT_ACTIVE {
			t.Fatal(r, err)
		}
	}
	expectUnavailable()
	a, err := c.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.GetShipStatus(ctx, req)
	if err != nil || !proto.Equal(a.Position, r.Position) || r.ShipName != a.ShipName || r.Energy.Current != 5000 || r.LifeSupportCountdown != nil || len(r.Subsystems) != 10 {
		t.Fatal(r, err)
	}
	req.PlayerName = "Other"
	expectUnavailable()
}

func TestDockFailureOverGRPC(t *testing.T) {
	client := newSessionBufconnClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	game, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	ship, err := client.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	req := &sessionv1.DockShipRequest{SessionId: game.SessionId, PlayerName: "Kirk", RequestId: "dock-1", Installation: ship.Position}
	for range 2 {
		if result, err := client.DockShip(ctx, req); result != nil || status.Code(err) != codes.FailedPrecondition || status.Convert(err).Details()[0].(*sessionv1.DockFailure).Reason != sessionv1.DockFailure_UNAVAILABLE {
			t.Fatal(result, err)
		}
	}
	req.Installation = &sessionv1.Position{X: 100}
	if _, err := client.DockShip(ctx, req); status.Code(err) != codes.AlreadyExists {
		t.Fatal(err)
	}
}

func TestTransferFailureOverGRPC(t *testing.T) {
	c := newSessionBufconnClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	game, err := c.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk"}); err != nil {
		t.Fatal(err)
	}
	req := &sessionv1.TransferEnergyRequest{SessionId: game.SessionId, PlayerName: "Kirk", RequestId: "energy-1", RecipientShipName: "Lotus", EnergyRequested: 1000}
	for range 2 {
		r, err := c.TransferEnergy(ctx, req)
		if r != nil || status.Code(err) != codes.FailedPrecondition || status.Convert(err).Details()[0].(*sessionv1.TransferEnergyFailure).Reason != sessionv1.TransferEnergyFailure_UNAVAILABLE {
			t.Fatal(r, err)
		}
	}
	req.EnergyRequested = 2000
	if _, err := c.TransferEnergy(ctx, req); status.Code(err) != codes.AlreadyExists {
		t.Fatal(err)
	}
}

func TestCombatRPCRejectsFriendlyLock(t *testing.T) {
	client := newSessionBufconnClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	game, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	ship, err := client.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	req := &sessionv1.FirePhaserRequest{SessionId: game.SessionId, PlayerName: "Kirk", RequestId: "self", Target: &sessionv1.FirePhaserRequest_Position{Position: ship.Position}}
	_, err = client.FirePhaser(ctx, req)
	if status.Code(err) != codes.FailedPrecondition || status.Convert(err).Details()[0].(*sessionv1.PhaserFailure).Reason != sessionv1.PhaserFailure_FRIENDLY {
		t.Fatal(err)
	}
	feed, err := client.ListCombatEvents(ctx, &sessionv1.ListCombatEventsRequest{SessionId: game.SessionId, PlayerName: "Kirk"})
	if err != nil || feed.LatestId != 0 || len(feed.Events) != 0 {
		t.Fatal(feed, err)
	}
}

func TestShieldAndTorpedoRPCs(t *testing.T) {
	c := newSessionBufconnClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	game, err := c.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	active, err := c.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	shield, err := c.SetShields(ctx, &sessionv1.ShieldRequest{SessionId: game.SessionId, PlayerName: "Kirk", RequestId: "shield", Action: sessionv1.ShieldRequest_UP})
	if err != nil || !shield.GetRaised() || shield.GetShipEnergy() != 4900 {
		t.Fatal(shield, err)
	}
	pos := active.Position
	x := pos.X + 1
	if x > 74 {
		x = pos.X - 1
	}
	request := &sessionv1.TorpedoRequest{SessionId: game.SessionId, PlayerName: "Kirk", RequestId: "burst", Targets: []*sessionv1.Position{{X: x, Y: pos.Y}}}
	fired, err := c.FireTorpedoes(ctx, request)
	if err != nil || fired.GetLaunched() != 1 || fired.GetRemainingAmmunition() != 9 || fired.GetCompletedTick() < 3 {
		t.Fatal(fired, err)
	}
	retry, err := c.FireTorpedoes(ctx, request)
	if err != nil || !proto.Equal(fired, retry) {
		t.Fatal(retry, err)
	}
}

func TestDropMineAndScoresOverGRPC(t *testing.T) {
	store := records.Memory()
	if _, err := store.Update("Kirk", func(p *records.Profile) { p.Rank = int32(sessionv1.GetCombatScoresResponse_CAPTAIN) }); err != nil {
		t.Fatal(err)
	}
	c := newSessionBufconnClientWithStore(t, store)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	game, err := c.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk", Config: &sessionv1.SessionConfig{
		GameMode: sessionv1.GameMode_GAME_MODE_TOURNAMENT, TournamentName: "mine-rpc-test",
	}})
	if err != nil {
		t.Fatal(err)
	}
	ship, err := c.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk", PreferredShipName: "Lynx"})
	if err != nil || ship.GetShipName() != "Lynx" {
		t.Fatal(ship, err)
	}
	scan, err := c.Scan(ctx, &sessionv1.ScanRequest{SessionId: game.SessionId, PlayerName: "Kirk", X: new(int32(1))})
	if err != nil {
		t.Fatal(err)
	}
	var target *sessionv1.Position
	for _, cell := range scan.Cells {
		if cell.Kind == sessionv1.ScanCell_EMPTY && !proto.Equal(cell.Position, ship.Position) {
			target = cell.Position
			break
		}
	}
	if target == nil {
		t.Fatal("test layout has no adjacent open sector")
	}
	req := &sessionv1.DropMineRequest{SessionId: game.SessionId, PlayerName: "Kirk", RequestId: "drop", Destination: target}
	mine, err := c.DropMine(ctx, req)
	if err != nil || mine.GetRemainingMines() != 9 || !proto.Equal(mine.GetMinePosition(), ship.Position) {
		t.Fatal(mine, err)
	}
	retry, err := c.DropMine(ctx, req)
	if err != nil || !proto.Equal(retry, mine) {
		t.Fatal(retry, err)
	}
	scores, err := c.GetCombatScores(ctx, &sessionv1.GetCombatScoresRequest{SessionId: game.SessionId})
	if err != nil || len(scores.Players) != 1 || scores.Federation.GetTotalTenths() != 0 || scores.Players[0].GetRank() != sessionv1.GetCombatScoresResponse_CAPTAIN {
		t.Fatal(scores, err)
	}
}

func TestInvalidCaptureReturnsTypedFailure(t *testing.T) {
	client := newSessionBufconnClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	game, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk"}); err != nil {
		t.Fatal(err)
	}
	r := &sessionv1.PlanetActionRequest{SessionId: game.SessionId, PlayerName: "Kirk", RequestId: "capture",
		Action: sessionv1.PlanetActionRequest_CAPTURE, Planet: &sessionv1.Position{X: -1}}
	for range 2 {
		result, err := client.PlanetAction(ctx, r)
		if result != nil || status.Code(err) != codes.FailedPrecondition || status.Convert(err).Details()[0].(*sessionv1.WeaponOrderFailure).Reason != sessionv1.WeaponOrderFailure_UNAVAILABLE {
			t.Fatal(result, err)
		}
	}
	scores, err := client.GetCombatScores(ctx, &sessionv1.GetCombatScoresRequest{SessionId: game.SessionId})
	if err != nil || scores.Federation.GetObjectivesTenths() != 0 {
		t.Fatal(scores, err)
	}
}

func TestAcheronSpawnOptionOverGRPC(t *testing.T) {
	client := newSessionBufconnClient(t, func(rules *settings.Settings) {
		rules.Acheron.InitialDelay = 2
		rules.Acheron.WarningRadius = 75
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	create := func(enabled bool) string {
		t.Helper()
		game, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk", Config: &sessionv1.SessionConfig{AcheronEnabled: &enabled}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = client.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk"}); err != nil {
			t.Fatal(err)
		}
		return game.SessionId
	}
	disabled := create(false)
	enabled := create(true)
	deadline := time.NewTimer(time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(time.Millisecond)
	defer poll.Stop()
	var warning *sessionv1.CombatEvent
	for warning == nil {
		select {
		case <-deadline.C:
			t.Fatal("enabled session never announced the spawn")
		case <-poll.C:
			events, err := client.ListCombatEvents(ctx, &sessionv1.ListCombatEventsRequest{SessionId: enabled, PlayerName: "Kirk"})
			if err != nil {
				t.Fatal(err)
			}
			for _, event := range events.Events {
				if event.Outcome == sessionv1.CombatEvent_ACHERON_ACTIVITY {
					warning = event
					break
				}
			}
		}
	}
	if warning.Tick != 2 || warning.Attacker != nil || warning.Target != nil || warning.Impact != nil || warning.IncomingRange != 0 {
		t.Fatal(warning)
	}
	events, err := client.ListCombatEvents(ctx, &sessionv1.ListCombatEventsRequest{SessionId: disabled, PlayerName: "Kirk"})
	if err != nil || len(events.GetEvents()) != 0 {
		t.Fatal(events, err)
	}
	scores, err := client.GetCombatScores(ctx, &sessionv1.GetCombatScoresRequest{SessionId: enabled})
	if err != nil || scores.GetAcheron() == nil || len(scores.GetPlayers()) != 1 {
		t.Fatal(scores, err)
	}
}

func TestRadioStreamOnlyReceivesLiveMessages(t *testing.T) {
	client := newSessionBufconnClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	game, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.JoinSession(ctx, &sessionv1.JoinSessionRequest{SessionId: game.SessionId, PlayerName: "Khan"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Khan"}); err != nil {
		t.Fatal(err)
	}
	send := func(key, message string) {
		t.Helper()
		r, err := client.RadioCommand(ctx, &sessionv1.RadioRequest{SessionId: game.SessionId, PlayerName: "Kirk", RequestId: key,
			Action: sessionv1.RadioRequest_TELL, Recipients: []string{"ALL"}, Message: message})
		if err != nil || r.GetResult() != sessionv1.RadioResponse_TRANSMITTED {
			t.Fatal(r, err)
		}
	}
	send("offline", "Sent without a listener")
	listener, err := client.WatchRadio(ctx, &sessionv1.WatchRadioRequest{SessionId: game.SessionId, PlayerName: "Khan"})
	if err != nil {
		t.Fatal(err)
	}
	if ready, err := listener.Recv(); err != nil || ready.GetKind() != sessionv1.RadioEvent_READY {
		t.Fatal(ready, err)
	}
	send("offline", "Sent without a listener")
	send("live", "Live; /message")
	event, err := listener.Recv()
	if err != nil || event.GetKind() != sessionv1.RadioEvent_MESSAGE || event.GetMessage() != "Live; /message" ||
		event.GetSenderShipName() != "Levant" || event.Distress != nil {
		t.Fatal(event, err)
	}
}

func TestTeamIntelligenceTypedCountsAndInvalidFilter(t *testing.T) {
	client := newSessionBufconnClient(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	game, err := client.CreateSession(ctx, &sessionv1.CreateSessionRequest{PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	req := &sessionv1.TeamIntelligenceRequest{SessionId: game.SessionId, PlayerName: "Kirk", Sections: []sessionv1.TeamIntelligenceRequest_Section{
		sessionv1.TeamIntelligenceRequest_SUMMARY, sessionv1.TeamIntelligenceRequest_PLANETS, sessionv1.TeamIntelligenceRequest_STARBASES,
	}}
	if _, err := client.GetTeamIntelligence(ctx, req); status.Code(err) != codes.FailedPrecondition {
		t.Fatal(err)
	}
	if _, err := client.ActivateShip(ctx, &sessionv1.ActivateShipRequest{SessionId: game.SessionId, PlayerName: "Kirk"}); err != nil {
		t.Fatal(err)
	}
	result, err := client.GetTeamIntelligence(ctx, req)
	s := result.GetSummary()
	if err != nil || s.GetFederation().GetShips() != 1 || s.GetEmpire().GetStarbases() != 10 || s.GetNeutral().GetPlanets() != 60 ||
		len(result.GetInstallations()) != 0 || s.GetNeutral().GetShips() != 0 {
		t.Fatal(result, err)
	}
	req.MaxDistance = new(int32(-1))
	if _, err := client.GetTeamIntelligence(ctx, req); status.Code(err) != codes.InvalidArgument ||
		status.Convert(err).Details()[0].(*sessionv1.TeamIntelligenceFailure).Reason != sessionv1.TeamIntelligenceFailure_INVALID_REQUEST {
		t.Fatal(err)
	}
}
