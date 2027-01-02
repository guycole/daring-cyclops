package session

import (
	"bytes"
	"net"
	"strings"
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	clientcfg "github.com/guycole/daring-cyclops/internal/client"
	cli "github.com/guycole/daring-cyclops/internal/client/session"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"
)

func combatFixture(t *testing.T) (*GameSession, *ship, *ship, string) {
	t.Helper()
	gs, attacker := flight(t)
	rules := *gs.rules
	rules.Phasers.Attenuation.Minimum = 90
	rules.Phasers.Attenuation.Maximum = 90
	rules.Phasers.Overheating.Enabled = false
	rules.Subsystems.CriticalHits.Threshold = 10000
	gs.rules = &rules
	if err := gs.AddPlayerToLobby("Khan", SideEmpire); err != nil {
		t.Fatal(err)
	}
	name, err := gs.AssignShip("Khan", "")
	if err != nil {
		t.Fatal(err)
	}
	target := gs.ships["Khan"]
	target.pos = point{12, 11}
	return gs, attacker, target, name
}

func fireOrder(t *testing.T, gs *GameSession, id, name string) *order {
	t.Helper()
	o, err := gs.submitPhaser(&pb.FirePhaserRequest{SessionId: "test", PlayerName: "Kirk", RequestId: id, Target: &pb.FirePhaserRequest_ShipName{ShipName: name}})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestPhaserDamageCooldownAndQuitOrder(t *testing.T) {
	gs, attacker, target, name := combatFixture(t)
	target.hullDamage = 0
	first := fireOrder(t, gs, "first", name)
	if first.err != nil || first.fired.GetEvent().GetHullDamage() != 324 || attacker.energy != 4800 || target.hullDamage != 324 || first.fired.BankReadyTick != 4 {
		t.Fatal(first.err, first.fired, attacker.energy, target.hullDamage)
	}
	if repeat := fireOrder(t, gs, "first", name); repeat != first || gs.lastCombatID != 1 {
		t.Fatal("duplicate shot")
	}
	fireOrder(t, gs, "second", name)
	third := fireOrder(t, gs, "third", name)
	queuedStatus, err := gs.submitStatus("Kirk")
	if err != nil {
		t.Fatal(err)
	}
	quit := &order{quitPlayer: "Kirk", done: make(chan struct{})}
	attacker.queue = append(attacker.queue, quit)
	for range 3 {
		gs.advance()
	}
	if third.fired != nil || queuedStatus.report != nil || attacker.energy != 4600 {
		t.Fatal("bank wait released early")
	}
	gs.advance()
	if third.fired.GetEvent().GetTick() != 4 || queuedStatus.report.GetEnergy().GetCurrent() != 4400 || attacker.redUntil != 19 || target.redUntil != 19 {
		t.Fatal(third.fired, third.err, queuedStatus.report)
	}
	if status.Convert(quit.err).Details()[0].(*pb.QuitFailure).Reason != pb.QuitFailure_RED_ALERT || gs.ships["Kirk"] == nil {
		t.Fatal(quit.err)
	}
}

func TestPhaserShieldDamageAndVisibility(t *testing.T) {
	gs, attacker, target, name := combatFixture(t)
	if err := gs.AddPlayerToLobby("Observer", SideFederation); err != nil {
		t.Fatal(err)
	}
	target.shields = true
	attacker.shields = true
	attacker.device = true
	gs.Galaxy[target.pos.x][target.pos.y].Void = true
	o := fireOrder(t, gs, "shielded", name)
	if o.err != nil || o.fired.GetEnergyDebited() != 400 || o.fired.GetEvent().GetShieldEnergyLost() != 122 ||
		o.fired.GetEvent().GetHullDamage() != 0 || target.shieldEnergy != 4878 || attacker.shieldEnergy != 5000 || !attacker.shields {
		t.Fatal(o.err, o.fired)
	}
	events := gs.combatEvents(gs.players["Observer"], 0)
	if len(events.Events) != 1 || events.Events[0].Attacker == nil || events.Events[0].Target != nil || events.Events[0].HullDamage != nil || events.Events[0].ShieldFractionRemaining != nil {
		t.Fatal(events)
	}
	if len(gs.combatEvents(gs.players["Observer"], events.LatestId).Events) != 0 {
		t.Fatal("cursor replayed event")
	}
}

func TestPhaserRejectsFriendlyAndRechecksCloak(t *testing.T) {
	gs, attacker, target, name := combatFixture(t)
	friendName := gs.FederationSlots[gs.players["Kirk"].shipSlotIndex].ShipName
	refused := fireOrder(t, gs, "friendly", friendName)
	if status.Convert(refused.err).Details()[0].(*pb.PhaserFailure).Reason != pb.PhaserFailure_FRIENDLY || attacker.energy != 5000 || gs.lastCombatID != 0 {
		t.Fatal(refused.err)
	}
	fireOrder(t, gs, "a", name)
	fireOrder(t, gs, "b", name)
	waiting := fireOrder(t, gs, "c", name)
	target.cloaked = true
	for range 4 {
		gs.advance()
	}
	if status.Convert(waiting.err).Details()[0].(*pb.PhaserFailure).Reason != pb.PhaserFailure_UNAVAILABLE || waiting.fired != nil || gs.lastCombatID != 2 || attacker.energy != 4600 {
		t.Fatal(waiting.err, waiting.fired)
	}
}

func TestPhaserKillsThroughNormalKillQueue(t *testing.T) {
	gs, _, target, name := combatFixture(t)
	target.hullDamage = 2499
	o := fireOrder(t, gs, "kill", name)
	if o.err != nil || !o.fired.GetEvent().GetTargetDestroyed() || o.fired.Event.GetHullDamage() != 1 ||
		gs.ships["Khan"] != nil || len(gs.KillQueue) != 1 || gs.KillQueue[0].EligibleAtStardate != 3 {
		t.Fatal(o.err, o.fired, gs.KillQueue)
	}
}

func TestScanFireAndStatusThroughCLI(t *testing.T) {
	gs, _, target, name := combatFixture(t)
	target.shieldEnergy = 2500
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
	address := listener.Addr().String()
	var shieldOutput bytes.Buffer
	if err := cli.RunWeapons(t.Context(), "shields", []string{"-server", address, "-session", gs.ID, "-player", "Khan", "up"}, &shieldOutput, &shieldOutput); err != nil || !strings.Contains(shieldOutput.String(), "Shields up") {
		t.Fatal(shieldOutput.String(), err)
	}
	args := []string{"-server", address, "-session", gs.ID, "-player", "Kirk"}
	var out, errOut bytes.Buffer
	if err := cli.RunScan(t.Context(), "scan", append(args, "-short", "2"), &out, &errOut); err != nil || !strings.Contains(out.String(), "D") {
		t.Fatal(out.String(), errOut.String(), err)
	}
	out.Reset()
	if err := cli.RunCombat(t.Context(), "phaser", append(args, "-target", name, "-request-id", "one"), &out, &errOut); err != nil || !strings.Contains(out.String(), "Hull damage 81, shield energy lost 61") {
		t.Fatal(out.String(), errOut.String(), err)
	}
	out.Reset()
	if err := cli.RunShipStatus(t.Context(), clientcfg.Config{ServerAddress: address, Timeout: clientcfg.DefaultTimeout}, gs.ID, "Khan", "status", nil, &out); err != nil ||
		!strings.Contains(out.String(), "Hull damage: 81/2500") || !strings.Contains(out.String(), "Shields: 2439/5000") || !strings.Contains(out.String(), "Red alert") {
		t.Fatal(out.String(), err)
	}
	out.Reset()
	if err := cli.RunCombat(t.Context(), "combat", []string{"-server", address, "-session", gs.ID, "-player", "Khan"}, &out, &errOut); err != nil || !strings.Contains(out.String(), "Latest event ID 1") {
		t.Fatal(out.String(), errOut.String(), err)
	}
}

func TestCriticalHitAndOverheating(t *testing.T) {
	gs, attacker, target, name := combatFixture(t)
	gs.rules.Subsystems.CriticalHits.Threshold = 1
	gs.rules.Subsystems.CriticalHits.Offset = 100
	gs.rules.Subsystems.CriticalHits.Variance = 0
	gs.rules.Phasers.Overheating.Enabled = true
	gs.rules.Phasers.Overheating.Threshold = 0
	gs.rules.Phasers.Overheating.Excess = 1
	gs.rules.Phasers.Cooldown.Damage = 100
	target.device = true
	o := fireOrder(t, gs, "critical", name)
	control := attacker.damage[pb.SubsystemReport_PHASER_CONTROL]
	if o.err != nil || o.fired.GetEvent().GetHullDamage() != 162 || control < 200 || o.fired.BankReadyTick != 4+int64(control/100) || !target.device {
		t.Fatal(o.err, o.fired, control)
	}
	damaged := 0
	for _, damage := range target.damage {
		if damage != 0 {
			damaged++
			if damage != 162 {
				t.Fatal(damage)
			}
		}
	}
	if damaged != 1 {
		t.Fatal(target.damage)
	}
}
