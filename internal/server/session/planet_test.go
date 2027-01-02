package session

import (
	"bytes"
	"net"
	"strings"
	"time"

	cli "github.com/guycole/daring-cyclops/internal/client/session"
	"google.golang.org/grpc"
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"google.golang.org/grpc/status"
)

func planetOrder(t *testing.T, gs *GameSession, name, id string, p point, action pb.PlanetActionRequest_Action) *order {
	t.Helper()
	o, err := gs.submitWeapon(name, id, &pb.PlanetActionRequest{SessionId: gs.ID, PlayerName: name, RequestId: id, Planet: p.proto(), Action: action})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestCaptureDockAndBuildStarbase(t *testing.T) {
	gs, s, enemy, _ := combatFixture(t)
	enemy.pos = point{26, 27}
	p := point{11, 11}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Planet, Device: true, Energy: 100}
	s.energy = 1000
	capture := planetOrder(t, gs, "Kirk", "capture", p, pb.PlanetActionRequest_CAPTURE)
	dock, err := gs.submitDock(dockRequest("dock", "Kirk", 11, 11))
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		gs.advance()
	}
	if gs.Galaxy[p.x][p.y].Owner != galaxy.Empty || dock.supply != nil {
		t.Fatal("capture executed too soon")
	}
	gs.advance()
	result := capture.weapon.result.(*pb.PlanetActionResponse)
	if result.CompletedTick != 5 || !result.DeviceDiscovered || !s.device || gs.Galaxy[p.x][p.y].Device || result.PointsAwardedTenths != 500 ||
		dock.err != nil || dock.supply.GetShipEnergyReceived() != 175 || !s.isDocked() {
		t.Fatal(result, dock.err, dock.supply)
	}
	if again := planetOrder(t, gs, "Kirk", "capture", p, pb.PlanetActionRequest_CAPTURE); again != capture {
		t.Fatal("retry did not reuse capture result")
	}
	for i, want := range []int64{250, 500, 750, 1000, 2500} {
		o := planetOrder(t, gs, "Kirk", string(rune('a'+i)), p, pb.PlanetActionRequest_BUILD)
		for range 5 {
			gs.advance()
		}
		if o.err != nil {
			t.Fatal(o.err)
		}
		r := o.weapon.result.(*pb.PlanetActionResponse)
		if r.PointsAwardedTenths != want || r.Starbase != (i == 4) {
			t.Fatal(r)
		}
	}
	tile := gs.Galaxy[p.x][p.y]
	if tile.Object != galaxy.FederationBase || tile.Shields != 1000 || tile.Energy != 625 || gs.scores["Kirk"].objectives != 5500 {
		t.Fatal(tile, gs.scores)
	}
}

func TestRegularAndFinalDefenseUseCorrectAllegiance(t *testing.T) {
	gs, s, enemy, _ := combatFixture(t)
	enemy.pos = point{26, 27}
	p := point{11, 11}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Planet, Owner: galaxy.EmpireBase, Builds: 3, Energy: 1000}
	// The tick-four cycle schedules tick eight after CAPTURE has reserved it.
	gs.startDefenses()
	capture := planetOrder(t, gs, "Kirk", "capture", p, pb.PlanetActionRequest_CAPTURE)
	if s.energy != 4850 {
		t.Fatal(s.energy)
	}
	for range 8 {
		gs.advance()
	}
	result := capture.weapon.result.(*pb.PlanetActionResponse)
	tile := gs.Galaxy[p.x][p.y]
	if result.CompletedTick != 8 || result.EnergyDebited != 150 || tile.Owner != galaxy.FederationBase || tile.Builds != 0 || tile.Energy != 920 {
		t.Fatal(result, tile)
	}
	feed := gs.combatEvents(gs.players["Khan"], 0)
	if len(feed.Events) != 2 || feed.Events[0].Tick != 4 || feed.Events[1].Tick != 8 || !feed.Events[1].Installation.FinalShot ||
		feed.Events[1].Installation.Side != pb.Side_SIDE_EMPIRE || feed.Events[1].Installation.Builds != 3 || feed.Events[1].Installation.Power != 140 {
		t.Fatal(feed)
	}
}

