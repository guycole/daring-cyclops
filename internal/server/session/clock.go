package session

import (
	"errors"
	"github.com/guycole/daring-cyclops/internal/server/records"
	"time"

	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

// Events for the same tick are appended under the session lock. Slice order
// is acceptance order, including events scheduled by earlier callbacks.
type scheduledEvent struct {
	sequence uint64
	run      func()
}
type timeline struct {
	pending  map[int64][]scheduledEvent
	sequence uint64
	timer    *time.Timer
	stopped  bool
}

func (gs *GameSession) schedule(due int64, run func()) error {
	if gs.State == SessionStateEnded || gs.clock.stopped || due <= int64(gs.CurrentStardate) || run == nil {
		return errors.New("invalid event or deadline")
	}
	if gs.clock.pending == nil {
		gs.clock.pending = make(map[int64][]scheduledEvent)
	}
	gs.clock.sequence++
	gs.clock.pending[due] = append(gs.clock.pending[due], scheduledEvent{gs.clock.sequence, run})
	return nil
}

// startClock is called once, at the first successful activation. Re-arm
// after each committed tick to avoid a catch-up burst after a late wake.
func (gs *GameSession) startClock() {
	if gs.clock.timer != nil || gs.clock.stopped {
		return
	}
	gs.startDefenses()
	gs.startAcheron()
	interval := gs.rules.Simulation.Interval
	gs.clock.timer = time.AfterFunc(interval, func() {
		gs.mu.Lock()
		defer gs.mu.Unlock()
		gs.advance()
		if gs.State == SessionStateActive && !gs.clock.stopped {
			gs.clock.timer.Reset(interval)
		}
	})
}

func (gs *GameSession) stopClock() {
	gs.clock.stopped = true
	if gs.clock.timer != nil {
		gs.clock.timer.Stop()
	}
	gs.clock.pending = nil
	gs.projectiles = nil
	for player, ship := range gs.ships {
		gs.closeRadio(ship)
		gs.releaseTow(ship)
		gs.cancelMovement(player)
	}
}

// advance processes exactly one tick with the session lock held.
func (gs *GameSession) advance() {
	if gs.State != SessionStateActive || gs.clock.stopped {
		return
	}
	gs.CurrentStardate++
	tick := int64(gs.CurrentStardate)
	gates := gs.rules.Stargates
	for _, p := range gs.gates {
		s := &gs.Galaxy[p.x][p.y]
		if s.Object == galaxy.Gate {
			s.Energy = min(gates.Energy, s.Energy+gates.Recharge)
			gs.changeGateIntegrity(p, gates.Repair)
		}
	}
	for _, s := range gs.ships {
		repair := gs.rules.Subsystems.Repairs.Automatic
		for i, d := range s.damage {
			s.damage[i] = max(0, d-repair)
		}
	}
	if npc := gs.acheron; npc != nil {
		npc.shieldEnergy = int(min(int64(gs.rules.Acheron.Shield), int64(npc.shieldEnergy)+int64(gs.rules.Acheron.Recharge)))
		for i, damage := range npc.damage {
			npc.damage[i] = max(0, damage-gs.rules.Subsystems.Repairs.Automatic)
		}
	}
	gs.rechargeInstallations()
	events := gs.clock.pending[tick]
	delete(gs.clock.pending, tick)
	for _, event := range events {
		event.run()
		if gs.State == SessionStateEnded || gs.clock.stopped {
			gs.stopClock()
			return
		}
	}
	if gs.Galaxy == nil {
		return
	}
	// Commands completing on this tick may have repaired life support.
	for _, slots := range []*[shipsPerSide]ShipSlot{&gs.FederationSlots, &gs.EmpireSlots} {
		for _, slot := range slots {
			if slot.PlayerState != PlayerStateActive {
				continue
			}
			s := gs.ships[slot.PlayerName]
			if s != nil && s.dockAt != nil && gs.dockSource(s, slot.Side, *s.dockAt) == nil {
				s.dockAt = nil
			}
			if s != nil && s.onEmergencyAir(gs.rules.Subsystems.Critical) {
				s.lifeTicks--
				if s.lifeTicks <= 0 {
					_ = gs.KillPlayer(slot.PlayerName)
				}
			}
		}
	}
	if limit := gs.rules.Session.Inactivity; limit > 0 {
		for name, info := range gs.players {
			state := gs.slots(info.side)[info.shipSlotIndex].PlayerState
			if s := gs.ships[name]; s != nil && tick < s.redUntil {
				continue
			}
			if state != PlayerStateKillQueue && tick-info.lastActivity >= limit {
				gs.RemovePlayer(name)
			}
		}
	}
	if npc := gs.acheron; npc != nil {
		if npc.onEmergencyAir(gs.rules.Subsystems.Critical) {
			npc.lifeTicks--
			if npc.lifeTicks <= 0 {
				gs.destroyAcheron()
			}
		}
		gs.runAcheron()
	}
	checkAndApplyVictory(gs)
	if gs.State == SessionStateActive && gs.emptyDeadline > 0 && tick >= gs.emptyDeadline {
		gs.finishGame(records.Abandoned, SideUnspecified)
	}
}

var ErrSerializationUnsupported = errors.New("gameplay serialization is not supported")

func (gs *GameSession) Save() ([]byte, error) { return nil, ErrSerializationUnsupported }
func (gs *GameSession) Restore([]byte) error  { return ErrSerializationUnsupported }
