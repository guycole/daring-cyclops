package session

import (
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"google.golang.org/grpc/status"
)

func TestScanBounds(t *testing.T) {
	for i, tc := range []struct {
		short bool
		dir   pb.ScanRequest_Direction
		x, y  *int32
		want  rectangle
	}{
		{false, 0, nil, nil, rectangle{point{27, 27}, point{47, 47}}},
		{true, 0, nil, nil, rectangle{point{30, 30}, point{44, 44}}},
		{false, 0, new(int32(4)), nil, rectangle{point{33, 33}, point{41, 41}}},
		{false, 0, new(int32(8)), new(int32(2)), rectangle{point{29, 35}, point{45, 39}}},
		{true, 0, new(int32(2)), new(int32(8)), rectangle{point{35, 29}, point{39, 45}}},
		{false, pb.ScanRequest_UP, new(int32(7)), new(int32(4)), rectangle{point{30, 37}, point{44, 41}}},
		{false, pb.ScanRequest_CORNER, new(int32(-5)), new(int32(-2)), rectangle{point{32, 35}, point{37, 37}}},
		{true, pb.ScanRequest_CORNER, new(int32(-2147483648)), new(int32(12)), rectangle{point{27, 37}, point{37, 47}}},
	} {
		b, err := bounds(&pb.ScanRequest{ShortRange: tc.short, Direction: tc.dir, X: tc.x, Y: tc.y}, point{37, 37}, 10, 7)
		if err != nil || b != tc.want {
			t.Errorf("case %d: %v %v", i, b, err)
		}
	}
	b, err := bounds(&pb.ScanRequest{X: new(int32(13))}, point{}, 10, 7)
	if err != nil || b != (rectangle{point{}, point{10, 10}}) {
		t.Fatal(b, err)
	}
}
func readScan(t *testing.T, gs *GameSession, r *pb.ScanRequest) *pb.ScanResponse {
	t.Helper()
	r.PlayerName = "Kirk"
	o, err := gs.submitScan(r)
	if err != nil {
		t.Fatal(err)
	}
	if o.err != nil || o.view == nil {
		t.Fatalf("no view: %v", o.err)
	}
	return o.view
}
func cell(v *pb.ScanResponse, x, y int32) *pb.ScanCell {
	return v.Cells[(v.UpperRight.Y-y)*(v.UpperRight.X-v.LowerLeft.X+1)+x-v.LowerLeft.X]
}

func TestScanQueuedSnapshot(t *testing.T) {
	gs, s := flight(t)
	gs.Galaxy[13][11].Object = galaxy.Star
	submit(t, gs, request("a", warp, 4, 0))
	o, err := gs.submitScan(&pb.ScanRequest{PlayerName: "Kirk"})
	if err != nil {
		t.Fatal(err)
	}
	gs.advance()
	if o.view != nil {
		t.Fatal("premature scan")
	}
	gs.Galaxy[14][11].Object = galaxy.Planet
	gs.advance()
	if o.view == nil || o.view.Tick != 2 || o.view.Origin.X != 12 || cell(o.view, 14, 11).Kind != pb.ScanCell_PLANET || s.energy != 4936 {
		t.Fatal("incorrect arrival snapshot")
	}
	submit(t, gs, request("b", impulse, 0, 1))
	pending, _ := gs.submitScan(&pb.ScanRequest{PlayerName: "Kirk"})
	gs.cancelMovement("Kirk")
	if pending.view != nil || status.Convert(pending.err).Details()[0].(*pb.ScanFailure).Reason != pb.ScanFailure_CANCELLED {
		t.Fatal(pending.err)
	}
}

func TestScanWarningsAndKnowledge(t *testing.T) {
	gs, s := flight(t)
	s.pos = point{37, 37}
	s.energy = 0
	gs.Galaxy[47][37].Object = galaxy.EmpireBase
	gs.Galaxy[47][47].Object = galaxy.Planet
	gs.Galaxy[48][37].Object = galaxy.Planet
	gs.Galaxy[36][37] = galaxy.Sector{Object: galaxy.Planet, Owner: galaxy.EmpireBase}
	r := &pb.ScanRequest{ShortRange: true, Warning: true}
	v := readScan(t, gs, r)
	if len(v.Cells) != 225 || !cell(v, 43, 37).Warning || cell(v, 42, 37).Warning || s.energy != 0 || v.Tick != 0 {
		t.Fatal("short range overlay")
	}
	if len(gs.known[SideFederation]) != 3 || len(gs.known[SideEmpire]) != 0 || gs.known[SideFederation][point{48, 37}] {
		t.Fatal(gs.known)
	}
	gs.Galaxy[47][37].Void = true
	if cell(readScan(t, gs, r), 43, 37).Warning {
		t.Fatal("hidden source leaked")
	}
	r.Direction = pb.ScanRequest_RIGHT
	r.X = new(int32(2))
	v = readScan(t, gs, r)
	if len(v.Cells) != 15 || !cell(v, 38, 37).Warning || cell(v, 39, 37).Warning {
		t.Fatal("directional overlay")
	}
	other, _ := flight(t)
	if len(other.known[SideFederation]) != 0 {
		t.Fatal("cross-session discovery")
	}
}

