package session

import (
	"context"
	"strings"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ammunition struct{ ready, mines, reserveTorpedoes, reserveMines int }

func (gs *GameSession) magazine(profile string) ammunition {
	a, f := gs.rules.Ammunition, gs.rules.Flagship
	switch profile {
	case "miner":
		return ammunition{ready: a.Miner, mines: a.Mines}
	case "flagship":
		return ammunition{ready: f.Ready, reserveTorpedoes: f.Torpedoes, reserveMines: f.Mines}
	case "scout":
		return ammunition{ready: a.Scout}
	default:
		return ammunition{ready: a.Fighter}
	}
}

func (gs *GameSession) commission(profile string, p point) *ship {
	caps := gs.rules.ShipEnergy.Profiles[profile]
	return &ship{pos: p, profile: profile, energy: caps.ShipCapacity, shieldEnergy: caps.ShieldCapacity,
		lifeTicks: gs.rules.Subsystems.LifeSupport.Ticks, radioEnabled: true, stores: gs.magazine(profile)}
}

func (s *ship) onEmergencyAir(critical int) bool {
	return !s.isDocked() && s.damage[pb.SubsystemReport_LIFE_SUPPORT] >= critical
}

// Range is shared by live commands and the private report.
func deviceRange(full, damage, critical int) int {
	if damage >= critical {
		return 0
	}
	return max(1, int(int64(full)*int64(critical-damage)/int64(critical)))
}

func shipError(reason pb.ShipStatusFailure_Reason) error {
	code := codes.FailedPrecondition
	switch reason {
	case pb.ShipStatusFailure_INVALID_REQUEST:
		code = codes.InvalidArgument
	case pb.ShipStatusFailure_QUEUE_FULL:
		code = codes.ResourceExhausted
	case pb.ShipStatusFailure_CANCELLED:
		code = codes.Aborted
	case pb.ShipStatusFailure_SESSION_NOT_FOUND:
		code = codes.NotFound
	}
	st := status.New(code, reason.String())
	if detail, err := st.WithDetails(&pb.ShipStatusFailure{Reason: reason}); err == nil {
		return detail.Err()
	}
	return st.Err()
}

func (svc *Service) GetShipStatus(ctx context.Context, r *pb.GetShipStatusRequest) (*pb.GetShipStatusResponse, error) {
	if r.GetSessionId() == "" || r.GetPlayerName() == "" {
		return nil, shipError(pb.ShipStatusFailure_INVALID_REQUEST)
	}
	gs, ok := svc.registry.get(r.SessionId)
	if !ok {
		return nil, shipError(pb.ShipStatusFailure_SESSION_NOT_FOUND)
	}
	gs.mu.Lock()
	o, err := gs.submitStatus(r.PlayerName)
	gs.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, status.FromContextError(ctx.Err()).Err()
	case <-o.done:
		return o.report, o.err
	}
}

func (gs *GameSession) submitStatus(name string) (*order, error) {
	s := gs.ships[name]
	if gs.State != SessionStateActive || gs.clock.stopped || s == nil {
		return nil, shipError(pb.ShipStatusFailure_NOT_ACTIVE)
	}
	if len(s.queue) >= queueLimit {
		return nil, shipError(pb.ShipStatusFailure_QUEUE_FULL)
	}
	o := &order{done: make(chan struct{}), statusPlayer: name}
	gs.players[name].lastActivity = int64(gs.CurrentStardate)
	s.queue = append(s.queue, o)
	if len(s.queue) == 1 {
		gs.startNext(s)
	}
	return o, nil
}

func store(current, capacity int) *pb.ShipStore {
	if capacity == 0 {
		return nil
	}
	return &pb.ShipStore{Current: int64(current), Capacity: int64(capacity)}
}

func (gs *GameSession) shipReport(name string, s *ship) *pb.GetShipStatusResponse {
	info := gs.players[name]
	slot := gs.slots(info.side)[info.shipSlotIndex]
	caps := gs.rules.ShipEnergy.Profiles[s.profile]
	maxAmmo := gs.magazine(s.profile)
	critical := gs.rules.Subsystems.Critical
	tick := int64(gs.CurrentStardate)
	r := &pb.GetShipStatusResponse{
		Tick: tick, ShipName: slot.ShipName, Side: pb.Side(info.side), Position: s.pos.proto(),
		Profile: pb.GetShipStatusResponse_Profile(pb.GetShipStatusResponse_Profile_value[strings.ToUpper(s.profile)]),
		Energy:  store(s.energy, caps.ShipCapacity), Shields: store(s.shieldEnergy, caps.ShieldCapacity), ShieldsRaised: s.shields,
		HullDamage: int64(s.hullDamage), HullCapacity: int64(caps.HullCapacity),
		Disabled: s.energy == 0, YellowAlert: int64(s.energy)*100 <= int64(caps.ShipCapacity)*int64(gs.rules.ShipEnergy.Yellow),
		RedAlert: tick < s.redUntil, Docked: s.isDocked(), RadioEnabled: s.radioEnabled, AcheronDevice: s.device, Cloaked: s.cloaked,
		Torpedoes: store(s.stores.ready, maxAmmo.ready), Mines: store(s.stores.mines, maxAmmo.mines),
		ReserveTorpedoes: store(s.stores.reserveTorpedoes, maxAmmo.reserveTorpedoes), ReserveMines: store(s.stores.reserveMines, maxAmmo.reserveMines),
		CriticalDamage: int64(critical), LifeSupportReserve: store(s.lifeTicks, gs.rules.Subsystems.LifeSupport.Ticks),
		WarpRange:   int32(deviceRange(gs.rules.Movement.Range[s.profile].Maximum, s.damage[pb.SubsystemReport_WARP_ENGINES], critical)),
		SensorRange: int32(deviceRange(gs.rules.Sensors.Maximum, s.damage[pb.SubsystemReport_SENSORS], critical)),
		TowPartner:  gs.towPartnerName(s),
	}
	if s.onEmergencyAir(critical) {
		r.LifeSupportCountdown = new(int64(s.lifeTicks))
	}
	r.Subsystems = gs.subsystemReports(s)
	r.EffectiveShieldFraction = gs.shieldStrength(s)
	return r
}

func (gs *GameSession) subsystemReports(s *ship) []*pb.SubsystemReport {
	critical := gs.rules.Subsystems.Critical
	reports := make([]*pb.SubsystemReport, 0, int(pb.SubsystemReport_SENSORS))
	for device := pb.SubsystemReport_WARP_ENGINES; device <= pb.SubsystemReport_SENSORS; device++ {
		damage := s.damage[device]
		condition := pb.SubsystemReport_OPERATIONAL
		if damage >= critical {
			condition = pb.SubsystemReport_INOPERATIVE
		} else if damage > 0 {
			condition = pb.SubsystemReport_DEGRADED
		}
		reliability := float64(max(0, critical-damage)) / float64(critical)
		reports = append(reports, &pb.SubsystemReport{Device: device, Condition: condition, Damage: int64(damage), Reliability: reliability})
	}
	return reports
}
