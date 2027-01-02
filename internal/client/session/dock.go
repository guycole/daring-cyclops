package session

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"io"
	"strconv"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	clientcfg "github.com/guycole/daring-cyclops/internal/client"
)

func RunDock(ctx context.Context, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet("dock", flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", clientcfg.DefaultTimeout, "maximum wait for docking")
	req := &pb.DockShipRequest{Installation: &pb.Position{}}
	fs.StringVar(&req.SessionId, "session", "", "session ID")
	fs.StringVar(&req.PlayerName, "player", "", "player name")
	fs.StringVar(&req.FlagshipName, "flagship", "", "friendly Flagship ship name")
	fs.StringVar(&req.RequestId, "request-id", "", "reuse for an identical retry")
	coordinates := 0
	for name, value := range map[string]*int32{"x": &req.Installation.X, "y": &req.Installation.Y} {
		fs.Func(name, "installation coordinate", func(raw string) error {
			n, err := strconv.ParseInt(raw, 10, 32)
			if err != nil {
				return err
			}
			*value = int32(n)
			return nil
		})
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "x" || f.Name == "y" {
			coordinates++
		}
	})
	if fs.NArg() != 0 || req.SessionId == "" || req.PlayerName == "" || cfg.Timeout <= 0 || (req.FlagshipName == "" && coordinates != 2) || (req.FlagshipName != "" && coordinates != 0) {
		return fmt.Errorf("provide -session, -player, a positive timeout, and either -flagship or both -x and -y")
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
	result, err := pb.NewSessionServiceClient(conn).DockShip(rpcCtx, req)
	if err != nil {
		return fmt.Errorf("dock (request ID %s): %w", req.RequestId, err)
	}
	var destination string
	if result.FlagshipName != "" {
		destination = "with " + result.FlagshipName
	} else if p := result.Installation; p != nil {
		destination = fmt.Sprintf("at (%d, %d)", p.X, p.Y)
	} else {
		return fmt.Errorf("missing destination in dock response")
	}
	_, err = fmt.Fprintf(out,
		"Docked %s on tick %d\nReceived %d ship energy, %d shield energy, %d torpedoes, %d mines, %d reserve torpedoes and %d reserve mines\n",
		destination, result.CompletedTick, result.ShipEnergyReceived, result.ShieldEnergyReceived, result.TorpedoesReceived, result.MinesReceived, result.ReserveTorpedoesReceived, result.ReserveMinesReceived)
	return err
}
