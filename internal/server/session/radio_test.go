package session

import (
	"bytes"
	"net"
	"strings"
	"time"

	"context"
	cli "github.com/guycole/daring-cyclops/internal/client/session"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"testing"

	pb "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/server/galaxy"
)

func radioTeam(t *testing.T) (*GameSession, *ship, *ship, *ship) {
	t.Helper()
	gs, s, enemy, _ := combatFixture(t)
	if err := gs.AddPlayerToLobby("Spock", SideFederation); err != nil {
		t.Fatal(err)
	}
	if _, err := gs.AssignShip("Spock", "Nike"); err != nil {
		t.Fatal(err)
	}
	ally := gs.ships["Spock"]
	ally.pos = point{11, 11}
	enemy.pos = point{28, 28}
	return gs, s, ally, enemy
}

func listenFixture(t *testing.T, gs *GameSession, s *ship, ctx context.Context) *radioReceiver {
	t.Helper()
	receiver, err := gs.openRadio(s, ctx)
	if err != nil {
		t.Fatal(err)
	}
	return receiver
}

func sendRadio(t *testing.T, gs *GameSession, name, id string, action pb.RadioRequest_Action, text string, addresses ...string) *order {
	t.Helper()
	o, err := gs.submitWeapon(name, id, &pb.RadioRequest{SessionId: gs.ID, PlayerName: name, RequestId: id, Action: action, Message: text, Recipients: addresses})
	if err != nil || o.err != nil {
		t.Fatal(o, err)
	}
	return o
}

func takeRadio(t *testing.T, receiver *radioReceiver) *pb.RadioEvent {
	t.Helper()
	select {
	case event := <-receiver.events:
		return event
	default:
		t.Fatal("radio event not received")
		return nil
	}
}

func noRadio(t *testing.T, receivers ...*radioReceiver) {
	t.Helper()
	for _, receiver := range receivers {
		select {
		case event := <-receiver.events:
			t.Fatalf("unexpected radio event kind %v", event.Kind)
		default:
		}
	}
}

func TestTellDeduplicatesAcrossVoidAndCloak(t *testing.T) {
	gs, s, ally, enemy := radioTeam(t)
	gs.Galaxy[s.pos.x][s.pos.y].Void = true
	s.device = true
	s.cloaked = true
	incoming := listenFixture(t, gs, ally, t.Context())
	self := listenFixture(t, gs, s, t.Context())
	hostile := listenFixture(t, gs, enemy, t.Context())
	text := "Need a tow at 12,24;/quiet; Aye."
	o := sendRadio(t, gs, "Kirk", "tell", pb.RadioRequest_TELL, text, "FRIENDLY", "Nike", "Nik")
	event := takeRadio(t, incoming)
	if event.Message != text || event.SenderShipName != "Lazor" || event.Distress != nil || event.Id == 0 || !s.cloaked {
		t.Fatal(event, s.cloaked)
	}
	if again := sendRadio(t, gs, "Kirk", "tell", pb.RadioRequest_TELL, text, "FRIENDLY", "Nike", "Nik"); again != o {
		t.Fatal("retry returned a different order")
	}
	noRadio(t, incoming, self, hostile)
	sendRadio(t, gs, "Spock", "reply", pb.RadioRequest_TELL, "On the way", "Lazor")
	if r := takeRadio(t, self); r.Message != "On the way" || r.Distress != nil {
		t.Fatal(r)
	}
	sendRadio(t, gs, "Kirk", "hidden-distress", pb.RadioRequest_DISTRESS, "")
	noRadio(t, incoming, hostile)
}

