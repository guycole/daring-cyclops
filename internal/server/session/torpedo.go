package session

import (
	"math"
	"slices"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"github.com/guycole/daring-cyclops/internal/server/settings"
)

type torpedoFlight struct {
	launcher       *ship
	credit         combatSource
	source         *pb.CombatParticipant
	origin, pos    point
	dx, dy         float64
	step, distance int
	warned         map[*ship]bool
}

func (r *torpedoFlight) at(step int) point {
	return r.origin.add(point{int(math.Round(float64(step) * r.dx)), int(math.Round(float64(step) * r.dy))})
}

func (r *torpedoFlight) heading() pb.Heading {
	return compass(point{int(math.Round(r.dx * 10000)), int(math.Round(r.dy * 10000))})
}

func (gs *GameSession) beginBurst(s *ship, o *order, r *pb.TorpedoRequest) bool {
	fail := func(reason pb.WeaponOrderFailure_Reason) bool {
		o.err = weaponError(reason)
		gs.finish(s, nil, nil)
		return false
	}
	if len(r.Targets) > s.stores.ready {
		return fail(pb.WeaponOrderFailure_NO_AMMUNITION)
	}
	if s.damage[pb.SubsystemReport_TORPEDO_TUBES] >= gs.rules.Subsystems.Critical {
		return fail(pb.WeaponOrderFailure_DEVICE_DISABLED)
	}
	for _, position := range r.Targets {
		p := point{int(position.X), int(position.Y)}
		if !p.valid() || p == s.pos || s.pos.distance(p) > gs.rules.Torpedoes.Range {
			return fail(pb.WeaponOrderFailure_UNAVAILABLE)
		}
	}
	gs.launchBurstRound(s, o, r, &pb.TorpedoResponse{})
	return true
}

func (gs *GameSession) launchBurstRound(s *ship, o *order, r *pb.TorpedoRequest, response *pb.TorpedoResponse) {
	cfg := gs.rules.Torpedoes
	tick := int64(gs.CurrentStardate)
	aim := r.Targets[response.Launched]
	misfire := gs.launchTorpedo(s, r.PlayerName, point{int(aim.X), int(aim.Y)})
	response.Launched++
	response.Misfired = response.Misfired || misfire
	tubes := s.damage[pb.SubsystemReport_TORPEDO_TUBES]
	if int(response.Launched) < len(r.Targets) && !(misfire && cfg.Misfire.Abort) && tubes < gs.rules.Subsystems.Critical {
		if err := gs.schedule(tick+int64(cfg.BurstInterval), func() {
			if len(s.queue) > 0 && s.queue[0] == o {
				gs.launchBurstRound(s, o, r, response)
			}
		}); err == nil {
			return
		}
		gs.cancelMovement(r.PlayerName)
		return
	}
	delay := int64(response.Launched) * (int64(cfg.Reload.Base) + int64(tubes/cfg.Reload.Damage))
	if err := gs.schedule(tick+delay, func() {
		if len(s.queue) == 0 || s.queue[0] != o {
			return
		}
		response.CompletedTick = int64(gs.CurrentStardate)
		response.RemainingAmmunition = int32(s.stores.ready)
		o.weapon.result = response
		gs.finish(s, nil, nil)
		gs.startNext(s)
	}); err != nil {
		gs.cancelMovement(r.PlayerName)
	}
}

func (gs *GameSession) launchTorpedo(s *ship, name string, aim point) bool {
	cfg := gs.rules.Torpedoes
	tubes := pb.SubsystemReport_TORPEDO_TUBES
	signed := func(percent float64) float64 {
		if percent == 0 {
			return 0
		}
		return (2*gs.rng.Float64() - 1) * percent / 100
	}
	misfire := gs.rng.IntN(100) < cfg.Misfire.Chance
	damage := max(s.damage[tubes], s.damage[pb.SubsystemReport_COMPUTER])
	fraction := float64(min(damage, gs.rules.Subsystems.Critical)) / float64(gs.rules.Subsystems.Critical)
	drift := signed(float64(cfg.Accuracy.Normal)) + signed(float64(cfg.Accuracy.Damage)*fraction) + signed(float64(cfg.Accuracy.Shield)*gs.shieldStrength(s))
	if misfire {
		drift += signed(float64(cfg.Misfire.Drift))
		if gs.rng.IntN(100) < cfg.Misfire.DamageChance {
			s.damage[tubes] += cfg.Misfire.MinDamage + gs.rng.IntN(cfg.Misfire.MaxDamage-cfg.Misfire.MinDamage+1)
		}
	}
	delta := aim.sub(s.pos)
	length := float64(aim.distance(s.pos))
	dx, dy := float64(delta.x)/length, float64(delta.y)/length
	if math.Abs(dx) >= math.Abs(dy) {
		dy += drift
	} else {
		dx += drift
	}
	tick := int64(gs.CurrentStardate)
	if !s.isAcheron() {
		s.stores.ready--
	}
	s.cloaked = false
	s.recloakAt = tick + int64(gs.rules.Cloaking.Delay)
	s.redUntil = tick + int64(gs.rules.Alerts.Red)
	flight := &torpedoFlight{launcher: s, credit: gs.weaponSource(name, s), source: gs.participant(name, s), origin: s.pos, pos: s.pos, dx: dx, dy: dy, distance: cfg.Range, warned: make(map[*ship]bool)}
	gs.projectiles = append(gs.projectiles, flight)
	gs.scheduleFlight(flight)
	return misfire
}

