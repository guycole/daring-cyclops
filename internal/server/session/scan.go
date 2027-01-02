package session

import (
	"context"
	"math"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

func scanError(reason pb.ScanFailure_Reason) error {
	code := codes.FailedPrecondition
	switch reason {
	case pb.ScanFailure_SYNTAX:
		code = codes.InvalidArgument
	case pb.ScanFailure_QUEUE_FULL:
		code = codes.ResourceExhausted
	case pb.ScanFailure_CANCELLED:
		code = codes.Aborted
	}
	st := status.New(code, reason.String())
	if detail, err := st.WithDetails(&pb.ScanFailure{Reason: reason}); err == nil {
		return detail.Err()
	}
	return st.Err()
}

func (svc *Service) Scan(ctx context.Context, r *pb.ScanRequest) (*pb.ScanResponse, error) {
	if r.GetSessionId() == "" || r.GetPlayerName() == "" {
		return nil, scanError(pb.ScanFailure_SYNTAX)
	}
	gs, ok := svc.registry.get(r.SessionId)
	if !ok {
		return nil, status.Error(codes.NotFound, "session not found")
	}
	gs.mu.Lock()
	o, err := gs.submitScan(r)
	gs.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, status.FromContextError(ctx.Err()).Err()
	case <-o.done:
		return o.view, o.err
	}
}

func (gs *GameSession) submitScan(r *pb.ScanRequest) (*order, error) {
	s := gs.ships[r.PlayerName]
	if gs.State != SessionStateActive || gs.clock.stopped || s == nil {
		return nil, scanError(pb.ScanFailure_NOT_ACTIVE)
	}
	if len(s.queue) >= queueLimit {
		return nil, scanError(pb.ScanFailure_QUEUE_FULL)
	}
	o := &order{scan: proto.Clone(r).(*pb.ScanRequest), done: make(chan struct{})}
	gs.players[r.PlayerName].lastActivity = int64(gs.CurrentStardate)
	s.queue = append(s.queue, o)
	if len(s.queue) == 1 {
		gs.startNext(s)
	}
	return o, nil
}

type rectangle struct{ lo, hi point }

func (b rectangle) contains(p point) bool {
	return b.lo.x <= p.x && p.x <= b.hi.x && b.lo.y <= p.y && p.y <= b.hi.y
}
func window(p, d point) rectangle {
	return rectangle{point{max(0, p.x-d.x), max(0, p.y-d.y)}, point{min(galaxy.Size-1, p.x+d.x), min(galaxy.Size-1, p.y+d.y)}}
}
func bounds(r *pb.ScanRequest, p point, limit, short int) (rectangle, error) {
	x, y := limit, limit
	if r.ShortRange {
		x = min(limit, short)
		y = x
	}
	if r.X != nil {
		x = int(*r.X)
		y = x
	}
	if r.Y != nil {
		y = int(*r.Y)
	}
	if r.X == nil && r.Y != nil || r.Direction != pb.ScanRequest_CORNER && (x < 0 || y < 0) || r.Direction == pb.ScanRequest_CORNER && r.Y == nil {
		return rectangle{}, scanError(pb.ScanFailure_SYNTAX)
	}
	x = max(-limit, min(limit, x))
	y = max(-limit, min(limit, y))
	b := window(p, point{x, y})
	switch r.Direction {
	case pb.ScanRequest_ALL:
	case pb.ScanRequest_UP:
		b.lo.y = p.y
	case pb.ScanRequest_DOWN:
		b.hi.y = p.y
	case pb.ScanRequest_LEFT:
		b.hi.x = p.x
	case pb.ScanRequest_RIGHT:
		b.lo.x = p.x
	case pb.ScanRequest_CORNER:
		b.lo = point{max(0, p.x+min(0, x)), max(0, p.y+min(0, y))}
		b.hi = point{min(galaxy.Size-1, p.x+max(0, x)), min(galaxy.Size-1, p.y+max(0, y))}
	default:
		return rectangle{}, scanError(pb.ScanFailure_SYNTAX)
	}
	return b, nil
}

func allegiance(o galaxy.Object) pb.Side {
	switch o {
	case galaxy.FederationBase:
		return pb.Side_SIDE_FEDERATION
	case galaxy.EmpireBase:
		return pb.Side_SIDE_EMPIRE
	}
	return pb.Side_SIDE_UNSPECIFIED
}

