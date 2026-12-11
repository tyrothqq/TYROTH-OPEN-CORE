#include "../services/profile_policy.hpp"
#include <utility>

using namespace tyroth::profile_policy;

int main() {
    try {
        const auto peer=std::string(42,'B')+"A=";
        const auto fixtureKey=std::string(42,'C')+"A=";
        const Deployment fixture{
            "192.0.2.",peer,"198.51.100.20:51820","203.0.113.4, 203.0.113.5",{}};
        const std::string profile="[Interface]\r\nPrivateKey="+fixtureKey+
            "\r\nAddress=192.0.2.100/32\r\nDNS=203.0.113.4, 203.0.113.5\r\n"
            "[Peer]\r\nPublicKey="+peer+"\r\nEndpoint=198.51.100.20:51820\r\nAllowedIPs=0.0.0.0/0, ::/0\r\n";
        validate(profile,fixture);
        auto onion=profileOnion(profile,fixture,true,false);
        auto local=profileDns(profile,fixture,true);
        if(profileOnion(onion,fixture,false,true)!=local||profileDns(local,fixture,false)!=profile)return 1;
        auto changed=fixture;
        changed.endpoint="198.51.100.22:51820";
        for(const auto& [candidate,policy]:{
                std::pair{std::string_view{profile},changed},std::pair{std::string_view{onion},fixture}}){
            bool rejected=false;
            try{validate(candidate,policy);}catch(const std::invalid_argument&){rejected=true;}
            if(!rejected)return 2;
        }
        return 0;
    }catch(const std::exception&){return 3;}
}
