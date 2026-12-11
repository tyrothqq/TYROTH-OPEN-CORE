package resolver

import (
	"context"
	"errors"
	"net"
	"time"
)

type familyResult struct {
	conn net.Conn
	err  error
}

func publicAddress(ip net.IP) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	if v := ip.To4(); v != nil {
		return v[0] != 0 && !(v[0] == 100 && v[1] >= 64 && v[1] <= 127) && v[0] < 224
	}
	// Only public IPv6 unicast; exclude transition ranges that embed other destinations.
	return ip[0]&0xe0 == 0x20 && !(ip[0] == 0x20 && (ip[1] == 2 || ip[1] == 1 && ip[2] == 0 && ip[3] == 0))
}

// Preserve DNS policy and route binding for every candidate. One attempt per
// family at a time avoids waiting on a broken IPv6 route before trying IPv4.
func connectAddresses(ctx context.Context, addresses []net.IPAddr, dial func(context.Context, string) (net.Conn, error), delay time.Duration) (net.Conn, error) {
	var first, second []string
	var firstIsV4 bool
	seen:=make(map[string]struct{})
	const maxFamilyCandidates=16
	for _, addr := range addresses {
		if !publicAddress(addr.IP) {
			continue
		}
		v4 := addr.IP.To4() != nil
		if len(first) == 0 {
			firstIsV4 = v4
		}
		target := net.JoinHostPort(addr.IP.String(), "443")
		if _,exists:=seen[target];exists{continue}
        if v4 == firstIsV4 {
            if len(first)>=maxFamilyCandidates{continue}
            first = append(first, target)
        } else {
            if len(second)>=maxFamilyCandidates{continue}
            second = append(second, target)
        }
        seen[target]=struct{}{}
	}
	if len(first) == 0 {
		return nil, errors.New("no public address")
	}
	return raceAddressFamilies(ctx, first, second, dial, delay)
}

func raceAddressFamilies(ctx context.Context, first, second []string, dial func(context.Context, string) (net.Conn, error), delay time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan familyResult)
	run := func(group []string) {
		var last error
		for _, target := range group {
			if ctx.Err() != nil {
				return
			}
			conn, err := dial(ctx, target)
			if err == nil && conn!=nil {
				select {
				case results <- familyResult{conn: conn}:
				case <-ctx.Done():
					conn.Close()
				}
				return
			}
			if conn!=nil{conn.Close()}
			if err==nil{err=errors.New("empty connection")}
			last = err
		}
		select {
		case results <- familyResult{err: last}:
		case <-ctx.Done():
		}
	}
	go run(first)
	timer := time.NewTimer(delay)
	defer timer.Stop()
	var alarm <-chan time.Time
	if len(second) > 0 {
		alarm = timer.C
	}
	pending := 1
	for pending > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-alarm:
			alarm = nil
			pending++
			go run(second)
		case result := <-results:
			if result.conn != nil {
				return result.conn, nil
			}
			pending--
			if alarm != nil {
				alarm = nil
				pending++
				go run(second)
			}
			if pending == 0 {
				return nil, result.err
			}
		}
	}
	return nil, errors.New("connection unavailable")
}
