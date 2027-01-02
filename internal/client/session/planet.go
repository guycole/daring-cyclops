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
)

func RunPlanetAction(ctx context.Context, command string, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	req := &pb.PlanetActionRequest{Planet: &pb.Position{}, Action: pb.PlanetActionRequest_CAPTURE}
	if command == "build" {
		req.Action = pb.PlanetActionRequest_BUILD
	}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", 30*time.Second, "maximum wait for command completion")
	fs.StringVar(&req.SessionId, "session", "", "session ID")
	fs.StringVar(&req.PlayerName, "player", "", "acting player")
	fs.StringVar(&req.RequestId, "request-id", "", "reuse for an identical retry")
	fs.BoolVar(&req.Relative, "relative", false, "interpret coordinates as offsets")
	for name, p := range map[string]*int32{"x": &req.Planet.X, "y": &req.Planet.Y} {
		fs.Func(name, "target planet coordinate", func(raw string) error {
			v, err := strconv.ParseInt(raw, 10, 32)
			if err == nil {
				*p = int32(v)
			}
			return err
		})
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	coords := 0
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "x" || f.Name == "y" {
			coords++
		}
	})
	if fs.NArg() != 0 || coords != 2 || req.SessionId == "" || req.PlayerName == "" || cfg.Timeout <= 0 {
		return fmt.Errorf("provide -session, -player, -x, -y and a positive timeout")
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
	result, err := pb.NewSessionServiceClient(conn).PlanetAction(rpcCtx, req)
	if err != nil {
		return fmt.Errorf("%s (request ID %s): %w", command, req.RequestId, err)
	}
	p := result.Position
	if p == nil {
		return fmt.Errorf("missing planet action position")
	}
	if result.Starbase {
		fmt.Fprintf(out, "Starbase completed at (%d, %d) on tick %d\n", p.X, p.Y, result.CompletedTick)
	} else if command == "build" {
		fmt.Fprintf(out, "Planet (%d, %d) fortified to level %d on tick %d\n", p.X, p.Y, result.Builds, result.CompletedTick)
	} else {
		fmt.Fprintf(out, "Planet (%d, %d) captured on tick %d\n", p.X, p.Y, result.CompletedTick)
	}
	fmt.Fprintf(out, "Ship energy debited %d, points awarded %s\n", result.EnergyDebited, formatPoints(result.PointsAwardedTenths))
	if result.DeviceDiscovered {
		fmt.Fprintln(out, "Acheron device discovered and installed.")
	}
	if result.ShipDestroyed {
		fmt.Fprintln(out, "Your ship was destroyed by the final defensive shot.")
	}
	return nil
}
