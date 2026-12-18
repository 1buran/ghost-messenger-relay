package server_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/client"
	pbv2 "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/pb"
	"github.com/multiformats/go-multiaddr"

	"github.com/1buran/ghost-messenger-relay/allowlist"
	"github.com/1buran/ghost-messenger-relay/server"
)

const testProtocol = "/ghost-relay-test/echo/1.0.0"

func TestAllowlistedReserveAndRelay(t *testing.T) {
	t.Parallel()

	destKey := newKey(t)
	srcKey := newKey(t)
	relayedBytes := int64(10 << 30)
	relayedDuration := time.Hour

	srv := newTestServer(t, testAllowlist(t, peerID(t, destKey), peerID(t, srcKey)),
		server.WithMaxRelayedBytes(relayedBytes),
		server.WithMaxRelayedDuration(relayedDuration),
	)
	relayInfo := srv.AddrInfo()
	if len(relayInfo.Addrs) == 0 {
		t.Fatal("relay returned no addresses")
	}

	dest := newClientHost(t, destKey)
	src := newClientHost(t, srcKey)

	rsvp := reserve(t, dest, relayInfo)
	if rsvp.LimitData != uint64(relayedBytes) {
		t.Fatalf("reservation limit data = %d, want %d", rsvp.LimitData, relayedBytes)
	}
	if rsvp.LimitDuration != relayedDuration {
		t.Fatalf("reservation limit duration = %s, want %s", rsvp.LimitDuration, relayedDuration)
	}

	payload := bytes.Repeat([]byte{0x42}, 256<<10)
	echoErr := make(chan error, 1)
	dest.SetStreamHandler(testProtocol, func(stream network.Stream) {
		defer func() { _ = stream.Close() }()
		_ = stream.SetDeadline(time.Now().Add(10 * time.Second))

		buf := make([]byte, len(payload))
		if _, err := io.ReadFull(stream, buf); err != nil {
			echoErr <- err
			return
		}
		if _, err := stream.Write(buf); err != nil {
			echoErr <- err
			return
		}
		echoErr <- nil
	})

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	relayedAddr := circuitAddr(t, relayInfo, dest.ID())
	if err := src.Connect(ctx, peer.AddrInfo{ID: dest.ID(), Addrs: []multiaddr.Multiaddr{relayedAddr}}); err != nil {
		t.Fatalf("relayed connect failed: %v", err)
	}

	stream, err := src.NewStream(network.WithAllowLimitedConn(ctx, "relay test"), dest.ID(), testProtocol)
	if err != nil {
		t.Fatalf("failed to open stream over relay: %v", err)
	}
	defer func() { _ = stream.Close() }()
	_ = stream.SetDeadline(time.Now().Add(10 * time.Second))

	if _, err := stream.Write(payload); err != nil {
		t.Fatalf("failed to write payload: %v", err)
	}
	echo := make([]byte, len(payload))
	if _, err := io.ReadFull(stream, echo); err != nil {
		t.Fatalf("failed to read echo: %v", err)
	}
	if err := <-echoErr; err != nil {
		t.Fatalf("destination handler failed: %v", err)
	}
	if !bytes.Equal(echo, payload) {
		t.Fatal("echoed payload does not match")
	}
}

func TestNonAllowlistedPeerIsDenied(t *testing.T) {
	t.Parallel()

	allowedKey := newKey(t)
	outsiderKey := newKey(t)
	srv := newTestServer(t, testAllowlist(t, peerID(t, allowedKey)))
	relayInfo := srv.AddrInfo()

	allowedHost := newClientHost(t, allowedKey)
	outsider := newClientHost(t, outsiderKey)
	reserve(t, allowedHost, relayInfo)

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if _, err := client.Reserve(ctx, outsider, relayInfo); err == nil {
		t.Fatal("reservation by non-allowlisted peer succeeded, want error")
	}

	circuit := circuitAddr(t, relayInfo, allowedHost.ID())
	if err := outsider.Connect(ctx, peer.AddrInfo{ID: allowedHost.ID(), Addrs: []multiaddr.Multiaddr{circuit}}); err == nil {
		t.Fatal("relayed connection by non-allowlisted peer succeeded, want error")
	}
}

