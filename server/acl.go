package server

import (
	"log/slog"

	"github.com/libp2p/go-libp2p/core/peer"
	relayv2 "github.com/libp2p/go-libp2p/p2p/protocol/circuitv2/relay"
	"github.com/multiformats/go-multiaddr"

	"github.com/1buran/ghost-messenger-relay/allowlist"
)

var _ relayv2.ACLFilter = (*acl)(nil)

type acl struct {
	allowed *allowlist.Set
	logger  *slog.Logger
}

func newACL(allowed *allowlist.Set, logger *slog.Logger) *acl {
	return &acl{allowed: allowed, logger: logger}
}

func (a *acl) AllowReserve(p peer.ID, addr multiaddr.Multiaddr) bool {
	if !a.allowed.AllowReserve(p, addr) {
		a.logger.Warn("reservation denied",
			"peer", p,
			"remote_addr", addr,
			"reason", "peer is not allowlisted")
		return false
	}
	a.logger.Info("reservation allowed", "peer", p, "remote_addr", addr)
	return true
}

func (a *acl) AllowConnect(src peer.ID, srcAddr multiaddr.Multiaddr, dest peer.ID) bool {
	if !a.allowed.AllowConnect(src, srcAddr, dest) {
		reason := "source peer is not allowlisted"
		if a.allowed.Allowed(src) {
			reason = "destination peer is not allowlisted"
		}
		a.logger.Warn("relay connection denied",
			"source_peer", src,
			"destination_peer", dest,
			"remote_addr", srcAddr,
			"reason", reason)
		return false
	}
	a.logger.Info("relay connection allowed", "source_peer", src, "destination_peer", dest)
	return true
}
