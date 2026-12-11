// Shared resolver for desktop and a future VpnService adapter.
package resolver

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/miekg/dns"
)

type rules map[string]struct{}

func (s *engine) configureAdShield(mode uint64, path string, allowDomains func() []string) error {
	if mode&2 == 0 {
		s.block, s.allow = nil, nil
		return nil
	}
	block, err := readRules(path)
	if err != nil {
		return err
	}
	allow := make(rules)
	for _, raw := range allowDomains() {
		name := strings.ToLower(strings.TrimSpace(raw))
		if !validDomain(name) {
			return errors.New("invalid domain in allowlist")
		}
		allow[name] = struct{}{}
	}
	s.block, s.allow = block, allow
	return nil
}

func readRules(file string) (rules, error) {
	stream, e := os.Open(file)
	if e != nil {
		return nil, e
	}
	defer stream.Close()
	const maxListBytes = 16 << 20
	// Keep lower-case list keys in a single immutable backing allocation.
	// Avoid retaining both an io.ReadAll buffer and its string copy at startup.
	var data strings.Builder
	if info, err := stream.Stat(); err == nil {
		if info.Size() > maxListBytes { return nil, errors.New("domain list too large") }
		data.Grow(int(info.Size()))
	}
	n, e := io.Copy(&data, io.LimitReader(stream, maxListBytes+1))
	if e != nil { return nil, e }
	if n > maxListBytes { return nil, errors.New("domain list too large") }
	out := rules{}
	for line := range strings.SplitSeq(data.String(), "\n") {
		s := strings.ToLower(strings.TrimSpace(line))
		if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "!") {
			continue
		}
		if !validDomain(s) {
			return nil, errors.New("invalid domain in list")
		}
		out[s] = struct{}{}
	}
	return out, nil
}
func validDomain(s string) bool {
	if len(s) > 253 || s == "" {
		return false
	}
	for part := range strings.SplitSeq(s, ".") {
		if len(part) == 0 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, c := range part {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
func (r rules) includes(s string) bool {
	for {
		if _, ok := r[s]; ok {
			return true
		}
		i := strings.IndexByte(s, '.')
		if i < 0 {
			return false
		}
		s = s[i+1:]
	}
}

type entry struct {
	msg   *dns.Msg
	saved time.Time
	ttl   uint32
	used  uint64
}
type dnsExchange func(context.Context, *dns.Msg) (*dns.Msg, error)

type dnsRoute struct {
	context.Context
	cancel context.CancelFunc
	exchange dnsExchange
}
type engine struct {
	block, allow    rules

	exchange        dnsExchange
	newRouteExchange func() dnsExchange
	limit           chan struct{}
	pending         chan struct{}
	mu              sync.Mutex
	cache           map[dns.Question]entry
	cacheUse        uint64
	flights         map[dns.Question]chan struct{}
	route           atomic.Pointer[dnsRoute]
	challenge       atomic.Pointer[string]
	blocked, failed atomic.Uint64
}

func newEngine(ex dnsExchange) *engine {
	return &engine{exchange: ex, limit: make(chan struct{}, 32), pending: make(chan struct{}, 64), cache: make(map[dns.Question]entry), flights: make(map[dns.Question]chan struct{})}
}

func (s *engine) setRouteExchange(factory func() dnsExchange) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.newRouteExchange = factory
	s.resetRouteLocked()
}

func (s *engine) resetRoute() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetRouteLocked()
}

func (s *engine) resetRouteLocked() {
	ctx, cancel := context.WithCancel(context.Background())
	next := &dnsRoute{Context: ctx, cancel: cancel, exchange: s.exchange}
	if s.newRouteExchange != nil {
		next.exchange = s.newRouteExchange()
	}
	if previous := s.route.Swap(next); previous != nil {
		previous.cancel()
	}
	clear(s.cache)
	clear(s.flights)
}
func upstream(dot bool) func(context.Context, *dns.Msg) (*dns.Msg, error) {
	return provider(dot, false)
}
func provider(dot, quad9 bool) func(context.Context, *dns.Msg) (*dns.Msg, error) {
	return providerWithSessions(dot, quad9, nil)
}

func providerWithSessions(dot, quad9 bool, sessions tls.ClientSessionCache) dnsExchange {
	name, ipv4, ipv6 := "one.one.one.one", "1.1.1.1", "2606:4700:4700::1111"
	if quad9 {
		name, ipv4, ipv6 = "dns.quad9.net", "9.9.9.9", "2620:fe::fe"
	}
	return encrypted(outboundDialer(), dot, &tls.Config{ServerName: name, MinVersion: tls.VersionTLS12, ClientSessionCache: sessions},
		net.JoinHostPort(ipv4, "443"), net.JoinHostPort(ipv6, "443"), net.JoinHostPort(ipv4, "853"), net.JoinHostPort(ipv6, "853"))
}

// Race only TCP connections to the two fixed addresses of the same provider.
// Send the DNS request once, after the selected socket passes TLS validation.
func dialDoH(ctx context.Context, primary, fallback string, dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	if primary == fallback || fallback == "" {
		return dial(ctx, "tcp", primary)
	}
	return raceAddressFamilies(ctx, []string{primary}, []string{fallback}, func(ctx context.Context, address string) (net.Conn, error) {
		return dial(ctx, "tcp", address)
	}, 150*time.Millisecond)
}

func encrypted(dial *net.Dialer, dot bool, tlsConfig *tls.Config, v4http, v6http, v4tls, v6tls string) func(context.Context, *dns.Msg) (*dns.Msg, error) {
	transport := &http.Transport{TLSClientConfig: tlsConfig, TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}, DisableKeepAlives: true, ForceAttemptHTTP2: false, MaxConnsPerHost: 16, IdleConnTimeout: 15 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return dialDoH(ctx, v4http, v6http, dial.DialContext)
		}}
	client := &http.Client{Transport: transport, Timeout: 7 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("DNS redirect rejected") }}
	return func(ctx context.Context, q *dns.Msg) (*dns.Msg, error) {
		if dot {
			c := dns.Client{Net: "tcp-tls", TLSConfig: tlsConfig, Dialer: dial, Timeout: 3 * time.Second}
			r, _, e := c.ExchangeContext(ctx, q, v4tls)
			if e != nil {
				r, _, e = c.ExchangeContext(ctx, q, v6tls)
			}
			return r, e
		}
		b, e := q.Pack()
		if e != nil {
			return nil, e
		}
		req, e := http.NewRequestWithContext(ctx, "POST", "https://"+tlsConfig.ServerName+"/dns-query", bytes.NewReader(b))
		if e != nil {
			return nil, e
		}
		req.Header.Set("Content-Type", "application/dns-message")
		req.Header.Set("Accept", "application/dns-message")
		resp, e := client.Do(req)
		if e != nil {
			return nil, e
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 || !strings.EqualFold(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]), "application/dns-message") {
			return nil, errors.New("invalid DoH response")
		}
		b, e = io.ReadAll(io.LimitReader(resp.Body, 65536))
		if e != nil || len(b) > 65535 {
			return nil, errors.New("invalid DNS length")
		}
		r := new(dns.Msg)
		e = r.Unpack(b)
		return r, e
	}
}
// Record aggregate counts without retaining blocked names.
func (s *engine) blockDomain(name string) bool {
    if len(s.block) == 0 || !s.block.includes(name) || (len(s.allow) != 0 && s.allow.includes(name)) {
        return false
    }
    s.blocked.Add(1)
    return true
}

