//go:build !windows

package resolver

import (
	"net"
	"time"
)

func outboundDialer() *net.Dialer { return &net.Dialer{Timeout: 3 * time.Second} }
