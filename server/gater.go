package server

import (
	"log/slog"

	"github.com/libp2p/go-libp2p/core/connmgr"
	"github.com/libp2p/go-libp2p/core/control"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"

	"github.com/1buran/ghost-messenger-relay/allowlist"
)

var _ connmgr.ConnectionGater = (*gater)(nil)

type gater struct {
	allowed *allowlist.Set
	logger  *slog.Logger
}

func newGater(allowed *allowlist.Set, logger *slog.Logger) *gater {
	return &gater{allowed: allowed, logger: logger}
}

func (g *gater) InterceptPeerDial(p peer.ID) bool {
	return g.allowed.Allowed(p)
}

func (g *gater) InterceptAddrDial(p peer.ID, _ multiaddr.Multiaddr) bool {
	return g.allowed.Allowed(p)
}

func (g *gater) InterceptAccept(_ network.ConnMultiaddrs) bool {
	return true
}

func (g *gater) InterceptSecured(_ network.Direction, p peer.ID, addrs network.ConnMultiaddrs) bool {
	if g.allowed.Allowed(p) {
		return true
	}
	g.logger.Warn("connection denied",
		"peer", p,
		"remote_addr", addrs.RemoteMultiaddr(),
		"reason", "peer is not allowlisted")
	return false
}

func (g *gater) InterceptUpgraded(conn network.Conn) (bool, control.DisconnectReason) {
	return g.allowed.Allowed(conn.RemotePeer()), 0
}
