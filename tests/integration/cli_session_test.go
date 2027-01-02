package integration_test

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	sessionv1 "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	sessionserver "github.com/guycole/daring-cyclops/internal/server/session"
	"github.com/guycole/daring-cyclops/internal/server/settings"
	"google.golang.org/grpc"
)

// ---------------------------------------------------------------------------
// T040: CLI session integration tests
// ---------------------------------------------------------------------------

func TestCLISessionCreate(t *testing.T) {
	address := startSessionTCPServer(t)

	output, err := runCLI(t, "session", "create",
		"-server", address,
		"-player", "Kirk",
		"-timeout", "2s",
	)
	if err != nil {
		t.Fatalf("CLI session create returned error: %v\noutput:\n%s", err, output)
	}

	if !strings.Contains(output, "Session created:") {
		t.Fatalf("output missing 'Session created:': %q", output)
	}
	if !strings.Contains(output, "Mode: REGULAR") {
		t.Fatalf("output missing 'Mode: REGULAR': %q", output)
	}
}

func TestCLISessionList(t *testing.T) {
	address := startSessionTCPServer(t)

	// Create a session first.
	_, err := runCLI(t, "session", "create",
		"-server", address,
		"-player", "Kirk",
		"-timeout", "2s",
	)
	if err != nil {
		t.Fatalf("setup CreateSession failed: %v", err)
	}

	output, err := runCLI(t, "session", "list",
		"-server", address,
		"-timeout", "2s",
	)
	if err != nil {
		t.Fatalf("CLI session list returned error: %v\noutput:\n%s", err, output)
	}

	if !strings.Contains(output, "WAITING") {
		t.Fatalf("list output should contain WAITING state: %q", output)
	}
}

func TestCLISessionCreateMissingPlayer(t *testing.T) {
	address := startSessionTCPServer(t)

	_, err := runCLI(t, "session", "create",
		"-server", address,
		"-timeout", "2s",
	)
	if err == nil {
		t.Fatal("expected error when player name is missing")
	}
}

