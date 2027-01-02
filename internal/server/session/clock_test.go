package session

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/settings"
)

func TestPacingAndIsolation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rules := settings.Defaults()
		rules.Simulation.Interval = 250 * time.Millisecond
		r := NewRegistryWithSettings(rules)
		defer r.Close()
		a, b := r.create(SessionConfig{}), r.create(SessionConfig{})
		svc := NewService(r)
		for _, name := range []string{"A", "B"} {
			if err := a.AddPlayerToLobby(name, SideEmpire); err != nil {
				t.Fatal(err)
			}
		}
		activate := func(name string) {
			t.Helper()
			if _, err := svc.ActivateShip(t.Context(), &pb.ActivateShipRequest{SessionId: a.ID, PlayerName: name}); err != nil {
				t.Fatal(err)
			}
		}
		wait := func(d time.Duration, want float64) {
			t.Helper()
			time.Sleep(d)
			synctest.Wait()
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.CurrentStardate != want || b.CurrentStardate != 0 {
				t.Fatalf("clocks %v, %v, want %v, 0", a.CurrentStardate, b.CurrentStardate, want)
			}
		}
		wait(time.Minute, 0)
		activate("A")
		wait(249*time.Millisecond, 0)
		wait(time.Millisecond, 1)
		activate("B")
		wait(59*time.Second+750*time.Millisecond, 240)
		a.mu.Lock()
		a.State = SessionStateEnded
		a.stopClock()
		a.mu.Unlock()
		wait(time.Second, 240)
	})
}

func TestOrderedEventsAndSerialization(t *testing.T) {
	for range 100 {
		gs := &GameSession{State: SessionStateActive, CurrentStardate: 4, rules: standardSettings}
		var trace []string
		add := func(tick int64, name string) {
			if err := gs.schedule(tick, func() { trace = append(trace, name) }); err != nil {
				t.Fatal(err)
			}
		}
		if gs.schedule(4, func() {}) == nil {
			t.Fatal("current tick accepted")
		}
		add(7, "A")
		if err := gs.schedule(6, func() { trace = append(trace, "B"); add(7, "D") }); err != nil {
			t.Fatal(err)
		}
		add(7, "C")
		if data, err := gs.Save(); data != nil || !errors.Is(err, ErrSerializationUnsupported) {
			t.Fatal(data, err)
		}
		if err := gs.Restore(nil); !errors.Is(err, ErrSerializationUnsupported) {
			t.Fatal(err)
		}
		gs.advance()
		gs.advance()
		if !slices.Equal(trace, []string{"B"}) {
			t.Fatal(trace)
		}
		gs.advance()
		gs.advance()
		if !slices.Equal(trace, []string{"B", "A", "C", "D"}) {
			t.Fatal(trace)
		}
		if err := gs.schedule(9, func() { gs.State = SessionStateEnded }); err != nil {
			t.Fatal(err)
		}
		add(9, "late")
		gs.advance()
		if len(trace) != 4 || gs.schedule(10, func() {}) == nil {
			t.Fatal("event after end")
		}
	}
}

func TestScheduledRespawn(t *testing.T) {
	gs := NewSession("test", SessionConfig{RespawnWaitTicks: 8})
	gs.State = SessionStateActive
	if err := gs.AddPlayerToLobby("Kirk", SideFederation); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AssignShip("Kirk", ""); err != nil {
		t.Fatal(err)
	}
	if err := gs.KillPlayer("Kirk"); err != nil {
		t.Fatal(err)
	}
	for range 7 {
		gs.advance()
	}
	if len(gs.KillQueue) != 1 || gs.CountLobby(SideFederation) != 0 {
		t.Fatal("early release")
	}
	gs.advance()
	if len(gs.KillQueue) != 0 || gs.CountLobby(SideFederation) != 1 || gs.CountActive(SideFederation) != 0 {
		t.Fatal("not returned to lobby")
	}
}

func TestEmptyGameGraceAndConquest(t *testing.T) {
	rules := settings.Defaults()
	rules.Session.Inactivity = 2
	rules.Session.Grace = 3
	gs := newSession("solo", SessionConfig{}, rules)
	gs.State = SessionStateActive
	if err := gs.AddPlayerToLobby("Kirk", SideFederation); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AssignShip("Kirk", ""); err != nil {
		t.Fatal(err)
	}
	gs.advance()
	if gs.State != SessionStateActive || len(gs.ships) != 1 {
		t.Fatal("solo game ended prematurely")
	}
	gs.advance()
	if len(gs.players) != 0 || len(gs.ships) != 0 || gs.emptyDeadline != 5 {
		t.Fatal("inactivity did not release ship")
	}
	gs.advance()
	if err := gs.AddPlayerToLobby("Kirk", SideFederation); err != nil {
		t.Fatal(err)
	}
	if gs.emptyDeadline != 0 {
		t.Fatal("rejoin did not cancel expiry")
	}
	for range 4 {
		gs.advance()
	}
	if gs.State != SessionStateActive {
		t.Fatal("expired at stale deadline")
	}
	gs.advance()
	if gs.State != SessionStateEnded || gs.WinningSide != SideUnspecified {
		t.Fatal("expected abandonment")
	}
}
