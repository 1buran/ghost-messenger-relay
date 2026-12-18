package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/libp2p/go-libp2p/core/peer"
)

func TestPrintPeerIDAndAddrs(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	configPath := filepath.Join(dir, "relay.ini")
	body := `
[server]
identity = relay.key
listen = /ip4/0.0.0.0/tcp/4001
announce = /dns4/relay.example/tcp/8443/tls/ws

[allowlist]
path = allowlist.ini
`
	if err := os.WriteFile(configPath, []byte(body), 0o600); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	var stdout, stderr bytes.Buffer
	if err := run([]string{"-config", configPath, "-print-peer-id"}, &stdout, &stderr); err != nil {
		t.Fatalf("run(-print-peer-id) failed: %v (stderr: %s)", err, stderr.String())
	}
	firstID := strings.TrimSpace(stdout.String())
	if _, err := peer.Decode(firstID); err != nil {
		t.Fatalf("printed peer id %q is invalid: %v", firstID, err)
	}

	stdout.Reset()
	stderr.Reset()
	if err := run([]string{"-config", configPath, "-print-peer-id"}, &stdout, &stderr); err != nil {
		t.Fatalf("second run(-print-peer-id) failed: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); got != firstID {
		t.Fatalf("second peer id = %q, want %q", got, firstID)
	}

	info, err := os.Stat(filepath.Join(dir, "relay.key"))
	if err != nil {
		t.Fatalf("failed to stat identity: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("identity mode = %04o, want 0600", got)
	}

	stdout.Reset()
	stderr.Reset()
	if err := run([]string{"-config", configPath, "-print-addrs"}, &stdout, &stderr); err != nil {
		t.Fatalf("run(-print-addrs) failed: %v", err)
	}
	want := "/dns4/relay.example/tcp/8443/tls/ws/p2p/" + firstID + "\n"
	if stdout.String() != want {
		t.Fatalf("print-addrs = %q, want %q", stdout.String(), want)
	}
}

func TestRunRejectsMissingConfig(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer
	if err := run([]string{"-config", filepath.Join(t.TempDir(), "missing.ini")}, &stdout, &stderr); err == nil {
		t.Fatal("run() succeeded with missing config, want error")
	}
}
