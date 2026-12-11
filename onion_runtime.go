package resolver

import (
    "context"
    "crypto/sha256"
    "encoding/hex"
    "fmt"
    "io"
    "io/fs"
    "net"
    "os"
    "os/exec"
    "path/filepath"
    "strings"
    "sync"
    "sync/atomic"
    "time"
)

// Runtime inventory originates from a verified release and must be covered
// by the production manifest/APK signature. Hashes generated from arbitrary
// local executables do not constitute trust. The OS adapter is responsible
// for verifying read-only ACLs and guarding every route (including Tor's
// own sockets) before calling the supervisor.
type onionRuntimeSpec struct{
    root, executable, workRoot string
    files map[string]string
    // true only after the OS adapter has verified protected directories
    // and fail-closed OS-level packet enforcement.
    protected func()bool
    // Windows Capture must acknowledge a revoked session before reopening.
    recoveryAcknowledged func()bool
}
func openOnionRegular(path string,maxSize int64)(*os.File,int64,error){
    info,err:=os.Lstat(path)
    if err!=nil||!info.Mode().IsRegular()||info.Size()<0||info.Size()>maxSize{return nil,0,errOnionUnavailable}
    f,err:=os.Open(path)
    if err!=nil{return nil,0,err}
    opened,err:=f.Stat()
    if err!=nil||!opened.Mode().IsRegular()||opened.Size()!=info.Size()||!os.SameFile(info,opened){
        f.Close()
        return nil,0,errOnionUnavailable
    }
    return f,info.Size(),nil
}
func onionRegular(path string,maxSize int64)([]byte,error){
    f,size,err:=openOnionRegular(path,maxSize)
    if err!=nil{return nil,err}
    defer f.Close()
    b,err:=io.ReadAll(io.LimitReader(f,size+1))
    if err!=nil||int64(len(b))!=size{return nil,errOnionUnavailable}
    return b,nil
}
func verifyOnionRuntime(spec onionRuntimeSpec)(string,error){
    if !filepath.IsAbs(spec.root)||!filepath.IsAbs(spec.workRoot)||spec.protected==nil||!spec.protected()||
        len(spec.files)==0||len(spec.files)>2048{return "",errOnionUnavailable}
    for _,p:=range []string{spec.root,spec.workRoot}{
        info,err:=os.Lstat(p)
        if err!=nil||!info.IsDir()||info.Mode()&os.ModeSymlink!=0{return "",errOnionUnavailable}
        resolved,err:=filepath.EvalSymlinks(p)
        if err!=nil||filepath.Clean(resolved)!=filepath.Clean(p){return "",errOnionUnavailable}
    }
    if !filepath.IsLocal(spec.executable)||spec.files[filepath.ToSlash(spec.executable)]==""{return "",errOnionUnavailable}
    seen:=make(map[string]bool)
    var total int64
    hash:=sha256.New()
    buffer:=make([]byte,64<<10)
    err:=filepath.WalkDir(spec.root,func(p string,d fs.DirEntry,walkErr error)error{
        if walkErr!=nil{return walkErr}
        if d.Type()&os.ModeSymlink!=0{return errOnionUnavailable}
        if d.IsDir(){return nil}
        rel,e:=filepath.Rel(spec.root,p)
        if e!=nil{return e}
        rel=filepath.ToSlash(rel)
        digest,ok:=spec.files[rel]
        if !ok||seen[rel]||len(digest)!=64{return errOnionUnavailable}
        f,size,e:=openOnionRegular(p,min(128<<20,(512<<20)-total))
        if e!=nil{return e}
        defer f.Close()
        hash.Reset()
        read,e:=io.CopyBuffer(hash,io.LimitReader(f,size+1),buffer)
        if e!=nil||read!=size||!strings.EqualFold(hex.EncodeToString(hash.Sum(nil)),digest){return errOnionUnavailable}
        total+=read
        seen[rel]=true
        return nil
    })
    if err!=nil||len(seen)!=len(spec.files){return "",errOnionUnavailable}
    return filepath.Join(spec.root,spec.executable),nil
}

type onionRuntime struct{
    ctx context.Context
    cancel context.CancelFunc
    relay *onionRelay
    session *onionSession
    done chan struct{}
    stopped chan struct{}
    stopOnce sync.Once
    reason atomic.Uint32
    recovering atomic.Bool
    mu sync.Mutex
}

// A short-lived circuit does not erase the restart penalty. Reset only
// after a continuous, verified generation has served for 30 seconds.
type onionRestartPolicy struct {
    delay time.Duration
    readySince time.Time
    generation string
}

func (p *onionRestartPolicy) observe(now time.Time, generation string) {
    if generation == "" || generation != p.generation {
        p.readySince = now
        p.generation = generation
        return
    }
    if now.Sub(p.readySince) >= 30*time.Second {
        p.delay = time.Second
    }
}

