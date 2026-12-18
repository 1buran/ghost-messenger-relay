// Command relay runs the Ghost Messenger libp2p circuit relay v2 server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger-relay/allowlist"
	"github.com/1buran/ghost-messenger-relay/config"
	"github.com/1buran/ghost-messenger-relay/server"
)

const (
	defaultConfigPath    = "relay.ini"
	configEnv            = "GHOST_RELAY_CONFIG"
	defaultAllowlistPath = "allowlist.ini"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("relay", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", defaultConfig(), "path to the INI configuration file")
	printPeerID := flags.Bool("print-peer-id", false, "print the relay peer ID and exit")
	printAddrs := flags.Bool("print-addrs", false, "print configured dial multiaddrs and exit")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected arguments: %s", strings.Join(flags.Args(), " "))
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}

	identity := cfg.Path("server", "identity", server.DefaultIdentity)
	listen := cfg.Strings("server", "listen", server.DefaultListenAddrs())
	announce := cfg.Strings("server", "announce", nil)
	if *printPeerID || *printAddrs {
		addrs := announce
		if len(addrs) == 0 {
			addrs = listen
		}
		if !*printAddrs {
			addrs = nil
		}
		return printIdentity(identity, *printPeerID, addrs, stdout)
	}

	logger := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	allowlistPath := cfg.Path("allowlist", "path", defaultAllowlistPath)
	allowed, err := allowlist.Load(allowlistPath)
	if err != nil {
		return err
	}

	maxReservations := cfg.Int("limits", "max_reservations", server.DefaultMaxReservations)
	maxReservationsPerIP := cfg.Int("limits", "max_reservations_per_ip", server.DefaultMaxReservationsPerIP)
	maxReservationsPerASN := cfg.Int("limits", "max_reservations_per_asn", server.DefaultMaxReservationsPerASN)
	maxCircuitsPerPeer := cfg.Int("limits", "max_circuits_per_peer", server.DefaultMaxCircuitsPerPeer)
	reservationTTL := cfg.Duration("limits", "reservation_ttl", server.DefaultReservationTTL)
	maxRelayedBytes := cfg.Int64("limits", "max_relayed_bytes", server.DefaultMaxRelayedBytes)
	maxRelayedDuration := cfg.Duration("limits", "max_relayed_duration", server.DefaultMaxRelayedDuration)
	maxConnections := cfg.Int("limits", "max_connections", server.DefaultMaxConnections)
	maxMemoryMB := cfg.Int64("limits", "max_memory_mb", server.DefaultMaxMemoryMB)

	srv, err := server.New(allowed, logger,
		server.WithIdentity(identity),
		server.WithListen(listen),
		server.WithAnnounce(announce),
		server.WithTLS(
			cfg.Path("server", "tls_cert", ""),
			cfg.Path("server", "tls_key", ""),
		),
		server.WithMaxReservations(maxReservations),
		server.WithMaxReservationsPerIP(maxReservationsPerIP),
		server.WithMaxReservationsPerASN(maxReservationsPerASN),
		server.WithMaxCircuitsPerPeer(maxCircuitsPerPeer),
		server.WithReservationTTL(reservationTTL),
		server.WithMaxRelayedBytes(maxRelayedBytes),
		server.WithMaxRelayedDuration(maxRelayedDuration),
		server.WithMaxConnections(maxConnections),
		server.WithMaxMemoryMB(maxMemoryMB),
	)
	if err != nil {
		return err
	}

	info := srv.AddrInfo()
	dialAddrs, err := srv.DialAddrs()
	if err != nil {
		_ = srv.Close()
		return err
	}
	logger.Info("relay started",
		"peer_id", info.ID.String(),
		"dial_addrs", dialAddrs,
		"allowlist", allowlistPath,
		"allowlisted_peers", allowed.Len(),
		"listen_addrs", listen,
		"announce_addrs", announce,
		"max_reservations", maxReservations,
		"max_relayed_bytes", maxRelayedBytes,
		"max_relayed_duration", maxRelayedDuration.String())

	return serve(srv, logger)
}

func defaultConfig() string {
	if path := os.Getenv(configEnv); path != "" {
		return path
	}
	return defaultConfigPath
}

func printIdentity(identity string, printPeerID bool, addrs []string, stdout io.Writer) error {
	key, err := server.LoadOrCreateIdentity(identity)
	if err != nil {
		return err
	}
	id, err := peer.IDFromPrivateKey(key)
	if err != nil {
		return fmt.Errorf("failed to derive peer id: %w", err)
	}
	if printPeerID {
		if _, err := fmt.Fprintln(stdout, id.String()); err != nil {
			return fmt.Errorf("failed to write peer id: %w", err)
		}
	}
	for _, addr := range addrs {
		if _, err := fmt.Fprintf(stdout, "%s/p2p/%s\n", strings.TrimSpace(addr), id); err != nil {
			return fmt.Errorf("failed to write dial addr: %w", err)
		}
	}
	return nil
}

func serve(srv *server.Server, logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	<-ctx.Done()
	logger.Info("relay stopping")
	if err := srv.Close(); err != nil {
		return fmt.Errorf("failed to close relay: %w", err)
	}
	logger.Info("relay stopped")
	return nil
}
