#pragma once
#include <winsock2.h>
#include <ws2tcpip.h> // IPv6/IP interface types must precede IP Helper
#include <windows.h>
#include <iphlpapi.h>
#include <shlobj.h>
#include <fwpmu.h>
#include <iostream>
#include <string>
#include <vector>
#include "wfp_ids.hpp"
namespace guardpolicy {
constexpr GUID layer{0x46c62ecf,0x3a91,0x4bd2,{0x92,0x47,0x10,0xff,0xfe,0x90,0x20,0x01}};
inline GUID rule(unsigned index){auto key=layer;key.Data1+=index+1;return key;}
inline void check(DWORD r){if(r!=ERROR_SUCCESS)throw r;}
struct Engine {
    HANDLE handle{};bool transaction=false;
    ~Engine(){if(transaction)FwpmTransactionAbort0(handle);if(handle)FwpmEngineClose0(handle);}
};
struct AppId {FWP_BYTE_BLOB* ptr{};~AppId(){if(ptr)FwpmFreeMemory0(reinterpret_cast<void**>(&ptr));}};
inline FWPM_FILTER_CONDITION0 cond(GUID key,FWP_DATA_TYPE type) {
    FWPM_FILTER_CONDITION0 c{};c.fieldKey=key;c.matchType=FWP_MATCH_EQUAL;c.conditionValue.type=type;return c;
}
inline void add(HANDLE e,unsigned index,const GUID& at,FWP_ACTION_TYPE action,UINT8 weight,std::vector<FWPM_FILTER_CONDITION0> conditions, UINT32 flags=1){
    FWPM_FILTER0 f{};f.filterKey=rule(index);f.displayData.name=const_cast<wchar_t*>(L"TYROTH VPN persistent guard");
    f.flags=flags; // FWPM_FILTER_FLAG_PERSISTENT
    f.layerKey=at;f.subLayerKey=layer;f.action.type=action;f.weight.type=FWP_UINT8;f.weight.uint8=weight;
    f.numFilterConditions=static_cast<UINT32>(conditions.size());f.filterCondition=conditions.data();
    check(FwpmFilterAdd0(e,&f,nullptr,nullptr));
}
}