func (p *onionRestartPolicy) failed(now time.Time) time.Time {
    p.observe(now, "")
    delay := max(time.Second, p.delay)
    p.delay = min(time.Minute, 2*delay)
    return now.Add(delay)
}
const (
    onionStopProcess uint32 = iota + 1
    onionStopRoute
    onionStopRelay
    onionStopBootstrap
    onionStopControl
    onionStopCircuit
    onionStopEndpoint
    onionStopSession
)
func(r *onionRuntime)noteStop(reason uint32){r.reason.CompareAndSwap(0,reason)}
func(r *onionRuntime)stopReason()string{
    switch r.reason.Load(){
    case onionStopProcess:return "runtime-exit"
    case onionStopRoute:return "route-lease-lost"
    case onionStopRelay:return "relay-closed"
    case onionStopBootstrap:return "bootstrap-timeout"
    case onionStopControl:return "control-verification-failed"
    case onionStopCircuit:return "circuit-recovery-timeout"
    case onionStopEndpoint:return "listener-changed"
    case onionStopSession:return "session-create-failed"
    default:return "runtime-stopped"
    }
}
func(r *onionRuntime)revokeSession(){
    r.mu.Lock()
    defer r.mu.Unlock()
    if r.session!=nil{r.session.revoke();r.session=nil}
}
const onionRecoveryBudget=45*time.Second
const onionRecoveryHold=3*time.Second
func onionMayResume(now,paused time.Time,acknowledged bool)bool{
    return !paused.IsZero()&&now.Sub(paused)>=onionRecoveryHold&&now.Sub(paused)<onionRecoveryBudget&&acknowledged
}
func(r *onionRuntime)stop(){
    r.stopOnce.Do(func(){
        r.cancel()
        r.revokeSession()
        r.relay.close()
    })
}
func(r *onionRuntime)activeSession()*onionSession{
    r.mu.Lock();defer r.mu.Unlock()
    if r.ctx.Err()!=nil||r.session==nil||r.session.ctx.Err()!=nil{return nil}
    return r.session
}
// Config is generated, not supplied by the user. No externally reachable
// listeners, arbitrary torrc includes, transports, bridges, relay/exit mode,
// external DNS or unrestricted subprocesses. No credentials in process argv.
func onionTorConfig(dir string,relay *onionRelay)string{
    path:=func(name string)string{return fmt.Sprintf("%q",filepath.ToSlash(filepath.Join(dir,name)))}
    return strings.Join([]string{
        "ClientOnly 1","RunAsDaemon 0","ORPort 0","DirPort 0",
        "SocksPort auto IsolateSOCKSAuth","SocksPolicy accept 127.0.0.1","SocksPolicy reject *",
        "ControlPort auto","ControlPortWriteToFile "+path("control-port"),
        "CookieAuthentication 1","CookieAuthFile "+path("control-cookie"),
        "DataDirectory "+path("data"),"SafeLogging 1","AvoidDiskWrites 1",
        "Socks5Proxy "+relay.listener.Addr().String(),
        "Socks5ProxyUsername "+relay.user,"Socks5ProxyPassword "+relay.pass,
        "Log notice stdout","",
    },"\n")
}
func onionRuntimeStatus(ctx context.Context,dir string)(bool,string,error){
    raw,err:=onionRegular(filepath.Join(dir,"control-port"),256)
    if err!=nil{return false,"",err}
    value:=strings.TrimSpace(string(raw))
    if !strings.HasPrefix(value,"PORT="){return false,"",errOnionUnavailable}
    endpoint:=strings.TrimPrefix(value,"PORT=")
    if !onionLoopback(endpoint){return false,"",errOnionUnavailable}
    cookie,err:=onionRegular(filepath.Join(dir,"control-cookie"),32)
    if err!=nil||len(cookie)!=32{return false,"",errOnionUnavailable}
    defer clear(cookie)
    c,err:=(&net.Dialer{}).DialContext(ctx,"tcp",endpoint)
    if err!=nil{return false,"",err}
    defer c.Close()
    return onionControlStatus(ctx,c,cookie,true)
}

