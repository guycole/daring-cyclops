package session

import (
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"github.com/guycole/daring-cyclops/internal/server/settings"
)

func torpedoFixture(t *testing.T) (*GameSession, *ship, *ship) {
	t.Helper()
	gs, shooter, target, _ := combatFixture(t)
	gs.rules.Torpedoes.Accuracy.Normal = 0
	gs.rules.Torpedoes.Accuracy.Damage = 0
	gs.rules.Torpedoes.Accuracy.Shield = 0
	gs.rules.Torpedoes.Misfire.Chance = 0
	gs.rules.Torpedoes.Deflection.Enabled = false
	gs.rules.Torpedoes.Impact = settings.DamageRange{Minimum: 200, Maximum: 200}
	target.pos = point{18, 11}
	return gs, shooter, target
}
func fireTorpedo(t *testing.T, gs *GameSession, id string, targets ...*pb.Position) *order {
	t.Helper()
	o, err := gs.submitWeapon("Kirk", id, &pb.TorpedoRequest{SessionId: "test", PlayerName: "Kirk", RequestId: id, Targets: targets})
	if err != nil {
		t.Fatal(err)
	}
	if o.err != nil {
		t.Fatal(o.err)
	}
	return o
}

func TestShieldsAndTransfer(t *testing.T) {
	gs, s, _ := torpedoFixture(t)
	s.cloaked = true
	r := &pb.ShieldRequest{Action: pb.ShieldRequest_UP}
	o, err := gs.submitWeapon("Kirk", "raise", r)
	if err != nil || o.err != nil || !s.shields || s.cloaked || s.energy != 4900 {
		t.Fatal(o, err)
	}
	again, err := gs.submitWeapon("Kirk", "raise", r)
	if err != nil || again != o || s.energy != 4900 {
		t.Fatal("duplicate shield cost", err)
	}
	s.energy = 0
	down, err := gs.setShields(s, &pb.ShieldRequest{Action: pb.ShieldRequest_DOWN})
	if err != nil || down.Raised || down.ShieldEnergy != 5000 {
		t.Fatal(down, err)
	}
	transfer, err := gs.setShields(s, &pb.ShieldRequest{Action: pb.ShieldRequest_TRANSFER, Units: -100})
	if err != nil || transfer.ShipEnergy != 100 || transfer.ShieldEnergy != 4900 {
		t.Fatal(transfer, err)
	}
}

func TestTorpedoFlightsReloadAndWarning(t *testing.T) {
	gs, s, target := torpedoFixture(t)
	aim := &pb.Position{X: 18, Y: 11}
	burst := fireTorpedo(t, gs, "burst", aim, aim)
	queued, err := gs.submitStatus("Kirk")
	if err != nil || queued.report != nil || s.stores.ready != 9 {
		t.Fatal(queued, err)
	}
	gs.advance()
	if s.stores.ready != 8 || len(gs.projectiles) != 2 {
		t.Fatal("second round not launched on tick one")
	}
	gs.advance()
	observer, err := gs.submitScan(&pb.ScanRequest{PlayerName: "Khan", X: new(int32(10))})
	if err != nil || observer.view == nil {
		t.Fatal(observer, err)
	}
	view := observer.view
	if c := cell(view, 14, 11); len(c.Torpedoes) != 1 || c.Torpedoes[0] != pb.Heading_EAST {
		t.Fatal(c)
	}
	warnings := gs.combatEvents(gs.players["Khan"], 0)
	if len(warnings.Events) != 1 || warnings.Events[0].IncomingBearing != pb.Heading_WEST || warnings.Events[0].IncomingRange != 6 {
		t.Fatal(warnings)
	}
	if len(gs.combatEvents(gs.players["Kirk"], 0).Events) != 0 {
		t.Fatal("warning disclosed to another player")
	}
	for range 3 {
		gs.advance()
	}
	if target.hullDamage != 400 || len(gs.projectiles) != 0 || queued.report != nil {
		t.Fatal(target.hullDamage, len(gs.projectiles), queued.report)
	}
	gs.advance()
	gs.advance()
	result := burst.weapon.result.(*pb.TorpedoResponse)
	if result.CompletedTick != 7 || result.Launched != 2 || queued.report.GetTick() != 7 || queued.report.GetTorpedoes().GetCurrent() != 8 {
		t.Fatal(result, queued.report)
	}
	if replay := fireTorpedo(t, gs, "burst", aim, aim); replay != burst || s.stores.ready != 8 {
		t.Fatal("retry launched a second burst")
	}
}

