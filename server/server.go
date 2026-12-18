// Package server builds and runs the libp2p circuit relay v2 service.
package server

import (
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/peer"
	rcmgr "github.com/libp2p/go-libp2p/p2p/host/resource-manager"
	"github.com/libp2p/go-libp2p/p2p/net/connmgr"
	relayv2 "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/relay"
	quic "github.com/libp2p/go-libp2p/p2p/transport/quic"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	"github.com/libp2p/go-libp2p/p2p/transport/websocket"
	"github.com/multiformats/go-multiaddr"

	"github.com/1buran/ghost-messenger-relay/allowlist"
)

const (
	// DefaultIdentity is the default Ed25519 identity file path.
	DefaultIdentity = "relay.key"
	// DefaultMaxReservations is the default number of active relay reservations.
	DefaultMaxReservations = 64
	// DefaultMaxReservationsPerIP is the default reservation limit per IP.
	DefaultMaxReservationsPerIP = 16
	// DefaultMaxReservationsPerASN is the default reservation limit per ASN.
	DefaultMaxReservationsPerASN = 32
	// DefaultMaxCircuitsPerPeer is the default relayed connection limit per peer.
	DefaultMaxCircuitsPerPeer = 16
	// DefaultReservationTTL is the default reservation lifetime.
	DefaultReservationTTL = time.Hour
	// DefaultMaxRelayedBytes is the default per-direction relayed byte limit.
	DefaultMaxRelayedBytes int64 = 10 << 30
	// DefaultMaxRelayedDuration is the default relayed connection lifetime limit.
	DefaultMaxRelayedDuration = 24 * time.Hour
	// DefaultMaxConnections is the default connection manager high-water mark.
	DefaultMaxConnections = 128
	// DefaultMaxMemoryMB is the default resource manager memory budget in MiB.
	DefaultMaxMemoryMB int64 = 512
)

// DefaultListenAddrs returns a fresh copy of the default listen multiaddrs.
func DefaultListenAddrs() []string {
	return []string{
		"/ip4/0.0.0.0/tcp/4001",
		"/ip4/0.0.0.0/udp/4001/quic-v1",
	}
}

type options struct {
	identity              string
	listen                []string
	announce              []string
	tlsCert               string
	tlsKey                string
	maxReservations       int
	maxReservationsPerIP  int
	maxReservationsPerASN int
	maxCircuitsPerPeer    int
	reservationTTL        time.Duration
	maxRelayedBytes       int64
	maxRelayedDuration    time.Duration
	maxConnections        int
	maxMemoryMB           int64
}

// Option configures the relay server before it is created.
type Option func(*options)

// WithIdentity sets the Ed25519 identity file path.
func WithIdentity(path string) Option {
	return func(o *options) { o.identity = path }
}

// WithListen sets the listen multiaddrs.
func WithListen(addrs []string) Option {
	return func(o *options) { o.listen = addrs }
}

// WithAnnounce sets the public dial multiaddrs.
func WithAnnounce(addrs []string) Option {
	return func(o *options) { o.announce = addrs }
}

// WithTLS sets the certificate and key paths for TLS WebSocket listeners.
func WithTLS(cert, key string) Option {
	return func(o *options) {
		o.tlsCert = cert
		o.tlsKey = key
	}
}

// WithMaxReservations sets the maximum number of active relay reservations.
func WithMaxReservations(n int) Option {
	return func(o *options) { o.maxReservations = n }
}

// WithMaxReservationsPerIP sets the reservation limit per IP address.
func WithMaxReservationsPerIP(n int) Option {
	return func(o *options) { o.maxReservationsPerIP = n }
}

// WithMaxReservationsPerASN sets the reservation limit per ASN.
func WithMaxReservationsPerASN(n int) Option {
	return func(o *options) { o.maxReservationsPerASN = n }
}

// WithMaxCircuitsPerPeer sets the relayed connection limit per peer.
func WithMaxCircuitsPerPeer(n int) Option {
	return func(o *options) { o.maxCircuitsPerPeer = n }
}

// WithReservationTTL sets the reservation lifetime.
func WithReservationTTL(ttl time.Duration) Option {
	return func(o *options) { o.reservationTTL = ttl }
}

