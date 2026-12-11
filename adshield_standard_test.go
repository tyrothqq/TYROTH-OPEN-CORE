package resolver

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/miekg/dns"
)

func TestStandardAdShieldModePreservesAllowlist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "domains.txt")
	if err := os.WriteFile(path, []byte("ads.example\ntracker.example\nmalware.example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for mode := uint64(0); mode <= 31; mode++ {
		reads := 0
		s := newEngine(func(_ context.Context, q *dns.Msg) (*dns.Msg, error) {
			return new(dns.Msg).SetReply(q), nil
		})
		err := s.configureAdShield(mode, path, func() []string {
			reads++
			return []string{" Permitted.Ads.Example "}
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"ads.example", "x.tracker.example", "malware.example", "permitted.ads.example", "login.example"} {
			want := dns.RcodeSuccess
			if mode&2 != 0 && (name == "ads.example" || name == "x.tracker.example" || name == "malware.example") {
				want = dns.RcodeNameError
			}
			if got := s.resolve(new(dns.Msg).SetQuestion(name+".", dns.TypeA)).Rcode; got != want {
				t.Fatalf("mode %d, %s: got %d, want %d", mode, name, got, want)
			}
		}
		if mode&2 == 0 && (reads != 0 || s.blocked.Load() != 0) || mode&2 != 0 && (reads != 1 || s.blocked.Load() != 3) {
			t.Fatalf("mode %d: read or count changed", mode)
		}
	}
}

func TestStandardAdShieldShippedListCompatibility(t *testing.T) {
	list, err := readRules("lists/block-domains.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, domain := range []string{"www.google.com", "recaptcha.google.com", "www.gstatic.com",
		"challenges.cloudflare.com", "www.recaptcha.net", "discord.com", "cdn.discordapp.com",
		"roblox.com", "www.roblox.com", "www.microsoftonline.com", "login.microsoftonline.com"} {
		if list.includes(domain) {
			t.Errorf("shipped list blocks %s", domain)
		}
	}
}

func TestStandardAdShieldAliasGraph(t *testing.T) {
	for _, tc := range []struct {
		n, record string
		block     bool
	}{
		{"www.example.", "www.example. 60 IN CNAME ads.vendor.test.", true},
		{"www.example.", "www.example. 60 IN HTTPS 1 ads.vendor.test.", true},
		{"www.example.", "www.example. 60 IN SVCB 0 ads.vendor.test.", true},
		{"ads.example.", "example. 60 IN DNAME vendor.test.", true},
		{"www.example.", "unrelated.example. 60 IN CNAME ads.vendor.test.", false},
		{"www.example.", "www.example. 60 IN CNAME www.example.", false},
		{"www.example.", "www.example. 60 IN HTTPS 1 .", false},
	} {
		s := newEngine(func(_ context.Context, q *dns.Msg) (*dns.Msg, error) {
			rr, err := dns.NewRR(tc.record)
			r := new(dns.Msg).SetReply(q)
			r.Answer = []dns.RR{rr}
			return r, err
		})
		s.block = rules{"ads.vendor.test": {}}
		query := new(dns.Msg).SetQuestion(tc.n, dns.TypeA)
		result := s.resolve(query)
		if tc.block {
			if result.Rcode != dns.RcodeNameError || s.blocked.Load() != 1 || len(s.cache) != 0 {
				t.Fatalf("reachable blocked target leaked: %s", tc.record)
			}
		} else if result.Rcode != dns.RcodeSuccess || s.blocked.Load() != 0 {
			t.Fatalf("unrelated or self-reference blocked: %s", tc.record)
		}
	}
}

func TestRetiredAdShieldDiagnosticsStayLocal(t *testing.T) {
	s := newEngine(func(context.Context, *dns.Msg) (*dns.Msg, error) {
		t.Fatal("retired diagnostic was sent upstream")
		return nil, nil
	})
	for _, name := range []string{"tyroth-ai-check.test.", "nonce.v3.tyroth-ai-check.test."} {
		if s.resolve(new(dns.Msg).SetQuestion(name, dns.TypeA)).Rcode != dns.RcodeNameError || s.blocked.Load() != 0 {
			t.Fatal("retired diagnostic was not ignored")
		}
	}
}
