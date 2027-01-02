package session

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	clientcfg "github.com/guycole/daring-cyclops/internal/client"
)

func RunWeapons(ctx context.Context, command string, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", 45*time.Second, "maximum wait for command completion")
	id := fs.String("session", "", "session ID")
	player := fs.String("player", "", "player name")
	key := fs.String("request-id", "", "reuse for an identical retry")
	shield := &pb.ShieldRequest{}
	torpedo := &pb.TorpedoRequest{}
	if command == "shields" {
		units := fs.Int("units", 0, "signed energy units for TRANSFER")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("use shields [flags] up|down|transfer")
		}
		switch strings.ToLower(fs.Arg(0)) {
		case "up":
			shield.Action = pb.ShieldRequest_UP
		case "down":
			shield.Action = pb.ShieldRequest_DOWN
		case "transfer":
			shield.Action = pb.ShieldRequest_TRANSFER
		default:
			return fmt.Errorf("unknown shield command %q", fs.Arg(0))
		}
		parsed, err := strconv.ParseInt(strconv.Itoa(*units), 10, 32)
		if err != nil {
			return fmt.Errorf("shield units must fit in a signed 32-bit integer")
		}
		shield.Units = int32(parsed)
	} else {
		fs.Func("at", "target coordinates x,y, repeat for a burst", func(raw string) error {
			x, y, ok := strings.Cut(raw, ",")
			nx, ex := strconv.ParseInt(x, 10, 32)
			ny, ey := strconv.ParseInt(y, 10, 32)
			if !ok || ex != nil || ey != nil {
				return fmt.Errorf("expected x,y")
			}
			torpedo.Targets = append(torpedo.Targets, &pb.Position{X: int32(nx), Y: int32(ny)})
			return nil
		})
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() != 0 || len(torpedo.Targets) == 0 {
			return fmt.Errorf("provide one or more -at x,y targets")
		}
	}
	if *id == "" || *player == "" || cfg.Timeout <= 0 {
		return fmt.Errorf("provide -session, -player and a positive timeout")
	}
	if *key == "" {
		*key = rand.Text()
	}
	conn, rpcCtx, cancel, err := dial(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer cancel()
	client := pb.NewSessionServiceClient(conn)
	if command == "shields" {
		shield.SessionId, shield.PlayerName, shield.RequestId = *id, *player, *key
		r, err := client.SetShields(rpcCtx, shield)
		if err != nil {
			return fmt.Errorf("shields (request ID %s): %w", *key, err)
		}
		state := "down"
		if r.Raised {
			state = "up"
		}
		_, err = fmt.Fprintf(out, "Shields %s on tick %d, ship energy %d, shield energy %d\n", state, r.CompletedTick, r.ShipEnergy, r.ShieldEnergy)
		return err
	}
	torpedo.SessionId, torpedo.PlayerName, torpedo.RequestId = *id, *player, *key
	r, err := client.FireTorpedoes(rpcCtx, torpedo)
	if err != nil {
		return fmt.Errorf("torpedoes (request ID %s): %w", *key, err)
	}
	if r.Misfired {
		fmt.Fprintln(out, "A torpedo misfired.")
	}
	_, err = fmt.Fprintf(out, "Launched %d torpedoes, reload complete on tick %d, %d rounds remaining\n", r.Launched, r.CompletedTick, r.RemainingAmmunition)
	return err
}
