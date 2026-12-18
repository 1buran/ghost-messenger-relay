package server_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/1buran/ghost-messenger-relay/server"
)

func TestLoadOrCreateIdentity(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "relay.key")
	key, err := server.LoadOrCreateIdentity(path)
	if err != nil {
		t.Fatalf("LoadOrCreateIdentity() failed: %v", err)
	}
	firstID, err := peer.IDFromPrivateKey(key)
	if err != nil {
		t.Fatalf("failed to derive peer id: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("failed to stat identity: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("identity mode = %04o, want 0600", got)
	}

	reloaded, err := server.LoadOrCreateIdentity(path)
	if err != nil {
		t.Fatalf("second LoadOrCreateIdentity() failed: %v", err)
	}
	secondID, err := peer.IDFromPrivateKey(reloaded)
	if err != nil {
		t.Fatalf("failed to derive reloaded peer id: %v", err)
	}
	if firstID != secondID {
		t.Fatalf("reloaded peer id = %s, want %s", secondID, firstID)
	}
}

func TestLoadOrCreateIdentityRejectsInsecurePermissions(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "relay.key")
	if _, err := server.LoadOrCreateIdentity(path); err != nil {
		t.Fatalf("LoadOrCreateIdentity() failed: %v", err)
	}
	if err := os.Chmod(path, 0o644); err != nil { //nolint:gosec // intentionally insecure to test the permission check
		t.Fatalf("failed to chmod identity: %v", err)
	}
	if _, err := server.LoadOrCreateIdentity(path); err == nil {
		t.Fatal("LoadOrCreateIdentity() succeeded with insecure permissions, want error")
	}
}

func TestLoadOrCreateIdentityRejectsCorruptFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "relay.key")
	if err := os.WriteFile(path, []byte("not a key"), 0o600); err != nil {
		t.Fatalf("failed to write identity: %v", err)
	}
	if _, err := server.LoadOrCreateIdentity(path); err == nil {
		t.Fatal("LoadOrCreateIdentity() succeeded with corrupt file, want error")
	}
}

func TestLoadOrCreateIdentityRejectsEmptyPath(t *testing.T) {
	t.Parallel()

	if _, err := server.LoadOrCreateIdentity(""); err == nil {
		t.Fatal("LoadOrCreateIdentity() succeeded with empty path, want error")
	}
}
