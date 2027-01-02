package session

import (
	"math/rand/v2"
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"google.golang.org/grpc/status"
)

func intel(t *testing.T, gs *GameSession, name string, sections ...pb.TeamIntelligenceRequest_Section) *pb.TeamIntelligenceResponse {
	t.Helper()
	o, err := gs.submitIntelligence(&pb.TeamIntelligenceRequest{SessionId: gs.ID, PlayerName: name, Sections: sections})
	if err != nil || o.err != nil || o.intelligence == nil {
		t.Fatal(o, err)
	}
	return o.intelligence
}

func TestSharedKnowledgeUsesCurrentWorldAndPerShipVoidAccess(t *testing.T) {
	gs, scout, ally, _ := radioTeam(t)
	p := point{12, 11}
	hidden := point{12, 12}
	unknown := point{65, 65}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{Object: galaxy.Planet}
	gs.Galaxy[hidden.x][hidden.y] = galaxy.Sector{Object: galaxy.Planet, Void: true, Device: true}
	gs.Galaxy[unknown.x][unknown.y] = galaxy.Sector{Object: galaxy.Planet}
	scout.device = true
	readScan(t, gs, &pb.ScanRequest{X: new(int32(0))})
	ally.pos = point{35, 35}
	scout.pos = point{45, 45}
	gs.Galaxy[p.x][p.y].Builds = 2
	gs.Galaxy[p.x][p.y].Owner = galaxy.EmpireBase
	r := intel(t, gs, "Spock", pb.TeamIntelligenceRequest_PLANETS, pb.TeamIntelligenceRequest_SUMMARY)
	if len(r.Installations) != 1 || r.Installations[0].Side != pb.Side_SIDE_EMPIRE || r.Installations[0].GetBuilds() != 2 ||
		r.Summary.Empire.Planets != 1 || r.Summary.Neutral.Planets != 1 {
		t.Fatal(r)
	}
	if own := intel(t, gs, "Kirk", pb.TeamIntelligenceRequest_PLANETS, pb.TeamIntelligenceRequest_SUMMARY); len(own.Installations) != 2 ||
		own.Installations[1].Builds == nil || *own.Installations[1].Builds != 0 || own.Summary.Neutral.Planets != 2 {
		t.Fatal(own)
	}
	opposite := intel(t, gs, "Khan", pb.TeamIntelligenceRequest_PLANETS)
	if len(opposite.Installations) != 0 || gs.known[SideFederation][unknown] {
		t.Fatal(opposite)
	}
	exact := &pb.TeamIntelligenceRequest{PlayerName: "Spock", InstallationPosition: hidden.proto(), Sections: []pb.TeamIntelligenceRequest_Section{pb.TeamIntelligenceRequest_PLANETS}}
	if got := gs.teamIntelligence(ally, exact); len(got.Installations) != 0 {
		t.Fatal("exact lookup disclosed Void planet", got)
	}
	exact.InstallationPosition = nil
	exact.InstallationSide = new(pb.Side_SIDE_UNSPECIFIED)
	if got := gs.teamIntelligence(ally, exact); len(got.Installations) != 0 {
		t.Fatal("neutral filter included captured planet", got)
	}
	gs.Galaxy[p.x][p.y].Builds--
	if next := intel(t, gs, "Spock", pb.TeamIntelligenceRequest_PLANETS); next.Installations[0].GetBuilds() != 1 {
		t.Fatal(next)
	}
	gs.Galaxy[p.x][p.y].Object = galaxy.EmpireBase
	next := intel(t, gs, "Spock", pb.TeamIntelligenceRequest_PLANETS, pb.TeamIntelligenceRequest_STARBASES, pb.TeamIntelligenceRequest_SUMMARY)
	if len(next.Installations) != 1 || next.Installations[0].Kind != pb.TeamInstallation_STARBASE || next.Installations[0].Builds != nil ||
		next.Summary.Empire.Planets != 0 || next.Summary.Empire.Starbases != 2 {
		t.Fatal(next)
	}
	gs.Galaxy[p.x][p.y] = galaxy.Sector{}
	if after := intel(t, gs, "Spock", pb.TeamIntelligenceRequest_PLANETS, pb.TeamIntelligenceRequest_STARBASES); len(after.Installations) != 0 {
		t.Fatal(after)
	}
}

