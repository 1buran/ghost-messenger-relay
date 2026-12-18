# Ghost Messenger Relay

Self-hosted libp2p circuit relay v2 with a device peer ID allowlist for
[Ghost Messenger](https://github.com/1buran/ghost-messenger).

It provides a reachable relay for peers behind mobile CGNAT, corporate VPNs or
strict firewalls, where direct connections and DCUtR hole punching are
impossible. Relayed connections stay end-to-end encrypted and authenticated by
libp2p between the peers; the relay sees peer IDs, addresses and traffic
volume, but not message content.

Core support for pointing a node at a relay is coming in the next Ghost
Messenger release. A working example relay is already provided by this
repository: the `cmd/relay` server, `relay.ini.example` and
`allowlist.ini.example`. No public relay is run by the project; each operator
runs their own instance.

## How Ghost Messenger uses it

Once the upcoming core release is installed, open Settings → Network and set
`Relay` to one of the dial multiaddrs printed by the relay, for example:

```text
/ip4/203.0.113.10/tcp/4001/p2p/12D3KooW...
/dns4/relay.example/tcp/4001/p2p/12D3KooW...
/dns4/relay.example/tcp/8443/tls/ws/p2p/12D3KooW...
```

When `Relay` is set, the core enables the circuit relay transport, hole
punching, forced private reachability and static AutoRelay: the node reserves a
slot on the relay at startup and advertises `/p2p-circuit` addresses. DCUtR
still tries to upgrade to a direct path when the network allows it, and falls
back to the relay otherwise. The value takes effect after a restart.

Discovery stays with the core (DHT/global room); the relay only accepts
reservations and forwards encrypted connections.

## Quick start

Requirements: Go 1.27.

```sh
go build -o ghost-relay ./cmd/relay
cp relay.ini.example relay.ini
cp allowlist.ini.example allowlist.ini
```

Edit `relay.ini` and `allowlist.ini`, then start the relay:

```sh
./ghost-relay -config relay.ini
```

The startup log prints the peer ID, dial multiaddrs, allowlisted peer count and
active limits. Copy one of the dial multiaddrs into Settings → Network → Relay
in Ghost Messenger.

### CLI flags

```text
-config string     path to the INI configuration file (default relay.ini;
                   GHOST_RELAY_CONFIG overrides the default)
-print-peer-id     load/create the identity, print its peer ID and exit
-print-addrs       print configured dial multiaddrs with /p2p/<peer-id> and exit
```

`-print-peer-id` and `-print-addrs` do not start listeners or occupy ports.

## Configuration

`relay.ini` has three sections. Relative paths are resolved against the config
file directory.

[relay.ini.example](relay.ini.example) contains the full commented example.
Defaults when a key is omitted:

| Section | Key | Default |
| --- | --- | --- |
| `server` | `identity` | `relay.key` |
| `server` | `listen` | `/ip4/0.0.0.0/tcp/4001`, `/ip4/0.0.0.0/udp/4001/quic-v1` |
| `server` | `announce` | empty (listen addresses are used) |
| `allowlist` | `path` | `allowlist.ini` |
| `limits` | `max_reservations` | `64` |
| `limits` | `max_reservations_per_ip` | `16` |
| `limits` | `max_reservations_per_asn` | `32` |
| `limits` | `max_circuits_per_peer` | `16` |
| `limits` | `reservation_ttl` | `1h` |
| `limits` | `max_relayed_bytes` | `10737418240` (10 GiB per direction) |
| `limits` | `max_relayed_duration` | `24h` |
| `limits` | `max_connections` | `128` |
| `limits` | `max_memory_mb` | `512` |

`max_relayed_bytes` and `max_relayed_duration` bound one relayed connection. The
defaults are sized for Ghost Messenger file transfers: the core sends 1 MiB
frames with a 5 minute frame timeout, so the libp2p relay defaults (2 minutes,
128 KiB) are too small. Limits apply per direction.

Unknown keys are ignored, and missing or invalid numeric/duration values fall
back to defaults. Unreadable config files, invalid listen/announce multiaddrs,
missing TLS files for a TLS WebSocket listener, non-positive limits and
malformed allowlists stop startup.

### TLS/WebSocket endpoint

For networks that allow only TLS WebSocket traffic, add a `/tls/ws` listener
and a trusted certificate for the domain:

```ini
[server]
listen = /ip4/0.0.0.0/tcp/4001, /ip4/0.0.0.0/udp/4001/quic-v1, /ip4/0.0.0.0/tcp/8443/tls/ws
tls_cert = /etc/letsencrypt/live/relay.example/fullchain.pem
tls_key = /etc/letsencrypt/live/relay.example/privkey.pem
announce = /dns4/relay.example/tcp/4001, /dns4/relay.example/udp/4001/quic-v1, /dns4/relay.example/tcp/8443/tls/ws
```

The port is arbitrary; the example uses `8443` so it can coexist with another
HTTPS service on `443`. The certificate must be trusted by clients' system
roots (for example Let's Encrypt), and clients dial the domain name:

```text
/dns4/relay.example/tcp/8443/tls/ws/p2p/<peer-id>
```

If strict networks require port `443`, either listen there directly when the
port is free or front the relay with an SNI-aware proxy later.

## Allowlist

`allowlist.ini` is deny-by-default. Each key is a device PeerID; the section
name is only an account label for humans, and the value is an optional device
name:

```ini
[Zp-5cK-GIsg]
12D3KooW... = Pixel
12D3KooW... = Laptop
```

Both reservations and relayed connections are allowed only for listed PeerIDs,
and `AllowConnect` requires both the source and destination peers to be listed.
A connection gater also rejects non-allowlisted peers after the libp2p security
handshake, before streams are opened.

The file is read once at startup; restart the relay after editing it. Rejected
reservations, connections and peers are logged with the peer ID and reason, but
without any application payload.

## Identity

On first start the relay generates an Ed25519 key and writes it with mode
`0600`. Later starts load the same key, so the peer ID and `/p2p/<peer-id>`
suffix stay stable. A corrupt key or insecure file permissions stop startup
instead of silently generating a new identity.

Back up the identity file if clients should keep working without updating their
`Relay` setting.

## Deployment notes

- Open inbound TCP and UDP on the configured listen ports (for example TCP
  `4001`, UDP `4001` for QUIC, and TCP `8443` when using the TLS WebSocket
  endpoint). The relay makes no outbound connections.
- Run the relay under a dedicated user; the only writable path it needs is the
  identity file.
- Example systemd unit:

```ini
[Unit]
Description=Ghost Messenger Relay
After=network-online.target
Wants=network-online.target

[Service]
User=ghost-relay
Group=ghost-relay
ExecStart=/usr/local/bin/ghost-relay -config /etc/ghost-relay/relay.ini
Restart=on-failure
NoNewPrivileges=true
ProtectSystem=strict
ReadWritePaths=/var/lib/ghost-relay

[Install]
WantedBy=multi-user.target
```

## Development

```sh
go build ./...
go test ./...
golangci-lint run --fix
```

`golangci-lint` must report 0 issues before a commit. CI is not configured yet;
run the commands locally. See [todo.md](todo.md) for remaining work and open
questions.
