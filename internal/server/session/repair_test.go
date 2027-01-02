package session

import (
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

func TestRepairDurationUsesCappedAmountAndDocking(t *testing.T) {
	gs, s, _, _ := radioTeam(t)
	s.energy = 0
	s.damage[pb.SubsystemReport_SENSORS] = 200
	if amount, duration, ok := gs.planRepair(s, 200, false); !ok || amount != 200 || duration != 16 {
		t.Fatal(amount, duration)
	}
	s.dockAt = &point{11, 11}
	if amount, duration, ok := gs.planRepair(s, 200, false); !ok || amount != 200 || duration != 8 {
		t.Fatal(amount, duration)
	}
	if amount, duration, ok := gs.planRepair(s, 0, false); !ok || amount != 100 || duration != 4 {
		t.Fatal(amount, duration)
	}
	s.dockAt = nil
	s.damage[pb.SubsystemReport_SENSORS] = 25
	if amount, duration, ok := gs.planRepair(s, 1000, false); !ok || amount != 25 || duration != 2 {
		t.Fatal(amount, duration)
	}
	if amount, duration, ok := gs.planRepair(s, 0, true); !ok || amount != 25 || duration != 2 {
		t.Fatal(amount, duration)
	}
	if points := applyRepair(s, 50); points != 25 || s.damage[pb.SubsystemReport_SENSORS] != 0 || s.energy != 0 {
		t.Fatal(s, points)
	}
	if amount, duration, ok := gs.planRepair(s, 200, false); !ok || amount != 0 || duration != 0 {
		t.Fatal(amount, duration)
	}
}

func TestExplicitRepairPrecedesLifeSupportExpiry(t *testing.T) {
	gs, s, _, _ := radioTeam(t)
	s.energy = 0
	s.damage[pb.SubsystemReport_LIFE_SUPPORT] = 450
	s.lifeTicks = 5
	// Queue the repair one tick into the emergency. Its completion is
	// due on the same tick as the last reserve would otherwise run out.
	gs.advance()
	repair, err := gs.submitWeapon("Kirk", "life-support", &pb.RepairShipRequest{PlayerName: "Kirk", Work: &pb.RepairShipRequest_Amount{Amount: 50}})
	if err != nil {
		t.Fatal(err)
	}
	for range 4 {
		gs.advance()
	}
	if repair.weapon.result.(*pb.RepairShipResponse).CompletedTick != 5 || repair.weapon.result.(*pb.RepairShipResponse).PointsApplied != 50 || gs.ships["Kirk"] != s || s.damage[pb.SubsystemReport_LIFE_SUPPORT] != 250 || s.lifeTicks != 1 || s.energy != 0 {
		t.Fatal(s, gs.KillQueue)
	}
}

func TestDisabledShipCallsForHelpTowsDocksAndRepairs(t *testing.T) {
	gs, leader, disabled, _ := radioTeam(t)
	gs.rules.Subsystems.Repairs.Automatic = 0
	disabled.pos = point{9, 11}
	disabled.energy = 0
	disabled.damage[pb.SubsystemReport_WARP_ENGINES] = 360
	p := point{11, 12}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Planet, Owner: galaxy.FederationBase, Energy: 3000}
	receiver := listenFixture(t, gs, leader, t.Context())
	sendRadio(t, gs, "Spock", "rescue", pb.RadioRequest_DISTRESS, "")
	if event := takeRadio(t, receiver); event.GetDistress().GetWarpCondition() != pb.SubsystemReport_INOPERATIVE {
		t.Fatal(event)
	}
	if err := gs.attachTow(leader, "Kirk", "Nike"); err != nil {
		t.Fatal(err)
	}
	submit(t, gs, request("tow-to-planet", impulse, 1, 0))
	dock, err := gs.submitDock(dockRequest("resupply", "Spock", 11, 12))
	if err != nil {
		t.Fatal(err)
	}
	repair, err := gs.submitWeapon("Spock", "repair-all", &pb.RepairShipRequest{PlayerName: "Spock", Work: &pb.RepairShipRequest_All{All: true}})
	if err != nil {
		t.Fatal(err)
	}
	for range 17 {
		gs.advance()
	}
	if dock.err != nil || dock.supply.GetShipEnergyReceived() != 500 || repair.err != nil || repair.weapon.result.(*pb.RepairShipResponse).CompletedTick != 17 ||
		disabled.energy != 500 || disabled.damage[pb.SubsystemReport_WARP_ENGINES] != 0 {
		t.Fatal(dock.supply, dock.err, repair.err, repair.weapon.result, disabled)
	}
	gs.releaseTow(disabled)
	req := request("independent-move", warp, -2, 0)
	req.PlayerName = "Spock"
	moved := submit(t, gs, req)
	gs.advance()
	gs.advance()
	if moved.err != nil || moved.result.GetPosition().GetX() != 8 || disabled.energy != 484 {
		t.Fatal(moved.result, moved.err, disabled)
	}
}
