package resolver

import (
    "bufio"
    "context"
    "crypto/hmac"
    "crypto/rand"
    "crypto/sha256"
    "encoding/hex"
    "errors"
    "io"
    "net"
    "net/netip"
    "strconv"
    "strings"
    "sync"
    "time"
)

// Onion Privacy transport foundation. This is NOT a system VPN or a route
// enforcement mechanism. Only a platform adapter that has verified its own
// signed Tor process, authenticated control connection, live VPN route and
// fail-closed traffic policy may construct a session. No production caller
// exists until those platform requirements are implemented and tested.
var errOnionUnavailable=errors.New("onion privacy unavailable")
const onionHandshakeTimeout=8*time.Second
const onionControlLimit=4096

type onionEvidence struct{
    ownVerifiedRuntime, vpnRoute, trafficLocked, bootstrapComplete, circuitReady bool
}
func(e onionEvidence) ready()bool{
    return e.ownVerifiedRuntime&&e.vpnRoute&&e.trafficLocked&&e.bootstrapComplete&&e.circuitReady
}
func onionLoopback(address string)bool{
    a,err:=netip.ParseAddrPort(address)
    return err==nil && a.Addr()==netip.MustParseAddr("127.0.0.1") && a.Port()!=0
}
func onionWrite(w io.Writer,p []byte)error{
    for len(p)>0{
        n,err:=w.Write(p)
        if n<0||n>len(p)||n==0&&err==nil{return io.ErrShortWrite}
        p=p[n:]
        if err!=nil{return err}
    }
    return nil
}
func onionRead(r io.Reader,n int)([]byte,error){
    if n<0||n>onionControlLimit{return nil,errOnionUnavailable}
    b:=make([]byte,n)
    _,err:=io.ReadFull(r,b)
    return b,err
}

// Domain names are sent as SOCKS ATYP=DOMAIN, never resolved locally.
// Onion v3 service names are accepted by CONNECT, not sent to an ordinary DNS
// resolver. IP literals are encoded without a lookup. Reject local destinations.
func onionTarget(target string)([]byte,error){
    host,port,err:=net.SplitHostPort(target)
    if err!=nil{return nil,errOnionUnavailable}
    p,err:=strconv.ParseUint(port,10,16)
    if err!=nil||p==0{return nil,errOnionUnavailable}
    host=strings.ToLower(strings.TrimSuffix(host,"."))
    var req []byte
    if ip,err:=netip.ParseAddr(host);err==nil{
        ip=ip.Unmap()
        if !ip.IsGlobalUnicast()||ip.IsPrivate()||ip.IsLoopback()||ip.IsLinkLocalUnicast(){return nil,errOnionUnavailable}
        if ip.Is4(){v:=ip.As4();req=append([]byte{5,1,0,1},v[:]...)}else{v:=ip.As16();req=append([]byte{5,1,0,4},v[:]...)}
    }else{
        if !validDomain(host)||!strings.Contains(host,".")||strings.HasSuffix(host,".local")||
            strings.HasSuffix(host,".localhost")||strings.HasSuffix(host,".internal"){return nil,errOnionUnavailable}
        if strings.HasSuffix(host,".onion"){
            parts:=strings.Split(host,".")
            id:=parts[len(parts)-2]
            if len(id)!=56{return nil,errOnionUnavailable}
            for _,ch:=range id{if !(ch>='a'&&ch<='z'||ch>='2'&&ch<='7'){return nil,errOnionUnavailable}}
            // Tor validates the v3 address checksum and public key itself.
        }
        req=append([]byte{5,1,0,3,byte(len(host))},[]byte(host)...)
    }
    return append(req,byte(p>>8),byte(p)),nil
}