func TestTCPAndQUICListeners(t *testing.T) {
	t.Parallel()

	key := newKey(t)
	srv := newTestServer(t, testAllowlist(t, peerID(t, key)),
		server.WithListen([]string{"/ip4/127.0.0.1/tcp/0", "/ip4/127.0.0.1/udp/0/quic-v1"}),
	)

	relayInfo := srv.AddrInfo()
	quicInfo := peer.AddrInfo{ID: relayInfo.ID}
	for _, addr := range relayInfo.Addrs {
		if strings.Contains(addr.String(), "/quic-v1") {
			quicInfo.Addrs = append(quicInfo.Addrs, addr)
		}
	}
	if len(quicInfo.Addrs) == 0 {
		t.Fatalf("relay addrs %v do not include a QUIC address", relayInfo.Addrs)
	}

	h := newClientHost(t, key)
	reserve(t, h, quicInfo)
}

func TestReservationLimit(t *testing.T) {
	t.Parallel()

	firstKey := newKey(t)
	secondKey := newKey(t)
	srv := newTestServer(t, testAllowlist(t, peerID(t, firstKey), peerID(t, secondKey)),
		server.WithMaxReservations(1),
	)
	relayInfo := srv.AddrInfo()

	firstHost := newClientHost(t, firstKey)
	secondHost := newClientHost(t, secondKey)
	reserve(t, firstHost, relayInfo)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := client.Reserve(ctx, secondHost, relayInfo)
	if err == nil {
		t.Fatal("second reservation succeeded, want error")
	}
	var resErr client.ReservationError
	if !errors.As(err, &resErr) || resErr.Status != pbv2.Status_RESERVATION_REFUSED {
		t.Fatalf("second reservation error = %v, want RESERVATION_REFUSED", err)
	}
}

func TestWebSocketTLSServerStarts(t *testing.T) {
	t.Parallel()

	certPath, keyPath := writeSelfSignedCert(t, "relay.example")
	srv := newTestServer(t, testAllowlist(t, peerID(t, newKey(t))),
		server.WithListen([]string{"/ip4/127.0.0.1/tcp/0/tls/ws"}),
		server.WithTLS(certPath, keyPath),
	)

	foundWS := false
	for _, addr := range srv.AddrInfo().Addrs {
		if strings.Contains(addr.String(), "/tls/") && strings.Contains(addr.String(), "/ws") {
			foundWS = true
			break
		}
	}
	if !foundWS {
		t.Fatalf("relay addrs %v do not include a TLS WebSocket address", srv.AddrInfo().Addrs)
	}
}

func TestNewRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	allowed := testAllowlist(t, peerID(t, newKey(t)))
	identity := filepath.Join(t.TempDir(), "relay.key")
	if _, err := server.New(nil, discardLogger(), server.WithIdentity(identity)); err == nil {
		t.Fatal("New() succeeded with nil allowlist, want error")
	}
	if _, err := server.New(allowed, nil, server.WithIdentity(identity)); err == nil {
		t.Fatal("New() succeeded with nil logger, want error")
	}

	tests := []struct {
		name string
		opts []server.Option
	}{
		{name: "empty listen", opts: []server.Option{server.WithListen(nil)}},
		{name: "invalid listen", opts: []server.Option{server.WithListen([]string{"not-a-multiaddr"})}},
		{name: "zero reservations", opts: []server.Option{server.WithMaxReservations(0)}},
		{name: "one connection", opts: []server.Option{server.WithMaxConnections(1)}},
		{name: "tls listener without cert", opts: []server.Option{server.WithListen([]string{"/ip4/127.0.0.1/tcp/0/tls/ws"})}},
		{
			name: "missing tls files",
			opts: []server.Option{
				server.WithListen([]string{"/ip4/127.0.0.1/tcp/0/tls/ws"}),
				server.WithTLS(filepath.Join(t.TempDir(), "cert.pem"), filepath.Join(t.TempDir(), "key.pem")),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			opts := append([]server.Option{server.WithIdentity(filepath.Join(t.TempDir(), "relay.key"))}, tt.opts...)
			if _, err := server.New(allowed, discardLogger(), opts...); err == nil {
				t.Fatal("New() succeeded with invalid options, want error")
			}
		})
	}
}

