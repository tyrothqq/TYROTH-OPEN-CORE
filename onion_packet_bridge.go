package resolver

import (
    "context"
    "errors"
    "io"
    "net"
    "net/netip"
    "sync"
    "time"

    "golang.zx2c4.com/wireguard/tun"
    "gvisor.dev/gvisor/pkg/buffer"
    "gvisor.dev/gvisor/pkg/tcpip"
    "gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
    "gvisor.dev/gvisor/pkg/tcpip/header"
    "gvisor.dev/gvisor/pkg/tcpip/link/channel"
    "gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
    "gvisor.dev/gvisor/pkg/tcpip/network/ipv6"
    "gvisor.dev/gvisor/pkg/tcpip/stack"
    "gvisor.dev/gvisor/pkg/tcpip/transport/tcp"
    "gvisor.dev/gvisor/pkg/tcpip/transport/udp"
    "gvisor.dev/gvisor/pkg/waiter"
)

// TCP-only application packet bridge. The supplied dial callback must be
// the authenticated Onion session; no physical or ordinary VPN dial path.
// UDP is not forwarded (DNS is intercepted before this stack).
const onionPacketMTU=1420
const onionPacketTCPMax=128

// DNS gateway and direct stack share the same TUN. Serialize writes, but
// leave Close independent so closing the descriptor can wake blocked IO.
type onionSerializedTun struct {
    tun.Device
    writeMu sync.Mutex
}
func(t *onionSerializedTun) Write(bufs [][]byte,offset int)(int,error){
    t.writeMu.Lock();defer t.writeMu.Unlock()
    return t.Device.Write(bufs,offset)
}

type onionPacketDial func(context.Context,string,string)(net.Conn,error)
type onionPacketBridge struct {
    dev tun.Device
    stack *stack.Stack
    link *channel.Endpoint
    dial onionPacketDial
    ctx context.Context
    cancel context.CancelFunc
    routeMu sync.Mutex
    routeCtx context.Context
    routeCancel context.CancelFunc
    closeOnce sync.Once
    tcpSlots chan struct{}
}

func newOnionPacketBridge(dev tun.Device,dial onionPacketDial)(*onionPacketBridge,error){
    ctx,cancel:=context.WithCancel(context.Background())
    b:=&onionPacketBridge{dev:dev,dial:dial,ctx:ctx,cancel:cancel,
        tcpSlots:make(chan struct{},onionPacketTCPMax)}
    b.routeCtx,b.routeCancel=context.WithCancel(ctx)
    b.stack=stack.New(stack.Options{
        NetworkProtocols:[]stack.NetworkProtocolFactory{ipv4.NewProtocol,ipv6.NewProtocol},
        TransportProtocols:[]stack.TransportProtocolFactory{tcp.NewProtocol,udp.NewProtocol},
    })
    b.link=channel.New(256,onionPacketMTU,"")
    fail:=func(e tcpip.Error)(*onionPacketBridge,error){
        b.cancel();b.stack.Close();b.link.Close()
        return nil,errors.New(e.String())
    }
    if e:=b.stack.CreateNIC(1,b.link);e!=nil{return fail(e)}
    if e:=b.stack.SetPromiscuousMode(1,true);e!=nil{return fail(e)}
    if e:=b.stack.SetSpoofing(1,true);e!=nil{return fail(e)}
    b.stack.SetRouteTable([]tcpip.Route{
        {Destination:header.IPv4EmptySubnet,NIC:1},
        {Destination:header.IPv6EmptySubnet,NIC:1},
    })
    tf:=tcp.NewForwarder(b.stack,32768,onionPacketTCPMax,b.forwardTCP)
    b.stack.SetTransportProtocolHandler(tcp.ProtocolNumber,tf.HandlePacket)
    return b,nil
}

