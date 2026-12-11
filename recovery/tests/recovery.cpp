#include "../services/recovery_action.hpp"
#include "../services/recovery.hpp"
#include <stdexcept>
#include <string_view>
int main(){
    auto expect=[](bool ok){if(!ok)throw std::runtime_error("Recovery policy mismatch");};
    using tyroth::Intent;using tyroth::RecoveryAction;using tyroth::action;
    expect(action(Intent::Disconnect,false,true)==RecoveryAction::Stop);
    expect(action(Intent::Disconnect,true,false)==RecoveryAction::None);
    expect(action(Intent::Manual,true,false)==RecoveryAction::None);
    expect(action(Intent::Manual,false,true)==RecoveryAction::None);
    expect(action(Intent::Resume,true,false)==RecoveryAction::Start);
    expect(action(Intent::Resume,false,false)==RecoveryAction::None);
    tyroth::Backoff b;
    for(unsigned i=0;i<1000;i++){b.attempted(8000,i*997);expect(b.next>=9000&&b.next<=128000);}
    b.clear();expect(!b.failures&&!b.next);
    expect(!tyroth::handshakeFresh(0,1000));
    expect(!tyroth::handshakeFresh(1001,1000));
    expect(tyroth::handshakeFresh(821,1000));
    expect(!tyroth::handshakeFresh(820,1000));
    tyroth::OnionHandshakeRecovery r;
    expect(!r.observe(false,44,false,1000));
    expect(!r.observe(true,44,false,1000));
    expect(!r.observe(true,44,false,60999));
    expect(r.observe(true,44,false,61000));r.attempted(61000);
    expect(!r.observe(true,0,false,62000));
    expect(!r.observe(true,45,false,63000));
    expect(!r.observe(true,45,false,122999));
    expect(r.observe(true,45,false,123000));r.attempted(123000);
    expect(!r.observe(true,46,false,124000));
    expect(!r.observe(true,46,false,242999));
    expect(r.observe(true,46,false,243000));r.attempted(243000);
    expect(!r.observe(true,47,false,244000));
    expect(!r.observe(true,47,false,1000000));
    expect(r.attempts==3);
    expect(!r.observe(true,47,true,1001000)&&r.attempts==0);
    expect(!r.observe(true,47,false,1002000));
    expect(!r.observe(false,47,false,1070000)&&r.attempts==0);
    using tyroth::connection;using namespace std::literals;
    expect(connection(true,false,true,true,true,false,true,false)=="connected"sv);
    expect(connection(true,false,true,true,true,false,false,false)=="unreachable"sv);
    expect(connection(true,false,true,false,true,false,true,false)=="offline"sv);
    expect(connection(true,false,false,true,false,false,false,false)=="stopped"sv);
    expect(connection(true,false,false,true,true,true,false,false)=="recovering"sv);
    expect(connection(false,false,false,true,false,false,false,false)=="error"sv);
}
