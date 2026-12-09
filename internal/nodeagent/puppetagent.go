package nodeagent

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
)

// The Puppet agent packages this client recognizes (see
// openspec/specs/node-agent, "Reports its Puppet agent package").
const (
	PuppetAgentPackage  = "puppet-agent"
	OpenvoxAgentPackage = "openvox-agent"

	// aioPuppetBin is where both vendors' all-in-one packages put the
	// puppet command.
	aioPuppetBin = "/opt/puppetlabs/bin/puppet"
)

// Reasons a node's Puppet agent package is not reported.
const (
	puppetAgentNotPackaged   = "not installed by a package"
	puppetAgentUnsupportedOS = "not reported on this platform"
)

// puppetAgentPackage is which package provides the node's Puppet agent,
// sent with the client's build identity (agentStatus.PuppetAgent) and
// with every agent upgrade result. Name is empty when no package
// provides it, and Reason then says why. Version is the upstream
// version, without the distribution's revision or release.
type puppetAgentPackage struct {
	Name       string `json:"name,omitempty"`
	Version    string `json:"version,omitempty"`
	Collection int    `json:"collection,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// puppetAgentProbe reads the Puppet agent package from the node's
// package manager. Its fields are what it touches, so tests run it on
// recorded output.
type puppetAgentProbe struct {
	goos      string
	runner    CommandRunner
	lookPath  func(string) (string, error)
	puppetBin string
}

// detect answers which package owns the puppet command: dpkg on Debian
// and Ubuntu, rpm on EL. Asking the package manager rather than reading
// a fact gives the vendor, not only the version, and is current right
// after an upgrade.
func (p puppetAgentProbe) detect(ctx context.Context) puppetAgentPackage {
	if p.goos != "linux" {
		return puppetAgentPackage{Reason: puppetAgentUnsupportedOS}
	}
	for _, path := range p.candidates() {
		if pkg, ok := p.ownerDeb(ctx, path); ok {
			return pkg
		}
		if pkg, ok := p.ownerRPM(ctx, path); ok {
			return pkg
		}
	}
	return puppetAgentPackage{Reason: puppetAgentNotPackaged}
}

// candidates is the AIO path, then the configured puppet command if it
// names somewhere else.
func (p puppetAgentProbe) candidates() []string {
	paths := []string{aioPuppetBin}
	bin := p.puppetBin
	if bin != "" && !filepath.IsAbs(bin) && p.lookPath != nil {
		if found, err := p.lookPath(bin); err == nil {
			bin = found
		}
	}
	if filepath.IsAbs(bin) && bin != aioPuppetBin {
		paths = append(paths, bin)
	}
	return paths
}

func (p puppetAgentProbe) has(name string) bool {
	if p.lookPath == nil {
		return false
	}
	_, err := p.lookPath(name)
	return err == nil
}

// ownerDeb reads `dpkg-query -S path` ("openvox-agent: /opt/...") and
// then the owner's version. On Debian a swapped-out puppet-agent stays
// in dpkg's database with only its configuration files, so the owner of
// the command is asked, never "is puppet-agent installed".
func (p puppetAgentProbe) ownerDeb(ctx context.Context, path string) (puppetAgentPackage, bool) {
	if !p.has("dpkg-query") {
		return puppetAgentPackage{}, false
	}
	stdout, _, code, err := p.runner(ctx, "dpkg-query", "-S", path)
	if err != nil || code != 0 {
		return puppetAgentPackage{}, false
	}
	name := debOwner(stdout)
	if !isPuppetAgentPackage(name) {
		return puppetAgentPackage{}, false
	}
	stdout, _, code, err = p.runner(ctx, "dpkg-query", "-W", "-f=${Version}", name)
	if err != nil || code != 0 {
		return puppetAgentPackage{}, false
	}
	return newPuppetAgentPackage(name, debUpstreamVersion(strings.TrimSpace(stdout))), true
}

// ownerRPM reads `rpm -qf --qf '%{NAME} %{VERSION}\n' path`.
func (p puppetAgentProbe) ownerRPM(ctx context.Context, path string) (puppetAgentPackage, bool) {
	if !p.has("rpm") {
		return puppetAgentPackage{}, false
	}
	stdout, _, code, err := p.runner(ctx, "rpm", "-qf", "--qf", "%{NAME} %{VERSION}\n", path)
	if err != nil || code != 0 {
		return puppetAgentPackage{}, false
	}
	fields := strings.Fields(firstLine(stdout))
	if len(fields) != 2 || !isPuppetAgentPackage(fields[0]) {
		return puppetAgentPackage{}, false
	}
	return newPuppetAgentPackage(fields[0], fields[1]), true
}

func isPuppetAgentPackage(name string) bool {
	return name == PuppetAgentPackage || name == OpenvoxAgentPackage
}

func newPuppetAgentPackage(name, version string) puppetAgentPackage {
	return puppetAgentPackage{Name: name, Version: version, Collection: versionMajor(version)}
}

// debOwner is the package named by the first line of dpkg-query -S,
// "package[:arch]: path" (several packages are comma-separated when
// they share a directory, which a file never is).
func debOwner(out string) string {
	line := strings.TrimSpace(firstLine(out))
	i := strings.Index(line, ": ")
	if i < 0 {
		return ""
	}
	name := strings.TrimSpace(line[:i])
	if j := strings.IndexByte(name, ':'); j >= 0 {
		name = name[:j]
	}
	return name
}

// debUpstreamVersion strips a Debian version's epoch and revision:
// "1:8.34.0-1+debian12" is "8.34.0".
func debUpstreamVersion(v string) string {
	if i := strings.IndexByte(v, ':'); i >= 0 {
		v = v[i+1:]
	}
	if i := strings.LastIndexByte(v, '-'); i >= 0 {
		v = v[:i]
	}
	return v
}

// versionMajor is the leading number of a version, 0 when there is none.
func versionMajor(v string) int {
	major, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(major)
	if err != nil || n < 0 {
		return 0
	}
	return n
}