func terrain(t galaxy.Sector, device bool) *pb.ScanCell {
	c := &pb.ScanCell{}
	switch {
	case t.Void && !device || t.Object == galaxy.BlackHole:
		c.Kind = pb.ScanCell_BLANK
	case t.Object == galaxy.Gate && (!t.Void || t.Discovered):
		c.Kind = pb.ScanCell_GATE
	case t.Object == galaxy.Star:
		c.Kind = pb.ScanCell_STAR
	case t.Object == galaxy.Planet:
		c.Kind = pb.ScanCell_PLANET
		c.Side = allegiance(t.Owner)
	case t.Object == galaxy.FederationBase || t.Object == galaxy.EmpireBase:
		c.Kind = pb.ScanCell_BASE
		c.Side = allegiance(t.Object)
	}
	return c
}

// The weapons system supplies actual course vectors, never target or launcher data.
type sensorRound struct{ pos, course point }

func compass(v point) pb.Heading {
	if v == (point{}) {
		return pb.Heading_HEADING_UNSPECIFIED
	}
	angle := math.Atan2(float64(v.y), float64(v.x))
	return pb.Heading_EAST + pb.Heading((int(math.Round(angle*4/math.Pi))+8)%8)
}

func (gs *GameSession) snapshot(s *ship, r *pb.ScanRequest) (*pb.ScanResponse, error) {
	critical := gs.rules.Subsystems.Critical
	if s.damage[pb.SubsystemReport_SENSORS] >= critical {
		return nil, scanError(pb.ScanFailure_SENSORS_DISABLED)
	}
	limit := deviceRange(gs.rules.Sensors.Maximum, s.damage[pb.SubsystemReport_SENSORS], critical)
	b, err := bounds(r, s.pos, limit, gs.rules.Sensors.Short)
	if err != nil {
		return nil, err
	}
	side := gs.players[r.PlayerName].side
	out := &pb.ScanResponse{Tick: int64(gs.CurrentStardate), Origin: s.pos.proto(), LowerLeft: b.lo.proto(), UpperRight: b.hi.proto(), ViewerSide: pb.Side(side)}
	if gs.known[side] == nil {
		gs.known[side] = make(map[point]bool)
	}
	full := window(s.pos, point{limit, limit})
	cells := make(map[point]*pb.ScanCell)
	var threats []rectangle
	for y := full.hi.y; y >= full.lo.y; y-- {
		for x := full.lo.x; x <= full.hi.x; x++ {
			p := point{x, y}
			c := terrain(gs.Galaxy[x][y], s.device)
			enemy := c.Side != pb.Side_SIDE_UNSPECIFIED && c.Side != out.ViewerSide
			if c.Kind == pb.ScanCell_PLANET || c.Kind == pb.ScanCell_BASE && enemy {
				gs.known[side][p] = true
				if r.Warning && enemy {
					radius := gs.rules.Planets.Range
					if c.Kind == pb.ScanCell_BASE {
						radius = gs.rules.Starbases.Range
					}
					threats = append(threats, window(p, point{radius, radius}))
				}
			}
			if !b.contains(p) {
				continue
			}
			c.Position = p.proto()
			out.Cells = append(out.Cells, c)
			if c.Kind == pb.ScanCell_BLANK {
				continue
			}
			cells[p] = c
			if gs.mines[p] {
				c.Kind = pb.ScanCell_MINE
			}
		}
	}
	for name, other := range gs.ships {
		c := cells[other.pos]
		if c == nil || other.cloaked || !other.inNormalSpace() {
			continue
		}
		info := gs.players[name]
		slot := gs.slots(info.side)[info.shipSlotIndex]
		c.Kind = pb.ScanCell_SHIP
		c.ShipName = slot.ShipName
		c.Side = pb.Side(info.side)
	}
	if a := gs.acheron; a != nil && !a.cloaked && a.inNormalSpace() && cells[a.pos] != nil {
		cells[a.pos].Kind = pb.ScanCell_ACHERON
	}
	for _, flight := range gs.projectiles {
		if cell := cells[flight.pos]; cell != nil {
			cell.Torpedoes = append(cell.Torpedoes, flight.heading())
		}
	}
	for _, round := range gs.rounds {
		if c := cells[round.pos]; c != nil {
			c.Torpedoes = append(c.Torpedoes, compass(round.course))
		}
	}
	for p, c := range cells {
		if c.Kind != pb.ScanCell_EMPTY || len(c.Torpedoes) > 0 {
			continue
		}
		for _, zone := range threats {
			if zone.contains(p) {
				c.Warning = true
				break
			}
		}
	}
	return out, nil
}