// The executable is a genuine Tor daemon, started only after route lock and
// protected-runtime verification. Not called by current production UIs.
// On process exit, VPN loss or control verification failure, revoke all
// streams and stop Tor. An authenticated circuit loss revokes readiness first;
// only a fresh verified session may recover after Capture acknowledges it.
// Never unlock or change the platform's traffic policy here.
func startOnionRuntime(lease onionRouteLease,spec onionRuntimeSpec)(*onionRuntime,error){
    if !lease.ready(){return nil,errOnionUnavailable}
    exe,err:=verifyOnionRuntime(spec)
    if err!=nil{return nil,err}
    relay,err:=startOnionRelay(lease)
    if err!=nil{return nil,err}
    ctx,cancel:=context.WithCancel(lease.ctx)
    r:=&onionRuntime{ctx:ctx,cancel:cancel,relay:relay,done:make(chan struct{}),stopped:make(chan struct{})}
    dir,guard,err:=newOnionWork(spec.workRoot)
    if err!=nil{r.stop();return nil,err}
    cleanup:=func(){if guard!=nil{guard.Close()};os.RemoveAll(dir)}
    fail:=func(err error)(*onionRuntime,error){r.stop();cleanup();return nil,err}
    if err=os.Mkdir(filepath.Join(dir,"data"),0700);err!=nil{return fail(err)}
    defaults:=filepath.Join(dir,"defaults")
    conf:=filepath.Join(dir,"torrc")
    if err=os.WriteFile(defaults,nil,0600);err!=nil{return fail(err)}
    if err=os.WriteFile(conf,[]byte(onionTorConfig(dir,relay)),0600);err!=nil{return fail(err)}
    args:=[]string{"--defaults-torrc",defaults,"-f",conf,"--__OwningControllerProcess",fmt.Sprint(os.Getpid())}
    checkCtx,checkCancel:=context.WithTimeout(ctx,15*time.Second)
    check:=exec.CommandContext(checkCtx,exe,append(append([]string{},args...),"--verify-config")...)
    check.Dir=filepath.Dir(exe);check.Stdout=io.Discard;check.Stderr=io.Discard
    onionProcessEnvironment(check,dir,guard)
    err=check.Run();checkCancel()
    if err!=nil||!lease.ready()||!spec.protected(){return fail(errOnionUnavailable)}
    // No user-controlled command, and the executable/inventory must have
    // remained under the protected path since verification.
    cmd:=exec.CommandContext(ctx,exe,args...)
    cmd.Dir=filepath.Dir(exe);cmd.Stdout=io.Discard;cmd.Stderr=io.Discard
    onionProcessEnvironment(cmd,dir,guard)
    if err=cmd.Start();err!=nil{return fail(err)}
    go func(){_=cmd.Wait();r.noteStop(onionStopProcess);r.stop();close(r.stopped)}()
    go func(){
        defer close(r.done)
        defer cleanup()
        defer func(){r.stop();<-r.stopped;<-relay.done}()
        tick:=time.NewTicker(time.Second);defer tick.Stop()
        deadline:=time.NewTimer(180*time.Second);defer deadline.Stop()
        routeTick:=time.NewTicker(250*time.Millisecond);defer routeTick.Stop()
        // Independent watcher so a stalled control socket does not prevent
        // route revocation. The lease owner must also cancel on route events.
        watchDone:=make(chan struct{})
        go func(){
            defer close(watchDone)
            for{select{case <-ctx.Done():return;case <-relay.done:r.noteStop(onionStopRelay);r.stop();return;case <-routeTick.C:
                if !lease.ready()||!spec.protected(){r.noteStop(onionStopRoute);r.stop();return}
            }}
        }()
        defer func(){r.stop();<-watchDone}()
        var active string
        var paused time.Time
        for{
            select{
            case <-ctx.Done():return
            case <-deadline.C:r.noteStop(onionStopBootstrap);return
            case <-tick.C:
                // Allow the existing bounded authenticated handshake its full
                // deadline. Independent 250ms route watcher is unchanged.
                poll,pollCancel:=context.WithTimeout(ctx,onionHandshakeTimeout)
                ready,endpoint,err:=onionRuntimeStatus(poll,dir)
                pollCancel()
                if !lease.ready()||!spec.protected(){r.noteStop(onionStopRoute);return}
                if err!=nil{
                    // Invalid authentication, protocol or transport is not
                    // a reason to trust a previous session.
                    if active!=""{r.noteStop(onionStopControl);return}
                    continue
                }
                now:=time.Now()
                if !paused.IsZero()&&now.Sub(paused)>=onionRecoveryBudget{r.noteStop(onionStopCircuit);return}
                if !ready{
                    // Only authenticated, explicit not-ready status can keep
                    // the verified daemon alive behind the existing WFP lock.
                    if active!=""&&paused.IsZero(){
                        if spec.recoveryAcknowledged==nil{r.noteStop(onionStopCircuit);return}
                        r.revokeSession()
                        paused=now
                        r.recovering.Store(true)
                    }
                    continue
                }
                if active!=""{
                    if active!=endpoint{r.noteStop(onionStopEndpoint);return}
                    if paused.IsZero(){continue}
                    if !onionMayResume(now,paused,spec.recoveryAcknowledged()){continue}
                }
                session,err:=newOnionSession(endpoint,onionEvidence{true,true,true,true,true})
                if err!=nil{r.noteStop(onionStopSession);return}
                r.mu.Lock()
                if ctx.Err()!=nil{r.mu.Unlock();session.revoke();return}
                r.session=session;r.mu.Unlock()
                active=endpoint
                paused=time.Time{}
                r.recovering.Store(false)
                if !deadline.Stop(){select{case <-deadline.C:default:}}
            }
        }
    }()
    return r,nil
}