func TestScanVisibility(t *testing.T) {
	gs, s := flight(t)
	gs.Galaxy[11][11] = galaxy.Sector{Void: true, Object: galaxy.Gate}
	gs.Galaxy[12][11].Object = galaxy.BlackHole
	gs.Galaxy[13][11].Object = galaxy.EmpireBase
	gs.mines = map[point]bool{{10, 12}: true}
	gs.rounds = []*sensorRound{{point{11, 11}, point{1, 0}}, {point{10, 13}, point{-2, 2}}}
	gs.acheron = &ship{pos: point{9, 11}, cloaked: true}
	r := &pb.ScanRequest{Warning: true}
	v := readScan(t, gs, r)
	for _, x := range []int32{11, 12} {
		c := cell(v, x, 11)
		if c.Kind != pb.ScanCell_BLANK || len(c.Torpedoes) != 0 || c.Warning {
			t.Fatal(c)
		}
	}
	if c := cell(v, 9, 11); c.Kind != pb.ScanCell_EMPTY || !c.Warning {
		t.Fatal(c)
	}
	if c := cell(v, 10, 12); c.Kind != pb.ScanCell_MINE || c.Warning {
		t.Fatal(c)
	}
	if c := cell(v, 10, 13); len(c.Torpedoes) != 1 || c.Torpedoes[0] != pb.Heading_NORTHWEST || c.Warning {
		t.Fatal(c)
	}
	s.device = true
	gs.acheron.cloaked = false
	gs.acheron.transit = warp
	v = readScan(t, gs, r)
	if cell(v, 11, 11).Kind == pb.ScanCell_GATE || cell(v, 9, 11).Kind != pb.ScanCell_EMPTY {
		t.Fatal("hidden gate or warp contact")
	}
	gs.Galaxy[11][11].Discovered = true
	gs.acheron.transit = impulse
	gs.rounds = nil
	v = readScan(t, gs, r)
	if cell(v, 11, 11).Kind != pb.ScanCell_GATE || cell(v, 9, 11).Kind != pb.ScanCell_ACHERON || len(cell(v, 10, 13).Torpedoes) != 0 {
		t.Fatal("stale snapshot")
	}
}
func TestScanDamageAndSyntax(t *testing.T) {
	gs, s := flight(t)
	gs.Galaxy[16][11].Object = galaxy.Planet
	for _, r := range []*pb.ScanRequest{{Direction: pb.ScanRequest_CORNER, X: new(int32(-5))}, {X: new(int32(-1))}, {Y: new(int32(2))}, {Direction: 99}} {
		if _, err := gs.snapshot(s, r); status.Convert(err).Details()[0].(*pb.ScanFailure).Reason != pb.ScanFailure_SYNTAX {
			t.Fatal(err)
		}
	}
	s.damage[pb.SubsystemReport_SENSORS] = 150
	for _, short := range []bool{true, false} {
		if len(readScan(t, gs, &pb.ScanRequest{ShortRange: short}).Cells) != 121 {
			t.Fatal("damage cap")
		}
	}
	s.damage[pb.SubsystemReport_SENSORS] = 300
	if _, err := gs.snapshot(s, &pb.ScanRequest{}); status.Convert(err).Details()[0].(*pb.ScanFailure).Reason != pb.ScanFailure_SENSORS_DISABLED {
		t.Fatal(err)
	}
	if len(gs.known[SideFederation]) != 0 {
		t.Fatal("unauthorized discovery")
	}
	s.damage[pb.SubsystemReport_COMPUTER] = 300
	s.damage[pb.SubsystemReport_SENSORS] = 0
	if len(readScan(t, gs, &pb.ScanRequest{}).Cells) != 441 {
		t.Fatal("computer blocked scan")
	}
}

func TestScanOpponentVisibilityAndVoidKnowledge(t *testing.T) {
	gs, s := flight(t)
	if err := gs.AddPlayerToLobby("Khan", SideEmpire); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AssignShip("Khan", ""); err != nil {
		t.Fatal(err)
	}
	opponent := gs.ships["Khan"]
	opponent.pos = point{9, 11}
	gs.Galaxy[10][12] = galaxy.Sector{Object: galaxy.Planet, Void: true, Device: true}
	r := &pb.ScanRequest{}
	v := readScan(t, gs, r)
	if c := cell(v, 9, 11); c.Kind != pb.ScanCell_SHIP || c.Side != pb.Side_SIDE_EMPIRE || c.ShipName != "Dirk" {
		t.Fatal(c)
	}
	if len(gs.known[SideFederation]) != 0 {
		t.Fatal("hidden planet discovered")
	}
	opponent.cloaked = true
	s.device = true
	v = readScan(t, gs, r)
	if cell(v, 9, 11).Kind != pb.ScanCell_EMPTY || cell(v, 10, 12).Kind != pb.ScanCell_PLANET || !gs.known[SideFederation][point{10, 12}] {
		t.Fatal("incorrect visibility")
	}
	if len(gs.known[SideEmpire]) != 0 {
		t.Fatal("opponent learned planet")
	}
	s.device = false
	if cell(readScan(t, gs, r), 10, 12).Kind != pb.ScanCell_BLANK {
		t.Fatal("knowledge bypassed visibility")
	}
}

func TestCompass(t *testing.T) {
	for i, v := range []point{{3, 1}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}} {
		if got := compass(v); got != pb.Heading_EAST+pb.Heading(i) {
			t.Errorf("%v: %v", v, got)
		}
	}
}
