package session

import (
	"math"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"github.com/guycole/daring-cyclops/internal/server/settings"
)

const acheronName = "Acheron"

type acheronState struct {
	initialDone, pending, busy, engaged bool
	ticket                              uint64
	moveAt, attackAt, actionAt          int64
	score                               scoreTotal
}

func (s *ship) isAcheron() bool { return s != nil && s.profile == "acheron" }

func (gs *GameSession) shipCapacity(s *ship) settings.Profile {
	if s.isAcheron() {
		return settings.Profile{HullCapacity: gs.rules.Acheron.Hull, ShieldCapacity: gs.rules.Acheron.Shield}
	}
	return gs.rules.ShipEnergy.Profiles[s.profile]
}

func (gs *GameSession) weaponSource(name string, s *ship) combatSource {
	if s.isAcheron() {
		return combatSource{npc: true, percent: 100}
	}
	return gs.sourceAtLaunch(name)
}

func (gs *GameSession) destroyCombatShip(name string, s *ship) {
	if s.isAcheron() {
		if s == gs.acheron {
			gs.destroyAcheron()
		}
		return
	}
	_ = gs.KillPlayer(name)
}

func (gs *GameSession) eligibleAcheronPopulation() bool {
	return gs.Config.AcheronEnabled && gs.State == SessionStateActive && !gs.clock.stopped && len(gs.players) >= 1 && len(gs.players) <= 3
}

func (gs *GameSession) startAcheron() {
	if !gs.Config.AcheronEnabled {
		return
	}
	_ = gs.schedule(int64(gs.CurrentStardate)+int64(gs.rules.Acheron.InitialDelay), func() {
		if gs.npc.initialDone {
			return
		}
		gs.npc.initialDone = true
		if gs.eligibleAcheronPopulation() && !gs.spawnAcheron() {
			gs.scheduleAcheronAttempt(int64(gs.rules.Acheron.Retry), true)
		}
	})
}

func (gs *GameSession) reconcileAcheron() {
	if !gs.npc.initialDone || gs.acheron != nil {
		return
	}
	if !gs.eligibleAcheronPopulation() {
		if gs.npc.pending {
			gs.npc.ticket++
			gs.npc.pending = false
		}
		return
	}
	if !gs.npc.pending {
		gs.scheduleAcheronAttempt(int64(len(gs.players))*int64(gs.rules.Acheron.RespawnDelay), false)
	}
}

func (gs *GameSession) scheduleAcheronAttempt(delay int64, initial bool) {
	gs.npc.ticket++
	ticket := gs.npc.ticket
	gs.npc.pending = true
	if err := gs.schedule(int64(gs.CurrentStardate)+delay, func() {
		if ticket != gs.npc.ticket {
			return
		}
		gs.npc.pending = false
		if !gs.eligibleAcheronPopulation() || gs.acheron != nil {
			return
		}
		if (initial || gs.rng.IntN(100) < gs.rules.Acheron.RespawnChance) && gs.spawnAcheron() {
			return
		}
		gs.scheduleAcheronAttempt(int64(gs.rules.Acheron.Retry), initial)
	}); err != nil {
		gs.npc.pending = false
	}
}

func (gs *GameSession) spawnAcheron() bool {
	if gs.acheron != nil {
		return true
	}
	var choices []point
	for x := range gs.Galaxy {
		for y, tile := range gs.Galaxy[x] {
			p := point{x, y}
			if tile.Object == galaxy.Empty && !gs.mines[p] && !gs.occupied(p, nil) {
				choices = append(choices, p)
			}
		}
	}
	if len(choices) == 0 {
		return false
	}
	tick := int64(gs.CurrentStardate)
	gs.acheron = &ship{
		profile: "acheron", pos: choices[gs.rng.IntN(len(choices))], device: true, cloaked: true,
		shieldEnergy: gs.rules.Acheron.Shield, lifeTicks: gs.rules.Subsystems.LifeSupport.Ticks,
	}
	gs.npc.actionAt, gs.npc.moveAt, gs.npc.attackAt = tick+1, tick+1, tick+1
	gs.npc.engaged, gs.npc.busy = false, false
	gs.publishCombat(&pb.CombatEvent{Outcome: pb.CombatEvent_ACHERON_ACTIVITY}, nil, nil, nil)
	return true
}

func (gs *GameSession) destroyAcheron() {
	if gs.acheron == nil {
		return
	}
	gs.acheron.device = false
	gs.acheron = nil
	gs.npc.busy, gs.npc.engaged = false, false
	gs.reconcileAcheron()
}

type acheronTarget struct {
	at     point
	player string
	ship   *ship
	base   galaxy.Object
}

func squaredDistance(a, b point) int {
	d := a.sub(b)
	return d.x*d.x + d.y*d.y
}

