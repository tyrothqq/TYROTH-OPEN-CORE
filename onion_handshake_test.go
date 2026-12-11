package resolver

import (
    "encoding/binary"
    "testing"
)

func TestOnionHandshakeSampleFresh(t *testing.T) {
    sample:=func(stamp,tick,pid uint64)[]byte{
        b:=make([]byte,24)
        binary.LittleEndian.PutUint64(b[0:8],stamp)
        binary.LittleEndian.PutUint64(b[8:16],tick)
        binary.LittleEndian.PutUint64(b[16:24],pid)
        return b
    }
    for _, tc:=range []struct{stamp,tick,pid uint64; want bool}{
        {900,90000,42,true},
        {821,80001,42,true},
        {820,90000,42,false},
        {0,90000,42,false},
        {1001,90000,42,false},
        {900,80000,42,false},
        {900,100001,42,false},
        {900,0,42,false},
        {900,90000,43,false},
    }{
        if got:=onionHandshakeSampleFresh(sample(tc.stamp,tc.tick,tc.pid),42,100000,1000);got!=tc.want{t.Fatalf("case %+v: %v",tc,got)}
    }
    if onionHandshakeSampleFresh(make([]byte,23),42,100000,1000){t.Fatal("accepted truncated sample")}
}
