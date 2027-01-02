package session

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	clientcfg "github.com/guycole/daring-cyclops/internal/client"
)

func historyName(name string, controller pb.ControllerType) string {
	name = strconv.QuoteToGraphic(name)
	if controller == pb.ControllerType_CONTROLLER_TYPE_AUTOMATED {
		return name + " [BOT]"
	}
	return name
}

func formatRecordHolder(entry *pb.HonorEntry) string {
	if entry == nil {
		return ""
	}
	return fmt.Sprintf("All-time record: %s scored %s for %s\n", historyName(entry.PlayerName, entry.ControllerType), formatPoints(entry.ScoreTenths), sideLabel(entry.Side))
}

func RunHistory(ctx context.Context, command string, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", clientcfg.DefaultTimeout, "maximum RPC wait")
	limit := uint(0)
	if command == "chronicles" {
		fs.UintVar(&limit, "limit", 0, "most recent games (server default when omitted)")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || cfg.Timeout <= 0 || limit > 200 {
		return fmt.Errorf("provide a positive timeout and a chronicles limit of at most 200")
	}
	conn, rpcCtx, cancel, err := dial(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer cancel()
	client := pb.NewSessionServiceClient(conn)
	var text strings.Builder
	if command == "honor-roll" {
		r, err := client.GetHonorRoll(rpcCtx, &pb.HonorRollRequest{})
		if err != nil {
			return err
		}
		if len(r.Entries) == 0 {
			fmt.Fprintln(&text, "No completed-game scores yet.")
		}
		for _, entry := range r.Entries {
			fmt.Fprintf(&text, "%s  %s  %s  %s\n", sideLabel(entry.Side), formatPoints(entry.ScoreTenths), historyName(entry.PlayerName, entry.ControllerType), entry.EndedAt.AsTime().Format(time.RFC3339))
		}
	} else {
		r, err := client.GetChronicles(rpcCtx, &pb.ChroniclesRequest{Limit: uint32(limit)})
		if err != nil {
			return err
		}
		if len(r.Games) == 0 {
			fmt.Fprintln(&text, "No game records yet.")
		}
		for _, game := range r.Games {
			fmt.Fprintf(&text, "%s  %s  %s, Federation %s, Empire %s, Acheron %s", game.EndedAt.AsTime().Format(time.RFC3339),
				game.SessionId, game.Outcome, formatPoints(game.FederationTenths), formatPoints(game.EmpireTenths), formatPoints(game.AcheronTenths))
			if game.WinningSide != pb.Side_SIDE_UNSPECIFIED {
				fmt.Fprintf(&text, ", winner %s", sideLabel(game.WinningSide))
			}
			fmt.Fprintln(&text)
			for _, player := range game.Players {
				fmt.Fprintf(&text, "  %s  %s  %s  %s\n", historyName(player.PlayerName, player.ControllerType), sideLabel(player.Side), player.Rank, formatPoints(player.ScoreTenths))
			}
		}
	}
	_, err = io.WriteString(out, text.String())
	return err
}
