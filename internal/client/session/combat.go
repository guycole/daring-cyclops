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

func RunCombat(ctx context.Context, command string, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", clientcfg.DefaultTimeout, "maximum RPC wait")
	id := fs.String("session", "", "session ID")
	player := fs.String("player", "", "player name")
	req := &pb.FirePhaserRequest{}
	var after *uint64
	var name *string
	pos := &pb.Position{}
	coords := 0
	if command == "combat" {
		after = fs.Uint64("after", 0, "read events after this ID")
	} else {
		name = fs.String("target", "", "target ship name")
		fs.StringVar(&req.RequestId, "request-id", "", "reuse for an identical retry")
		fs.Func("energy", "phaser energy (server default when omitted)", func(raw string) error {
			n, err := strconv.ParseInt(raw, 10, 32)
			if err == nil {
				req.Energy = new(int32(n))
			}
			return err
		})
		for axis, coord := range map[string]*int32{"x": &pos.X, "y": &pos.Y} {
			fs.Func(axis, "target coordinate", func(raw string) error {
				n, err := strconv.ParseInt(raw, 10, 32)
				if err == nil {
					*coord = int32(n)
				}
				return err
			})
		}
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *id == "" || *player == "" || cfg.Timeout <= 0 || fs.NArg() != 0 {
		return fmt.Errorf("provide -session, -player and a positive timeout")
	}
	if after == nil {
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "x" || f.Name == "y" {
				coords++
			}
		})
		switch {
		case *name != "" && coords == 0:
			req.Target = &pb.FirePhaserRequest_ShipName{ShipName: *name}
		case *name == "" && coords == 2:
			req.Target = &pb.FirePhaserRequest_Position{Position: pos}
		default:
			return fmt.Errorf("specify -target or both -x and -y")
		}
		req.PlayerName, req.SessionId = *player, *id
		if req.RequestId == "" {
			req.RequestId = rand.Text()
		}
	}
	conn, rpcCtx, cancel, err := dial(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer cancel()
	client := pb.NewSessionServiceClient(conn)
	if after != nil {
		report, err := client.ListCombatEvents(rpcCtx, &pb.ListCombatEventsRequest{SessionId: *id, PlayerName: *player, AfterId: *after})
		if err != nil {
			return err
		}
		if report.HistoryTruncated {
			fmt.Fprintln(out, "Some earlier events have expired.")
		}
		noticed := false
		for _, event := range report.Events {
			formatCombat(out, event)
			noticed = noticed || event.Outcome == pb.CombatEvent_SERVER_SHUTDOWN
		}
		if report.ShutdownSeconds != nil && !noticed {
			fmt.Fprintf(out, "Server shutdown in %d seconds. Active games will end.\n", report.GetShutdownSeconds())
		}
		_, err = fmt.Fprintf(out, "Latest event ID %d\n", report.LatestId)
		return err
	}
	r, err := client.FirePhaser(rpcCtx, req)
	if err != nil {
		return fmt.Errorf("phaser (request ID %s): %w", req.RequestId, err)
	}
	if r.Event == nil {
		return fmt.Errorf("missing combat event")
	}
	formatCombat(out, r.Event)
	_, err = fmt.Fprintf(out, "Energy debited %d, bank ready on tick %d\n", r.EnergyDebited, r.BankReadyTick)
	return err
}

func formatCombat(out io.Writer, event *pb.CombatEvent) {
	if event.Outcome == pb.CombatEvent_SERVER_SHUTDOWN {
		fmt.Fprintf(out, "Server shutdown in %d seconds. Active games will end.\n", event.GetShutdownSeconds())
		return
	}
	if event.Outcome == pb.CombatEvent_ACHERON_ACTIVITY {
		fmt.Fprintf(out, "Event %d, tick %d: Acheron activity detected in your vicinity.\n", event.Id, event.Tick)
		return
	}
	if (event.Outcome == pb.CombatEvent_GATE_DISABLED || event.Outcome == pb.CombatEvent_GATE_RESTORED) && event.Impact != nil {
		fmt.Fprintf(out, "Event %d, tick %d: %s at (%d, %d)\n", event.Id, event.Tick, event.Outcome, event.Impact.X, event.Impact.Y)
		return
	}
	if event.Outcome == pb.CombatEvent_INCOMING {
		fmt.Fprintf(out, "Event %d, tick %d: incoming torpedo bearing %s, range %d\n", event.Id, event.Tick, event.IncomingBearing, event.IncomingRange)
		return
	}
	if event.Weapon != pb.CombatEvent_PHASER {
		fmt.Fprintf(out, "Event %d, tick %d: %s %s", event.Id, event.Tick, event.Weapon, event.Outcome)
		if source := event.Installation; source != nil && source.Position != nil {
			label := "planet"
			if source.Starbase {
				label = "starbase"
			}
			fmt.Fprintf(out, " from %s %s (%d, %d), builds %d, power %d", source.Side, label, source.Position.X, source.Position.Y, source.Builds, source.Power)
			if source.FinalShot {
				fmt.Fprint(out, ", final shot")
			}
		}
		if event.Attacker != nil {
			fmt.Fprintf(out, " from %s", event.Attacker.ShipName)
		}
		if event.Target != nil {
			fmt.Fprintf(out, " on %s", event.Target.ShipName)
		}
		if p := event.Impact; p != nil {
			fmt.Fprintf(out, " at (%d, %d)", p.X, p.Y)
		}
		if event.HullDamage != nil && event.ShieldEnergyLost != nil {
			fmt.Fprintf(out, ". Hull damage %d, shield energy lost %d", *event.HullDamage, *event.ShieldEnergyLost)
		}
		if event.GetTargetDestroyed() {
			fmt.Fprint(out, ". Target destroyed")
		}
		fmt.Fprintln(out)
		return
	}
	participant := func(p *pb.CombatParticipant) string {
		if p == nil || p.Position == nil {
			return "hidden ship"
		}
		return fmt.Sprintf("%s (%d, %d)", p.ShipName, p.Position.X, p.Position.Y)
	}
	outcome := "missed"
	if event.Hit {
		outcome = "hit"
	}
	fmt.Fprintf(out, "Event %d, tick %d: %s fired %s and %s %s", event.Id, event.Tick, participant(event.Attacker), event.Weapon, outcome, participant(event.Target))
	if event.HullDamage != nil && event.ShieldEnergyLost != nil && event.ShieldFractionRemaining != nil {
		fmt.Fprintf(out, ". Hull damage %d, shield energy lost %d, shield charge %.1f%%", *event.HullDamage, *event.ShieldEnergyLost, 100*(*event.ShieldFractionRemaining))
	}
	if event.GetTargetDestroyed() {
		fmt.Fprint(out, ". Target destroyed")
	}
	fmt.Fprintln(out)
}
