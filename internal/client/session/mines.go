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

func RunMinesAndScores(ctx context.Context, command string, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", clientcfg.DefaultTimeout, "maximum RPC wait")
	id := fs.String("session", "", "session ID")
	var spec *pb.DropMineRequest
	coords := 0
	if command != "scores" {
		spec = &pb.DropMineRequest{Destination: &pb.Position{}}
		fs.StringVar(&spec.PlayerName, "player", "", "acting Miner captain")
		fs.StringVar(&spec.RequestId, "request-id", "", "reuse for an identical retry")
		fs.BoolVar(&spec.Relative, "relative", false, "interpret the destination as an offset")
		for name, coordinate := range map[string]*int32{"x": &spec.Destination.X, "y": &spec.Destination.Y} {
			fs.Func(name, "destination coordinate", func(raw string) error {
				n, err := strconv.ParseInt(raw, 10, 32)
				if err == nil {
					*coordinate = int32(n)
				}
				return err
			})
		}
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || *id == "" || cfg.Timeout <= 0 {
		return fmt.Errorf("provide -session and a positive timeout")
	}
	if spec != nil {
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "x" || f.Name == "y" {
				coords++
			}
		})
		if spec.PlayerName == "" || coords != 2 {
			return fmt.Errorf("provide -player, -x and -y to deploy a mine")
		}
		if spec.RequestId == "" {
			spec.RequestId = rand.Text()
		}
		spec.SessionId = *id
	}
	conn, rpcCtx, cancel, err := dial(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer cancel()
	client := pb.NewSessionServiceClient(conn)
	if spec == nil {
		result, err := client.GetCombatScores(rpcCtx, &pb.GetCombatScoresRequest{SessionId: *id})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Federation %s  Empire %s  Acheron %s\n", formatPoints(result.Federation.GetTotalTenths()), formatPoints(result.Empire.GetTotalTenths()), formatPoints(result.Acheron.GetTotalTenths()))
		for _, p := range result.Players {
			fmt.Fprintf(out, "%s  %s  %s  damage %s  destruction %s  objectives %s  total %s\n", p.PlayerName, p.Side, p.Rank, formatPoints(p.Score.GetDamageTenths()), formatPoints(p.Score.GetDestructionTenths()), formatPoints(p.Score.GetObjectivesTenths()), formatPoints(p.Score.GetTotalTenths()))
		}
		return nil
	}
	result, err := client.DropMine(rpcCtx, spec)
	if err != nil {
		return fmt.Errorf("drop mine (request ID %s): %w", spec.RequestId, err)
	}
	if p := result.MinePosition; p != nil {
		fmt.Fprintf(out, "Mine laid at (%d, %d) on tick %d, %d mines remaining\n", p.X, p.Y, result.CompletedTick, result.RemainingMines)
	} else {
		fmt.Fprintln(out, "No mine deployed. The Miner remained in its sector.")
	}
	if result.Destroyed {
		fmt.Fprintln(out, "Miner destroyed after deployment.")
	}
	return nil
}

func formatPoints(tenths int64) string {
	if tenths < 0 {
		return fmt.Sprintf("-%d.%d", -(tenths / 10), -(tenths % 10))
	}
	return fmt.Sprintf("%d.%d", tenths/10, tenths%10)
}
