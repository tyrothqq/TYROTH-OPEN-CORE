package resolver

import(
    "bufio"
    "bytes"
    "context"
    "encoding/hex"
    "io"
    "net"
    "strings"
    "testing"
    "time"
)

func onionReadyFixture()onionEvidence{return onionEvidence{true,true,true,true,true}}

func TestOnionRequiresEveryProof(t *testing.T){
    for i:=0;i<5;i++{
        e:=onionReadyFixture()
        switch i{case 0:e.ownVerifiedRuntime=false;case 1:e.vpnRoute=false;case 2:e.trafficLocked=false;case 3:e.bootstrapComplete=false;case 4:e.circuitReady=false}
        if _,err:=newOnionSession("127.0.0.1:19050",e);err==nil{t.Fatal("missing proof",i)}
    }
    for _,addr:=range []string{"localhost:9050","0.0.0.0:9050","8.8.8.8:9050","127.0.0.1:0","[::1]:9050"}{
        if _,err:=newOnionSession(addr,onionReadyFixture());err==nil{t.Fatal("untrusted endpoint",addr)}
    }
    s,err:=newOnionSession("127.0.0.1:19050",onionReadyFixture())
    if err!=nil{t.Fatal(err)}
    defer s.revoke()
    if c,err:=s.dial(context.Background(),"udp","example.test:443");err==nil{c.Close();t.Fatal("UDP fallback")}
    s.revoke()
    if c,err:=s.dial(context.Background(),"tcp","example.test:443");err==nil{c.Close();t.Fatal("revoked session opened")}
}

func TestOnionTargetRemoteDNS(t *testing.T){
    for _,host:=range []string{"unresolvable-example.test",strings.Repeat("a",56)+".onion"}{
        req,err:=onionTarget(host+":443")
        if err!=nil||!bytes.Equal(req[:5],[]byte{5,1,0,3,byte(len(host))})||
            string(req[5:len(req)-2])!=host||!bytes.Equal(req[len(req)-2:],[]byte{1,187}){
            t.Fatal("remote DNS encoding",err)
        }
    }
    for _,target:=range []string{"localhost:443","127.0.0.1:443","192.168.1.1:80","bad..example:443","foo.onion:80","example.test:0","x.local:443"}{
        if _,err:=onionTarget(target);err==nil{t.Fatal("invalid destination",target)}
    }
}

func TestOnionTransportAndRevocation(t *testing.T){
    listener,err:=net.Listen("tcp4","127.0.0.1:0")
    if err!=nil{t.Fatal(err)}
    defer listener.Close()
    accepted:=make(chan []byte,2)
    auths:=make(chan string,2)
    failed:=make(chan error,2)
    done:=make(chan struct{},2)
    go func(){
        for i:=0;i<2;i++{
            c,err:=listener.Accept()
            if err!=nil{failed<-err;return}
            go func(c net.Conn){
                defer c.Close()
                c.SetDeadline(time.Now().Add(5*time.Second))
                fail:=func(){failed<-errOnionUnavailable}
                b,err:=onionRead(c,3)
                if err!=nil||!bytes.Equal(b,[]byte{5,1,2}){fail();return}
                if onionWrite(c,[]byte{5,2})!=nil{fail();return}
                a,err:=onionRead(c,2)
                if err!=nil||a[0]!=1||a[1]!=32{fail();return}
                u,err:=onionRead(c,int(a[1]));if err!=nil{fail();return}
                l,err:=onionRead(c,1);if err!=nil||l[0]!=32{fail();return}
                p,err:=onionRead(c,int(l[0]));if err!=nil{fail();return}
                auths<-string(u)+string(p)
                if onionWrite(c,[]byte{1,0})!=nil{fail();return}
                head,err:=onionRead(c,5)
                if err!=nil||!bytes.Equal(head[:4],[]byte{5,1,0,3}){fail();return}
                body,err:=onionRead(c,int(head[4])+2);if err!=nil{fail();return}
                accepted<-body
                if onionWrite(c,[]byte{5,0,0,1,127,0,0,1,0,0})!=nil{fail();return}
                b,err=onionRead(c,4)
                if err!=nil||onionWrite(c,b)!=nil{fail();return}
                if _,err=c.Read(make([]byte,1));err==nil{fail();return}
                done<-struct{}{}
            }(c)
        }
    }()
    s,err:=newOnionSession(listener.Addr().String(),onionReadyFixture())
    if err!=nil{t.Fatal(err)}
    defer s.revoke()
    ctx,cancel:=context.WithTimeout(context.Background(),4*time.Second)
    defer cancel()
    first,err:=s.dial(ctx,"tcp","does-not-exist.test:443");if err!=nil{t.Fatal(err)}
    defer first.Close()
    second,err:=s.dial(ctx,"tcp","does-not-exist.test:443");if err!=nil{t.Fatal(err)}
    defer second.Close()
    for _,c:=range []net.Conn{first,second}{
        c.SetDeadline(time.Now().Add(3*time.Second))
        if onionWrite(c,[]byte("ping"))!=nil{t.Fatal("write")}
        b,err:=onionRead(c,4)
        if err!=nil||string(b)!="ping"{t.Fatal("stream")}
        select{
        case b:=<-accepted:if string(b[:len(b)-2])!="does-not-exist.test"{t.Fatal("local DNS path")}
        case err:=<-failed:t.Fatal(err)
        case <-ctx.Done():t.Fatal("missing SOCKS target")
        }
    }
    a,b:=<-auths,<-auths
    if a==b{t.Fatal("stream isolation tokens reused")}
    s.revoke()
    for _,c:=range []net.Conn{first,second}{if _,err:=c.Read(make([]byte,1));err==nil{t.Fatal("live stream after revoke")}}
    for i:=0;i<2;i++{select{case <-done:case err:=<-failed:t.Fatal(err);case <-ctx.Done():t.Fatal("upstream stream not closed")}}
}

