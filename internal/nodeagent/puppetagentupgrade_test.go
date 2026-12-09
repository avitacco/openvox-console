package nodeagent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeHost is a Debian or EL node for the Puppet agent upgrader: the
// installed agent package, the release packages, the agent service, and
// every command run, answered the way the real tools answered on the
// hosts in design.md's implementation notes.
type fakeHost struct {
	t        *testing.T
	manager  string
	pkg      puppetAgentPackage
	releases map[string]bool
	enabled  string
	active   string
	ssldir   string
	config   string
	hostcert string
	offered  []string // full versions the repositories offer

	downloadFails bool
	// onInstall runs when the package manager installs openvox-agent,
	// as the real package scripts would.
	onInstall func(h *fakeHost)
	calls     []string
}

func (h *fakeHost) run(_ context.Context, name string, args ...string) (string, string, int, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	h.calls = append(h.calls, line)
	switch {
	case line == "dpkg-query -S /opt/puppetlabs/bin/puppet":
		return h.pkg.Name + ": /opt/puppetlabs/bin/puppet\n", "", 0, nil
	case strings.HasPrefix(line, "dpkg-query -W -f=${Version} "):
		return h.pkg.Version + "-1+debian12", "", 0, nil
	case line == "rpm -qf --qf %{NAME} %{VERSION}\n /opt/puppetlabs/bin/puppet":
		return h.pkg.Name + " " + h.pkg.Version + "\n", "", 0, nil
	case line == aioPuppetBin+" config print ssldir":
		return h.ssldir + "\n", "", 0, nil
	case line == aioPuppetBin+" config print config":
		return h.config + "\n", "", 0, nil
	case line == aioPuppetBin+" config print hostcert":
		return h.hostcert + "\n", "", 0, nil
	case line == aioPuppetBin+" --version":
		return h.pkg.Version + "\n", "", 0, nil
	case strings.HasPrefix(line, systemctlBin+" "):
		switch args[0] {
		case "is-enabled":
			return h.enabled + "\n", "", 0, nil
		case "is-active":
			return h.active + "\n", "", 0, nil
		case "enable":
			h.enabled = "enabled"
		case "disable":
			h.enabled = "disabled"
		case "start":
			h.active = "active"
		case "stop":
			h.active = "inactive"
		}
		return "", "", 0, nil
	case name == dpkgBin && args[0] == "-s", name == rpmBin && args[0] == "-q":
		if h.releases[args[1]] {
			return "", "", 0, nil
		}
		return "", "not installed", 1, nil
	case name == dpkgBin && args[0] == "-i":
		h.releases["openvox8-release"] = true
		return "Setting up openvox8-release\n", "", 0, nil
	case name == dpkgBin && args[0] == "-P", name == rpmBin && args[0] == "-e":
		delete(h.releases, args[1])
		return "", "", 0, nil
	case line == aptGet+" update -q":
		return "Reading package lists...\n", "", 0, nil
	case line == aptCacheBin+" madison openvox-agent":
		var out strings.Builder
		for _, v := range h.offered {
			out.WriteString("openvox-agent | " + v + " | https://apt.voxpupuli.org debian12/openvox8 amd64 Packages\n")
		}
		return out.String(), "", 0, nil
	case strings.HasPrefix(line, dnfBin+" install -y -q https://"):
		h.releases["openvox8-release"] = true
		return "", "", 0, nil
	case strings.HasPrefix(line, dnfBin+" list --showduplicates"):
		var out strings.Builder
		for _, v := range h.offered {
			out.WriteString("openvox-agent.x86_64    " + v + "    openvox8\n")
		}
		return out.String(), "", 0, nil
	case strings.Contains(line, "--download-only"), strings.Contains(line, "--downloadonly"):
		if h.downloadFails {
			return "", "E: Failed to fetch https://apt.voxpupuli.org/pool/openvox-agent.deb  Could not resolve 'apt.voxpupuli.org'\n", 100, nil
		}
		return "Download complete and in download only mode\n", "", 0, nil
	case strings.Contains(line, " install openvox-agent"), strings.HasPrefix(line, dnfBin+" install -y -q openvox-agent"):
		spec := args[len(args)-1]
		version := strings.TrimPrefix(strings.TrimPrefix(spec, "openvox-agent="), "openvox-agent-")
		if i := strings.IndexByte(version, '-'); i >= 0 {
			version = version[:i]
		}
		h.pkg = puppetAgentPackage{Name: OpenvoxAgentPackage, Version: version, Collection: versionMajor(version)}
		if h.onInstall != nil {
			h.onInstall(h)
		}
		return "Removing puppet-agent ...\nUnpacking openvox-agent (" + version + ") ...\n", "", 0, nil
	}
	h.t.Errorf("unexpected command %q", line)
	return "", "", 127, nil
}

