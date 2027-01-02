package session

import (
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestTransferAmounts(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		requested, available, room int64
		loss                       int
		sent, received             int64
	}{
		{"normal", 1000, 2000, 2000, 10, 1000, 900},
		{"recipient limit", 1000, 2000, 50, 10, 56, 50},
		{"donor limit", 1000, 500, 1000, 10, 500, 450},
		{"full", 1000, 500, 0, 10, 0, 0},
		{"too little", 1, 10, 10, 10, 0, 0},
		{"lossless", 400, 500, 500, 0, 400, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sent, received := transferAmounts(tc.requested, tc.available, tc.room, tc.loss)
			if sent != tc.sent || received != tc.received {
				t.Fatalf("sent %d and received %d", sent, received)
			}
		})
	}
}

func TestAdjacentAlly(t *testing.T) {
	gs, actor := flight(t)
	if err := gs.AddPlayerToLobby("Spock", SideFederation); err != nil {
		t.Fatal(err)
	}
	name, err := gs.AssignShip("Spock", "Lotus")
	if err != nil {
		t.Fatal(err)
	}
	target := gs.ships["Spock"]
	target.pos = actor.pos.add(point{1, 1})
	if gs.adjacentAlly("Kirk", name) != target {
		t.Fatal("adjacent ally not found")
	}
	target.transit = warp
	if gs.adjacentAlly("Kirk", name) != nil {
		t.Fatal("warp contact disclosed")
	}
	target.transit = impulse
	target.cloaked = true
	if gs.adjacentAlly("Kirk", name) != nil {
		t.Fatal("cloaked contact disclosed")
	}
	target.cloaked = false
	gs.Galaxy[target.pos.x][target.pos.y].Void = true
	if gs.adjacentAlly("Kirk", name) != nil {
		t.Fatal("Void contact disclosed")
	}
	actor.device = true
	if gs.adjacentAlly("Kirk", name) != target {
		t.Fatal("equipped ship could not find ally")
	}
}

func TestReleaseFlagshipDocking(t *testing.T) {
	gs, visitor := flight(t)
	if err := gs.AddPlayerToLobby("Spock", SideFederation); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AssignShip("Spock", "Lotus"); err != nil {
		t.Fatal(err)
	}
	visitor.dockCarrier = gs.ships["Spock"]
	if !visitor.isDocked() {
		t.Fatal("visitor must be docked")
	}
	gs.RemovePlayer("Spock")
	if visitor.isDocked() {
		t.Fatal("visitor still docked after departure")
	}
}

func TestQueuedTransferRescuesDisabledShip(t *testing.T) {
	gs, sender := flight(t)
	if err := gs.AddPlayerToLobby("Spock", SideFederation); err != nil {
		t.Fatal(err)
	}
	name, err := gs.AssignShip("Spock", "")
	if err != nil {
		t.Fatal(err)
	}
	recipient := gs.ships["Spock"]
	recipient.pos = point{13, 12}
	recipient.energy = 0
	submit(t, gs, request("get-closer", warp, 2, 0))
	req := &pb.TransferEnergyRequest{SessionId: "test", PlayerName: "Kirk", RecipientShipName: name, EnergyRequested: 1000, RequestId: "rescue"}
	waiting, err := gs.submitTransfer(req)
	if err != nil || recipient.energy != 0 {
		t.Fatal(waiting, err)
	}
	gs.advance()
	gs.advance()
	if waiting.err != nil || waiting.delivered.GetEnergyDebited() != 1000 || waiting.delivered.GetCompletedTick() != 2 || recipient.energy != 900 || sender.energy != 3984 {
		t.Fatal(waiting.delivered, waiting.err, sender.energy, recipient.energy)
	}
	again, err := gs.submitTransfer(req)
	if again != waiting || err != nil || recipient.energy != 900 {
		t.Fatal("retry charged twice", err)
	}
	if _, err := gs.submitDock(dockRequest("rescue", "Kirk", 13, 12)); status.Code(err) != codes.AlreadyExists {
		t.Fatal(err)
	}
	r, err := gs.submitStatus("Spock")
	if err != nil || r.report == nil || r.report.Disabled || r.report.Energy.Current != 900 {
		t.Fatal(r, err)
	}
	move, err := gs.submit(&pb.MoveShipRequest{SessionId: "test", PlayerName: "Spock", RequestId: "depart", Mode: impulse, Relative: true, Destination: &pb.Position{Y: 1}})
	if err != nil {
		t.Fatal(err)
	}
	gs.advance()
	gs.advance()
	if move.err != nil || recipient.pos != (point{13, 13}) || recipient.energy != 896 {
		t.Fatal(move.err, recipient)
	}
}

func TestFlagshipDockDebitsFleetReserves(t *testing.T) {
	gs, visitor := flight(t)
	visitor.profile = "miner"
	visitor.pos = point{10, 11}
	visitor.energy = 0
	visitor.shieldEnergy = 200
	visitor.stores = ammunition{ready: 1, mines: 4}
	visitor.lifeTicks = 1
	if err := gs.AddPlayerToLobby("Spock", SideFederation); err != nil {
		t.Fatal(err)
	}
	name, err := gs.AssignShip("Spock", "Lotus")
	if err != nil {
		t.Fatal(err)
	}
	carrier := gs.ships["Spock"]
	carrier.pos = point{11, 11}
	carrier.energy = 2500
	carrier.stores = ammunition{ready: 7, reserveTorpedoes: 12, reserveMines: 3}
	req := &pb.DockShipRequest{SessionId: "test", PlayerName: "Kirk", FlagshipName: name, RequestId: "fleet"}
	o, err := gs.submitDock(req)
	if err != nil || o.err != nil || o.supply.GetShipEnergyReceived() != 500 || o.supply.GetTorpedoesReceived() != 4 || o.supply.GetMinesReceived() != 3 {
		t.Fatal(o, err)
	}
	if carrier.energy != 2000 || carrier.stores.ready != 7 || carrier.stores.reserveTorpedoes != 8 || carrier.stores.reserveMines != 0 || visitor.shieldEnergy != 200 || visitor.lifeTicks != 5 {
		t.Fatal(carrier, visitor)
	}
	if r := gs.shipReport("Spock", carrier); !r.YellowAlert {
		t.Fatal(r)
	}
	if repeat, err := gs.submitDock(req); err != nil || repeat != o || carrier.energy != 2000 {
		t.Fatal(err)
	}
	if r := report(t, gs); !r.Docked || r.Disabled || r.Mines.Current != 7 {
		t.Fatal(r)
	}
	_, err = gs.submit(&pb.MoveShipRequest{SessionId: "test", PlayerName: "Spock", RequestId: "move", Mode: impulse, Relative: true, Destination: &pb.Position{Y: 1}})
	if err != nil || visitor.isDocked() {
		t.Fatal("Flagship departure left visitor docked", err)
	}
}
