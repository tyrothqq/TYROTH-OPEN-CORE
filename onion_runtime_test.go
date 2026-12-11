package resolver
import("context";"net";"crypto/sha256";"encoding/hex";"os";"path/filepath";"strings";"testing";"time")
func TestOnionRuntimeInventoryAndConfig(t *testing.T){
    dir,err:=filepath.EvalSymlinks(t.TempDir())
    if err!=nil{t.Fatal(err)}
    root:=filepath.Join(dir,"runtime")
    work:=filepath.Join(dir,"data")
    if os.Mkdir(root,0700)!=nil||os.Mkdir(work,0700)!=nil{t.Fatal("directories")}
    executable:="tor"
    raw:=[]byte("not an executable; inventory fixture")
    if err:=os.WriteFile(filepath.Join(root,executable),raw,0600);err!=nil{t.Fatal(err)}
    asset:=[]byte(strings.Repeat("inventory fixture\n",1<<16))
    if err:=os.WriteFile(filepath.Join(root,"data.bin"),asset,0600);err!=nil{t.Fatal(err)}
    sum:=sha256.Sum256(raw)
    assetSum:=sha256.Sum256(asset)
    spec:=onionRuntimeSpec{root:root,executable:executable,workRoot:work,files:map[string]string{
        executable:hex.EncodeToString(sum[:]),"data.bin":hex.EncodeToString(assetSum[:]),
    },protected:func()bool{return true}}
    if _,err:=verifyOnionRuntime(spec);err!=nil{t.Fatal("valid inventory",err)}
    if err:=os.WriteFile(filepath.Join(root,"unexpected.dll"),raw,0600);err!=nil{t.Fatal(err)}
    if _,err:=verifyOnionRuntime(spec);err==nil{t.Fatal("unlisted runtime file")}
    os.Remove(filepath.Join(root,"unexpected.dll"))
    asset[len(asset)-1]^=1
    if err:=os.WriteFile(filepath.Join(root,"data.bin"),asset,0600);err!=nil{t.Fatal(err)}
    if _,err:=verifyOnionRuntime(spec);err==nil{t.Fatal("same-size change accepted")}
    if _,err:=startOnionRuntime(onionRouteLease{},spec);err==nil{t.Fatal("daemon without route lock")}
    if _,_,err:=onionRuntimeStatus(context.Background(),work);err==nil{t.Fatal("missing control data")}
    ln,err:=net.Listen("tcp4","127.0.0.1:0");if err!=nil{t.Fatal(err)};defer ln.Close()
    cfg:=onionTorConfig(work,&onionRelay{listener:ln,user:"u",pass:"p"})
    for _,v:=range []string{"Socks5Proxy "+ln.Addr().String(),"Socks5ProxyUsername u","Socks5ProxyPassword p","CookieAuthentication 1","SocksPort auto IsolateSOCKSAuth"}{if !strings.Contains(cfg,v){t.Fatal("missing config",v)}}
}

func TestOnionRestartPenaltySurvivesBriefReadiness(t *testing.T) {
    now := time.Now()
    var retry onionRestartPolicy
    if retry.failed(now).Sub(now) != time.Second {
        t.Fatal("incorrect initial backoff")
    }
    retry.observe(now, "first")
    retry.observe(now.Add(29*time.Second), "first")
    retry.observe(now.Add(30*time.Second), "replacement")
    if retry.failed(now.Add(31*time.Second)).Sub(now.Add(31*time.Second)) != 2*time.Second {
        t.Fatal("brief or replaced generation reset the backoff")
    }
    retry.observe(now, "stable")
    retry.observe(now.Add(30*time.Second), "stable")
    if retry.failed(now.Add(31*time.Second)).Sub(now.Add(31*time.Second)) != time.Second {
        t.Fatal("stable session did not reset the backoff")
    }
}

func TestOnionRecoveryRequiresNewSessionAndCaptureAck(t *testing.T){
    now:=time.Now()
    if onionMayResume(now,time.Time{},true)||onionMayResume(now,now,true)||onionMayResume(now.Add(onionRecoveryHold),now,false)||onionMayResume(now.Add(onionRecoveryBudget),now,true){
        t.Fatal("premature or unacknowledged recovery")
    }
    if !onionMayResume(now.Add(onionRecoveryHold),now,true){t.Fatal("acknowledged recovery rejected")}
    a,e:=newOnionSession("127.0.0.1:12345",onionEvidence{true,true,true,true,true});if e!=nil{t.Fatal(e)}
    r:=&onionRuntime{session:a}
    r.revokeSession()
    if r.session!=nil||a.ctx.Err()==nil{t.Fatal("old session was not revoked")}
    b,e:=newOnionSession("127.0.0.1:12345",onionEvidence{true,true,true,true,true});if e!=nil{t.Fatal(e)}
    defer b.revoke()
    if !onionGenerationValid(a.generation)||!onionGenerationValid(b.generation)||a.generation==b.generation{t.Fatal("session generation reused")}
    r.noteStop(onionStopControl);r.noteStop(onionStopProcess)
    if r.stopReason()!="control-verification-failed"{t.Fatal("first failure reason overwritten")}
}