func (h *fakeHost) ran(prefix string) bool {
	return slices.ContainsFunc(h.calls, func(c string) bool { return strings.HasPrefix(c, prefix) })
}

type agentUpgradeHarness struct {
	*fakeHost
	u          *PuppetAgentUpgrader
	aptSources string
	backupRoot string
	stateFile  string
}

func newAgentUpgradeHarness(t *testing.T, manager string) *agentUpgradeHarness {
	t.Helper()
	root := t.TempDir()
	h := &fakeHost{
		t: t, manager: manager, releases: map[string]bool{},
		pkg:     puppetAgentPackage{Name: PuppetAgentPackage, Version: "7.34.0", Collection: 7},
		enabled: "enabled", active: "inactive",
		ssldir:  filepath.Join(root, "etc/puppetlabs/puppet/ssl"),
		config:  filepath.Join(root, "etc/puppetlabs/puppet/puppet.conf"),
		offered: []string{"8.34.0-1+debian12", "8.24.1-1+debian12"},
	}
	h.hostcert = filepath.Join(h.ssldir, "certs/node1.example.com.pem")
	if manager != "apt" {
		h.offered = []string{"8.24.1-1.el9", "8.34.0-1.el9"}
	}
	mustWrite(t, h.hostcert, "CERT")
	mustWrite(t, filepath.Join(h.ssldir, "private_keys/node1.example.com.pem"), "KEY")
	mustWrite(t, filepath.Join(h.ssldir, "certs/ca.pem"), "CA")
	mustWrite(t, h.config, "[main]\nserver = puppet\n")

	aptSources := filepath.Join(root, "etc/apt/sources.list.d")
	yumRepos := filepath.Join(root, "etc/yum.repos.d")
	mustWrite(t, filepath.Join(aptSources, "puppet7-release.list"), "deb http://apt.puppet.com bookworm puppet7\n")
	mustWrite(t, filepath.Join(aptSources, "debian.sources"), "Types: deb\n")
	mustWrite(t, filepath.Join(yumRepos, "puppet7-release.repo"), "[puppet7]\n")
	mustWrite(t, filepath.Join(yumRepos, "rocky.repo"), "[baseos]\n")
	osRelease := filepath.Join(root, "etc/os-release")
	if manager == "apt" {
		mustWrite(t, osRelease, "ID=debian\nVERSION_ID=\"12\"\n")
	} else {
		mustWrite(t, osRelease, "ID=\"rocky\"\nVERSION_ID=\"9.5\"\n")
	}

	present := map[string]bool{systemctlBin: true}
	tools := []string{}
	if manager == "apt" {
		present[aptGet] = true
		tools = append(tools, "dpkg-query")
	} else {
		present[dnfBin] = true
		tools = append(tools, "rpm")
	}
	u := &PuppetAgentUpgrader{
		runner: h.run, fileExists: func(p string) bool { return present[p] }, lookPath: onlyTools(tools...),
		logger: nil, puppetBin: aioPuppetBin,
		stateFile:  filepath.Join(root, "state/puppet-agent-upgrade.json"),
		backupRoot: filepath.Join(root, "var/lib/node-agent-client/agent-upgrade"),
		osRelease:  osRelease, aptSources: aptSources, yumRepos: yumRepos,
		download: func(_ context.Context, url, dst string) error {
			h.calls = append(h.calls, "download "+url)
			return os.WriteFile(dst, []byte("deb"), 0o600)
		},
		now: func() time.Time { return time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC) },
	}
	u.logger = discardLogger()
	u.load()
	return &agentUpgradeHarness{fakeHost: h, u: u, aptSources: aptSources, backupRoot: u.backupRoot, stateFile: u.stateFile}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// start sends a request through the handler, the way the client does,
// then runs the accepted work.
func (h *agentUpgradeHarness) start(t *testing.T, params string) wireResponse {
	t.Helper()
	handler := NewHandlerWithPuppetAgentUpgrades(nil, "puppet", t.TempDir(), noFileExists, nil, nil, nil, h.u)
	resp := decode(t, handler(context.Background(), []byte(`{"module":"puppet","action":"puppet_agent_upgrade","params":`+params+`}`)))
	if after := h.u.TakeAfterReply(); after != nil {
		after(context.Background())
	}
	return resp
}