func (gs *GameSession) scheduleFlight(r *torpedoFlight) {
	_ = gs.schedule(int64(gs.CurrentStardate)+1, func() {
		gs.warnIncoming(r)
		for range gs.rules.Torpedoes.PerTick {
			r.step++
			r.pos = r.at(r.step)
			if !r.pos.valid() {
				gs.finishFlight(r, pb.CombatEvent_MISSED, nil)
				return
			}
			if gs.intercept(r) {
				return
			}
			if r.step == r.distance {
				gs.finishFlight(r, pb.CombatEvent_MISSED, nil)
				return
			}
		}
		gs.scheduleFlight(r)
	})
}

func (gs *GameSession) finishFlight(r *torpedoFlight, outcome pb.CombatEvent_Outcome, target *ship) *pb.CombatEvent {
	if i := slices.Index(gs.projectiles, r); i >= 0 {
		gs.projectiles = slices.Delete(gs.projectiles, i, i+1)
	}
	event := &pb.CombatEvent{Weapon: pb.CombatEvent_TORPEDO, Attacker: r.source, Outcome: outcome, Hit: outcome == pb.CombatEvent_IMPACT}
	if r.pos.valid() && outcome != pb.CombatEvent_MISSED {
		event.Impact = r.pos.proto()
	}
	if target == nil {
		gs.publishCombat(event, r.launcher, nil, nil)
	}
	return event
}

func (gs *GameSession) intercept(r *torpedoFlight) bool {
	p := r.pos
	tile := &gs.Galaxy[p.x][p.y]
	if tile.Object == galaxy.BlackHole {
		gs.finishFlight(r, pb.CombatEvent_ABSORBED, nil)
		return true
	}
	for _, slots := range []*[shipsPerSide]ShipSlot{&gs.FederationSlots, &gs.EmpireSlots} {
		for _, slot := range slots {
			s := gs.ships[slot.PlayerName]
			if s != nil && s.pos == p && s.inNormalSpace() {
				gs.hitShipWithTorpedo(r, slot.PlayerName, s)
				return true
			}
		}
	}
	if a := gs.acheron; a != nil && a.pos == p && a.inNormalSpace() {
		gs.hitShipWithTorpedo(r, acheronName, a)
		return true
	}
	if gs.mines[p] {
		gs.finishFlight(r, pb.CombatEvent_IMPACT, nil)
		gs.explodeMine(p, r.credit, nil)
		return true
	}
	switch tile.Object {
	case galaxy.Empty:
		return false
	case galaxy.Star:
		gs.finishFlight(r, pb.CombatEvent_IMPACT, nil)
		gs.explodeStar(p, r.credit)
	case galaxy.Gate:
		gs.changeGateIntegrity(p, -gs.rollDamage(gs.rules.Stargates.TorpedoDamage))
		gs.finishFlight(r, pb.CombatEvent_IMPACT, nil)
	case galaxy.Planet:
		gs.damagePlanet(p, 1, r.credit)
		gs.finishFlight(r, pb.CombatEvent_IMPACT, nil)
	case galaxy.FederationBase, galaxy.EmpireBase:
		cfg := gs.rules.Torpedoes
		var deflected bool
		var v float64
		if cfg.Deflection.Enabled && tile.Shields > 0 {
			deflected, v = gs.deflect(float64(tile.Shields) / float64(gs.rules.Starbases.Shield))
		}
		if deflected {
			loss := int(math.Round(float64(gs.rules.Starbases.Shield) * float64(cfg.Deflection.Loss) * v / 100))
			old := tile.Shields
			tile.Shields = max(0, old-loss)
			gs.scoreBaseHit(r.credit, Side(allegiance(tile.Object)), int64(old-tile.Shields), false)
			gs.finishFlight(r, pb.CombatEvent_DEFLECTED, nil)
		} else {
			gs.damageBase(p, gs.rollDamage(cfg.Impact), r.credit)
			gs.finishFlight(r, pb.CombatEvent_IMPACT, nil)
		}
	}
	return true
}

