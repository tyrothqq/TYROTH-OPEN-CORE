#pragma once
#include <array>
#include <cstdint>

namespace tyroth::kill_switch {
enum class Family { IPv4, IPv6 };
enum class Match { Block, Loopback, Tunnel, Dhcp, VpnEndpoint };

struct Rule {
    Family family;
    Match match;
    std::uint16_t localPort = 0;
    std::uint16_t remotePort = 0;
    bool operator==(const Rule&) const = default;
};

// The platform adapter supplies the verified tunnel and VPN endpoint.
// The order determines the persistent rule identifiers on Windows.
inline constexpr std::array runtimeRules {
    Rule{Family::IPv4, Match::Block},
    Rule{Family::IPv4, Match::Loopback},
    Rule{Family::IPv4, Match::Tunnel},
    Rule{Family::IPv4, Match::Dhcp, 68, 67},
    Rule{Family::IPv6, Match::Block},
    Rule{Family::IPv6, Match::Loopback},
    Rule{Family::IPv6, Match::Tunnel},
    Rule{Family::IPv6, Match::Dhcp, 546, 547},
    Rule{Family::IPv4, Match::VpnEndpoint},
};
}
