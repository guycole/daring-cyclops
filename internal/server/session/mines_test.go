package session

import (
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"google.golang.org/grpc/status"
)

func TestDropMineAndRecoverOnImpulse(t *testing.T) {
	gs, s, _ := torpedoFixture(t)
	s.profile = "miner"
	s.stores.mines = 10
	s.cloaked = true
	req := &pb.DropMineRequest{SessionId: "test", PlayerName: "Kirk", RequestId: "mine", Relative: true, Destination: &pb.Position{X: 1}}
	o, err := gs.submitWeapon("Kirk", "mine", req)
	if err != nil || o.err != nil {
		t.Fatal(o, err)
	}
	origin := s.pos
	gs.advance()
	if gs.mines[origin] || s.stores.mines != 10 {
		t.Fatal("deployed before impulse completed")
	}
	gs.advance()
	result := o.weapon.result.(*pb.DropMineResponse)
	if !gs.mines[origin] || result.GetMinePosition().GetX() != 10 || s.stores.mines != 9 || !s.cloaked || s.redUntil != 0 || s.pos != (point{11, 11}) || gs.mineSources[origin].player != "Kirk" {
		t.Fatal(s, result)
	}
	if replay, err := gs.submitWeapon("Kirk", "mine", req); err != nil || replay != o {
		t.Fatal(err)
	}
	submit(t, gs, request("retrieve", impulse, -1, 0))
	gs.advance()
	gs.advance()
	if gs.mines[origin] || s.stores.mines != 10 || s.hullDamage != 0 {
		t.Fatal("Miner failed to recover mine")
	}
	full := point{9, 11}
	gs.placeMine(full, combatSource{})
	submit(t, gs, request("discard", impulse, -1, 0))
	gs.advance()
	gs.advance()
	if gs.mines[full] || s.stores.mines != 10 || s.hullDamage != 0 {
		t.Fatal("full Miner failed to discard mine")
	}
}

func TestWarpCrossesMineAndContactDetonates(t *testing.T) {
	gs, s, _ := torpedoFixture(t)
	middle := point{11, 11}
	end := point{12, 11}
	gs.placeMine(middle, combatSource{})
	gs.placeMine(end, combatSource{})
	gs.rules.Mines.Chance = 0
	submit(t, gs, request("warp", warp, 2, 0))
	gs.advance()
	gs.advance()
	if !gs.mines[middle] || gs.mines[end] || s.hullDamage != 200 {
		t.Fatal(gs.mines, s.hullDamage)
	}
}

func TestGateMineBeforeQueuedShields(t *testing.T) {
	gs, s, enemy := torpedoFixture(t)
	enemy.pos = point{19, 19}
	src, dst, exit := point{11, 11}, point{15, 11}, point{16, 11}
	for _, p := range []point{src, dst} {
		gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Gate, Integrity: 1000, Energy: 1000}
	}
	gs.gates = []point{src, dst}
	gs.placeMine(exit, gs.sourceAtLaunch("Khan"))
	move := submit(t, gs, request("gate", gate, 0, 0))
	shields, err := gs.submitWeapon("Kirk", "up", &pb.ShieldRequest{Action: pb.ShieldRequest_UP})
	if err != nil || shields.err != nil {
		t.Fatal(shields, err)
	}
	gs.advance()
	gs.advance()
	if move.result.GetPosition().GetX() != 16 || s.hullDamage != 200 || !s.shields || gs.mines[exit] || gs.scores["Khan"].damage != 100 {
		t.Fatal(move.result, s.hullDamage, s.shields, gs.scores)
	}
}

func TestLethalMineCompletesArrivalAndCancelsNextCommand(t *testing.T) {
	gs, s, _ := torpedoFixture(t)
	s.hullDamage = 2490
	gs.placeMine(point{11, 11}, gs.sourceAtLaunch("Khan"))
	arrival := submit(t, gs, request("into-mine", impulse, 1, 0))
	queued, err := gs.submitWeapon("Kirk", "up", &pb.ShieldRequest{Action: pb.ShieldRequest_UP})
	if err != nil {
		t.Fatal(err)
	}
	gs.advance()
	gs.advance()
	if !arrival.result.GetDestroyed() || s.hullDamage != 2500 || gs.ships["Kirk"] != nil || len(gs.KillQueue) != 1 ||
		status.Convert(queued.err).Details()[0].(*pb.WeaponOrderFailure).Reason != pb.WeaponOrderFailure_CANCELLED {
		t.Fatal(arrival.result, queued.err, gs.KillQueue)
	}
}
