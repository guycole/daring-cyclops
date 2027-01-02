package session

import (
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func flight(t *testing.T) (*GameSession, *ship) {
	t.Helper()
	gs := NewSession("test", SessionConfig{RespawnWaitTicks: 3})
	gs.State = SessionStateActive
	if err := gs.AddPlayerToLobby("Kirk", SideFederation); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AssignShip("Kirk", ""); err != nil {
		t.Fatal(err)
	}
	gs.Galaxy = &galaxy.Map{}
	gs.Galaxy[0][0].Object = galaxy.FederationBase
	gs.Galaxy[74][74].Object = galaxy.EmpireBase
	gs.gates = nil
	s := gs.ships["Kirk"]
	s.pos = point{10, 11}
	return gs, s
}
func request(id string, mode pb.MovementMode, x, y int32) *pb.MoveShipRequest {
	req := &pb.MoveShipRequest{SessionId: "test", PlayerName: "Kirk", RequestId: id, Mode: mode}
	if mode != pb.MovementMode_MOVEMENT_MODE_GATE {
		req.Destination = &pb.Position{X: x, Y: y}
		req.Relative = true
	}
	return req
}
func submit(t *testing.T, gs *GameSession, req *pb.MoveShipRequest) *order {
	t.Helper()
	o, err := gs.submit(req)
	if err != nil {
		t.Fatal(err)
	}
	return o
}
func failed(t *testing.T, o *order, want pb.MovementFailure_Reason) *pb.MovementFailure {
	t.Helper()
	select {
	case <-o.done:
	default:
		t.Fatal("refusal did not complete")
	}
	if status.Code(o.err) != codes.FailedPrecondition {
		t.Fatalf("unexpected result %v, %v", o.result, o.err)
	}
	d := status.Convert(o.err).Details()[0].(*pb.MovementFailure)
	if d.Reason != want {
		t.Fatalf("got %v, want %v", d, want)
	}
	return d
}

const (
	warp    = pb.MovementMode_MOVEMENT_MODE_MOVE
	impulse = pb.MovementMode_MOVEMENT_MODE_IMPULSE
	gate    = pb.MovementMode_MOVEMENT_MODE_GATE
)

func TestSequentialFlight(t *testing.T) {
	gs, s := flight(t)
	gs.Galaxy[13][11].Object = galaxy.Star
	req := request("1", warp, 4, 0)
	a := submit(t, gs, req)
	if submit(t, gs, req) != a {
		t.Fatal("duplicate accepted twice")
	}
	if _, err := gs.submit(request("1", warp, 1, 0)); status.Code(err) != codes.AlreadyExists {
		t.Fatal(err)
	}
	bad := submit(t, gs, request("2", warp, -100, 0))
	b := submit(t, gs, request("3", impulse, 0, 1))
	gs.advance()
	select {
	case <-bad.done:
		t.Fatal("validated queued move too early")
	default:
	}
	if s.pos != (point{10, 11}) || s.inNormalSpace() || s.energy != 5000-64 {
		t.Fatalf("in transit: %+v", s)
	}
	gs.advance()
	failed(t, bad, pb.MovementFailure_OFF_MAP)
	if a.result == nil || !a.result.Obstructed || a.result.CompletedTick != 2 || s.pos != (point{12, 11}) || !s.inNormalSpace() {
		t.Fatalf("first arrival: %+v, %v", s, a.result)
	}
	gs.advance()
	gs.advance()
	if b.result == nil || b.result.CompletedTick != 4 || s.pos != (point{12, 12}) || s.energy != 4932 {
		t.Fatalf("second arrival: %+v, %v", s, b.result)
	}
	if submit(t, gs, req) != a || len(s.queue) != 0 {
		t.Fatal("retry moved again")
	}
}

func TestMovementRestrictions(t *testing.T) {
	gs, s := flight(t)
	s.damage[pb.SubsystemReport_WARP_ENGINES] = gs.rules.Subsystems.Critical / 2
	failed(t, submit(t, gs, request("range", warp, 9, 0)), pb.MovementFailure_OUT_OF_RANGE)
	failed(t, submit(t, gs, request("impulse", impulse, 2, 0)), pb.MovementFailure_OUT_OF_RANGE)
	s.damage[pb.SubsystemReport_WARP_ENGINES] = 0
	s.energy = 31
	s.shields = true
	failed(t, submit(t, gs, request("low", warp, 2, 2)), pb.MovementFailure_NO_ENERGY)
	if s.energy != 31 || !s.inNormalSpace() {
		t.Fatal("failed move spent energy")
	}
	s.energy = 32
	gs.Galaxy[11][12].Void = true
	o := submit(t, gs, request("void", warp, 2, 2))
	gs.advance()
	gs.advance()
	if !o.result.Obstructed || s.pos != (point{10, 11}) || s.energy != 0 {
		t.Fatal(o.result)
	}
}

func TestGateTransfer(t *testing.T) {
	gs, s := flight(t)
	gs.gates = []point{{11, 11}, {37, 11}, {66, 11}}
	for _, p := range gs.gates {
		gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Gate, Energy: 1000, Integrity: 1000}
	}
	entrance, receiver := &gs.Galaxy[11][11], &gs.Galaxy[37][11]
	receiver.Energy = 149
	receiver.Void = true
	s.device = true
	failed(t, submit(t, gs, request("hidden", gate, 0, 0)), pb.MovementFailure_GATE_UNAVAILABLE)
	receiver.Discovered = true
	detail := failed(t, submit(t, gs, request("charge", gate, 0, 0)), pb.MovementFailure_GATE_REGENERATING)
	if detail.RetryAfterTicks != 2 || entrance.Energy != 1000 || receiver.Energy != 149 {
		t.Fatal(detail)
	}
	gs.advance()
	gs.advance()
	exit := point{38, 11}
	gs.ships["other"] = &ship{pos: exit}
	failed(t, submit(t, gs, request("occupied", gate, 0, 0)), pb.MovementFailure_GATE_UNAVAILABLE)
	delete(gs.ships, "other")
	s.energy = 1
	o := submit(t, gs, request("go", gate, 0, 0))
	if gs.reserved[exit] != "Kirk" || receiver.Energy != 49 || entrance.Energy != 800 || s.inNormalSpace() {
		t.Fatal("incorrect departure")
	}
	receiver.Integrity = 0
	gs.advance()
	gs.advance()
	if s.pos != exit || s.energy != 1 || len(gs.reserved) != 0 || o.result == nil || receiver.Integrity != 50 {
		t.Fatalf("arrival %+v, %v", s, o.result)
	}
}