// WithMaxRelayedBytes sets the per-direction relayed byte limit.
func WithMaxRelayedBytes(n int64) Option {
	return func(o *options) { o.maxRelayedBytes = n }
}

// WithMaxRelayedDuration sets the relayed connection lifetime limit.
func WithMaxRelayedDuration(d time.Duration) Option {
	return func(o *options) { o.maxRelayedDuration = d }
}

// WithMaxConnections sets the connection manager high-water mark.
func WithMaxConnections(n int) Option {
	return func(o *options) { o.maxConnections = n }
}

// WithMaxMemoryMB sets the resource manager memory budget in MiB.
func WithMaxMemoryMB(n int64) Option {
	return func(o *options) { o.maxMemoryMB = n }
}

// Server owns the relay libp2p host and its circuit relay v2 service.
type Server struct {
	host host.Host
}

// New creates the relay host, applies the allowlist and starts the circuit
// relay v2 service.
func New(allowed *allowlist.Set, logger *slog.Logger, opts ...Option) (*Server, error) {
	switch {
	case allowed == nil:
		return nil, errors.New("allowlist is nil")
	case logger == nil:
		return nil, errors.New("logger is nil")
	}

	o := options{
		identity:              DefaultIdentity,
		listen:                DefaultListenAddrs(),
		maxReservations:       DefaultMaxReservations,
		maxReservationsPerIP:  DefaultMaxReservationsPerIP,
		maxReservationsPerASN: DefaultMaxReservationsPerASN,
		maxCircuitsPerPeer:    DefaultMaxCircuitsPerPeer,
		reservationTTL:        DefaultReservationTTL,
		maxRelayedBytes:       DefaultMaxRelayedBytes,
		maxRelayedDuration:    DefaultMaxRelayedDuration,
		maxConnections:        DefaultMaxConnections,
		maxMemoryMB:           DefaultMaxMemoryMB,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	if err := validateOptions(&o); err != nil {
		return nil, err
	}

	listenAddrs, err := parseAddrs(o.listen)
	if err != nil {
		return nil, err
	}
	announceAddrs, err := parseAddrs(o.announce)
	if err != nil {
		return nil, err
	}
	key, err := LoadOrCreateIdentity(o.identity)
	if err != nil {
		return nil, fmt.Errorf("failed to load identity: %w", err)
	}
	transportOpts, err := transportOptions(listenAddrs, o.tlsCert, o.tlsKey)
	if err != nil {
		return nil, err
	}

	high := o.maxConnections
	cm, err := connmgr.NewConnManager(high/2, high, connmgr.WithGracePeriod(time.Minute))
	if err != nil {
		return nil, fmt.Errorf("failed to create connection manager: %w", err)
	}

	limits := rcmgr.DefaultLimits
	libp2p.SetDefaultServiceLimits(&limits)
	scaled := limits.Scale(o.maxMemoryMB*(1<<20), high*4)
	rm, err := rcmgr.NewResourceManager(rcmgr.NewFixedLimiter(scaled))
	if err != nil {
		return nil, fmt.Errorf("failed to create resource manager: %w", err)
	}

	resources := relayv2.DefaultResources()
	resources.ReservationTTL = o.reservationTTL
	resources.MaxReservations = o.maxReservations
	resources.MaxReservationsPerIP = o.maxReservationsPerIP
	resources.MaxReservationsPerASN = o.maxReservationsPerASN
	resources.MaxCircuits = o.maxCircuitsPerPeer
	resources.Limit = &relayv2.RelayLimit{
		Duration: o.maxRelayedDuration,
		Data:     o.maxRelayedBytes,
	}

	libp2pOpts := []libp2p.Option{
		libp2p.Identity(key),
		libp2p.ListenAddrs(listenAddrs...),
		libp2p.ConnectionManager(cm),
		libp2p.ResourceManager(rm),
		libp2p.DisableRelay(),
		libp2p.ForceReachabilityPublic(),
		libp2p.ConnectionGater(newGater(allowed, logger)),
	}
	libp2pOpts = append(libp2pOpts, transportOpts...)
	if len(announceAddrs) > 0 {
		libp2pOpts = append(libp2pOpts, libp2p.AddrsFactory(func([]multiaddr.Multiaddr) []multiaddr.Multiaddr {
			return append([]multiaddr.Multiaddr(nil), announceAddrs...)
		}))
	}
	libp2pOpts = append(libp2pOpts, libp2p.EnableRelayService(
		relayv2.WithACL(newACL(allowed, logger)),
		relayv2.WithResources(resources),
	))

	h, err := libp2p.New(libp2pOpts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create relay host: %w", err)
	}
	return &Server{host: h}, nil
}

// AddrInfo returns the relay peer ID and advertised addresses without /p2p.
func (s *Server) AddrInfo() peer.AddrInfo {
	return peer.AddrInfo{ID: s.host.ID(), Addrs: s.host.Addrs()}
}

// DialAddrs returns full dial multiaddrs with /p2p/<peer-id>.
func (s *Server) DialAddrs() ([]string, error) {
	info := s.AddrInfo()
	addrs, err := peer.AddrInfoToP2pAddrs(&info)
	if err != nil {
		return nil, fmt.Errorf("failed to build dial addrs: %w", err)
	}
	out := make([]string, 0, len(addrs))
	for _, addr := range addrs {
		out = append(out, addr.String())
	}
	return out, nil
}

// Close shuts down the relay host and its relay service.
func (s *Server) Close() error {
	return s.host.Close()
}

func validateOptions(o *options) error {
	switch {
	case strings.TrimSpace(o.identity) == "":
		return errors.New("identity path is empty")
	case len(o.listen) == 0:
		return errors.New("at least one listen address is required")
	case o.maxReservations <= 0:
		return errors.New("max reservations must be positive")
	case o.maxReservationsPerIP <= 0:
		return errors.New("max reservations per IP must be positive")
	case o.maxReservationsPerASN <= 0:
		return errors.New("max reservations per ASN must be positive")
	case o.maxCircuitsPerPeer <= 0:
		return errors.New("max circuits per peer must be positive")
	case o.reservationTTL <= 0:
		return errors.New("reservation TTL must be positive")
	case o.maxRelayedBytes <= 0:
		return errors.New("max relayed bytes must be positive")
	case o.maxRelayedDuration <= 0:
		return errors.New("max relayed duration must be positive")
	case o.maxConnections < 2:
		return errors.New("max connections must be at least 2")
	case o.maxMemoryMB <= 0:
		return errors.New("max memory must be positive")
	}
	return nil
}

func parseAddrs(raw []string) ([]multiaddr.Multiaddr, error) {
	addrs := make([]multiaddr.Multiaddr, 0, len(raw))
	for _, item := range raw {
		addr, err := multiaddr.NewMultiaddr(strings.TrimSpace(item))
		if err != nil {
			return nil, fmt.Errorf("failed to parse multiaddr %q: %w", item, err)
		}
		addrs = append(addrs, addr)
	}
	return addrs, nil
}

func transportOptions(listenAddrs []multiaddr.Multiaddr, tlsCert, tlsKey string) ([]libp2p.Option, error) {
	var wsConfigured, tlsConfigured bool
	for _, addr := range listenAddrs {
		if addrHasProtocol(addr, multiaddr.P_WS) || addrHasProtocol(addr, multiaddr.P_WSS) {
			wsConfigured = true
		}
		if addrHasProtocol(addr, multiaddr.P_TLS) || addrHasProtocol(addr, multiaddr.P_WSS) {
			tlsConfigured = true
		}
	}

	opts := []libp2p.Option{
		libp2p.Transport(tcp.NewTCPTransport),
		libp2p.Transport(quic.NewTransport),
	}
	if !wsConfigured {
		return opts, nil
	}
	if !tlsConfigured {
		return append(opts, libp2p.Transport(websocket.New)), nil
	}
	if tlsCert == "" || tlsKey == "" {
		return nil, errors.New("TLS WebSocket listener requires tls_cert and tls_key")
	}

	cert, err := tls.LoadX509KeyPair(tlsCert, tlsKey)
	if err != nil {
		return nil, fmt.Errorf("failed to load TLS certificate: %w", err)
	}
	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}
	return append(opts, libp2p.Transport(websocket.New, websocket.WithTLSConfig(tlsConfig))), nil
}

func addrHasProtocol(addr multiaddr.Multiaddr, proto int) bool {
	_, err := addr.ValueForProtocol(proto)
	return err == nil
}
