#include "../services/kill_switch_policy.hpp"

using tyroth::kill_switch::Family;
using tyroth::kill_switch::Match;
using tyroth::kill_switch::Rule;
using tyroth::kill_switch::runtimeRules;

static_assert(runtimeRules.size() == 9);
static_assert(runtimeRules[0] == Rule{Family::IPv4, Match::Block});
static_assert(runtimeRules[1] == Rule{Family::IPv4, Match::Loopback});
static_assert(runtimeRules[2] == Rule{Family::IPv4, Match::Tunnel});
static_assert(runtimeRules[3] == Rule{Family::IPv4, Match::Dhcp, 68, 67});
static_assert(runtimeRules[4] == Rule{Family::IPv6, Match::Block});
static_assert(runtimeRules[5] == Rule{Family::IPv6, Match::Loopback});
static_assert(runtimeRules[6] == Rule{Family::IPv6, Match::Tunnel});
static_assert(runtimeRules[7] == Rule{Family::IPv6, Match::Dhcp, 546, 547});
static_assert(runtimeRules[8] == Rule{Family::IPv4, Match::VpnEndpoint});

int main() {}
