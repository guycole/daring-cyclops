package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	pingv1 "github.com/guycole/daring-cyclops/gen/proto/ping/v1"
	sessionv1 "github.com/guycole/daring-cyclops/gen/proto/session/v1"
	"github.com/guycole/daring-cyclops/internal/buildinfo"
	pingserver "github.com/guycole/daring-cyclops/internal/server/ping"
	"github.com/guycole/daring-cyclops/internal/server/records"
	sessionserver "github.com/guycole/daring-cyclops/internal/server/session"
	"github.com/guycole/daring-cyclops/internal/server/settings"
	"google.golang.org/grpc"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func startup(args []string) (*settings.Settings, error) {
	flagSet := flag.NewFlagSet("cyclopsd", flag.ContinueOnError)
	flagSet.SetOutput(os.Stderr)

	configFile := flagSet.String("config", "", "server YAML file")
	dataDir := flagSet.String("data-dir", "", "override the directory for both record files")
	var listenAddress string
	flagSet.StringVar(&listenAddress, "listen", listenAddress, "listen address")

	if err := flagSet.Parse(args); err != nil {
		return nil, err
	}

	if flagSet.NArg() != 0 {
		return nil, fmt.Errorf("unexpected positional arguments: %s", strings.Join(flagSet.Args(), " "))
	}

	rules, err := settings.Load(*configFile)
	if err != nil {
		return nil, err
	}
	if listenAddress != "" {
		rules.Server.Listen = listenAddress
	}
	if *dataDir != "" {
		rules.Persistence.Players = filepath.Join(*dataDir, filepath.Base(rules.Persistence.Players))
		rules.Persistence.Chronicles = filepath.Join(*dataDir, filepath.Base(rules.Persistence.Chronicles))
	}
	return rules, nil
}

func run(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runServer(ctx, args)
}

func runServer(ctx context.Context, args []string) error {
	rules, err := startup(args)
	if err != nil {
		return err
	}
	store, err := records.Open(rules.Persistence.Players, rules.Persistence.Chronicles)
	if err != nil {
		return fmt.Errorf("open records: %w", err)
	}
	listener, err := net.Listen("tcp", rules.Server.Listen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", rules.Server.Listen, err)
	}
	registry := sessionserver.NewRegistryWithRecords(rules, store)
	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(registry.ShutdownHeaders))
	pingv1.RegisterPingServiceServer(grpcServer, pingserver.NewService(buildinfo.EffectiveVersion(), time.Now))
	sessionv1.RegisterSessionServiceServer(grpcServer, sessionserver.NewService(registry))
	serve := make(chan error, 1)
	go func() { serve <- grpcServer.Serve(listener) }()
	select {
	case err := <-serve:
		return errors.Join(err, registry.Shutdown())
	case <-ctx.Done():
	}
	countdown := rules.Server.Shutdown
	deadline := time.Now().Add(time.Duration(countdown) * time.Second)
	registry.BeginShutdown(deadline)
	for _, remaining := range []int{30, 10, 5, 4, 3, 2, 1, 0} {
		if remaining >= countdown {
			continue
		}
		time.Sleep(time.Until(deadline.Add(-time.Duration(remaining) * time.Second)))
		registry.AnnounceShutdown(int64(remaining))
	}
	// Close admissions and game queues before draining clients. Bound streams
	// separately so a slow listener cannot delay process exit indefinitely.
	finalErr := registry.Shutdown()
	done := make(chan struct{})
	go func() { grpcServer.GracefulStop(); close(done) }()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		grpcServer.Stop()
	}
	return finalErr
}
