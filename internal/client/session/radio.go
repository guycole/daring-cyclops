package session

import (
	"context"
	"crypto/rand"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	clientcfg "github.com/guycole/daring-cyclops/internal/client"
)

func RunRadio(ctx context.Context, command string, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	req := &pb.RadioRequest{}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", clientcfg.DefaultTimeout, "command timeout or listener connection timeout")
	fs.StringVar(&req.SessionId, "session", "", "session ID")
	fs.StringVar(&req.PlayerName, "player", "", "acting player")
	fs.StringVar(&req.RequestId, "request-id", "", "reuse for an identical retry")
	var to string
	if command == "tell" || command == "te" {
		fs.StringVar(&to, "to", "", "comma-separated addresses")
	}
	if err := fs.Parse(args); err != nil {
		return err
	}
	if req.SessionId == "" || req.PlayerName == "" || cfg.Timeout <= 0 {
		return fmt.Errorf("provide -session, -player and a positive timeout")
	}
	if command == "radio-listen" && fs.NArg() == 0 ||
		(command == "radio" || command == "ra") && fs.NArg() == 1 && strings.EqualFold(fs.Arg(0), "listen") {
		return listenRadio(ctx, cfg, req.SessionId, req.PlayerName, out)
	}
	if err := parseRadio(req, command, to, fs.Args()); err != nil {
		return err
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
	result, err := pb.NewSessionServiceClient(conn).RadioCommand(rpcCtx, req)
	if err != nil {
		return fmt.Errorf("%s (request ID %s): %w", command, req.RequestId, err)
	}
	switch result.Result {
	case pb.RadioResponse_SETTINGS_UPDATED:
		state := "off"
		if result.RadioEnabled {
			state = "on"
		}
		_, err = fmt.Fprintf(out, "Radio settings updated on tick %d. Reception %s.\n", result.CompletedTick, state)
	case pb.RadioResponse_TRANSMITTED:
		_, err = fmt.Fprintf(out, "Transmission sent on tick %d.\n", result.CompletedTick)
	case pb.RadioResponse_TRANSMISSION_FAILED:
		return fmt.Errorf("radio transmission failed on tick %d", result.CompletedTick)
	case pb.RadioResponse_ACHERON_UNAVAILABLE:
		return fmt.Errorf("Acheron unavailable on tick %d", result.CompletedTick)
	default:
		return fmt.Errorf("unrecognized radio result")
	}
	return err
}

func parseRadio(req *pb.RadioRequest, command, to string, words []string) error {
	switch command {
	case "tell", "te":
		req.Action = pb.RadioRequest_TELL
		message := strings.Join(words, " ")
		if to == "" {
			var found bool
			to, message, found = strings.Cut(message, ";")
			if !found {
				return fmt.Errorf("use -to with message text or quote 'RECIPIENTS;message'")
			}
		}
		req.Recipients = strings.Split(to, ",")
		for _, name := range req.Recipients {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("empty radio recipient")
			}
		}
		if strings.TrimSpace(message) == "" {
			return fmt.Errorf("message is required")
		}
		req.Message = message
	case "distress":
		if len(words) != 0 {
			return fmt.Errorf("DISTRESS takes no arguments")
		}
		req.Action = pb.RadioRequest_DISTRESS
	case "radio", "ra":
		if len(words) == 0 {
			return fmt.Errorf("use RADIO ON, OFF, GAG, UNGAG or LISTEN")
		}
		switch strings.ToUpper(words[0]) {
		case "ON":
			req.Action = pb.RadioRequest_ON
		case "OFF":
			req.Action = pb.RadioRequest_OFF
		case "GAG":
			req.Action = pb.RadioRequest_GAG
		case "UNGAG":
			req.Action = pb.RadioRequest_UNGAG
		default:
			return fmt.Errorf("unknown radio action %q", words[0])
		}
		if req.Action == pb.RadioRequest_GAG || req.Action == pb.RadioRequest_UNGAG {
			if len(words) != 2 {
				return fmt.Errorf("provide a sender ship name")
			}
			req.Recipients = words[1:]
		} else if len(words) != 1 {
			return fmt.Errorf("unexpected radio arguments")
		}
	default:
		return fmt.Errorf("unknown radio command %q", command)
	}
	return nil
}

func listenRadio(ctx context.Context, cfg clientcfg.Config, id, player string, out io.Writer) error {
	conn, _, err := clientcfg.Dial(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	stream, err := pb.NewSessionServiceClient(conn).WatchRadio(ctx, &pb.WatchRadioRequest{SessionId: id, PlayerName: player})
	if err != nil {
		return err
	}
	for {
		event, err := stream.Recv()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := formatRadioEvent(out, event); err != nil {
			return err
		}
	}
}

func formatRadioEvent(out io.Writer, event *pb.RadioEvent) error {
	switch event.Kind {
	case pb.RadioEvent_READY:
		_, err := fmt.Fprintln(out, "Listening for private radio messages.")
		return err
	case pb.RadioEvent_MESSAGE:
		_, err := fmt.Fprintf(out, "TELL from %s on tick %d %s\n", event.SenderShipName, event.Tick, strconv.QuoteToGraphic(event.Message))
		return err
	case pb.RadioEvent_DISTRESS:
		report := event.Distress
		if report.GetPosition() == nil || report.GetEnergy() == nil {
			return fmt.Errorf("incomplete distress report")
		}
		state := "down"
		if report.ShieldsRaised {
			state = "up"
		}
		var extra string
		if report.LifeSupportTicks != nil {
			extra = fmt.Sprintf(", life support %d ticks remaining", *report.LifeSupportTicks)
		}
		_, err := fmt.Fprintf(out, "DISTRESS from %s at (%d, %d) on tick %d\nEnergy %d/%d, hull damage %d/%d, shields %.1f%% %s, warp engines %s%s\n",
			event.SenderShipName, report.Position.X, report.Position.Y, event.Tick, report.Energy.Current, report.Energy.Capacity,
			report.HullDamage, report.HullCapacity, 100*report.ShieldFraction, state, report.WarpCondition, extra)
		return err
	default:
		return fmt.Errorf("unknown radio event")
	}
}
