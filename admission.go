package resolver

import (
    "context"
    "time"
)

// Admission is bounded in both active and waiting work. Never create an
// unbounded queue, never bypass the caller's cancellation or security policy.
func acquireSlot(ctx context.Context, active, pending chan struct{}, wait time.Duration) bool {
    if ctx.Err()!=nil {return false}
    select {
    case active<-struct{}{}:
        if ctx.Err()!=nil {<-active;return false}
        return true
    default:
    }
    select {
    case pending<-struct{}{}:
        defer func(){<-pending}()
    default:
        return false
    }
    timer:=time.NewTimer(wait)
    defer timer.Stop()
    select {
    case active<-struct{}{}:
        if ctx.Err()!=nil {<-active;return false}
        return true
    case <-ctx.Done():
        return false
    case <-timer.C:
        return false
    }
}
