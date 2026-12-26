package config

import (
	"log"
)

// Ipv4RangeRule Ipv4 rule with range
type Ipv4RangeRule struct {
	Rule  string
	Ports []int
	CIDR  bool
}

func (r *Rules) AppendSingleIpv4RangeRule(rule string, ports []int, cidr bool, debug bool) {

	if debug {
		log.Printf("AppendSingleIpv4RangeRule: %s%v cidr: %v", rule, ports, cidr)
	}

	r.ipv4RangeRules = append(r.ipv4RangeRules, Ipv4RangeRule{Rule: rule, Ports: ports, CIDR: cidr})
}

func (r *Rules) GetIpv4Rules() []Ipv4RangeRule {
	return r.ipv4RangeRules
}

func (r *Rules) IsIpv4RuleAvailable() bool {
	return r.ipv4RangeRules != nil
}

func (r *Rules) GetIpv4RuleLen() int {
	if r.IsIpv4RuleAvailable() {
		return len(r.ipv4RangeRules)
	} else {
		return 0
	}
}
