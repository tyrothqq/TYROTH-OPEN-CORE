package resolver

import "encoding/binary"

// Observer publishes three little-endian QWORDs in a single REG_BINARY.
// Reject stale, future, zero or previous-process evidence.
func onionHandshakeSampleFresh(sample []byte, pid, tick, epoch uint64) bool {
    if len(sample)!=24||pid==0||tick==0||epoch==0{return false}
    stamp:=binary.LittleEndian.Uint64(sample[0:8])
    observed:=binary.LittleEndian.Uint64(sample[8:16])
    process:=binary.LittleEndian.Uint64(sample[16:24])
    return process==pid&&observed!=0&&observed<=tick&&tick-observed<20000&&stamp!=0&&stamp<=epoch&&epoch-stamp<180
}
