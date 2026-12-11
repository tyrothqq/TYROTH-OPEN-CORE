package resolver
import("context";"net";"net/netip";"strings";"testing";"github.com/miekg/dns")
func TestOnionSyntheticDNSNoExternalResolution(t *testing.T){
    n:=newOnionNames();defer n.close()
    for _,host:=range []string{"never-resolves.test",strings.Repeat("a",56)+".onion"}{
        r,err:=n.resolve(context.Background(),new(dns.Msg).SetQuestion(host+".",dns.TypeA))
        if err!=nil||len(r.Answer)!=1{t.Fatal("fake address",err)}
        a:=r.Answer[0].(*dns.A)
        if a.Hdr.Ttl!=0{t.Fatal("synthetic TTL")}
        target,err:=n.target(net.JoinHostPort(a.A.String(),"443"))
        if err!=nil||target!=net.JoinHostPort(host,"443"){t.Fatal("wrong domain mapping",target,err)}
        r2,_:=n.resolve(context.Background(),new(dns.Msg).SetQuestion(host+".",dns.TypeA))
        if r2.Answer[0].(*dns.A).A.String()!=a.A.String(){t.Fatal("unstable mapping")}
        for _,qtype:=range []uint16{dns.TypeAAAA,dns.TypeHTTPS,dns.TypeSVCB}{
            x,_:=n.resolve(context.Background(),new(dns.Msg).SetQuestion(host+".",qtype))
            if len(x.Answer)!=0{t.Fatal("unexpected address hint")}
        }
    }
    for _,target:=range []string{"198.19.255.254:443","8.8.8.8:53","[::1]:443","127.0.0.1:443","192.168.0.1:443"}{
        if _,err:=n.target(target);err==nil{t.Fatal("forbidden route",target)}
    }
    if _,err:=n.dial(context.Background(),nil,"udp","8.8.8.8:443");err==nil{t.Fatal("UDP escape")}
    n.close()
    if _,ok:=n.address("new.test");ok{t.Fatal("closed mapping reused")}
    if _,err:=n.target(netip.MustParseAddrPort("8.8.8.8:443").String());err==nil{t.Fatal("closed gateway")}
}