func (gs *GameSession) chooseAcheronTarget(a *ship, radius int) (acheronTarget, bool) {
	best := math.MaxInt
	var choices []acheronTarget
	consider := func(t acheronTarget) {
		if a.pos == t.at || a.pos.distance(t.at) > radius {
			return
		}
		distance := squaredDistance(a.pos, t.at)
		if distance < best {
			choices = choices[:0]
			best = distance
		}
		if distance == best {
			choices = append(choices, t)
		}
	}
	for _, slots := range []*[shipsPerSide]ShipSlot{&gs.FederationSlots, &gs.EmpireSlots} {
		for _, slot := range slots {
			if s := gs.ships[slot.PlayerName]; s != nil && !s.cloaked && s.inNormalSpace() {
				consider(acheronTarget{at: s.pos, player: slot.PlayerName, ship: s})
			}
		}
	}
	area := window(a.pos, point{min(radius, galaxy.Size), min(radius, galaxy.Size)})
	for x := area.lo.x; x <= area.hi.x; x++ {
		for y := area.lo.y; y <= area.hi.y; y++ {
			if object := gs.Galaxy[x][y].Object; object == galaxy.FederationBase || object == galaxy.EmpireBase {
				consider(acheronTarget{at: point{x, y}, base: object})
			}
		}
	}
	if len(choices) == 0 {
		return acheronTarget{}, false
	}
	if len(choices) == 1 {
		return choices[0], true
	}
	return choices[gs.rng.IntN(len(choices))], true
}

func (gs *GameSession) acheronLocalRange(a *ship) int {
	return min(gs.acheronSensorRange(a), gs.rules.Acheron.AttackRange)
}

func (gs *GameSession) acheronSensorRange(a *ship) int {
	return deviceRange(gs.rules.Sensors.Maximum, a.damage[pb.SubsystemReport_SENSORS], gs.rules.Subsystems.Critical)
}

func (gs *GameSession) runAcheron() {
	a := gs.acheron
	tick := int64(gs.CurrentStardate)
	if a == nil || gs.npc.busy || tick < gs.npc.actionAt {
		return
	}
	radius := gs.acheronLocalRange(a)
	target, local := gs.chooseAcheronTarget(a, radius)
	if local {
		if gs.npc.engaged && !a.shields && a.shieldEnergy > 0 && gs.deviceCheck(a, pb.SubsystemReport_DEFLECTOR_SHIELDS) {
			a.shields = true
			a.cloaked = false
		}
		if tick >= gs.npc.attackAt {
			gs.acheronAttack(a, target)
		}
		return
	}
	gs.npc.engaged = false
	a.shields = false
	if tick >= a.recloakAt && a.device {
		a.cloaked = true
	}
	if tick < gs.npc.moveAt {
		return
	}
	target, found := gs.chooseAcheronTarget(a, galaxy.Size)
	gs.moveAcheron(a, target.at, found)
}

func (gs *GameSession) moveAcheron(a *ship, goal point, pursuit bool) {
	limit := deviceRange(gs.rules.Acheron.MoveLimit, a.damage[pb.SubsystemReport_WARP_ENGINES], gs.rules.Subsystems.Critical)
	radius := max(1, min(limit, galaxy.Size))
	area := window(a.pos, point{radius, radius})
	var choices []point
	best := math.MaxInt
	for x := area.lo.x; x <= area.hi.x; x++ {
		for y := area.lo.y; y <= area.hi.y; y++ {
			p := point{x, y}
			if p == a.pos || gs.Galaxy[x][y].Object != galaxy.Empty || (gs.mines[p] && a.pos.distance(p) <= gs.acheronSensorRange(a)) || gs.occupied(p, a) {
				continue
			}
			arrival := gs.trace(a, p)
			if arrival == a.pos || gs.Galaxy[arrival.x][arrival.y].Object == galaxy.BlackHole {
				continue
			}
			distance := squaredDistance(arrival, goal)
			if pursuit && distance < best {
				best = distance
				choices = choices[:0]
			}
			if !pursuit || distance == best {
				choices = append(choices, p)
			}
		}
	}
	if len(choices) == 0 {
		return
	}
	p := choices[0]
	if len(choices) > 1 {
		p = choices[gs.rng.IntN(len(choices))]
	}
	mode := pb.MovementMode_MOVEMENT_MODE_MOVE
	if a.pos.distance(p) == 1 {
		mode = pb.MovementMode_MOVEMENT_MODE_IMPULSE
	}
	origin := a.pos
	dest, duration, err := gs.engage(a, &pb.MoveShipRequest{Mode: mode, Destination: p.proto()})
	if duration == 0 {
		return
	}
	tick := int64(gs.CurrentStardate)
	gs.npc.busy = true
	if err == nil {
		a.transit = mode
		gs.npc.moveAt = tick + int64(gs.rules.Acheron.MoveInterval)
	}
	_ = gs.schedule(tick+int64(duration), func() {
		if gs.acheron != a {
			return
		}
		gs.npc.busy = false
		if err != nil {
			return
		}
		end := a.pos.add(dest.sub(origin))
		if end.valid() {
			a.pos = gs.trace(a, end)
		}
		a.transit = pb.MovementMode_MOVEMENT_MODE_UNSPECIFIED
		if gs.arrivalDestroyed(a) {
			gs.destroyAcheron()
		}
	})
}

