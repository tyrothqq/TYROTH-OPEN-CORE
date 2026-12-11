package resolver
import("context";"net";"sync";"github.com/miekg/dns";"golang.zx2c4.com/wireguard/tun")
type onionIngress struct{
    bridge *onionPacketBridge
    names *onionNames
    resolver *engine
    stopOnce sync.Once
}
func newOnionIngress(dev tun.Device,current func()*onionSession)(*onionIngress,error){
    if dev==nil||current==nil{return nil,errOnionUnavailable}
    names:=newOnionNames()
    resolver:=newEngine(func(ctx context.Context,q *dns.Msg)(*dns.Msg,error){
        if current()==nil{return nil,errOnionUnavailable}
        return names.resolve(ctx,q)
    })
    gateway,err:=newOnionGateway(resolver)
    if err!=nil{names.close();return nil,err}
    captured:=attachOnionDNS(&onionSerializedTun{Device:dev},gateway)
    bridge,err:=newOnionPacketBridge(captured,func(ctx context.Context,network,address string)(net.Conn,error){
        return names.dial(ctx,current(),network,address)
    })
    if err!=nil{captured.Close();names.close();return nil,err}
    return &onionIngress{bridge:bridge,names:names,resolver:resolver},nil
}
func(i *onionIngress)start(){i.bridge.start()}
func(i *onionIngress)close(){i.stopOnce.Do(func(){i.names.close();i.bridge.close()})}