func TestFinalDefenseCanDestroyCaptorWithoutUndoingCapture(t *testing.T) {
	gs, s, enemy, _ := combatFixture(t)
	enemy.pos = point{26, 27}
	p := point{11, 11}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Planet, Device: true}
	gs.rules.Planets.Recharge = 10
	s.hullDamage = 2499
	o := planetOrder(t, gs, "Kirk", "capture", p, pb.PlanetActionRequest_CAPTURE)
	for range 5 {
		gs.advance()
	}
	result := o.weapon.result.(*pb.PlanetActionResponse)
	if !result.ShipDestroyed || !result.DeviceDiscovered || gs.ships["Kirk"] != nil || len(gs.KillQueue) != 1 ||
		gs.Galaxy[p.x][p.y].Owner != galaxy.FederationBase || gs.Galaxy[p.x][p.y].Device || gs.scores["Kirk"].objectives != 500 {
		t.Fatal(result, gs.KillQueue, gs.Galaxy[p.x][p.y])
	}
}

func TestTwoConversionsCompeteForLastBaseSlot(t *testing.T) {
	gs, _, enemy, _ := combatFixture(t)
	enemy.pos = point{26, 27}
	gs.rules.Construction.MaxBases = 2
	if err := gs.AddPlayerToLobby("Spock", SideFederation); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AssignShip("Spock", ""); err != nil {
		t.Fatal(err)
	}
	gs.ships["Spock"].pos = point{19, 19}
	a, b := point{11, 11}, point{20, 20}
	for _, p := range []point{a, b} {
		gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Planet, Owner: galaxy.FederationBase, Builds: 4, Energy: 25}
	}
	winner := planetOrder(t, gs, "Kirk", "one", a, pb.PlanetActionRequest_BUILD)
	loser := planetOrder(t, gs, "Spock", "two", b, pb.PlanetActionRequest_BUILD)
	for range 5 {
		gs.advance()
	}
	if gs.baseCount(SideFederation) != 2 || !winner.weapon.result.(*pb.PlanetActionResponse).Starbase || gs.Galaxy[a.x][a.y].Energy != 150 ||
		status.Convert(loser.err).Details()[0].(*pb.WeaponOrderFailure).Reason != pb.WeaponOrderFailure_BASE_LIMIT || gs.Galaxy[b.x][b.y].Builds != 4 ||
		gs.scores["Spock"].objectives != 0 {
		t.Fatal(winner.err, loser.err)
	}
	enemy.pos = point{15, 11}
	gs.advance()
	gs.defenseCycle(true)
	if gs.Galaxy[a.x][a.y].Energy != 0 || gs.Galaxy[a.x][a.y].Shields != 1000 || enemy.hullDamage == 0 {
		t.Fatal(gs.Galaxy[a.x][a.y], enemy)
	}
}

func TestRegularDefensesCanPreventCapture(t *testing.T) {
	gs, s, enemy, _ := combatFixture(t)
	enemy.pos = point{26, 27}
	p := point{11, 11}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Planet, Energy: 1000, Device: true}
	gs.rules.Planets.NeutralActivation = 100
	gs.startDefenses()
	s.hullDamage = 2499
	o := planetOrder(t, gs, "Kirk", "capture", p, pb.PlanetActionRequest_CAPTURE)
	for range 5 {
		gs.advance()
	}
	tile := gs.Galaxy[p.x][p.y]
	if status.Convert(o.err).Details()[0].(*pb.WeaponOrderFailure).Reason != pb.WeaponOrderFailure_CANCELLED ||
		tile.Owner != galaxy.Empty || !tile.Device || gs.scores["Kirk"].objectives != 0 || gs.ships["Kirk"] != nil {
		t.Fatal(o.err, tile)
	}
}