func TestDistressAtZeroEnergyRespectsRadioAndGag(t *testing.T) {
	gs, s, ally, enemy := radioTeam(t)
	friendly := listenFixture(t, gs, ally, t.Context())
	hostile := listenFixture(t, gs, enemy, t.Context())
	s.energy = 0
	s.hullDamage = 300
	s.lifeTicks = 3
	s.damage[pb.SubsystemReport_LIFE_SUPPORT] = gs.rules.Subsystems.Critical
	s.damage[pb.SubsystemReport_WARP_ENGINES] = gs.rules.Subsystems.Critical
	sendRadio(t, gs, "Spock", "gag", pb.RadioRequest_GAG, "", "Lazor")
	sendRadio(t, gs, "Kirk", "gagged", pb.RadioRequest_TELL, "Help", "FRIENDLY")
	noRadio(t, friendly)
	sendRadio(t, gs, "Kirk", "distress", pb.RadioRequest_DISTRESS, "")
	event := takeRadio(t, friendly)
	report := event.Distress
	if event.Kind != pb.RadioEvent_DISTRESS || report.GetEnergy().GetCurrent() != 0 || report.GetHullDamage() != 300 ||
		report.GetWarpCondition() != pb.SubsystemReport_INOPERATIVE || report.GetLifeSupportTicks() != 3 || report.GetPosition().GetX() != 10 || s.energy != 0 {
		t.Fatal(event)
	}
	noRadio(t, hostile)
	sendRadio(t, gs, "Spock", "off", pb.RadioRequest_OFF, "")
	sendRadio(t, gs, "Kirk", "off-distress", pb.RadioRequest_DISTRESS, "")
	noRadio(t, friendly)
	sendRadio(t, gs, "Spock", "on", pb.RadioRequest_ON, "")
	sendRadio(t, gs, "Kirk", "on-distress", pb.RadioRequest_DISTRESS, "")
	takeRadio(t, friendly)
}

func TestRadioReconnectDropsOldAndMissedMessages(t *testing.T) {
	gs, _, ally, _ := radioTeam(t)
	ctx, cancel := context.WithCancel(t.Context())
	old := listenFixture(t, gs, ally, ctx)
	sendRadio(t, gs, "Kirk", "first", pb.RadioRequest_TELL, "Old", "Nike")
	takeRadio(t, old)
	cancel()
	missed := sendRadio(t, gs, "Kirk", "missed", pb.RadioRequest_TELL, "Missed", "Nike")
	current := listenFixture(t, gs, ally, t.Context())
	if same := sendRadio(t, gs, "Kirk", "missed", pb.RadioRequest_TELL, "Missed", "Nike"); same != missed {
		t.Fatal("retry did not reuse missed result")
	}
	noRadio(t, current, old)
	sendRadio(t, gs, "Kirk", "fresh", pb.RadioRequest_TELL, "Fresh", "Nike")
	if event := takeRadio(t, current); event.Message != "Fresh" {
		t.Fatal(event)
	}
}

func TestRadioQueueAndIndependentFailure(t *testing.T) {
	gs, s, ally, enemy := radioTeam(t)
	friendly := listenFixture(t, gs, ally, t.Context())
	hostile := listenFixture(t, gs, enemy, t.Context())
	s.damage[pb.SubsystemReport_SUBSPACE_RADIO] = gs.rules.Subsystems.Critical
	o := sendRadio(t, gs, "Kirk", "failure", pb.RadioRequest_TELL, "Message", "ALL")
	if o.weapon.result.(*pb.RadioResponse).Result != pb.RadioResponse_TRANSMISSION_FAILED {
		t.Fatal(o)
	}
	noRadio(t, friendly, hostile)
	s.damage[pb.SubsystemReport_SUBSPACE_RADIO] = 0
	ally.damage[pb.SubsystemReport_SUBSPACE_RADIO] = gs.rules.Subsystems.Critical + 100
	submit(t, gs, request("move-before-radio", impulse, -1, 0))
	radio := sendRadio(t, gs, "Kirk", "after", pb.RadioRequest_TELL, "After impulse", "ALL")
	submit(t, gs, &pb.MoveShipRequest{SessionId: gs.ID, PlayerName: "Khan", RequestId: "enemy-impulse", Mode: impulse, Destination: &pb.Position{X: 1}, Relative: true})
	gs.advance()
	noRadio(t, friendly, hostile)
	if radio.weapon.result != nil {
		t.Fatal("radio executed during move")
	}
	gs.advance()
	noRadio(t, friendly)
	if event := takeRadio(t, hostile); event.Tick != 2 || event.Message != "After impulse" {
		t.Fatal(event)
	}
}

