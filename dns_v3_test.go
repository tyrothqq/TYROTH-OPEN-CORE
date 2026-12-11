package resolver

import (
    "context"
    "fmt"
    "sync"
    "sync/atomic"
    "testing"
    "time"
    "github.com/miekg/dns"
)

func cacheV3Fixture(q *dns.Msg)*dns.Msg {
    r:=new(dns.Msg).SetReply(q)
    rr,err:=dns.NewRR(q.Question[0].Name+" 60 IN A 192.0.2.10")
    if err!=nil{panic(err)}
    r.Answer=[]dns.RR{rr}
    return r
}
func TestV3HotCacheAndTTL(t *testing.T) {
    s:=newEngine(nil)
    keys:=make([]dns.Question,maxCacheEntries+1)
    for i:=range keys{keys[i]=new(dns.Msg).SetQuestion(fmt.Sprintf("host%d.test.",i),dns.TypeA).Question[0]}
    for _,k:=range keys[:maxCacheEntries]{
        s.rememberReply(k,cacheV3Fixture(new(dns.Msg).SetQuestion(k.Name,k.Qtype)),60,nil)
    }
    if r:=s.cachedReply(keys[0],42);r==nil || r.Id!=42{t.Fatal("hot entry unavailable")}
    s.rememberReply(keys[maxCacheEntries],cacheV3Fixture(new(dns.Msg).SetQuestion(keys[maxCacheEntries].Name,dns.TypeA)),60,nil)
    if len(s.cache)!=maxCacheEntries || s.cachedReply(keys[0],1)==nil || s.cachedReply(keys[1],1)!=nil{
        t.Fatal("LRU did not preserve hot key")
    }
    expired:=s.cache[keys[0]];expired.saved=time.Now().Add(-61*time.Second);s.cache[keys[0]]=expired
    if s.cachedReply(keys[0],1)!=nil{t.Fatal("expired answer returned")}
    if _,ok:=s.cache[keys[0]];ok{t.Fatal("expired answer retained")}
}

func TestV3CoalescesParallelPositiveDNS(t *testing.T) {
    var calls atomic.Int32
    entered:=make(chan struct{})
    release:=make(chan struct{})
    s:=newEngine(func(ctx context.Context,q *dns.Msg)(*dns.Msg,error){
        if calls.Add(1)==1{close(entered)}
        select{case <-release:return cacheV3Fixture(q),nil;case <-ctx.Done():return nil,ctx.Err()}
    })
    var wg sync.WaitGroup
    run:=func(id uint16){
        defer wg.Done()
        q:=new(dns.Msg).SetQuestion("shared.test.",dns.TypeA);q.Id=id
        r:=s.resolve(q)
        if r.Id!=id || r.Rcode!=dns.RcodeSuccess || len(r.Answer)!=1{t.Errorf("bad reply for %d",id)}
    }
    wg.Add(1);go run(1)
    select{case <-entered:case <-time.After(time.Second):close(release);wg.Wait();t.Fatal("leader not started")}
    for i:=2;i<=12;i++{wg.Add(1);go run(uint16(i))}
    deadline:=time.Now().Add(250*time.Millisecond)
    for len(s.pending)==0 && time.Now().Before(deadline){time.Sleep(time.Millisecond)}
    close(release)
    wg.Wait()
    if calls.Load()!=1{t.Fatalf("duplicate upstream requests: %d",calls.Load())}
    if len(s.flights)!=0 || len(s.pending)!=0 || len(s.limit)!=0{t.Fatal("admission state leaked")}
}
func TestV3FlightCancellationAndNoNegativeCache(t *testing.T){
    s:=newEngine(func(_ context.Context,q *dns.Msg)(*dns.Msg,error){
        return new(dns.Msg).SetRcode(q,dns.RcodeNameError),nil
    })
    q:=new(dns.Msg).SetQuestion("negative.test.",dns.TypeA)
    for i:=0;i<2;i++{if s.resolve(q).Rcode!=dns.RcodeNameError{t.Fatal("negative response changed")}}
    if len(s.cache)!=0 || len(s.flights)!=0{t.Fatal("negative response retained")}
    done,leader:=s.beginFlight(q.Question[0],nil)
    if !leader{t.Fatal("missing leader")}
    ctx,cancel:=context.WithCancel(context.Background());cancel()
    s.waitFlight(ctx,done)
    s.endFlight(q.Question[0],done)
    if len(s.pending)!=0{t.Fatal("cancelled wait leaked")}
}