func (gs *GameSession) rollDamage(r settings.DamageRange) int {
	return r.Minimum + gs.rng.IntN(r.Maximum-r.Minimum+1)
}

func (gs *GameSession) deflect(strength float64) (bool, float64) {
	u, v := gs.rng.Float64(), gs.rng.Float64()
	return v+float64(gs.rules.Torpedoes.Deflection.Offset)/100 <= strength*u, v
}

func (gs *GameSession) hitShipWithTorpedo(r *torpedoFlight, name string, target *ship) {
	cfg := gs.rules.Torpedoes
	capacity := gs.shipCapacity(target)
	before := target.damage
	var roll *float64
	var hull, shield int64
	outcome := pb.CombatEvent_IMPACT
	if cfg.Deflection.Enabled && target.shields && target.shieldEnergy > 0 {
		if success, v := gs.deflect(gs.shieldStrength(target)); success {
			shield = min(int64(target.shieldEnergy), int64(math.Round(float64(capacity.ShieldCapacity)*float64(cfg.Deflection.Loss)*v/100)))
			target.shieldEnergy -= int(shield)
			if target.shieldEnergy == 0 {
				target.shields = false
			}
			outcome = pb.CombatEvent_DEFLECTED
		} else {
			roll = &v
		}
	}
	if outcome == pb.CombatEvent_IMPACT {
		hull, shield = gs.applyShipHitWithRoll(target, float64(gs.rollDamage(cfg.Impact)), roll)
	}
	target.redUntil = int64(gs.CurrentStardate) + int64(gs.rules.Alerts.Red)
	destroyed := target.hullDamage >= capacity.HullCapacity
	gs.scoreShipHit(r.credit, name, target, hull, subsystemIncrease(before, target.damage), destroyed)
	event := gs.finishFlight(r, outcome, target)
	event.Target = gs.participant(name, target)
	gs.addHitDetails(event, target, hull, shield, destroyed)
	gs.publishCombat(event, r.launcher, target, nil)
	if destroyed {
		gs.destroyCombatShip(name, target)
	}
}

func (gs *GameSession) warnIncoming(r *torpedoFlight) {
	for _, slots := range []*[shipsPerSide]ShipSlot{&gs.FederationSlots, &gs.EmpireSlots} {
		for _, slot := range slots {
			gs.warnShip(r, gs.ships[slot.PlayerName], gs.players[slot.PlayerName])
		}
	}
	gs.warnShip(r, gs.acheron, nil)
}

func (gs *GameSession) warnShip(r *torpedoFlight, s *ship, recipient *playerInfo) {
	if s == nil || !s.inNormalSpace() || r.warned[s] || gs.Galaxy[r.pos.x][r.pos.y].Void && !s.device {
		return
	}
	radius := min(gs.rules.Sensors.Short, deviceRange(gs.rules.Sensors.Maximum, s.damage[pb.SubsystemReport_SENSORS], gs.rules.Subsystems.Critical))
	distance := s.pos.distance(r.pos)
	if distance == 0 || distance > radius {
		return
	}
	for step := r.step + 1; step <= r.distance; step++ {
		p := r.at(step)
		if !p.valid() {
			return
		}
		if p != s.pos {
			continue
		}
		if gs.deviceCheck(s, pb.SubsystemReport_SENSORS) && gs.deviceCheck(s, pb.SubsystemReport_COMPUTER) {
			r.warned[s] = true
			if recipient != nil {
				gs.publishCombat(&pb.CombatEvent{Weapon: pb.CombatEvent_TORPEDO, Outcome: pb.CombatEvent_INCOMING, IncomingBearing: compass(r.pos.sub(s.pos)), IncomingRange: int32(distance)}, nil, nil, recipient)
			}
		}
		return
	}
}
