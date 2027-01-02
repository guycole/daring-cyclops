package session

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"io"
	"strconv"
	"time"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	clientcfg "github.com/guycole/daring-cyclops/internal/client"
	"google.golang.org/grpc/status"
)

// RunMovement keeps the request ID visible on transport errors so the same
// action can be retried safely even if the first connection was lost.
func RunMovement(ctx context.Context, command string, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", 15*time.Second, "maximum wait for movement completion")
	req := &pb.MoveShipRequest{}
	fs.StringVar(&req.SessionId, "session", "", "session ID")
	fs.StringVar(&req.PlayerName, "player", "", "player name")
	fs.StringVar(&req.RequestId, "request-id", "", "reuse only for an identical retry")
	switch command {
	case "move":
		req.Mode = pb.MovementMode_MOVEMENT_MODE_MOVE
	case "impulse":
		req.Mode = pb.MovementMode_MOVEMENT_MODE_IMPULSE
	case "gate":
		req.Mode = pb.MovementMode_MOVEMENT_MODE_GATE
	default:
		return fmt.Errorf("unknown movement command %q", command)
	}
	if command != "gate" {
		req.Destination = &pb.Position{}
		fs.BoolVar(&req.Relative, "relative", false, "interpret x and y as offsets")
		coord := func(name string, v *int32) {
			fs.Func(name, "signed "+name+" coordinate", func(s string) error {
				n, err := strconv.ParseInt(s, 10, 32)
				*v = int32(n)
				return err
			})
		}
		coord("x", &req.Destination.X)
		coord("y", &req.Destination.Y)
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || req.SessionId == "" || req.PlayerName == "" || cfg.Timeout <= 0 {
		return fmt.Errorf("provide -session, -player and a positive timeout; no positional arguments")
	}
	if command != "gate" {
		coords := 0
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "x" || f.Name == "y" {
				coords++
			}
		})
		if coords != 2 {
			return fmt.Errorf("both -x and -y are required")
		}
	}
	if req.RequestId == "" {
		req.RequestId = rand.Text()
	}
	conn, rpcCtx, cancel, err := dial(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer cancel()
	resp, err := pb.NewSessionServiceClient(conn).MoveShip(rpcCtx, req)
	if err != nil {
		for _, d := range status.Convert(err).Details() {
			if reason, ok := d.(*pb.MovementFailure); ok {
				if reason.RetryAfterTicks > 0 {
					return fmt.Errorf("%s: %s (ready in %d ticks)", command, reason.Reason, reason.RetryAfterTicks)
				}
				return fmt.Errorf("%s: %s", command, reason.Reason)
			}
		}
		return fmt.Errorf("%s (request ID %s): %w", command, req.RequestId, err)
	}
	if resp.Position == nil {
		return fmt.Errorf("missing position in movement response")
	}
	result := "arrived"
	if resp.Destroyed {
		result = "destroyed"
	} else if resp.Obstructed {
		result = "obstructed"
	}
	fmt.Fprintf(out, "%s: %s at (%d, %d), tick %d, energy %d\n", command, result, resp.Position.X, resp.Position.Y, resp.CompletedTick, resp.ShipEnergy)
	return nil
}