func onionSocksConnect(c net.Conn,target string,identity [32]byte)error{
    req,err:=onionTarget(target)
    if err!=nil{return err}
    // Tor SocksPort IsolateSOCKSAuth; credentials are per-stream random
    // isolation tokens, not a substitute for verifying process ownership.
    user:=[]byte(hex.EncodeToString(identity[:16]))
    pass:=[]byte(hex.EncodeToString(identity[16:]))
    if err=onionWrite(c,[]byte{5,1,2});err!=nil{return err}
    reply,err:=onionRead(c,2)
    if err!=nil||reply[0]!=5||reply[1]!=2{return errOnionUnavailable}
    auth:=append([]byte{1,byte(len(user))},user...)
    auth=append(auth,byte(len(pass)));auth=append(auth,pass...)
    if err=onionWrite(c,auth);err!=nil{return err}
    reply,err=onionRead(c,2)
    if err!=nil||reply[0]!=1||reply[1]!=0{return errOnionUnavailable}
    if err=onionWrite(c,req);err!=nil{return err}
    reply,err=onionRead(c,4)
    if err!=nil||reply[0]!=5||reply[1]!=0||reply[2]!=0{return errOnionUnavailable}
    n:=0
    switch reply[3]{
    case 1:n=4
    case 4:n=16
    case 3:
        size,err:=onionRead(c,1)
        if err!=nil||size[0]==0{return errOnionUnavailable}
        n=int(size[0])
    default:return errOnionUnavailable
    }
    _,err=onionRead(c,n+2)
    return err
}

// Cancel all pending handshakes and established streams when evidence is
// lost. The adapter must revoke on route, daemon or policy failure BEFORE
// changing routing. No direct dial, system DNS or fallback is available.
type onionSession struct{
    endpoint string
    generation string
    ctx context.Context
    cancel context.CancelFunc
}
func newOnionSession(endpoint string,e onionEvidence)(*onionSession,error){
    if !onionLoopback(endpoint)||!e.ready(){return nil,errOnionUnavailable}
    var generation [16]byte
    if _,err:=rand.Read(generation[:]);err!=nil{return nil,err}
    ctx,cancel:=context.WithCancel(context.Background())
    return &onionSession{endpoint:endpoint,generation:hex.EncodeToString(generation[:]),ctx:ctx,cancel:cancel},nil
}
func(s *onionSession) revoke(){if s!=nil{s.cancel()}}
type onionConn struct{
    net.Conn
    stop func()bool
    once sync.Once
}
func(c *onionConn) Close()error{
    c.once.Do(func(){c.stop()})
    return c.Conn.Close()
}
func(s *onionSession) dial(ctx context.Context,network,target string)(net.Conn,error){
    if s==nil||network!="tcp"||s.ctx.Err()!=nil{return nil,errOnionUnavailable}
    if _,err:=onionTarget(target);err!=nil{return nil,err}
    handshake,cancel:=context.WithTimeout(ctx,onionHandshakeTimeout)
    defer cancel()
    stopGate:=context.AfterFunc(s.ctx,cancel)
    defer stopGate()
    c,err:=(&net.Dialer{}).DialContext(handshake,"tcp",s.endpoint)
    if err!=nil{return nil,errOnionUnavailable}
    keep:=false
    defer func(){if !keep{c.Close()}}()
    stopHandshake:=context.AfterFunc(handshake,func(){c.Close()})
    defer stopHandshake()
    deadline,_:=handshake.Deadline()
    if c.SetDeadline(deadline)!=nil{return nil,errOnionUnavailable}
    var token [32]byte
    if _,err=rand.Read(token[:]);err!=nil{return nil,errOnionUnavailable}
    if err=onionSocksConnect(c,target,token);err!=nil{return nil,errOnionUnavailable}
    if !stopHandshake()||handshake.Err()!=nil||s.ctx.Err()!=nil{return nil,errOnionUnavailable}
    if c.SetDeadline(time.Time{})!=nil{return nil,errOnionUnavailable}
    stop:=context.AfterFunc(s.ctx,func(){c.Close()})
    if s.ctx.Err()!=nil{stop();return nil,errOnionUnavailable}
    keep=true
    return &onionConn{Conn:c,stop:stop},nil
}

