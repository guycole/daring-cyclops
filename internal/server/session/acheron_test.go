package session

import (
	"math/rand/v2"
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"google.golang.org/grpc/status"
)

func TestAcheronInitialSpawnWarningAndIsolation(t *testing.T) {
	gs, _, enemy, _ := combatFixture(t)
	disabled, _, _, _ := combatFixture(t)
	gs.Config.AcheronEnabled = true
	gs.rng = rand.New(rand.NewPCG(42, 1))
	wanted := point{12, 11}
	for x := range gs.Galaxy {
		for y := range gs.Galaxy[x] {
			gs.Galaxy[x][y] = galaxy.Sector{Object: galaxy.Star}
		}
	}
	gs.Galaxy[0][0].Object = galaxy.FederationBase
	gs.Galaxy[74][74].Object = galaxy.EmpireBase
	gs.Galaxy[wanted.x][wanted.y] = galaxy.Sector{Void: true}
	gs.ships["Kirk"].device = true
	enemy.pos = point{13, 11}
	gs.startAcheron()
	disabled.startAcheron()
	for range 14 {
		gs.advance()
		disabled.advance()
	}
	if gs.acheron != nil {
		t.Fatal("spawn before grace ended")
	}
	gs.advance()
	disabled.advance()
	npc := gs.acheron
	if npc == nil || npc.pos != wanted || !npc.cloaked || !npc.device || npc.shields || npc.shieldEnergy != 2500 ||
		disabled.acheron != nil || len(gs.ships) != 2 || gs.CountOccupied(SideFederation) != 1 {
		t.Fatal(npc, disabled.acheron)
	}
	own := gs.combatEvents(gs.players["Kirk"], 0)
	other := gs.combatEvents(gs.players["Khan"], 0)
	if len(own.Events) != 1 || own.Events[0].Outcome != pb.CombatEvent_ACHERON_ACTIVITY || own.Events[0].Impact != nil || own.Events[0].Target != nil ||
		len(other.Events) != 0 || cell(readScan(t, gs, &pb.ScanRequest{}), 12, 11).Kind == pb.ScanCell_ACHERON {
		t.Fatal(own, other)
	}
}

func TestAcheronRespawnsOnlyAfterCurrentCountdown(t *testing.T) {
	gs, s, _, _ := combatFixture(t)
	gs.Config.AcheronEnabled = true
	gs.rules.Acheron.RespawnDelay = 3
	gs.rules.Acheron.Retry = 2
	gs.rules.Acheron.RespawnChance = 0
	gs.npc.initialDone = true
	if err := gs.AddPlayerToLobby("Third", SideEmpire); err != nil {
		t.Fatal(err)
	}
	gs.spawnAcheron()
	first := gs.acheron
	gs.destroyAcheron()
	if first.device || len(gs.KillQueue) != 0 || !gs.npc.pending {
		t.Fatal("destruction did not clear device and queue one attempt")
	}
	for range 9 {
		gs.advance()
	}
	if gs.acheron != nil || !gs.npc.pending {
		t.Fatal("failed attempt must schedule retry")
	}
	if err := gs.AddPlayerToLobby("Fourth", SideFederation); err != nil {
		t.Fatal(err)
	}
	if gs.npc.pending {
		t.Fatal("fourth player did not cancel retry")
	}
	for range 2 {
		gs.advance()
	}
	gs.rules.Acheron.RespawnChance = 100
	gs.RemovePlayer("Fourth")
	gs.RemovePlayer("Third")
	for range 8 {
		gs.advance()
	}
	if gs.acheron != nil {
		t.Fatal("eligible population change reset pending countdown")
	}
	gs.advance()
	if gs.acheron == nil || gs.acheron == first || !gs.acheron.device || !gs.acheron.cloaked || s.device {
		t.Fatal(gs.acheron)
	}
}

func TestAcheronCanAttackEitherTeamAndKeepsSeparateScore(t *testing.T) {
	gs, fed, emp, _ := combatFixture(t)
	gs.Config.AcheronEnabled = true
	gs.rules.Acheron.PhaserChance = 100
	a := &ship{profile: "acheron", pos: point{11, 11}, device: true, cloaked: true, shieldEnergy: 2500}
	gs.acheron = a
	emp.pos = point{14, 11}
	gs.runAcheron()
	if a.cloaked || a.shields || fed.hullDamage == 0 || emp.hullDamage != 0 || gs.npc.score.damage == 0 || gs.teamScores[SideFederation].damage != 0 {
		t.Fatal(a, gs.npc.score)
	}
	fed.cloaked = true
	gs.advance()
	if !a.shields || emp.hullDamage != 0 {
		t.Fatal("raised shields and cadence expected")
	}
	gs.advance()
	if emp.hullDamage == 0 || gs.combatScores().Acheron.GetDamageTenths() != gs.npc.score.damage {
		t.Fatal("Acheron did not switch targets")
	}
}

