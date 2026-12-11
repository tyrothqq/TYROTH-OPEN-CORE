package resolver

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestOnionBeatRoundTripAndExpiry(t *testing.T) {
	for _, b := range []onionBeat{{42, 2, 10000, "127.0.0.1:12345", "0123456789abcdef0123456789abcdef"}, {43, 2, 10000, "", "0123456789abcdef0123456789abcdef"}, {42, 4, 10000, "", ""}, {42, 0, 10000, "", ""}} {
		got, ok := parseOnionBeat(b.encode())
		if !ok || got != b {
			t.Fatalf("round trip failed: %+v", got)
		}
		if !got.fresh(16500, b.pid) || got.fresh(16501, b.pid) || got.fresh(9999, b.pid) || got.fresh(10001, b.pid+1) || got.fresh(10001, 0) {
			t.Fatal("invalid freshness decision")
		}
	}
	for _, s := range []string{"", "v1|0|2|10000|", "v1|1|5|10000|", "v1|1|2|0|", "v1|1|2|10000|8.8.8.8:80", "v1|1|1|10000|127.0.0.1:80", "v1|1|2|10000|127.0.0.1:0", "v1|1|2|10000|127.0.0.1:80|extra", "v2|1|2|10000|", "v2|1|2|10000|127.0.0.1:80|", "v2|1|2|10000|127.0.0.1:80|0123456789abcdef0123456789abcdeg", "v2|1|4|10000||0123456789abcdef0123456789abcdef", "v2|1|2|10000|8.8.8.8:80|0123456789abcdef0123456789abcdef"} {
		if _, ok := parseOnionBeat(s); ok {
			t.Fatalf("accepted malformed publication %q", s)
		}
	}
}

func TestOnionBeatAtomicPublication(t *testing.T) {
	var value atomic.Value
	a := onionBeat{42, 2, 10000, "127.0.0.1:12345", "0123456789abcdef0123456789abcdef"}
	b := onionBeat{42, 4, 10001, "", ""}
	value.Store(a.encode())
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 10000; i++ {
			value.Store(a.encode())
			value.Store(b.encode())
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 10000; i++ {
			got, ok := parseOnionBeat(value.Load().(string))
			if !ok || (got != a && got != b) {
				t.Error("torn publication")
				return
			}
		}
	}()
	wg.Wait()
}
