package session

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"io"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	clientcfg "github.com/guycole/daring-cyclops/internal/client"
)

func RunTransferEnergy(ctx context.Context, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet("energy", flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	req := &pb.TransferEnergyRequest{}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", clientcfg.DefaultTimeout, "maximum wait for transfer")
	fs.StringVar(&req.SessionId, "session", "", "session ID")
	fs.StringVar(&req.PlayerName, "player", "", "sending player")
	fs.StringVar(&req.RecipientShipName, "to", "", "receiving ship name")
	fs.Int64Var(&req.EnergyRequested, "units", 0, "maximum energy to debit")
	fs.StringVar(&req.RequestId, "request-id", "", "reuse for an identical retry")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 || req.SessionId == "" || req.PlayerName == "" || req.RecipientShipName == "" || req.EnergyRequested <= 0 || cfg.Timeout <= 0 {
		return fmt.Errorf("provide -session, -player, -to, positive -units and a positive timeout")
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
	r, err := pb.NewSessionServiceClient(conn).TransferEnergy(rpcCtx, req)
	if err != nil {
		return fmt.Errorf("energy (request ID %s): %w", req.RequestId, err)
	}
	_, err = fmt.Fprintf(out, "Transferred %d energy to %s on tick %d (%d debited)\n", r.EnergyReceived, req.RecipientShipName, r.CompletedTick, r.EnergyDebited)
	return err
}