func TestAcheronCloakTorpedoCollisionAndScoring(t *testing.T) {
	gs, _, target := torpedoFixture(t)
	gs.npc.initialDone = true
	gs.Config.AcheronEnabled = true
	target.pos = point{20, 20}
	a := &ship{profile: "acheron", pos: point{12, 11}, cloaked: true, device: true, hullDamage: 2495, shieldEnergy: 2500}
	gs.acheron = a
	gs.npc.actionAt = 100
	reject := fireOrder(t, gs, "unseen", acheronName)
	if status.Convert(reject.err).Details()[0].(*pb.PhaserFailure).Reason != pb.PhaserFailure_UNAVAILABLE {
		t.Fatal(reject.err)
	}
	fireTorpedo(t, gs, "torpedo", &pb.Position{X: 17, Y: 11})
	gs.advance()
	if gs.acheron != nil || a.device || len(gs.KillQueue) != 0 || !gs.npc.pending || gs.scores["Kirk"].destruction != 2500 {
		t.Fatal(gs.acheron, gs.KillQueue, gs.scores["Kirk"])
	}
}

func TestAcheronDefenseAndShieldRecharge(t *testing.T) {
	gs, fed, enemy, _ := combatFixture(t)
	fed.pos = point{25, 24}
	enemy.pos = point{25, 25}
	a := &ship{profile: "acheron", pos: point{13, 11}, device: true, cloaked: true, shieldEnergy: 2485}
	gs.acheron = a
	gs.npc.actionAt = 100
	gs.Galaxy[14][11] = galaxy.Sector{Object: galaxy.EmpireBase, Energy: 600, Shields: 1000}
	gs.defenseCycle(true)
	if a.hullDamage != 0 {
		t.Fatal("defense targeted a cloaked NPC")
	}
	gs.advance()
	if a.shieldEnergy != 2495 || !a.cloaked || a.shields {
		t.Fatal(a)
	}
	a.cloaked = false
	gs.defenseCycle(true)
	if a.hullDamage == 0 || gs.Galaxy[14][11].Energy != 450 || gs.npc.score.damage != 0 {
		t.Fatal(a, gs.Galaxy[14][11])
	}
}

func TestAcheronBurstRetargetsAndReloadBlocksActions(t *testing.T) {
	gs, fed, emp := torpedoFixture(t)
	gs.rules.Acheron.PhaserChance = 0
	gs.Galaxy[0][0].Object = galaxy.Empty
	gs.Galaxy[0][74].Object = galaxy.FederationBase
	a := &ship{profile: "acheron", pos: point{10, 10}, device: true, cloaked: true, shieldEnergy: 2500}
	gs.acheron = a
	fed.pos = point{14, 10}
	emp.pos = point{14, 15}
	gs.runAcheron()
	if !gs.npc.busy || a.cloaked || len(gs.projectiles) != 1 || gs.projectiles[0].heading() != pb.Heading_EAST {
		t.Fatal(gs.npc, gs.projectiles)
	}
	fed.cloaked = true
	gs.Galaxy[13][14].Object = galaxy.Star
	gs.advance()
	if len(gs.projectiles) != 2 || gs.projectiles[1].heading() != pb.Heading_NORTHEAST || gs.projectiles[0].heading() != pb.Heading_EAST {
		t.Fatal(gs.projectiles)
	}
	emp.cloaked = true
	gs.advance()
	if !gs.npc.busy {
		t.Fatal("reload not scheduled after losing target")
	}
	for range 5 {
		gs.advance()
		if a.shields || a.cloaked || !gs.npc.busy {
			t.Fatal("action ran during reload")
		}
	}
	gs.advance()
	if !a.cloaked && a.inNormalSpace() {
		t.Fatal("did not resume hunting after reload")
	}
}

func TestAcheronPursuesBeyondDamagedSensors(t *testing.T) {
	gs, fed, emp, _ := combatFixture(t)
	gs.rules.Subsystems.Repairs.Automatic = 0
	a := &ship{profile: "acheron", pos: point{10, 10}, device: true, cloaked: true, shieldEnergy: 2500}
	gs.acheron = a
	a.damage[pb.SubsystemReport_SENSORS] = 150
	fed.pos = point{16, 10}
	emp.cloaked = true
	if gs.acheronLocalRange(a) != 5 {
		t.Fatal("incorrect sensor range")
	}
	gs.runAcheron()
	if !gs.npc.busy || a.inNormalSpace() || a.pos != (point{10, 10}) || !a.cloaked || gs.npc.moveAt != 4 {
		t.Fatal(a, gs.npc)
	}
	gs.advance()
	if a.pos != (point{10, 10}) {
		t.Fatal("moved before completion")
	}
	gs.advance()
	if a.pos != (point{14, 10}) || a.cloaked {
		t.Fatal("did not move four sectors and fire at arrival", a.pos, a.cloaked)
	}
}

func TestAcheronSeededReplay(t *testing.T) {
	run := func() []point {
		gs, fed, emp, _ := combatFixture(t)
		gs.Config.AcheronEnabled = true
		gs.rules.Acheron.InitialDelay = 2
		gs.rng = rand.New(rand.NewPCG(40, 12))
		fed.pos = point{34, 33}
		emp.pos = point{35, 34}
		gs.startAcheron()
		points := make([]point, 0, 20)
		for range 21 {
			gs.advance()
			if gs.acheron != nil {
				points = append(points, gs.acheron.pos)
			}
		}
		return points
	}
	a, b := run(), run()
	if len(a) != 20 || len(a) != len(b) {
		t.Fatal(a, b)
	}
	for i, p := range a {
		if p != b[i] {
			t.Fatal(i, a, b)
		}
	}
}
