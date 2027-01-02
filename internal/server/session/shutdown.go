package session

import (
	"context"
	"strconv"
	"time"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func (r *Registry) BeginShutdown(deadline time.Time) {
	r.mu.Lock()
	if r.draining {
		r.mu.Unlock()
		return
	}
	r.draining = true
	r.shutdownDeadline = deadline
	r.mu.Unlock()
	r.AnnounceShutdown(secondsUntil(deadline))
}

func secondsUntil(deadline time.Time) int64 {
	return max(0, int64((time.Until(deadline)+time.Second-1)/time.Second))
}

func (r *Registry) AnnounceShutdown(seconds int64) {
	r.mu.RLock()
	deadline := r.shutdownDeadline
	r.mu.RUnlock()
	if deadline.IsZero() {
		return
	}
	for _, gs := range r.list() {
		gs.mu.Lock()
		if gs.State != SessionStateEnded {
			gs.shutdownDeadline = deadline
			gs.publishCombat(&pb.CombatEvent{Outcome: pb.CombatEvent_SERVER_SHUTDOWN, ShutdownSeconds: new(seconds)}, nil, nil, nil)
		}
		gs.mu.Unlock()
	}
}

// ShutdownHeaders advertises the current countdown on session RPCs.
func (r *Registry) ShutdownHeaders(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	if info.FullMethod != "/cyclops.ping.v1.PingService/Ping" {
		r.mu.RLock()
		deadline := r.shutdownDeadline
		r.mu.RUnlock()
		if !deadline.IsZero() {
			_ = grpc.SetHeader(ctx, metadata.Pairs("cyclops-shutdown-seconds", strconv.FormatInt(secondsUntil(deadline), 10)))
		}
	}
	return handler(ctx, req)
}