func TestBlackHoleCancelsFollowingOrder(t *testing.T) {
	gs, s := flight(t)
	s.device = true
	gs.Galaxy[12][11] = galaxy.Sector{Object: galaxy.BlackHole, Void: true}
	o := submit(t, gs, request("black hole", warp, 4, 0))
	later := submit(t, gs, request("later", warp, 1, 0))
	gs.advance()
	gs.advance()
	if !o.result.GetDestroyed() || gs.ships["Kirk"] != nil || len(gs.KillQueue) != 1 {
		t.Fatal("ship survived black hole")
	}
	failed(t, later, pb.MovementFailure_CANCELLED)
	for range 3 {
		gs.advance()
	}
	if gs.CountLobby(SideFederation) != 1 {
		t.Fatal("missing respawn")
	}
}

func TestOverdriveAndRepair(t *testing.T) {
	gs, s := flight(t)
	// Copy the value settings so the test cannot change another session.
	rules := *gs.rules
	rules.Movement.OverdriveRisk = 100
	rules.Movement.OverdriveMaxDamage = 1
	gs.rules = &rules
	safe := rules.Movement.Range[s.profile].Safe
	submit(t, gs, request("safe", warp, int32(safe), 0))
	if s.damage[pb.SubsystemReport_WARP_ENGINES] != 0 {
		t.Fatal("overdrive at safe limit")
	}
	gs.advance()
	gs.advance()
	submit(t, gs, request("hot", warp, int32(safe+1), 0))
	if s.damage[pb.SubsystemReport_WARP_ENGINES] != 1 {
		t.Fatal("expected overdrive damage")
	}
	gs.advance()
	if s.damage[pb.SubsystemReport_WARP_ENGINES] != 0 {
		t.Fatal("expected automatic repair")
	}
}

func TestGateReservationAndCancellation(t *testing.T) {
	gs, s := flight(t)
	gs.gates = []point{{11, 11}, {37, 11}}
	for _, p := range gs.gates {
		gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Gate, Energy: 1000, Integrity: 1000}
	}
	o := submit(t, gs, request("jump", gate, 0, 0))
	if s.inNormalSpace() {
		t.Fatal("no gate immunity")
	}
	other := &ship{pos: point{38, 12}}
	if gs.trace(other, point{38, 11}) != other.pos {
		t.Fatal("reserved exit occupied")
	}
	if err := gs.KillPlayer("Kirk"); err != nil {
		t.Fatal(err)
	}
	failed(t, o, pb.MovementFailure_CANCELLED)
	if len(gs.reserved) != 0 {
		t.Fatal("leaked gate reservation")
	}
	gs.advance()
	gs.advance()
	if gs.ships["Kirk"] != nil {
		t.Fatal("stale arrival resurrected ship")
	}
}
