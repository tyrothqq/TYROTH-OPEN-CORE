package resolver

import (
	"github.com/miekg/dns"
	"sync"
)

// Resolver owns its Windows route notification subscription. Close after
// stopping all listeners to release kernel subscriptions and route caches.
type Resolver struct {
	dns.Handler
	closeOnce   sync.Once
	unsubscribe func()
}

func (r *Resolver) Close() { r.closeOnce.Do(r.unsubscribe) }

// NewEncryptedResolver returns a standalone DNS handler for DoH or DoT.
// Its caller owns listeners, network policy, and verification of any list it supplies.
func NewEncryptedResolver(dot, quad9 bool, blockedDomainsFile string, allowDomains []string) (*Resolver, error) {
	s := newEngine(provider(dot, quad9))
	allowDomains = append([]string(nil), allowDomains...)
	if blockedDomainsFile != "" {
		if err := s.configureAdShield(2, blockedDomainsFile, func() []string { return allowDomains }); err != nil {
			return nil, err
		}
	}
	return &Resolver{Handler: s, unsubscribe: watchDNSRoute(s, dot, quad9)}, nil
}
