#pragma once
#include <cstdint>
namespace tyroth {
// Stored machine intent. Manual leaves running tunnels under direct SCM control.
enum class Intent : std::uint32_t { Manual=0, Resume=1, Disconnect=2 };
enum class RecoveryAction { None, Start, Stop };
constexpr RecoveryAction action(Intent request,bool stopped,bool running){
    if(request==Intent::Disconnect && running)return RecoveryAction::Stop;
    if(request==Intent::Resume && stopped)return RecoveryAction::Start;
    return RecoveryAction::None;
}
}