func(b *onionPacketBridge) resetRoute(){
    b.routeMu.Lock()
    defer b.routeMu.Unlock()
    b.routeCancel()
    b.routeCtx,b.routeCancel=context.WithCancel(b.ctx)
}
func(b *onionPacketBridge) flowContext() context.Context{
    b.routeMu.Lock();defer b.routeMu.Unlock()
    return b.routeCtx
}
func(b *onionPacketBridge) start(){
    go b.readPackets()
    go b.writePackets()
}
func(b *onionPacketBridge) close(){
    b.closeOnce.Do(func(){
        b.cancel()
        b.dev.Close()
        b.stack.Close()
        b.link.Close()
    })
}
func(b *onionPacketBridge) readPackets(){
    defer b.close()
    data:=make([]byte,65535+16)
    sizes:=make([]int,1)
    for b.ctx.Err()==nil{
        n,err:=b.dev.Read([][]byte{data},sizes,16)
        if err!=nil{return}
        if n==0{continue}
        if n!=1 || sizes[0]<=0 || sizes[0]>len(data)-16{return}
        raw:=data[16:16+sizes[0]]
        var protocol tcpip.NetworkProtocolNumber
        switch raw[0]>>4{
        case 4:if len(raw)<20{continue};protocol=ipv4.ProtocolNumber
        case 6:if len(raw)<40{continue};protocol=ipv6.ProtocolNumber
        default:continue
        }
        pkt:=stack.NewPacketBuffer(stack.PacketBufferOptions{Payload:buffer.MakeWithData(append([]byte(nil),raw...))})
        b.link.InjectInbound(protocol,pkt)
        pkt.DecRef()
    }
}
func(b *onionPacketBridge) writePackets(){
    defer b.close()
    // One bounded reusable write buffer per pump.
    data:=make([]byte,65535+16)
    for{
        pkt:=b.link.ReadContext(b.ctx)
        if pkt==nil{return}
        view:=pkt.ToView()
        pkt.DecRef()
        if view==nil{continue}
        raw:=view.AsSlice()
        n:=copy(data[16:],raw)
        truncated:=n!=len(raw)
        view.Release()
        if truncated || n==0{continue}
        if _,err:=b.dev.Write([][]byte{data[:16+n]},16);err!=nil{return}
    }
}

func onionPacketDestination(id stack.TransportEndpointID,network string)(string,bool){
    addr,err:=netip.ParseAddr(id.LocalAddress.String())
    if err!=nil{return "",false}
    addr=addr.Unmap()
    // No local multicast, DNS egress or synthetic gateway escape.
    if network!="tcp" || !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() ||
        addr.IsLinkLocalUnicast() || addr==netip.MustParseAddr("192.0.2.53") ||
        addr==netip.MustParseAddr("192.0.2.54") ||
        addr==netip.MustParseAddr("fd42:7479:726f:7468::2") ||
        id.LocalPort==0 || id.LocalPort==53{return "",false}
    return netip.AddrPortFrom(addr,id.LocalPort).String(),true
}
func admitOnionFlow(slots chan struct{})bool{
    select{case slots<-struct{}{}:return true;default:return false}
}

func(b *onionPacketBridge) forwardTCP(r *tcp.ForwarderRequest){
    id:=r.ID()
    target,ok:=onionPacketDestination(id,"tcp")
    if !ok || !admitOnionFlow(b.tcpSlots){r.Complete(true);return}
    defer func(){<-b.tcpSlots}()
    ctx:=b.flowContext()
    remote,err:=b.dial(ctx,"tcp",target)
    if err!=nil{r.Complete(true);return}
    defer remote.Close()
    var wq waiter.Queue
    ep,e:=r.CreateEndpoint(&wq)
    if e!=nil{r.Complete(true);return}
    r.Complete(false)
    local:=gonet.NewTCPConn(&wq,ep)
    defer local.Close()
    stop:=context.AfterFunc(ctx,func(){local.Close();remote.Close()})
    defer stop()
    relayOnionTCP(local,remote)
}


// Neither stream has a direct fallback. Preserve the TLS/application bytes.
// Closing either endpoint wakes the other copy and releases the flow slot.
func relayOnionTCP(local,remote net.Conn){
    done:=make(chan struct{},2)
    deadline:=time.Now().Add(5*time.Minute)
    _=local.SetDeadline(deadline);_=remote.SetDeadline(deadline)
    pump:=func(dst,src net.Conn){
        defer func(){done<-struct{}{}}()
        _,err:=io.CopyBuffer(dst,src,make([]byte,16384))
        if err!=nil{local.Close();remote.Close();return}
        if w,ok:=dst.(interface{CloseWrite()error});ok{_=w.CloseWrite()}else{dst.Close()}
    }
    go pump(remote,local);go pump(local,remote)
    <-done
    _=local.SetDeadline(time.Now().Add(8*time.Second))
    _=remote.SetDeadline(time.Now().Add(8*time.Second))
    <-done
}
