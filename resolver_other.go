//go:build !windows

package resolver

func watchDNSRoute(s *engine, _, _ bool) func() { return s.resetRoute }
