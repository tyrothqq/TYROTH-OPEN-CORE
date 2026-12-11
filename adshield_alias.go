package resolver

import (
	"strings"
	"github.com/miekg/dns"
)

const maxAliasNodes=32
func canonicalName(name string)string{return strings.ToLower(strings.TrimSuffix(name,"."))}

// Bounded traversal follows only answer records reachable from the requested
// name. Cycles terminate, unrelated records cannot trigger blocks, and an
// excessive chain is not returned as a silently unfiltered successful answer.
func (s *engine) filterAliases(name string, answer []dns.RR)(blocked,overflow bool){
	var visited [maxAliasNodes]string
	visited[0]=name
	count:=1
	for current:=0;current<count;current++{
		for _,rr:=range answer{
			h:=rr.Header()
			if h.Class!=dns.ClassINET{continue}
            owner:=canonicalName(h.Name)
            var target string
            if v,ok:=rr.(*dns.DNAME);ok{
                if owner==""||!strings.HasSuffix(visited[current],"."+owner){continue}
                target=strings.TrimSuffix(visited[current],owner)+v.Target
            }else{
                if owner!=visited[current]{continue}
                switch v:=rr.(type){
                case *dns.CNAME:target=v.Target
                case *dns.HTTPS:target=v.Target
                case *dns.SVCB:target=v.Target
                default:continue
                }
            }
			target=canonicalName(target)
			if target=="" || !validDomain(target){continue}
			seen:=false
			for _,v:=range visited[:count]{if v==target{seen=true;break}}
			if seen{continue}
			if s.blockDomain(target){return true,false}
			if count==len(visited){return false,true}
			visited[count]=target
			count++
		}
	}
	return false,false
}