func TestRouteTransitionCancelsInflightAndClearsCache(t *testing.T) {
	var calls atomic.Int32
	entered := make(chan struct{})
	s := newEngine(func(ctx context.Context, q *dns.Msg) (*dns.Msg, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-ctx.Done()
		}
		return cacheV3Fixture(q), nil
	})
	s.resetRoute()
	q := new(dns.Msg).SetQuestion("transition.test.", dns.TypeA)
	finished := make(chan *dns.Msg, 1)
	go func() { finished <- s.resolve(q) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("initial exchange did not start")
	}
	s.resetRoute()
	select {
	case r := <-finished:
		if r.Rcode != dns.RcodeServerFailure {t.Fatal("old route response was accepted")}
	case <-time.After(time.Second):
		t.Fatal("old route exchange was not cancelled")
	}
	if s.resolve(q).Rcode != dns.RcodeSuccess || calls.Load() != 2 {t.Fatal("old route populated the new cache")}
	if s.resolve(q).Rcode != dns.RcodeSuccess || calls.Load() != 2 {t.Fatal("new route cache did not warm")}
	s.resetRoute()
	if s.resolve(q).Rcode != dns.RcodeSuccess || calls.Load() != 3 {t.Fatal("route reset reused cached answer")}
}

func TestV3CoalescesSlowPositiveDNS(t *testing.T) {
	for _, queryType := range []uint16{dns.TypeA, dns.TypeAAAA} {
		t.Run(dns.TypeToString[queryType], func(t *testing.T) {
			var calls atomic.Int32
			entered := make(chan struct{})
			s := newEngine(func(ctx context.Context, q *dns.Msg) (*dns.Msg, error) {
				if calls.Add(1) == 1 {
					close(entered)
				}
				timer := time.NewTimer(time.Second)
				defer timer.Stop()
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-timer.C:
				}
				r := new(dns.Msg).SetReply(q)
				data := " A 192.0.2.10"
				if queryType == dns.TypeAAAA {
					data = " AAAA 2001:db8::10"
				}
				record, err := dns.NewRR(q.Question[0].Name + " 60 IN" + data)
				r.Answer = []dns.RR{record}
				return r, err
			})
			const requests = 8
			responses := make(chan *dns.Msg, requests)
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			resolve := func(id uint16) {
				q := new(dns.Msg).SetQuestion("slow.test.", queryType)
				q.Id = id
				responses <- s.resolveContext(ctx, q)
			}
			go resolve(1)
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal("upstream did not start")
			}
			for id := uint16(2); id <= requests; id++ {
				go resolve(id)
			}
			seen := make(map[uint16]bool, requests)
			for range requests {
				select {
				case r := <-responses:
					if r.Id < 1 || r.Id > requests || seen[r.Id] || r.Rcode != dns.RcodeSuccess ||
						len(r.Answer) != 1 || r.Answer[0].Header().Rrtype != queryType {
						t.Fatalf("invalid response: %v", r)
					}
					seen[r.Id] = true
				case <-ctx.Done():
					t.Fatal("duplicate callers did not complete")
				}
			}
			resolve(requests + 1)
			if r := <-responses; r.Id != requests+1 || r.Rcode != dns.RcodeSuccess {
				t.Fatalf("invalid warm-cache response: %v", r)
			}
			if calls.Load() != 1 {
				t.Fatalf("upstream exchanges = %d, want 1", calls.Load())
			}
		})
	}
}

func BenchmarkV3CacheHit(b *testing.B) {
    s:=newEngine(nil)
    q:=new(dns.Msg).SetQuestion("hot.test.",dns.TypeA)
    s.rememberReply(q.Question[0],cacheV3Fixture(q),60,nil)
    b.ReportAllocs()
    b.ResetTimer()
    for i:=0;i<b.N;i++{if s.cachedReply(q.Question[0],q.Id)==nil{b.Fatal("cache expired")}}
}
