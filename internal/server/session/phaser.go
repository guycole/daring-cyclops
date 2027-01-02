package session

import (
	"context"
	"math"
	"slices"
	"strings"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func phaserError(reason pb.PhaserFailure_Reason) error {
	code := codes.FailedPrecondition
	switch reason {
	case pb.PhaserFailure_INVALID_REQUEST, pb.PhaserFailure_INVALID_POWER:
		code = codes.InvalidArgument
	case pb.PhaserFailure_QUEUE_FULL:
		code = codes.ResourceExhausted
	case pb.PhaserFailure_CANCELLED:
		code = codes.Aborted
	}
	st := status.New(code, reason.String())
	if detailed, err := st.WithDetails(&pb.PhaserFailure{Reason: reason}); err == nil {
		return detailed.Err()
	}
	return st.Err()
}

func (svc *Service) FirePhaser(ctx context.Context, r *pb.FirePhaserRequest) (*pb.FirePhaserResponse, error) {
	if r.GetSessionId() == "" || r.GetPlayerName() == "" || r.GetRequestId() == "" || len(r.GetRequestId()) > 128 ||
		(r.GetPosition() == nil && strings.TrimSpace(r.GetShipName()) == "") {
		return nil, phaserError(pb.PhaserFailure_INVALID_REQUEST)
	}
	gs, ok := svc.registry.get(r.SessionId)
	if !ok {
		return nil, status.Error(codes.NotFound, "session not found")
	}
	gs.mu.Lock()
	o, err := gs.submitPhaser(r)
	gs.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, status.FromContextError(ctx.Err()).Err()
	case <-o.done:
		if o.err != nil {
			return nil, o.err
		}
		return proto.Clone(o.fired).(*pb.FirePhaserResponse), nil
	}
}

func (gs *GameSession) submitPhaser(r *pb.FirePhaserRequest) (*order, error) {
	name := r.PlayerName
	history := gs.receipts[name]
	if history != nil {
		if previous := history.byID[r.RequestId]; previous != nil {
			if !proto.Equal(previous.phaser, r) {
				return nil, status.Error(codes.AlreadyExists, "request ID reused with different command")
			}
			return previous, nil
		}
	}
	s := gs.ships[name]
	if gs.State != SessionStateActive || gs.clock.stopped || s == nil {
		return nil, phaserError(pb.PhaserFailure_NOT_ACTIVE)
	}
	if len(s.queue) >= queueLimit {
		return nil, phaserError(pb.PhaserFailure_QUEUE_FULL)
	}
	if history == nil {
		history = &movementHistory{byID: make(map[string]*order)}
		gs.receipts[name] = history
	}
	o := &order{phaser: proto.Clone(r).(*pb.FirePhaserRequest), done: make(chan struct{})}
	history.byID[r.RequestId] = o
	gs.players[name].lastActivity = int64(gs.CurrentStardate)
	s.queue = append(s.queue, o)
	if len(s.queue) == 1 {
		gs.startNext(s)
	}
	return o, nil
}

func (gs *GameSession) phaserTarget(shooter *ship, r *pb.FirePhaserRequest) (string, *ship, error) {
	side := gs.players[r.PlayerName].side
	for _, slots := range []*[shipsPerSide]ShipSlot{&gs.FederationSlots, &gs.EmpireSlots} {
		for _, slot := range slots {
			if slot.PlayerState != PlayerStateActive {
				continue
			}
			target := gs.ships[slot.PlayerName]
			if target == nil || target.cloaked || !target.inNormalSpace() {
				continue
			}
			if gs.Galaxy[target.pos.x][target.pos.y].Void && !shooter.device {
				continue
			}
			if p := r.GetPosition(); p != nil {
				if target.pos != (point{int(p.X), int(p.Y)}) {
					continue
				}
			} else if !strings.EqualFold(slot.ShipName, r.GetShipName()) {
				continue
			}
			distance := shooter.pos.distance(target.pos)
			if distance > gs.rules.Phasers.Range {
				continue
			}
			if slot.Side == side {
				return "", nil, phaserError(pb.PhaserFailure_FRIENDLY)
			}
			if distance != 0 {
				return slot.PlayerName, target, nil
			}
		}
	}
	if a := gs.acheron; a != nil && !a.cloaked && a.inNormalSpace() && shooter.pos.distance(a.pos) <= gs.rules.Phasers.Range &&
		(!gs.Galaxy[a.pos.x][a.pos.y].Void || shooter.device) {
		if p := r.GetPosition(); p != nil {
			if a.pos == (point{int(p.X), int(p.Y)}) {
				return acheronName, a, nil
			}
		} else if strings.EqualFold(r.GetShipName(), acheronName) {
			return acheronName, a, nil
		}
	}
	return "", nil, phaserError(pb.PhaserFailure_UNAVAILABLE)
}

