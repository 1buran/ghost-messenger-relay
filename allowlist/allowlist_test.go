package allowlist_test

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"

	"github.com/1buran/ghost-messenger-relay/allowlist"
)

func TestLoadAndACL(t *testing.T) {
	t.Parallel()

	alicePhone := newPeerID(t)
	aliceLaptop := newPeerID(t)
	bob := newPeerID(t)
	outsider := newPeerID(t)

	path := writeAllowlist(t, fmt.Sprintf(`
# Account devices.

[account-alice]
%s = Pixel
%s = Laptop

[account-bob]
%s =
`, alicePhone, aliceLaptop, bob))

	set, err := allowlist.Load(path)
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}
	if set.Len() != 3 {
		t.Fatalf("Len() = %d, want 3", set.Len())
	}
	for _, id := range []peer.ID{alicePhone, aliceLaptop, bob} {
		if !set.Allowed(id) {
			t.Fatalf("Allowed(%s) = false, want true", id)
		}
	}
	if set.Allowed(outsider) {
		t.Fatalf("Allowed(%s) = true, want false", outsider)
	}

	addr := multiaddr.StringCast("/ip4/203.0.113.10/tcp/4001")
	if !set.AllowReserve(alicePhone, addr) {
		t.Fatal("AllowReserve(alicePhone) = false, want true")
	}
	if set.AllowReserve(outsider, addr) {
		t.Fatal("AllowReserve(outsider) = true, want false")
	}
	if !set.AllowConnect(alicePhone, addr, bob) {
		t.Fatal("AllowConnect(alicePhone, bob) = false, want true")
	}
	if set.AllowConnect(alicePhone, addr, outsider) {
		t.Fatal("AllowConnect(alicePhone, outsider) = true, want false")
	}
	if set.AllowConnect(outsider, addr, bob) {
		t.Fatal("AllowConnect(outsider, bob) = true, want false")
	}
}

func TestLoadRejectsInvalidAllowlist(t *testing.T) {
	t.Parallel()

	first := newPeerID(t)

	tests := []struct {
		name string
		body string
	}{
		{name: "empty file", body: "# no devices\n"},
		{name: "invalid peer id", body: "[account]\nnot-a-peer-id = Device\n"},
		{name: "peer outside section", body: first.String() + " = Device\n"},
		{
			name: "duplicate peer",
			body: fmt.Sprintf("[first]\n%s = One\n[second]\n%s = Two\n", first, first),
		},
		{name: "malformed section", body: "[account\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := allowlist.Load(writeAllowlist(t, tt.body))
			if err == nil {
				t.Fatal("Load() succeeded, want error")
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	t.Parallel()

	if _, err := allowlist.Load(filepath.Join(t.TempDir(), "missing.ini")); err == nil {
		t.Fatal("Load() succeeded, want error")
	}
}

func TestNilSetDenies(t *testing.T) {
	t.Parallel()

	var set *allowlist.Set
	id := newPeerID(t)
	if set.Allowed(id) || set.AllowReserve(id, nil) || set.AllowConnect(id, nil, id) {
		t.Fatal("nil allowlist allowed a peer")
	}
	if set.Len() != 0 {
		t.Fatalf("Len() = %d, want 0", set.Len())
	}
}

func writeAllowlist(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "allowlist.ini")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("failed to write allowlist: %v", err)
	}
	return path
}

func newPeerID(t *testing.T) peer.ID {
	t.Helper()

	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	id, err := peer.IDFromPrivateKey(priv)
	if err != nil {
		t.Fatalf("failed to derive peer id: %v", err)
	}
	return id
}
