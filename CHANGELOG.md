# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [v0.1.0] - 2026-12-21

### Added

- Self-hosted libp2p circuit relay v2 service with TCP/QUIC listeners and an
  optional TLS WebSocket endpoint on a configurable port.
- Deny-by-default device peer ID allowlist for reservations and relayed
  connections, with connection gating and structured rejection logs.
- Persistent Ed25519 relay identity with `0600` permissions, startup dial
  multiaddrs and `-print-peer-id` / `-print-addrs` CLI helpers.
- INI configuration with typed accessors and defaults for listeners, identity,
  allowlist path and reservation, circuit, traffic, connection and memory
  limits.
- Example configuration files, operator documentation and local unit and
  libp2p integration tests.

### Changed

- Dependency stack aligned with core v0.43.1, including libp2p v0.55.0.
