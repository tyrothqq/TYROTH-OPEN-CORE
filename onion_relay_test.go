package resolver

import (
    "context"
    "net"
    "net/netip"
    "sync/atomic"
    "testing"
    "time"
)

func onionRelayFixture(t *testing.T,r *onionRelay,auth bool,request []byte)net.Conn{
    t.Helper()
    c,err:=net.DialTimeout("tcp",r.listener.Addr().String(),time.Second)
    if err!=nil{t.Fatal(err)}
    t.Cleanup(func(){c.Close()})
    c.SetDeadline(time.Now().Add(3*time.Second))
    if onionWrite(c,[]byte{5,1,2})!=nil{t.Fatal("greeting")}
    reply,err:=onionRead(c,2)
    if err!=nil||reply[1]!=2{t.Fatal("method",err)}
    u,p:=r.user,r.pass
    if !auth{p="incorrect"}
    msg:=append([]byte{1,byte(len(u))},[]byte(u)...)
    msg=append(msg,byte(len(p)));msg=append(msg,[]byte(p)...)
    if onionWrite(c,msg)!=nil{t.Fatal("auth write")}
    reply,err=onionRead(c,2)
    if err!=nil||((reply[1]==0)!=auth){t.Fatal("auth status",err)}
    if !auth{return c}
    if onionWrite(c,request)!=nil{t.Fatal("request")}
    return c
}

func TestOnionRelayVPNOnlyAndRevocation(t *testing.T){
    ctx,cancel:=context.WithCancel(context.Background())
    defer cancel()
    var calls atomic.Int32
    peer:=make(chan net.Conn,1)
    r,err:=startOnionRelay(onionRouteLease{ctx:ctx,valid:func()bool{return ctx.Err()==nil},
        dial:func(_ context.Context,a netip.AddrPort)(net.Conn,error){
            if a.String()!="8.8.8.8:443"{return nil,errOnionUnavailable}
            calls.Add(1);a1,a2:=net.Pipe();peer<-a2;return a1,nil
        }})
    if err!=nil{t.Fatal(err)}
    defer r.close()
    onionRelayFixture(t,r,false,nil)
    for _,req:=range [][]byte{
        {5,3,0,1,8,8,8,8,1,187}, // UDP
        {5,1,0,3,3,'a','b','c',1,187}, // DNS
        {5,1,0,1,127,0,0,1,1,187}, // loopback
        {5,1,0,1,192,168,0,1,1,187}, // LAN
        {5,1,0,1,198,18,0,1,1,187}, // synthetic address
    }{
        c:=onionRelayFixture(t,r,true,req)
        reply,err:=onionRead(c,10)
        if err!=nil||reply[1]==0{t.Fatal("forbidden relay accepted",req,err)}
        c.Close()
    }
    if calls.Load()!=0{t.Fatal("forbidden request reached VPN dialer")}
    c:=onionRelayFixture(t,r,true,[]byte{5,1,0,1,8,8,8,8,1,187})
    reply,err:=onionRead(c,10)
    if err!=nil||reply[1]!=0{t.Fatal("approved VPN path rejected",err)}
    p:=<-peer
    defer p.Close()
    p.SetDeadline(time.Now().Add(2*time.Second))
    if onionWrite(c,[]byte("ping"))!=nil{t.Fatal("write")}
    data,err:=onionRead(p,4)
    if err!=nil||string(data)!="ping"{t.Fatal("forward")}
    if onionWrite(p,[]byte("pong"))!=nil{t.Fatal("reply")}
    data,err=onionRead(c,4)
    if err!=nil||string(data)!="pong"{t.Fatal("reverse")}
    cancel()
    select{case <-r.done:case <-time.After(3*time.Second):t.Fatal("relay did not revoke")}
    if _,err=c.Read(make([]byte,1));err==nil{t.Fatal("client survived route loss")}
    if _,err=p.Read(make([]byte,1));err==nil{t.Fatal("upstream survived route loss")}
    if calls.Load()!=1{t.Fatal("unexpected direct route")}
}
func TestOnionRelayCannotStartWithoutRoute(t *testing.T){
    ctx,cancel:=context.WithCancel(context.Background())
    cancel()
    if r,err:=startOnionRelay(onionRouteLease{ctx:ctx,valid:func()bool{return true},dial:func(context.Context,netip.AddrPort)(net.Conn,error){panic("unexpected")}});err==nil{r.close();t.Fatal("canceled route accepted")}
    if r,err:=startOnionRelay(onionRouteLease{});err==nil{r.close();t.Fatal("missing route accepted")}
}
