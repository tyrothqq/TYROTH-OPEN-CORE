package resolver
import("testing";"gvisor.dev/gvisor/pkg/tcpip";"gvisor.dev/gvisor/pkg/tcpip/stack")
func TestWindowsOnionPacketPolicy(t *testing.T){
    for _,tc:=range []struct{addr [4]byte;port uint16;network string;want bool}{
        {[4]byte{8,8,8,8},443,"tcp",true},
        {[4]byte{198,18,0,1},443,"tcp",true},
        {[4]byte{8,8,8,8},443,"udp",false},
        {[4]byte{8,8,8,8},53,"tcp",false},
        {[4]byte{192,168,0,1},80,"tcp",false},
        {[4]byte{127,0,0,1},443,"tcp",false},
        {[4]byte{192,0,2,53},443,"tcp",false},
    }{
        _,got:=onionPacketDestination(stack.TransportEndpointID{LocalAddress:tcpip.AddrFrom4(tc.addr),LocalPort:tc.port},tc.network)
        if got!=tc.want{t.Fatal("unexpected destination policy",tc)}
    }
}