// Tor SAFECOOKIE authentication on the private daemon control socket. The
// platform adapter must obtain cookie bytes from its protected owned runtime
// directory, not an arbitrary advertised path. No password/cookie logging.
func onionMAC(key string,cookie,client,server []byte)[]byte{
    m:=hmac.New(sha256.New,[]byte(key))
    m.Write(cookie);m.Write(client);m.Write(server)
    return m.Sum(nil)
}
const onionServerKey="Tor safe cookie authentication server-to-controller hash"
const onionClientKey="Tor safe cookie authentication controller-to-server hash"
func onionLine(r *bufio.Reader)(string,error){
    p,err:=r.ReadSlice('\n')
    if err!=nil||len(p)<2||len(p)>onionControlLimit||p[len(p)-2]!='\r'{return "",errOnionUnavailable}
    return string(p[:len(p)-2]),nil
}
func onionControlCommand(c net.Conn,r *bufio.Reader,command string)(string,error){
    if strings.ContainsAny(command,"\r\n"){return "",errOnionUnavailable}
    if err:=onionWrite(c,[]byte(command+"\r\n"));err!=nil{return "",err}
    return onionLine(r)
}
func onionControlReady(ctx context.Context,c net.Conn,cookie []byte)(bool,error){
    ready,_,err:=onionControlStatus(ctx,c,cookie,false)
    return ready,err
}
func onionControlStatus(ctx context.Context,c net.Conn,cookie []byte,wantListener bool)(bool,string,error){
    if len(cookie)!=32{return false,"",errOnionUnavailable}
    deadline:=time.Now().Add(onionHandshakeTimeout)
    if d,ok:=ctx.Deadline();ok&&d.Before(deadline){deadline=d}
    if c.SetDeadline(deadline)!=nil{return false,"",errOnionUnavailable}
    stop:=context.AfterFunc(ctx,func(){c.Close()})
    defer stop()
    r:=bufio.NewReaderSize(c,onionControlLimit)
    nonce:=make([]byte,32)
    if _,err:=rand.Read(nonce);err!=nil{return false,"",err}
    line,err:=onionControlCommand(c,r,"AUTHCHALLENGE SAFECOOKIE "+hex.EncodeToString(nonce))
    fields:=strings.Fields(line)
    if err!=nil||len(fields)!=4||fields[0]!="250"||fields[1]!="AUTHCHALLENGE"||
        !strings.HasPrefix(fields[2],"SERVERHASH=")||!strings.HasPrefix(fields[3],"SERVERNONCE="){return false,"",errOnionUnavailable}
    hash,e1:=hex.DecodeString(strings.TrimPrefix(fields[2],"SERVERHASH="))
    server,e2:=hex.DecodeString(strings.TrimPrefix(fields[3],"SERVERNONCE="))
    if e1!=nil||e2!=nil||len(hash)!=32||len(server)!=32||
        !hmac.Equal(hash,onionMAC(onionServerKey,cookie,nonce,server)){return false,"",errOnionUnavailable}
    line,err=onionControlCommand(c,r,"AUTHENTICATE "+hex.EncodeToString(onionMAC(onionClientKey,cookie,nonce,server)))
    if err!=nil||line!="250 OK"{return false,"",errOnionUnavailable}
    // Authenticate first, then require both real bootstrap completion and a
    // circuit. Control protocol status is necessary but NOT sufficient for a
    // device-wide route or leak-protection claim.
    query:=func(key string)(string,error){
        line,err:=onionControlCommand(c,r,"GETINFO "+key)
        prefix:="250-"+key+"="
        if err!=nil||!strings.HasPrefix(line,prefix){return "",errOnionUnavailable}
        tail,err:=onionLine(r)
        if err!=nil||tail!="250 OK"{return "",errOnionUnavailable}
        return strings.TrimPrefix(line,prefix),nil
    }
    phase,err:=query("status/bootstrap-phase")
    if err!=nil{return false,"",err}
    circuit,err:=query("status/circuit-established")
    if err!=nil{return false,"",err}
    if ctx.Err()!=nil{return false,"",errOnionUnavailable}
    progress,tag:=false,false
    for _,f:=range strings.Fields(phase){if f=="PROGRESS=100"{progress=true};if f=="TAG=done"{tag=true}}
    ready:=progress&&tag&&circuit=="1"
    if !ready||!wantListener{return ready,"",nil}
    listeners,err:=query("net/listeners/socks")
    if err!=nil{return false,"",err}
    // Exactly one quoted IPv4 loopback listener. Never connect to an
    // advertised non-local endpoint or pick one from an ambiguous list.
    if len(listeners)<3||listeners[0]!='"'||listeners[len(listeners)-1]!='"'{return false,"",errOnionUnavailable}
    endpoint:=listeners[1:len(listeners)-1]
    if !onionLoopback(endpoint){return false,"",errOnionUnavailable}
    return true,endpoint,nil
}

