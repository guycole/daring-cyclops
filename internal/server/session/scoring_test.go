package session

import (
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

func TestCombatScoreFractionPromotionAndLethalCap(t *testing.T) {
	gs, _, target, name := combatFixture(t)
	cadet := gs.sourceAtLaunch("Kirk")
	gs.creditCombat(cadet, 1, 0)
	if got := gs.scores["Kirk"].damage; got != 0 {
		t.Fatal(got)
	}
	gs.creditCombat(cadet, 1, 0)
	if got := gs.scores["Kirk"].damage; got != 1 || got != gs.teamScores[SideFederation].damage {
		t.Fatal(got)
	}
	gs.rules.Scoring.Promotions.Lieutenant = 1
	gs.creditCombat(cadet, 18, 0)
	if gs.scores["Kirk"].rank != pb.GetCombatScoresResponse_LIEUTENANT || gs.sourceAtLaunch("Kirk").percent != 100 || cadet.percent != 50 {
		t.Fatal(gs.scores["Kirk"])
	}
	target.hullDamage = 2490
	first := fireOrder(t, gs, "kill", name)
	if first.fired.GetEvent().GetHullDamage() != 10 || gs.scores["Kirk"].damage != 20 || gs.scores["Kirk"].destruction != 5000 {
		t.Fatal(first.fired, gs.scores["Kirk"])
	}
	fireOrder(t, gs, "kill", name)
	gs.creditCombat(cadet, -6000, 0)
	if score := gs.scores["Kirk"]; score.damage != -5980 || score.destruction != 5000 || score.rank != pb.GetCombatScoresResponse_LIEUTENANT {
		t.Fatal(score)
	}
}

func TestTorpedoNovaAndMineAttributionSurvivesShooterLeaving(t *testing.T) {
	gs, _, enemy := torpedoFixture(t)
	gs.rules.Novas.Ignition = 100
	gs.rules.Mines.Chance = 100
	gs.rules.Novas.Hull.Near = 1
	gs.rules.Novas.Hull.Far = 1
	gs.Galaxy[12][11].Object = galaxy.Star
	gs.Galaxy[13][12].Object = galaxy.Star
	gs.placeMine(point{14, 13}, gs.sourceAtLaunch("Khan"))
	enemy.pos = point{15, 14}
	fireTorpedo(t, gs, "chain", &pb.Position{X: 18, Y: 11})
	gs.RemovePlayer("Kirk")
	gs.advance()
	if gs.scores["Kirk"].destruction != -500 {
		t.Fatal(gs.scores)
	}
	gs.advance()
	score := gs.scores["Kirk"]
	if score.destruction != -1000 || score.damage != 100 || gs.scores["Khan"].damage != 0 || enemy.hullDamage != 201 || gs.mines[point{14, 13}] {
		t.Fatal(score, gs.scores["Khan"], enemy.hullDamage, gs.mines)
	}
	if gs.teamScores[SideFederation] != score.scoreTotal {
		t.Fatal(gs.teamScores)
	}
	if err := gs.AddPlayerToLobby("Kirk", SideFederation); err != nil {
		t.Fatal(err)
	}
	if gs.scores["Kirk"] != score {
		t.Fatal("rejoin reset score")
	}
}

func TestMineContactAndTorpedoUseDifferentCredit(t *testing.T) {
	for _, trigger := range []string{"contact", "torpedo"} {
		t.Run(trigger, func(t *testing.T) {
			gs, _, enemy := torpedoFixture(t)
			mine := point{12, 11}
			enemy.pos = point{12, 12}
			gs.placeMine(mine, gs.sourceAtLaunch("Khan"))
			if trigger == "contact" {
				submit(t, gs, request("contact", warp, 2, 0))
				gs.advance()
				gs.advance()
				if gs.scores["Khan"].damage != 100 || gs.scores["Kirk"].damage != 0 {
					t.Fatal(gs.scores)
				}
			} else {
				fireTorpedo(t, gs, "torpedo", &pb.Position{X: 18, Y: 11})
				gs.advance()
				if gs.scores["Kirk"].damage != 100 || gs.scores["Khan"].damage != 0 {
					t.Fatal(gs.scores)
				}
			}
			if gs.mines[mine] || enemy.hullDamage != 200 {
				t.Fatal(gs.mines, enemy.hullDamage)
			}
		})
	}
}

func TestFortificationScoringCapsActualDamage(t *testing.T) {
	gs, _, _ := torpedoFixture(t)
	source := gs.sourceAtLaunch("Kirk")
	base := point{19, 19}
	gs.Galaxy[19][19] = galaxy.Sector{Object: galaxy.EmpireBase, Shields: 50}
	gs.damageBase(base, 200, source)
	if score := gs.scores["Kirk"]; score.damage != 25 || score.destruction != 5000 {
		t.Fatal(score)
	}
	gs.Galaxy[19][19] = galaxy.Sector{Object: galaxy.FederationBase, Shields: 50}
	gs.damageBase(base, 200, source)
	if score := gs.scores["Kirk"]; score.damage != -25 || score.destruction != -5000 {
		t.Fatal(score)
	}
}
