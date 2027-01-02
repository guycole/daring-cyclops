package session

import (
	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"strings"
	"testing"
)

func TestScanDisplay(t *testing.T) {
	r := new(pb.ScanRequest)
	if err := parseScan(r, []string{"C", "-5", "-2", "w"}); err != nil || !r.Warning || r.Direction != pb.ScanRequest_CORNER || r.GetX() != -5 || r.GetY() != -2 {
		t.Fatal(r, err)
	}
	for i, arrow := range []string{"→", "↗", "↑", "↖", "←", "↙", "↓", "↘"} {
		for _, short := range []bool{true, false} {
			if got := symbol(&pb.ScanCell{Torpedoes: []pb.Heading{pb.Heading(i + 1)}}, 0, short); got != arrow {
				t.Fatal(got)
			}
		}
	}
	v := &pb.ScanResponse{Origin: &pb.Position{X: 9, Y: 1}, LowerLeft: &pb.Position{X: 9}, UpperRight: &pb.Position{X: 10, Y: 1}, ViewerSide: pb.Side_SIDE_FEDERATION,
		Cells: []*pb.ScanCell{
			{Position: &pb.Position{X: 9, Y: 1}, Kind: pb.ScanCell_BASE, Side: pb.Side_SIDE_FEDERATION},
			{Position: &pb.Position{X: 10, Y: 1}, Kind: pb.ScanCell_PLANET, Side: pb.Side_SIDE_EMPIRE},
			{Position: &pb.Position{X: 9}, Warning: true},
			{Position: &pb.Position{X: 10}, Kind: pb.ScanCell_BLANK},
		}}
	var b strings.Builder
	if err := renderScan(&b, v, false); err != nil || !strings.HasSuffix(b.String(), " 1 $$--\n 0 !   \n") {
		t.Fatal(b.String(), err)
	}
	b.Reset()
	v.ViewerSide = pb.Side_SIDE_EMPIRE
	if err := renderScan(&b, v, true); err != nil || !strings.HasSuffix(b.String(), "   01\n   90\n 1 /+\n 0 ! \n") {
		t.Fatal(b.String(), err)
	}
}
