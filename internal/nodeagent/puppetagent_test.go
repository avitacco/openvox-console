package nodeagent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// recordedRunner answers commands from a table keyed by the command
// line, with output recorded from real hosts (see design.md in
// add-openvox-agent-migration, task 1.1). An unknown command fails the
// test.
func recordedRunner(t *testing.T, answers map[string]recordedAnswer) CommandRunner {
	t.Helper()
	return func(_ context.Context, name string, args ...string) (string, string, int, error) {
		key := strings.Join(append([]string{name}, args...), " ")
		a, ok := answers[key]
		if !ok {
			t.Errorf("unexpected command %q", key)
			return "", "", 127, nil
		}
		return a.stdout, a.stderr, a.code, nil
	}
}

type recordedAnswer struct {
	stdout, stderr string
	code           int
}

func onlyTools(names ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, n := range names {
			if n == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
}

func TestPuppetAgentProbe(t *testing.T) {
	const rpmQuery = "rpm -qf --qf %{NAME} %{VERSION}\n /opt/puppetlabs/bin/puppet"
	cases := []struct {
		name  string
		tools []string
		cmds  map[string]recordedAnswer
		want  puppetAgentPackage
	}{
		{
			name:  "openvox-agent on Debian",
			tools: []string{"dpkg-query"},
			cmds: map[string]recordedAnswer{
				"dpkg-query -S /opt/puppetlabs/bin/puppet":  {stdout: "openvox-agent: /opt/puppetlabs/bin/puppet\n"},
				"dpkg-query -W -f=${Version} openvox-agent": {stdout: "8.34.0-1+debian12"},
			},
			want: puppetAgentPackage{Name: "openvox-agent", Version: "8.34.0", Collection: 8},
		},
		{
			name:  "puppet-agent on Ubuntu",
			tools: []string{"dpkg-query"},
			cmds: map[string]recordedAnswer{
				"dpkg-query -S /opt/puppetlabs/bin/puppet": {stdout: "puppet-agent: /opt/puppetlabs/bin/puppet\n"},
				"dpkg-query -W -f=${Version} puppet-agent": {stdout: "7.34.0-1noble"},
			},
			want: puppetAgentPackage{Name: "puppet-agent", Version: "7.34.0", Collection: 7},
		},
		{
			name:  "puppet-agent on EL",
			tools: []string{"rpm"},
			cmds: map[string]recordedAnswer{
				rpmQuery: {stdout: "puppet-agent 7.34.0\n"},
			},
			want: puppetAgentPackage{Name: "puppet-agent", Version: "7.34.0", Collection: 7},
		},
		{
			name:  "openvox-agent on EL",
			tools: []string{"rpm"},
			cmds: map[string]recordedAnswer{
				rpmQuery: {stdout: "openvox-agent 8.34.0\n"},
			},
			want: puppetAgentPackage{Name: "openvox-agent", Version: "8.34.0", Collection: 8},
		},
		{
			name:  "no package owns puppet on Debian",
			tools: []string{"dpkg-query"},
			cmds: map[string]recordedAnswer{
				"dpkg-query -S /opt/puppetlabs/bin/puppet": {stderr: "dpkg-query: no path found matching pattern /opt/puppetlabs/bin/puppet\n", code: 1},
			},
			want: puppetAgentPackage{Reason: puppetAgentNotPackaged},
		},
		{
			name:  "no package owns puppet on EL",
			tools: []string{"rpm"},
			cmds: map[string]recordedAnswer{
				rpmQuery: {stdout: "file /opt/puppetlabs/bin/puppet is not owned by any package\n", code: 1},
			},
			want: puppetAgentPackage{Reason: puppetAgentNotPackaged},
		},
		{
			name:  "another package owns puppet",
			tools: []string{"dpkg-query"},
			cmds: map[string]recordedAnswer{
				"dpkg-query -S /opt/puppetlabs/bin/puppet": {stdout: "puppet: /opt/puppetlabs/bin/puppet\n"},
			},
			want: puppetAgentPackage{Reason: puppetAgentNotPackaged},
		},
		{
			name: "no package manager",
			want: puppetAgentPackage{Reason: puppetAgentNotPackaged},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := puppetAgentProbe{goos: "linux", runner: recordedRunner(t, tc.cmds), lookPath: onlyTools(tc.tools...), puppetBin: "/opt/puppetlabs/bin/puppet"}
			if got := p.detect(context.Background()); got != tc.want {
				t.Fatalf("detect = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestPuppetAgentProbe_NotLinux(t *testing.T) {
	p := puppetAgentProbe{goos: "windows", runner: recordedRunner(t, nil), lookPath: onlyTools("rpm", "dpkg-query")}
	if got := p.detect(context.Background()); got != (puppetAgentPackage{Reason: puppetAgentUnsupportedOS}) {
		t.Fatalf("detect = %+v", got)
	}
}

// A puppet command found on PATH somewhere other than the AIO path is
// asked about too.
func TestPuppetAgentProbe_ConfiguredPath(t *testing.T) {
	tools := onlyTools("rpm")
	lookPath := func(name string) (string, error) {
		if name == "puppet" {
			return "/usr/local/bin/puppet", nil
		}
		return tools(name)
	}
	p := puppetAgentProbe{goos: "linux", lookPath: lookPath, puppetBin: "puppet", runner: recordedRunner(t, map[string]recordedAnswer{
		"rpm -qf --qf %{NAME} %{VERSION}\n /opt/puppetlabs/bin/puppet": {stdout: "error: file /opt/puppetlabs/bin/puppet: No such file or directory\n", code: 1},
		"rpm -qf --qf %{NAME} %{VERSION}\n /usr/local/bin/puppet":      {stdout: "openvox-agent 7.37.2\n"},
	})}
	want := puppetAgentPackage{Name: "openvox-agent", Version: "7.37.2", Collection: 7}
	if got := p.detect(context.Background()); got != want {
		t.Fatalf("detect = %+v, want %+v", got, want)
	}
}

func TestDebUpstreamVersion(t *testing.T) {
	for in, want := range map[string]string{
		"8.34.0-1+debian12": "8.34.0",
		"7.34.0-1bookworm":  "7.34.0",
		"1:8.1.0-2":         "8.1.0",
		"8.1.0":             "8.1.0",
	} {
		if got := debUpstreamVersion(in); got != want {
			t.Errorf("debUpstreamVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

// agent_status carries the package alongside the build identity.
func TestUpgraderStatus_ReportsPuppetAgent(t *testing.T) {
	u := &Upgrader{goos: "linux", goarch: "amd64", cfg: Config{PuppetBinPath: "puppet"},
		lookPath: func(name string) (string, error) {
			if name == "dpkg-query" {
				return "/usr/bin/dpkg-query", nil
			}
			return "", errors.New("not found")
		},
		runner: func(_ context.Context, name string, args ...string) (string, string, int, error) {
			switch strings.Join(append([]string{name}, args...), " ") {
			case "dpkg-query -S /opt/puppetlabs/bin/puppet":
				return "openvox-agent: /opt/puppetlabs/bin/puppet\n", "", 0, nil
			case "dpkg-query -W -f=${Version} openvox-agent":
				return "8.24.1-1+debian12", "", 0, nil
			}
			return "", "", 1, nil
		}}
	var resp wireResponse
	if err := json.Unmarshal(u.Status(context.Background()), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Result == nil || resp.Result.Agent == nil || resp.Result.Agent.PuppetAgent == nil {
		t.Fatalf("no puppet agent in %+v", resp)
	}
	if got := *resp.Result.Agent.PuppetAgent; got != (puppetAgentPackage{Name: "openvox-agent", Version: "8.24.1", Collection: 8}) {
		t.Fatalf("puppetAgent = %+v", got)
	}
}