func (gs *GameSession) acheronAttack(a *ship, target acheronTarget) {
	cfg := gs.rules.Acheron
	tick := int64(gs.CurrentStardate)
	bank, ready := gs.phaserBank(a)
	distance := a.pos.distance(target.at)
	phaser := a.damage[pb.SubsystemReport_PHASER_CONTROL] < gs.rules.Subsystems.Critical && ready <= tick && distance <= gs.rules.Phasers.Range
	torpedo := a.damage[pb.SubsystemReport_TORPEDO_TUBES] < gs.rules.Subsystems.Critical && distance <= gs.rules.Torpedoes.Range
	if !phaser && !torpedo {
		return
	}
	usePhaser := phaser && (!torpedo || gs.rng.IntN(100) < cfg.PhaserChance)
	gs.npc.attackAt = tick + int64(cfg.AttackInterval)
	gs.npc.engaged = true
	if !usePhaser {
		gs.npc.busy = true
		gs.acheronLaunch(a, target, 0)
		return
	}
	if target.ship != nil {
		damage, _ := gs.dischargePhaser(a, target.at, cfg.Power, bank, target.ship.shields)
		if _, destroyed := gs.phaserShipImpact(acheronName, target.player, a, target.ship, damage); destroyed {
			gs.destroyCombatShip(target.player, target.ship)
		}
		return
	}
	damage, _ := gs.dischargePhaser(a, target.at, cfg.Power, bank, true)
	gs.damageBase(target.at, int(math.Round(damage)), gs.weaponSource(acheronName, a))
	gs.publishCombat(&pb.CombatEvent{
		Weapon: pb.CombatEvent_PHASER, Outcome: pb.CombatEvent_IMPACT, Hit: true, Attacker: gs.participant(acheronName, a),
		Target: &pb.CombatParticipant{ShipName: "Starbase", Position: target.at.proto()}, Impact: target.at.proto(),
	}, a, nil, nil)
}

func (gs *GameSession) acheronAim(a *ship, target acheronTarget) point {
	radius := gs.acheronSensorRange(a)
	area := window(target.at, point{1, 1})
	var choices []point
	for x := area.lo.x; x <= area.hi.x; x++ {
		for y := area.lo.y; y <= area.hi.y; y++ {
			p := point{x, y}
			if gs.Galaxy[x][y].Object == galaxy.Star && a.pos.distance(p) <= min(radius, gs.rules.Torpedoes.Range) {
				choices = append(choices, p)
			}
		}
	}
	if len(choices) == 0 {
		return target.at
	}
	if len(choices) == 1 {
		return choices[0]
	}
	return choices[gs.rng.IntN(len(choices))]
}

func (gs *GameSession) acheronLaunch(a *ship, target acheronTarget, launched int64) {
	cfg := gs.rules.Torpedoes
	tick := int64(gs.CurrentStardate)
	misfire := gs.launchTorpedo(a, acheronName, gs.acheronAim(a, target))
	launched++
	if launched >= int64(gs.rules.Acheron.Burst) || misfire && cfg.Misfire.Abort || a.damage[pb.SubsystemReport_TORPEDO_TUBES] >= gs.rules.Subsystems.Critical {
		gs.acheronReload(a, launched)
		return
	}
	_ = gs.schedule(tick+int64(cfg.BurstInterval), func() {
		if gs.acheron != a {
			return
		}
		next, ok := gs.chooseAcheronTarget(a, min(gs.acheronLocalRange(a), cfg.Range))
		if !ok || a.damage[pb.SubsystemReport_TORPEDO_TUBES] >= gs.rules.Subsystems.Critical {
			gs.acheronReload(a, launched)
			return
		}
		gs.acheronLaunch(a, next, launched)
	})
}

func (gs *GameSession) acheronReload(a *ship, launched int64) {
	cfg := gs.rules.Torpedoes.Reload
	delay := launched * (int64(cfg.Base) + int64(a.damage[pb.SubsystemReport_TORPEDO_TUBES]/cfg.Damage))
	_ = gs.schedule(int64(gs.CurrentStardate)+delay, func() {
		if gs.acheron == a {
			gs.npc.busy = false
		}
	})
}

func (gs *GameSession) relocateAcheron(sender point) {
	a := gs.acheron
	if a == nil || gs.rng.IntN(100) >= gs.rules.Acheron.TellRelocation {
		return
	}
	offset := gs.rng.IntN(10) - 4
	for dx := offset; dx <= 10; dx++ {
		for dy := offset; dy <= 10; dy++ {
			p := sender.add(point{dx, dy})
			if !p.valid() || gs.occupied(p, nil) || gs.mines[p] {
				continue
			}
			tile := gs.Galaxy[p.x][p.y]
			if tile.Object == galaxy.Empty && (!tile.Void || a.device) {
				a.pos = p
				return
			}
		}
	}
}
