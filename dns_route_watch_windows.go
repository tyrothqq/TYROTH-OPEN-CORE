package resolver

import (
	"crypto/tls"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The resolver service owns the callback for its lifetime. Onion has a
// separate route and session lifecycle and never installs this watcher.
func watchDNSRoute(s *engine, dot, quad9 bool) func() {
	api := windows.NewLazySystemDLL("iphlpapi.dll")
	cancel := api.NewProc("CancelMibChangeNotify2")
	if cancel.Find() != nil {
		return func() {}
	}
	changed := windows.NewCallback(func(_, _, _ uintptr) uintptr {
		s.resetRoute()
		return 0
	})
	var subscriptions []windows.Handle
	for _, name := range []string{"NotifyRouteChange2", "NotifyUnicastIpAddressChange"} {
		notify := api.NewProc(name)
		if notify.Find() != nil {
			continue
		}
		var handle windows.Handle
		status, _, _ := notify.Call(windows.AF_UNSPEC, changed, 0, 0, uintptr(unsafe.Pointer(&handle)))
		if status == 0 && handle != 0 {
			subscriptions = append(subscriptions, handle)
		}
	}
	if len(subscriptions) == 2 {
		s.setRouteExchange(func() dnsExchange {
			// Resume TLS per route while each exchange still binds a new socket.
			return providerWithSessions(dot, quad9, tls.NewLRUClientSessionCache(8))
		})
	} else {
		s.resetRoute()
	}
	return func() {
		for _, handle := range subscriptions {
			cancel.Call(uintptr(handle))
		}
		s.setRouteExchange(nil)
	}
}