// processPhaser returns true if the head order is waiting on a bank.
func (gs *GameSession) processPhaser(shooter *ship, o *order) bool {
	r := o.phaser
	cfg := gs.rules.Phasers
	power := cfg.Energy.Default
	if r.Energy != nil {
		power = int(*r.Energy)
	}
	reject := func(err error) bool { o.err = err; gs.finish(shooter, nil, nil); return false }
	if power < cfg.Energy.Minimum || power > cfg.Energy.Maximum {
		return reject(phaserError(pb.PhaserFailure_INVALID_POWER))
	}
	targetName, target, err := gs.phaserTarget(shooter, r)
	if err != nil {
		return reject(err)
	}
	control := pb.SubsystemReport_PHASER_CONTROL
	if shooter.damage[control] >= gs.rules.Subsystems.Critical {
		return reject(phaserError(pb.PhaserFailure_CONTROL_DISABLED))
	}
	debit := int64(power)
	if shooter.shields {
		debit += int64(cfg.Energy.Surcharge)
	}
	if debit > int64(shooter.energy) {
		return reject(phaserError(pb.PhaserFailure_NO_ENERGY))
	}

	tick := int64(gs.CurrentStardate)
	bank, earliest := gs.phaserBank(shooter)
	if earliest > tick {
		if err := gs.schedule(earliest, func() {
			if len(shooter.queue) > 0 && shooter.queue[0] == o {
				gs.startNext(shooter)
			}
		}); err != nil {
			return reject(phaserError(pb.PhaserFailure_CANCELLED))
		}
		return true
	}

	shooter.energy -= int(debit)
	damage, ready := gs.dischargePhaser(shooter, target.pos, power, bank, target.shields)
	event, destroyed := gs.phaserShipImpact(r.PlayerName, targetName, shooter, target, damage)
	o.fired = &pb.FirePhaserResponse{Event: event, EnergyDebited: debit, BankReadyTick: ready}
	gs.finish(shooter, nil, nil)
	if destroyed {
		gs.destroyCombatShip(targetName, target)
	}
	return false
}

func (gs *GameSession) applyShipHit(target *ship, damage float64) (hull, shield int64) {
	return gs.applyShipHitWithRoll(target, damage, nil)
}
func (gs *GameSession) applyShipHitWithRoll(target *ship, damage float64, roll *float64) (hull, shield int64) {
	caps := gs.shipCapacity(target)
	shieldDevice := pb.SubsystemReport_DEFLECTOR_SHIELDS
	penetration := damage
	if target.shields {
		strength := gs.shieldStrength(target)
		penetration = damage * (1 - strength)
		factor := max(strength, float64(gs.rules.Shields.Minimum)/100) * float64(gs.rules.Shields.Absorption) / 100
		shield = min(int64(target.shieldEnergy), int64(math.Round(damage*factor)))
		target.shieldEnergy -= int(shield)
		if target.shieldEnergy == 0 {
			target.shields = false
		}
	}
	hullDamage := penetration
	cfg := gs.rules.Subsystems.CriticalHits
	var chance float64
	if penetration > 0 {
		if roll != nil {
			chance = *roll
		} else {
			chance = gs.rng.Float64()
		}
	}
	if penetration > 0 && penetration*(chance+float64(cfg.Offset)/100) >= float64(cfg.Threshold) {
		device := pb.SubsystemReport_Device(1 + gs.rng.IntN(int(pb.SubsystemReport_SENSORS)))
		deviceDamage := penetration * float64(cfg.Device) / 100
		target.damage[device] += int(math.Round(deviceDamage))
		if device == shieldDevice {
			target.shields = false
		}
		hullDamage = penetration - deviceDamage + (2*gs.rng.Float64()-1)*float64(cfg.Variance)
	}
	hull = min(int64(max(0, caps.HullCapacity-target.hullDamage)), int64(math.Round(max(0, hullDamage))))
	target.hullDamage += int(hull)
	return hull, shield
}

