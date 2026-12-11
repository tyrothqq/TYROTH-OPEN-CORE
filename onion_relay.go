package resolver

import (
    "context"
    "crypto/rand"
    "crypto/subtle"
    "encoding/hex"
    "io"
    "net"
    "net/netip"
    "sync"
    "time"
)

// The only way a Tor relay socket may leave the local daemon is through an
// adapter-owned VPN dialer. Cancellation is an EVENT from the route owner,
// not merely a UI flag. The kernel/TUN guard must already be installed and
// must remain installed until an explicitly authorized mode transition.
type onionVPNDial func(context.Context, netip.AddrPort)(net.Conn,error)
type onionRouteLease struct{
    ctx context.Context
    valid func()bool
    dial onionVPNDial
}
func(l onionRouteLease)ready()bool{
    return l.ctx!=nil&&l.ctx.Err()==nil&&l.valid!=nil&&l.valid()&&l.dial!=nil
}
func onionRelayAddress(a netip.AddrPort)bool{
    if !a.IsValid()||a.Port()==0{return false}
    ip:=a.Addr().Unmap()
    if ip.Zone()!=""||!ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast(){return false}
    // Reject local, transition, documentation, benchmark, carrier NAT and
    // multicast/experimental addresses. Relay selection needs public IPs.
    for _,p:=range onionReservedRelayRanges{if p.Contains(ip){return false}}
    return true
}
var onionReservedRelayRanges=[]netip.Prefix{
    netip.MustParsePrefix("0.0.0.0/8"),netip.MustParsePrefix("100.64.0.0/10"),
    netip.MustParsePrefix("192.0.0.0/24"),netip.MustParsePrefix("192.0.2.0/24"),
    netip.MustParsePrefix("198.18.0.0/15"),netip.MustParsePrefix("198.51.100.0/24"),
    netip.MustParsePrefix("203.0.113.0/24"),netip.MustParsePrefix("224.0.0.0/3"),
    netip.MustParsePrefix("2001:db8::/32"),netip.MustParsePrefix("2002::/16"),
    netip.MustParsePrefix("64:ff9b::/96"),
}
const onionRelayMax=64

type onionRelay struct{
    listener net.Listener
    ctx context.Context
    cancel context.CancelFunc
    lease onionRouteLease
    user,pass string
    done chan struct{}
    slots chan struct{}
    workers sync.WaitGroup
    closeOnce sync.Once
}
func startOnionRelay(lease onionRouteLease)(*onionRelay,error){
    if !lease.ready(){return nil,errOnionUnavailable}
    var token [32]byte
    if _,err:=rand.Read(token[:]);err!=nil{return nil,err}
    ln,err:=net.Listen("tcp4","127.0.0.1:0")
    if err!=nil{return nil,err}
    ctx,cancel:=context.WithCancel(lease.ctx)
    r:=&onionRelay{listener:ln,ctx:ctx,cancel:cancel,lease:lease,
        user:hex.EncodeToString(token[:16]),pass:hex.EncodeToString(token[16:]),
        done:make(chan struct{}),slots:make(chan struct{},onionRelayMax)}
    go r.run()
    go func(){
        tick:=time.NewTicker(250*time.Millisecond)
        defer tick.Stop()
        defer r.close()
        for{
            select{case <-ctx.Done():return;case <-tick.C:if !lease.ready(){return}}
        }
    }()
    return r,nil
}
func(r *onionRelay)close(){
    r.closeOnce.Do(func(){r.cancel();r.listener.Close()})
}
func(r *onionRelay)run(){
    defer close(r.done)
    defer r.workers.Wait()
    defer r.close()
    for{
        c,err:=r.listener.Accept()
        if err!=nil{return}
        if !r.lease.ready()||r.ctx.Err()!=nil{c.Close();return}
        select{
        case r.slots<-struct{}{}:
            r.workers.Add(1)
            go func(){defer r.workers.Done();defer func(){<-r.slots}();r.serve(c)}()
        default:c.Close()
        }
    }
}
func(r *onionRelay)serve(c net.Conn){
    defer c.Close()
    stop:=context.AfterFunc(r.ctx,func(){c.Close()})
    defer stop()
    _=c.SetDeadline(time.Now().Add(onionHandshakeTimeout))
    head,err:=onionRead(c,2)
    if err!=nil||head[0]!=5||head[1]==0{return}
    methods,err:=onionRead(c,int(head[1]))
    if err!=nil{return}
    supported:=false
    for _,m:=range methods{supported=supported||m==2}
    if !supported{_=onionWrite(c,[]byte{5,255});return}
    if onionWrite(c,[]byte{5,2})!=nil{return}
    h,err:=onionRead(c,2)
    if err!=nil||h[0]!=1||h[1]==0{return}
    u,err:=onionRead(c,int(h[1]));if err!=nil{return}
    size,err:=onionRead(c,1);if err!=nil||size[0]==0{return}
    p,err:=onionRead(c,int(size[0]));if err!=nil{return}
    if subtle.ConstantTimeCompare(u,[]byte(r.user))&subtle.ConstantTimeCompare(p,[]byte(r.pass))!=1{
        _=onionWrite(c,[]byte{1,1});return
    }
    if onionWrite(c,[]byte{1,0})!=nil{return}
    head,err=onionRead(c,4)
    if err!=nil||head[0]!=5||head[2]!=0{return}
    reject:=func(code byte){_=onionWrite(c,[]byte{5,code,0,1,0,0,0,0,0,0})}
    if head[1]!=1{reject(7);return} // no BIND or UDP ASSOCIATE
    n:=0
    switch head[3]{case 1:n=4;case 4:n=16;default:reject(8);return} // no local DNS
    a,err:=onionRead(c,n+2)
    if err!=nil{return}
    ip,ok:=netip.AddrFromSlice(a[:n])
    if !ok{return}
    target:=netip.AddrPortFrom(ip.Unmap(),uint16(a[n])<<8|uint16(a[n+1]))
    if !onionRelayAddress(target)||!r.lease.ready()||r.ctx.Err()!=nil{reject(2);return}
    ctx,cancel:=context.WithTimeout(r.ctx,onionHandshakeTimeout)
    remote,err:=r.lease.dial(ctx,target)
    cancel()
    if err!=nil||remote==nil{if remote!=nil{remote.Close()};reject(1);return}
    defer remote.Close()
    stopRemote:=context.AfterFunc(r.ctx,func(){remote.Close()})
    defer stopRemote()
    if !r.lease.ready()||r.ctx.Err()!=nil{reject(2);return}
    if onionWrite(c,[]byte{5,0,0,1,0,0,0,0,0,0})!=nil{return}
    _=c.SetDeadline(time.Time{})
    // Neither direction receives an alternative dial path.
    done:=make(chan struct{},2)
    copyStream:=func(dst,src net.Conn){
        defer func(){done<-struct{}{}}()
        _,err:=io.CopyBuffer(dst,src,make([]byte,16384))
        if err!=nil{c.Close();remote.Close();return}
        if w,ok:=dst.(interface{CloseWrite()error});ok{_=w.CloseWrite()}else{dst.Close()}
    }
    go copyStream(remote,c);go copyStream(c,remote)
    <-done
    // The other copy may need to complete a half-closed response; cancellation
    // always wakes both. Bound the final drain to the handshake timeout.
    _=c.SetDeadline(time.Now().Add(onionHandshakeTimeout))
    _=remote.SetDeadline(time.Now().Add(onionHandshakeTimeout))
    <-done
}
