# AGENTS.md

Instructions for AI agents working in this repository.

## Agent-Specific Instructions

- After changes to logic, public API, or a refactoring, add one note to
  `~/worklogs/ghost-messenger-relay.txt` (the maintainer's local notes, outside
  the repo) describing the final change set and why. Write it once, when the
  task is finished and the user approves the commit; do not log intermediate
  iterations, rework or refactoring. Write new entries at the beginning of the
  file (newest first) using the `@date`, `@title` and `@pt` markers.
- Update `CHANGELOG.md` under `[Unreleased]` only immediately before a commit,
  never during review, testing or intermediate iterations. Describe the final
  state and the net change against the previous commit or release; do not log
  each intermediate fix or rework. Keep the section compact.
- Before implementing a non-trivial design change, show the proposed code
  snippet and wait for explicit approval. Do not change files on a guess, even
  if the work is left uncommitted.
- The git index is the maintainer's review state: never stage, unstage, reset
  the index, or otherwise change what is staged. The maintainer stages files to
  mark them reviewed.
- Review starts when you report a change set as complete and continues until the
  user explicitly approves committing, releasing, or pushing. Do not commit,
  tag, push, update `CHANGELOG.md`, or write the worklog while review is active.

## Language policy

- All project files: code, comments, README, and this file: English only.

## About the project

Ghost Messenger Relay is a self-hosted relay for Ghost Messenger, built on
libp2p:

- the core messenger is the separate Go module
  [ghost-messenger](https://github.com/1buran/ghost-messenger); it is built into
  the Android library and the desktop/web clients and owns the chat protocol.
- this repository is a standalone libp2p circuit relay v2 server with a device
  peer ID allowlist. Clients put its multiaddr in Settings → Network → Relay;
  the core already supports static AutoRelay, the circuit relay transport and
  DCUtR hole punching when that field is set.
- the relay forwards end-to-end encrypted libp2p streams and must never try to
  inspect or log application payloads. An allowlist is expected to keep a
  public relay from being used by arbitrary peers.
- the Android app, the desktop client and the SDK are separate repositories
  (`ghost-messenger-android`, `ghost-messenger-desktop`,
  `ghost-messenger-sdk`); this repository does not carry them.
- implementation plan and open questions live in [todo.md](todo.md). The Go
  module and the first relay service live at the repository root.

## Commands

All Go commands run from the repository root (that is where `go.mod` lives):

```sh
go build ./...
go test ./...
golangci-lint run --fix                     # uses .golangci.yml from the repo root; must report 0 issues before commit
```

`gofmt` and `go vet` are covered by golangci-lint; run them directly only for
spot checks.

CI is not configured yet; run the same build, tests and lint locally.

## Go architecture

Keep the package layout small; update this list as packages appear. Current
packages:

- `cmd/relay` — server entry point, CLI flags, INI config, print handles,
  graceful shutdown.
- `config` — typed INI accessors with defaults; the composition root passes
  plain values into server options.
- `allowlist` — deny-by-default device peer ID allowlist and ACL policy.
- `server` — Ed25519 identity, libp2p host, connection gater, circuit relay v2
  (`libp2p.EnableRelayService`), resource/connection limits and TLS WebSocket
  transport.

Do not add a dependency on the core `ghost-messenger` module unless a concrete
need appears (shared protocol, identity or announcement requirement); decide
that in [todo.md](todo.md) first.

## Design Principles

- KISS: prefer the simplest design that works; avoid frameworks and avoid
  layered folder structures added for their own sake.
- Decoupling: depend on narrow interfaces declared in the consumer package,
  not on concrete types or on one shared fat interface.
- SOLID, Go style:
  - SRP: one package/type = one responsibility.
  - OCP/LSP: extend through interfaces and composition; avoid type switches
    over concrete types.
  - ISP: keep interfaces small and consumer-side.
  - DIP: services must not import infrastructure packages directly; inject
    dependencies via constructors.
- Clean architecture: domain rules stay independent of transport and storage;
  wire all dependencies in the composition root (`main.go`).
- Fail closed: an unknown peer is denied by default; a malformed config or
  unreadable allowlist must stop startup rather than silently allow everyone.

## Coding Style & Naming Conventions

- Go 1.27; format with `gofmt` and pass `golangci-lint` (config in
  `.golangci.yml`) before committing.
- Follow standard Go conventions: exported identifiers use `CamelCase`,
  package/file names use lowercase single words.
- Every exported type and function requires a Godoc comment.
- Error strings are lowercase, have no trailing punctuation, and use "failed"
  phrasing (`"failed to X"` or `"X failed"`). Wrap the cause with `%w`:
  `fmt.Errorf("failed to load X: %w", err)`.
- JSON/other non-Go files follow the repository Prettier config when present.

## Relay Conventions

- The allowlist is deny-by-default: both reservations and relayed connections
  are allowed only for explicitly listed peer IDs; log rejections with the
  peer ID and reason, without payload data.
- Never log message contents, files, raw stream bytes or private keys. The
  relay's logs may contain peer IDs, multiaddrs, traffic counters and errors.
- Bound every resource: reservations, connections, relayed bytes and duration,
  per-peer/per-IP limits and host resource-manager limits. The relay is an
  infrastructure service and must not be exhaustible by one peer.
- Persist the relay identity key so the multiaddr (and `/p2p/<peer-id>` part)
  stays stable across restarts; print the full dial multiaddrs at startup.
- Listen addresses and limits come from configuration, not hard-coded
  constants; support graceful shutdown on SIGINT/SIGTERM.
- Relay traffic is opaque: do not terminate, mutate or inspect Ghost protocols.
  Only circuit relay v2 and the libp2p host protocols belong on this server.

## Changelog & Releases

- `CHANGELOG.md` follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
  and the project follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
- Keep the `[Unreleased]` section at the top. Assemble its entries immediately
  before the commit from the final diff; do not append during review or testing.
  Describe the net change, not every iteration. Categories, in this order:
  `Backward Incompatible Changes`, `Added`, `Changed`, `Deprecated`, `Removed`,
  `Fixed`, `Security`.
- Releases use plain tags `vX.Y.Z`; do not move a published tag.

## Commit & Pull Request Guidelines

- Never commit or push without explicit approval from the user. Prepare the
  changes, show what was done, and wait for the user's go-ahead. Review remains
  active from that report until the explicit approval.
- Before committing Go changes, run `golangci-lint run --fix` from the
  repository root and make sure it reports 0 issues.
- Commit messages follow
  [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/#specification):
  `type: description`, lowercase and imperative (for example
  `feat: add peer allowlist`).
- Keep the commit subject within 50 characters.
- Wrap the commit body at 72 characters: hard-wrap every line at a word
  boundary, so no body line is longer than 72 characters.
- Split a change set into thematic commits by slicing what is already on disk:
  never roll the working tree back, hand-craft intermediate file states or
  rewrite commits to make every commit in the series build on its own.
- A file that carries several themes goes into a single commit; only the final
  state has to pass `go build`, `go test` and the linter.
