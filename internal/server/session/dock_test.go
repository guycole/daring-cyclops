package session

import (
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func dockRequest(id, player string, x, y int32) *pb.DockShipRequest {
	return &pb.DockShipRequest{SessionId: "test", PlayerName: player, RequestId: id, Installation: &pb.Position{X: x, Y: y}}
}

func TestDockRepairsSupplyWithoutCreatingEnergy(t *testing.T) {
	gs, s := flight(t)
	tile := &gs.Galaxy[11][12]
	*tile = galaxy.Sector{Object: galaxy.Planet, Owner: galaxy.FederationBase, Energy: 800}
	s.energy = 0
	s.shieldEnergy -= 50
	s.stores.ready = 0
	s.lifeTicks = 1
	s.damage[pb.SubsystemReport_LIFE_SUPPORT] = 400
	req := dockRequest("rescue", "Kirk", 11, 12)
	o, err := gs.submitDock(req)
	if err != nil || o.err != nil {
		t.Fatal(o, err)
	}
	r := o.supply
	if r.ShipEnergyReceived != 500 || r.ShieldEnergyReceived != 50 || r.TorpedoesReceived != 2 || tile.Energy != 50 {
		t.Fatal(r, tile)
	}
	if repeat, err := gs.submitDock(req); err != nil || repeat != o || tile.Energy != 50 {
		t.Fatal("duplicate docking", err)
	}
	conflicting := dockRequest("rescue", "Kirk", 11, 11)
	if _, err := gs.submitDock(conflicting); status.Code(err) != codes.AlreadyExists {
		t.Fatal(err)
	}
	gs.advance()
	if !report(t, gs).Docked || s.lifeTicks != gs.rules.Subsystems.LifeSupport.Ticks || tile.Energy != 75 || s.energy != 500 || s.shieldEnergy != 5000 {
		t.Fatal(report(t, gs), tile)
	}
	submit(t, gs, request("depart", impulse, -1, 0))
	if s.dockAt != nil {
		t.Fatal("departure left ship docked")
	}
}

func TestDockRunsAfterMovementAndBeforeStatus(t *testing.T) {
	gs, s := flight(t)
	gs.Galaxy[13][11] = galaxy.Sector{Object: galaxy.FederationBase, Energy: 1000, Shields: 990}
	s.energy = 400
	submit(t, gs, request("approach", warp, 2, 0))
	o, err := gs.submitDock(dockRequest("dock", "Kirk", 13, 11))
	if err != nil || o.supply != nil {
		t.Fatal(o, err)
	}
	next, err := gs.submitStatus("Kirk")
	if err != nil {
		t.Fatal(err)
	}
	gs.advance()
	gs.advance()
	if o.err != nil || o.supply.CompletedTick != 2 || o.supply.ShipEnergyReceived != 1000 || next.report.Energy.Current != 1384 || !next.report.Docked {
		t.Fatal(o.supply, o.err, next.report)
	}
	if gs.Galaxy[13][11].Energy != 100 || gs.Galaxy[13][11].Shields != 1000 {
		t.Fatal(gs.Galaxy[13][11])
	}
}

func TestCompetingDocksAndFlagshipMagazinePriority(t *testing.T) {
	gs, scout := flight(t)
	if err := gs.AddPlayerToLobby("Spock", SideFederation); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AssignShip("Spock", "Lotus"); err != nil {
		t.Fatal(err)
	}
	flagship := gs.ships["Spock"]
	flagship.pos = point{11, 10}
	flagship.stores = ammunition{ready: 4, reserveTorpedoes: 30, reserveMines: 49}
	scout.stores.ready = 0
	gs.Galaxy[11][11] = galaxy.Sector{Object: galaxy.FederationBase, Energy: 1100}
	first, err := gs.submitDock(dockRequest("flagship", "Spock", 11, 11))
	if err != nil || first.err != nil || first.supply.TorpedoesReceived != 6 || first.supply.ReserveTorpedoesReceived != 4 || first.supply.ReserveMinesReceived != 1 {
		t.Fatal(first, err)
	}
	second, err := gs.submitDock(dockRequest("scout", "Kirk", 11, 11))
	if err != nil || second.err != nil || second.supply.TorpedoesReceived != 0 || gs.Galaxy[11][11].Energy != 0 {
		t.Fatal(second, err)
	}
}

func TestDockRejectsHiddenHostileAndCloaked(t *testing.T) {
	gs, s := flight(t)
	p := point{11, 11}
	for i, tile := range []galaxy.Sector{
		{Object: galaxy.EmpireBase, Energy: 5000},
		{Object: galaxy.Planet, Energy: 5000},
		{Object: galaxy.FederationBase, Energy: 5000, Void: true},
	} {
		gs.Galaxy[p.x][p.y] = tile
		_, err := gs.resupply(s, dockRequest("bad", "Kirk", 11, 11))
		if status.Convert(err).Details()[0].(*pb.DockFailure).Reason != pb.DockFailure_UNAVAILABLE || gs.Galaxy[p.x][p.y] != tile || s.dockAt != nil {
			t.Fatal(i, err)
		}
	}
	s.cloaked = true
	_, err := gs.resupply(s, dockRequest("bad", "Kirk", 11, 11))
	if status.Convert(err).Details()[0].(*pb.DockFailure).Reason != pb.DockFailure_CLOAKED {
		t.Fatal(err)
	}
}
