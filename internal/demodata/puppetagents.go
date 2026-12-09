package demodata

import "strings"

// PuppetAgentReport is the Puppet agent package one demo node's client
// reports (add-openvox-agent-migration).
type PuppetAgentReport struct {
	Certname   string
	Package    string
	Version    string
	Collection int
}

// PuppetAgentTarget is the demo fleet's target: the newest openvox-agent
// in collection 8.
const PuppetAgentTarget = 8

// PuppetAgentReports is a fleet part-way through leaving Puppet
// Enterprise: the databases, load balancers and backup host still run
// PE's puppet-agent 7, the Windows nodes run openvox-agent 7, and the
// rest already run openvox-agent 8. The SLES nodes have no report, so the
// Agent versions page shows nodes it cannot place too.
var PuppetAgentReports = buildPuppetAgentReports()

func buildPuppetAgentReports() []PuppetAgentReport {
	var out []PuppetAgentReport
	for _, n := range Fleet {
		r := PuppetAgentReport{Certname: n.Certname, Package: "openvox-agent", Version: "8.24.1", Collection: 8}
		switch {
		case n.Platform.PkgProvider == "zypper":
			continue
		case n.Role == "database" && strings.Contains(n.Certname, ".prod."), n.Role == "loadbalancer", n.Role == "backup":
			r.Package, r.Version, r.Collection = "puppet-agent", "7.34.0", 7
		case n.Platform.Family == "windows":
			r.Version, r.Collection = "7.37.2", 7
		}
		out = append(out, r)
	}
	return out
}
