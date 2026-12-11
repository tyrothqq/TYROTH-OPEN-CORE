#pragma once
#include <winsock2.h>
#include <windows.h>
#include <memory>
#include <type_traits>

// Platform boundary for the existing WireGuard for Windows tunnel.
// The caller checks entitlement, runtime trust and user intent before mutation.
namespace tyroth::tunnel_engine {
using Service = std::unique_ptr<std::remove_pointer_t<SC_HANDLE>, decltype(&CloseServiceHandle)>;

inline Service tunnel(DWORD access) {
    if (access != SERVICE_QUERY_STATUS && access != SERVICE_START && access != SERVICE_STOP) {
        SetLastError(ERROR_INVALID_PARAMETER);
        return Service(nullptr, CloseServiceHandle);
    }
    Service manager(OpenSCManagerW(nullptr, nullptr, SC_MANAGER_CONNECT), CloseServiceHandle);
    if (!manager) return Service(nullptr, CloseServiceHandle);
    Service handle(OpenServiceW(manager.get(), L"WireGuardTunnel$TyrothFRA", access), CloseServiceHandle);
    DWORD error = handle ? ERROR_SUCCESS : GetLastError();
    manager.reset();
    if (!handle) SetLastError(error);
    return handle;
}

inline bool start(const Service& service) { return StartServiceW(service.get(), 0, nullptr) != FALSE; }
inline bool stop(const Service& service, SERVICE_STATUS& status) {
    return ControlService(service.get(), SERVICE_CONTROL_STOP, &status) != FALSE;
}
}
