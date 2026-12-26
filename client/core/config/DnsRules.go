package config

import (
	"log"

	"github.com/cornelk/hashmap"
)

func (r *Rules) AppendSingleDnsRule(domain, ip string, debug bool) {
	if r.dnsRules == nil {
		r.dnsRules = hashmap.New[string, string]()
	}

	if debug {
		log.Printf("AppendSingleDnsRule: %s[%s]", domain, ip)
	}

	r.dnsRules.Set(domain, ip)
}

func (r *Rules) GetSingleDnsRule(domain string) (string, bool) {
	return r.dnsRules.Get(domain)
}

func (r *Rules) IsDnsRuleAvailable() bool {
	return r.dnsRules != nil
}

func (r *Rules) GetDnsRuleLen() int {
	if r.IsDnsRuleAvailable() {
		return r.dnsRules.Len()
	} else {
		return 0
	}
}