func (h *agentUpgradeHarness) status(t *testing.T) puppetAgentUpgradeStatus {
	t.Helper()
	handler := NewHandlerWithPuppetAgentUpgrades(nil, "puppet", t.TempDir(), noFileExists, nil, nil, nil, h.u)
	resp := decode(t, handler(context.Background(), []byte(`{"module":"puppet","action":"puppet_agent_upgrade_status"}`)))
	if resp.Result == nil || resp.Result.PuppetAgentUpgrade == nil {
		t.Fatalf("no upgrade status in %+v", resp)
	}
	return *resp.Result.PuppetAgentUpgrade
}

func TestPuppetAgentUpgrade_SwapOnDebian(t *testing.T) {
	h := newAgentUpgradeHarness(t, "apt")
	h.active = "active"
	h.onInstall = func(h *fakeHost) {
		// What removing puppet-agent did on the EL hosts: the service is
		// stopped and disabled. Here the package also took the
		// whole SSL directory with it.
		h.enabled, h.active = "disabled", "inactive"
		os.RemoveAll(h.ssldir)
	}

	resp := h.start(t, `{"collection":8}`)
	if resp.Error != "" || resp.Result.PuppetAgentUpgrade.State != agentUpgradeRunning {
		t.Fatalf("not accepted: %+v", resp)
	}
	st := h.status(t)
	if st.State != agentUpgradeDone {
		t.Fatalf("state = %s (%s)\noutput: %s", st.State, st.Error, st.Output)
	}
	if st.Before.Name != PuppetAgentPackage || st.Before.Version != "7.34.0" {
		t.Errorf("before = %+v", st.Before)
	}
	if st.After == nil || *st.After != (puppetAgentPackage{Name: OpenvoxAgentPackage, Version: "8.34.0", Collection: 8}) {
		t.Errorf("after = %+v", st.After)
	}
	if st.Candidate != "8.34.0" || st.Downloadable == nil || !*st.Downloadable {
		t.Errorf("candidate = %q, downloadable = %v", st.Candidate, st.Downloadable)
	}
	if !slices.Contains(st.Restored, h.hostcert) || !st.CertificatePresent {
		t.Errorf("certificate not restored: restored %v, present %v", st.Restored, st.CertificatePresent)
	}
	if got, _ := os.ReadFile(h.hostcert); string(got) != "CERT" {
		t.Errorf("certificate = %q after restore", got)
	}
	if got, _ := os.ReadFile(filepath.Join(h.ssldir, "private_keys/node1.example.com.pem")); string(got) != "KEY" || len(st.Restored) != 3 {
		t.Errorf("private key = %q after restore; restored %v", got, st.Restored)
	}
	if h.enabled != "enabled" || h.active != "active" || st.ServiceAfter != "enabled, active" {
		t.Errorf("service = %s, %s (reported %q)", h.enabled, h.active, st.ServiceAfter)
	}
	if st.PuppetVersion != "8.34.0" {
		t.Errorf("puppet --version = %q", st.PuppetVersion)
	}
	if !h.ran("download https://apt.voxpupuli.org/openvox8-release-debian12.deb") || !h.ran(dpkgBin+" -i ") {
		t.Errorf("release package not added: %v", h.calls)
	}
	if _, err := os.Stat(filepath.Join(h.aptSources, "puppet7-release.list"+disabledSuffix)); err != nil {
		t.Errorf("puppet7 repository not disabled: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.aptSources, "debian.sources")); err != nil {
		t.Errorf("the distribution's own repository was touched: %v", err)
	}
	// The download comes before the install, and nothing was removed
	// before it.
	dl := slices.IndexFunc(h.calls, func(c string) bool { return strings.Contains(c, "--download-only") })
	in := slices.IndexFunc(h.calls, func(c string) bool { return strings.HasSuffix(c, "install openvox-agent=8.34.0-1+debian12") })
	if dl < 0 || in < 0 || dl > in {
		t.Errorf("download at %d, install at %d: %v", dl, in, h.calls)
	}
	if _, err := os.Stat(filepath.Join(st.Backup, "ssl/certs/node1.example.com.pem")); err != nil {
		t.Errorf("no backup copy: %v", err)
	}
}

func TestPuppetAgentUpgrade_ExactVersionOnEL(t *testing.T) {
	h := newAgentUpgradeHarness(t, "dnf")
	resp := h.start(t, `{"collection":8,"version":"8.24.1"}`)
	if resp.Error != "" {
		t.Fatal(resp.Error)
	}
	st := h.status(t)
	if st.State != agentUpgradeDone || st.After.Version != "8.24.1" {
		t.Fatalf("state = %s (%s), after %+v", st.State, st.Error, st.After)
	}
	if !h.ran(dnfBin + " install -y -q https://yum.voxpupuli.org/openvox8-release-el-9.noarch.rpm") {
		t.Errorf("release package not added from the el-9 URL: %v", h.calls)
	}
	if !h.ran(dnfBin + " install -y -q openvox-agent-8.24.1-1.el9") {
		t.Errorf("exact version not installed: %v", h.calls)
	}
}

func TestPuppetAgentUpgrade_DownloadFailureChangesNothing(t *testing.T) {
	h := newAgentUpgradeHarness(t, "apt")
	h.downloadFails = true

	h.start(t, `{"collection":8,"version":"8.34.0"}`)
	st := h.status(t)
	if st.State != agentUpgradeFailed || !strings.Contains(st.Error, "could not be downloaded") {
		t.Fatalf("state = %s, error %q", st.State, st.Error)
	}
	if !strings.Contains(st.Output, "Could not resolve") {
		t.Errorf("output lost: %q", st.Output)
	}
	if st.Downloadable == nil || *st.Downloadable {
		t.Errorf("downloadable = %v", st.Downloadable)
	}
	if h.ran("/usr/bin/env DEBIAN_FRONTEND=noninteractive " + aptGet + " -y -q -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold install openvox-agent") {
		t.Error("installed after a failed download")
	}
	if _, err := os.Stat(filepath.Join(h.aptSources, "puppet7-release.list")); err != nil {
		t.Errorf("puppet7 repository not restored: %v", err)
	}
	if h.releases["openvox8-release"] {
		t.Error("openvox8-release left installed")
	}
	if h.pkg.Name != PuppetAgentPackage {
		t.Errorf("node now runs %+v", h.pkg)
	}
}

func TestPuppetAgentUpgrade_DryRunChangesNothing(t *testing.T) {
	h := newAgentUpgradeHarness(t, "apt")
	h.start(t, `{"collection":8,"dry_run":true}`)
	st := h.status(t)
	if st.State != agentUpgradeDone || !st.DryRun {
		t.Fatalf("state = %s (%s)", st.State, st.Error)
	}
	if st.Before.Name != PuppetAgentPackage || st.Candidate != "8.34.0" || st.Downloadable == nil || !*st.Downloadable {
		t.Errorf("plan = %+v, candidate %q, downloadable %v", st.Before, st.Candidate, st.Downloadable)
	}
	if h.pkg.Name != PuppetAgentPackage || h.releases["openvox8-release"] {
		t.Errorf("dry run changed packages: %+v, releases %v", h.pkg, h.releases)
	}
	if _, err := os.Stat(filepath.Join(h.aptSources, "puppet7-release.list")); err != nil {
		t.Errorf("dry run left the puppet7 repository disabled: %v", err)
	}
	if _, err := os.Stat(h.backupRoot); !os.IsNotExist(err) {
		t.Error("dry run made a backup")
	}
	if !slices.ContainsFunc(h.calls, func(c string) bool { return strings.Contains(c, "Dir::Cache::archives=") }) {
		t.Error("dry run downloaded into the real package cache")
	}
	for _, c := range h.calls {
		if strings.Contains(c, "systemctl enable") || strings.Contains(c, "systemctl start") || strings.Contains(c, "systemctl stop") {
			t.Errorf("dry run touched the service: %s", c)
		}
	}
}

func TestPuppetAgentUpgrade_StoppedServiceStaysStopped(t *testing.T) {
	h := newAgentUpgradeHarness(t, "dnf")
	h.enabled, h.active = "disabled", "inactive"
	h.onInstall = func(h *fakeHost) { h.enabled = "enabled" }
	h.start(t, `{"collection":8}`)
	if st := h.status(t); st.State != agentUpgradeDone {
		t.Fatalf("state = %s (%s)", st.State, st.Error)
	}
	if h.enabled != "disabled" || h.active != "inactive" {
		t.Errorf("service = %s, %s", h.enabled, h.active)
	}
}

func TestPuppetAgentUpgrade_Refusals(t *testing.T) {
	for _, tc := range []struct{ params, want string }{
		{`{"collection":9}`, "unsupported openvox-agent collection 9"},
		{`{"collection":8,"version":"7.37.2"}`, "not in collection 8"},
		{`{"collection":8,"version":"8.x"}`, "invalid openvox-agent version"},
	} {
		h := newAgentUpgradeHarness(t, "apt")
		if resp := h.start(t, tc.params); !strings.Contains(resp.Error, tc.want) {
			t.Errorf("%s: error %q, want %q", tc.params, resp.Error, tc.want)
		}
	}
}

func TestPuppetAgentUpgrade_BusyRefusal(t *testing.T) {
	h := newAgentUpgradeHarness(t, "apt")
	handler := NewHandlerWithPuppetAgentUpgrades(nil, "puppet", t.TempDir(), noFileExists, nil, nil, nil, h.u)
	req := []byte(`{"module":"puppet","action":"puppet_agent_upgrade","params":{"collection":8}}`)
	if resp := decode(t, handler(context.Background(), req)); resp.Error != "" {
		t.Fatal(resp.Error)
	}
	// Accepted but not yet run: a second request is refused.
	if resp := decode(t, handler(context.Background(), req)); !strings.Contains(resp.Error, "busy") {
		t.Fatalf("second request: %+v", resp)
	}
	// The status is answered while busy, on the client's fast path too.
	if !answeredWhileBusy([]byte(`{"action":"puppet_agent_upgrade_status"}`)) {
		t.Error("status would be refused while busy")
	}
}

// An upgrade the agent's restart cut short is reported, not forgotten.
func TestPuppetAgentUpgrade_RestartMidRun(t *testing.T) {
	h := newAgentUpgradeHarness(t, "apt")
	h.onInstall = func(*fakeHost) { panic(errAbandon) }
	func() {
		defer func() {
			if r := recover(); r != errAbandon {
				panic(r)
			}
		}()
		h.start(t, `{"collection":8}`)
	}()

	again := &PuppetAgentUpgrader{stateFile: h.stateFile, logger: discardLogger(), now: h.u.now}
	again.load()
	st := again.status
	if st.State != agentUpgradeInterrupted || !strings.Contains(st.Error, "restarted") || !strings.Contains(st.Error, st.Backup) || st.Backup == "" {
		t.Fatalf("after restart: %+v", st)
	}
	if st.Before == nil || st.Before.Name != PuppetAgentPackage {
		t.Errorf("before lost: %+v", st.Before)
	}
	data, _ := os.ReadFile(h.stateFile)
	var saved puppetAgentUpgradeStatus
	if json.Unmarshal(data, &saved) != nil || saved.State != agentUpgradeInterrupted {
		t.Errorf("interrupted state not kept: %s", data)
	}
}

var errAbandon = errors.New("process killed")

func TestPuppetAgentUpgrade_CleanupBackups(t *testing.T) {
	h := newAgentUpgradeHarness(t, "apt")
	now := h.u.now()
	old := filepath.Join(h.backupRoot, now.Add(-8*24*time.Hour).Format(backupStamp))
	recent := filepath.Join(h.backupRoot, now.Add(-6*24*time.Hour).Format(backupStamp))
	other := filepath.Join(h.backupRoot, "keep-me")
	for _, d := range []string{old, recent, other} {
		mustWrite(t, filepath.Join(d, "puppet.conf"), "x")
	}
	h.u.CleanupBackups()
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("an eight-day-old backup was kept")
	}
	for _, d := range []string{recent, other} {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s removed: %v", filepath.Base(d), err)
		}
	}
}

func TestParseCandidates(t *testing.T) {
	madison := "openvox-agent | 8.34.0-1+debian12 | https://apt.voxpupuli.org debian12/openvox8 amd64 Packages\n" +
		"openvox-agent | 8.9.0-1+debian12 | https://apt.voxpupuli.org debian12/openvox8 amd64 Packages\n"
	if got := parseMadison(madison); len(got) != 2 || got[0] != (candidatePackage{"8.34.0", "openvox-agent=8.34.0-1+debian12"}) {
		t.Errorf("madison = %+v", got)
	}
	list := "Available Packages\nopenvox-agent.x86_64    8.9.0-1.el9    openvox8\nopenvox-agent.x86_64    1:8.34.0-1.el9    openvox8\n"
	if got := parseYumList(list); len(got) != 2 || got[1] != (candidatePackage{"8.34.0", "openvox-agent-8.34.0-1.el9"}) {
		t.Errorf("dnf list = %+v", got)
	}
	if compareVersions("8.34.0", "8.9.0") <= 0 {
		t.Error("8.34.0 sorts below 8.9.0")
	}
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
