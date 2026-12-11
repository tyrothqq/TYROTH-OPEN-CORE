//go:build windows

package resolver
import(
    "errors"
    "net"
    "golang.org/x/sys/windows"
    "golang.zx2c4.com/wireguard/tun"
)

// Create only the named ingress device. Do not alter global routing here;
// the WFP transaction must first close ordinary routes. Wintun DLL is the
// official Microsoft-signed distribution and covered by the owner manifest.
// Never start or reuse a foreign interface with the same alias.
const onionAdapterName="TyrothOnion"
func newOnionWindowsTUN()(tun.Device,uint64,error){
    if _,err:=net.InterfaceByName(onionAdapterName);err==nil{return nil,0,errors.New("Onion ingress already exists")}
    guid:=windows.GUID{Data1:0x9217c063,Data2:0xca72,Data3:0x46ef,Data4:[8]byte{0xb4,0x4f,0x38,0xaa,0xe6,0x9d,0x21,0xf1}}
    dev,err:=tun.CreateTUNWithRequestedGUID(onionAdapterName,&guid,1280)
    if err!=nil{return nil,0,err}
    native,ok:=dev.(*tun.NativeTun)
    if !ok||native.LUID()==0{dev.Close();return nil,0,errOnionUnavailable}
    return dev,native.LUID(),nil
}