// DNS cache is transient operational state, not query history. Purge expired
// entries even when the hostname is never requested again.
func (s *engine) pruneCache(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, value := range s.cache {
		if now.Sub(value.saved) >= time.Duration(value.ttl)*time.Second {
			delete(s.cache, key)
		}
	}
}

const maxCacheEntries=512
const maxDNSFlights=32

func (s *engine) cachedReply(key dns.Question,id uint16) *dns.Msg {
    s.mu.Lock()
    v,ok:=s.cache[key]
    if !ok {s.mu.Unlock();return nil}
    elapsed:=time.Since(v.saved)
    if elapsed<0 || elapsed>=time.Duration(v.ttl)*time.Second || v.msg==nil {
        delete(s.cache,key);s.mu.Unlock();return nil
    }
    s.cacheUse++
    v.used=s.cacheUse
    s.cache[key]=v
    s.mu.Unlock()
    age:=uint32(elapsed/time.Second)
    reply:=v.msg.Copy()
    reply.Id=id
    for _,rr:=range reply.Answer {
        if rr.Header().Ttl<age{rr.Header().Ttl=0}else{rr.Header().Ttl-=age}
    }
    return reply
}

// Retain hot entries, remove expired entries first, never enlarge the cache.
// All entries are transient, immutable copies of validated positive responses.
func (s *engine) rememberReply(key dns.Question,r *dns.Msg,ttl uint32, route *dnsRoute) {
    if ttl==0{return}
    now:=time.Now()
    copy:=r.Copy()
    s.mu.Lock()
    defer s.mu.Unlock()
    if s.route.Load() != route {return}
    if _,exists:=s.cache[key];!exists && len(s.cache)>=maxCacheEntries {
        var oldest dns.Question
        var age uint64
        first:=true
        for k,v:=range s.cache{
            if now.Sub(v.saved)>=time.Duration(v.ttl)*time.Second {
                delete(s.cache,k)
                continue
            }
            if first || v.used<age{oldest,age,first=k,v.used,false}
        }
        if len(s.cache)>=maxCacheEntries && !first{delete(s.cache,oldest)}
    }
    s.cacheUse++
    s.cache[key]=entry{msg:copy,saved:now,ttl:ttl,used:s.cacheUse}
}