func TestCaptureObservesLatestFortificationsWithoutRepricing(t *testing.T) {
	gs, s, enemy, _ := combatFixture(t)
	enemy.pos = point{26, 27}
	p := point{11, 11}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Planet, Owner: galaxy.EmpireBase, Builds: 1, Energy: 500}
	o := planetOrder(t, gs, "Kirk", "capture", p, pb.PlanetActionRequest_CAPTURE)
	if err := gs.schedule(2, func() { gs.Galaxy[p.x][p.y].Builds = 2 }); err != nil {
		t.Fatal(err)
	}
	for range 6 {
		gs.advance()
	}
	if result := o.weapon.result.(*pb.PlanetActionResponse); result.EnergyDebited != 50 || result.CompletedTick != 6 || s.energy != 4950 {
		t.Fatal(result)
	}
	events := gs.combatEvents(gs.players["Kirk"], 0)
	if len(events.Events) != 1 || events.Events[0].Installation.Power != 110 || events.Events[0].Installation.Builds != 2 {
		t.Fatal(events)
	}
}

func TestVoidDefenseDoesNotRevealInstallation(t *testing.T) {
	gs, s, enemy, _ := combatFixture(t)
	enemy.pos = point{26, 27}
	p := point{11, 11}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Planet, Void: true, Device: true, Energy: 500}
	inaccessible := planetOrder(t, gs, "Kirk", "hidden", p, pb.PlanetActionRequest_CAPTURE)
	if status.Convert(inaccessible.err).Details()[0].(*pb.WeaponOrderFailure).Reason != pb.WeaponOrderFailure_UNAVAILABLE {
		t.Fatal(inaccessible.err)
	}
	s.device = true
	o := planetOrder(t, gs, "Kirk", "visible", p, pb.PlanetActionRequest_CAPTURE)
	for range 5 {
		gs.advance()
	}
	if o.weapon.result.(*pb.PlanetActionResponse).DeviceDiscovered || !gs.Galaxy[p.x][p.y].Device {
		t.Fatal("equipped captor claimed device")
	}
	feed := gs.combatEvents(gs.players["Khan"], 0)
	if len(feed.Events) != 1 || feed.Events[0].Installation != nil || feed.Events[0].Target == nil {
		t.Fatal(feed)
	}
}

func TestCaptureAndBuildThroughCLI(t *testing.T) {
	gs, ship, enemy, _ := combatFixture(t)
	enemy.pos = point{26, 27}
	gs.rules.Simulation.Interval = 5 * time.Millisecond
	gs.rules.Planets.NeutralActivation = 0
	p := point{11, 11}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Planet, Energy: 1000, Device: true}
	ship.energy = 4000
	registry := NewRegistry()
	registry.sessions[gs.ID] = gs
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	pb.RegisterSessionServiceServer(server, NewService(registry))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	t.Cleanup(registry.Close)
	gs.mu.Lock()
	gs.startClock()
	gs.mu.Unlock()
	args := []string{"-server", listener.Addr().String(), "-session", gs.ID, "-player", "Kirk", "-x", "11", "-y", "11"}
	var out, errOut bytes.Buffer
	if err := cli.RunPlanetAction(t.Context(), "capture", args, &out, &errOut); err != nil || !strings.Contains(out.String(), "device discovered") {
		t.Fatal(out.String(), errOut.String(), err)
	}
	out.Reset()
	if err := cli.RunDock(t.Context(), args, &out, &errOut); err != nil || !strings.Contains(out.String(), "500 ship energy") {
		t.Fatal(out.String(), errOut.String(), err)
	}
	out.Reset()
	if err := cli.RunPlanetAction(t.Context(), "build", args, &out, &errOut); err != nil || !strings.Contains(out.String(), "fortified to level 1") {
		t.Fatal(out.String(), errOut.String(), err)
	}
	out.Reset()
	if err := cli.RunMinesAndScores(t.Context(), "scores", []string{"-server", listener.Addr().String(), "-session", gs.ID}, &out, &errOut); err != nil || !strings.Contains(out.String(), "objectives 75.0") {
		t.Fatal(out.String(), errOut.String(), err)
	}
}