func TestTellAcheronRelocatesOnceWithoutRevealingPosition(t *testing.T) {
	gs, s, _, _ := radioTeam(t)
	gs.rules.Acheron.TellRelocation = 100
	s.cloaked = true
	a := &ship{profile: "acheron", pos: point{30, 31}, cloaked: true, device: true, shieldEnergy: 2000}
	gs.acheron = a
	for x := range gs.Galaxy {
		for y := range gs.Galaxy[x] {
			gs.Galaxy[x][y].Object = galaxy.Star
		}
	}
	one := s.pos.add(point{6, 6})
	gs.Galaxy[one.x][one.y] = galaxy.Sector{Void: true}
	receiver := listenFixture(t, gs, s, t.Context())
	sendRadio(t, gs, "Kirk", "all", pb.RadioRequest_TELL, "Hello", "ALL")
	noRadio(t, receiver)
	if a.pos != (point{30, 31}) {
		t.Fatal(a.pos)
	}
	sent := sendRadio(t, gs, "Kirk", "acheron", pb.RadioRequest_TELL, "Hello", "ACHERON", "acheron")
	if event := takeRadio(t, receiver); event.SenderShipName != "Acheron" || event.Distress != nil || a.pos != one || !a.cloaked || !s.cloaked {
		t.Fatal(event, a.pos)
	}
	two := one.add(point{1, 0})
	gs.Galaxy[two.x][two.y] = galaxy.Sector{}
	if again := sendRadio(t, gs, "Kirk", "acheron", pb.RadioRequest_TELL, "Hello", "ACHERON", "acheron"); again != sent || a.pos != one {
		t.Fatal(a.pos)
	}
	noRadio(t, receiver)
	gs.acheron = nil
	missing := sendRadio(t, gs, "Kirk", "absent", pb.RadioRequest_TELL, "Hello", "ACHERON")
	if missing.weapon.result.(*pb.RadioResponse).Result != pb.RadioResponse_ACHERON_UNAVAILABLE {
		t.Fatal(missing)
	}
}

func TestDistressRescueOverLiveRPCs(t *testing.T) {
	gs, s, _, _ := radioTeam(t)
	s.energy = 0
	gs.rules.Simulation.Interval = 5 * time.Millisecond
	registry := NewRegistry()
	registry.sessions[gs.ID] = gs
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	pb.RegisterSessionServiceServer(server, NewService(registry))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	t.Cleanup(registry.Close)
	address := listener.Addr().String()
	connection, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	c := pb.NewSessionServiceClient(connection)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	stream, err := c.WatchRadio(ctx, &pb.WatchRadioRequest{SessionId: gs.ID, PlayerName: "Spock"})
	if err != nil {
		t.Fatal(err)
	}
	if event, err := stream.Recv(); err != nil || event.GetKind() != pb.RadioEvent_READY {
		t.Fatal(event, err)
	}
	var out, errors bytes.Buffer
	args := []string{"-server", address, "-session", gs.ID, "-player", "Kirk", "-request-id", "distress"}
	if err := cli.RunRadio(ctx, "distress", args, &out, &errors); err != nil || !strings.Contains(out.String(), "Transmission sent") {
		t.Fatal(out.String(), errors.String(), err)
	}
	if event, err := stream.Recv(); err != nil || event.GetKind() != pb.RadioEvent_DISTRESS || event.GetDistress().GetEnergy().GetCurrent() != 0 {
		t.Fatal(event, err)
	}
	transfer, err := c.TransferEnergy(ctx, &pb.TransferEnergyRequest{SessionId: gs.ID, PlayerName: "Spock", RequestId: "rescue", RecipientShipName: "Lazor", EnergyRequested: 100})
	if err != nil || transfer.GetEnergyReceived() != 90 {
		t.Fatal(transfer, err)
	}
	gs.mu.Lock()
	gs.startClock()
	gs.mu.Unlock()
	movement, err := c.MoveShip(ctx, &pb.MoveShipRequest{SessionId: gs.ID, PlayerName: "Kirk", RequestId: "resume", Mode: impulse, Relative: true, Destination: &pb.Position{Y: 1}})
	if err != nil || movement.GetPosition().GetY() != 12 || movement.GetShipEnergy() != 86 {
		t.Fatal(movement, err)
	}
}