// Coalesce identical simple queries while a tracked exchange is in progress.
// On a cache miss after completion, one follower can lead the next exchange.
func (s *engine) beginFlight(key dns.Question, route *dnsRoute)(chan struct{},bool) {
    s.mu.Lock()
    defer s.mu.Unlock()
    if s.route.Load() != route {return nil,false}
    if done,ok:=s.flights[key];ok{return done,false}
    if len(s.flights)>=maxDNSFlights{return nil,false}
    done:=make(chan struct{})
    s.flights[key]=done
    return done,true
}
func (s *engine) endFlight(key dns.Question,done chan struct{}) {
    s.mu.Lock()
    defer s.mu.Unlock()
    if s.flights[key] == done {delete(s.flights,key)}
    close(done)
}
func (s *engine) waitFlight(ctx context.Context, done chan struct{}) bool {
	select {
	case s.pending <- struct{}{}:
		defer func() { <-s.pending }()
	default:
		return false
	}
	select {
	case <-done:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

func (s *engine) resolve(q *dns.Msg) *dns.Msg {
	return s.resolveContext(context.Background(), q)
}
func (s *engine) resolveContext(parent context.Context, q *dns.Msg) *dns.Msg {
	fail := func(code int) *dns.Msg { return new(dns.Msg).SetRcode(q, code) }
	if q.Response || q.Opcode != dns.OpcodeQuery || len(q.Question) != 1 || q.Question[0].Qclass != dns.ClassINET {
		return fail(dns.RcodeRefused)
	}
	key := q.Question[0]
	route := s.route.Load()
	exchange := s.exchange
	if route != nil {
		exchange = route.exchange
	}
	routeChanged := func() bool { return s.route.Load() != route }
	if pending := s.challenge.Load(); pending != nil && strings.EqualFold(key.Name, *pending) && key.Qtype == dns.TypeA {
		ctx, cancel := context.WithTimeout(parent, 7*time.Second)
		defer cancel()
		if route != nil {defer context.AfterFunc(route.Context, cancel)()}
		if routeChanged() {return fail(dns.RcodeServerFailure)}
		probe := new(dns.Msg).SetQuestion("example.com.", dns.TypeA)
		answer, err := exchange(ctx, probe)
		if !routeChanged() && err == nil && answer != nil && answer.Response && answer.Id == probe.Id && answer.Rcode == dns.RcodeSuccess && len(answer.Question) == 1 && answer.Question[0] == probe.Question[0] {
			for _, rr := range answer.Answer {
				if _, ok := rr.(*dns.A); ok {
					r := new(dns.Msg).SetReply(q)
					r.Answer = []dns.RR{&dns.A{Hdr: dns.RR_Header{Name: key.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 0}, A: net.IPv4(192, 0, 2, 53)}}
					return r
				}
			}
		}
		return fail(dns.RcodeServerFailure)
	}
	name := strings.ToLower(strings.TrimSuffix(key.Name, "."))
	// Retired client diagnostics stay local and never reach upstream DNS.
	if name == "tyroth-ai-check.test" || strings.HasSuffix(name, ".tyroth-ai-check.test") {
		return fail(dns.RcodeNameError)
	}
	if s.blockDomain(name) {
		return fail(dns.RcodeNameError)
	}
	// Only simple positive queries share cache entries; DNSSEC/EDNS options remain isolated.
	cacheable := len(q.Extra)+len(q.Answer)+len(q.Ns)==0 && !q.Truncated &&
        !q.Authoritative && !q.RecursionAvailable && !q.Zero && q.Rcode==dns.RcodeSuccess &&
        !q.CheckingDisabled && !q.AuthenticatedData && q.RecursionDesired &&
        (key.Qtype == dns.TypeA || key.Qtype == dns.TypeAAAA)
	if cacheable {
		if cached := s.cachedReply(key,q.Id); cached != nil && !routeChanged() { return cached }
	}
	ctx, cancel := context.WithTimeout(parent, 7*time.Second)
	defer cancel()
	if route != nil {defer context.AfterFunc(route.Context, cancel)()}
	for cacheable {
		done, leader := s.beginFlight(key, route)
		if leader {
			defer s.endFlight(key, done)
			break
		}
		if done == nil {
			break
		}
		if !s.waitFlight(ctx, done) || routeChanged() {
			return fail(dns.RcodeServerFailure)
		}
		if cached := s.cachedReply(key, q.Id); cached != nil && !routeChanged() {
			return cached
		}
	}
	if !acquireSlot(ctx,s.limit,s.pending,750*time.Millisecond) {
		return fail(dns.RcodeServerFailure)
	}
	defer func() { <-s.limit }()
	if routeChanged() {
		return fail(dns.RcodeServerFailure)
	}
	// Another request may have filled the bounded cache while we waited.
	if cacheable {
		if cached := s.cachedReply(key,q.Id); cached != nil && !routeChanged() { return cached }
	}
	r, e := exchange(ctx, q)
	if routeChanged() {return fail(dns.RcodeServerFailure)}
	if e != nil || r == nil || !r.Response || r.Opcode != q.Opcode || r.Id != q.Id || len(r.Question) != 1 || r.Question[0] != key {
		if parent.Err() == nil {
			s.failed.Add(1)
		}
		return fail(dns.RcodeServerFailure)
	}
	// Follow reachable CNAME and HTTPS/SVCB targets before caching; unrelated
	// answer records must not cause a false-positive for the requested name.
	if len(s.block)!=0 && !s.allow.includes(name) && r.Rcode==dns.RcodeSuccess {
		blocked,overflow:=s.filterAliases(name,r.Answer)
		if blocked{return fail(dns.RcodeNameError)}
		if overflow{return fail(dns.RcodeServerFailure)}
	}
	if cacheable && r.Rcode == dns.RcodeSuccess && !r.Truncated && len(r.Ns)+len(r.Extra) == 0 && len(r.Answer) > 0 && r.Len() <= 2048 {
		ttl := uint32(120)
		for _, rr := range r.Answer {
			if rr.Header().Ttl < ttl {
				ttl = rr.Header().Ttl
			}
		}
		if ttl == 0 {
			if routeChanged() {return fail(dns.RcodeServerFailure)}
			return r
		}
		s.rememberReply(key,r,ttl,route)
	}
	if routeChanged() {return fail(dns.RcodeServerFailure)}
	return r
}
func (s *engine) ServeDNS(w dns.ResponseWriter, q *dns.Msg) {
	r := s.resolve(q)
	if _, ok := w.RemoteAddr().(*net.UDPAddr); ok {
		size := 512
		if edns := q.IsEdns0(); edns != nil {
			size = min(1232, max(512, int(edns.UDPSize())))
		}
		r.Truncate(size)
	}
	_ = w.WriteMsg(r)
}

func (s *engine) lookup(ctx context.Context, host string) ([]net.IPAddr, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IPAddr{{IP: ip}}, nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	route := s.route.Load()
	replies := make(chan []net.IPAddr, 2)
	for _, kind := range []uint16{dns.TypeA, dns.TypeAAAA} {
		go func(qtype uint16) {
			m := s.resolveContext(ctx, new(dns.Msg).SetQuestion(dns.Fqdn(host), qtype))
			var addresses []net.IPAddr
			if m.Rcode == dns.RcodeSuccess {
				for _, rr := range m.Answer {
					switch v := rr.(type) {
					case *dns.A:
						if qtype == dns.TypeA {
							addresses = append(addresses, net.IPAddr{IP: v.A})
						}
					case *dns.AAAA:
						if qtype == dns.TypeAAAA {
							addresses = append(addresses, net.IPAddr{IP: v.AAAA})
						}
					}
				}
			}
			replies <- addresses
		}(kind)
	}
	var result []net.IPAddr
	var grace <-chan time.Time
	for i := 0; i < 2; i++ {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-grace:
			if s.route.Load() != route {return nil, errors.New("DNS route changed")}
			return result, nil
		case ips := <-replies:
			result = append(result, ips...)
			if i == 0 && len(result) != 0 {
				timer := time.NewTimer(100 * time.Millisecond)
				defer timer.Stop()
				grace = timer.C
			}
		}
	}
	if s.route.Load() != route {return nil, errors.New("DNS route changed")}
	if len(result) == 0 {
		return nil, errors.New("no usable DNS answer")
	}
	return result, nil
}