func TestTorpedoFriendlyFireBlackHolesAndWarp(t *testing.T) {
	gs, _, target := torpedoFixture(t)
	if err := gs.AddPlayerToLobby("Spock", SideFederation); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AssignShip("Spock", ""); err != nil {
		t.Fatal(err)
	}
	ally := gs.ships["Spock"]
	ally.pos = point{12, 11}
	ally.cloaked = true
	aim := &pb.Position{X: 18, Y: 11}
	fireTorpedo(t, gs, "friendly", aim)
	gs.advance()
	if ally.hullDamage != 200 || target.hullDamage != 0 {
		t.Fatal(ally.hullDamage, target.hullDamage)
	}
	for range 2 {
		gs.advance()
	}
	ally.transit = warp
	gs.Galaxy[13][11].Void = true
	gs.Galaxy[14][11].Object = galaxy.BlackHole
	fireTorpedo(t, gs, "hole", aim)
	gs.advance()
	gs.advance()
	if ally.hullDamage != 200 || target.hullDamage != 0 || len(gs.projectiles) != 0 {
		t.Fatal("warp ship intercepted or black hole failed to absorb")
	}
	events := gs.combatEvents(gs.players["Kirk"], 0)
	if events.Events[len(events.Events)-1].Outcome != pb.CombatEvent_ABSORBED {
		t.Fatal(events)
	}
}

func TestMisfireAndNovaCascade(t *testing.T) {
	gs, s, _ := torpedoFixture(t)
	gs.rules.Torpedoes.Misfire.Chance = 100
	gs.rules.Torpedoes.Misfire.DamageChance = 100
	gs.rules.Torpedoes.Misfire.MinDamage = 100
	gs.rules.Torpedoes.Misfire.MaxDamage = 100
	gs.rules.Novas.Ignition = 100
	gs.Galaxy[12][11].Object = galaxy.Star
	gs.Galaxy[13][12].Object = galaxy.Star
	gs.Galaxy[14][13].Object = galaxy.Star
	aim := &pb.Position{X: 18, Y: 11}
	o := fireTorpedo(t, gs, "misfire", aim, aim)
	if s.stores.ready != 9 || s.damage[pb.SubsystemReport_TORPEDO_TUBES] != 100 {
		t.Fatal("misfire state")
	}
	gs.advance()
	if gs.Galaxy[12][11].Object != galaxy.BlackHole || gs.Galaxy[13][12].Object != galaxy.Star {
		t.Fatal("first nova timing")
	}
	gs.advance()
	if gs.Galaxy[13][12].Object != galaxy.BlackHole || gs.Galaxy[14][13].Object != galaxy.Star {
		t.Fatal("second nova timing")
	}
	gs.advance()
	gs.advance()
	r := o.weapon.result.(*pb.TorpedoResponse)
	if !r.Misfired || r.Launched != 1 || r.CompletedTick != 4 || gs.Galaxy[14][13].Object != galaxy.BlackHole {
		t.Fatal(r)
	}
}

func TestGateOutageEventsRespectVoidVisibility(t *testing.T) {
	gs, s, _ := torpedoFixture(t)
	p := point{12, 11}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Gate, Void: true, Integrity: 550, Discovered: true}
	gs.gates = []point{p}
	s.device = true
	gs.rules.Stargates.TorpedoDamage = settings.DamageRange{Minimum: 100, Maximum: 100}
	fireTorpedo(t, gs, "gate", p.proto())
	gs.advance()
	if gs.Galaxy[p.x][p.y].Integrity != 475 {
		t.Fatal(gs.Galaxy[p.x][p.y])
	}
	gs.advance()
	reports := gs.combatEvents(gs.players["Kirk"], 0)
	var gates []pb.CombatEvent_Outcome
	for _, event := range reports.Events {
		switch event.Outcome {
		case pb.CombatEvent_GATE_DISABLED, pb.CombatEvent_GATE_RESTORED:
			gates = append(gates, event.Outcome)
		}
	}
	if len(gates) != 2 || gates[0] != pb.CombatEvent_GATE_DISABLED || gates[1] != pb.CombatEvent_GATE_RESTORED {
		t.Fatal(reports)
	}
	for _, event := range gs.combatEvents(gs.players["Khan"], 0).Events {
		if event.Outcome == pb.CombatEvent_GATE_DISABLED || event.Outcome == pb.CombatEvent_GATE_RESTORED {
			t.Fatal("hidden gate status exposed")
		}
	}
}