func newTestServer(t *testing.T, allowed *allowlist.Set, opts ...server.Option) *server.Server {
	t.Helper()

	all := make([]server.Option, 0, len(opts)+2)
	all = append(all,
		server.WithIdentity(filepath.Join(t.TempDir(), "relay.key")),
		server.WithListen([]string{"/ip4/127.0.0.1/tcp/0"}),
	)
	all = append(all, opts...)
	srv, err := server.New(allowed, discardLogger(), all...)
	if err != nil {
		t.Fatalf("server.New() failed: %v", err)
	}
	t.Cleanup(func() {
		if err := srv.Close(); err != nil {
			t.Errorf("server.Close() failed: %v", err)
		}
	})
	return srv
}

func testAllowlist(t *testing.T, ids ...peer.ID) *allowlist.Set {
	t.Helper()

	var body strings.Builder
	body.WriteString("[test]\n")
	for i, id := range ids {
		fmt.Fprintf(&body, "%s = device-%d\n", id, i)
	}
	path := filepath.Join(t.TempDir(), "allowlist.ini")
	if err := os.WriteFile(path, []byte(body.String()), 0o600); err != nil {
		t.Fatalf("failed to write allowlist: %v", err)
	}
	set, err := allowlist.Load(path)
	if err != nil {
		t.Fatalf("allowlist.Load() failed: %v", err)
	}
	return set
}

func newClientHost(t *testing.T, key crypto.PrivKey) host.Host {
	t.Helper()

	h, err := libp2p.New(
		libp2p.Identity(key),
		libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"),
	)
	if err != nil {
		t.Fatalf("failed to create client host: %v", err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Errorf("client host Close() failed: %v", err)
		}
	})
	return h
}

func reserve(t *testing.T, h host.Host, info peer.AddrInfo) *client.Reservation {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var lastErr error
	for {
		rsvp, err := client.Reserve(ctx, h, info)
		if err == nil {
			return rsvp
		}
		lastErr = err
		select {
		case <-ctx.Done():
			t.Fatalf("reserve failed: %v", lastErr)
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func circuitAddr(t *testing.T, relayInfo peer.AddrInfo, dest peer.ID) multiaddr.Multiaddr {
	t.Helper()

	suffix, err := multiaddr.NewMultiaddr(fmt.Sprintf("/p2p/%s/p2p-circuit/p2p/%s", relayInfo.ID, dest))
	if err != nil {
		t.Fatalf("failed to build circuit suffix: %v", err)
	}
	for _, addr := range relayInfo.Addrs {
		if !strings.Contains(addr.String(), "/p2p-circuit") {
			return addr.Encapsulate(suffix)
		}
	}
	t.Fatal("relay has no direct address")
	return nil
}

func newKey(t *testing.T) crypto.PrivKey {
	t.Helper()

	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	return key
}

func peerID(t *testing.T, key crypto.PrivKey) peer.ID {
	t.Helper()

	id, err := peer.IDFromPrivateKey(key)
	if err != nil {
		t.Fatalf("failed to derive peer id: %v", err)
	}
	return id
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func writeSelfSignedCert(t *testing.T, hostname string) (string, string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate certificate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: hostname},
		DNSNames:     []string{hostname},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("failed to create certificate: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("failed to marshal certificate key: %v", err)
	}

	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatalf("failed to write cert: %v", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatalf("failed to write key: %v", err)
	}
	return certPath, keyPath
}
