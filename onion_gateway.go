package resolver

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/miekg/dns"
	"golang.zx2c4.com/wireguard/tun"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

var onionGatewayIP = netip.MustParseAddr("192.0.2.53")

type onionGateway struct {
	stack    tun.Device
	servers  []*dns.Server
	resolver *engine
	cancel   context.CancelFunc
	once     sync.Once
	ioMu     sync.RWMutex
	closing  bool
}

func (g *onionGateway) close() {
	g.once.Do(func() {
		g.cancel()
		g.ioMu.Lock()
		g.closing = true
		g.ioMu.Unlock()
		for _, s := range g.servers {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			_ = s.ShutdownContext(ctx)
			cancel()
		}
		g.stack.Close()
	})
}
func newOnionGateway(resolver *engine) (*onionGateway, error) {
	dev, network, err := netstack.CreateNetTUN([]netip.Addr{onionGatewayIP}, nil, 1420)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	g := &onionGateway{stack: dev, resolver: resolver, cancel: cancel}
	endpoint := netip.AddrPortFrom(onionGatewayIP, 53)
	udp, err := network.ListenUDPAddrPort(endpoint)
	if err != nil {
		g.close()
		return nil, err
	}
	tcp, err := network.ListenTCPAddrPort(endpoint)
	if err != nil {
		udp.Close()
		g.close()
		return nil, err
	}
	// gonet's PacketConn is not a kernel UDP socket. miekg/dns otherwise expects
	// ancillary-data socket options on some systems, so use generic PacketConn.
	for _, srv := range []*dns.Server{{PacketConn: udp, Net: "udp"}, {Listener: tcp, Net: "tcp"}} {
		ready := make(chan struct{})
		done := make(chan error, 1)
		srv.NotifyStartedFunc = func() { close(ready) }
		srv.Handler = dns.HandlerFunc(func(w dns.ResponseWriter, q *dns.Msg) {
			r := resolver.resolveContext(ctx, q)
			if w.RemoteAddr().Network() == "udp" {
				limit := 512
				if ed := q.IsEdns0(); ed != nil {
					limit = min(1232, max(512, int(ed.UDPSize())))
				}
				r.Truncate(limit)
			}
			g.writeReply(w, r)
		})
		go func() { done <- srv.ActivateAndServe() }()
		select {
		case <-ready:
			g.servers = append(g.servers, srv)
		case err = <-done:
			udp.Close()
			tcp.Close()
			g.close()
			return nil, err
		}
	}
	// Expire in-memory DNS entries even without a later query for the name.
	go func(){
		ticker:=time.NewTicker(30*time.Second)
		defer ticker.Stop()
		for{select{case <-ctx.Done():return;case now:=<-ticker.C:resolver.pruneCache(now)}}
	}()
	return g, nil
}
// NetTUN closes its notification channel on Close. Serialize the last device
// writes with shutdown, including responses that finish after DNS cancellation.
func (g *onionGateway) writeReply(w dns.ResponseWriter, reply *dns.Msg) {
	g.ioMu.RLock()
	defer g.ioMu.RUnlock()
	if !g.closing {
		_ = w.WriteMsg(reply)
	}
}

func (g *onionGateway) inject(packet []byte) error {
	g.ioMu.RLock()
	defer g.ioMu.RUnlock()
	if g.closing {
		return net.ErrClosed
	}
	_, err := g.stack.Write([][]byte{packet}, 0)
	return err
}

func addressedToOnionGateway(p []byte) bool {
	return len(p) >= 20 && p[0]>>4 == 4 && p[16] == 192 && p[17] == 0 && p[18] == 2 && p[19] == 53
}

type onionSecureTun struct {
	tun.Device
	g      *onionGateway
	finish sync.Once
}

func attachOnionDNS(dev tun.Device, g *onionGateway) *onionSecureTun {
	t := &onionSecureTun{Device: dev, g: g}
	go func() {
		packet := make([]byte, 65535+16)
		sizes := make([]int, 1)
		forward := true
		for {
			_, err := g.stack.Read([][]byte{packet}, sizes, 16)
			if err != nil {
				return
			}
			// Device.Close can precede stack.Close. Keep draining the stack so a
			// pending DNS writer can leave WriteNotify during the handoff.
			if forward {
				_, err = dev.Write([][]byte{packet[:16+sizes[0]]}, 16)
				forward = err == nil
			}
		}
	}()
	return t
}
func (t *onionSecureTun) Read(bufs [][]byte, sizes []int, off int) (int, error) {
	for {
		n, err := t.Device.Read(bufs, sizes, off)
		if err != nil {
			return n, err
		}
		kept := 0
		for i := 0; i < n; i++ {
			packet := bufs[i][off : off+sizes[i]]
			if addressedToOnionGateway(packet) {
				// The caller reuses its read buffers as soon as Read returns.
				copyOfPacket := append([]byte(nil), packet...)
				if err = t.g.inject(copyOfPacket); err != nil {
					return 0, err
				}
				continue
			}
			if kept != i {
				copy(bufs[kept][off:], packet)
				sizes[kept] = len(packet)
			}
			kept++
		}
		if kept > 0 {
			return kept, nil
		}
	}
}
func (t *onionSecureTun) Close() error {
	var err error
	t.finish.Do(func() { err = t.Device.Close(); t.g.close() })
	return err
}

var errOnionGatewayRoute = errors.New("approved VPN network unavailable")
