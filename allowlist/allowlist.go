// Package allowlist loads and enforces the relay device peer ID allowlist.
package allowlist

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/ini.v1"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/multiformats/go-multiaddr"
)

// Set is an immutable deny-by-default set of device peer IDs.
type Set struct {
	peers map[peer.ID]struct{}
}

// Load reads the allowlist INI file at path. Every key is a device peer ID;
// sections are informational account labels.
func Load(path string) (*Set, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("allowlist path is empty")
	}

	file, err := ini.LoadSources(ini.LoadOptions{}, path)
	if err != nil {
		return nil, fmt.Errorf("failed to load allowlist %q: %w", path, err)
	}

	set := &Set{peers: make(map[peer.ID]struct{})}
	for _, sectionName := range file.SectionStrings() {
		section := file.Section(sectionName)
		keys := section.Keys()
		if sectionName == ini.DefaultSection {
			if len(keys) > 0 {
				return nil, fmt.Errorf("allowlist peer %q is outside an account section", keys[0].Name())
			}
			continue
		}
		for _, key := range keys {
			raw := strings.TrimSpace(key.Name())
			id, err := peer.Decode(raw)
			if err != nil {
				return nil, fmt.Errorf("invalid peer id %q in account %q: %w", raw, sectionName, err)
			}
			if _, ok := set.peers[id]; ok {
				return nil, fmt.Errorf("duplicate peer id %q", raw)
			}
			set.peers[id] = struct{}{}
		}
	}
	if len(set.peers) == 0 {
		return nil, errors.New("allowlist has no devices")
	}
	return set, nil
}

// Allowed reports whether p is explicitly listed in the allowlist.
func (s *Set) Allowed(p peer.ID) bool {
	if s == nil {
		return false
	}
	_, ok := s.peers[p]
	return ok
}

// AllowReserve reports whether p may reserve a relay slot.
func (s *Set) AllowReserve(p peer.ID, _ multiaddr.Multiaddr) bool {
	return s.Allowed(p)
}

// AllowConnect reports whether src may connect through the relay to dest.
func (s *Set) AllowConnect(src peer.ID, _ multiaddr.Multiaddr, dest peer.ID) bool {
	return s.Allowed(src) && s.Allowed(dest)
}

// Len returns the number of allowed device peer IDs.
func (s *Set) Len() int {
	if s == nil {
		return 0
	}
	return len(s.peers)
}
