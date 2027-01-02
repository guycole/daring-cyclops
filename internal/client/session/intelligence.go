package session

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	clientcfg "github.com/guycole/daring-cyclops/internal/client"
)

func RunIntelligence(ctx context.Context, command string, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	req := &pb.TeamIntelligenceRequest{}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", clientcfg.DefaultTimeout, "maximum command wait")
	fs.StringVar(&req.SessionId, "session", "", "session ID")
	fs.StringVar(&req.PlayerName, "player", "", "requesting player")
	fs.BoolVar(&req.ClosestShip, "closest", false, "show only the closest friendly ship with a report")
	fs.Func("distance", "maximum LIST distance in sectors", func(raw string) error {
		value, err := strconv.ParseInt(raw, 10, 32)
		if err == nil {
			req.MaxDistance = new(int32(value))
		}
		return err
	})
	fs.Func("side", "installation allegiance: neutral, federation, or empire", func(raw string) error {
		switch strings.ToUpper(raw) {
		case "NEUTRAL":
			req.InstallationSide = new(pb.Side_SIDE_UNSPECIFIED)
		case "FEDERATION":
			req.InstallationSide = new(pb.Side_SIDE_FEDERATION)
		case "EMPIRE":
			req.InstallationSide = new(pb.Side_SIDE_EMPIRE)
		default:
			return fmt.Errorf("unknown installation allegiance %q", raw)
		}
		return nil
	})
	fs.Func("at", "installation coordinate x,y", func(raw string) error {
		x, y, ok := strings.Cut(raw, ",")
		nx, ex := strconv.ParseInt(x, 10, 32)
		ny, ey := strconv.ParseInt(y, 10, 32)
		if !ok || ex != nil || ey != nil {
			return fmt.Errorf("expected x,y")
		}
		req.InstallationPosition = &pb.Position{X: int32(nx), Y: int32(ny)}
		return nil
	})
	if err := fs.Parse(args); err != nil {
		return err
	}
	if req.SessionId == "" || req.PlayerName == "" || cfg.Timeout <= 0 {
		return fmt.Errorf("provide -session, -player and a positive timeout")
	}
	if err := parseIntelligenceSections(req, command, fs.Args()); err != nil {
		return err
	}
	conn, rpcCtx, cancel, err := dial(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer cancel()
	result, err := pb.NewSessionServiceClient(conn).GetTeamIntelligence(rpcCtx, req)
	if err != nil {
		return fmt.Errorf("%s: %w", command, err)
	}
	return formatIntelligence(out, result)
}

func parseIntelligenceSections(req *pb.TeamIntelligenceRequest, command string, words []string) error {
	if command == "summary" {
		if len(words) != 0 {
			return fmt.Errorf("SUMMARY takes no sections")
		}
		req.Sections = []pb.TeamIntelligenceRequest_Section{pb.TeamIntelligenceRequest_SUMMARY}
		return nil
	}
	seen := map[pb.TeamIntelligenceRequest_Section]bool{}
	add := func(section pb.TeamIntelligenceRequest_Section) {
		if !seen[section] {
			req.Sections = append(req.Sections, section)
			seen[section] = true
		}
	}
	for _, word := range words {
		switch strings.ToUpper(word) {
		case "PLANETS":
			add(pb.TeamIntelligenceRequest_PLANETS)
		case "BASES", "STARBASES":
			add(pb.TeamIntelligenceRequest_STARBASES)
		case "SHIPS":
			add(pb.TeamIntelligenceRequest_FRIENDLY_SHIPS)
		case "CLOSEST":
			req.ClosestShip = true
			add(pb.TeamIntelligenceRequest_FRIENDLY_SHIPS)
		case "SUMMARY":
			add(pb.TeamIntelligenceRequest_SUMMARY)
		default:
			return fmt.Errorf("unknown LIST section %q", word)
		}
	}
	if req.ClosestShip && len(req.Sections) == 0 {
		add(pb.TeamIntelligenceRequest_FRIENDLY_SHIPS)
	}
	if len(req.Sections) == 1 && seen[pb.TeamIntelligenceRequest_SUMMARY] {
		add(pb.TeamIntelligenceRequest_PLANETS)
		add(pb.TeamIntelligenceRequest_STARBASES)
		add(pb.TeamIntelligenceRequest_FRIENDLY_SHIPS)
	}
	return nil
}

func formatIntelligence(out io.Writer, r *pb.TeamIntelligenceResponse) error {
	var text strings.Builder
	fmt.Fprintf(&text, "Stardate %d  %s\n", r.Tick, intelligenceSide(r.ViewerSide))
	if s := r.Summary; s != nil {
		fmt.Fprintln(&text, "Allegiance   Ships  Starbases  Planets")
		for _, counts := range []*pb.TeamIntelligenceResponse_Counts{s.Federation, s.Empire, s.Neutral} {
			if counts == nil {
				return fmt.Errorf("missing summary counts")
			}
			fmt.Fprintf(&text, "%-12s %5d  %9d  %7d\n", intelligenceSide(counts.Side), counts.Ships, counts.Starbases, counts.Planets)
		}
	}
	for _, entry := range r.Installations {
		if entry.Position == nil {
			return fmt.Errorf("missing installation position")
		}
		fmt.Fprintf(&text, "%-8s (%d, %d)  %s", entry.Kind, entry.Position.X, entry.Position.Y, intelligenceSide(entry.Side))
		if entry.Builds != nil {
			fmt.Fprintf(&text, "  BUILDs %d", *entry.Builds)
		}
		text.WriteByte('\n')
	}
	for _, ship := range r.FriendlyShips {
		if p := ship.Position; p != nil && ship.ShieldFraction != nil {
			fmt.Fprintf(&text, "%-12s (%d, %d)  Shields %.1f%%  %s\n", ship.ShipName, p.X, p.Y, 100*(*ship.ShieldFraction), ship.Source)
		} else {
			fmt.Fprintf(&text, "%-12s Report unavailable\n", ship.ShipName)
		}
	}
	if r.Summary == nil && len(r.Installations) == 0 && len(r.FriendlyShips) == 0 {
		fmt.Fprintln(&text, "No matching reports.")
	}
	_, err := io.WriteString(out, text.String())
	return err
}

func intelligenceSide(side pb.Side) string {
	if side == pb.Side_SIDE_UNSPECIFIED {
		return "NEUTRAL"
	}
	return strings.TrimPrefix(side.String(), "SIDE_")
}
