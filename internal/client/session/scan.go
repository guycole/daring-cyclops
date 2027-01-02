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

func RunScan(ctx context.Context, command string, args []string, out, errors io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(errors)
	cfg := clientcfg.Config{}
	req := &pb.ScanRequest{ShortRange: command == "sr" || command == "srscan"}
	fs.StringVar(&cfg.ServerAddress, "server", clientcfg.DefaultServerAddress, "gRPC server address")
	fs.DurationVar(&cfg.Timeout, "timeout", 15*time.Second, "maximum wait for scan")
	fs.StringVar(&req.SessionId, "session", "", "session ID")
	fs.StringVar(&req.PlayerName, "player", "", "player name")
	short := fs.Bool("short", false, "one character per cell")
	fs.BoolVar(&req.Warning, "warning", false, "mark enemy firing ranges")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if req.SessionId == "" || req.PlayerName == "" || cfg.Timeout <= 0 {
		return fmt.Errorf("provide -session, -player and a positive timeout")
	}
	if err := parseScan(req, fs.Args()); err != nil {
		return err
	}
	conn, rpcCtx, cancel, err := dial(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	defer cancel()
	view, err := pb.NewSessionServiceClient(conn).Scan(rpcCtx, req)
	if err != nil {
		return fmt.Errorf("%s: %w", command, err)
	}
	return renderScan(out, view, *short)
}

func parseScan(req *pb.ScanRequest, args []string) error {
	if n := len(args); n > 0 {
		switch strings.ToUpper(args[n-1]) {
		case "WARNING", "W":
			req.Warning = true
			args = args[:n-1]
		}
	}
	if len(args) > 0 {
		dirs := map[string]pb.ScanRequest_Direction{"U": pb.ScanRequest_UP, "D": pb.ScanRequest_DOWN, "L": pb.ScanRequest_LEFT, "R": pb.ScanRequest_RIGHT, "C": pb.ScanRequest_CORNER}
		word := strings.ToUpper(args[0])
		for alias, d := range dirs {
			if word == alias || word == d.String() {
				req.Direction = d
				args = args[1:]
				break
			}
		}
	}
	if len(args) > 2 || req.Direction == pb.ScanRequest_CORNER && len(args) != 2 {
		return fmt.Errorf("expected [direction] [x [y]] [W], CORNER requires both offsets")
	}
	for i, arg := range args {
		n, err := strconv.ParseInt(arg, 10, 32)
		if err != nil || n < 0 && req.Direction != pb.ScanRequest_CORNER {
			return fmt.Errorf("invalid scan radius or offset %q", arg)
		}
		if i == 0 {
			req.X = new(int32(n))
		} else {
			req.Y = new(int32(n))
		}
	}
	return nil
}

func symbol(c *pb.ScanCell, side pb.Side, short bool) string {
	if len(c.Torpedoes) > 0 {
		arrows := []string{"?", "→", "↗", "↑", "↖", "←", "↙", "↓", "↘"}
		if h := int(c.Torpedoes[0]); h > 0 && h < len(arrows) {
			return arrows[h]
		}
		return "?"
	}
	switch c.Kind {
	case pb.ScanCell_BLANK:
		return " "
	case pb.ScanCell_STAR:
		return "*"
	case pb.ScanCell_GATE:
		return "X"
	case pb.ScanCell_ACHERON:
		return "A"
	case pb.ScanCell_SHIP:
		if c.ShipName != "" {
			return c.ShipName[:1]
		}
	case pb.ScanCell_MINE:
		return "#"
	case pb.ScanCell_PLANET, pb.ScanCell_BASE:
		if c.Side == pb.Side_SIDE_UNSPECIFIED {
			return "@"
		}
		mark := "-"
		if c.Side == side {
			mark = "+"
		}
		if c.Kind == pb.ScanCell_BASE {
			mark = "/"
			if c.Side == side {
				mark = "$"
			}
		}
		if short {
			return mark
		}
		return mark + mark
	case pb.ScanCell_EMPTY:
		if c.Warning {
			return "!"
		}
		return "."
	}
	return "?"
}

func renderScan(out io.Writer, v *pb.ScanResponse, short bool) error {
	if v.Origin == nil || v.LowerLeft == nil || v.UpperRight == nil {
		return fmt.Errorf("missing scan coordinates")
	}
	lo, hi := v.LowerLeft, v.UpperRight
	w, h := int(hi.X)-int(lo.X)+1, int(hi.Y)-int(lo.Y)+1
	if w <= 0 || h <= 0 || len(v.Cells) != w*h {
		return fmt.Errorf("invalid scan rectangle")
	}
	width := 2
	if short {
		width = 1
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Tick %d  Position (%d, %d)\n", v.Tick, v.Origin.X, v.Origin.Y)
	for _, div := range []int{10, 1} {
		b.WriteString("   ")
		for i := 0; i < w; i++ {
			fmt.Fprintf(&b, "%-*d", width, (int(lo.X)+i)/div%10)
		}
		b.WriteByte('\n')
	}
	for i, c := range v.Cells {
		if c.GetPosition() == nil || int(c.Position.X) != int(lo.X)+i%w || int(c.Position.Y) != int(hi.Y)-i/w {
			return fmt.Errorf("invalid scan cell order")
		}
		if i%w == 0 {
			fmt.Fprintf(&b, "%2d ", c.Position.Y)
		}
		fmt.Fprintf(&b, "%-*s", width, symbol(c, v.ViewerSide, short))
		if (i+1)%w == 0 {
			b.WriteByte('\n')
		}
	}
	_, err := io.WriteString(out, b.String())
	return err
}
