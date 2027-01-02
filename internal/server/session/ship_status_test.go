package session

import (
	"math"
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc/status"
)

func report(t *testing.T, gs *GameSession) *pb.GetShipStatusResponse {
	t.Helper()
	o, err := gs.submitStatus("Kirk")
	if err != nil || o.report == nil {
		t.Fatal("status failed", err)
	}
	return o.report
}

func TestLaunchStores(t *testing.T) {
	gs, _ := flight(t)
	for _, tc := range []struct {
		profile                                           string
		energy, shield, hull, ready, mines, reserve, warp int64
	}{
		{"scout", 5000, 5000, 2500, 10, 0, 0, 16},
		{"fighter", 5000, 2500, 2500, 10, 0, 0, 8},
		{"trainer", 5000, 5000, 2500, 10, 0, 0, 8},
		{"miner", 5000, 3500, 2500, 5, 10, 0, 6},
		{"flagship", 10000, 5000, 5000, 10, 0, 50, 6},
	} {
		s := gs.commission(tc.profile, point{6, 7})
		gs.ships["Kirk"] = s
		r := report(t, gs)
		if r.Profile == 0 || r.Energy.Current != tc.energy || r.Shields.Current != tc.shield || r.HullCapacity != tc.hull || r.Torpedoes.Current != tc.ready || r.Mines.GetCurrent() != tc.mines || r.ReserveTorpedoes.GetCurrent() != tc.reserve || r.ReserveMines.GetCurrent() != tc.reserve || int64(r.WarpRange) != tc.warp || r.ShieldsRaised || r.LifeSupportCountdown != nil || !r.RadioEnabled || r.Tick != 0 || len(r.Subsystems) != 10 {
			t.Fatal(tc.profile, r)
		}
		for _, d := range r.Subsystems {
			if d.Condition != pb.SubsystemReport_OPERATIONAL || d.Damage != 0 || d.Reliability != 1 {
				t.Fatal(d)
			}
		}
		s.energy = int(tc.energy / 5)
		if !report(t, gs).YellowAlert {
			t.Error(tc.profile, "missing yellow")
		}
		s.energy++
		if report(t, gs).YellowAlert {
			t.Error(tc.profile, "unexpected yellow")
		}
	}
}

func TestShipReportDisabledAndRepairs(t *testing.T) {
	gs, s := flight(t)
	s.energy = 0
	s.shieldEnergy = 4000
	s.shields = true
	s.hullDamage = 321
	s.device = true
	s.damage[pb.SubsystemReport_DEFLECTOR_SHIELDS] = 75
	s.damage[pb.SubsystemReport_SENSORS] = 150
	s.damage[pb.SubsystemReport_COMPUTER] = 320
	s.damage[pb.SubsystemReport_WARP_ENGINES] = 330
	s.damage[pb.SubsystemReport_SUBSPACE_RADIO] = 10
	s.redUntil = 1
	r := report(t, gs)
	if !r.Disabled || !r.YellowAlert || !r.RedAlert || !r.AcheronDevice || r.SensorRange != 5 || r.WarpRange != 0 || math.Abs(r.EffectiveShieldFraction-.6) > 1e-9 {
		t.Fatal(r)
	}
	gs.advance()
	next := report(t, gs)
	if next.RedAlert || next.Tick != 1 || next.Energy.Current != 0 || next.Shields.Current != 4000 || next.HullDamage != 321 {
		t.Fatal(next)
	}
	for _, d := range next.Subsystems {
		switch d.Device {
		case pb.SubsystemReport_WARP_ENGINES:
			if d.Damage != 300 || d.Condition != pb.SubsystemReport_INOPERATIVE || d.Reliability != 0 {
				t.Fatal(d)
			}
		case pb.SubsystemReport_COMPUTER:
			if d.Damage != 290 || d.Condition != pb.SubsystemReport_DEGRADED {
				t.Fatal(d)
			}
		case pb.SubsystemReport_SUBSPACE_RADIO:
			if d.Damage != 0 || d.Condition != pb.SubsystemReport_OPERATIONAL {
				t.Fatal(d)
			}
		}
	}
	if r.Subsystems[0].Damage != 330 {
		t.Fatal("mutated earlier report")
	}
}

func TestStatusWaitsForMovement(t *testing.T) {
	gs, _ := flight(t)
	submit(t, gs, request("one", warp, 1, 0))
	o, err := gs.submitStatus("Kirk")
	if err != nil || o.report != nil {
		t.Fatal(err)
	}
	submit(t, gs, request("two", impulse, 0, 1))
	gs.advance()
	gs.advance()
	if o.report == nil || o.report.Tick != 2 || o.report.Energy.Current != 4996 || o.report.Position.X != 11 || o.report.Position.Y != 11 {
		t.Fatal(o.report)
	}
	pending, err := gs.submitStatus("Kirk")
	if err != nil {
		t.Fatal(err)
	}
	if err := gs.KillPlayer("Kirk"); err != nil {
		t.Fatal(err)
	}
	if pending.report != nil || status.Convert(pending.err).Details()[0].(*pb.ShipStatusFailure).Reason != pb.ShipStatusFailure_CANCELLED {
		t.Fatal(pending.err)
	}
}

func TestLifeSupportDeadline(t *testing.T) {
	for _, damage := range []int{449, 450} {
		gs, s := flight(t)
		s.damage[pb.SubsystemReport_LIFE_SUPPORT] = damage
		s.energy = 0
		for i := 5; i > 0; i-- {
			if r := report(t, gs); r.GetLifeSupportCountdown() != int64(i) {
				t.Fatal(r)
			}
			gs.advance()
		}
		if damage == 449 {
			if r := report(t, gs); r.LifeSupportCountdown != nil || r.LifeSupportReserve.Current != 1 {
				t.Fatal(r)
			}
		} else if gs.ships["Kirk"] != nil || len(gs.KillQueue) != 1 {
			t.Fatal("crew survived depleted reserve")
		}
	}
}
