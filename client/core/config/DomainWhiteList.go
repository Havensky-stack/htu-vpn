package config

import (
	"log"

	"github.com/cornelk/hashmap"
)

// Rules are local to one login. An old SOCKS dial may still be completing
// as the next session parses new access and DNS rules.
type Rules struct {
	domainRules    *hashmap.Map[string, []int]
	dnsRules       *hashmap.Map[string, string]
	ipv4RangeRules []Ipv4RangeRule
}

func (r *Rules) AppendSingleDomainRule(domain string, ports []int, debug bool) {
	if r.domainRules == nil {
		r.domainRules = hashmap.New[string, []int]()
	}

	if debug {
		log.Printf("AppendSingleDomainRule: %s[%v]", domain, ports)
	}

	r.domainRules.Set(domain, ports)
}

func (r *Rules) GetSingleDomainRule(domain string) ([]int, bool) {
	return r.domainRules.Get(domain)
}

func (r *Rules) IsDomainRuleAvailable() bool {
	return r.domainRules != nil
}

func (r *Rules) GetDomainRuleLen() int {
	if r.IsDomainRuleAvailable() {
		return r.domainRules.Len()
	} else {
		return 0
	}
}
