#pragma once
#include "guard_policy.hpp"
#include "kill_switch_policy.hpp"
namespace guardpolicy {
template<class Visitor> void endpointRules(NET_LUID luid, FWP_BYTE_BLOB* app, UINT32 ipv4, UINT16 port, Visitor visit){
    auto adapter=cond(ids::IP_LOCAL_INTERFACE,FWP_UINT64);adapter.conditionValue.uint64=&luid.Value;
    auto loop=cond(ids::FLAGS,FWP_UINT32);loop.matchType=FWP_MATCH_FLAGS_ALL_SET;loop.conditionValue.uint32=FWP_CONDITION_FLAG_IS_LOOPBACK;
    auto proto=cond(ids::IP_PROTOCOL,FWP_UINT8);proto.conditionValue.uint8=IPPROTO_UDP;
    auto remote=cond(ids::IP_REMOTE_PORT,FWP_UINT16);auto local=cond(ids::IP_LOCAL_PORT,FWP_UINT16);
    auto program=cond(ids::ALE_APP_ID,FWP_BYTE_BLOB_TYPE);program.conditionValue.byteBlob=app;
    auto addr=cond(ids::IP_REMOTE_ADDRESS,FWP_UINT32);addr.conditionValue.uint32=ipv4;
    using namespace tyroth::kill_switch;
    unsigned i=0;
    for(const auto& rule:tyroth::kill_switch::runtimeRules){
        const GUID& at=rule.family==Family::IPv6?ids::ALE_AUTH_CONNECT_V6:ids::ALE_AUTH_CONNECT_V4;
        switch(rule.match){
        case Match::Block: visit(i,at,FWP_ACTION_BLOCK,1,{}); break;
        case Match::Loopback: visit(i,at,FWP_ACTION_PERMIT,8,{loop}); break;
        case Match::Tunnel: visit(i,at,FWP_ACTION_PERMIT,8,{adapter}); break;
        case Match::Dhcp:
            local.conditionValue.uint16=rule.localPort;
            remote.conditionValue.uint16=rule.remotePort;
            visit(i,at,FWP_ACTION_PERMIT,8,{proto,local,remote});
            break;
        case Match::VpnEndpoint:
            remote.conditionValue.uint16=port;
            visit(i,at,FWP_ACTION_PERMIT,8,{program,proto,addr,remote});
            break;
        }
        ++i;
    }
}
template<class Visitor> void bootRules(Visitor visit){
    const GUID v4{0x1e5c9fae,0x8a84,0x4135,{0xa3,0x31,0x95,0x0b,0x54,0x22,0x9e,0xcd}};
    const GUID v6{0xa3b3ab6b,0x3564,0x488c,{0x91,0x17,0xf3,0x4e,0x82,0x14,0x27,0x63}};
    visit(9,v4,FWP_ACTION_BLOCK,1,{},2);
    visit(10,v6,FWP_ACTION_BLOCK,1,{},2);
}
}
