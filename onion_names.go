package resolver

import(
    "context"
    "encoding/binary"
    "net"
    "net/netip"
    "strings"
    "sync"
    "github.com/miekg/dns"
)

// Synthetic DNS is a private TUN routing mechanism, not an upstream DNS
// response. Keep one stable IP per name for the whole route lease. Never
// reuse an address: stale app caches must not connect to a different name.
// Exhaustion returns SERVFAIL rather than evicting an active mapping.
const onionNameLimit=16384
var onionFakeRange=netip.MustParsePrefix("198.18.0.0/15")
type onionNames struct{
    mu sync.Mutex
    names map[string]netip.Addr
    reverse map[netip.Addr]string
    closed bool
}
func newOnionNames()*onionNames{return &onionNames{names:make(map[string]netip.Addr),reverse:make(map[netip.Addr]string)}}
func(n *onionNames)close(){
    n.mu.Lock();defer n.mu.Unlock()
    n.closed=true;clear(n.names);clear(n.reverse)
}
func(n *onionNames)address(name string)(netip.Addr,bool){
    n.mu.Lock();defer n.mu.Unlock()
    if n.closed{return netip.Addr{},false}
    if ip,ok:=n.names[name];ok{return ip,true}
    if len(n.names)>=onionNameLimit{return netip.Addr{},false}
    b:=[4]byte{}
    binary.BigEndian.PutUint32(b[:],0xc6120000+uint32(len(n.names)+1))
    ip:=netip.AddrFrom4(b)
    n.names[name]=ip;n.reverse[ip]=name
    return ip,true
}
func(n *onionNames)resolve(_ context.Context,q *dns.Msg)(*dns.Msg,error){
    if q==nil{return nil,errOnionUnavailable}
    if q.Opcode!=dns.OpcodeQuery||len(q.Question)!=1||q.Question[0].Qclass!=dns.ClassINET{return new(dns.Msg).SetRcode(q,dns.RcodeRefused),nil}
    question:=q.Question[0]
    host:=strings.ToLower(strings.TrimSuffix(question.Name,"."))
    if _,err:=onionTarget(net.JoinHostPort(host,"443"));err!=nil{return new(dns.Msg).SetRcode(q,dns.RcodeNameError),nil}
    r:=new(dns.Msg).SetReply(q)
    // No HTTPS/SVCB hints, DNSSEC data, or fake IPv6 answers; TCP only.
    // Clients that insist on UDP or local DNSSEC validation will fail closed.
    if question.Qtype!=dns.TypeA{return r,nil}
    ip,ok:=n.address(host)
    if !ok{return new(dns.Msg).SetRcode(q,dns.RcodeServerFailure),nil}
    r.Answer=[]dns.RR{&dns.A{Hdr:dns.RR_Header{Name:question.Name,Rrtype:dns.TypeA,Class:dns.ClassINET,Ttl:0},A:net.IP(ip.AsSlice())}}
    return r,nil
}
func(n *onionNames)target(address string)(string,error){
    a,err:=netip.ParseAddrPort(address)
    if err!=nil||a.Port()==0||a.Port()==53{return "",errOnionUnavailable}
    ip:=a.Addr().Unmap()
    n.mu.Lock();defer n.mu.Unlock()
    if n.closed{return "",errOnionUnavailable}
    if onionFakeRange.Contains(ip){
        host,ok:=n.reverse[ip]
        if !ok{return "",errOnionUnavailable}
        _,port,_:=net.SplitHostPort(a.String())
        return net.JoinHostPort(host,port),nil
    }
    if !onionRelayAddress(netip.AddrPortFrom(ip,a.Port())){return "",errOnionUnavailable}
    return netip.AddrPortFrom(ip,a.Port()).String(),nil
}
func(n *onionNames)dial(ctx context.Context,s *onionSession,network,address string)(net.Conn,error){
    if s==nil||s.ctx.Err()!=nil||network!="tcp"{return nil,errOnionUnavailable}
    target,err:=n.target(address)
    if err!=nil{return nil,err}
    return s.dial(ctx,"tcp",target)
}