func TestFriendlyReportsRadioAndExplicitZero(t *testing.T) {
	gs, viewer, sender, _ := radioTeam(t)
	sender.pos = point{40, 40}
	sender.shieldEnergy = 0
	gs.players["Kirk"].gagged = map[string]bool{"Nike": true}
	look := func() *pb.FriendlyShipReport {
		t.Helper()
		result := intel(t, gs, "Kirk", pb.TeamIntelligenceRequest_FRIENDLY_SHIPS)
		if len(result.FriendlyShips) != 1 {
			t.Fatal(result)
		}
		return result.FriendlyShips[0]
	}
	if report := look(); report.Source != pb.FriendlyShipReport_RADIO || report.GetPosition().GetX() != 40 ||
		report.ShieldFraction == nil || *report.ShieldFraction != 0 {
		t.Fatal(report)
	}
	sender.radioEnabled = false
	if report := look(); report.Source != pb.FriendlyShipReport_UNAVAILABLE || report.Position != nil || report.ShieldFraction != nil {
		t.Fatal(report)
	}
	sender.radioEnabled = true
	viewer.radioEnabled = false
	if report := look(); report.Position != nil || report.ShieldFraction != nil {
		t.Fatal(report)
	}
	sender.pos = point{15, 11}
	sender.radioEnabled = false
	if report := look(); report.Source != pb.FriendlyShipReport_LOCAL_SENSORS || report.ShieldFraction == nil {
		t.Fatal(report)
	}
	sender.cloaked = true
	if result := intel(t, gs, "Kirk", pb.TeamIntelligenceRequest_FRIENDLY_SHIPS, pb.TeamIntelligenceRequest_SUMMARY); len(result.FriendlyShips) != 0 || result.Summary.Federation.Ships != 1 {
		t.Fatal(result)
	}
}

func TestFailedReceptionCannotInfluenceClosestOrDistance(t *testing.T) {
	gs, viewer, sender, _ := radioTeam(t)
	sender.pos = point{40, 40}
	radio := pb.SubsystemReport_SUBSPACE_RADIO
	sender.damage[radio] = 150
	viewer.damage[radio] = 150
	// Find a deterministic stream with transmission success, reception failure.
	seed := uint64(1)
	for {
		probe := rand.New(rand.NewPCG(seed, 4))
		if probe.IntN(300) < 150 && probe.IntN(300) >= 150 {
			break
		}
		seed++
	}
	req := &pb.TeamIntelligenceRequest{PlayerName: "Kirk", Sections: []pb.TeamIntelligenceRequest_Section{pb.TeamIntelligenceRequest_FRIENDLY_SHIPS}}
	gs.rng = rand.New(rand.NewPCG(seed, 4))
	failed := gs.teamIntelligence(viewer, req)
	if len(failed.FriendlyShips) != 1 || failed.FriendlyShips[0].Position != nil || failed.FriendlyShips[0].ShieldFraction != nil {
		t.Fatal(failed)
	}
	req.ClosestShip = true
	gs.rng = rand.New(rand.NewPCG(seed, 4))
	if result := gs.teamIntelligence(viewer, req); len(result.FriendlyShips) != 0 {
		t.Fatal(result)
	}
	req.ClosestShip = false
	req.MaxDistance = new(int32(50))
	gs.rng = rand.New(rand.NewPCG(seed, 4))
	if result := gs.teamIntelligence(viewer, req); len(result.FriendlyShips) != 0 {
		t.Fatal(result)
	}
	req.MaxDistance = nil
	gs.Galaxy[sender.pos.x][sender.pos.y].Void = true
	viewer.damage[radio] = 0
	sender.damage[radio] = 0
	if result := gs.teamIntelligence(viewer, req); len(result.FriendlyShips) != 0 {
		t.Fatal(result)
	}
}

func TestIntelligenceQueuesAfterMovementAndCancelsOnLoss(t *testing.T) {
	gs, viewer, sender, _ := radioTeam(t)
	sender.pos = point{22, 11}
	viewer.radioEnabled = false
	submit(t, gs, request("approach", warp, 2, 0))
	req := &pb.TeamIntelligenceRequest{PlayerName: "Kirk", Sections: []pb.TeamIntelligenceRequest_Section{pb.TeamIntelligenceRequest_FRIENDLY_SHIPS}}
	o, err := gs.submitIntelligence(req)
	if err != nil || o.intelligence != nil {
		t.Fatal(o, err)
	}
	gs.advance()
	if o.intelligence != nil {
		t.Fatal("report ran before arrival")
	}
	gs.advance()
	if view := o.intelligence; view.GetTick() != 2 || len(view.FriendlyShips) != 1 || view.FriendlyShips[0].Source != pb.FriendlyShipReport_LOCAL_SENSORS {
		t.Fatal(view)
	}
	submit(t, gs, request("depart", impulse, -1, 0))
	next, err := gs.submitIntelligence(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := gs.KillPlayer("Kirk"); err != nil {
		t.Fatal(err)
	}
	if next.intelligence != nil || status.Convert(next.err).Details()[0].(*pb.TeamIntelligenceFailure).Reason != pb.TeamIntelligenceFailure_CANCELLED {
		t.Fatal(next.err)
	}
}
