package resolver

import (
	"encoding/binary"
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"net"
	"syscall"
	"time"
)

func outboundDialer() *net.Dialer {
	return &net.Dialer{Timeout: 3 * time.Second, Control: func(network, address string, c syscall.RawConn) error {
		scm, e := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
		if e != nil {
			return e
		}
		defer windows.CloseServiceHandle(scm)
		name, _ := windows.UTF16PtrFromString("WireGuardTunnel$TyrothFRA")
		service, e := windows.OpenService(scm, name, windows.SERVICE_QUERY_STATUS)
		if errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return nil
		}
		if e != nil {
			return e
		}
		defer windows.CloseServiceHandle(service)
		var state windows.SERVICE_STATUS
		if e = windows.QueryServiceStatus(service, &state); e != nil {
			return e
		}
		if svc.State(state.CurrentState) == svc.Stopped {
			return nil
		}
		if svc.State(state.CurrentState) != svc.Running {
			return errors.New("tunnel changing state")
		}
		iface, e := net.InterfaceByName("TyrothFRA")
		if e != nil {
			return e
		}
		level, index := windows.IPPROTO_IPV6, iface.Index
		if network == "tcp4" || network == "udp4" {
			level = windows.IPPROTO_IP
			var data [4]byte
			binary.BigEndian.PutUint32(data[:], uint32(index))
			index = int(binary.LittleEndian.Uint32(data[:]))
		}
		var socketErr error
		if e = c.Control(func(fd uintptr) { socketErr = windows.SetsockoptInt(windows.Handle(fd), level, 31, index) }); e != nil {
			return e
		}
		return socketErr
	}}
}
