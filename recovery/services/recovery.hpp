#pragma once
#include <algorithm>
#include <cstdint>
namespace tyroth {
struct Backoff {
    unsigned failures{};
    std::int64_t next{};
    void clear(){failures=0;next=0;}
    void attempted(std::int64_t now,unsigned random){
        const unsigned ceiling=std::min(120000u,2000u<<std::min(failures,6u));
        next=now+ceiling/2+random%(ceiling/2+1);
        failures=std::min(failures+1,7u);
    }
};
// Onion-only recovery for a running tunnel that never establishes or loses
// a handshake. Track monotonic time, not wall clock. Stop retrying after
// three failed cycles; explicit disconnect/normal mode resets the budget.
inline bool handshakeFresh(std::uint64_t stamp,std::uint64_t epoch){
    return stamp && stamp<=epoch && epoch-stamp<180;
}
struct OnionHandshakeRecovery {
    std::uint64_t unhealthySince{},next{};
    std::uint32_t pid{};
    unsigned attempts{};
    void clear(){unhealthySince=next=0;pid=0;attempts=0;}
    bool observe(bool enabled,std::uint32_t current,bool fresh,std::uint64_t now){
        if(!enabled||fresh){clear();return false;}
        if(!current){pid=0;unhealthySince=0;return false;}
        if(pid!=current||!unhealthySince){pid=current;unhealthySince=now;return false;}
        return attempts<3 && now>=unhealthySince && now-unhealthySince>=60000 && now>=next;
    }
    void attempted(std::uint64_t now){
        if(attempts>=3)return;
        ++attempts;
        next=now+(60000ull<<(attempts-1));
        unhealthySince=now;
    }
};
inline const char* connection(bool serviceOk,bool pending,bool running,bool route,bool desired,
                              bool retrying,bool fresh,bool waiting){
    if(!serviceOk)return "error";
    if(!route&&(running||desired))return "offline";
    if(pending)return retrying?"recovering":"transition";
    if(running)return fresh?"connected":waiting?"connecting":"unreachable";
    if(desired)return retrying?"recovering":"connecting";
    return "stopped";
}
}
