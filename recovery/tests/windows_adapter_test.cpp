#include "wfp_runtime_rules.hpp"
#include "windows_tunnel.hpp"

int main() {
    // An unsupported access mask must fail before opening SCM.
    if (tyroth::tunnel_engine::tunnel(SERVICE_CHANGE_CONFIG) ||
        GetLastError() != ERROR_INVALID_PARAMETER) return 1;
    NET_LUID tunnel{};
    tunnel.Value = 99;
    FWP_BYTE_BLOB application{};
    unsigned count = 0, blocks = 0, endpointPermits = 0;
    guardpolicy::endpointRules(tunnel, &application, 0xc0000201u, 51820,
        [&](unsigned index, const GUID&, FWP_ACTION_TYPE action, UINT8,
            const std::vector<FWPM_FILTER_CONDITION0>& conditions) {
            ++count;
            if (action == FWP_ACTION_BLOCK && conditions.empty()) ++blocks;
            if (index == 8 && action == FWP_ACTION_PERMIT && conditions.size() == 4 &&
                conditions[0].conditionValue.byteBlob == &application &&
                conditions[2].conditionValue.uint32 == 0xc0000201u &&
                conditions[3].conditionValue.uint16 == 51820) ++endpointPermits;
        });
    return count == 9 && blocks == 2 && endpointPermits == 1 ? 0 : 2;
}
