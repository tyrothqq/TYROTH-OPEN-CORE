package resolver

import (
	"context"
	"net"
	"net/netip"
	"sync"

	"golang.zx2c4.com/wireguard/tun"
)

// OnionPlatform is supplied by the trusted host after authenticating its
// local runtime inventory. Cancel the route context on a route generation change.
type OnionPlatform struct {
	RuntimeDirectory, Executable, WorkDirectory        string
	FileHashes                                         map[string]string
	DialVPN                                            func(context.Context, netip.AddrPort) (net.Conn, error)
	RouteLocked, RuntimeProtected, CaptureAcknowledged func() bool
}

type ownedCapture struct {
	tun.Device
	once sync.Once
	err  error
}

func (c *ownedCapture) Close() error {
	c.once.Do(func() { c.err = c.Device.Close() })
	return c.err
}

// RunOnion consumes the capture device on entry. The host owns OS routing
// and the fail-closed firewall for the entire operation, including shutdown.
func RunOnion(ctx context.Context, capture tun.Device, host OnionPlatform) error {
	if capture == nil {
		return errOnionUnavailable
	}
	device := &ownedCapture{Device: capture}
	defer device.Close()
	if ctx == nil || ctx.Err() != nil || host.CaptureAcknowledged == nil ||
		host.RuntimeProtected == nil || !host.RuntimeProtected() {
		return errOnionUnavailable
	}
	lease := onionRouteLease{ctx: ctx, valid: host.RouteLocked, dial: host.DialVPN}
	spec := onionRuntimeSpec{root: host.RuntimeDirectory, executable: host.Executable,
		workRoot: host.WorkDirectory, files: host.FileHashes, protected: host.RuntimeProtected,
		recoveryAcknowledged: host.CaptureAcknowledged}
	runtime, err := startOnionRuntime(lease, spec)
	if err != nil {
		return err
	}
	defer func() { runtime.stop(); <-runtime.done }()
	ingress, err := newOnionIngress(device, runtime.activeSession)
	if err != nil {
		return err
	}
	ingress.start()
	defer ingress.close()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-ingress.bridge.ctx.Done():
		return errOnionUnavailable
	case <-runtime.done:
		return errOnionUnavailable
	}
}
