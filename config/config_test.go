package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/1buran/ghost-messenger-relay/config"
)

func TestLoadAndAccessors(t *testing.T) {
	t.Parallel()

	path := writeConfig(t, `
[server]
identity = keys/relay.key
listen = /ip4/0.0.0.0/tcp/4010, /ip4/0.0.0.0/udp/4010/quic-v1, /ip4/0.0.0.0/tcp/8443/tls/ws
announce = /dns4/relay.example/tcp/4010, /dns4/relay.example/tcp/8443/tls/ws
tls_cert = certs/fullchain.pem
tls_key = certs/privkey.pem

[allowlist]
path = acl/devices.ini

[limits]
max_reservations = 10
max_relayed_bytes = 1024
max_memory_mb = 64
reservation_ttl = 30m
max_relayed_duration = 2h
`)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	dir := filepath.Dir(path)
	paths := []struct {
		name string
		got  string
		want string
	}{
		{name: "identity", got: cfg.Path("server", "identity", "relay.key"), want: filepath.Join(dir, "keys/relay.key")},
		{name: "allowlist", got: cfg.Path("allowlist", "path", "allowlist.ini"), want: filepath.Join(dir, "acl/devices.ini")},
		{name: "tls_cert", got: cfg.Path("server", "tls_cert", ""), want: filepath.Join(dir, "certs/fullchain.pem")},
		{name: "tls_key", got: cfg.Path("server", "tls_key", ""), want: filepath.Join(dir, "certs/privkey.pem")},
		{name: "fallback", got: cfg.Path("server", "missing_fallback", "fallback.key"), want: filepath.Join(dir, "fallback.key")},
		{name: "absolute", got: cfg.Path("server", "missing_absolute", "/abs/key"), want: "/abs/key"},
	}
	for _, check := range paths {
		if check.got != check.want {
			t.Fatalf("%s = %q, want %q", check.name, check.got, check.want)
		}
	}

	if got := cfg.String("server", "identity"); got != "keys/relay.key" {
		t.Fatalf("String() = %q, want %q", got, "keys/relay.key")
	}
	if got := cfg.String("server", "missing", "fallback"); got != "fallback" {
		t.Fatalf("String() fallback = %q, want %q", got, "fallback")
	}

	listen := cfg.Strings("server", "listen", nil)
	if len(listen) != 3 || listen[0] != "/ip4/0.0.0.0/tcp/4010" {
		t.Fatalf("Strings() listen = %v, want 3 addresses", listen)
	}
	if got := cfg.Strings("server", "missing", []string{"a", "b"}); len(got) != 2 || got[0] != "a" {
		t.Fatalf("Strings() fallback = %v, want [a b]", got)
	}
	if got := cfg.Int("limits", "max_reservations", 64); got != 10 {
		t.Fatalf("Int() = %d, want 10", got)
	}
	if got := cfg.Int64("limits", "max_relayed_bytes", 10<<30); got != 1024 {
		t.Fatalf("Int64() = %d, want 1024", got)
	}
	if got := cfg.Int64("limits", "max_memory_mb", 512); got != 64 {
		t.Fatalf("Int64() = %d, want 64", got)
	}
	if got := cfg.Duration("limits", "reservation_ttl", time.Hour); got != 30*time.Minute {
		t.Fatalf("Duration() = %s, want %s", got, 30*time.Minute)
	}
	if got := cfg.Duration("limits", "max_relayed_duration", 24*time.Hour); got != 2*time.Hour {
		t.Fatalf("Duration() = %s, want %s", got, 2*time.Hour)
	}
}

func TestDefaultsAndFallbacks(t *testing.T) {
	t.Parallel()

	path := writeConfig(t, `
[limits]
max_reservations = many
reservation_ttl = soon
`)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load() failed: %v", err)
	}

	if got := cfg.Int("limits", "max_reservations", 64); got != 64 {
		t.Fatalf("Int() invalid fallback = %d, want 64", got)
	}
	if got := cfg.Duration("limits", "reservation_ttl", time.Hour); got != time.Hour {
		t.Fatalf("Duration() invalid fallback = %s, want 1h", got)
	}
	if got := cfg.Strings("server", "listen", []string{"default"}); len(got) != 1 || got[0] != "default" {
		t.Fatalf("Strings() missing fallback = %v, want [default]", got)
	}
}

func TestLoadRejectsMissingFile(t *testing.T) {
	t.Parallel()

	if _, err := config.Load(filepath.Join(t.TempDir(), "missing.ini")); err == nil {
		t.Fatal("Load() succeeded with missing file, want error")
	}
	if _, err := config.Load(""); err == nil {
		t.Fatal("Load() succeeded with empty path, want error")
	}
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "relay.ini")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}
	return path
}