func TestCLISessionUnknownSubcommand(t *testing.T) {
	address := startSessionTCPServer(t)

	output, err := runCLI(t, "session", "badcmd",
		"-server", address,
	)
	if err == nil {
		t.Fatalf("expected error for unknown sub-command\noutput:\n%s", output)
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func startSessionTCPServer(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen failed: %v", err)
	}

	grpcServer := grpc.NewServer()
	rules := settings.Defaults()
	rules.Simulation.Interval = 10 * time.Millisecond
	// Keep baseline command tests independent of randomly placed defenses.
	rules.Acheron.InitialDelay = 10000
	rules.Planets.Interval = 10000
	rules.Starbases.Interval = 10000
	registry := sessionserver.NewRegistryWithSettings(rules)
	t.Cleanup(registry.Close)
	sessionv1.RegisterSessionServiceServer(grpcServer, sessionserver.NewService(registry))

	go func() {
		_ = grpcServer.Serve(listener)
	}()
	t.Cleanup(func() {
		grpcServer.Stop()
		_ = listener.Close()
	})

	return listener.Addr().String()
}

func TestCLIMovement(t *testing.T) {
	address := startSessionTCPServer(t)
	create, err := runCLI(t, "session", "create", "-server", address, "-player", "Viper")
	if err != nil {
		t.Fatal(err, create)
	}
	var id string
	if _, err := fmt.Sscanf(create, "Session created: %s", &id); err != nil {
		t.Fatal(err, create)
	}
	active, err := runCLI(t, "session", "activate", "-server", address, "-player", "Viper", "-session", id)
	if err != nil {
		t.Fatal(err, active)
	}
	_, pos, ok := strings.Cut(active, "Position: ")
	if !ok {
		t.Fatal(active)
	}
	var x, y int
	if _, err := fmt.Sscanf(pos, "(%d, %d)", &x, &y); err != nil {
		t.Fatal(err, active)
	}
	for _, cmd := range []string{"scan", "sc", "srscan", "sr"} {
		view, err := runCLI(t, "session", cmd, "-server", address, "-player", "Viper", "-session", id, "-short", "C", "-2", "1", "W")
		if err != nil || !strings.Contains(view, fmt.Sprintf("Position (%d, %d)", x, y)) || !strings.Contains(view, "L") {
			t.Fatal(view, err)
		}
	}
	dx := "1"
	if x == 74 {
		dx = "-1"
	}
	args := []string{"session", "move", "-server", address, "-player", "Viper", "-session", id, "-request-id", "west-or-east", "-relative", "-x", dx, "-y", "0"}
	result, err := runCLI(t, args...)
	if err != nil || !strings.Contains(result, "energy 4996") {
		t.Fatal(result, err)
	}
	retry, err := runCLI(t, args...)
	if err != nil || result != retry {
		t.Fatalf("retry returned %q, want %q (%v)", retry, result, err)
	}
}

func TestCLIShipReport(t *testing.T) {
	addr := startSessionTCPServer(t)
	created, err := runCLI(t, "session", "create", "-server", addr, "-player", "Viper")
	if err != nil {
		t.Fatal(created, err)
	}
	var id string
	if _, err := fmt.Sscanf(created, "Session created: %s", &id); err != nil {
		t.Fatal(err)
	}
	run := func(command string, fields ...string) string {
		t.Helper()
		args := []string{"session", command, "-server", addr, "-session", id, "-player", "Viper"}
		out, err := runCLI(t, append(args, fields...)...)
		if err != nil {
			t.Fatal(out, err)
		}
		return out
	}
	run("activate")
	full := run("status")
	if !strings.Contains(full, "Energy: 5000/5000") || !strings.Contains(full, "SENSORS") || strings.Count(full, "OPERATIONAL") != 10 {
		t.Fatal(full)
	}
	brief := run("st", "E", "D", "SH")
	if !strings.Contains(brief, "Shields: 5000/5000") || !strings.Contains(brief, "Hull damage: 0/2500") || strings.Contains(brief, "Location") {
		t.Fatal(brief)
	}
	devices := run("da", "SH", "T")
	if !strings.Contains(devices, "DEFLECTOR SHIELDS") || !strings.Contains(devices, "TORPEDO TUBES") || strings.Count(devices, "OPERATIONAL") != 2 || strings.Contains(devices, "Hull damage") {
		t.Fatal(devices)
	}
	public, err := runCLI(t, "session", "status", "-server", addr, "-session", id)
	if err != nil || strings.Contains(public, "Energy:") || strings.Contains(public, "SENSORS") {
		t.Fatal(public, err)
	}
}

func TestCLITeamIntelligence(t *testing.T) {
	address := startSessionTCPServer(t)
	created, err := runCLI(t, "session", "create", "-server", address, "-player", "Viper")
	if err != nil {
		t.Fatal(created, err)
	}
	var id string
	if _, err := fmt.Sscanf(created, "Session created: %s", &id); err != nil {
		t.Fatal(err)
	}
	args := []string{"-server", address, "-session", id, "-player", "Viper"}
	if out, err := runCLI(t, append([]string{"session", "activate"}, args...)...); err != nil {
		t.Fatal(out, err)
	}
	summary, err := runCLI(t, append([]string{"session", "summary"}, args...)...)
	if err != nil || !strings.Contains(summary, "NEUTRAL") || !strings.Contains(summary, "60") {
		t.Fatal(summary, err)
	}
	listed, err := runCLI(t, append(append([]string{"session", "list"}, args...), "PLANETS")...)
	if err != nil || !strings.Contains(listed, "No matching reports.") {
		t.Fatal(listed, err)
	}
	combined, err := runCLI(t, append(append([]string{"session", "list"}, args...), "SUMMARY")...)
	if err != nil || !strings.Contains(combined, "NEUTRAL") || strings.Contains(combined, "PLANET (") {
		t.Fatal(combined, err)
	}
}
