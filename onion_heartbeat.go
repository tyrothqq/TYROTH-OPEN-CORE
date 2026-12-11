package resolver

import (
	"net/netip"
	"strconv"
	"strings"
)

// One registry value is the complete publication. Never expose a zero or
// partially updated heartbeat to the other service during a normal write.
const onionBeatMaxAge uint64 = 6500

type onionBeat struct {
	pid, phase, tick uint64
	endpoint         string
	generation       string
}

func (b onionBeat) encode() string {
	return "v2|" + strconv.FormatUint(b.pid, 10) + "|" + strconv.FormatUint(b.phase, 10) + "|" + strconv.FormatUint(b.tick, 10) + "|" + b.endpoint + "|" + b.generation
}

func parseOnionBeat(raw string) (onionBeat, bool) {
	if len(raw) > 128 {
		return onionBeat{}, false
	}
	p := strings.Split(raw, "|")
	if len(p) != 6 || p[0] != "v2" {
		return onionBeat{}, false
	}
	pid, e1 := strconv.ParseUint(p[1], 10, 32)
	phase, e2 := strconv.ParseUint(p[2], 10, 8)
	tick, e3 := strconv.ParseUint(p[3], 10, 64)
	if e1 != nil || e2 != nil || e3 != nil || pid == 0 || phase > 4 || tick == 0 {
		return onionBeat{}, false
	}
	if p[4] != "" {
		a, err := netip.ParseAddrPort(p[4])
		if err != nil || a.Addr() != netip.MustParseAddr("127.0.0.1") || a.Port() == 0 || phase != 2 {
			return onionBeat{}, false
		}
	}
	if phase == 2 {
		if !onionGenerationValid(p[5]) {
			return onionBeat{}, false
		}
	} else if p[5] != "" {
		return onionBeat{}, false
	}
	return onionBeat{pid: pid, phase: phase, tick: tick, endpoint: p[4], generation: p[5]}, true
}

func (b onionBeat) fresh(now, servicePID uint64) bool {
	return b.pid != 0 && b.pid == servicePID && b.tick != 0 && now >= b.tick && now-b.tick <= onionBeatMaxAge
}

// Bind Capture and UI readiness to one verified session, even if a daemon
// process or local port is reused. This random identifier is not a secret.
func onionGenerationValid(s string) bool {
	if len(s) != 32 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