func TestOnionSocksRejectsFallback(t *testing.T){
    for _,reply:=range [][]byte{{5,0},{5,255},{4,2}}{
        client,server:=net.Pipe()
        client.SetDeadline(time.Now().Add(time.Second))
        go func(){defer server.Close();io.ReadFull(server,make([]byte,3));server.Write(reply)}()
        if onionSocksConnect(client,"example.test:443",[32]byte{})==nil{t.Fatal("unauthenticated fallback")}
        client.Close()
    }
}

func TestOnionAuthenticatedControl(t *testing.T){
    for _,tc:=range []struct{tampered bool;phase string;circuit string;want bool}{
        {false,"NOTICE BOOTSTRAP PROGRESS=100 TAG=done SUMMARY=Done","1",true},
        {false,"NOTICE BOOTSTRAP PROGRESS=80 TAG=loading","1",false},
        {false,"NOTICE BOOTSTRAP PROGRESS=100 TAG=done","0",false},
        {true,"NOTICE BOOTSTRAP PROGRESS=100 TAG=done","1",false},
    }{
        c,s:=net.Pipe()
        cookie:=bytes.Repeat([]byte{7},32)
        go func(){
            defer s.Close()
            s.SetDeadline(time.Now().Add(3*time.Second))
            r:=bufio.NewReader(s)
            line,err:=onionLine(r)
            if err!=nil{return}
            nonce,err:=hex.DecodeString(strings.TrimPrefix(line,"AUTHCHALLENGE SAFECOOKIE "))
            if err!=nil||len(nonce)!=32{return}
            srv:=bytes.Repeat([]byte{9},32)
            hash:=onionMAC(onionServerKey,cookie,nonce,srv)
            if tc.tampered{hash[0]^=1}
            if onionWrite(s,[]byte("250 AUTHCHALLENGE SERVERHASH="+hex.EncodeToString(hash)+" SERVERNONCE="+hex.EncodeToString(srv)+"\r\n"))!=nil{return}
            line,err=onionLine(r)
            if err!=nil||line!="AUTHENTICATE "+hex.EncodeToString(onionMAC(onionClientKey,cookie,nonce,srv)){return}
            if onionWrite(s,[]byte("250 OK\r\n"))!=nil{return}
            for _,v:=range [][2]string{{"status/bootstrap-phase",tc.phase},{"status/circuit-established",tc.circuit}}{
                line,err=onionLine(r);if err!=nil||line!="GETINFO "+v[0]{return}
                if onionWrite(s,[]byte("250-"+v[0]+"="+v[1]+"\r\n250 OK\r\n"))!=nil{return}
            }
        }()
        ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second)
        got,err:=onionControlReady(ctx,c,cookie)
        c.Close();cancel()
        if got!=tc.want||tc.want&&err!=nil||tc.tampered&&err==nil{t.Fatal("control proof",tc,got,err)}
    }
}
