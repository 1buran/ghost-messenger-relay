# Relay TODO

Plan and status for a self-hosted libp2p circuit relay v2 with a device peer ID
allowlist for Ghost Messenger.

## Goals

- [x] Standalone Go 1.27 service using libp2p circuit relay v2
  (`libp2p.EnableRelayService`) compatible with the libp2p version used by the
  core (`v0.49.0`).
- [x] Stable relay identity: generate/load an Ed25519 key, print full dial
  multiaddrs with `/p2p/<peer-id>` (and DNS examples) for Settings → Network →
  Relay.
- [x] Peer allowlist, deny by default: allow reservations and relayed
  connections only for explicitly listed peer IDs.
- [x] Resource bounds: max reservations, connections, relayed bytes and
  duration, per-peer/per-IP limits, host resource manager and connection
  manager limits.
- [x] Configuration via INI file with flags/env for the config path and print
  handles: identity, listeners, allowlist, limits, optional TLS/WebSocket
  endpoint.
- [x] Structured logs: startup config and multiaddrs, allowed/denied
  reservations and connections, shutdown; no application payloads or keys.
- [x] Tests: config and allowlist unit tests, identity tests, allow/deny
  reservation and relayed connection tests with libp2p clients, TLS WebSocket
  startup.
- [ ] Integration test with a Ghost core node configured with `Relay`.
- [x] Operator documentation: systemd example, firewall ports, allowlist update
  procedure, TLS/WebSocket on a configurable port for strict outbound networks.

## Resolved questions

- [x] **Core dependency:** the relay stays a plain libp2p circuit relay v2
  server with no dependency on `ghost-messenger`. Account-level allowlisting
  would need a cert-presentation protocol and revocation handling; it is
  deferred in favour of PeerID allowlisting grouped by account labels.
- [x] **Announcement/discovery:** clients paste the relay multiaddr in
  Settings → Relay, so the relay does not announce itself. Discovery remains
  the core's DHT/bootstrap job; revisit only if relay-only discovery is needed.
- [x] **Allowlist format and UX:** `allowlist.ini`, one section per account as
  a human label, one device PeerID per key, optional device name as value;
  read once at startup, restart to apply; malformed or empty file stops
  startup.
- [x] **ACL semantics:** both `AllowReserve` and `AllowConnect` are
  deny-by-default; `AllowConnect` requires both source and destination to be
  allowlisted; no operator/debug exceptions. A connection gater also drops
  non-allowlisted peers after the security handshake.
- [x] **Listen endpoints:** TCP and QUIC defaults; optional TLS/WebSocket
  listener with configured certificate/key and arbitrary port (example uses
  `8443` to coexist with other HTTPS services on `443`); optional `announce`
  addresses; IPv6 can be added in `listen`.
- [x] **Relay limits:** all limits are configurable in `[limits]`. Defaults are
  sized for core file transfers (10 GiB and 24h per direction), with bounded
  reservations, circuits, connections and resource-manager memory.
- [x] **Key storage:** generate Ed25519 on first start with mode `0600`, load
  on subsequent starts, fail on corrupt key or insecure permissions; backup
  documented.
- [x] **Project setup:** module `github.com/1buran/ghost-messenger-relay`,
  `cmd/relay` + `config` + `allowlist` + `server`, `.golangci.yml` adapted from
  the core. CI is not configured yet; build, tests and lint run locally.

## Follow-ups

- [ ] Verify the end-to-end flow with a real Ghost core node using the `Relay`
  setting.
- [ ] Decide whether allowlist SIGHUP reload or an admin interface is worth
  adding later.
- [ ] Revisit discovery/rendezvous only if a network permits relay traffic but
  blocks DHT/bootstrap.
- [ ] Add CI once available; run build, tests and `golangci-lint run --fix`.