func (gs *GameSession) shieldStrength(s *ship) float64 {
	if !s.shields {
		return 0
	}
	capacity := gs.shipCapacity(s).ShieldCapacity
	critical := gs.rules.Subsystems.Critical
	reliability := float64(max(0, critical-s.damage[pb.SubsystemReport_DEFLECTOR_SHIELDS])) / float64(critical)
	return float64(s.shieldEnergy) / float64(capacity) * reliability
}

func (gs *GameSession) phaserBank(s *ship) (int, int64) {
	tick := int64(gs.CurrentStardate)
	if len(s.phaserReady) == 0 {
		return 0, tick
	}
	earliest := slices.Min(s.phaserReady)
	if earliest > tick && len(s.phaserReady) < gs.rules.Phasers.Banks {
		return len(s.phaserReady), tick
	}
	return slices.Index(s.phaserReady, earliest), earliest
}

func (gs *GameSession) dischargePhaser(shooter *ship, at point, power, bank int, shielded bool) (float64, int64) {
	cfg := gs.rules.Phasers
	control := pb.SubsystemReport_PHASER_CONTROL
	tick := int64(gs.CurrentStardate)
	shooter.cloaked = false
	shooter.recloakAt = tick + int64(gs.rules.Cloaking.Delay)
	shooter.redUntil = tick + int64(gs.rules.Alerts.Red)
	attenuation := (float64(cfg.Attenuation.Minimum) + gs.rng.Float64()*float64(cfg.Attenuation.Maximum-cfg.Attenuation.Minimum)) / 100
	damage := float64(power) * math.Pow(attenuation, float64(shooter.pos.distance(at)))
	if shooter.damage[control] > 0 || shooter.damage[pb.SubsystemReport_COMPUTER] > 0 {
		damage *= float64(cfg.Degraded) / 100
	}
	if shooter.profile == "trainer" {
		damage *= float64(gs.rules.Weapons.Trainer) / 100
	}
	if !shielded {
		damage *= float64(cfg.Unshielded)
	}
	if cfg.Overheating.Enabled {
		excess := int64(1+gs.rng.IntN(100))*int64(power) - int64(cfg.Overheating.Threshold)
		if excess > 0 {
			severity := int64(cfg.Overheating.Excess)
			shooter.damage[control] += int((excess + severity - 1) / severity)
		}
	}
	ready := tick + int64(cfg.Cooldown.Base) + int64(shooter.damage[control]/cfg.Cooldown.Damage)
	if bank == len(shooter.phaserReady) {
		shooter.phaserReady = append(shooter.phaserReady, ready)
	} else {
		shooter.phaserReady[bank] = ready
	}

	return damage, ready
}

func (gs *GameSession) phaserShipImpact(attackerName, targetName string, attacker, target *ship, damage float64) (*pb.CombatEvent, bool) {
	target.redUntil = int64(gs.CurrentStardate) + int64(gs.rules.Alerts.Red)
	before := target.damage
	hull, shield := gs.applyShipHit(target, damage)
	destroyed := target.hullDamage >= gs.shipCapacity(target).HullCapacity
	gs.scoreShipHit(gs.weaponSource(attackerName, attacker), targetName, target, hull, subsystemIncrease(before, target.damage), destroyed)
	return gs.publishPhaser(attackerName, targetName, attacker, target, hull, shield, destroyed), destroyed
}
