#pragma once
#include <algorithm>
#include <charconv>
#include <set>
#include <stdexcept>
#include <string>
#include <string_view>
namespace tyroth::profile_policy {
// The platform supplies deployment constants from its trusted configuration.
// Profiles cannot select or relax this policy.
struct Deployment {
    std::string_view addressPrefix, publicKey, endpoint, dnsServers, scopedRoutes;
};
inline constexpr std::string_view localDns="127.0.0.1, ::1";
inline void require(bool ok) { if (!ok) throw std::invalid_argument("Invalid or unsupported profile"); }
inline std::string_view trim(std::string_view s) {
    auto a=s.find_first_not_of(" \t\r"), b=s.find_last_not_of(" \t\r");
    return a==s.npos ? std::string_view{} : s.substr(a,b-a+1);
}
inline bool validKey(std::string_view s) {
    constexpr std::string_view alphabet="ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    return s.size()==44 && s.back()=='=' && s.substr(0,43).find_first_not_of(alphabet)==s.npos
        && (alphabet.find(s[42])%4)==0 && s.substr(0,43).find_first_not_of('A')!=s.npos;
}
inline unsigned number(std::string_view s, unsigned low, unsigned high) {
    unsigned value{}; auto [end,err]=std::from_chars(s.data(),s.data()+s.size(),value);
    require(err==std::errc{} && end==s.data()+s.size() && value>=low && value<=high);
    return value;
}
inline bool samePair(std::string_view value,std::string_view expected){
    const auto comma=value.find(','), separator=expected.find(',');
    return comma!=value.npos&&separator!=expected.npos&&
        trim(value.substr(0,comma))==trim(expected.substr(0,separator))&&
        trim(value.substr(comma+1))==trim(expected.substr(separator+1));
}
// All views borrow the caller's wipeable input buffer.
inline constexpr std::string_view onionFullRoutes="0.0.0.0/1, 128.0.0.0/1, ::/1, 8000::/1";
inline void validate(std::string_view input, const Deployment& deployment, bool internalOnion=false) {
    require(!input.empty() && input.size()<=16384);
    for (unsigned char c : input) require((c>=32 && c<=126) || c==9 || c==10 || c==13);
    std::string_view section;
    std::set<std::string_view> seen,sections;
    while (!input.empty()) {
        auto end=input.find('\n'); auto line=trim(input.substr(0,end));
        input=end==input.npos ? std::string_view{} : input.substr(end+1);
        require(line.find('\r')==line.npos);
        if(line.empty() || line.starts_with('#')) continue;
        if(line.starts_with('[')) {
            require(line=="[Interface]" || line=="[Peer]");
            require(sections.insert(line).second); section=line; continue;
        }
        auto eq=line.find('='); require(eq!=line.npos); auto k=trim(line.substr(0,eq)),v=trim(line.substr(eq+1));
        require(seen.insert(k).second);
        if(section=="[Interface]") {
            if(k=="PrivateKey") require(validKey(v));
            else if(k=="Address") {
                const auto prefix=deployment.addressPrefix.size();
                require(v.size()>prefix+3&&v.starts_with(deployment.addressPrefix)&&v.ends_with("/32"));
                number(v.substr(prefix,v.size()-prefix-3),2,254);
            }
            else if(k=="DNS") require(samePair(v,deployment.dnsServers)||samePair(v,localDns));
            else if(k=="MTU") number(v,1280,1500);
            else require(false);
        } else if(section=="[Peer]") {
            if(k=="PublicKey") require(v==deployment.publicKey);
            else if(k=="PresharedKey") require(validKey(v));
            else if(k=="Endpoint") require(v==deployment.endpoint);
            else if(k=="AllowedIPs" && !deployment.scopedRoutes.empty() && v==deployment.scopedRoutes) { /* Restricted deployment routes. */ }
            else if(k=="AllowedIPs" && internalOnion && v==onionFullRoutes) { /* Entire IPv4 and IPv6 address space; internal only. */ }
            else if(k=="AllowedIPs") {auto i=v.find(','); auto a=trim(v.substr(0,i)); auto b=i==v.npos?std::string_view{}:trim(v.substr(i+1));require((a=="0.0.0.0/0" && b=="::/0")||(a=="::/0" && b=="0.0.0.0/0"));}
            else if(k=="PersistentKeepalive") number(v,0,65535);
            else require(false);
        } else require(false);
    }
    for(auto k:{"PrivateKey","Address","DNS","PublicKey","Endpoint","AllowedIPs"}) require(seen.contains(k));
}
// Replace only the validated DNS value. Other fields and line endings are preserved.
inline std::string profileDns(std::string_view input, const Deployment& deployment, bool local, bool internalOnion=false) {
    validate(input,deployment,internalOnion);
    std::string_view servers = local ? localDns : deployment.dnsServers;
    for (size_t start=0; start<input.size();) {
        auto end=input.find('\n',start);
        auto line=input.substr(start,end==input.npos ? input.size()-start : end-start);
        auto equal=line.find('=');
        if (equal!=line.npos && trim(line.substr(0,equal))=="DNS") {
            auto value=trim(line.substr(equal+1));
            auto offset=static_cast<size_t>(value.data()-input.data());
            std::string result;
            result.reserve(input.size()-value.size()+servers.size());
            result.append(input.substr(0,offset)).append(servers).append(input.substr(offset+value.size()));
            return result;
        }
        if(end==input.npos)break;
        start=end+1;
    }
    throw std::invalid_argument("Missing DNS field");
}
// Only the privileged transition under an already installed strict WFP lock
// may use the internal full-coverage /1 representation. It prevents WireGuard's
// own /0 firewall from blocking the separate Onion capture interface.
inline std::string profileOnion(std::string_view input,const Deployment& deployment,bool enabled,bool localAfter){
    validate(input,deployment,true);
    // Locate and check the existing routes before copying secret material.
    size_t routeOffset=0,routeSize=0;
    for(size_t start=0;start<input.size();){
        auto end=input.find('\n',start);
        auto line=input.substr(start,end==input.npos?input.size()-start:end-start);
        auto equal=line.find('=');
        if(equal!=line.npos && trim(line.substr(0,equal))=="AllowedIPs"){
            auto v=trim(line.substr(equal+1));
            auto comma=v.find(',');
            auto a=trim(v.substr(0,comma)),b=comma==v.npos?std::string_view{}:trim(v.substr(comma+1));
            require(v==onionFullRoutes||(a=="0.0.0.0/0"&&b=="::/0")||(a=="::/0"&&b=="0.0.0.0/0"));
            routeOffset=static_cast<size_t>(v.data()-input.data());routeSize=v.size();break;
        }
        if(end==input.npos)break;
        start=end+1;
    }
    require(routeSize!=0);
    // Compose once without reallocating a buffer containing the private key.
    std::string_view routes=enabled?onionFullRoutes:"0.0.0.0/0, ::/0";
    std::string_view servers=(enabled||localAfter)?localDns:deployment.dnsServers;
    size_t dnsOffset=0,dnsSize=0;
    for(size_t start=0;start<input.size();){
        auto end=input.find('\n',start);
        auto line=input.substr(start,end==input.npos?input.size()-start:end-start);
        auto equal=line.find('=');
        if(equal!=line.npos&&trim(line.substr(0,equal))=="DNS"){
            auto v=trim(line.substr(equal+1));dnsOffset=static_cast<size_t>(v.data()-input.data());dnsSize=v.size();break;
        }
        if(end==input.npos)break;
        start=end+1;
    }
    require(dnsSize!=0);
    if(routeOffset<dnsOffset){std::swap(routeOffset,dnsOffset);std::swap(routeSize,dnsSize);std::swap(routes,servers);}
    std::string result;
    result.reserve(input.size()-dnsSize-routeSize+servers.size()+routes.size());
    result.append(input.substr(0,dnsOffset)).append(servers)
          .append(input.substr(dnsOffset+dnsSize,routeOffset-dnsOffset-dnsSize)).append(routes)
          .append(input.substr(routeOffset+routeSize));
    return result;
}
}
