package session

import (
	"testing"

	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

func TestTraceTowTrailsActualCourse(t *testing.T) {
	gs, leader, follower, _ := radioTeam(t)
	leader.pos = point{10, 11}
	follower.pos = point{9, 11}
	gs.Galaxy[13][11].Object = galaxy.Star
	front, back := gs.traceTow(leader, follower, point{14, 11})
	if front != (point{12, 11}) || back != (point{11, 11}) {
		t.Fatal(front, back)
	}
	gs.Galaxy[12][11].Object = galaxy.BlackHole
	front, back = gs.traceTow(leader, follower, point{14, 11})
	if front != (point{12, 11}) || back != (point{11, 11}) {
		t.Fatal(front, back)
	}
}

func TestTraceTowHonorsBothShipsVoidAccess(t *testing.T) {
	gs, leader, follower, _ := radioTeam(t)
	follower.pos = point{9, 11}
	leader.device = true
	gs.Galaxy[11][11].Void = true
	gs.Galaxy[12][11].Void = true
	front, back := gs.traceTow(leader, follower, point{13, 11})
	if front != (point{11, 11}) || back != (point{10, 11}) {
		t.Fatal(front, back)
	}
	follower.device = true
	front, back = gs.traceTow(leader, follower, point{13, 11})
	if front != (point{13, 11}) || back != (point{12, 11}) {
		t.Fatal(front, back)
	}
}

func TestTowImpulseChargesLeaderAndDelaysFollowerCommands(t *testing.T) {
	gs, leader, follower, _ := radioTeam(t)
	follower.pos = point{9, 11}
	follower.energy = 0
	link := &towLink{a: leader, b: follower, aPlayer: "Kirk", bPlayer: "Spock"}
	leader.tow, follower.tow = link, link
	moved := submit(t, gs, request("tow", impulse, 1, 0))
	report, err := gs.submitStatus("Spock")
	if err != nil || report.report != nil || leader.energy != 4988 || follower.energy != 0 {
		t.Fatal(report, err)
	}
	gs.advance()
	if follower.pos != (point{9, 11}) || report.report != nil {
		t.Fatal("follower moved or reported before arrival")
	}
	gs.advance()
	if moved.result.GetPosition().GetX() != 11 || follower.pos != (point{10, 11}) || report.report.GetPosition().GetX() != 10 || follower.energy != 0 ||
		leader.tow != link || follower.tow != link {
		t.Fatal(moved.result, report.report)
	}
}

func TestTowLeaderAndFollowerCanReverseRoles(t *testing.T) {
	gs, leader, follower, _ := radioTeam(t)
	follower.pos = point{9, 11}
	if err := gs.attachTow(leader, "Kirk", "Nike"); err != nil {
		t.Fatal(err)
	}
	request := request("reverse", impulse, -1, 0)
	request.PlayerName = "Spock"
	moved := submit(t, gs, request)
	gs.advance()
	gs.advance()
	if moved.result.GetPosition().GetX() != 8 || leader.pos.x != 9 || leader.energy != 5000 || follower.energy != 4988 {
		t.Fatal(leader, follower)
	}
}

func TestTowReleasesFollowerOnLeaderLoss(t *testing.T) {
	gs, leader, follower, _ := radioTeam(t)
	follower.pos = point{9, 11}
	if err := gs.attachTow(leader, "Kirk", "Nike"); err != nil {
		t.Fatal(err)
	}
	// Mark the leader as vulnerable at the origin until arrival.
	submit(t, gs, request("tow", impulse, 1, 0))
	report, err := gs.submitStatus("Spock")
	if err != nil || report.report != nil {
		t.Fatal(report, err)
	}
	if err := gs.KillPlayer("Kirk"); err != nil {
		t.Fatal(err)
	}
	if follower.tow != nil || !follower.inNormalSpace() || report.report == nil || follower.pos.x != 9 {
		t.Fatal(follower, report)
	}
	gs.advance()
	gs.advance()
	if follower.pos.x != 9 {
		t.Fatal("a cancelled tow moved the follower")
	}
}

func TestTowCannotUseGateAtEitherEnd(t *testing.T) {
	gs, leader, follower, _ := radioTeam(t)
	follower.pos = point{9, 11}
	first, second := point{11, 11}, point{16, 11}
	for _, p := range []point{first, second} {
		gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Gate, Energy: 1000, Integrity: 1000}
	}
	gs.gates = []point{first, second}
	if err := gs.attachTow(leader, "Kirk", "Nike"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Kirk", "Spock"} {
		req := request("gate-under-tow", gate, 0, 0)
		req.PlayerName = name
		o := submit(t, gs, req)
		if o.err == nil || leader.tow == nil || follower.tow == nil || len(gs.reserved) != 0 || !leader.inNormalSpace() || !follower.inNormalSpace() {
			t.Fatal(o.err, gs.reserved)
		}
	}
	if gs.Galaxy[first.x][first.y].Energy != 1000 || gs.Galaxy[second.x][second.y].Energy != 1000 {
		t.Fatal("refused gate used energy")
	}
	gs.releaseTow(follower)
	submit(t, gs, request("independent-gate", gate, 0, 0))
	gs.advance()
	gs.advance()
	if leader.pos != (point{17, 11}) || follower.pos != (point{9, 11}) {
		t.Fatal(leader.pos, follower.pos)
	}
}
