package session

import (
	"sync"
	"testing"

	sessionv1 "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Exercise the service with explicit stardates until the simulation clock
// owns advancement. No polling call should change the queue or the clock.
func TestRespawnCountdownBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name             string
		configured, wait int32
	}{
		{"default", 0, 120}, {"single tick", 1, 1}, {"override", 8, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := newTestService(t)
			cfg := SessionConfig{RespawnWaitTicks: tc.configured}
			cfg.ApplyDefaults()
			gs := svc.registry.create(cfg)
			gs.State = SessionStateActive
			gs.CurrentStardate = 40
			if err := gs.AddPlayerToLobby("Viper", SideEmpire); err != nil {
				t.Fatal(err)
			}
			req := &sessionv1.ActivateShipRequest{SessionId: gs.ID, PlayerName: "Viper"}
			active, err := svc.ActivateShip(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			if err := gs.KillPlayer("Viper"); err != nil {
				t.Fatal(err)
			}
			deadline := 40 + float64(tc.wait)
			query := &sessionv1.GetKillQueueStatusRequest{SessionId: gs.ID, PlayerName: "Viper"}
			for _, remaining := range []int32{tc.wait, 1, 1} {
				gs.CurrentStardate = deadline - float64(remaining)
				got, err := svc.GetKillQueueStatus(t.Context(), query)
				if err != nil {
					t.Fatal(err)
				}
				if !got.InKillQueue || got.TicksRemaining != remaining || got.EligibleAtStardate != deadline || got.CurrentStardate != deadline-float64(remaining) {
					t.Fatalf("want %d ticks remaining until %v, got %v", remaining, deadline, got)
				}
				if err := gs.RespawnToLobby("Viper"); err == nil {
					t.Fatal("released before deadline")
				}
				if _, err := svc.ActivateShip(t.Context(), req); status.Code(err) != codes.FailedPrecondition {
					t.Fatalf("queued activation: %v", err)
				}
			}
			gs.CurrentStardate = deadline
			if err := gs.RespawnToLobby("Viper"); err != nil {
				t.Fatal(err)
			}
			if err := gs.RespawnToLobby("Viper"); err == nil {
				t.Fatal("released twice")
			}
			got, err := svc.GetKillQueueStatus(t.Context(), query)
			if err != nil || got.InKillQueue || got.TicksRemaining != 0 || gs.CountLobby(SideEmpire) != 1 || gs.CountActive(SideEmpire) != 0 {
				t.Fatalf("expected Empire lobby at expiry: %v, %v", got, err)
			}
			next, err := svc.ActivateShip(t.Context(), req)
			if err != nil || next.GetSide() != active.GetSide() {
				t.Fatalf("reactivation: %v, %v", next, err)
			}
			if err := gs.KillPlayer("Viper"); err != nil {
				t.Fatal(err)
			}
			if err := gs.RespawnToLobby("Viper"); err == nil {
				t.Fatal("old deadline released a later death")
			}
		})
	}
}

func TestConcurrentSessionSnapshots(t *testing.T) {
	svc := newTestService(t)
	var wg sync.WaitGroup
	for _, start := range []int{0, 1000} {
		gs := svc.registry.create(SessionConfig{RespawnWaitTicks: 120})
		gs.State = SessionStateActive
		gs.CurrentStardate = float64(start)
		if err := gs.AddPlayerToLobby("Viper", SideFederation); err != nil {
			t.Fatal(err)
		}
		if _, err := gs.AssignShip("Viper", ""); err != nil {
			t.Fatal(err)
		}
		if err := gs.KillPlayer("Viper"); err != nil {
			t.Fatal(err)
		}
		wg.Go(func() {
			for range 100 {
				gs.mu.Lock()
				gs.CurrentStardate++
				gs.mu.Unlock()
			}
		})
		wg.Go(func() {
			req := &sessionv1.GetKillQueueStatusRequest{SessionId: gs.ID, PlayerName: "Viper"}
			for range 100 {
				got, err := svc.GetKillQueueStatus(t.Context(), req)
				if err != nil {
					t.Error(err)
					return
				}
				if !got.InKillQueue || got.EligibleAtStardate != float64(start+120) || got.CurrentStardate+float64(got.TicksRemaining) != got.EligibleAtStardate {
					t.Errorf("session %s inconsistent snapshot: %v", gs.ID, got)
					return
				}
			}
		})
	}
	wg.Wait()
}
